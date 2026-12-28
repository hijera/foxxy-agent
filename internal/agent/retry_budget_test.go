package agent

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
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// retryBudgetFixture runs the real Anthropic adapter, SDK and resilient wrapper.
// The HTTP request count is deliberately independent of Agent's call count.
type retryBudgetFixture struct {
	ag       *Agent
	st       *session.State
	mu       sync.Mutex
	requests []string
	log      bytes.Buffer
	stop     string
	err      error
}

func newRetryBudgetFixture(t *testing.T, retryMax *int, maxTurns int, replies ...string) *retryBudgetFixture {
	t.Helper()
	f := &retryBudgetFixture{}
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request: %v", err)
			return
		}
		f.mu.Lock()
		index := len(f.requests)
		f.requests = append(f.requests, string(body))
		f.mu.Unlock()
		reply := replies[min(index, len(replies)-1)]
		if reply == "error" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"temporary failure"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if reply == "silent" {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-release:
			}
			return
		}
		_, _ = io.WriteString(w, retryBudgetSSE(reply, index))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	stream, guard, ms, stallWait := true, false, 500, 100
	cfg := &config.Config{
		Providers: []config.ProviderConfig{{Name: "fixture", Type: "anthropic", APIBase: srv.URL, APIKey: "fixture-only", Proxy: "none"}},
		Models:    []config.ModelEntry{{Model: "fixture/model", MaxTokens: 100, Stream: &stream}},
		Title:     config.TitleConfig{Enabled: &guard},
		Agent: config.Agent{
			Model: "fixture/model", MaxTurns: maxTurns, LLMRetryMax: retryMax, LLMRetryBaseMS: 1,
			LLMFirstTokenTimeoutMS: &ms, LLMStallRetryDelaysMS: []int{1}, LLMStallRetryMaxWaitMS: &stallWait, LLMContinueErrorDelaysMS: []int{1}, LoopGuard: &guard,
		},
	}
	f.st = &session.State{ID: "sess_retry_budget", CWD: t.TempDir(), SessionDir: t.TempDir(), Mode: session.ModeAgent}
	f.ag = NewAgent(cfg, f.st, &loopGuardSender{}, slog.New(slog.NewJSONHandler(&f.log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	return f
}

func retryBudgetSSE(reply string, index int) string {
	var out strings.Builder
	event := func(kind, data string) { fmt.Fprintf(&out, "event: %s\ndata: %s\n\n", kind, data) }
	event("message_start", `{"type":"message_start","message":{"id":"msg_fixture","type":"message","role":"assistant","model":"model","content":[],"usage":{"input_tokens":1,"output_tokens":0}}}`)
	if reply == "json-cut" {
		// Text reaches the loop, then a framed event whose JSON stops short:
		// the SDK decoder dispatches it and fails at the end of its input
		// (issue #384).
		event("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
		event("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello fr"}}`)
		event("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","te`)
		return out.String()
	}
	switch reply {
	case "text-max":
		// Visible text that stops partway: the step ran out of output budget
		// while it was answering.
		event("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
		event("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Partial answer"}}`)
		event("message_delta", `{"type":"message_delta","delta":{"stop_reason":"max_tokens"},"usage":{"output_tokens":1}}`)
		event("message_stop", `{"type":"message_stop"}`)
		return out.String()
	case "cut-tool", "tool-cut":
		// A tool call whose arguments stop partway when the output budget runs
		// out: the block never gets its stop event. "tool-cut" has a whole call
		// in front of it.
		block := 0
		if reply == "tool-cut" {
			event("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"call_%d","name":"foxxycode_todo_plan_read","input":{}}}`, index))
			event("content_block_stop", `{"type":"content_block_stop","index":0}`)
			block = 1
		}
		event("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"tool_use","id":"call_%d_cut","name":"write","input":{}}}`, block, index))
		event("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"input_json_delta","partial_json":"{\"path\":\"module.go\",\"content\":\"package mod"}}`, block))
		event("message_delta", `{"type":"message_delta","delta":{"stop_reason":"max_tokens"},"usage":{"output_tokens":1}}`)
		event("message_stop", `{"type":"message_stop"}`)
		return out.String()
	}
	stop := "end_turn"
	switch reply {
	case "reasoning", "max_tokens":
		event("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`)
		event("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"thinking without an answer"}}`)
		event("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"fixture-signature"}}`)
		event("content_block_stop", `{"type":"content_block_stop","index":0}`)
		if reply == "max_tokens" {
			stop = "max_tokens"
		}
	case "tool":
		stop = "tool_use"
		event("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"call_%d","name":"foxxycode_todo_plan_read","input":{}}}`, index))
		event("content_block_stop", `{"type":"content_block_stop","index":0}`)
	}
	if reply != "tool" {
		event("content_block_start", `{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`)
		if reply == "answer" {
			event("content_block_delta", `{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"The answer."}}`)
		}
		event("content_block_stop", `{"type":"content_block_stop","index":1}`)
	}
	event("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q},"usage":{"output_tokens":1}}`, stop))
	event("message_stop", `{"type":"message_stop"}`)
	return out.String()
}

func (f *retryBudgetFixture) run() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	f.stop, f.err = f.ag.Run(ctx, []acp.ContentBlock{{Type: "text", Text: "Answer once."}})
}

func (f *retryBudgetFixture) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *retryBudgetFixture) noEmptyAssistantText() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, raw := range f.requests {
		var req struct {
			Messages []struct {
				Role    string
				Content []struct {
					Type string
					Text string
				}
			}
		}
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			return err
		}
		for _, msg := range req.Messages {
			for _, block := range msg.Content {
				if msg.Role == "assistant" && block.Type == "text" && strings.TrimSpace(block.Text) == "" {
					return fmt.Errorf("request %d replays an empty assistant text block", i+1)
				}
			}
		}
	}
	return nil
}

