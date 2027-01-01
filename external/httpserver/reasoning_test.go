//go:build http

package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/remote"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func reasoningHTTPConfig() *config.Config {
	return &config.Config{
		Agent: config.Agent{Model: "openai/gpt-5"},
		Providers: []config.ProviderConfig{
			{Name: "openai", Type: "openai"},
			{Name: "neuraldeep", Type: "neuraldeep"},
		},
		Models: []config.ModelEntry{
			{Model: "openai/gpt-5", MaxTokens: 100, ReasoningDefault: "medium"},
			{Model: "openai/gpt-4o", MaxTokens: 100},
			{Model: "neuraldeep/qwen3.6-35b-a3b", MaxTokens: 100},
			{Model: "neuraldeep/qwen3.8-27b", MaxTokens: 100, AllowReasoningOff: true},
			{Model: "neuraldeep/gpt-oss-120b", MaxTokens: 100},
		},
	}
}

func TestGETModelsReasoningLevels(t *testing.T) {
	cfg := reasoningHTTPConfig()
	runner := func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return "", nil
	}
	mgr := session.NewManager(cfg, noopSender{}, runner, slog.Default(), "/tmp", nil)
	srv := New(cfg, mgr, slog.Default(), "/tmp")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	res, err := http.Get(ts.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var body struct {
		Data []struct {
			ID               string   `json:"id"`
			ReasoningLevels  []string `json:"reasoning_levels"`
			ReasoningDefault string   `json:"reasoning_default"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	got := map[string]struct {
		levels []string
		deflt  string
	}{}
	for _, d := range body.Data {
		got[d.ID] = struct {
			levels []string
			deflt  string
		}{d.ReasoningLevels, d.ReasoningDefault}
	}
	if !reflect.DeepEqual(got["openai/gpt-5"].levels, []string{"minimal", "low", "medium", "high"}) {
		t.Errorf("gpt-5 reasoning_levels = %v", got["openai/gpt-5"].levels)
	}
	if got["openai/gpt-5"].deflt != "medium" {
		t.Errorf("gpt-5 reasoning_default = %q, want medium", got["openai/gpt-5"].deflt)
	}
	if len(got["openai/gpt-4o"].levels) != 0 {
		t.Errorf("gpt-4o reasoning_levels = %v, want empty", got["openai/gpt-4o"].levels)
	}
	// The normal tiers are auto-detected, but Off is a per-model opt-in.
	if !reflect.DeepEqual(got["neuraldeep/qwen3.6-35b-a3b"].levels, []string{"low", "medium", "high"}) {
		t.Errorf("qwen3.6 reasoning_levels = %v", got["neuraldeep/qwen3.6-35b-a3b"].levels)
	}
	if !reflect.DeepEqual(got["neuraldeep/qwen3.8-27b"].levels, []string{"low", "medium", "high", "off"}) {
		t.Errorf("enabled qwen reasoning_levels = %v", got["neuraldeep/qwen3.8-27b"].levels)
	}
	if !reflect.DeepEqual(got["neuraldeep/gpt-oss-120b"].levels, []string{"low", "medium", "high"}) {
		t.Errorf("gpt-oss reasoning_levels = %v", got["neuraldeep/gpt-oss-120b"].levels)
	}
}

func TestProfileMetadataPatchReasoning(t *testing.T) {
	cfg := reasoningHTTPConfig()
	runner := func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return "", nil
	}
	mgr := session.NewManager(cfg, noopSender{}, runner, slog.Default(), "/tmp", nil)
	st, err := mgr.EnsureHTTPSession(context.Background(), "sess-reasoning", "/tmp")
	if err != nil {
		t.Fatal(err)
	}

	// Valid level for the selected model is applied.
	if err := applyProfileSettings(context.Background(), mgr, st, "sess-reasoning", "", json.RawMessage(`{"model":"openai/gpt-5","reasoning":"high"}`)); err != nil {
		t.Fatalf("patch: %v", err)
	}
	if got := st.GetSelectedReasoning(); got != "high" {
		t.Errorf("selected reasoning = %q, want high", got)
	}

	// Invalid level is rejected.
	if err := applyProfileSettings(context.Background(), mgr, st, "sess-reasoning", "", json.RawMessage(`{"reasoning":"bogus"}`)); err == nil {
		t.Error("expected error for invalid reasoning level")
	}

	// A level not supported by the current model is rejected (minimal not valid for gpt-4o).
	if err := applyProfileSettings(context.Background(), mgr, st, "sess-reasoning", "", json.RawMessage(`{"model":"openai/gpt-4o","reasoning":"high"}`)); err == nil {
		t.Error("expected error for reasoning on non-reasoning model")
	}

	// Auto-detected levels of qwen3 / gpt-oss models are selectable in the same way.
	if err := applyProfileSettings(context.Background(), mgr, st, "sess-reasoning", "", json.RawMessage(`{"model":"neuraldeep/qwen3.6-35b-a3b","reasoning":"high"}`)); err != nil {
		t.Fatalf("qwen patch: %v", err)
	}
	if err := applyProfileSettings(context.Background(), mgr, st, "sess-reasoning", "", json.RawMessage(`{"model":"neuraldeep/gpt-oss-120b","reasoning":"low"}`)); err != nil {
		t.Fatalf("gpt-oss patch: %v", err)
	}
	if got := st.GetSelectedReasoning(); got != "low" {
		t.Errorf("selected reasoning = %q, want low", got)
	}
}

func TestFoxxyCodeSessionPatchSelectedReasoning(t *testing.T) {
	root := t.TempDir()
	sessRoot := filepath.Join(root, "sessions")
	if err := os.MkdirAll(sessRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := reasoningHTTPConfig()
	cfg.Paths = config.Paths{Home: filepath.Join(root, "home"), CWD: "/tmp"}
	runner := func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return "", nil
	}
	store := &session.FileStore{Root: sessRoot}
	mgr := session.NewManager(cfg, noopSender{}, runner, slog.Default(), "/tmp", store)
	srv := New(cfg, mgr, slog.Default(), "/tmp")
	t.Cleanup(srv.Drain)

	res, err := mgr.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	sid := res.SessionID

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	doPatch := func(body string) *http.Response {
		req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/foxxycode/sessions/"+url.PathEscape(sid), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-FoxxyCode-Session-ID", sid)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Valid level (agent model gpt-5 supports high) is accepted and echoed.
	resp := doPatch(`{"selectedReasoning":"high"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var parsed struct {
		SelectedReasoning string `json:"selectedReasoning"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&parsed)
	_ = resp.Body.Close()
	if parsed.SelectedReasoning != "high" {
		t.Fatalf("selectedReasoning = %q, want high", parsed.SelectedReasoning)
	}

	// Persisted to disk.
	snap, err := store.ReadSnapshot(sid)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Meta.SelectedReasoning != "high" {
		t.Fatalf("persisted selectedReasoning = %q, want high", snap.Meta.SelectedReasoning)
	}

	// Messages endpoint exposes the effective reasoning for open-session restore.
	mres, err := http.Get(ts.URL + "/foxxycode/sessions/" + url.PathEscape(sid) + "/messages")
	if err != nil {
		t.Fatal(err)
	}
	var mbody struct {
		SelectedReasoning string `json:"selectedReasoning"`
	}
	_ = json.NewDecoder(mres.Body).Decode(&mbody)
	_ = mres.Body.Close()
	if mbody.SelectedReasoning != "high" {
		t.Fatalf("messages selectedReasoning = %q, want high", mbody.SelectedReasoning)
	}

	// Invalid level is rejected.
	bad := doPatch(`{"selectedReasoning":"bogus"}`)
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid level status = %d, want 400", bad.StatusCode)
	}
	_ = bad.Body.Close()
}

// --- GET /foxxycode/config/reasoning-levels edge and error cases (happy path:
// features/reasoning_levels_fetch.feature) ---

type reasoningLevelsReply struct {
	OK       bool     `json:"ok"`
	Error    string   `json:"error"`
	Model    string   `json:"model"`
	Detected bool     `json:"detected"`
	Levels   []string `json:"levels"`
}

// newReasoningLevelsServer boots a gateway with one openai and one codex provider.
func newReasoningLevelsServer(t *testing.T) *httptest.Server {
	t.Helper()
	home := t.TempDir()
	cfgPath := filepath.Join(home, "config.yaml")
	yml := `providers:
  - name: valera
    type: openai
    api_key: k
  - name: codex
    type: codex
models:
  - model: valera/seed-model
    max_tokens: 4096
  - model: valera/qwen3.8-27b
    max_tokens: 4096
    reasoning_levels: []
agent:
  model: valera/seed-model
`
	if err := os.WriteFile(cfgPath, []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	runner := func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return string(acp.StopReasonEndTurn), nil
	}
	mgr := session.NewManager(cfg, noopSender{}, runner, slog.Default(), home, nil)
	ts := httptest.NewServer(New(cfg, mgr, slog.Default(), home).Handler())
	t.Cleanup(ts.Close)
	return ts
}

func getReasoningLevels(t *testing.T, ts *httptest.Server, query string) (int, reasoningLevelsReply) {
	t.Helper()
	res, err := http.Get(ts.URL + "/foxxycode/config/reasoning-levels" + query)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var reply reasoningLevelsReply
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return res.StatusCode, reply
}

// TestReasoningLevelsRequiresModel pins the one case that is a client bug rather
// than in-progress form input: no model to resolve at all.
func TestReasoningLevelsRequiresModel(t *testing.T) {
	ts := newReasoningLevelsServer(t)
	for _, q := range []string{"", "?model=", "?model=%20%20"} {
		code, reply := getReasoningLevels(t, ts, q)
		if code != http.StatusBadRequest {
			t.Errorf("query %q: status %d, want 400", q, code)
		}
		if reply.OK {
			t.Errorf("query %q: ok should be false", q)
		}
	}
}

// TestReasoningLevelsMalformedModelIsInline covers a half-typed id: the settings
// form is mid-edit, so the answer is an inline ok:false rather than an HTTP error
// the form would have to render as a failed request.
func TestReasoningLevelsMalformedModelIsInline(t *testing.T) {
	ts := newReasoningLevelsServer(t)
	for _, model := range []string{"qwen3.8-27b", "valera/", "/qwen3"} {
		code, reply := getReasoningLevels(t, ts, "?model="+url.QueryEscape(model))
		if code != http.StatusOK {
			t.Errorf("model %q: status %d, want 200", model, code)
		}
		if reply.OK {
			t.Errorf("model %q: ok should be false", model)
		}
		if reply.Error == "" {
			t.Errorf("model %q: expected an error message for the form", model)
		}
		if len(reply.Levels) != 0 || reply.Detected {
			t.Errorf("model %q: expected no levels, got %v", model, reply.Levels)
		}
	}
}

// TestReasoningLevelsIgnoresSavedOverride is the point of the button: it reports
// what the model id offers, not what the config currently says. valera/qwen3.8-27b
// is saved with an explicit [] opt-out, and the endpoint must still answer with
// the detected tiers so the operator can take them back.
func TestReasoningLevelsIgnoresSavedOverride(t *testing.T) {
	ts := newReasoningLevelsServer(t)
	code, reply := getReasoningLevels(t, ts, "?model="+url.QueryEscape("valera/qwen3.8-27b"))
	if code != http.StatusOK || !reply.OK {
		t.Fatalf("status %d ok %v", code, reply.OK)
	}
	if got := strings.Join(reply.Levels, ","); got != "low,medium,high" {
		t.Fatalf("levels = %q, want low,medium,high despite the saved opt-out", got)
	}
	if !reply.Detected {
		t.Fatal("detected should be true")
	}
}

// TestReasoningLevelsUnknownProviderStillDetects covers a provider the operator
// has typed but not saved yet: detection is model-id based, so it still answers.
// Only the Codex remap needs the provider, and it cannot apply here.
func TestReasoningLevelsUnknownProviderStillDetects(t *testing.T) {
	ts := newReasoningLevelsServer(t)
	code, reply := getReasoningLevels(t, ts, "?model="+url.QueryEscape("not-saved-yet/gpt-5.5"))
	if code != http.StatusOK || !reply.OK {
		t.Fatalf("status %d ok %v", code, reply.OK)
	}
	if got := strings.Join(reply.Levels, ","); got != "minimal,low,medium,high" {
		t.Fatalf("levels = %q, want the un-remapped gpt-5 tiers", got)
	}
}

// TestReasoningLevelsRejectsNonGET keeps the route to its documented method.
func TestReasoningLevelsRejectsNonGET(t *testing.T) {
	ts := newReasoningLevelsServer(t)
	res, err := http.Post(ts.URL+"/foxxycode/config/reasoning-levels?model=valera/gpt-5", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST status %d, want 404 or 405", res.StatusCode)
	}
}

// TestReasoningLevelsHonoursUnsavedProviderType covers the provider row the
// operator is still editing: a codex provider that is not saved yet asks with
// provider_type=codex and gets "none" in place of "minimal", while a saved codex
// provider whose type was just switched to openai in the form gets the
// un-remapped list. The saved config must not win over the form.
func TestReasoningLevelsHonoursUnsavedProviderType(t *testing.T) {
	ts := newReasoningLevelsServer(t)
	cases := []struct {
		name  string
		query string
		want  string
	}{
		{"unsaved codex provider", "?model=" + url.QueryEscape("brand-new/gpt-5.5") + "&provider_type=codex", "none,low,medium,high"},
		{"saved codex provider switched to openai in the form", "?model=" + url.QueryEscape("codex/gpt-5.5") + "&provider_type=openai", "minimal,low,medium,high"},
		{"saved codex provider without a hint keeps the saved remap", "?model=" + url.QueryEscape("codex/gpt-5.5"), "none,low,medium,high"},
		{"blank hint falls back to the saved provider", "?model=" + url.QueryEscape("codex/gpt-5.5") + "&provider_type=%20", "none,low,medium,high"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, reply := getReasoningLevels(t, ts, tc.query)
			if code != http.StatusOK || !reply.OK {
				t.Fatalf("status %d ok %v error %q", code, reply.OK, reply.Error)
			}
			if got := strings.Join(reply.Levels, ","); got != tc.want {
				t.Fatalf("levels = %q, want %q", got, tc.want)
			}
		})
	}
}

// PATCH /foxxycode/sessions/{id} sets the session's toolset like its reasoning:
// validated against the presets, kept in session.json, mirrored in the
// settings snapshot; a name the configuration does not have is a 400.
func TestFoxxyCodeSessionPatchSelectedToolset(t *testing.T) {
	root := t.TempDir()
	cfg := reasoningHTTPConfig()
	cfg.Toolsets = []config.Toolset{{Name: "lean", Tools: []string{"read", "grep"}}}
	cfg.Paths = config.Paths{Home: filepath.Join(root, "home"), CWD: "/tmp"}
	runner := func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return "", nil
	}
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	mgr := session.NewManager(cfg, noopSender{}, runner, slog.Default(), "/tmp", store)
	srv := New(cfg, mgr, slog.Default(), "/tmp")
	t.Cleanup(srv.Drain)
	res, err := mgr.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	patch := func(body string) (int, map[string]interface{}) {
		req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/foxxycode/sessions/"+url.PathEscape(res.SessionID), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out map[string]interface{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	code, out := patch(`{"selectedToolset":"lean"}`)
	if code != http.StatusOK || out["selectedToolset"] != "lean" {
		t.Fatalf("PATCH lean = %d %v", code, out)
	}
	settings, _ := out["settings"].(map[string]interface{})
	if settings["toolset"] != "lean" || !reflect.DeepEqual(settings["toolsetChoices"], []interface{}{"lean", "default"}) {
		t.Fatalf("settings = %v", settings)
	}
	snap, err := store.ReadSnapshot(res.SessionID)
	if err != nil || snap.Meta.SelectedToolset != "lean" {
		t.Fatalf("persisted toolset = %q, %v", snap.Meta.SelectedToolset, err)
	}
	long := strings.Repeat("x", session.MaxSessionTitleRunes+1)
	if code, _ := patch(`{"selectedToolset":"default","title":"` + long + `"}`); code != http.StatusBadRequest {
		t.Fatalf("invalid title: HTTP %d", code)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/responses", strings.NewReader(`{"input":"inspect","model":"agent","require_inline_files":true,"metadata":{"toolset":"default"},"inline_files":[{"name":"x.png","data_url":"`+queueFeatureImage+`"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-FoxxyCode-Session-ID", res.SessionID)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("required image: HTTP %d", resp.StatusCode)
	}
	snap, err = store.ReadSnapshot(res.SessionID)
	if err != nil || snap.Meta.SelectedToolset != "lean" || mgr.SessionByID(res.SessionID).GetSelectedToolset() != "lean" {
		t.Fatalf("rejected update changed the toolset: %v", err)
	}
	client, err := remote.NewHandler(remote.Options{BaseURL: ts.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.SetPreferredSessionID(res.SessionID)
	if _, err := client.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: "/tmp"}); err != nil {
		t.Fatal(err)
	}
	if snap, err := client.SessionSettings(res.SessionID); err != nil || snap.Toolset != "lean" {
		t.Fatalf("remote reopen: toolset=%q, err=%v", snap.Toolset, err)
	}
	reopened := session.NewManager(cfg, noopSender{}, runner, slog.Default(), "/tmp", store)
	st, err := reopened.EnsureHTTPSession(context.Background(), res.SessionID, "/tmp")
	if err != nil || st.GetSelectedToolset() != "lean" {
		t.Fatalf("reopened session did not keep lean: %v", err)
	}
	if code, out := patch(`{"selectedModelId":"openai/gpt-4o"}`); code != http.StatusOK {
		t.Fatalf("set model: %d %v", code, out)
	}
	live := mgr.SessionByID(res.SessionID)
	live.ArmTurnOverride(session.SettingModel, cfg.Agent.Model, 1)
	if code, out := patch(`{"selectedModelId":"","selectedToolset":"nope"}`); code != http.StatusBadRequest {
		t.Fatalf("invalid reset: %d %v", code, out)
	}
	snap, err = store.ReadSnapshot(res.SessionID)
	if err != nil || snap.Meta.SelectedModelID != cfg.Models[1].Model || live.GetSelectedModelID() != cfg.Models[1].Model || len(live.TurnOverrides()) != 1 {
		t.Fatalf("rejected PATCH changed model or override: %q, %q, %v, %v", snap.Meta.SelectedModelID, live.GetSelectedModelID(), live.TurnOverrides(), err)
	}
	if code, out := patch(`{"selectedModelId":"","selectedReasoning":"high","selectedToolset":"lean"}`); code != http.StatusOK || live.GetSelectedModelID() != "" || len(live.TurnOverrides()) != 0 || live.GetSelectedReasoning() != "high" {
		t.Fatalf("valid reset: %d %v", code, out)
	}
	if code, out := patch(`{"selectedToolset":"nope"}`); code != http.StatusBadRequest {
		t.Fatalf("PATCH an unknown toolset = %d %v", code, out)
	}
}

// A new chat's first message carries the toolset picked before it had a
// session (metadata.toolset); GET /v1/models names each model's own toolset
// and GET /foxxycode/info the presets, which is what a start screen offers.
func TestToolsetOnTheWireForANewChat(t *testing.T) {
	cfg := reasoningHTTPConfig()
	cfg.Toolsets = []config.Toolset{{Name: "lean", Tools: []string{"read", "grep"}}}
	cfg.Models[0].Toolset = "lean"
	runner := func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return "", nil
	}
	mgr := session.NewManager(cfg, noopSender{}, runner, slog.Default(), "/tmp", nil)
	st, err := mgr.EnsureHTTPSession(context.Background(), "sess-toolset", "/tmp")
	if err != nil {
		t.Fatal(err)
	}
	if err := applyProfileSettings(context.Background(), mgr, st, "sess-toolset", "", json.RawMessage(`{"toolset":"default"}`)); err != nil {
		t.Fatalf("metadata.toolset: %v", err)
	}
	if got := st.GetSelectedToolset(); got != "default" {
		t.Fatalf("selected toolset = %q, want default", got)
	}
	if err := applyProfileSettings(context.Background(), mgr, st, "sess-toolset", "", json.RawMessage(`{"toolset":"nope"}`)); err == nil {
		t.Fatal("an unknown metadata.toolset was accepted")
	}

	srv := New(cfg, mgr, slog.Default(), "/tmp")
	t.Cleanup(srv.Drain)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	get := func(path string, into interface{}) {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
			t.Fatal(err)
		}
	}
	var models struct {
		Data []struct {
			ID      string `json:"id"`
			Toolset string `json:"toolset"`
		} `json:"data"`
	}
	get("/v1/models", &models)
	named := map[string]string{}
	for _, m := range models.Data {
		named[m.ID] = m.Toolset
	}
	if named[cfg.Models[0].Model] != "lean" || named[cfg.Models[1].Model] != "" {
		t.Fatalf("model toolsets = %v", named)
	}
	var info struct {
		Toolsets []string `json:"toolsets"`
	}
	get("/foxxycode/info", &info)
	if strings.Join(info.Toolsets, ",") != "lean" {
		t.Fatalf("info toolsets = %v", info.Toolsets)
	}
}

// Exercise the real remote client against the profile endpoint. If the
// catalog became stale after paste the text must not run on its own.
func TestRemoteRequiresInlineFilesOnTheServer(t *testing.T) {
	root := t.TempDir()
	cfg := reasoningHTTPConfig()
	cfg.Paths = config.Paths{Home: filepath.Join(root, "home"), CWD: root}
	cfg.Models[1].Multimodal = true
	mgr := session.NewManager(cfg, noopSender{}, func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		t.Error("ran text without its picture")
		return "", nil
	}, slog.Default(), root, &session.FileStore{Root: filepath.Join(root, "sessions")})
	srv := New(cfg, mgr, slog.Default(), root)
	t.Cleanup(srv.Drain)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	h, err := remote.NewHandler(remote.Options{BaseURL: ts.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	res, err := h.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: root})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range cfg.Models[:2] {
		if takes, known := h.ModelMultimodal(m.Model); !known || takes != m.Multimodal {
			t.Fatalf("catalog: %s known=%t pictures=%t", m.Model, known, takes)
		}
	}
	_, err = h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{
		SessionID: res.SessionID, Prompt: []acp.ContentBlock{{Type: "text", Text: "inspect [image #1]"}},
		ImageParts: []acp.ImagePartRef{{Name: "one.png", DataURL: "data:image/png;base64,AAAA"}},
	}, noopSender{}, nil)
	if !remote.ImagesRefused(err) {
		t.Fatalf("remote refusal: %v", err)
	}
}

func TestInTurnPromptBoundaryOnTheWire(t *testing.T) {
	prompt := session.NewCompactionSummaryMessage("цитата", "m").Content
	msg := session.NewInTurnCompactionSummaryMessage(prompt, "summary", "m")
	rows := llmMsgsToFoxxyCodeOpenAI([]llm.Message{msg})
	if len(rows) != 1 || rows[0]["compaction_prompt_bytes"] != len(prompt) {
		t.Fatalf("prompt length: %v", rows)
	}
}

func TestRemoteReopenPreservesTemporarySettings(t *testing.T) {
	for _, test := range []struct {
		name               string
		picture, reasoning bool
	}{
		{name: "text"}, {name: "picture", picture: true}, {name: "reasoning", reasoning: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			cfg := reasoningHTTPConfig()
			cfg.Models[1].Multimodal = true
			cfg.Paths = config.Paths{Home: filepath.Join(root, "home"), CWD: root}
			want := "high"
			change := session.SettingsChange{Turns: 1}
			if test.reasoning {
				change.Reasoning = &want
			} else {
				want = cfg.Models[1].Model
				change.Model = &want
			}
			var actual string
			var files int
			mgr := session.NewManager(cfg, noopSender{}, func(_ context.Context, s *session.State, _ []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
				actual = s.EffectiveModelID(cfg)
				if test.reasoning {
					actual = s.EffectiveReasoning(cfg)
				}
				files = len(s.TakePendingImageParts())
				return "", nil
			}, slog.Default(), root, &session.FileStore{Root: filepath.Join(root, "sessions")})
			srv := New(cfg, mgr, slog.Default(), root)
			t.Cleanup(srv.Drain)
			ts := httptest.NewServer(srv.Handler())
			defer ts.Close()
			res, err := mgr.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: root})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := mgr.ApplySessionSettings(t.Context(), res.SessionID, change); err != nil {
				t.Fatal(err)
			}
			h, err := remote.NewHandler(remote.Options{BaseURL: ts.URL})
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			h.SetPreferredSessionID(res.SessionID)
			if _, err := h.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: root}); err != nil {
				t.Fatal(err)
			}
			p := acp.SessionPromptParams{SessionID: res.SessionID, Prompt: []acp.ContentBlock{{Type: "text", Text: "inspect"}}}
			if test.picture {
				p.ImageParts = []acp.ImagePartRef{{Name: "one.png", DataURL: "data:image/png;base64,AAAA"}}
			}
			if _, err := h.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); err != nil {
				t.Fatal(err)
			}
			if actual != want || files != len(p.ImageParts) {
				t.Fatalf("turn used %s with %d files, want %s with %d", actual, files, want, len(p.ImageParts))
			}
			if st := mgr.SessionByID(res.SessionID); st.GetSelectedModelID() != "" || st.GetSelectedReasoning() != "" || len(st.TurnOverrides()) != 0 {
				t.Fatalf("snapshot was written back: model %q reasoning %q overrides %+v", st.GetSelectedModelID(), st.GetSelectedReasoning(), st.TurnOverrides())
			}
		})
	}
}

