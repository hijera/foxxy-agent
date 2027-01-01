//go:build http

package httpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/plans"
	"github.com/hijera/foxxycode-agent/internal/remote"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func newPromptDeliveryManager(t *testing.T, run func(*session.State)) *session.Manager {
	t.Helper()
	root := t.TempDir()
	cfg := reasoningHTTPConfig()
	cfg.Paths = config.Paths{Home: filepath.Join(root, "home"), CWD: root}
	cfg.Models[0].Multimodal = true
	cfg.Toolsets = []config.Toolset{{Name: "lean", Tools: []string{"read"}}, {Name: "narrow", Tools: []string{"read"}}}
	return session.NewManager(cfg, noopSender{}, func(_ context.Context, s *session.State, _ []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
		run(s)
		return "", nil
	}, slog.Default(), root, &session.FileStore{Root: filepath.Join(root, "sessions")})
}

// Tests that exercise the manager directly must also create the session
// synchronously. An HTTP stream can finish before its handler unlocks the turn.
func newPromptDeliverySession(t *testing.T, run func(*session.State)) (*session.Manager, string) {
	t.Helper()
	mgr := newPromptDeliveryManager(t, run)
	res, err := mgr.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: mgr.Cfg().Paths.CWD})
	if err != nil {
		t.Fatal(err)
	}
	return mgr, res.SessionID
}

func newPromptDeliveryServer(t *testing.T, run func(*session.State)) (*httptest.Server, *session.Manager, *remote.Handler, string) {
	t.Helper()
	return startPromptDeliveryServer(t, newPromptDeliveryManager(t, run))
}

func startPromptDeliveryServer(t *testing.T, mgr *session.Manager) (*httptest.Server, *session.Manager, *remote.Handler, string) {
	t.Helper()
	root := mgr.Cfg().Paths.CWD
	server := New(mgr.Cfg(), mgr, slog.Default(), root)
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

func TestOptionalLargePictureReachesAgent(t *testing.T) {
	got := make(chan []llm.ImagePart, 1)
	ts, _, _, sid := newPromptDeliveryServer(t, func(st *session.State) {
		got <- st.TakePendingImageParts()
	})
	// Pad a tiny PNG past the provider limit without allocating a large bitmap.
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	data := append(raw.Bytes(), make([]byte, base64.StdEncoding.DecodedLen(llm.MaxPicturePayloadBytes))...)
	url := "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
	body := `{"model":"agent","input":"inspect","inline_files":[{"name":"big.png","data_url":"` + url + `"}]}`
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/responses", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-FoxxyCode-Session-ID", sid)
	req.Header.Set("Content-Type", "application/json")
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)
	select {
	case parts := <-got:
		if len(parts) != 1 || parts[0].DataURL == "" || len(parts[0].DataURL) > llm.MaxPicturePayloadBytes {
			t.Fatal("expected a smaller inline copy for the model")
		}
		original, err := os.ReadFile(parts[0].FilePath)
		if err != nil || !bytes.Equal(original, data) {
			t.Fatalf("original upload was not preserved: %v", err)
		}
	default:
		t.Fatalf("agent did not run (HTTP %d)", res.StatusCode)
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
	mgr, sid := newPromptDeliverySession(t, func(*session.State) {})
	p := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "prepare"}}}
	if _, err := mgr.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); err != nil {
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
	mgr, sid := newPromptDeliverySession(t, func(*session.State) {})
	_, err := mgr.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "before"}}}, noopSender{}, nil)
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
	mgr, sid := newPromptDeliverySession(t, func(*session.State) {})
	_, err := mgr.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "before"}}}, noopSender{}, nil)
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