func TestReActRetryBudget(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		retries, turns, requests int
		replies                  []string
		stop                     acp.StopReason
		wantErr                  bool
	}{
		{"zero empty", 0, 10, 1, []string{"empty"}, acp.StopReasonRefused, true},
		{"zero reasoning", 0, 10, 1, []string{"reasoning"}, acp.StopReasonRefused, true},
		{"zero silent", 0, 10, 1, []string{"silent"}, acp.StopReasonRefused, true},
		{"zero single turn", 0, 1, 1, []string{"reasoning"}, acp.StopReasonRefused, true},
		{"zero single turn silence", 0, 1, 1, []string{"silent"}, acp.StopReasonRefused, true},
		{"single turn silence", 3, 1, 2, []string{"silent", "answer"}, acp.StopReasonEndTurn, false},
		{"single turn empty", 3, 1, 2, []string{"empty", "answer"}, acp.StopReasonEndTurn, false},
		{"token limit recovers", 3, 10, 2, []string{"max_tokens", "answer"}, acp.StopReasonEndTurn, false},
		{"token limit with retries off ends the turn", 0, 10, 1, []string{"max_tokens", "answer"}, acp.StopReasonMaxTokens, false},
		{"token limit recoveries are bounded", 10, 10, 1 + maxOutputLimitRecoveries, []string{"max_tokens"}, acp.StopReasonMaxTokens, false},
		{"token limit takes one slot per recovery", 1, 10, 2, []string{"max_tokens"}, acp.StopReasonMaxTokens, false},
		{"transport then token limit share allowance", 1, 10, 2, []string{"error", "max_tokens", "answer"}, acp.StopReasonMaxTokens, false},
		{"token limit then transport share allowance", 1, 10, 2, []string{"max_tokens", "error", "answer"}, acp.StopReasonRefused, true},
		{"token limit at the step cap", 3, 1, 1, []string{"max_tokens", "answer"}, acp.StopReasonMaxTokens, false},
		{"tool progress resets the token limit budget", 1, 10, 4, []string{"max_tokens", "tool", "max_tokens", "answer"}, acp.StopReasonEndTurn, false},
		// Two recoveries are the bound. The third cut-off is only recovered
		// because the tool call in between started the count over, and the
		// allowance is large enough that it is the count, not the slots, that
		// ends the turn without that call.
		{"tool progress resets the token limit count", 10, 20, 5, []string{"max_tokens", "max_tokens", "tool", "max_tokens", "answer"}, acp.StopReasonEndTurn, false},
		{"the token limit count ends without progress", 10, 20, 3, []string{"max_tokens", "max_tokens", "max_tokens", "answer"}, acp.StopReasonMaxTokens, false},
		// A text the limit stopped partway is continued inside the same bound,
		// budget and step cap as an empty step.
		{"cut text recovers", 3, 10, 2, []string{"text-max", "answer"}, acp.StopReasonEndTurn, false},
		{"cut text with retries off ends the turn", 0, 10, 1, []string{"text-max", "answer"}, acp.StopReasonMaxTokens, false},
		{"cut text recoveries are bounded", 10, 10, 1 + maxOutputLimitRecoveries, []string{"text-max"}, acp.StopReasonMaxTokens, false},
		{"cut text takes one slot per recovery", 1, 10, 2, []string{"text-max"}, acp.StopReasonMaxTokens, false},
		{"cut text at the step cap", 3, 1, 1, []string{"text-max", "answer"}, acp.StopReasonMaxTokens, false},
		{"cut text then transport share allowance", 1, 10, 2, []string{"text-max", "error", "answer"}, acp.StopReasonRefused, true},
		{"cut text then empty step share the count", 10, 20, 3, []string{"text-max", "max_tokens", "max_tokens", "answer"}, acp.StopReasonMaxTokens, false},
		{"tool progress resets the cut text count", 10, 20, 5, []string{"text-max", "text-max", "tool", "text-max", "answer"}, acp.StopReasonEndTurn, false},
		// A tool call the limit cut off is not run; it is asked for again
		// inside the same bound, budget and step cap.
		{"cut tool call recovers", 3, 10, 2, []string{"cut-tool", "answer"}, acp.StopReasonEndTurn, false},
		{"cut tool call with retries off ends the turn", 0, 10, 1, []string{"cut-tool", "answer"}, acp.StopReasonMaxTokens, false},
		{"cut tool call recoveries are bounded", 10, 10, 1 + maxOutputLimitRecoveries, []string{"cut-tool"}, acp.StopReasonMaxTokens, false},
		{"cut tool call takes one slot per recovery", 1, 10, 2, []string{"cut-tool"}, acp.StopReasonMaxTokens, false},
		{"cut tool call at the step cap", 3, 1, 1, []string{"cut-tool", "answer"}, acp.StopReasonMaxTokens, false},
		{"cut tool call then transport share allowance", 1, 10, 2, []string{"cut-tool", "error", "answer"}, acp.StopReasonRefused, true},
		{"cut tool call after a whole one recovers", 3, 10, 2, []string{"tool-cut", "answer"}, acp.StopReasonEndTurn, false},
		// The whole call before the cut one is progress for the allowance but the
		// step was cut off all the same, so it is the count that ends the turn.
		{"cut tool call after a whole one is bounded by the count", 10, 20, 1 + maxOutputLimitRecoveries, []string{"tool-cut"}, acp.StopReasonMaxTokens, false},
		{"tool progress resets the cut tool call count", 10, 20, 5, []string{"cut-tool", "cut-tool", "tool", "cut-tool", "answer"}, acp.StopReasonEndTurn, false},
		{"one recovery", 1, 10, 2, []string{"reasoning"}, acp.StopReasonRefused, true},
		{"transport then empty share allowance", 1, 10, 2, []string{"error", "reasoning", "answer"}, acp.StopReasonRefused, true},
		{"empty then transport share allowance", 1, 10, 2, []string{"reasoning", "error", "answer"}, acp.StopReasonRefused, true},
		{"mixed recovery succeeds", 2, 10, 3, []string{"error", "reasoning", "answer"}, acp.StopReasonEndTurn, false},
		{"silence recovers", 1, 10, 2, []string{"silent", "answer"}, acp.StopReasonEndTurn, false},
		{"delayed silence exhausts allowance", 2, 1, 3, []string{"silent", "silent", "silent", "answer"}, acp.StopReasonRefused, true},
		{"delayed silence preserves useful step", 2, 1, 3, []string{"silent", "silent", "answer"}, acp.StopReasonEndTurn, false},
		{"delayed silence and empty share allowance", 2, 1, 3, []string{"silent", "silent", "reasoning", "answer"}, acp.StopReasonRefused, true},
		{"tool progress resets budget", 1, 10, 4, []string{"reasoning", "tool", "reasoning", "answer"}, acp.StopReasonEndTurn, false},
		{"strategy cap still applies", 20, 10, 4, []string{"reasoning"}, acp.StopReasonRefused, true},
		{"silence and empty share allowance", 1, 10, 2, []string{"silent", "reasoning", "answer"}, acp.StopReasonRefused, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRetryBudgetFixture(t, &tc.retries, tc.turns, tc.replies...)
			f.run()
			if got := f.requestCount(); got != tc.requests {
				t.Errorf("upstream requests = %d, want %d", got, tc.requests)
			}
			if f.stop != string(tc.stop) || (f.err != nil) != tc.wantErr {
				t.Errorf("stop = %s, err = %v; want %s, error=%v", f.stop, f.err, tc.stop, tc.wantErr)
			}
		})
	}
}

