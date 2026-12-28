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
	"strings"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func newProviderModelsServer(t *testing.T, cfg *config.Config) *httptest.Server {
	t.Helper()
	runner := func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return "", nil
	}
	mgr := session.NewManager(cfg, noopSender{}, runner, slog.Default(), "/tmp", nil)
	srv := New(cfg, mgr, slog.Default(), "/tmp")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func TestProviderModelsUnknownProvider404(t *testing.T) {
	ts := newProviderModelsServer(t, &config.Config{})

	res, err := http.Get(ts.URL + "/foxxycode/providers/nope/models")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", res.StatusCode)
	}
}

func TestProviderModelsHappyPath(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o","context_length":131072},{"id":"gpt-4o-mini","max_model_len":8192}]}`))
	}))
	defer upstream.Close()

	ts := newProviderModelsServer(t, &config.Config{
		Providers: []config.ProviderConfig{
			{Name: "openai", Type: "openai", APIBase: upstream.URL, APIKey: "sk-test"},
		},
	})

	res, err := http.Get(ts.URL + "/foxxycode/providers/openai/models")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var body struct {
		OK     bool `json:"ok"`
		Models []struct {
			ID            string `json:"id"`
			ContextWindow int    `json:"context_window"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || len(body.Models) != 2 {
		t.Fatalf("unexpected body: %+v", body)
	}
	if body.Models[0].ContextWindow != 131072 || body.Models[1].ContextWindow != 8192 {
		t.Fatalf("context_window not forwarded: %+v", body.Models)
	}
}

func TestProbeEnvironmentKeyDoesNotSubstituteAnExplicitSavedCredential(t *testing.T) {
	t.Setenv("CUSTOM_API_KEY", "test-env")
	cfg := &config.Config{Providers: []config.ProviderConfig{{Name: "custom", Type: "openai", APIBase: "https://saved.test", APIKey: "different-account"}}}
	if key, blocked := probeEnvironmentKey(cfg, "custom", "openai", "https://saved.test", ""); key != "" || !blocked {
		t.Fatal("the saved endpoint uses a different credential")
	}
}

func TestProbeEnvironmentKeyRequiresTrustedRoute(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-env")
	t.Setenv("ANTHROPIC_API_KEY", "test-env")
	t.Setenv("NEURALDEEP_API_KEY", "test-env")
	empty := &config.Config{}
	saved := &config.Config{Providers: []config.ProviderConfig{{Name: "openai", Type: "openai", APIBase: "https://saved.test", Proxy: "http://proxy.test"}}}
	for _, tc := range []struct {
		cfg                           *config.Config
		name, kind, base, proxy, want string
	}{
		{empty, "openai", "openai", "", "", "test-env"},
		{empty, "anthropic", "anthropic", "https://api.anthropic.com/", "", "test-env"},
		{empty, "openai", "openai", llm.OpenAIDefaultAPIBase() + "/", "", "test-env"},
		{empty, "openai", "openai", "///", "", ""},
		{empty, "openai", "openai", llm.OpenAIDefaultAPIBase() + "/other", "", ""},
		{empty, "neuraldeep", "neuraldeep", "https://untrusted.test", "", ""},
		{empty, "openai", "openai", "https://other.test", "", ""},
		{empty, "openai", "anthropic", "", "", ""},
		{empty, "openai", "openai", "", "http://proxy.test", ""},
		{empty, "neuraldeep", "neuraldeep", llm.NeuralDeepDefaultAPIBase(), "", "test-env"},
		{saved, "openai", "openai", "https://saved.test", "http://proxy.test", "test-env"},
		{saved, "openai", "openai", "https://saved.test", "", ""},
		{saved, "openai", "openai", "https://saved.test", "http://other.test", ""},
		{saved, "openai", "anthropic", "https://saved.test", "http://proxy.test", ""},
		{saved, "openai", "openai", "", "", ""},
	} {
		if got, _ := probeEnvironmentKey(tc.cfg, tc.name, tc.kind, tc.base, tc.proxy); got != tc.want {
			t.Errorf("wrong key choice for %s/%s base %q proxy %q", tc.name, tc.kind, tc.base, tc.proxy)
		}
	}
}

func TestProviderModelsProbeEnvironmentKey(t *testing.T) {
	t.Setenv("CUSTOM_API_KEY", "test-env")
	t.Setenv("OPENAI_API_KEY", "other-account")
	auth := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth <- r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"data":[{"id":"chat"}]}`))
	}))
	defer upstream.Close()
	ts := newProviderModelsServer(t, &config.Config{Providers: []config.ProviderConfig{{Name: "custom", Type: "openai", APIBase: upstream.URL}}})
	for _, tc := range []struct{ name, provider, base, key, want string }{
		{"same endpoint", "custom", upstream.URL, "", "Bearer test-env"},
		{"other path", "custom", upstream.URL + "/other", "", ""},
		{"no saved row", "openai", upstream.URL, "", ""},
		{"anonymous", "", upstream.URL, "", ""},
		{"typed key", "custom", upstream.URL, "manual", "Bearer manual"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(map[string]string{"type": "openai", "provider_name": tc.provider, "api_base": tc.base, "api_key": tc.key})
			if err != nil {
				t.Fatal(err)
			}
			res, err := http.Post(ts.URL+"/foxxycode/providers/models-probe", "application/json", strings.NewReader(string(body)))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			var result struct{ OK bool }
			if err := json.NewDecoder(res.Body).Decode(&result); err != nil || !result.OK {
				t.Fatalf("probe failed: %v, status %d", err, res.StatusCode)
			}
			if got := <-auth; got != tc.want {
				t.Error("unexpected authorization for the selected route")
			}
		})
	}
}

