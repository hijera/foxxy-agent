//go:build http

package httpserver

// Godog harness for features/session_goal_http.feature: the session goal
// through POST /v1/responses (the /goal command and the supervisor's turns in
// the stream) and the goal route, with the real agent runner over a stub
// model and a scripted supervisor check.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/cucumber/godog"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/agent"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

type goalHTTPState struct {
	root      string
	ts        *httptest.Server
	srv       *Server
	mgr       *session.Manager
	sid       string
	stream    string
	goalID    string
	checks    int
	interrupt bool
	mu        sync.Mutex
}

func (s *goalHTTPState) close() {
	if s.ts != nil {
		s.ts.Close()
	}
	if s.srv != nil {
		s.srv.Drain()
	}
}

func (s *goalHTTPState) server() error {
	cfg := &config.Config{
		Paths:     config.Paths{Home: s.root, CWD: s.root},
		Providers: []config.ProviderConfig{{Name: "fake", Type: "openai", APIKey: "test"}},
		Models:    []config.ModelEntry{{Model: "fake/model", MaxTokens: 100, ReasoningLevels: &[]string{"low", "medium", "high"}, ReasoningDefault: "medium", Multimodal: true}},
		Agent:     config.Agent{Model: "fake/model"},
	}
	factory := func(llm.ProviderInput) (llm.Provider, error) { return cannedSummaryProvider{}, nil }
	runner := func(ctx context.Context, st *session.State, prompt []acp.ContentBlock, snd acp.UpdateSender) (string, error) {
		if s.interrupt {
			st.SetTurnStopNotice("the worker reached its step limit")
			return string(acp.StopReasonMaxTurns), nil
		}
		ag := agent.NewAgent(cfg, st, snd, slog.Default())
		ag.SetProviderFactory(factory)
		return ag.Run(ctx, prompt)
	}
	s.mgr = session.NewManager(cfg, noopSender{}, runner, slog.Default(), s.root, &session.FileStore{Root: s.root + "/sessions"})
	s.mgr.SetGoalJudge(func(_ context.Context, _ *config.Config, st *session.State, _ session.GoalCheckRequest) (session.GoalCheckResult, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.checks++
		if s.interrupt {
			_, _, err := s.mgr.EnqueueTurnMessageWithMode(st.ID, "/goal pause", session.QueueModeAfterTurn, nil)
			return session.GoalCheckResult{Verdict: session.GoalVerdictMet}, err
		}
		if s.checks == 1 {
			return session.GoalCheckResult{Verdict: session.GoalVerdictNotMet, Reason: "no fix yet", Remaining: []string{"ship the fix"}}, nil
		}
		return session.GoalCheckResult{Verdict: session.GoalVerdictMet, Reason: "shipped"}, nil
	})
	s.srv = New(cfg, s.mgr, slog.Default(), s.root)
	s.srv.agentProviderFactory = factory
	s.ts = httptest.NewServer(s.srv.Handler())
	res, err := s.mgr.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: s.root})
	if err != nil {
		return err
	}
	s.sid = res.SessionID
	return nil
}

func (s *goalHTTPState) serverWithInterruptedGoal() error {
	s.interrupt = true
	return s.server()
}

func (s *goalHTTPState) streamCarriesInterruption() error {
	for _, frame := range strings.Split(s.stream, "\n\n") {
		data, ok := strings.CutPrefix(frame, "event: foxxycode_meta\ndata: ")
		if !ok {
			continue
		}
		var result struct {
			Metadata map[string]string `json:"metadata"`
		}
		if err := json.Unmarshal([]byte(data), &result); err != nil {
			return err
		}
		m := result.Metadata
		if m["stop_reason"] != "end_turn" || m["stop_notice"] != "" || m["goal_interruption_stop_reason"] != "max_turns" ||
			m["goal_interruption_reason"] != "the worker reached its step limit" || m["goal_interruption_queue_allowed"] != "true" {
			return fmt.Errorf("unexpected terminal metadata: %v", m)
		}
		return nil
	}
	return fmt.Errorf("no terminal metadata in the stream")
}

