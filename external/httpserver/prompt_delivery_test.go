//go:build http

package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/plans"
	"github.com/hijera/foxxycode-agent/internal/remote"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func newPromptDeliveryServer(t *testing.T, run func(*session.State)) (*httptest.Server, *session.Manager, *remote.Handler, string) {
	t.Helper()
	root := t.TempDir()
	cfg := reasoningHTTPConfig()
	cfg.Paths = config.Paths{Home: filepath.Join(root, "home"), CWD: root}
	cfg.Models[0].Multimodal = true
	cfg.Toolsets = []config.Toolset{{Name: "lean", Tools: []string{"read"}}, {Name: "narrow", Tools: []string{"read"}}}
	mgr := session.NewManager(cfg, noopSender{}, func(_ context.Context, s *session.State, _ []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
		run(s)
		return "", nil
	}, slog.Default(), root, &session.FileStore{Root: filepath.Join(root, "sessions")})
	server := New(cfg, mgr, slog.Default(), root)
	t.Cleanup(server.Drain)
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	h, err := remote.NewHandler(remote.Options{BaseURL: ts.URL})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	res, err := h.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: root})
	if err != nil {
		t.Fatal(err)
	}
	return ts, mgr, h, res.SessionID
}

func TestLatestTemporaryToolsetOnFirstRemoteTurn(t *testing.T) {
	got := make(chan string, 2)
	_, _, h, sid := newPromptDeliveryServer(t, func(s *session.State) { got <- s.EffectiveToolset() })
	for _, choice := range []struct {
		name string
		n    int
	}{{"lean", 1}, {"default", 2}, {"narrow", 1}} {
		snap, err := h.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Toolset: &choice.name, Turns: choice.n})
		if err != nil {
			t.Fatal(err)
		}
		if len(snap.Overrides) != 1 || snap.Overrides[0].Value != choice.name || snap.Overrides[0].TurnsLeft != choice.n {
			t.Fatalf("client lost choice %+v at %+v", choice, snap)
		}
	}
	_, err := h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "inspect"}}}, noopSender{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case actual := <-got:
		if actual != "narrow" {
			t.Fatalf("client showed narrow for one turn, server ran %q", actual)
		}
	default:
		t.Fatal("no turn")
	}
}

func TestRequiredInvalidFileBeforeSessionChanges(t *testing.T) {
	t.Run("queue", func(t *testing.T) {
		s := runningQueueStand(t, false)
		status, out := postQueue(t, s, `{"text":"inspect","require_inline_files":true,"inline_files":[{"name":"x.png","data_url":"data:image/png;base64,%%%"}]}`)
		rows, err := s.srv.mgr.QueuedTurnMessages(s.sessionID)
		if err != nil {
			t.Fatal(err)
		}
		failure, _ := out["error"].(map[string]any)
		if status != http.StatusBadRequest || failure["code"] != "invalid_request" || len(rows) != 0 {
			t.Fatalf("malformed required file queued, status=%d rows=%d, want 400 and an empty queue", status, len(rows))
		}
	})
	for _, bad := range []string{"", "data:image/png;base64,%%%", "data:text/plain;base64,%%%", "DATA:image/png;base64,QQ=="} {
		t.Run(bad, func(t *testing.T) {
			ran := make(chan bool, 1)
			ts, mgr, _, sid := newPromptDeliveryServer(t, func(*session.State) { ran <- true })
			raw, _ := json.Marshal(map[string]any{"input": "inspect", "model": "agent", "stream": true, "require_inline_files": true, "metadata": map[string]string{"toolset": "lean"}, "inline_files": []map[string]string{{"name": "x.png", "data_url": bad}}})
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/responses", bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("X-FoxxyCode-Session-ID", sid)
			req.Header.Set("Content-Type", "application/json")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			var failure struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			err = json.NewDecoder(res.Body).Decode(&failure)
			if err != nil || res.StatusCode != http.StatusBadRequest || failure.Error.Code != "invalid_request" || len(ran) > 0 {
				t.Fatalf("file %q, status=%d runs=%d code=%q err=%v", bad, res.StatusCode, len(ran), failure.Error.Code, err)
			}
			if st := mgr.SessionByID(sid); st != nil && st.GetSelectedToolset() != "" {
				t.Fatalf("metadata changed toolset to %q", st.GetSelectedToolset())
			}
		})
	}
}