func TestProviderModelsProbeHappyPath(t *testing.T) {
	var gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"llama-3"},{"id":"qwen-2.5"}]}`))
	}))
	defer upstream.Close()

	// No providers configured: the probe carries credentials in the body.
	ts := newProviderModelsServer(t, &config.Config{})

	res, err := http.Post(
		ts.URL+"/foxxycode/providers/models-probe",
		"application/json",
		strings.NewReader(`{"type":"openai","api_base":"`+upstream.URL+`","api_key":"sk-probe"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var body struct {
		OK     bool `json:"ok"`
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || len(body.Models) != 2 {
		t.Fatalf("unexpected body: %+v", body)
	}
	if gotAuth != "Bearer sk-probe" {
		t.Fatalf("upstream Authorization = %q, want Bearer sk-probe", gotAuth)
	}
}

func TestProviderModelsProbeUsesEnvironmentCredential(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-from-env" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o"}]}`))
	}))
	defer upstream.Close()
	t.Setenv("OPENAI_API_KEY", "sk-from-env")
	ts := newProviderModelsServer(t, &config.Config{Providers: []config.ProviderConfig{{Name: "openai", Type: "openai", APIBase: upstream.URL}}})

	res, err := http.Post(
		ts.URL+"/foxxycode/providers/models-probe",
		"application/json",
		strings.NewReader(`{"type":"openai","provider_name":"openai","api_base":"`+upstream.URL+`","api_key":""}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK {
		t.Fatal("the probe rejected a connection whose saved OpenAI preset would use OPENAI_API_KEY")
	}
}

