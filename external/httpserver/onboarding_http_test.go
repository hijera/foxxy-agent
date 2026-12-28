//go:build http

package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// onboardingStatusFor serves yml from a temp home and returns the decoded
// GET /foxxycode/onboarding/status body.
func onboardingStatusFor(t *testing.T, yml string) map[string]interface{} {
	t.Helper()
	home := t.TempDir()
	cfgPath := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadFromCLI(config.CLIPaths{Home: home, Config: cfgPath})
	if err != nil {
		t.Fatal(err)
	}
	runner := func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return "", nil
	}
	mgr := session.NewManager(cfg, noopSender{}, runner, slog.Default(), home, nil)
	srv := New(cfg, mgr, slog.Default(), home)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	res, err := http.Get(ts.URL + "/foxxycode/onboarding/status")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := ioReadAllClose(res.Body)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d body %s", res.StatusCode, string(b))
	}
	var body map[string]interface{}
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func missingKeysOf(body map[string]interface{}) []string {
	raw, _ := body["missing_api_keys"].([]interface{})
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out
}

// The agent's provider is keyed; a second provider saved without any key is
// listed for information but must not flip the picker gate. This is the
// "added openai in Settings, pressed Save, onboarding popped up" bug.
const onboardingKeyedAgentPlusKeylessYAML = `
providers:
  - name: neuraldeep
    type: neuraldeep
    api_key: "nd-test"
  - name: openai
    type: openai

models:
  - model: "neuraldeep/qwen3.6-35b-a3b"
    max_tokens: 4096

agent:
  model: "neuraldeep/qwen3.6-35b-a3b"
`

func TestOnboardingStatusKeylessSecondProviderKeepsAgentReady(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("NEURALDEEP_API_KEY", "")
	body := onboardingStatusFor(t, onboardingKeyedAgentPlusKeylessYAML)
	if body["has_agent_credentials"] != true {
		t.Fatalf("has_agent_credentials %v want true: %v", body["has_agent_credentials"], body)
	}
	if got := missingKeysOf(body); len(got) != 1 || got[0] != "openai" {
		t.Fatalf("missing_api_keys %v want [openai]", got)
	}
}

func TestOnboardingStatusEnvVarCountsAsCredential(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-from-env")
	t.Setenv("NEURALDEEP_API_KEY", "")
	body := onboardingStatusFor(t, onboardingKeyedAgentPlusKeylessYAML)
	if got := missingKeysOf(body); len(got) != 0 {
		t.Fatalf("missing_api_keys %v want none (OPENAI_API_KEY is set)", got)
	}
}

func TestOnboardingStatusAgentProviderWithoutCredentials(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	body := onboardingStatusFor(t, `
providers:
  - name: openai
    type: openai

models:
  - model: "openai/gpt-4o"
    max_tokens: 4096

agent:
  model: "openai/gpt-4o"
`)
	if body["has_agent_credentials"] != false {
		t.Fatalf("has_agent_credentials %v want false", body["has_agent_credentials"])
	}
	if body["has_agent_model"] != true {
		t.Fatalf("has_agent_model %v want true", body["has_agent_model"])
	}
	if body["has_configured_model"] != false {
		t.Fatalf("a keyless OpenAI placeholder is not configured: %v", body)
	}
}

func TestOnboardingDismissalIsScopedToHome(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	if err := saveOnboardingDismissal(first); err != nil {
		t.Fatal(err)
	}
	if !onboardingDismissed(first) || onboardingDismissed(second) {
		t.Fatal("only the first profile should have dismissed setup")
	}
}

func TestOnboardingStatusProviderSpaceBeforeSlash(t *testing.T) {
	body := onboardingStatusFor(t, `
providers:
  - name: demo
    type: openai
    api_key: demo-key
models:
  - model: "demo /gpt-4o"
agent:
  model: "demo /gpt-4o"
`)
	if body["has_configured_model"] != true || body["has_agent_credentials"] != true {
		t.Fatalf("provider resolution must match FindProvider: %v", body)
	}
}

func TestOnboardingStatusKeylessLocalModel(t *testing.T) {
	t.Setenv("LOCAL_API_KEY", "")
	body := onboardingStatusFor(t, `
providers:
  - name: local
    type: openai
    api_base: http://127.0.0.1:11434/v1
models:
  - model: local/llama3.2
`)
	if body["has_configured_model"] != true || body["has_agent_credentials"] != false {
		t.Fatalf("a local model needs no API key or default selection: %v", body)
	}
}

func TestOnboardingStatusKeylessEndpoints(t *testing.T) {
	t.Setenv("DEMO_API_KEY", "")
	for _, tc := range []struct {
		kind, base string
		want       bool
	}{
		{"openai", "bogus", false},
		{"openai", "https:///v1", false},
		{"openai", "ftp://server/v1", false},
		{"openai", "http://:11434/v1", false},
		{"openai", "http://localhost:65536/v1", false},
		{"openai", "https://api.openai.com/v1", false},
		{"openai", "https://API.OPENAI.COM.:443/other", false},
		{"anthropic", "https://api.anthropic.com/v1/", false},
		{"openai", "http://localhost:11434/v1", true},
		{"openai", "http://192.168.1.100:8080/v1", true},
		{"anthropic", "https://proxy.example/v1", true},
	} {
		t.Run(tc.base, func(t *testing.T) {
			var status onboardingStatusDTO
			status.inspectProviders(&config.Config{
				Providers: []config.ProviderConfig{{Name: "demo", Type: tc.kind, APIBase: tc.base}},
				Models:    []config.ModelEntry{{Model: "demo/model"}},
			})
			if status.HasConfiguredModel != tc.want {
				t.Fatalf("has_configured_model = %v, want %v", status.HasConfiguredModel, tc.want)
			}
		})
	}
}