func TestLateFileRefusalPreservesTemporaryChoice(t *testing.T) {
	var count atomic.Int32
	mgr, sid := newPromptDeliverySession(t, func(*session.State) { count.Add(1) })
	p := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "prepare"}}}
	if _, err := mgr.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); err != nil {
		t.Fatal(err)
	}
	st := mgr.SessionByID(sid)
	temporary := "narrow"
	if _, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Toolset: &temporary, Turns: 1}); err != nil {
		t.Fatal(err)
	}
	var switched atomic.Bool
	defer mgr.AddSessionSettingsObserver(func(u acp.SessionSettingsUpdate) {
		if len(st.TurnOverrides()) == 0 || !st.TurnOverrides()[0].Active || !switched.CompareAndSwap(false, true) {
			return
		}
		model := "openai/gpt-4o"
		if _, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Model: &model}); err != nil {
			t.Error(err)
		}
	})()
	p.Prompt[0].Text = "inspect"
	p.ImageParts = []acp.ImagePartRef{{Name: "one.png", DataURL: queueFeatureImage}}
	_, err := mgr.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, &session.PromptRunOpts{RequirePictures: true})
	if !errors.Is(err, session.ErrModelRefusesFiles) || !switched.Load() || count.Load() != 1 {
		t.Fatalf("fixture %v, switched %t, calls %d", err, switched.Load(), count.Load())
	}
	if got := st.TurnOverrides(); len(got) != 1 || got[0].TurnsLeft != 1 {
		t.Errorf("refusal %v, runner calls after prepare %d, --once remaining %+v", err, count.Load()-1, got)
	}
}

func TestAttachmentReasoningUsesNewModel(t *testing.T) {
	var count atomic.Int32
	mgr, sid := newPromptDeliverySession(t, func(*session.State) { count.Add(1) })
	p := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "prepare"}}}
	if _, err := mgr.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); err != nil {
		t.Fatal(err)
	}
	model := "openai/gpt-4o"
	if _, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Model: &model}); err != nil {
		t.Fatal(err)
	}
	p.Prompt[0].Text = "/model openai/gpt-5 /reasoning high --once inspect"
	p.ImageParts = []acp.ImagePartRef{{Name: "one.png", DataURL: queueFeatureImage}}
	_, err := mgr.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, &session.PromptRunOpts{RequirePictures: true})
	if err != nil || count.Load() != 2 {
		t.Errorf("valid reasoning for gpt-5 failed: %v, runs after prepare %d", err, count.Load()-1)
	}
}

func TestMetadataObserverCannotRedirectUpload(t *testing.T) {
	got := make(chan string, 2)
	var backend *session.Manager
	ts, mgr, _, sid := newPromptDeliveryServer(t, func(st *session.State) {
		if len(st.TakePendingImageParts()) != 0 {
			got <- st.EffectiveModelID(backend.Cfg())
		}
	})
	backend = mgr
	mgr.Cfg().Models[1].Multimodal = true
	var switched atomic.Bool
	defer mgr.AddSessionSettingsObserver(func(u acp.SessionSettingsUpdate) {
		st := mgr.SessionByID(sid)
		if st == nil || st.GetSelectedToolset() != "lean" || !switched.CompareAndSwap(false, true) {
			return
		}
		model := "openai/gpt-4o"
		if _, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Model: &model}); err != nil {
			t.Error(err)
		}
	})()
	raw, err := json.Marshal(map[string]any{
		"model": "agent", "input": "/ask --once /permissions ask --once\ninspect", "require_inline_files": true,
		"metadata":     map[string]string{"model": "openai/gpt-5", "toolset": "lean"},
		"inline_files": []map[string]string{{"name": "x.png", "data_url": queueFeatureImage}},
	})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/responses", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-FoxxyCode-Session-ID", sid)
	req.Header.Set("Content-Type", "application/json")
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)
	if !switched.Load() {
		t.Fatal("fixture did not switch")
	}
	select {
	case model := <-got:
		if model != "openai/gpt-5" {
			t.Errorf("status=%d, file for openai/gpt-5 routed to %s", res.StatusCode, model)
		}
	default:
		if st := mgr.SessionByID(sid); st.GetSelectedToolset() == "lean" || len(st.TurnOverrides()) != 0 {
			t.Errorf("rejected upload leaked %q, %+v", st.GetSelectedToolset(), st.TurnOverrides())
		}
		if res.StatusCode != http.StatusConflict {
			t.Errorf("expected a conflict, got %d", res.StatusCode)
		}
	}
}