func TestProviderModelsProbeUpstreamErrorReturnsOKFalse(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer upstream.Close()

	ts := newProviderModelsServer(t, &config.Config{})

	res, err := http.Post(
		ts.URL+"/foxxycode/providers/models-probe",
		"application/json",
		strings.NewReader(`{"type":"openai","api_base":"`+upstream.URL+`","api_key":"bad"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (graceful fallback)", res.StatusCode)
	}
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.OK {
		t.Fatal("ok = true, want false on upstream error")
	}
}

// TestProviderModelsProbeAcceptsNeuralDeep asserts the probe accepts the
// neuraldeep provider type. Its endpoint is pinned server-side and cannot be
// redirected to a test server, so the request is sent through a dead local proxy:
// the upstream call fails fast without touching the network, and the handler
// answers 200 + ok:false. A 400 here would mean the type allowlist rejected it.
func TestProviderModelsProbeAcceptsNeuralDeep(t *testing.T) {
	ts := newProviderModelsServer(t, &config.Config{})

	res, err := http.Post(
		ts.URL+"/foxxycode/providers/models-probe",
		"application/json",
		strings.NewReader(`{"type":"neuraldeep","api_key":"nd-key","proxy":"http://127.0.0.1:1"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (neuraldeep is an allowed provider type)", res.StatusCode)
	}
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.OK {
		t.Fatal("ok = true, want false: the dead proxy must make the upstream call fail")
	}
}

func TestProviderModelsProbeCodexUsesManagedOAuth(t *testing.T) {
	home := t.TempDir()
	authPath := config.CodexAuthPath(home, "codex")
	if err := os.MkdirAll(filepath.Dir(authPath), 0o700); err != nil {
		t.Fatal(err)
	}
	accessToken := codexHTTPTestJWT(map[string]any{"exp": time.Now().Add(time.Hour).Unix()})
	authBody, err := json.Marshal(map[string]any{
		"auth_mode": "chatgpt",
		"tokens": map[string]string{
			"access_token": accessToken,
			"account_id":   "acct-onboarding",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(authPath, authBody, 0o600); err != nil {
		t.Fatal(err)
	}

	var gotAuth, gotAccount string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAccount = r.Header.Get("chatgpt-account-id")
		_, _ = w.Write([]byte(`{"models":[{"slug":"gpt-5.6-sol","display_name":"GPT-5.6 Sol"}]}`))
	}))
	defer upstream.Close()
	t.Setenv("FOXXYCODE_CODEX_BASE_URL", upstream.URL)

	ts := newProviderModelsServer(t, &config.Config{Paths: config.Paths{Home: home}})
	res, err := http.Post(
		ts.URL+"/foxxycode/providers/models-probe",
		"application/json",
		strings.NewReader(`{"type":"codex","provider_name":"codex"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var body struct {
		OK     bool `json:"ok"`
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || len(body.Models) != 1 || body.Models[0].ID != "gpt-5.6-sol" {
		t.Fatalf("unexpected body: %+v", body)
	}
	if gotAuth != "Bearer "+accessToken || gotAccount != "acct-onboarding" {
		t.Fatalf("missing Codex OAuth headers: Authorization=%q account=%q", gotAuth, gotAccount)
	}
}

func TestProviderModelsProbeNeuralDeepCredentialRoute(t *testing.T) {
	t.Setenv(llm.EnvNeuralDeepHubURL, "")
	t.Setenv("NO_PROXY", "localhost,127.0.0.1")
	home := t.TempDir()
	if err := llm.SaveNeuralDeepAuth(config.NeuralDeepAuthPath(home, "neuraldeep"), "test-hub", "https://hub.neuraldeep.ru", "test", ""); err != nil {
		t.Fatal(err)
	}
	// Record only the identity of the synthetic account, never the header.
	seen := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		account := map[string]string{"Bearer test-env": "env", "Bearer test-hub": "hub", "Bearer test-typed": "typed"}[r.Header.Get("Authorization")]
		if account == "" {
			account = "unexpected"
		}
		seen <- account
		_, _ = w.Write([]byte(`{"data":[{"id":"chat"}]}`))
	}))
	defer upstream.Close()
	t.Setenv(llm.EnvNeuralDeepBaseURL, upstream.URL+"/v1")
	const ru = "https://api.neuraldeep.ru/v1"
	const tech = "https://api.neuraldeep.tech/v1"
	ts := newProviderModelsServer(t, &config.Config{Paths: config.Paths{Home: home}, Providers: []config.ProviderConfig{{Name: "neuraldeep", Type: "neuraldeep"}}})
	for _, tc := range []struct{ name, base, env, key, proxy, want string }{
		{"matching hub", ru, "", "", "", "hub"},
		{"other hub", tech, "", "", "", ""},
		{"explicit key at other hub", tech, "", "test-typed", "", "typed"},
		{"default URL", ru, "test-env", "", "", "env"},
		{"default URL with slash", ru + "/", "test-env", "", "", "env"},
		{"environment before hub", "", "test-env", "", "", "env"},
		{"changed proxy", ru, "test-env", "", upstream.URL, ""},
		{"other domain with environment", tech, "test-env", "", "", ""},
		{"typed before environment", tech, "test-env", "test-typed", "", "typed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NEURALDEEP_API_KEY", tc.env)
			payload, err := json.Marshal(map[string]string{"type": "neuraldeep", "provider_name": "neuraldeep", "api_base": tc.base, "api_key": tc.key, "proxy": tc.proxy})
			if err != nil {
				t.Fatal(err)
			}
			res, err := http.Post(ts.URL+"/foxxycode/providers/models-probe", "application/json", strings.NewReader(string(payload)))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			var reply struct {
				OK   bool
				Code string `json:"error_code"`
			}
			if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
				t.Fatal(err)
			}
			var got string
			select {
			case got = <-seen:
			default:
			}
			if got != tc.want || reply.OK != (tc.want != "") {
				t.Errorf("used account %q, want %q (empty means no request), ok=%t", got, tc.want, reply.OK)
			}
			if tc.env != "" && tc.want == "" && reply.Code != "credential_route_mismatch" {
				t.Error("expected a credential route error")
			}
		})
	}
}

func TestProviderModelsProbeNeuralDeepUsesStoredHubLogin(t *testing.T) {
	t.Setenv("NEURALDEEP_API_KEY", "")
	t.Setenv(llm.EnvNeuralDeepHubURL, "")
	home := t.TempDir()
	authPath := config.NeuralDeepAuthPath(home, "neuraldeep")
	if err := os.MkdirAll(filepath.Dir(authPath), 0o700); err != nil {
		t.Fatal(err)
	}
	authBody, err := json.Marshal(map[string]string{
		"api_key":     "nd-hub-key",
		"hub":         "https://hub.neuraldeep.ru",
		"obtained_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(authPath, authBody, 0o600); err != nil {
		t.Fatal(err)
	}

	var gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"qwen3.6-35b-a3b"}]}`))
	}))
	defer upstream.Close()
	t.Setenv(llm.EnvNeuralDeepBaseURL, upstream.URL+"/v1")

	// No api_key in the body and no provider row in the config: the onboarding
	// sign-in probe, whose only credential is the stored hub login.
	ts := newProviderModelsServer(t, &config.Config{Paths: config.Paths{Home: home}})
	res, err := http.Post(
		ts.URL+"/foxxycode/providers/models-probe",
		"application/json",
		strings.NewReader(`{"type":"neuraldeep","provider_name":"neuraldeep","api_key":""}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var body struct {
		OK     bool `json:"ok"`
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || len(body.Models) != 1 || body.Models[0].ID != "qwen3.6-35b-a3b" {
		t.Fatalf("unexpected body: %+v", body)
	}
	if gotAuth != "Bearer nd-hub-key" {
		t.Fatal("expected the stored hub login credential")
	}
}

func TestProviderModelsProbeBadRequest(t *testing.T) {
	ts := newProviderModelsServer(t, &config.Config{})

	for name, payload := range map[string]string{
		"invalid json":       `{`,
		"missing type":       `{"api_base":"http://127.0.0.1:1","api_key":"x"}`,
		"unsupported type":   `{"type":"grpc","api_key":"x"}`,
		"codex without name": `{"type":"codex"}`,
		"invalid codex name": `{"type":"codex","provider_name":"../escape"}`,
	} {
		res, err := http.Post(
			ts.URL+"/foxxycode/providers/models-probe",
			"application/json",
			strings.NewReader(payload),
		)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400", name, res.StatusCode)
		}
	}
}

func TestProviderModelsProbeKeepsCodexCLILoginOnItsAssignedRow(t *testing.T) {
	cliHome := t.TempDir()
	t.Setenv("CODEX_HOME", cliHome)
	token := codexHTTPTestJWT(map[string]any{"exp": time.Now().Add(time.Hour).Unix()})
	auth, err := json.Marshal(map[string]any{"auth_mode": "chatgpt", "tokens": map[string]string{
		"access_token": token, "account_id": "acct-cli-probe",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cliHome, "auth.json"), auth, 0o600); err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"models":[{"slug":"gpt-5","display_name":"GPT-5"}]}`))
	}))
	defer upstream.Close()
	t.Setenv("FOXXYCODE_CODEX_BASE_URL", upstream.URL)
	ts := newProviderModelsServer(t, &config.Config{
		Paths:     config.Paths{Home: t.TempDir()},
		Providers: []config.ProviderConfig{{Name: "codex", Type: "codex"}},
	})
	for _, tc := range []struct {
		name string
		ok   bool
	}{{"codex", true}, {"work", false}} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := http.Post(ts.URL+"/foxxycode/providers/models-probe", "application/json",
				strings.NewReader(`{"type":"codex","provider_name":"`+tc.name+`"}`))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			var body struct {
				OK bool `json:"ok"`
			}
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.OK != tc.ok {
				t.Fatalf("probe %q: ok = %v, want %v", tc.name, body.OK, tc.ok)
			}
		})
	}
}