// TestReActRecoversFromAnEventCutInsideItsJSON drives the real Anthropic
// adapter, SDK and resilient wrapper: a framed event whose JSON stops short
// after text reached the loop is a truncation the wrapper does not replay, and
// the bounded provider recovery runs the step again with the delivered text
// kept, asking the model to go on from where the answer broke off (issue
// #384). Disabling continuation ends the turn with the error instead.
func TestReActRecoversFromAnEventCutInsideItsJSON(t *testing.T) {
	one := 1
	f := newRetryBudgetFixture(t, &one, 10, "json-cut", "answer")
	f.run()
	if got := f.requestCount(); got != 2 {
		t.Errorf("upstream requests = %d, want 2: one cut, one recovery", got)
	}
	if f.stop != string(acp.StopReasonEndTurn) || f.err != nil {
		t.Errorf("stop = %s, err = %v; want end_turn without error", f.stop, f.err)
	}
	f.mu.Lock()
	second := ""
	if len(f.requests) > 1 {
		second = f.requests[1]
	}
	f.mu.Unlock()
	if !strings.Contains(second, "Continue exactly where it stopped") {
		t.Errorf("the recovery request does not carry the continue nudge: %s", second)
	}
	// The text delivered before the cut travels as assistant history, not
	// merely somewhere in the body, so the model continues its own answer.
	var req struct {
		Messages []struct {
			Role    string
			Content []struct {
				Type string
				Text string
			}
		}
	}
	if err := json.Unmarshal([]byte(second), &req); err != nil {
		t.Fatalf("decode the recovery request: %v", err)
	}
	kept := false
	for _, msg := range req.Messages {
		if msg.Role != "assistant" {
			continue
		}
		for _, block := range msg.Content {
			if strings.Contains(block.Text, "Hello fr") {
				kept = true
			}
		}
	}
	if !kept {
		t.Errorf("the recovery request does not carry the delivered text as an assistant message: %s", second)
	}

	zero := 0
	f = newRetryBudgetFixture(t, &zero, 10, "json-cut")
	noContinue := false
	f.ag.cfg.Agent.LLMContinue = &noContinue
	f.run()
	if got := f.requestCount(); got != 1 {
		t.Errorf("upstream requests with continuation off = %d, want 1", got)
	}
	if f.stop != string(acp.StopReasonRefused) || f.err == nil {
		t.Errorf("stop = %s, err = %v; want refused with the truncation error", f.stop, f.err)
	}
}