func TestUploadConflictOnUnrelatedReasoningChange(t *testing.T) {
	mgr, sid := newPromptDeliverySession(t, func(*session.State) {})
	p := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "prepare"}}}
	if _, err := mgr.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); err != nil {
		t.Fatal(err)
	}
	st := mgr.SessionByID(sid)
	revision := st.SettingsRevision()
	change, err := profileSettingsChange(mgr, st, "ask", []byte(`{"toolset":"lean"}`))
	if err != nil || change.Mode == nil || change.Toolset == nil {
		t.Fatalf("profile change %+v, %v", change, err)
	}
	high := "high"
	if _, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Reasoning: &high}); err != nil {
		t.Fatal(err)
	}
	_, err = mgr.CommitPromptSettings(sid, change, revision)
	if !errors.Is(err, session.ErrSettingsChanged) || replyForError(err).status != http.StatusConflict {
		t.Fatalf("stale ask profile must be rejected, got %v", err)
	}
}

func TestPictureRouteHeldThroughFirstRequest(t *testing.T) {
	var mgr *session.Manager
	var checked atomic.Bool
	manager, sid := newPromptDeliverySession(t, func(st *session.State) {
		if len(st.TakePendingImageParts()) == 0 {
			return
		}
		later, mode, toolset := "openai/gpt-4o", "agent", "narrow"
		change := session.SettingsChange{Model: &later, Mode: &mode, Toolset: &toolset}
		if _, err := mgr.ApplySessionSettings(t.Context(), st.GetID(), change); err != nil {
			t.Error(err)
			return
		}
		if st.EffectiveModelID(mgr.Cfg()) != "openai/gpt-5" || st.EffectiveMode() != "ask" || st.EffectiveToolset() != "lean" {
			t.Error("later selection redirected the pending file")
		}
		st.ReleasePictureRoute()
		if st.EffectiveModelID(mgr.Cfg()) != later || st.EffectiveMode() != mode || st.EffectiveToolset() != toolset {
			t.Error("later selection lost after first response")
		}
		checked.Store(true)
	})
	mgr = manager
	p := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "prepare"}}}
	if _, err := mgr.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil); err != nil {
		t.Fatal(err)
	}
	p.Prompt[0].Text = "/ask /toolset lean inspect"
	p.ImageParts = []acp.ImagePartRef{{Name: "one.png", DataURL: queueFeatureImage}}
	_, err := mgr.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, &session.PromptRunOpts{RequirePictures: true})
	if err != nil || !checked.Load() {
		t.Fatalf("file turn did not reach provider boundary: %v", err)
	}
}

func TestInvalidPictureCommandPreservesProfileAndOnce(t *testing.T) {
	mgr, sid := newPromptDeliverySession(t, func(*session.State) { t.Error("ran a refused prompt") })
	server := New(mgr.Cfg(), mgr, slog.Default(), mgr.Cfg().Paths.CWD)
	t.Cleanup(server.Drain)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	st := mgr.SessionByID(sid)
	once := "narrow"
	if _, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Toolset: &once, Turns: 1}); err != nil {
		t.Fatal(err)
	}
	before := st.GetSelectedToolset()
	raw := `{"input":"/toolset missing\ninspect","model":"agent","require_inline_files":true,"metadata":{"toolset":"lean"},"inline_files":[{"name":"orphan.png","data_url":"` + queueFeatureImage + `"}]}`
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/responses", strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-FoxxyCode-Session-ID", sid)
	req.Header.Set("Content-Type", "application/json")
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "invalid_picture_settings") {
		t.Fatalf("status=%d body=%s err=%v", res.StatusCode, body, err)
	}
	if overrides := st.TurnOverrides(); st.GetSelectedToolset() != before || len(overrides) != 1 || overrides[0].Value != once || overrides[0].TurnsLeft != 1 {
		t.Fatalf("refusal changed toolset to %q or overrides to %+v", st.GetSelectedToolset(), overrides)
	}
	if _, err := os.Stat(filepath.Join(session.AssetsPath(st.GetPersistedSessionDir()), "orphan.png")); !os.IsNotExist(err) {
		t.Fatalf("refused file left on disk: %v", err)
	}
}

func TestRemoteInvalidPictureCommandRestoresDraft(t *testing.T) {
	_, _, h, sid := newPromptDeliveryServer(t, func(*session.State) { t.Error("ran a refused prompt") })
	p := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "/toolset missing inspect"}}, ImageParts: []acp.ImagePartRef{{Name: "one.png", DataURL: queueFeatureImage}}}
	_, err := h.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil)
	if !remote.ImagesRefused(err) || !strings.Contains(err.Error(), "unknown toolset") {
		t.Fatalf("SSE settings refusal: %v", err)
	}
}

