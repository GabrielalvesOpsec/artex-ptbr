package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelListCandidatesOpenAIAndNvidiaIsolation(t *testing.T) {
	t.Run("openai_default_endpoint_never_hits_nvidia", func(t *testing.T) {
		for _, prov := range []string{"openai", "openai-responses"} {
			cands := modelListCandidates(prov, "", "sk-openai-secret")
			if len(cands) != 1 {
				t.Fatalf("%s: got %d candidates, want 1", prov, len(cands))
			}
			gotURL := cands[0].url
			if gotURL != "https://api.openai.com/v1/models" {
				t.Fatalf("%s default URL = %q, want https://api.openai.com/v1/models", prov, gotURL)
			}
			if strings.Contains(gotURL, "nvidia.com") {
				t.Fatalf("%s leaked request to NVIDIA endpoint: %q", prov, gotURL)
			}
			if got := cands[0].hdr.Get("Authorization"); got != "Bearer sk-openai-secret" {
				t.Fatalf("%s Authorization = %q", prov, got)
			}
		}
	})

	t.Run("nvidia_default_endpoint", func(t *testing.T) {
		cands := modelListCandidates("nvidia", "", "nvapi-secret")
		if len(cands) != 1 {
			t.Fatalf("nvidia: got %d candidates, want 1", len(cands))
		}
		if cands[0].url != "https://integrate.api.nvidia.com/v1/models" {
			t.Fatalf("nvidia default URL = %q, want https://integrate.api.nvidia.com/v1/models", cands[0].url)
		}
		if got := cands[0].hdr.Get("Authorization"); got != "Bearer nvapi-secret" {
			t.Fatalf("nvidia Authorization = %q", got)
		}
	})

	t.Run("custom_base_url_strips_endpoint_suffixes", func(t *testing.T) {
		oai := modelListCandidates("openai", "https://gw.example/v1/chat/completions", "sk-1")
		if len(oai) != 1 || oai[0].url != "https://gw.example/v1/models" {
			t.Fatalf("openai custom = %+v", oai)
		}
		resp := modelListCandidates("openai-responses", "https://gw.example/v1/responses/", "sk-2")
		if len(resp) != 1 || resp[0].url != "https://gw.example/v1/models" {
			t.Fatalf("openai-responses custom = %+v", resp)
		}
		nv := modelListCandidates("nvidia", "https://nim.internal/v1/chat/completions", "nvapi-3")
		if len(nv) != 1 || nv[0].url != "https://nim.internal/v1/models" {
			t.Fatalf("nvidia custom = %+v", nv)
		}
	})
}

func TestListModelsOpenAIAndNvidiaEndpoints(t *testing.T) {
	openaiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-openai-test" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o"},{"id":"gpt-5"}]}`))
	}))
	defer openaiSrv.Close()

	nvidiaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer nvapi-test" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"meta/llama-3.3-70b-instruct"},{"id":"nvidia/nemotron-3-super-120b-a12b"}]}`))
	}))
	defer nvidiaSrv.Close()

	s := &Server{}

	for _, tc := range []struct {
		name     string
		provider string
		baseURL  string
		apiKey   string
		want     string
	}{
		{"openai", "openai", openaiSrv.URL + "/v1/chat/completions", "sk-openai-test", "gpt-4o,gpt-5"},
		{"openai-responses", "openai-responses", openaiSrv.URL + "/v1/responses", "sk-openai-test", "gpt-4o,gpt-5"},
		{"nvidia", "nvidia", nvidiaSrv.URL + "/v1", "nvapi-test", "meta/llama-3.3-70b-instruct,nvidia/nemotron-3-super-120b-a12b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, _ := json.Marshal(map[string]any{
				"provider": tc.provider,
				"base_url": tc.baseURL,
				"api_key":  tc.apiKey,
			})
			w := httptest.NewRecorder()
			s.pgListModels(w, httptest.NewRequest(http.MethodPost, "/api/llm/models", strings.NewReader(string(payload))))
			var got struct {
				OK     bool     `json:"ok"`
				Models []string `json:"models"`
				Error  string   `json:"error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK || !got.OK {
				t.Fatalf("response=%d %s err=%v", w.Code, w.Body.String(), err)
			}
			if strings.Join(got.Models, ",") != tc.want {
				t.Fatalf("models=%v, want %s", got.Models, tc.want)
			}
		})
	}
}