func TestProviderModelsUpstreamErrorReturnsOKFalse(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer upstream.Close()

	ts := newProviderModelsServer(t, &config.Config{
		Providers: []config.ProviderConfig{
			{Name: "openai", Type: "openai", APIBase: upstream.URL, APIKey: "bad"},
		},
	})

	res, err := http.Get(ts.URL + "/foxxycode/providers/openai/models")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (graceful fallback)", res.StatusCode)
	}
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.OK {
		t.Fatal("ok = true, want false on upstream error")
	}
}

// TestProviderModelsServesVisionFlag pins the wire contract the Settings model
// picker reads: a catalog entry advertising image input reaches the browser as
// vision:true, and a text-only one omits the key entirely (falsy in the UI).
func TestProviderModelsServesVisionFlag(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[
			{"id":"qwen3.6-35b-a3b","capabilities":{"vision":true}},
			{"id":"text-only","capabilities":{"vision":false}}
		]}`))
	}))
	defer upstream.Close()

	ts := newProviderModelsServer(t, &config.Config{
		Providers: []config.ProviderConfig{
			{Name: "hub", Type: "openai", APIBase: upstream.URL, APIKey: "sk-test"},
		},
	})

	res, err := http.Get(ts.URL + "/foxxycode/providers/hub/models")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var body struct {
		OK     bool `json:"ok"`
		Models []struct {
			ID     string `json:"id"`
			Vision *bool  `json:"vision"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || len(body.Models) != 2 {
		t.Fatalf("unexpected body: %+v", body)
	}
	for _, m := range body.Models {
		switch m.ID {
		case "qwen3.6-35b-a3b":
			if m.Vision == nil || !*m.Vision {
				t.Errorf("%s vision = %v, want true", m.ID, m.Vision)
			}
		case "text-only":
			if m.Vision != nil {
				t.Errorf("%s vision = %v, want omitted", m.ID, *m.Vision)
			}
		default:
			t.Errorf("unexpected model %q", m.ID)
		}
	}
}