func TestMissingPlanRefusesFilesBeforeChangingSettings(t *testing.T) {
	var calls atomic.Int32
	_, mgr, h, sid := newPromptDeliveryServer(t, func(*session.State) { calls.Add(1) })
	p := acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "/toolset lean /permissions ask --once\nImplement @plans/absent.plan.md with diagram [image #1]"}}, ImageParts: []acp.ImagePartRef{{Name: "diagram.png", DataURL: queueFeatureImage}}}
	_, err := h.HandleSessionPromptWithSender(t.Context(), p, noopSender{}, nil)
	st := mgr.SessionByID(sid)
	if !remote.ImagesRefused(err) || calls.Load() != 0 || st.GetSelectedToolset() == "lean" || len(st.TurnOverrides()) != 0 {
		t.Fatalf("calls=%d, tools=%q, overrides=%+v, err=%v", calls.Load(), st.GetSelectedToolset(), st.TurnOverrides(), err)
	}
}

func TestExplicitAskPlanRefusesFilesBeforeGeneration(t *testing.T) {
	_, _, h, sid := newPromptDeliveryServer(t, func(s *session.State) { t.Error("runner invoked") })
	if err := h.HandleSessionSetMode(t.Context(), acp.SessionSetModeParams{SessionID: sid, ModeID: "ask"}); err != nil {
		t.Fatal(err)
	}
	_, err := h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{
		SessionID:  sid,
		Meta:       map[string]interface{}{plans.MetaRunPlanSlug: "test"},
		Prompt:     []acp.ContentBlock{{Type: "text", Text: "run"}},
		ImageParts: []acp.ImagePartRef{{Name: "diagram.png", DataURL: queueFeatureImage}},
	}, noopSender{}, nil)
	if !remote.ImagesRefused(err) {
		t.Fatalf("unclassified refusal: %v", err)
	}
}

type settingsDelayTransport func(*http.Request) (*http.Response, error)

func (f settingsDelayTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFirstPromptSettingsDuringConcurrentOverride(t *testing.T) {
	for _, caseName := range []string{"lostDefault", "revertedDefault", "externalChange"} {
		t.Run(caseName, func(t *testing.T) {
			ts, mgr, _, _ := newPromptDeliveryServer(t, func(s *session.State) { t.Error("runner invoked") })
			ch, release := make(chan struct{}), make(chan struct{})
			var block atomic.Bool
			rt := settingsDelayTransport(func(req *http.Request) (*http.Response, error) {
				if caseName != "lostDefault" && req.Method == http.MethodPatch && block.CompareAndSwap(true, false) {
					close(ch)
					<-release
				}
				resp, err := http.DefaultTransport.RoundTrip(req)
				if caseName == "lostDefault" && req.Method == http.MethodPost && block.CompareAndSwap(true, false) {
					close(ch)
					<-release
				}
				return resp, err
			})
			h, err := remote.NewHandler(remote.Options{BaseURL: ts.URL, HTTPClient: &http.Client{Transport: rt}})
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			res, err := h.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: mgr.Cfg().Paths.CWD})
			if err != nil {
				t.Fatal(err)
			}
			sid := res.SessionID
			change := func(mode string, n int) error {
				_, err := h.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Mode: &mode, Turns: n})
				return err
			}
			if err = change("ask", 0); err != nil {
				t.Fatal(err)
			}
			send := func() error {
				_, err := h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{
					SessionID:  sid,
					Prompt:     []acp.ContentBlock{{Type: "text", Text: "/model openai/gpt-4o\ninspect"}},
					ImageParts: []acp.ImagePartRef{{Name: "diagram.png", DataURL: queueFeatureImage}},
				}, noopSender{}, nil)
				if !remote.ImagesRefused(err) {
					t.Errorf("want refusal, got %v", err)
				}
				return nil
			}
			want := "ask"
			if caseName != "lostDefault" {
				_ = send()
				want = "debug"
			}
			done := make(chan error, 1)
			block.Store(true)
			go func() {
				if caseName == "lostDefault" {
					done <- send()
				} else {
					done <- change("plan", 1)
				}
			}()
			select {
			case <-ch:
			case err := <-done:
				t.Fatalf("ended early %v", err)
			case <-time.After(5 * time.Second):
				close(release)
				t.Fatal("not intercepted")
			}
			switch caseName {
			case "lostDefault":
				err = change("plan", 1)
			case "externalChange":
				_, err = mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Mode: &want})
			default:
				err = change("debug", 0)
			}
			close(release)
			if err != nil {
				t.Fatal(err)
			}
			err = <-done
			if caseName == "externalChange" {
				if err == nil || !strings.Contains(err.Error(), session.ErrSettingsChanged.Error()) {
					t.Fatalf("want conflict, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			snap, _ := h.SessionSettings(sid)
			server := mgr.SessionByID(sid)
			if snap.Mode != want || server.GetMode() != want {
				t.Fatalf("default=%q, want %q; server=%q overrides=%+v", snap.Mode, want, server.GetMode(), snap.Overrides)
			}
			for _, overrides := range [][]acp.TurnOverride{snap.Overrides, server.TurnOverrides()} {
				if caseName == "lostDefault" {
					if len(overrides) != 1 || overrides[0].Value != "plan" || overrides[0].TurnsLeft != 1 {
						t.Errorf("missing --once: %+v", overrides)
					}
				} else if len(overrides) > 0 {
					t.Errorf("stale --once: %+v", overrides)
				}
			}
		})
	}
}

