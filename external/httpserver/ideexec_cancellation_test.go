//go:build http

package httpserver

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
)

// Reading the dispatch deadline happens after registration but before delivery.
type cancelAtDeadlineRead struct {
	context.Context
	cancel context.CancelFunc
}

func (c cancelAtDeadlineRead) Deadline() (time.Time, bool) {
	c.cancel()
	return c.Context.Deadline()
}

func TestIdeExecuteToolCallDoesNotDispatchAfterCancellation(t *testing.T) {
	ch := ideEvents.SubscribeHandled([]string{"write"})
	defer ideEvents.Unsubscribe(ch)
	s := NewSender(&config.Config{}, nil, false, "m")
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := cancelAtDeadlineRead{parent, cancel}
	res, err := s.ExecuteToolCall(ctx, acp.ToolExecutionRequest{
		SessionID: "sess-cancel", ToolCallID: "call-cancel", ToolName: "write",
		ArgsJSON: `{"path":"f.txt","content":"must not run"}`,
	})
	if !errors.Is(err, context.Canceled) || res.Status != acp.ToolExecHandled {
		t.Fatalf("result = %+v, err = %v", res, err)
	}
	select {
	case ev := <-ch:
		t.Fatalf("cancelled call was dispatched: %+v", ev)
	default:
	}
}
