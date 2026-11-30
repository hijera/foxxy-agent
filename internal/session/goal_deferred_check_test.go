package session_test

import (
	"context"
	"io"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/bgtask"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func TestCancelledGoalCheckDoesNotAttachToReplacementGoal(t *testing.T) {
	h := newGoalHarness(t)
	h.steps[0] = func(_ context.Context, st *session.State, _ acp.UpdateSender, _ int) (string, error) {
		st.SetTurnStopNotice("step limit")
		return string(acp.StopReasonMaxTurns), nil
	}
	h.mgr.SetGoalJudge(func(_ context.Context, _ *config.Config, st *session.State, _ session.GoalCheckRequest) (session.GoalCheckResult, error) {
		if _, _, err := h.mgr.EnqueueTurnMessageWithMode(st.ID, "follow up", session.QueueModeAfterTurn, nil); err != nil {
			t.Fatal(err)
		}
		h.mgr.HandleSessionCancel(acp.SessionCancelParams{SessionID: st.ID})
		return session.GoalCheckResult{Verdict: session.GoalVerdictMet}, nil
	})
	h.prompt("/goal original goal")
	if err := h.mgr.ClearQueuedTurnMessages(h.sid); err != nil {
		t.Fatal(err)
	}
	if _, err := h.mgr.SetGoalObjective(h.sid, "replacement goal"); err != nil {
		t.Fatal(err)
	}
	h.mgr.SetGoalJudge(h.judge)
	h.prompt("/goal")
	if g := h.st().GetGoal(); len(h.checks) != 0 || g.Status != session.GoalActive {
		t.Fatalf("the cancelled check changed the replacement: checks=%d status=%s", len(h.checks), g.Status)
	}
}

func TestQueuedGoalStatusWaitsForBackgroundWork(t *testing.T) {
	h := newGoalHarness(t)
	pool := bgtask.Default()
	pool.SubscribeKeyed(bgtask.WakeWatcherKey, func(bgtask.Snapshot) {})
	t.Cleanup(func() { pool.SubscribeKeyed(bgtask.WakeWatcherKey, nil) })
	held := &heldTask{release: make(chan struct{})}
	if _, err := pool.Launch(bgtask.Spec{SessionID: h.sid, Kind: bgtask.KindCommand, Label: "build", Command: "test-build", NoTimeout: true, NotifyOnFinish: true},
		func(string, io.Writer) (bgtask.Handle, error) { return held, nil }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.StopSession(h.sid) })
	h.steps[0] = func(_ context.Context, st *session.State, snd acp.UpdateSender, _ int) (string, error) {
		if _, _, err := h.mgr.EnqueueTurnMessageWithMode(st.ID, "/goal", session.QueueModeAfterTurn, nil); err != nil {
			t.Fatal(err)
		}
		return toolTurn(st, snd, "{}", "build started"), nil
	}
	h.prompt("/goal wait for the build")
	if g := h.st().GetGoal(); len(h.checks) != 0 || g.Status != session.GoalActive {
		t.Fatalf("judge ran while the build was still running: checks=%d status=%s", len(h.checks), g.Status)
	}
}
