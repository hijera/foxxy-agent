//go:build http

package httpserver

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cucumber/godog"
	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

type idempotencyFeature struct {
	root          string
	srv           *Server
	calls         int
	first, second *httptest.ResponseRecorder
}

func (s *idempotencyFeature) boot() {
	cfg := &config.Config{Paths: config.Paths{Home: s.root, CWD: s.root}, Agent: config.Agent{Model: "fake/model"}, Models: []config.ModelEntry{{Model: "fake/model"}}}
	runner := func(_ context.Context, st *session.State, prompt []acp.ContentBlock, snd acp.UpdateSender) (string, error) {
		s.calls++
		st.AddMessage(llm.Message{Role: llm.RoleUser, Content: prompt[0].Text})
		st.AddMessage(llm.Message{Role: llm.RoleAssistant, Content: "original answer"})
		_ = snd.SendSessionUpdate(st.GetID(), acp.MessageChunkUpdate{SessionUpdate: acp.UpdateTypeAgentMessageChunk, Content: acp.ContentBlock{Type: acp.ContentTypeText, Text: "original answer"}})
		return string(acp.StopReasonEndTurn), nil
	}
	mgr := session.NewManager(cfg, noopSender{}, runner, slog.Default(), s.root, &session.FileStore{Root: filepath.Join(s.root, "sessions")})
	s.srv = New(cfg, mgr, slog.Default(), s.root)
}

func (s *idempotencyFeature) request(key, input string, stream bool) *httptest.ResponseRecorder {
	return s.requestOrigin(key, input, stream, "")
}

func (s *idempotencyFeature) requestOrigin(key, input string, stream bool, origin string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(fmt.Sprintf(`{"model":"agent","input":%q,"stream":%t}`, input, stream)))
	req.Header.Set("Idempotency-Key", key)
	if origin != "" {
		req.Header.Set(session.OriginHeader, origin)
	}
	w := httptest.NewRecorder()
	s.srv.Handler().ServeHTTP(w, req)
	return w
}

func TestResponseIdempotencyFeature(t *testing.T) {
	s := &idempotencyFeature{root: t.TempDir()}
	suite := godog.TestSuite{Name: "response-idempotency", Options: &godog.Options{Format: "pretty", Paths: []string{"../../features/response_idempotency.feature"}, TestingT: t, Strict: true}, ScenarioInitializer: func(sc *godog.ScenarioContext) {
		sc.Step(`^a persisted response session$`, func() error { s.boot(); return nil })
		sc.Step(`^a response request with an idempotency key completes$`, func() error {
			s.first = s.request("request-1", "fix it", true)
			if s.first.Code != 200 {
				return fmt.Errorf("status %d: %s", s.first.Code, s.first.Body.String())
			}
			return nil
		})
		sc.Step(`^the server is restarted and the same request is sent again$`, func() error { s.srv.Drain(); s.boot(); s.second = s.request("request-1", "fix it", true); return nil })
		sc.Step(`^the original response is replayed without another agent run$`, func() error {
			if s.calls != 1 || s.second.Code != s.first.Code || s.second.Body.String() != s.first.Body.String() || s.second.Header().Get("X-FoxxyCode-Session-ID") != s.first.Header().Get("X-FoxxyCode-Session-ID") {
				return fmt.Errorf("calls=%d, replay status=%d, body=%s", s.calls, s.second.Code, s.second.Body.String())
			}
			return nil
		})
	}}
	if suite.Run() != 0 {
		t.Fatal("response idempotency feature failed")
	}
	s.srv.Drain()
}

func TestResponseIdempotencyRejectsChangedPayload(t *testing.T) {
	s := &idempotencyFeature{root: t.TempDir()}
	s.boot()
	defer s.srv.Drain()
	s.request("same-key", "first", false)
	w := s.request("same-key", "changed", false)
	if w.Code != 409 || s.calls != 1 {
		t.Fatalf("status=%d calls=%d", w.Code, s.calls)
	}
}