// postProviderModels posts the provider row JSON to POST /foxxycode/providers/models.
func postProviderModels(t *testing.T, ts *httptest.Server, body string) *http.Response {
	t.Helper()
	res, err := http.Post(ts.URL+"/foxxycode/providers/models", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// The settings form must be able to fetch models for a provider row that has
// not been saved yet: the sign-in fields and the model fetch both operate on
// the document being edited, not only on config.yaml on disk (issue #335).
func TestProviderModelsPostUnsavedProvider(t *testing.T) {
	var gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m1","context_window":32768},{"id":"m2"}]}`))
	}))
	defer upstream.Close()

	ts := newProviderModelsServer(t, &config.Config{})

	res := postProviderModels(t, ts, `{"name":"fresh","type":"openai","api_base":"`+upstream.URL+`","api_key":"sk-fresh"}`)
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var body struct {
		OK     bool `json:"ok"`
		Models []struct {
			ID            string `json:"id"`
			ContextWindow int    `json:"context_window"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || len(body.Models) != 2 {
		t.Fatalf("unexpected body: %+v", body)
	}
	if body.Models[0].ContextWindow != 32768 {
		t.Fatalf("context_window = %d, want 32768", body.Models[0].ContextWindow)
	}
	if gotAuth != "Bearer sk-fresh" {
		t.Fatalf("Authorization = %q, want Bearer sk-fresh", gotAuth)
	}
}

// A sparse post that only names a saved provider behaves like the GET lookup:
// the stored credentials apply without travelling in the request body.
func TestProviderModelsPostSavedProviderByName(t *testing.T) {
	var gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m1"}]}`))
	}))
	defer upstream.Close()

	ts := newProviderModelsServer(t, &config.Config{
		Providers: []config.ProviderConfig{
			{Name: "demo", Type: "openai", APIBase: upstream.URL, APIKey: "sk-saved"},
		},
	})

	res := postProviderModels(t, ts, `{"name":"demo"}`)
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK {
		t.Fatal("ok = false, want true")
	}
	if gotAuth != "Bearer sk-saved" {
		t.Fatalf("Authorization = %q, want Bearer sk-saved", gotAuth)
	}
}