func firstPhoto(sid, text string) acp.SessionPromptParams {
	return acp.SessionPromptParams{
		SessionID:  sid,
		Prompt:     []acp.ContentBlock{{Type: "text", Text: text}},
		ImageParts: []acp.ImagePartRef{{Name: "diagram.png", DataURL: queueFeatureImage}},
	}
}

func TestRefusedPhotoRespectsFirstExternalWrite(t *testing.T) {
	for _, field := range []string{"mode", "permission", "retry"} {
		t.Run(field, func(t *testing.T) {
			_, mgr, h, sid := newPromptDeliveryServer(t, func(*session.State) {
				if field != "retry" {
					t.Error("unexpected generation")
				}
			})
			ask, edit, debug, plan := "ask", "accept_edits", "debug", "plan"
			set := func(ch session.SettingsChange) {
				t.Helper()
				if _, err := h.ApplySessionSettings(t.Context(), sid, ch); err != nil {
					t.Fatal(err)
				}
			}
			set(session.SettingsChange{Mode: &ask, PermissionMode: &edit, SessionOnly: true})
			_, err := h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "/model openai/gpt-4o\ninspect"), noopSender{}, nil)
			if !remote.ImagesRefused(err) {
				t.Fatalf("expected refusal, got %v", err)
			}
			// No event stream. The next snapshot is the first this client sees.
			change := session.SettingsChange{PermissionMode: &ask, SessionOnly: true}
			if field == "mode" {
				change = session.SettingsChange{Mode: &debug}
			}
			if _, err = mgr.ApplySessionSettings(t.Context(), sid, change); err != nil {
				t.Fatal(err)
			}
			st := mgr.SessionByID(sid)
			switch field {
			case "mode":
				set(session.SettingsChange{Mode: &plan, Turns: 1})
			case "permission":
				set(session.SettingsChange{PermissionMode: &ask, Turns: 1, SessionOnly: true})
			default:
				if _, err = h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "inspect"), noopSender{}, nil); err != nil {
					t.Fatal(err)
				}
			}
			snap, err := h.SessionSettings(sid)
			if err != nil {
				t.Fatal(err)
			}
			if field == "mode" {
				if st.GetMode() != debug || snap.Mode != debug || snap.PermissionMode != edit {
					t.Fatalf("server mode=%s, client=%+v", st.GetMode(), snap)
				}
			} else if st.GetPermissionMode() != ask || snap.PermissionMode != ask || snap.Mode != ask {
				t.Fatalf("server permission=%s, client=%+v", st.GetPermissionMode(), snap)
			}
			if field != "retry" && len(st.TurnOverrides()) != 1 {
				t.Errorf("missing temporary choice: %+v", st.TurnOverrides())
			}
		})
	}
}

