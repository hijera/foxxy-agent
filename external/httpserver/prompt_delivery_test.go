//go:build http

package httpserver

import (
	"bytes"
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
