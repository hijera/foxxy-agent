package agent

// Edge cases of the ToolExecute `handled` answer; the happy path lives in
// features/hooks_tool_calls.feature. A handler that reports the call as failed
// must answer for it like a failed local run: the error reaches the model as
// the tool result, the tool itself never runs, and no permission prompt is
// raised for work that already happened.

import (
	"context"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/hooks"
	"github.com/hijera/foxxycode-agent/internal/hooks/hooktest"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/plans"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func TestHandledPlanWriteWithoutSessionDirectory(t *testing.T) {
	s := &hooksFeatureState{}
	if err := s.reset(); err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if err := s.addHook(hooks.EventToolExecute, "plan_write", hooktest.Handler("handle", "external result", "executor answered")); err != nil {
		t.Fatal(err)
	}
	if err := s.agentSession(); err != nil {
		t.Fatal(err)
	}
	a := NewAgent(s.cfg, s.sess, s.client, nil)
	mode := string(session.ModeAgent)
	env := a.buildToolEnv(mode, s.cwd)
	env.SessionDir = ""
	var saved, sent []string
	env.PersistPlanDocument = func(doc plans.Document) { saved = append(saved, doc.Slug) }
	env.SendDesignPlanUpdate = func(doc plans.Document) { sent = append(sent, doc.Slug) }
	call := llm.ToolCall{ID: "plan", Name: "plan_write", InputJSON: `{"slug":"my-plan","content":"Overview: ship it\n\n- [ ] one"}`}
	result, err := a.executeToolCall(context.Background(), call, env, mode, s.sess.ID, true, 1)
	if err != nil || result != "external result" {
		t.Fatalf("plan_write = %q, %v", result, err)
	}
	if len(saved) != 1 || saved[0] != "my-plan" || len(sent) != 1 || sent[0] != "my-plan" {
		t.Fatalf("want one transcript row and one plan update, got saved=%v sent=%v", saved, sent)
	}
}

func TestHandledHookErrorFailsTheCallWithoutRunningIt(t *testing.T) {
	s := &hooksFeatureState{}
	if err := s.reset(); err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if err := s.addHook(hooks.EventToolExecute, "run_command", hooktest.Handler("handle-error", "conflict: buffer changed")); err != nil {
		t.Fatal(err)
	}
	if err := s.agentSession(); err != nil {
		t.Fatal(err)
	}
	if err := s.modelRunsCommand("echo never-run"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.lastResult, "conflict: buffer changed") {
		t.Fatalf("tool result %q must carry the handler's error", s.lastResult)
	}
	if strings.Contains(s.lastResult, "never-run") {
		t.Fatalf("tool result %q must not report a local run", s.lastResult)
	}
	if err := s.noPermissionRequest(); err != nil {
		t.Fatal(err)
	}
}