func TestFirstPhotoMixedModelAndReasoning(t *testing.T) {
	for _, picker := range []string{"model", "reasoning"} {
		t.Run(picker, func(t *testing.T) {
			var calls atomic.Int32
			mgr := newPromptDeliveryManager(t, func(st *session.State) {
				calls.Add(1)
				if st.GetSelectedModelID() != "openai/gpt-5" || st.GetSelectedReasoning() != "high" {
					t.Errorf("model=%q reasoning=%q", st.GetSelectedModelID(), st.GetSelectedReasoning())
				}
			})
			mgr.Cfg().Agent.Model = "openai/gpt-4o"
			_, _, h, sid := startPromptDeliveryServer(t, mgr)
			model, level := "openai/gpt-5", "high"
			for _, field := range []string{"model", "reasoning"} {
				var err error
				if field == picker {
					value := model
					if field == "reasoning" {
						value = level
					}
					_, err = h.HandleSessionSetConfigOption(t.Context(), acp.SessionSetConfigOptionParams{SessionID: sid, ConfigID: field, Value: value})
				} else {
					ch := session.SettingsChange{Model: &model}
					if field == "reasoning" {
						ch = session.SettingsChange{Reasoning: &level}
					}
					_, err = h.ApplySessionSettings(t.Context(), sid, ch)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if _, err := h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "inspect"), noopSender{}, nil); err != nil || calls.Load() != 1 {
				t.Fatalf("calls=%d, err=%v", calls.Load(), err)
			}
		})
	}
}

func TestInvalidPhotoMetadataRestoresDraft(t *testing.T) {
	_, mgr, h, sid := newPromptDeliveryServer(t, func(*session.State) { t.Error("unexpected generation") })
	_, err := h.HandleSessionSetConfigOption(t.Context(), acp.SessionSetConfigOptionParams{SessionID: sid, ConfigID: "reasoning", Value: "high"})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a server configuration change after selection but before POST.
	next := reasoningHTTPConfig()
	next.Paths = mgr.Cfg().Paths
	next.Agent.Model = "openai/gpt-4o"
	mgr.ReplaceConfig(next)
	_, err = h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "inspect"), noopSender{}, nil)
	if !remote.ImagesRefused(err) {
		t.Fatalf("unclassified refusal: %v", err)
	}
}

func TestRefusedPhotoRetryChecksRevision(t *testing.T) {
	ts, mgr, _, _ := newPromptDeliveryServer(t, func(*session.State) { t.Error("unexpected generation") })
	var posts atomic.Int32
	rt := settingsDelayTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodPost && posts.Add(1) == 2 {
			// A browser changes permissions after the retry read its snapshot.
			ask := "ask"
			_, err := mgr.ApplySessionSettings(req.Context(), req.Header.Get("X-FoxxyCode-Session-ID"),
				session.SettingsChange{PermissionMode: &ask, SessionOnly: true})
			if err != nil {
				return nil, err
			}
		}
		return http.DefaultTransport.RoundTrip(req)
	})
	h, err := remote.NewHandler(remote.Options{BaseURL: ts.URL, HTTPClient: &http.Client{Transport: rt}})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	res, err := h.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: mgr.Cfg().Paths.CWD})
	if err != nil {
		t.Fatal(err)
	}
	sid := res.SessionID
	edit := "accept_edits"
	if _, err = h.ApplySessionSettings(t.Context(), sid, session.SettingsChange{PermissionMode: &edit, SessionOnly: true}); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"/model openai/gpt-4o\ninspect", "inspect"} {
		_, err = h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, text), noopSender{}, nil)
		if !remote.ImagesRefused(err) {
			t.Fatalf("expected refusal, got %v", err)
		}
	}
	if !strings.Contains(err.Error(), session.ErrSettingsChanged.Error()) || mgr.SessionByID(sid).GetPermissionMode() != "ask" {
		t.Fatalf("expected conflict preserving ask, got %v", err)
	}
}