func (s *goalHTTPState) sendStreamed(prompt string) error {
	return s.sendPromptBody(map[string]interface{}{"model": "agent", "input": prompt, "stream": true})
}

func (s *goalHTTPState) sendGoalWithPicture() error {
	return s.sendPromptBody(map[string]interface{}{
		"model": "agent", "input": "/goal inspect the picture", "stream": true,
		"inline_files": []acp.ImagePartRef{{Name: "goal.png", DataURL: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+xk5sAAAAASUVORK5CYII="}},
		"attachments":  []map[string]any{{"path": "reference.txt", "source": map[string]string{"literal": "picture reference"}}},
	})
}

func (s *goalHTTPState) kickoffCarriesPicture() error {
	for _, msg := range s.mgr.SessionByID(s.sid).GetMessages() {
		if msg.GoalTurn == nil || msg.GoalTurn.Kind != acp.GoalTurnKickoff {
			continue
		}
		if len(msg.ImageParts) == 1 && msg.ImageParts[0].Name == "goal.png" && strings.Contains(msg.Content, "picture reference") {
			return nil
		}
		return fmt.Errorf("the kickoff lost the picture or reference text")
	}
	return fmt.Errorf("the transcript has no goal kickoff")
}

// sendPromptBody posts one prompt and keeps the answer body, streamed or not.
func (s *goalHTTPState) sendPromptBody(body map[string]interface{}) error {
	buf, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, s.ts.URL+"/v1/responses", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-FoxxyCode-Session-ID", s.sid)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	payload, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("POST /v1/responses status %d: %s", res.StatusCode, payload)
	}
	s.stream = string(payload)
	return nil
}

func (s *goalHTTPState) streamCarriesGoal() error {
	for _, want := range []string{"event: goal_turn", `"kind":"kickoff"`, `"kind":"continue"`, "event: session_goal", `"status":"complete"`} {
		if !strings.Contains(s.stream, want) {
			return fmt.Errorf("the stream lacks %s:\n%s", want, s.stream)
		}
	}
	return nil
}

func (s *goalHTTPState) goalRoute(method string, body interface{}) (map[string]interface{}, error) {
	var rd io.Reader
	if body != nil {
		buf, _ := json.Marshal(body)
		rd = bytes.NewReader(buf)
	}
	req, _ := http.NewRequest(method, s.ts.URL+"/foxxycode/sessions/"+s.sid+"/goal", rd)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(res.Body)
		return nil, fmt.Errorf("%s goal: status %d: %s", method, res.StatusCode, raw)
	}
	var out map[string]interface{}
	return out, json.NewDecoder(res.Body).Decode(&out)
}

func (s *goalHTTPState) completeAfterOne() error {
	out, err := s.goalRoute(http.MethodGet, nil)
	if err != nil {
		return err
	}
	goal, _ := out["goal"].(map[string]interface{})
	if out["object"] != "foxxycode.session_goal" || goal == nil || goal["status"] != "complete" || goal["continuations"] != float64(1) || goal["objective"] != "ship the fix" {
		return fmt.Errorf("GET goal = %v", out)
	}
	return nil
}

// checkerAtDefault reads the checker the goal route names: no /goal option
// chose one, so the session's model checks at its default level.
func (s *goalHTTPState) checkerAtDefault(model, level string) error {
	out, err := s.goalRoute(http.MethodGet, nil)
	if err != nil {
		return err
	}
	goal, _ := out["goal"].(map[string]interface{})
	if goal == nil || goal["checkModel"] != model || goal["checkReasoning"] != level || goal["reasoning"] != nil {
		return fmt.Errorf("GET goal checker = %v", goal)
	}
	return nil
}

