package remote

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
)

func TestRemoteStopRetainsGoalInterruption(t *testing.T) {
	finishServerTurn := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/responses", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: permission\ndata: {\"sessionId\":\"sess_test\",\"toolCall\":{\"toolCallId\":\"p1\"}}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-finishServerTurn:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "event: foxxycode_meta\ndata: {\"metadata\":{\"stop_reason\":\"cancelled\",\"stop_notice\":\"step limit\",\"goal_interruption_stop_reason\":\"max_turns\",\"goal_interruption_reason\":\"step limit\",\"goal_interruption_queue_allowed\":\"false\"}}\n\ndata: [DONE]\n\n")
	})
	mux.HandleFunc("POST /foxxycode/sessions/{id}/cancel", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sender := &blockingPermissionSender{started: make(chan struct{})}
	done := make(chan *acp.SessionPromptResult, 1)
	go func() {
		res, _ := h.HandleSessionPromptWithSender(ctx, acp.SessionPromptParams{
			SessionID: "sess_test",
			Prompt:    []acp.ContentBlock{{Type: "text", Text: "continue"}},
		}, sender, nil)
		done <- res
	}()
	select {
	case <-sender.started:
	case <-time.After(3 * time.Second):
		t.Fatal("prompt never started")
	}

	h.HandleSessionCancel(acp.SessionCancelParams{SessionID: "sess_test"})
	h.WaitCancels(time.Second)
	close(finishServerTurn)

	select {
	case res := <-done:
		want := acp.GoalInterruption{StopReason: acp.StopReasonMaxTurns, Reason: "step limit"}
		if res == nil || res.StopReason != acp.StopReasonCancelled || res.StopNotice != want.Reason ||
			res.GoalInterruption == nil || *res.GoalInterruption != want {
			t.Fatalf("result = %+v, want a cancelled turn with interruption %+v", res, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("remote Stop did not finish")
	}
}

func TestRemoteStopCancelsPromptStillWaitingForHeaders(t *testing.T) {
	started := make(chan context.Context, 1)
	transport := controlTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/responses" {
			started <- r.Context()
			<-r.Context().Done()
			return nil, r.Context().Err()
		}
		return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	h, err := NewHandler(Options{BaseURL: "http://remote.invalid", HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	params := acp.SessionPromptParams{SessionID: "sess_test"}
	done := make(chan *acp.SessionPromptResult, 1)
	go func() {
		res, _ := h.HandleSessionPromptWithSender(ctx, params, &collectSender{}, nil)
		done <- res
	}()
	var requestCtx context.Context
	select {
	case requestCtx = <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("prompt request never started")
	}

	h.HandleSessionCancel(acp.SessionCancelParams{SessionID: params.SessionID})
	h.WaitCancels(time.Second)
	if requestCtx.Err() == nil {
		t.Fatal("acknowledged Stop left a request waiting for headers")
	}
	select {
	case res := <-done:
		if res == nil || res.StopReason != acp.StopReasonCancelled {
			t.Fatalf("result = %+v, want a cancelled turn", res)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("remote Stop did not finish")
	}
}
