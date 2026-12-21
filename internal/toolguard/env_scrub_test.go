package toolguard

import (
	"strings"
	"testing"
)

func TestScrubSecretsDropsInfraCredentials(t *testing.T) {
	in := []string{"PATH=/bin", "ARTEX_PG_DSN=postgres://a:b@pg/x", "ARTEX_DOCKER_PROXY_TOKEN=t", "ARTEX_GATEWAY_TOKEN=g", "POSTGRES_PASSWORD=p", "HOME=/tmp"}
	got := strings.Join(ScrubSecrets(in), " ")
	if got != "PATH=/bin HOME=/tmp" {
		t.Fatalf("ScrubSecrets = %q", got)
	}
}

func TestScrubSecretsDropsLLMAndCloudKeys(t *testing.T) {
	in := []string{
		"PATH=/bin",
		"ANTHROPIC_API_KEY=sk-ant-secret",
		"OPENAI_API_KEY=sk-openai-secret",
		"GEMINI_API_KEY=AIza-secret",
		"GOOGLE_API_KEY=AIza-google-secret",
		"NVIDIA_API_KEY=nvapi-secret",
		"NVIDIA_NIM_ENDPOINT=https://integrate.api.nvidia.com/v1",
		"ARTEX_LLM_PROVIDER=openai",
		"ARTEX_LLM_API_KEY=custom-secret",
		"ARTEX_LLM_BASE_URL=https://api.example.test/v1",
		"AWS_SECRET_ACCESS_KEY=aws-secret",
		"MY_SERVICE_TOKEN=svc-token",
		"DB_PASSWORD=db-password",
		"SSH_AUTH_SOCK=/tmp/ssh-agent.sock",
		"LANG=C.UTF-8",
	}
	got := strings.Join(ScrubSecrets(in), " ")
	want := "PATH=/bin SSH_AUTH_SOCK=/tmp/ssh-agent.sock LANG=C.UTF-8"
	if got != want {
		t.Fatalf("ScrubSecrets = %q, want %q", got, want)
	}
}