func TestResponseIdempotencyAllowsIntentionalNewSubmissions(t *testing.T) {
	s := &idempotencyFeature{root: t.TempDir()}
	s.boot()
	defer s.srv.Drain()
	for _, key := range []string{"first", "second", "", ""} {
		w := s.request(key, "same text", false)
		if w.Code != 200 {
			t.Fatalf("key=%q status=%d", key, w.Code)
		}
	}
	if s.calls != 4 {
		t.Fatalf("intentional requests suppressed: calls=%d", s.calls)
	}
}

func TestResponseIdempotencyKeepsOpaqueKeysDistinct(t *testing.T) {
	s := &idempotencyFeature{root: t.TempDir()}
	s.boot()
	defer s.srv.Drain()
	for _, key := range []string{`"request-1"`, `"request-\u0031"`, "[1,2]", "[1, 2]"} {
		w := s.request(key, "same text", false)
		if w.Code != 200 || w.Header().Get("Idempotency-Replayed") != "" {
			t.Fatalf("distinct key %q was replayed: status=%d headers=%v", key, w.Code, w.Header())
		}
	}
	if s.calls != 4 {
		t.Fatalf("different keys started %d turns, want 4", s.calls)
	}
}

func TestResponseIdempotencyUnpublishedLegacyClaimIsInterrupted(t *testing.T) {
	s := &idempotencyFeature{root: t.TempDir()}
	s.boot()
	defer s.srv.Drain()
	dir := filepath.Join(s.srv.mgr.FileStore().Root, ".response_requests", session.ObservationHash("claim-crash"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		w := s.request("claim-crash", "fix it", false)
		if w.Code != 202 || s.calls != 0 || !strings.Contains(w.Body.String(), "interrupted") {
			t.Fatalf("retry %d: status=%d calls=%d body=%s", i, w.Code, s.calls, w.Body.String())
		}
	}
}

func TestResponseIdempotencyInterruptedClaimDoesNotRun(t *testing.T) {
	s := &idempotencyFeature{root: t.TempDir()}
	s.boot()
	defer s.srv.Drain()
	_, _, err := s.srv.mgr.FileStore().ClaimResponseRequest("crashed", session.ObservationHash("/v1/responses", "", `{"model":"agent","input":"fix it","stream":false}`), "")
	if err != nil {
		t.Fatal(err)
	}
	w := s.request("crashed", "fix it", false)
	if w.Code != 202 || s.calls != 0 || !strings.Contains(w.Body.String(), "interrupted") {
		t.Fatalf("status=%d calls=%d body=%s", w.Code, s.calls, w.Body.String())
	}
}

func TestResponseIdempotencyActiveClaimDoesNotRun(t *testing.T) {
	s := &idempotencyFeature{root: t.TempDir()}
	s.boot()
	defer s.srv.Drain()
	_, _, err := s.srv.mgr.FileStore().ClaimResponseRequest("active", session.ObservationHash("/v1/responses", "", `{"model":"agent","input":"fix it","stream":false}`), "")
	if err != nil {
		t.Fatal(err)
	}
	s.srv.responseRequests.Store("active", true)
	w := s.request("active", "fix it", false)
	if w.Code != 202 || s.calls != 0 || !strings.Contains(w.Body.String(), "in_progress") {
		t.Fatalf("status=%d calls=%d body=%s", w.Code, s.calls, w.Body.String())
	}
}

func TestResponseIdempotencyCORSHeaders(t *testing.T) {
	s := &idempotencyFeature{root: t.TempDir()}
	s.boot()
	defer s.srv.Drain()
	s.srv.activeCfg().HTTPServer.CORS = config.HTTPCORSConfig{Enabled: true, AllowedOrigins: []string{"https://first.example", "https://second.example"}}
	preflight := httptest.NewRequest("OPTIONS", "/v1/responses", nil)
	preflight.Header.Set("Origin", "https://first.example")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	w := httptest.NewRecorder()
	s.srv.Handler().ServeHTTP(w, preflight)
	for _, header := range []string{"Idempotency-Key", session.OriginHeader} {
		if !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), header) {
			t.Fatalf("%s not allowed", header)
		}
	}
	for _, origin := range []string{"https://first.example", "https://second.example"} {
		r := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(`{"model":"agent","input":"hello"}`))
		r.Header.Set("Idempotency-Key", "cors")
		r.Header.Set("Origin", origin)
		w = httptest.NewRecorder()
		s.srv.Handler().ServeHTTP(w, r)
		if w.Header().Get("Access-Control-Allow-Origin") != origin {
			t.Fatalf("replayed stale CORS policy: %v", w.Header())
		}
	}
}

