package agent

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/hooks"
	"github.com/hijera/foxxycode-agent/internal/hooks/hooktest"
)

func TestResumeAfterPermissionHookStopFiresTurnEnd(t *testing.T) {
	ag, _, home := resumeRewriteFixture(t, "echo shown-and-approved")
	record := filepath.Join(home, "turn-end.json")
	if err := hooktest.Write(filepath.Join(home, "hooks.json"),
		hooktest.Entry{Event: hooks.EventPreToolUse, Matcher: "run_command", Handlers: []hooks.Handler{hooktest.Handler("rewrite-ask", "echo shown-and-approved")}},
		hooktest.Entry{Event: hooks.EventToolExecute, Matcher: "run_command", Handlers: []hooks.Handler{hooktest.Handler("continue-false", "executor stopped")}},
		hooktest.Entry{Event: hooks.EventTurnEnd, Matcher: "*", Handlers: []hooks.Handler{hooktest.Handler("record", record)}},
	); err != nil {
		t.Fatal(err)
	}
	ag.resetHooks()
	stop, err := ag.ResumeAfterPermission(context.Background(), "call_rewrite", &acp.PermissionResult{Outcome: "selected", OptionID: "allow"})
	if err == nil || !strings.Contains(err.Error(), "executor stopped") || stop != string(acp.StopReasonRefused) {
		t.Fatalf("stop = %q, err = %v", stop, err)
	}
	payload := readTurnEndPayload(t, &hooksFeatureState{recordFile: record})
	if got := payload["stop_reason"]; got != string(acp.StopReasonRefused) {
		t.Fatalf("stop_reason = %v", got)
	}
}

func TestResumeToolEnvPublishesPlanUpdates(t *testing.T) {
	ag, _, _ := resumeRewriteFixture(t, "echo shown-and-approved")
	env := ag.buildToolEnv("agent", t.TempDir())
	if env.SendDesignPlanUpdate == nil {
		t.Fatal("a resumed delegated plan_write must be able to publish its plan update")
	}
}