func TestInterruptedPhotoRespectsConcurrentSettings(t *testing.T) {
	for _, variant := range []string{"permanent", "temporary", "two turns"} {
		t.Run(variant, func(t *testing.T) {
			var calls atomic.Int32
			mode := make(chan string, 2)
			ts, mgr, _, _ := newPromptDeliveryServer(t, func(st *session.State) {
				calls.Add(1)
				if variant == "permanent" {
					mode <- st.EffectivePermissionMode()
				} else {
					mode <- st.EffectiveToolset()
				}
			})
			var posts atomic.Int32
			rt := settingsDelayTransport(func(req *http.Request) (*http.Response, error) {
				if req.Method == http.MethodPost && req.URL.Path == "/v1/responses" {
					if posts.Add(1) == 1 {
						res, err := http.DefaultTransport.RoundTrip(req)
						if err != nil {
							return nil, err
						}
						_, _ = io.Copy(io.Discard, res.Body)
						_ = res.Body.Close()
						if res.StatusCode != http.StatusBadRequest {
							t.Errorf("first request status=%d", res.StatusCode)
						}
						return nil, io.ErrUnexpectedEOF
					}
					if variant == "permanent" {
						ask := "ask"
						_, err := mgr.ApplySessionSettings(req.Context(), req.Header.Get("X-FoxxyCode-Session-ID"), session.SettingsChange{PermissionMode: &ask, SessionOnly: true})
						if err != nil {
							return nil, err
						}
					}
				}
				return http.DefaultTransport.RoundTrip(req)
			})
			h, err := remote.NewHandler(remote.Options{BaseURL: ts.URL, HTTPClient: &http.Client{Transport: rt}})
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			res, err := h.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: mgr.Cfg().Paths.CWD})
			if err != nil {
				t.Fatal(err)
			}
			sid := res.SessionID
			edit := "bypass"
			selection := session.SettingsChange{PermissionMode: &edit}
			if variant != "permanent" {
				edit = "lean"
				selection = session.SettingsChange{Toolset: &edit}
			}
			if _, err = h.ApplySessionSettings(t.Context(), sid, selection); err != nil {
				t.Fatal(err)
			}
			_, err = h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "/model openai/gpt-4o\ninspect"), noopSender{}, nil)
			if err == nil || calls.Load() != 0 {
				t.Fatal("precondition", err, calls.Load())
			}
			if variant != "permanent" {
				narrow := "narrow"
				turns := 1
				if variant == "two turns" {
					turns = 2
				}
				_, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Toolset: &narrow, Turns: turns})
				if err != nil {
					t.Fatal(err)
				}
			}
			_, err = h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "inspect"), noopSender{}, nil)
			st := mgr.SessionByID(sid)
			if variant == "permanent" {
				if !remote.ImagesRefused(err) || calls.Load() != 0 || st.GetPermissionMode() != "ask" {
					t.Fatalf("retry should have been rejected: err=%v runs=%d permission=%s", err, calls.Load(), st.GetPermissionMode())
				}
				snap, e := h.SessionSettings(sid)
				if e != nil || snap.PermissionMode != "ask" {
					t.Fatalf("client permission=%s err=%v", snap.PermissionMode, e)
				}
				return
			}
			if err != nil || calls.Load() != 1 || <-mode != "narrow" {
				t.Fatalf("temporary choice lost: %v", err)
			}
			if variant == "two turns" {
				if st.GetSelectedToolset() == edit {
					t.Fatal("second temporary turn was disarmed")
				}
				_, err = h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "again"), noopSender{}, nil)
				if err != nil || calls.Load() != 2 || <-mode != "narrow" {
					t.Fatalf("second temporary choice lost: %v", err)
				}
			}
			if st.GetSelectedToolset() != edit || len(st.TurnOverrides()) != 0 {
				t.Fatalf("held default missing: toolset=%q, overrides=%v", st.GetSelectedToolset(), st.TurnOverrides())
			}
		})
	}
}

func TestRefusedTemporaryPermission(t *testing.T) {
	for _, variant := range []string{"permanent", "once", "once-plus-mode"} {
		t.Run(variant, func(t *testing.T) {
			called := make(chan string, 2)
			_, mgr, h, sid := newPromptDeliveryServer(t, func(st *session.State) { called <- st.EffectivePermissionMode() })
			perm, ask, mode := "bypass", "ask", "debug"
			if variant == "once-plus-mode" {
				if _, err := h.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Mode: &mode}); err != nil {
					t.Fatal(err)
				}
			}
			ch := session.SettingsChange{PermissionMode: &perm}
			if variant != "permanent" {
				ch.Turns = 1
			}
			if _, err := h.ApplySessionSettings(t.Context(), sid, ch); err != nil {
				t.Fatal(err)
			}
			_, err := h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "/model openai/gpt-4o\ninspect"), noopSender{}, nil)
			if !remote.ImagesRefused(err) || len(called) != 0 {
				t.Fatal("precondition", err, len(called))
			}
			snap, err := mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{PermissionMode: &ask, SessionOnly: true})
			if err != nil {
				t.Fatal(err)
			}
			if snap.PermissionMode != "ask" {
				t.Fatalf("expected ask, got %+v", snap)
			}
			_, err = h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "inspect"), noopSender{}, nil)
			if err != nil || len(called) != 1 {
				t.Fatalf("retry: %v, runs=%d", err, len(called))
			}
			if actual := <-called; actual != ask {
				t.Fatalf("after newer explicit ask (%v), retry ran with %q", snap.WrittenDefaults, actual)
			}
		})
	}
}