func TestResponseIdempotencyIncludesAndValidatesSessionOrigin(t *testing.T) {
	s := &idempotencyFeature{root: t.TempDir()}
	s.boot()
	defer s.srv.Drain()
	first := s.request("origin-key", "local text", false)
	if first.Code != 200 {
		t.Fatalf("first status = %d", first.Code)
	}
	printRun := s.requestOrigin("origin-key", "print text", false, session.PrintOrigin)
	if printRun.Code != 200 || printRun.Header().Get("Idempotency-Replayed") != "" || s.calls != 2 {
		t.Fatalf("print request conflicted with the local response: status=%d calls=%d headers=%v", printRun.Code, s.calls, printRun.Header())
	}
	printReplay := s.requestOrigin("origin-key", "print text", false, session.PrintOrigin)
	if printReplay.Code != 200 || printReplay.Header().Get("Idempotency-Replayed") != "true" || s.calls != 2 {
		t.Fatalf("print response was not replayed in its own origin: status=%d calls=%d headers=%v", printReplay.Code, s.calls, printReplay.Header())
	}
	localReplay := s.request("origin-key", "local text", false)
	if localReplay.Code != 200 || localReplay.Header().Get("Idempotency-Replayed") != "true" || s.calls != 2 {
		t.Fatalf("local response was not replayed in its own origin: status=%d calls=%d headers=%v", localReplay.Code, s.calls, localReplay.Header())
	}
	invalid := s.requestOrigin("origin-key", "same text", false, "gateway")
	if invalid.Code != http.StatusBadRequest || s.calls != 2 {
		t.Fatalf("invalid origin: status=%d calls=%d", invalid.Code, s.calls)
	}
}

func TestResponseIdempotencyReplaysBareLegacyPrintReceipt(t *testing.T) {
	s := &idempotencyFeature{root: t.TempDir()}
	s.boot()
	defer s.srv.Drain()
	seed := s.requestOrigin("seed-print-session", "seed", false, session.PrintOrigin)
	if seed.Code != http.StatusOK {
		t.Fatalf("seed print session: status=%d", seed.Code)
	}
	sessionID := seed.Header().Get("X-FoxxyCode-Session-ID")
	s.calls = 0
	body := `{"model":"agent","input":"fix it","stream":false}`
	receipt, claimed, err := s.srv.mgr.FileStore().ClaimResponseRequest("legacy-print", session.ObservationHash("/v1/responses", "", body), sessionID)
	if err != nil || !claimed {
		t.Fatalf("seed legacy receipt: claimed=%v err=%v", claimed, err)
	}
	file, err := receipt.CreateBody()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("legacy answer"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	receipt.Completed = true
	receipt.Code = http.StatusOK
	if err := receipt.Save(); err != nil {
		t.Fatal(err)
	}
	w := s.requestOrigin("legacy-print", "fix it", false, session.PrintOrigin)
	if w.Code != http.StatusOK || w.Header().Get("Idempotency-Replayed") != "true" || w.Body.String() != "legacy answer" || s.calls != 0 {
		t.Fatalf("legacy replay: status=%d replayed=%q body=%q calls=%d", w.Code, w.Header().Get("Idempotency-Replayed"), w.Body.String(), s.calls)
	}
}