func (s *goalHTTPState) messagesCarryGoal() error {
	res, err := http.Get(s.ts.URL + "/foxxycode/sessions/" + s.sid + "/messages")
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	var out struct {
		Goal     map[string]interface{}   `json:"goal"`
		Messages []map[string]interface{} `json:"messages"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return err
	}
	turns := 0
	for _, m := range out.Messages {
		if _, ok := m["goal_turn"]; ok {
			turns++
		}
	}
	if out.Goal == nil || out.Goal["goal"] == nil || turns != 2 {
		return fmt.Errorf("messages: goal=%v goal_turn rows=%d", out.Goal, turns)
	}
	return nil
}

func (s *goalHTTPState) setObjective(objective string) error {
	answer, err := s.goalRoute(http.MethodPatch, map[string]string{"objective": objective})
	if err != nil {
		return err
	}
	goal, _ := answer["goal"].(map[string]interface{})
	s.goalID, _ = goal["id"].(string)
	return nil
}

func (s *goalHTTPState) resumedWith(objective, reasoning string) error {
	answer, err := s.goalRoute(http.MethodGet, nil)
	if err != nil {
		return err
	}
	goal, _ := answer["goal"].(map[string]interface{})
	if s.goalID == "" || goal["id"] != s.goalID || goal["objective"] != objective || goal["checkReasoning"] != reasoning || !strings.Contains(s.stream, `"kind":"resume"`) {
		return fmt.Errorf("resume did not keep goal %q (%s) with reasoning %q: %v", objective, s.goalID, reasoning, goal)
	}
	return nil
}

func (s *goalHTTPState) pause() error {
	_, err := s.goalRoute(http.MethodPatch, map[string]string{"status": "paused"})
	return err
}

func (s *goalHTTPState) pausedWith(objective string) error {
	out, err := s.goalRoute(http.MethodGet, nil)
	if err != nil {
		return err
	}
	goal, _ := out["goal"].(map[string]interface{})
	if goal == nil || goal["objective"] != objective || goal["status"] != "paused" {
		return fmt.Errorf("GET goal = %v", out)
	}
	return nil
}

func (s *goalHTTPState) clear() error {
	_, err := s.goalRoute(http.MethodDelete, nil)
	return err
}

func (s *goalHTTPState) noGoal() error {
	out, err := s.goalRoute(http.MethodGet, nil)
	if err != nil {
		return err
	}
	if out["goal"] != nil {
		return fmt.Errorf("GET goal = %v, want none", out)
	}
	return nil
}

func TestSessionGoalHTTPFeature(t *testing.T) {
	suite := godog.TestSuite{
		Name: "session-goal-http",
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			s := &goalHTTPState{root: t.TempDir()}
			sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
				s.close()
				return ctx, err
			})
			sc.Step(`^a FoxxyCode server whose supervisor finds the goal met on its second check$`, s.server)
			sc.Step(`^a FoxxyCode server that queues a pause during the check of a stopped goal turn$`, s.serverWithInterruptedGoal)
			sc.Step(`^the stream reports the worker interruption and that the queue could continue$`, s.streamCarriesInterruption)
			sc.Step(`^the browser sends "([^"]*)" as a streamed prompt$`, s.sendStreamed)
			sc.Step(`^the stream carries the goal kickoff and the goal updates$`, s.streamCarriesGoal)
			sc.Step(`^the goal route reports the goal complete after one continuation$`, s.completeAfterOne)
			sc.Step(`^the session messages carry the goal and both goal turns$`, s.messagesCarryGoal)
			sc.Step(`^the goal route names the checker "([^"]*)" at its default level "([^"]*)"$`, s.checkerAtDefault)
			sc.Step(`^the browser sets the objective "([^"]*)" through the goal route$`, s.setObjective)
			sc.Step(`^the browser pauses the goal through the goal route$`, s.pause)
			sc.Step(`^the goal route reports the goal "([^"]*)" as paused$`, s.pausedWith)
			sc.Step(`^the browser clears the goal through the goal route$`, s.clear)
			sc.Step(`^the goal route reports no goal$`, s.noGoal)
			sc.Step(`^the original goal "([^"]*)" resumes with reasoning "([^"]*)"$`, s.resumedWith)
			sc.Step(`^the browser sends a goal with a picture and a reference file$`, s.sendGoalWithPicture)
			sc.Step(`^the goal kickoff in the transcript carries the picture and reference text$`, s.kickoffCarriesPicture)
		},
		Options: &godog.Options{Format: "pretty", Paths: []string{"../../features/session_goal_http.feature"}, TestingT: t, Strict: true},
	}
	if suite.Run() != 0 {
		t.Fatal("session goal HTTP feature failed")
	}
}