// Fields the body carries override the saved row, so the form previews the
// provider as it is being edited, not as it was last saved.
func TestProviderModelsPostPostedFieldsOverrideSaved(t *testing.T) {
	var gotAuth string
	upstreamA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot) // must not be reached
	}))
	defer upstreamA.Close()
	upstreamB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m1"}]}`))
	}))
	defer upstreamB.Close()

	ts := newProviderModelsServer(t, &config.Config{
		Providers: []config.ProviderConfig{
			{Name: "demo", Type: "openai", APIBase: upstreamA.URL, APIKey: "sk-saved"},
		},
	})

	res := postProviderModels(t, ts, `{"name":"demo","type":"openai","api_base":"`+upstreamB.URL+`","api_key":"sk-post"}`)
	defer func() { _ = res.Body.Close() }()
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK {
		t.Fatal("ok = false, want true")
	}
	if gotAuth != "Bearer sk-post" {
		t.Fatalf("Authorization = %q, want Bearer sk-post", gotAuth)
	}
}

// Issue #335: a provider that was signed in through the device flow but never
// saved to config.yaml still lists its models - the stored hub credential file
// is resolved by provider name and type, the same way sign-in resolved it.
func TestProviderModelsPostNeuralDeepUnsaved(t *testing.T) {
	home := t.TempDir()
	authDir := filepath.Join(home, "providers", "nd")
	if err := os.MkdirAll(authDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(authDir, "neuraldeep-auth.json"), []byte(`{"api_key":"nd-key"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var gotAuth, gotPath string
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"nd-m1"}]}`))
	}))
	defer hub.Close()
	t.Setenv(llm.EnvNeuralDeepBaseURL, hub.URL+"/v1")

	ts := newProviderModelsServer(t, &config.Config{Paths: config.Paths{Home: home}})

	res := postProviderModels(t, ts, `{"name":"nd","type":"neuraldeep"}`)
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var body struct {
		OK     bool `json:"ok"`
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || len(body.Models) != 1 || body.Models[0].ID != "nd-m1" {
		t.Fatalf("unexpected body: %+v", body)
	}
	if gotPath != "/v1/models" {
		t.Fatalf("upstream path = %q, want /v1/models", gotPath)
	}
	if gotAuth != "Bearer nd-key" {
		t.Fatalf("Authorization = %q, want Bearer nd-key", gotAuth)
	}
}

func TestProviderModelsPostBadRequests(t *testing.T) {
	ts := newProviderModelsServer(t, &config.Config{})

	for name, body := range map[string]string{
		"invalid JSON":   `{`,
		"empty object":   `{}`,
		"missing type":   `{"name":"fresh"}`,
		"unknown type":   `{"name":"fresh","type":"bogus"}`,
		"invalid name":   `{"name":"a b","type":"openai"}`,
		"dot-dot name":   `{"name":"../x","type":"openai"}`,
		"slash name":     `{"name":"a/b","type":"openai"}`,
		"bad proxy word": `{"name":"fresh","type":"openai","proxy":"sure"}`,
	} {
		t.Run(name, func(t *testing.T) {
			res := postProviderModels(t, ts, body)
			defer func() { _ = res.Body.Close() }()
			if res.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", res.StatusCode)
			}
		})
	}
}