func TestRemoteAskSurvivesSelectorPatch(t *testing.T) {
	for _, variant := range []string{"control", "model", "reasoning"} {
		t.Run(variant, func(t *testing.T) {
			called := make(chan string, 2)
			mgr, sid := newPromptDeliverySession(t, func(st *session.State) { called <- st.EffectiveMode() })
			_, _, h, _ := startPromptDeliveryServer(t, mgr)
			if err := h.HandleSessionSetMode(t.Context(), acp.SessionSetModeParams{SessionID: sid, ModeID: "ask"}); err != nil {
				t.Fatal(err)
			}
			if variant != "control" {
				value := "openai/gpt-5"
				if variant == "reasoning" {
					value = "high"
				}
				_, err := h.HandleSessionSetConfigOption(t.Context(), acp.SessionSetConfigOptionParams{SessionID: sid, ConfigID: variant, Value: value})
				if err != nil {
					t.Fatal(err)
				}
			}
			_, err := h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "inspect"), noopSender{}, nil)
			if err != nil || len(called) != 1 {
				t.Fatalf("next: %v, runs=%d", err, len(called))
			}
			if actual := <-called; actual != "ask" {
				t.Fatalf("expected read-only ask, got %q", actual)
			}
		})
	}
}

func TestMixedRetryKeepsIndependentDefault(t *testing.T) {
	for _, variant := range []string{"control", "newer"} {
		t.Run(variant, func(t *testing.T) {
			called := make(chan string, 3)
			ts, mgr, _, _ := newPromptDeliveryServer(t, func(st *session.State) { called <- st.EffectiveToolset() })
			var armed atomic.Bool
			var h *remote.Handler
			var sid string
			var err error
			rt := settingsDelayTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method == "PATCH" && armed.CompareAndSwap(true, false) {
					ask := "ask"
					if _, e := h.ApplySessionSettings(r.Context(), sid, session.SettingsChange{PermissionMode: &ask, SessionOnly: true}); e != nil {
						return nil, e
					}
				}
				return http.DefaultTransport.RoundTrip(r)
			})
			h, err = remote.NewHandler(remote.Options{BaseURL: ts.URL, HTTPClient: &http.Client{Transport: rt}})
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			res, err := h.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: mgr.Cfg().Paths.CWD})
			if err != nil {
				t.Fatal(err)
			}
			sid = res.SessionID
			lean, narrow, edit, perm := "lean", "narrow", "accept_edits", "bypass"
			if _, err := h.ApplySessionSettings(t.Context(), sid, session.SettingsChange{PermissionMode: &perm, Toolset: &lean}); err != nil {
				t.Fatal(err)
			}
			_, err = h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "/model openai/gpt-4o\ninspect"), noopSender{}, nil)
			if !remote.ImagesRefused(err) || len(called) != 0 {
				t.Fatal("precondition", err, len(called))
			}
			_, err = mgr.ApplySessionSettings(t.Context(), sid, session.SettingsChange{PermissionMode: &edit, Toolset: &narrow, Turns: 1})
			if err != nil {
				t.Fatal(err)
			}
			armed.Store(variant == "newer")
			for i, want := range []string{narrow, lean} {
				_, err = h.HandleSessionPromptWithSender(t.Context(), firstPhoto(sid, "inspect"), noopSender{}, nil)
				if err != nil || len(called) != 1 {
					t.Fatalf("retry %d: %v, runs=%d", i, err, len(called))
				}
				if actual := <-called; actual != want {
					t.Fatalf("turn %d: expected %q, got %q after independent permission update", i+1, want, actual)
				}
			}
			if armed.Load() {
				t.Fatal("no conditional PATCH")
			}
			if variant == "newer" && mgr.SessionByID(sid).GetPermissionMode() != "ask" {
				t.Fatal("toolset restoration also restored stale permissions")
			}
		})
	}
}