func TestReActRetryBudgetDefault(t *testing.T) {
	f := newRetryBudgetFixture(t, nil, 10, "reasoning", "reasoning", "reasoning", "answer")
	f.run()
	if f.requestCount() != 4 || f.err != nil || f.stop != string(acp.StopReasonEndTurn) {
		t.Fatalf("requests=%d stop=%s err=%v", f.requestCount(), f.stop, f.err)
	}
	if err := f.noEmptyAssistantText(); err != nil {
		t.Error(err)
	}
	var signed int
	for _, m := range f.st.GetMessages() {
		if m.Role == llm.RoleAssistant && m.ReasoningSignature == "fixture-signature" {
			signed++
		}
	}
	if signed != 3 {
		t.Errorf("signed reasoning messages = %d, want 3", signed)
	}
}

func TestReActDefaultAllowsTenSilentRetries(t *testing.T) {
	three := 3
	for _, tc := range []struct {
		name     string
		retryMax *int
		requests int
	}{
		{"omitted default", nil, 11},
		{"explicit three", &three, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRetryBudgetFixture(t, tc.retryMax, 1, "silent")
			f.run()
			if got := f.requestCount(); got != tc.requests {
				t.Errorf("upstream requests = %d, want %d", got, tc.requests)
			}
			if f.stop != string(acp.StopReasonRefused) || f.err == nil || !strings.Contains(f.err.Error(), "retry allowance exhausted") {
				t.Errorf("stop=%s err=%v, want retry allowance exhaustion", f.stop, f.err)
			}
		})
	}
}

