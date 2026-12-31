//go:build cli && http

package cli

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/external/httpserver"
	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/remote"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// Block either the capability read or the POST itself. In the first
// case the stale command can be removed, in the second the server must
// reject the request before it changes the session or publishes a row.
func TestRemotePermissionDuringUpload(t *testing.T) {
	for _, blockPost := range []bool{false, true} {
		for _, queued := range []bool{false, true} {
			t.Run(fmt.Sprintf("queued=%v/post=%v", queued, blockPost), func(t *testing.T) {
				a := multimodalApp(t)
				cfg, home := permissionTestConfig(t)
				started := make(chan string, 1)
				mgr := session.NewManager(cfg, noopUpdateSender{}, func(_ context.Context, s *session.State, _ []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
					started <- s.EffectivePermissionMode()
					return string(acp.StopReasonEndTurn), nil
				}, slog.New(slog.DiscardHandler), home, &session.FileStore{Root: filepath.Join(home, "sessions")})
				init, err := mgr.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: home})
				if err != nil {
					t.Fatal(err)
				}
				a.sessionID = init.SessionID
				st := mgr.SessionByID(a.sessionID)
				if queued {
					st.OpenMessageQueue()
					defer st.CloseMessageQueue()
				}
				api := httpserver.New(cfg, mgr, slog.New(slog.DiscardHandler), home)
				defer api.Drain()
				mux := api.Handler()
				blocked, release := make(chan struct{}, 1), make(chan struct{})
				ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if (!blockPost && r.URL.Path == "/foxxycode/info") || (blockPost && r.Method == http.MethodPost) {
						blocked <- struct{}{}
						<-release
					}
					mux.ServeHTTP(w, r)
				}))
				defer ts.Close()
				h, err := remote.NewHandler(remote.Options{BaseURL: ts.URL})
				if err != nil {
					t.Fatal(err)
				}
				defer h.Close()
				a.mgr = h
				a.remoteURL = ts.URL
				a.tasksReading = true
				a.remoteTurnActive = queued
				a.queuePreference = session.QueueModeSteer
				a.editor.SetText("/permissions bypass /debug inspect ")
				var buf bytes.Buffer
				if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
					t.Fatal(err)
				}
				a.attachImage(buf.Bytes(), "image/png", "shot.png")
				a.editor.HandleInput([]byte("\r"))
				select {
				case <-blocked:
				case <-time.After(4 * time.Second):
					close(release)
					t.Fatal("missing request")
				}
				a.onSubmit("/permissions ask")
				deadline := time.Now().Add(4 * time.Second)
				for a.permissionOrder[a.sessionID].applied.Load() < 2 && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				applied := a.permissionOrder[a.sessionID].applied.Load()
				before := st.GetPermissionMode()
				close(release)
				a.workers.Wait()
				a.stopSpinner()
				a.Close()
				if applied != 2 || before != "ask" {
					t.Fatalf("ask was not applied: seq=%d mode=%s", applied, before)
				}
				if st.GetPermissionMode() != "ask" || config.ReadDefaultPermissionMode(home) != "ask" {
					t.Fatalf("stale command changed permissions: session=%q default=%q", st.GetPermissionMode(), config.ReadDefaultPermissionMode(home))
				}
				if blockPost {
					if len(started) != 0 || len(st.QueuedMessages()) != 0 || st.GetMode() == "debug" {
						t.Fatal("stale POST was accepted")
					}
					return
				}
				if st.GetMode() != "debug" {
					t.Fatal("unrelated mode lost")
				}
				if queued {
					rows := st.QueuedMessages()
					if len(rows) != 1 || len(rows[0].ImageParts) != 1 {
						t.Fatalf("queue: %v", rows)
					}
				} else if len(started) != 1 || <-started != "ask" {
					t.Fatal("expected one turn with ask")
				}
			})
		}
	}
}