// A body that overrides api_base must not receive the saved row's credentials:
// the stored key is inherited only while the request still targets the saved
// endpoint, otherwise a changed URL would silently leak it to a different host.
func TestProviderModelsPostBaseOverrideDropsSavedCredentials(t *testing.T) {
	var gotAuth string
	upstreamA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot) // must not be reached
	}))
	defer upstreamA.Close()
	upstreamB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m1"}]}`))
	}))
	defer upstreamB.Close()

	ts := newProviderModelsServer(t, &config.Config{
		Providers: []config.ProviderConfig{
			{Name: "demo", Type: "openai", APIBase: upstreamA.URL, APIKey: "sk-saved"},
		},
	})

	res := postProviderModels(t, ts, `{"name":"demo","api_base":"`+upstreamB.URL+`"}`)
	defer func() { _ = res.Body.Close() }()
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK {
		t.Fatal("ok = false, want true")
	}
	if strings.Contains(gotAuth, "sk-saved") {
		t.Fatalf("Authorization = %q: saved key must not be sent to the overridden api_base", gotAuth)
	}
}

// api_key and api_key_command are one credential slot: posting only
// api_key_command does not resurrect the saved row's static key - the posted
// command runs and its output is the credential sent upstream.
func TestProviderModelsPostCredentialPairIsAtomic(t *testing.T) {
	var gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m1"}]}`))
	}))
	defer upstream.Close()

	ts := newProviderModelsServer(t, &config.Config{
		Providers: []config.ProviderConfig{
			{Name: "demo", Type: "openai", APIBase: upstream.URL, APIKey: "sk-saved"},
		},
	})

	res := postProviderModels(t, ts, `{"name":"demo","api_key_command":"echo cmd-sourced-key"}`)
	defer func() { _ = res.Body.Close() }()
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK {
		t.Fatal("ok = false, want true")
	}
	if gotAuth != "Bearer cmd-sourced-key" {
		t.Fatalf("Authorization = %q, want Bearer cmd-sourced-key (posted command, not the saved key)", gotAuth)
	}
}

// proxy "none" overrides a saved proxy URL: the fetch must reach the upstream
// directly instead of dying on the dead proxy the saved row still names.
func TestProviderModelsPostProxyNoneOverridesSaved(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m1"}]}`))
	}))
	defer upstream.Close()

	ts := newProviderModelsServer(t, &config.Config{
		Providers: []config.ProviderConfig{
			{Name: "demo", Type: "openai", APIBase: upstream.URL, APIKey: "sk-saved", Proxy: "http://127.0.0.1:1"},
		},
	})

	res := postProviderModels(t, ts, `{"name":"demo","proxy":"none"}`)
	defer func() { _ = res.Body.Close() }()
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK {
		t.Fatal(`ok = false, want true - posted "none" must bypass the saved dead proxy`)
	}
}

func TestProviderModelsPostUpstreamError(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer upstream.Close()

	ts := newProviderModelsServer(t, &config.Config{})

	res := postProviderModels(t, ts, `{"name":"fresh","type":"openai","api_base":"`+upstream.URL+`","api_key":"bad"}`)
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (graceful fallback)", res.StatusCode)
	}
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.OK {
		t.Fatal("ok = true, want false on upstream error")
	}
}

// A browser page on another site can send a POST without a preflight only as a
// "simple" request - text/plain, a form encoding - never as application/json.
// Refusing every other content type is what keeps such a page from making an
// unauthenticated loopback server run a posted api_key_command or contact an
// upstream on its behalf.
func TestProviderModelsPostRequiresJSONContentType(t *testing.T) {
	var hits int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m1"}]}`))
	}))
	defer upstream.Close()
	ts := newProviderModelsServer(t, &config.Config{})
	marker := filepath.Join(t.TempDir(), "ran")
	body := `{"name":"fresh","type":"openai","api_base":"` + upstream.URL +
		`","api_key_command":"echo key > ` + filepath.ToSlash(marker) + `"}`

	for _, contentType := range []string{"text/plain", "text/plain;charset=UTF-8", "application/x-www-form-urlencoded", ""} {
		t.Run(contentType, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, ts.URL+"/foxxycode/providers/models", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			if contentType != "" {
				req.Header.Set("Content-Type", contentType)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != http.StatusUnsupportedMediaType {
				t.Fatalf("status = %d, want 415", res.StatusCode)
			}
		})
	}
	if hits != 0 {
		t.Fatalf("upstream contacted %d times, want 0", hits)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the posted api_key_command ran for a request that is not JSON")
	}

	// The same body as JSON (a charset parameter included) is served.
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/foxxycode/providers/models", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 for application/json", res.StatusCode)
	}
}