func TestRemoteRefusesMissingDataAndFailedAttachmentWrite(t *testing.T) {
	ran := make(chan bool, 3)
	_, mgr, h, sid := newPromptDeliveryServer(t, func(*session.State) { ran <- true })
	prompt := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "inspect"}}}
	send := func() error {
		_, err := h.HandleSessionPromptWithSender(t.Context(), prompt, noopSender{}, nil)
		return err
	}
	prompt.ImageParts = []acp.ImagePartRef{{Name: "one.png", DataURL: queueFeatureImage}, {Name: "missing.png"}}
	if err := send(); !remote.ImagesRefused(err) || len(ran) != 0 {
		t.Fatalf("empty required file: %v, runs=%d", err, len(ran))
	}
	prompt.ImageParts = nil
	if err := send(); err != nil || len(ran) != 1 {
		t.Fatalf("first text prompt: %v, runs=%d", err, len(ran))
	}
	dir := mgr.SessionByID(sid).GetPersistedSessionDir()
	assets := session.AssetsPath(dir)
	if err := os.Rename(assets, filepath.Join(dir, "assets-original")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(assets, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	prompt.ImageParts = []acp.ImagePartRef{{Name: "one.png", DataURL: queueFeatureImage}}
	if err := send(); !remote.ImagesRefused(err) || len(ran) != 1 {
		t.Fatalf("SSE save error: %v, runs=%d", err, len(ran))
	}
}

func TestDeletedSessionBeforeInlineValidation(t *testing.T) {
	root := t.TempDir()
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	cfg := &config.Config{Agent: config.Agent{Model: "stub/eyes"}, Models: []config.ModelEntry{{Model: "stub/eyes", Multimodal: true}}}
	mgr := session.NewManager(cfg, noopSender{}, func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		t.Fatal("unexpected turn")
		return "", nil
	}, slog.Default(), root, store)
	srv := New(cfg, mgr, slog.Default(), root)
	t.Cleanup(srv.Drain)
	sn, err := mgr.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: root})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(store.SessionPath(sn.SessionID), "session.json")); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"agent","input":"hello","require_inline_files":true,"inline_files":[{"data_url":"bad"}]}`))
	req.Header.Set("X-FoxxyCode-Session-ID", sn.SessionID)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 404 {
		t.Fatalf("expected deleted bundle to win over attachment errors, got %d %s", w.Code, w.Body.String())
	}
}

func TestSaveBeforeSettingsCommit(t *testing.T) {
	ts, mgr, h, sid := newPromptDeliveryServer(t, func(*session.State) {})
	_, err := h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "start"}}}, noopSender{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := mgr.SessionByID(sid)
	before := st.GetSelectedToolset()
	dir := st.GetPersistedSessionDir()
	assets := session.AssetsPath(dir)
	if err := os.Rename(assets, filepath.Join(dir, "assets-old")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(assets, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/responses", strings.NewReader(`{"input":"inspect","model":"agent","require_inline_files":true,"metadata":{"toolset":"lean"},"inline_files":[{"name":"a.png","data_url":"`+queueFeatureImage+`"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-FoxxyCode-Session-ID", sid)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "attachment_save_failed") {
		t.Fatalf("fixture %s", raw)
	}
	if got := st.GetSelectedToolset(); got != before {
		t.Fatalf("attachment_save_failed changed toolset %q -> %q", before, got)
	}
}

func TestSaveFailurePreservesOnce(t *testing.T) {
	runs := make(chan string, 4)
	_, mgr, h, sid := newPromptDeliveryServer(t, func(st *session.State) { runs <- st.EffectiveToolset() })
	p := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "inspect"}}}
	send := func() error { _, err := h.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); return err }
	if err := send(); err != nil {
		t.Fatal(err)
	}
	<-runs
	lean := "lean"
	if _, err := h.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Toolset: &lean, Turns: 1}); err != nil {
		t.Fatal(err)
	}
	dir := mgr.SessionByID(sid).GetPersistedSessionDir()
	assets := session.AssetsPath(dir)
	if err := os.Rename(assets, filepath.Join(dir, "assets-old")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(assets, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	p.ImageParts = []acp.ImagePartRef{{Name: "one.png", DataURL: queueFeatureImage}}
	if err := send(); !remote.ImagesRefused(err) || len(runs) != 0 {
		t.Fatalf("fixture %v", err)
	}
	if err := os.Remove(assets); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "assets-old"), assets); err != nil {
		t.Fatal(err)
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}
	if got := <-runs; got != lean {
		t.Fatalf("retry after failed save used toolset %q instead of lean", got)
	}
}

func TestRemotePlanMentionReceivesRequiredAttachment(t *testing.T) {
	received := make(chan int, 5)
	_, mgr, h, sid := newPromptDeliveryServer(t, func(s *session.State) { received <- len(s.TakePendingImageParts()) })
	p := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "prepare"}}}
	send := func() {
		t.Helper()
		if _, err := h.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	send()
	<-received
	dir := mgr.SessionByID(sid).GetPersistedSessionDir()
	if _, err := plans.Write(dir, "preview", plans.DefaultContent("preview", "Preview")); err != nil {
		t.Fatal(err)
	}
	p.ImageParts = []acp.ImagePartRef{{Name: "diagram.png", DataURL: queueFeatureImage}}
	p.Prompt[0].Text = "Implement @plans/preview.plan.md using the diagram [image #1]"
	send()
	if count := <-received; count != 1 {
		t.Fatalf("successful plan run got %d pictures instead of 1", count)
	}
}