func TestOnboardingStatusAgentModelNamesUnknownProvider(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	body := onboardingStatusFor(t, `
providers:
  - name: openai
    type: openai
    api_key: "sk-test"

agent:
  model: "ghost/gpt-4o"
`)
	if body["has_agent_credentials"] != false {
		t.Fatalf("has_agent_credentials %v want false for a provider that is not configured", body["has_agent_credentials"])
	}
	if body["has_configured_model"] != false {
		t.Fatalf("an unrelated key without a model must not count: %v", body)
	}
}

// api_key_command counts without being executed: a command that would fail
// loudly (and slowly) must never run on a status read.
func TestProviderHasCredentialsDoesNotRunKeyCommand(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("NEURALDEEP_API_KEY", "")
	home := t.TempDir()
	cases := []struct {
		name string
		p    config.ProviderConfig
		want bool
	}{
		{"literal key", config.ProviderConfig{Name: "openai", Type: "openai", APIKey: "sk-x"}, true},
		{"tilde placeholder", config.ProviderConfig{Name: "openai", Type: "openai", APIKey: "~"}, true},
		{"unexpanded reference", config.ProviderConfig{Name: "openai", Type: "openai", APIKey: "${MISSING}"}, true},
		{"key command", config.ProviderConfig{Name: "openai", Type: "openai", APIKeyCommand: "exit 1"}, true},
		{"nothing", config.ProviderConfig{Name: "openai", Type: "openai"}, false},
		{"neuraldeep without login", config.ProviderConfig{Name: "neuraldeep", Type: "neuraldeep"}, false},
	}
	for _, tc := range cases {
		if got := providerHasCredentials(home, tc.p, true); got != tc.want {
			t.Errorf("%s: providerHasCredentials = %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestOnboardingStatusCodexRequiresChatGPTLogin(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("OPENAI_API_KEY", "")
	for _, tc := range []struct {
		name, key, command, env string
		login                   bool
	}{
		{"literal key", "unused", "", "", false},
		{"key command", "", "exit 1", "", false},
		{"environment", "", "", "unused", false},
		{"stored login", "", "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DEMO_API_KEY", tc.env)
			home := t.TempDir()
			if tc.login {
				path := config.CodexAuthPath(home, "demo")
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(`{"auth_mode":"chatgpt","tokens":{"access_token":"test"}}`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cfg := &config.Config{
				Paths: config.Paths{Home: home},
				Providers: []config.ProviderConfig{
					{Name: "openai", Type: "openai"},
					{Name: "demo", Type: "codex", APIKey: tc.key, APIKeyCommand: tc.command},
				},
				Models: []config.ModelEntry{{Model: "openai/gpt-4o"}, {Model: "demo/model"}},
			}
			for _, model := range []string{"openai/gpt-4o", "demo/model"} {
				cfg.Agent.Model = model
				var status onboardingStatusDTO
				status.inspectProviders(cfg)
				if status.HasConfiguredModel != tc.login || status.HasAgentCredentials != (tc.login && model == "demo/model") {
					t.Errorf("agent.model = %s: has_configured_model = %v, has_agent_credentials = %v", model, status.HasConfiguredModel, status.HasAgentCredentials)
				}
			}
		})
	}
}

func TestProviderHasCredentialsStoredNeuralDeepLogin(t *testing.T) {
	t.Setenv("NEURALDEEP_API_KEY", "")
	home := t.TempDir()
	path := config.NeuralDeepAuthPath(home, "neuraldeep")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(llm.EnvNeuralDeepHubURL, "")
	const mirror = "https://api.neuraldeep.tech/v1"
	for _, tc := range []struct {
		name, base, hub, key string
		want                 bool
	}{
		{"default hub", "", "https://hub.neuraldeep.ru", "", true},
		{"mirror hub", mirror, "HTTPS://HUB.NEURALDEEP.TECH/", "", true},
		{"wrong hub for mirror", mirror, "https://hub.neuraldeep.ru", "", false},
		{"wrong hub for default", "", "https://hub.neuraldeep.tech", "", false},
		{"legacy login", mirror, "", "", true},
		{"explicit key", mirror, "https://hub.neuraldeep.ru", "nd-key", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(map[string]string{"api_key": "nd-hub-key", "hub": tc.hub})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			cfg := &config.Config{
				Paths:     config.Paths{Home: home},
				Providers: []config.ProviderConfig{{Name: "neuraldeep", Type: "neuraldeep", APIBase: tc.base, APIKey: tc.key}},
				Models:    []config.ModelEntry{{Model: "neuraldeep/model"}},
			}
			cfg.Agent.Model = "neuraldeep/model"
			var status onboardingStatusDTO
			status.inspectProviders(cfg)
			if status.HasConfiguredModel != tc.want || status.HasAgentCredentials != tc.want {
				t.Fatalf("want configured and authenticated = %v, got %+v", tc.want, status)
			}
		})
	}
}

func TestProviderHasCredentialsStoredDevinLogin(t *testing.T) {
	t.Setenv("DEVIN_API_KEY", "")
	home := t.TempDir()
	path := config.DevinAuthPath(home, "devin")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"session_token":"test-session"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !providerHasCredentials(home, config.ProviderConfig{Name: "devin", Type: "devin"}, false) {
		t.Fatal("a stored Devin login must count as a credential")
	}
}