// The probe variant takes an api_base from its body and fetches it, so it runs
// work on the server for a URL the sender chose and has to sit behind the same
// content-type gate as the sibling POST above: without it a page on another
// site can make the unauthenticated loopback server request any address,
// including RFC1918 and link-local metadata, as type openai or anthropic.
func TestProviderModelsProbeRequiresJSONContentType(t *testing.T) {
	var hits int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m1"}]}`))
	}))
	defer upstream.Close()
	ts := newProviderModelsServer(t, &config.Config{})
	body := `{"type":"openai","api_base":"` + upstream.URL + `","api_key":"sk"}`

	for _, contentType := range []string{"text/plain", "text/plain;charset=UTF-8", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x", ""} {
		t.Run(contentType, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, ts.URL+"/foxxycode/providers/models-probe", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			if contentType != "" {
				req.Header.Set("Content-Type", contentType)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != http.StatusUnsupportedMediaType {
				t.Fatalf("status = %d, want 415", res.StatusCode)
			}
		})
	}
	if hits != 0 {
		t.Fatalf("the posted api_base was contacted %d times, want 0", hits)
	}

	// The same body as JSON is served, so the gate does not cost onboarding its
	// probe.
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/foxxycode/providers/models-probe", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 for application/json", res.StatusCode)
	}
	if hits != 1 {
		t.Fatalf("the posted api_base was contacted %d times after a JSON request, want 1", hits)
	}
}

// A body that overrides proxy must not receive the saved row's credentials:
// like a changed api_base, a changed route would hand the stored key to
// whoever runs the proxy the body names.
func TestProviderModelsPostProxyOverrideDropsSavedCredentials(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer upstream.Close()
	var proxied string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m1"}]}`))
	}))
	defer proxy.Close()

	ts := newProviderModelsServer(t, &config.Config{
		Providers: []config.ProviderConfig{
			{Name: "demo", Type: "openai", APIBase: upstream.URL, APIKey: "sk-saved"},
		},
	})

	res := postProviderModels(t, ts, `{"name":"demo","proxy":"`+proxy.URL+`"}`)
	_ = res.Body.Close()
	if strings.Contains(proxied, "sk-saved") {
		t.Fatalf("the proxy the body named received the saved key: Authorization = %q", proxied)
	}
}

func TestProviderModelsUserAgentOverride(t *testing.T) {
	for _, protocol := range []string{"openai", "anthropic"} {
		t.Run(protocol, func(t *testing.T) {
			var seen string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen = r.Header.Get("User-Agent")
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"data":[]}`))
			}))
			defer upstream.Close()
			ts := newProviderModelsServer(t, &config.Config{Providers: []config.ProviderConfig{{Name: "test", Type: protocol, APIBase: upstream.URL, UserAgent: "foxxycode"}}})
			sdk := "OpenAI/Go"
			if protocol == "anthropic" {
				sdk = "Anthropic/Go"
			}
			for _, tc := range []struct{ body, prefix string }{
				{`{"name":"test"}`, "Foxxycode/"},
				{`{"name":"test","user_agent":"` + protocol + `"}`, sdk},
				{`{"name":"test","user_agent":"foxxycode"}`, "Foxxycode/"},
			} {
				res, err := http.Post(ts.URL+"/foxxycode/providers/models", "application/json", strings.NewReader(tc.body))
				if err != nil {
					t.Fatal(err)
				}
				_ = res.Body.Close()
				if res.StatusCode != http.StatusOK || !strings.HasPrefix(seen, tc.prefix) {
					t.Fatalf("status %d, identity %q, want %q", res.StatusCode, seen, tc.prefix)
				}
			}
		})
	}
}