func TestRemoteAttachmentRefusalKeepsFirstToolset(t *testing.T) {
	for _, test := range []string{"retry", "patch during refusal", "override after refusal", "upstream unavailable"} {
		t.Run(test, func(t *testing.T) { checkToolsetRetry(t, test) })
	}
}

func checkToolsetRetry(t *testing.T, test string) {
	root := t.TempDir()
	cfg := reasoningHTTPConfig()
	cfg.Paths = config.Paths{Home: filepath.Join(root, "home"), CWD: root}
	cfg.Models[0].Multimodal = true
	cfg.Toolsets = []config.Toolset{{Name: "lean", Tools: []string{"read"}}}
	var effective string
	mgr := session.NewManager(cfg, noopSender{}, func(_ context.Context, s *session.State, _ []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
		effective = s.EffectiveToolset()
		return "", nil
	}, slog.Default(), root, &session.FileStore{Root: filepath.Join(root, "sessions")})
	srv := New(cfg, mgr, slog.Default(), root)
	t.Cleanup(srv.Drain)
	nextHandler := srv.Handler()
	blocked, resume := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/responses" && !first.Swap(true) {
			switch test {
			case "upstream unavailable":
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
				return
			case "patch during refusal":
				rec := httptest.NewRecorder()
				nextHandler.ServeHTTP(rec, r)
				close(blocked)
				select {
				case <-resume:
				case <-r.Context().Done():
					return
				}
				w.WriteHeader(rec.Code)
				_, _ = w.Write(rec.Body.Bytes())
				return
			}
		}
		nextHandler.ServeHTTP(w, r)
	}))
	defer ts.Close()
	h, err := remote.NewHandler(remote.Options{BaseURL: ts.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	res, err := h.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: root})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.HandleSessionSetConfigOption(t.Context(), acp.SessionSetConfigOptionParams{SessionID: res.SessionID, ConfigID: "toolset", Value: "does-not-exist"}); err == nil {
		t.Fatal("unknown toolset accepted before first message")
	}
	val := "lean"
	snap, err := h.ApplySessionSettings(t.Context(), res.SessionID, session.SettingsChange{Toolset: &val})
	if err != nil || snap.Toolset != val {
		t.Fatalf("initial pick %q: %v", snap.Toolset, err)
	}
	if takes, known := h.ModelMultimodal(cfg.Agent.Model); !known || !takes {
		t.Fatal("initial model should allow pictures")
	}
	next := reasoningHTTPConfig()
	next.Paths = cfg.Paths
	next.Toolsets = cfg.Toolsets
	mgr.ReplaceConfig(next)
	srv.ReplaceConfig(next)
	p := acp.SessionPromptParams{SessionID: res.SessionID, Prompt: []acp.ContentBlock{{Type: "text", Text: "inspect"}}, ImageParts: []acp.ImagePartRef{{Name: "one.png", DataURL: "data:image/png;base64,AAAA"}}}
	want := val
	newChoice := "default"
	switch test {
	case "patch during refusal":
		errs := make(chan error, 1)
		go func() { _, e := h.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); errs <- e }()
		select {
		case <-blocked:
		case e := <-errs:
			t.Fatalf("prompt ended early: %v", e)
		}
		_, patchErr := h.ApplySessionSettings(t.Context(), res.SessionID, session.SettingsChange{Toolset: &newChoice})
		close(resume)
		err = <-errs
		if patchErr != nil {
			t.Fatal(patchErr)
		}
		want = newChoice
	default:
		_, err = h.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil)
	}
	if err == nil || (test != "upstream unavailable" && !remote.ImagesRefused(err)) {
		t.Fatalf("first: %v", err)
	}
	if test == "override after refusal" {
		if _, err := h.ApplySessionSettings(t.Context(), res.SessionID, session.SettingsChange{Toolset: &newChoice, Turns: 1}); err != nil {
			t.Fatal(err)
		}
		want = newChoice
	}
	p.ImageParts = nil
	_, err = h.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	snap, _ = h.SessionSettings(res.SessionID)
	if effective != want || (test != "override after refusal" && snap.Toolset != want) {
		t.Fatalf("retry selected %q, client displayed %q", effective, snap.Toolset)
	}

	if test == "override after refusal" {
		if _, err = h.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); err != nil || effective != val {
			t.Fatalf("after override: %q, %v", effective, err)
		}
	}
	if _, err = h.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: root}); err != nil {
		t.Fatal(err)
	}
	if takes, known := h.ModelMultimodal(cfg.Agent.Model); !known || takes {
		t.Fatal("new session kept the stale model catalog")
	}
}
