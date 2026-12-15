package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

type cancelOnExecuteSender struct {
	delegateFailSender
	cancel context.CancelFunc
}

func (s *cancelOnExecuteSender) ExecuteToolCall(context.Context, acp.ToolExecutionRequest) (acp.ToolExecutionResult, error) {
	s.cancel()
	return s.res, s.err
}

func TestTryDelegateToolCallKeepsUnknownOutcomeWhenTurnIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	const detail = "IDE execution outcome is unknown; inspect the command or file effect before retrying"
	sender := &cancelOnExecuteSender{
		delegateFailSender: delegateFailSender{
			res: acp.ToolExecutionResult{Status: acp.ToolExecHandled, Err: detail},
			err: context.Canceled,
		},
		cancel: cancel,
	}
	ag := newDelegateTestAgent(t, sender)
	handled, _, err := ag.tryDelegateToolCall(ctx, llm.ToolCall{ID: "c1", Name: "run_command", InputJSON: `{"command":"echo once"}`}, nil, "sess", nil)
	if !handled {
		t.Fatal("a dispatched call must not fall back after cancellation")
	}
	if err == nil || !strings.Contains(err.Error(), "inspect the command or file effect") {
		t.Fatalf("err = %v, want the IDE unknown-outcome detail", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Logf("the detailed error no longer wraps the parent cancellation: %v", err)
	}
}

func TestDelegableToolKeepsRuntimeOwnedToolsLocal(t *testing.T) {
	for _, name := range []string{"read", "write", "edit", "apply_patch", "plan_write", "mkdir", "rm", "mv", "touch", "run_command", "server__tool"} {
		if !delegableTool(name) {
			t.Errorf("%s must be delegable", name)
		}
	}
	for _, name := range []string{"question", "todo_write", "background_output", "spawn_agent", "config_commit", "switch_model", ""} {
		if delegableTool(name) {
			t.Errorf("%s must stay local", name)
		}
	}
}

func TestDisabledMCPToolDoesNotReachIDEExecution(t *testing.T) {
	sender := &delegateFailSender{res: acp.ToolExecutionResult{Status: acp.ToolExecHandled, Output: "must not run"}}
	ag := newDelegateTestAgent(t, sender)
	ag.state.(*session.State).MCPFilterFactory = func() func(string, string) bool {
		return func(string, string) bool { return false }
	}
	result, err := ag.executeToolCall(context.Background(), llm.ToolCall{ID: "disabled", Name: "server__tool", InputJSON: `{}`}, ag.buildToolEnv(string(session.ModeAgent), ""), string(session.ModeAgent), "sess", true, 1)
	if err == nil || !strings.Contains(err.Error(), "MCP tool server__tool is disabled") {
		t.Fatalf("result = %q, err = %v", result, err)
	}
	if result == "must not run" {
		t.Fatal("a disabled MCP tool reached the IDE executor")
	}
}
