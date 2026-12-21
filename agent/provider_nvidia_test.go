package agent

import (
	"testing"

	"github.com/Autumn-27/norma/llm"
)

func TestNvidiaProviderFromEnvAndConfigFrom(t *testing.T) {
	t.Run("FromEnv_no_eol_default_model", func(t *testing.T) {
		t.Setenv("ARTEX_LLM_PROVIDER", "nvidia")
		t.Setenv("ARTEX_LLM_MODEL", "")
		t.Setenv("ARTEX_LLM_BASE_URL", "")
		t.Setenv("NVIDIA_API_KEY", "nvapi-test-key")
		t.Setenv("ANTHROPIC_API_KEY", "")
		t.Setenv("OPENAI_API_KEY", "")
		t.Setenv("GEMINI_API_KEY", "")
		t.Setenv("GOOGLE_API_KEY", "")

		cfg, ok := FromEnv()
		if !ok {
			t.Fatal("FromEnv() = ok=false, want true")
		}
		if cfg.Format != llm.FormatOpenAI {
			t.Fatalf("Format = %q, want %q", cfg.Format, llm.FormatOpenAI)
		}
		if cfg.BaseURL != "https://integrate.api.nvidia.com/v1" {
			t.Fatalf("BaseURL = %q, want https://integrate.api.nvidia.com/v1", cfg.BaseURL)
		}
		if cfg.APIKey != "nvapi-test-key" {
			t.Fatalf("APIKey = %q", cfg.APIKey)
		}
		if cfg.Model == "meta/llama-3.1-8b-instruct" {
			t.Fatalf("FromEnv() returned EOL model %q", cfg.Model)
		}
		if cfg.Model != "" {
			t.Fatalf("Model = %q, want empty (consistent with ConfigFrom)", cfg.Model)
		}
	})

	t.Run("FromEnv_explicit_model_and_suffix_strip", func(t *testing.T) {
		t.Setenv("ARTEX_LLM_PROVIDER", "")
		t.Setenv("ARTEX_LLM_MODEL", "meta/llama-3.3-70b-instruct")
		t.Setenv("ARTEX_LLM_BASE_URL", "https://nim.internal/v1/chat/completions")
		t.Setenv("NVIDIA_API_KEY", "nvapi-explicit")
		t.Setenv("ANTHROPIC_API_KEY", "")
		t.Setenv("OPENAI_API_KEY", "")
		t.Setenv("GEMINI_API_KEY", "")
		t.Setenv("GOOGLE_API_KEY", "")

		cfg, ok := FromEnv()
		if !ok {
			t.Fatal("FromEnv() = ok=false, want true")
		}
		if cfg.BaseURL != "https://nim.internal/v1" {
			t.Fatalf("BaseURL = %q, want https://nim.internal/v1", cfg.BaseURL)
		}
		if cfg.Model != "meta/llama-3.3-70b-instruct" {
			t.Fatalf("Model = %q", cfg.Model)
		}
	})

	t.Run("ConfigFrom_consistent_with_FromEnv", func(t *testing.T) {
		cfg := ConfigFrom("nvidia", "", "", "nvapi-ui", "")
		if cfg.Format != llm.FormatOpenAI {
			t.Fatalf("Format = %q, want %q", cfg.Format, llm.FormatOpenAI)
		}
		if cfg.BaseURL != "https://integrate.api.nvidia.com/v1" {
			t.Fatalf("BaseURL = %q", cfg.BaseURL)
		}
		if cfg.Model != "" {
			t.Fatalf("Model = %q, want empty", cfg.Model)
		}
	})
}