// A caller that reads the JSON answer instead of the stream sees the same
// interruption the streamed metadata carries (docs/reference/http-api.md).
func TestGoalInterruptionInNonStreamingResponse(t *testing.T) {
	s := &goalHTTPState{root: t.TempDir()}
	t.Cleanup(s.close)
	if err := s.serverWithInterruptedGoal(); err != nil {
		t.Fatal(err)
	}
	if err := s.sendPromptBody(map[string]interface{}{"model": "agent", "input": "/goal ship the docs", "stream": false}); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Metadata map[string]string   `json:"metadata"`
		Output   []map[string]string `json:"output"`
	}
	if err := json.Unmarshal([]byte(s.stream), &reply); err != nil {
		t.Fatalf("decode reply: %v: %s", err, s.stream)
	}
	for _, tc := range []struct{ key, want string }{
		{"stop_reason", "end_turn"},
		{"stop_notice", ""},
		{"goal_interruption_stop_reason", "max_turns"},
		{"goal_interruption_reason", "the worker reached its step limit"},
		{"goal_interruption_queue_allowed", "true"},
	} {
		if got := reply.Metadata[tc.key]; got != tc.want {
			t.Errorf("metadata[%q] = %q, want %q (metadata = %v)", tc.key, got, tc.want, reply.Metadata)
		}
	}
	if len(reply.Output) != 1 || reply.Output[0]["text"] == "" {
		t.Errorf("output = %v, the answer text is missing", reply.Output)
	}
}

func TestGoalHTTPReadOnlyChild(t *testing.T) {
	s := &goalHTTPState{root: t.TempDir()}
	t.Cleanup(s.close)
	if err := s.server(); err != nil {
		t.Fatal(err)
	}
	s.mgr.SessionByID(s.sid).SetSubagentMeta(session.SubagentMeta{ParentSessionID: "sess_parent", Name: "explore"})
	for _, tc := range []struct {
		method string
		body   string
		status int
		code   string
	}{
		{http.MethodGet, "", http.StatusOK, "foxxycode.session_goal"},
		{http.MethodPatch, `{"objective":"ship it"}`, http.StatusConflict, "session_read_only"},
		{http.MethodPatch, `{"status":"paused"}`, http.StatusConflict, "session_read_only"},
		{http.MethodDelete, "", http.StatusConflict, "session_read_only"},
	} {
		w := httptest.NewRecorder()
		s.srv.Handler().ServeHTTP(w, httptest.NewRequest(tc.method, "/foxxycode/sessions/"+s.sid+"/goal", strings.NewReader(tc.body)))
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.code) {
			t.Errorf("%s %s = %d %s, want %d %s", tc.method, tc.body, w.Code, w.Body, tc.status, tc.code)
		}
	}
	if s.mgr.SessionByID(s.sid).GetGoal().Set() {
		t.Fatal("a write changed the child's goal")
	}
}

func TestGoalHTTPPatchReportsSessionDeletedDuringAdmission(t *testing.T) {
	for _, body := range []string{`{"objective":"ship it"}`, `{"status":"paused"}`} {
		t.Run(body, func(t *testing.T) {
			s := &goalHTTPState{root: t.TempDir()}
			t.Cleanup(s.close)
			if err := s.server(); err != nil {
				t.Fatal(err)
			}
			reader := &goalPatchReader{Reader: strings.NewReader(body), beforeRead: func() {
				if err := s.mgr.DeleteSessionTree(s.sid, nil); err != nil {
					t.Fatal(err)
				}
			}}
			w := httptest.NewRecorder()
			s.srv.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/foxxycode/sessions/"+s.sid+"/goal", reader))
			if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "not_found") {
				t.Fatalf("PATCH after deletion = %d %s, want 404 not_found", w.Code, w.Body)
			}
		})
	}
}

type goalPatchReader struct {
	io.Reader
	beforeRead func()
}

func (r *goalPatchReader) Read(p []byte) (int, error) {
	if r.beforeRead != nil {
		r.beforeRead()
		r.beforeRead = nil
	}
	return r.Reader.Read(p)
}