func TestReActRetryBudgetDiagnostics(t *testing.T) {
	two := 2
	f := newRetryBudgetFixture(t, &two, 10, "error", "reasoning", "answer")
	// This checks attempt accounting, not the first-token deadline. Leave
	// enough time for the local HTTP adapter when the full suite is busy.
	timeoutMS := 5000
	f.ag.cfg.Agent.LLMFirstTokenTimeoutMS = &timeoutMS
	f.run()
	if f.err != nil {
		t.Fatalf("%v\n%s", f.err, f.log.String())
	}
	type callLog struct {
		Message          string `json:"msg"`
		Reason           string `json:"call_reason"`
		Attempts         int    `json:"provider_attempts"`
		TransportRetries int    `json:"transport_retries"`
		Remaining        int    `json:"retries_remaining"`
	}
	var calls []callLog
	decoder := json.NewDecoder(&f.log)
	for {
		var row callLog
		err := decoder.Decode(&row)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if row.Message == "llm call finished" {
			calls = append(calls, row)
		}
	}
	if len(calls) != 2 {
		t.Fatalf("call logs=%+v", calls)
	}
	if calls[0].Reason != "step" || calls[0].Attempts != 2 || calls[0].TransportRetries != 1 || calls[0].Remaining != 1 {
		t.Errorf("first call=%+v", calls[0])
	}
	if calls[1].Reason != "empty_reissue" || calls[1].Attempts != 1 || calls[1].TransportRetries != 0 || calls[1].Remaining != 0 {
		t.Errorf("recovery call=%+v", calls[1])
	}
	if got := calls[0].Attempts + calls[1].Attempts; got != f.requestCount() {
		t.Errorf("logged attempts=%d HTTP requests=%d", got, f.requestCount())
	}
}

type retryBudgetStreamFunc func(context.Context, func(llm.StreamChunk)) (*llm.Response, error)

func (f retryBudgetStreamFunc) Complete(context.Context, []llm.Message, []llm.ToolDefinition) (*llm.Response, error) {
	return nil, fmt.Errorf("unexpected non-streaming call")
}

func (f retryBudgetStreamFunc) Stream(ctx context.Context, _ []llm.Message, _ []llm.ToolDefinition, emit func(llm.StreamChunk)) (*llm.Response, error) {
	return f(ctx, emit)
}

func TestReActRetryBudgetCancellationAndPartialOutput(t *testing.T) {
	for _, mode := range []string{"parent cancellation", "user stop", "first token user stop", "partial text", "partial reasoning"} {
		t.Run(mode, func(t *testing.T) {
			f := newRetryBudgetFixture(t, nil, 10, "answer")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			p := retryBudgetStreamFunc(func(callCtx context.Context, emit func(llm.StreamChunk)) (*llm.Response, error) {
				calls++
				switch mode {
				case "parent cancellation":
					cancel()
					return &llm.Response{}, nil
				case "user stop":
					f.st.SetUserCancelledTurn()
					return &llm.Response{}, nil
				}
				// Output delivered before cancellation still forbids a replay
				// when the provider returns no response object.
				switch mode {
				case "first token user stop":
					<-callCtx.Done()
					f.st.SetUserCancelledTurn()
				case "partial text":
					emit(llm.StreamChunk{TextDelta: "partial answer"})
					cancel()
				case "partial reasoning":
					emit(llm.StreamChunk{ReasoningDelta: "partial reasoning"})
					cancel()
				}
				return nil, callCtx.Err()
			})
			f.ag.providerFactory = func(llm.ProviderInput) (llm.Provider, error) {
				return llm.WrapResilient(p, llm.ResilientOptions{RetryMax: 3}), nil
			}
			stop, err := f.ag.Run(ctx, []acp.ContentBlock{{Type: "text", Text: "stop"}})
			wantStop := acp.StopReasonCancelled
			// An interrupted stream without an explicit user stop keeps its
			// existing refused/error outcome. Neither outcome may replay it.
			partial := strings.HasPrefix(mode, "partial ")
			if partial {
				wantStop = acp.StopReasonCancelled
			}
			if calls != 1 || stop != string(wantStop) || (err != nil) {
				t.Fatalf("calls=%d stop=%s err=%v", calls, stop, err)
			}
		})
	}
}
