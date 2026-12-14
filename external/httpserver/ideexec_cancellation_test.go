//go:build http

package httpserver

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
)

type cancelAfterInitialCheckContext struct {
	context.Context
	done chan struct{}
	once sync.Once
}

func (c *cancelAfterInitialCheckContext) Done() <-chan struct{} { return c.done }
func (c *cancelAfterInitialCheckContext) Err() error {
	first := false
	c.once.Do(func() {
		first = true
		time.AfterFunc(time.Millisecond, func() { close(c.done) })
	})
	if first {
		return nil
	}
	return context.Canceled
}

func TestIdeExecuteToolCallDoesNotDispatchAfterCancellation(t *testing.T) {
	ch := ideEvents.SubscribeHandled([]string{"write"})
	defer ideEvents.Unsubscribe(ch)
	s := NewSender(&config.Config{}, nil, false, "m")
	ctx := &cancelAfterInitialCheckContext{Context: context.Background(), done: make(chan struct{})}
	res, err := s.ExecuteToolCall(ctx, acp.ToolExecutionRequest{
		SessionID: "sess-cancel", ToolCallID: "call-cancel", ToolName: "write",
		ArgsJSON: `{"path":"f.txt","content":"must not run"}`,
	})
	if err == nil || res.Status != acp.ToolExecHandled {
		t.Fatalf("result = %+v, err = %v", res, err)
	}
	select {
	case ev := <-ch:
		t.Fatalf("cancelled call was dispatched: %+v", ev)
	case <-time.After(20 * time.Millisecond):
	}
}
