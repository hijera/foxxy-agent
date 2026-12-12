//go:build http

package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func TestWorkspaceConflictUsesThePersistedWorkspace(t *testing.T) {
	workspaceA, workspaceB := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(workspaceA, "notes.txt"), []byte("from A"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &session.FileStore{Root: filepath.Join(t.TempDir(), "sessions")}
	cfg := &config.Config{Agent: config.Agent{Model: "openai/gpt-4o"}, Models: []config.ModelEntry{{Model: "openai/gpt-4o"}}}
	var runs atomic.Int32
	runner := func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		runs.Add(1)
		return string(acp.StopReasonEndTurn), nil
	}
	mgrA := session.NewManager(cfg, noopSender{}, runner, slog.Default(), workspaceA, store)
	mgrB := session.NewManager(cfg, noopSender{}, runner, slog.Default(), workspaceA, store)
	srv := New(cfg, mgrA, slog.Default(), workspaceA)
	t.Cleanup(srv.Drain)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	sn, err := mgrA.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: workspaceA})
	if err != nil {
		t.Fatal(err)
	}
	stB, err := mgrB.LoadPersistedSession(context.Background(), sn.SessionID, workspaceA)
	if err != nil {
		t.Fatal(err)
	}
	switchErr := make(chan error, 1)
	mgrA.SetComposerTurnLockHookForTest(func(string) {
		switchErr <- mgrB.SetSessionWorkspace(context.Background(), stB, workspaceB)
	})
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/responses", strings.NewReader(`{"model":"agent","input":"hello","attachments":[{"path":"notes.txt"}],"stream":false}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-FoxxyCode-Session-ID", sn.SessionID)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)
	if err := <-switchErr; err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusConflict {
		t.Errorf("status = %d, want 409 after another manager changed the workspace; runs = %d", res.StatusCode, runs.Load())
	}
}

func TestStreamedAttachmentErrorsAreJSON(t *testing.T) {
	root := t.TempDir()
	store := &session.FileStore{Root: filepath.Join(t.TempDir(), "sessions")}
	cfg := &config.Config{Agent: config.Agent{Model: "openai/gpt-4o"}, Models: []config.ModelEntry{{Model: "openai/gpt-4o"}}}
	mgr := session.NewManager(cfg, noopSender{}, func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return string(acp.StopReasonEndTurn), nil
	}, slog.Default(), root, store)
	srv := New(cfg, mgr, slog.Default(), root)
	t.Cleanup(srv.Drain)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	sn, err := mgr.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: root})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/responses", strings.NewReader(`{"model":"agent","input":"hello","attachments":[{"path":"\u0001"}],"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-FoxxyCode-Session-ID", sn.SessionID)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	payload, _ := io.ReadAll(res.Body)
	frame := strings.TrimPrefix(strings.TrimSpace(string(payload)), "data: ")
	if !json.Valid([]byte(frame)) {
		t.Fatalf("streamed error is not JSON: %q", payload)
	}
}

func TestStreamedLineRangeUsesAnErrorFrame(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("one line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &session.FileStore{Root: filepath.Join(t.TempDir(), "sessions")}
	cfg := &config.Config{Agent: config.Agent{Model: "openai/gpt-4o"}, Models: []config.ModelEntry{{Model: "openai/gpt-4o"}}}
	mgr := session.NewManager(cfg, noopSender{}, func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return string(acp.StopReasonEndTurn), nil
	}, slog.Default(), root, store)
	srv := New(cfg, mgr, slog.Default(), root)
	t.Cleanup(srv.Drain)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	sn, err := mgr.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: root})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/responses", strings.NewReader(`{"model":"agent","input":"hello","attachments":[{"path":"notes.txt","source":{"startLine":9}}],"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-FoxxyCode-Session-ID", sn.SessionID)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	payload, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(payload), "invalid attachment line range") {
		t.Fatalf("status = %d body = %q", res.StatusCode, payload)
	}
}