func TestPromptSettingsPreparedBeforePatch(t *testing.T) {
	_, mgr, h, sid := newPromptDeliveryServer(t, func(*session.State) {})
	p := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "prepare"}}}
	if _, err := h.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); err != nil {
		t.Fatal(err)
	}
	st := mgr.SessionByID(sid)
	revision := st.SettingsRevision()
	metadata, err := profileSettingsChange(mgr, st, "agent", json.RawMessage(`{"toolset":"lean"}`))
	if err != nil {
		t.Fatal(err)
	}
	newer := "narrow"
	if _, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Toolset: &newer}); err != nil {
		t.Fatal(err)
	}
	if err := mgr.ApplySessionSettingsIfCurrent(sid, metadata, revision); err != session.ErrSettingsChanged || st.GetSelectedToolset() != newer {
		t.Fatalf("stale upload commit returned %v, toolset %s", err, st.GetSelectedToolset())
	}
}

func TestUnknownToolsetLeavesNoUploadedFile(t *testing.T) {
	ts, mgr, h, sid := newPromptDeliveryServer(t, func(*session.State) {})
	_, err := h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "before"}}}, noopSender{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := mgr.SessionByID(sid)
	dir := session.AssetsPath(st.GetPersistedSessionDir())
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/responses", strings.NewReader(`{"input":"inspect","model":"agent","require_inline_files":true,"metadata":{"toolset":"missing"},"inline_files":[{"name":"orphan.png","data_url":"`+queueFeatureImage+`"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-FoxxyCode-Session-ID", sid)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != 400 {
		t.Fatalf("expected refusal, got %d", res.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(dir, "orphan.png")); !os.IsNotExist(err) {
		t.Fatalf("HTTP 400 left an attachment on disk: %v", err)
	}
}

func TestPromptSettingsPreserveNewerOnce(t *testing.T) {
	_, mgr, h, sid := newPromptDeliveryServer(t, func(*session.State) {})
	_, err := h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "before"}}}, noopSender{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := mgr.SessionByID(sid)
	revision := st.SettingsRevision()
	metadata, err := profileSettingsChange(mgr, st, "agent", []byte(`{"toolset":"lean"}`))
	if err != nil {
		t.Fatal(err)
	}
	newer := "narrow"
	if _, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Toolset: &newer, Turns: 1}); err != nil {
		t.Fatal(err)
	}
	if len(st.TurnOverrides()) != 1 {
		t.Fatal("missing temporary choice")
	}
	err = mgr.ApplySessionSettingsIfCurrent(sid, metadata, revision)
	if err != session.ErrSettingsChanged || len(st.TurnOverrides()) != 1 {
		t.Errorf("stale upload commit returned %v, new --once now %+v", err, st.TurnOverrides())
	}
}

func TestPreparedFileRefusalPreservesSettings(t *testing.T) {
	_, mgr, h, sid := newPromptDeliveryServer(t, func(*session.State) {})
	_, err := h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "before"}}}, noopSender{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := mgr.SessionByID(sid)
	before := st.GetSelectedToolset()
	prepared, err := session.PreparePictures([]llm.ImagePart{{DataURL: queueFeatureImage, Name: "test.png"}})
	if err != nil {
		t.Fatal(err)
	}
	textOnly := "openai/gpt-4o"
	if _, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Model: &textOnly}); err != nil {
		t.Fatal(err)
	}
	temporary := "narrow"
	if _, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Toolset: &temporary, Turns: 1}); err != nil {
		t.Fatal(err)
	}
	p := acp.SessionPromptParams{
		SessionID:  sid,
		Prompt:     []acp.ContentBlock{{Type: "text", Text: "/toolset lean\ninspect"}},
		ImageParts: []acp.ImagePartRef{{DataURL: queueFeatureImage, Name: "test.png"}},
	}
	_, err = mgr.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, &session.PromptRunOpts{RequirePictures: true, PreparedPictures: prepared})
	if !errors.Is(err, session.ErrModelRefusesFiles) {
		t.Fatalf("expected file refusal, got %v", err)
	}
	if got := st.GetSelectedToolset(); got != before {
		t.Fatalf("rejected upload changed toolset %q to %q", before, got)
	}
	if choices := st.TurnOverrides(); len(choices) != 1 || choices[0].Value != temporary || choices[0].TurnsLeft != 1 {
		t.Fatalf("rejected upload spent the temporary setting: %+v", choices)
	}
	path := filepath.Join(session.AssetsPath(st.GetPersistedSessionDir()), "test.png")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("rejected file was not discarded: %v", err)
	}
}
