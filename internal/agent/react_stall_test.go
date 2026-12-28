package agent

// End-to-end coverage for the two ways a saturated provider kills a turn:
// a call that answers nothing at all (waited out and replayed) and a stream that
// stops mid-answer (kept and continued).

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openai/openai-go"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// stallSender records the transient status updates the loop emits while parked.
type stallSender struct {
	resumePermissionSender
	mu      sync.Mutex
	waiting chan struct{}
	retries []acp.LLMRetryUpdate
	events  []string
}

func (s *stallSender) SendSessionUpdate(_ string, update interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch u := update.(type) {
	case acp.LLMRetryUpdate:
		s.retries = append(s.retries, u)
		if u.Phase == acp.LLMRetryPhaseWaiting && s.waiting != nil {
			close(s.waiting)
			s.waiting = nil
		}
	case acp.ToolCallUpdate:
		s.events = append(s.events, "call:"+u.ToolCallID)
	case acp.MessageChunkUpdate:
		if u.SessionUpdate == acp.UpdateTypeAgentMessageChunk && u.Content.Text != "" {
			s.events = append(s.events, u.Content.Text)
		}
	}
	return nil
}

// phases lists the retry phases in the order the turn announced them.
func (s *stallSender) phases() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.retries))
	for _, u := range s.retries {
		out = append(out, u.Phase)
	}
	return out
}

func (s *stallSender) waitingPhases() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, u := range s.retries {
		if u.Phase == acp.LLMRetryPhaseWaiting {
			n++
		}
	}
	return n
}

// stallBehaviour is how the fake provider answers one call.
type stallBehaviour struct {
	// silent blocks until the agent cancels, having delivered nothing - the
	// first-token watchdog's case.
	silent bool
	// partial streams this text and then blocks until cancelled: the mid-answer
	// stall.
	partial string
	// partialReason streams this reasoning and then blocks until cancelled: the
	// mid-answer stall of a model that had not started writing its answer yet.
	partialReason string
	// progressOnly streams this many Progress chunks, spaced apart, before
	// answering: a model writing one large tool call, invisible to the caller.
	progressOnly int
	// answer is streamed and returned normally.
	answer string
	// deltaThenErr streams this text and then fails: a transport that dies
	// mid-stream, which returns no response even though the user saw the text.
	deltaThenErr string
	// err fails the call outright without delivering anything.
	err error
	// cancelWithToolCall streams deltaThenErr and then returns a half-written tool
	// call alongside context.Canceled - what the stream readers hand back when a
	// cancelled stream is finalized mid-arguments.
	cancelWithToolCall bool
	// cutWithToolCalls streams deltaThenErr and then returns these tool calls
	// alongside err: a stream the transport cut mid-answer, part of whose calls
	// arrived whole.
	cutWithToolCalls []llm.ToolCall
	streamedCall     *llm.ToolCall
	deltaOnly        bool
}

// stallProvider simulates the reported hub. Each entry of script says how the
// next call behaves; calls past the end repeat the last entry.
type stallProvider struct {
	script []stallBehaviour

	mu    sync.Mutex
	calls int
	seen  [][]llm.Message
}

func (p *stallProvider) Complete(context.Context, []llm.Message, []llm.ToolDefinition) (*llm.Response, error) {
	return nil, fmt.Errorf("Complete must not be used by the stall suite")
}

func (p *stallProvider) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// request returns the messages of the nth call, 1-based, for the tests that care
// which attempt carried which nudge.
func (p *stallProvider) request(n int) []llm.Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n < 1 || n > len(p.seen) {
		return nil
	}
	return p.seen[n-1]
}

func (p *stallProvider) lastMessages() []llm.Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.seen) == 0 {
		return nil
	}
	return p.seen[len(p.seen)-1]
}

func (p *stallProvider) Stream(ctx context.Context, messages []llm.Message, _ []llm.ToolDefinition, onChunk func(llm.StreamChunk)) (*llm.Response, error) {
	p.mu.Lock()
	p.calls++
	n := p.calls
	p.seen = append(p.seen, append([]llm.Message(nil), messages...))
	p.mu.Unlock()

	b := p.script[len(p.script)-1]
	if n-1 < len(p.script) {
		b = p.script[n-1]
	}

	switch {
	case b.streamedCall != nil:
		onChunk(llm.StreamChunk{ToolCallNamed: b.streamedCall})
		if b.deltaOnly {
			onChunk(llm.StreamChunk{ToolCallDelta: b.streamedCall})
			return nil, b.err
		}
		onChunk(llm.StreamChunk{ToolCall: b.streamedCall})
		return &llm.Response{ToolCalls: []llm.ToolCall{*b.streamedCall}, StopReason: "tool_calls"}, b.err

	case b.cancelWithToolCall:
		onChunk(llm.StreamChunk{TextDelta: b.deltaThenErr})
		return &llm.Response{
			Content: b.deltaThenErr,
			ToolCalls: []llm.ToolCall{
				{ID: "call_cut", Name: "read", InputJSON: `{"path":"a.g`},
			},
		}, context.Canceled

	case len(b.cutWithToolCalls) > 0:
		onChunk(llm.StreamChunk{TextDelta: b.deltaThenErr})
		return &llm.Response{Content: b.deltaThenErr, ToolCalls: b.cutWithToolCalls}, b.err

	case b.deltaThenErr != "":
		onChunk(llm.StreamChunk{TextDelta: b.deltaThenErr})
		return nil, b.err

	case b.err != nil:
		return nil, b.err

	case b.silent:
		<-ctx.Done()
		return nil, ctx.Err()

	case b.partial != "":
		onChunk(llm.StreamChunk{TextDelta: b.partial})
		<-ctx.Done()
		return &llm.Response{Content: b.partial}, ctx.Err()

	case b.partialReason != "":
		onChunk(llm.StreamChunk{ReasoningDelta: b.partialReason})
		<-ctx.Done()
		return &llm.Response{}, ctx.Err()

	case b.progressOnly > 0:
		for i := 0; i < b.progressOnly; i++ {
			// Establish a live stream immediately, independent of scheduling
			// delays before the first timer tick on a busy test host.
			onChunk(llm.StreamChunk{Progress: true})
			select {
			case <-ctx.Done():
				return &llm.Response{}, ctx.Err()
			case <-time.After(10 * time.Millisecond):
			}
		}
		onChunk(llm.StreamChunk{TextDelta: b.answer})
		return &llm.Response{Content: b.answer, StopReason: "end_turn"}, nil

	default:
		onChunk(llm.StreamChunk{TextDelta: b.answer})
		return &llm.Response{Content: b.answer, StopReason: "end_turn"}, nil
	}
}

// stallHarness builds an agent whose guards trip in milliseconds, so the tests
// exercise the real timers without waiting out a real schedule.
type stallHarness struct {
	ag       *Agent
	st       *session.State
	provider *stallProvider
	sender   *stallSender
}

func newStallHarness(t *testing.T, provider *stallProvider, tune func(*config.Agent)) *stallHarness {
	t.Helper()
	cwd, err := os.MkdirTemp("", "foxxycode-stall-cwd-*")
	if err != nil {
		t.Fatal(err)
	}
	sessionDir, err := os.MkdirTemp("", "foxxycode-stall-sess-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(cwd)
		_ = os.RemoveAll(sessionDir)
	})

	firstToken := 60
	stall := 60
	maxWait := 5000
	agentCfg := config.Agent{
		Model:                  "fake/model",
		MaxTurns:               12,
		LLMFirstTokenTimeoutMS: &firstToken,
		LLMStreamIdleTimeoutMS: &stall,
		LLMStallRetryDelaysMS:  []int{1, 2},
		LLMStallRetryMaxWaitMS: &maxWait,
	}
	if tune != nil {
		tune(&agentCfg)
	}

	h := &stallHarness{
		provider: provider,
		sender:   &stallSender{},
		st: &session.State{
			ID:         "sess_stall",
			CWD:        cwd,
			Mode:       session.ModeAgent,
			SessionDir: sessionDir,
		},
	}
	cfg := &config.Config{
		Providers: []config.ProviderConfig{{Name: "fake", Type: "openai", APIKey: "test"}},
		Models:    []config.ModelEntry{{Model: "fake/model", MaxTokens: 100}},
		Agent:     agentCfg,
	}
	// The tool-executing cases run real tools against the temp cwd; nothing may
	// sit at a permission prompt waiting for a human that never comes.
	cfg.Tools.PermissionMode = config.PermModeBypass
	h.ag = NewAgent(cfg, h.st, h.sender, nil)
	h.ag.providerFactory = func(llm.ProviderInput) (llm.Provider, error) { return provider, nil }
	return h
}

func (h *stallHarness) run(t *testing.T) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return h.ag.Run(ctx, []acp.ContentBlock{{Type: "text", Text: "do the thing"}})
}

func (h *stallHarness) assistantMessages() []llm.Message {
	var out []llm.Message
	for _, m := range h.st.GetMessages() {
		if m.Role == llm.RoleAssistant {
			out = append(out, m)
		}
	}
	return out
}

// TestSilentProviderIsWaitedOutAndRetried is the reported bug: the model answers
// nothing, and instead of a red SYSTEM row the turn pauses and tries again. The
// first silence is spent on the free immediate re-issue, so the script needs a
// second one to reach the ladder this test is about.
func TestSilentProviderIsWaitedOutAndRetried(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{silent: true},
		{silent: true},
		{answer: "Here is the answer."},
	}}
	h := newStallHarness(t, p, nil)

	stop, err := h.run(t)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stop != string(acp.StopReasonEndTurn) {
		t.Errorf("stop reason = %q, want end_turn", stop)
	}
	if got := p.callCount(); got != 3 {
		t.Errorf("provider called %d times, want 3 (one silent, the free re-issue, one answering)", got)
	}
	if got := h.sender.waitingPhases(); got != 1 {
		t.Errorf("emitted %d waiting phases, want 1", got)
	}
	msgs := h.assistantMessages()
	if len(msgs) != 1 || msgs[0].Content != "Here is the answer." {
		t.Errorf("transcript = %+v, want exactly the answer", msgs)
	}
}

// TestSilentRetryDoesNotConsumeReactTurns pins the loop-bound arithmetic: a call
// that produced nothing is not a reasoning step, so it must not eat max_turns.
func TestSilentRetryDoesNotConsumeReactTurns(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{silent: true}, {silent: true}, {silent: true},
		{answer: "Finally."},
	}}
	h := newStallHarness(t, p, func(c *config.Agent) { c.MaxTurns = 1 })

	stop, err := h.run(t)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stop != string(acp.StopReasonEndTurn) {
		t.Errorf("stop reason = %q, want end_turn with max_turns 1 and three retries", stop)
	}
	if got := p.callCount(); got != 4 {
		t.Errorf("provider called %d times, want 4", got)
	}
}

// TestSilentRetryDisabledKeepsTheOldError is the settings switch: off restores
// today's behaviour exactly, including the message wording.
func TestSilentRetryDisabledKeepsTheOldError(t *testing.T) {
	off := false
	p := &stallProvider{script: []stallBehaviour{{silent: true}}}
	h := newStallHarness(t, p, func(c *config.Agent) { c.LLMStallRetry = &off })

	stop, err := h.run(t)
	if err == nil {
		t.Fatal("expected the turn to fail when the retry is switched off")
	}
	if stop != string(acp.StopReasonRefused) {
		t.Errorf("stop reason = %q, want agent_refused", stop)
	}
	if !strings.Contains(err.Error(), "model did not respond") {
		t.Errorf("error = %q, want the original wording", err)
	}
	if strings.Contains(err.Error(), "gave up after") {
		t.Errorf("error = %q, must not mention retries when none were attempted", err)
	}
	if got := p.callCount(); got != 1 {
		t.Errorf("provider called %d times, want 1", got)
	}
}

// TestSilentRetryGivesUpWithinBudget bounds the wait: once the budget is spent
// the user gets the error, and it says why it took so long.
func TestSilentRetryGivesUpWithinBudget(t *testing.T) {
	budget := 4
	p := &stallProvider{script: []stallBehaviour{{silent: true}}}
	h := newStallHarness(t, p, func(c *config.Agent) {
		c.LLMStallRetryDelaysMS = []int{2}
		c.LLMStallRetryMaxWaitMS = &budget
	})

	_, err := h.run(t)
	if err == nil {
		t.Fatal("expected the turn to fail once the retry budget was spent")
	}
	if !strings.Contains(err.Error(), "gave up after 2 retries") {
		t.Errorf("error = %q, want it to name the retries it spent", err)
	}
	if got := p.callCount(); got != 4 {
		t.Errorf("provider called %d times, want 4 (initial, the immediate re-issue, plus two waited retries)", got)
	}
}

// TestSilentReissueRunsBeforeTheWaitingLadder pins the order of the two
// recoveries a silent call has. The cheap one goes first and says nothing,
// because a sick member of a load-balanced group is gone by the next draw and a
// minute of waiting would buy nothing; the ladder is what a saturated gateway
// needs, and it is the only one the operator is told about.
func TestSilentReissueRunsBeforeTheWaitingLadder(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{silent: true},
		{answer: "Here is the answer."},
	}}
	h := newStallHarness(t, p, nil)

	if _, err := h.run(t); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := p.callCount(); got != 2 {
		t.Errorf("provider called %d times, want 2 (one silent, one answering)", got)
	}
	if got := h.sender.waitingPhases(); got != 0 {
		t.Errorf("emitted %d waiting phases, want 0: the free re-issue must not announce a wait", got)
	}
	// The replay is the same request, not a nudged one.
	if len(p.request(2)) != len(p.request(1)) {
		t.Errorf("the re-issue carried %d messages, the original %d: it must be the identical request",
			len(p.request(2)), len(p.request(1)))
	}
}

// TestSilentReissueObeysTheStallRetrySwitch keeps the free re-issue on the same
// switch as the ladder it heads: llm_stall_retry off means a call that produced
// nothing ends the turn, exactly as it did before either recovery existed.
func TestSilentReissueObeysTheStallRetrySwitch(t *testing.T) {
	off := false
	p := &stallProvider{script: []stallBehaviour{{silent: true}, {answer: "Unreachable."}}}
	h := newStallHarness(t, p, func(c *config.Agent) { c.LLMStallRetry = &off })

	if _, err := h.run(t); err == nil {
		t.Fatal("expected the turn to fail with the retry switch off")
	}
	if got := p.callCount(); got != 1 {
		t.Errorf("provider called %d times, want 1 with llm_stall_retry off", got)
	}
}

// TestRetryableProviderErrorIsWaitedOut covers the other half of a saturated
// gateway: a 503 that internal/llm has already exhausted its own retries on.
func TestRetryableProviderErrorIsWaitedOut(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{err: fmt.Errorf("openai stream: 503 Service Unavailable")},
		{answer: "Recovered."},
	}}
	h := newStallHarness(t, p, nil)

	stop, err := h.run(t)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stop != string(acp.StopReasonEndTurn) {
		t.Errorf("stop reason = %q, want end_turn", stop)
	}
	if got := p.callCount(); got != 2 {
		t.Errorf("provider called %d times, want 2", got)
	}
}

// TestStalledStreamKeepsPartialAndContinues is the mid-answer case: the text the
// user already watched arrive survives, and the model is asked to carry on.
func TestStalledStreamKeepsPartialAndContinues(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{partial: "The first half of the answer."},
		{answer: " And the rest."},
	}}
	h := newStallHarness(t, p, nil)

	stop, err := h.run(t)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stop != string(acp.StopReasonEndTurn) {
		t.Errorf("stop reason = %q, want end_turn", stop)
	}

	msgs := h.assistantMessages()
	if len(msgs) != 2 {
		t.Fatalf("transcript holds %d assistant messages, want 2 (partial then continuation)", len(msgs))
	}
	if msgs[0].Content != "The first half of the answer." {
		t.Errorf("partial answer = %q, want it preserved verbatim", msgs[0].Content)
	}
	if len(msgs[0].ToolCalls) != 0 {
		t.Errorf("a stalled message must not carry tool calls, got %+v", msgs[0].ToolCalls)
	}

	// The continuation prompt is LLM-facing only.
	var nudged bool
	for _, m := range p.lastMessages() {
		if m.Role == llm.RoleUser && strings.Contains(m.Content, "cut off part-way through") {
			nudged = true
		}
	}
	if !nudged {
		t.Error("the second request carried no continuation nudge")
	}
	for _, m := range h.st.GetMessages() {
		if strings.Contains(m.Content, "cut off part-way through") {
			t.Error("the continuation nudge leaked into the persisted transcript")
		}
	}
}

// TestStallWatchdogRearmsOnProgressOnlyFrames is the 984-frame regression: a
// model writing one large tool call delivers nothing the caller can see, and
// must not be mistaken for a dead connection.
func TestStallWatchdogRearmsOnProgressOnlyFrames(t *testing.T) {
	// Twenty frames at 10ms each is 200ms of stream against a 60ms guard: without
	// the progress signal re-arming it, this is cut long before the answer.
	p := &stallProvider{script: []stallBehaviour{
		{progressOnly: 20, answer: "Tool call finished."},
	}}
	h := newStallHarness(t, p, nil)

	stop, err := h.run(t)
	if err != nil {
		t.Fatalf("a healthy stream was cut: %v", err)
	}
	if stop != string(acp.StopReasonEndTurn) {
		t.Errorf("stop reason = %q, want end_turn", stop)
	}
	if got := p.callCount(); got != 1 {
		t.Errorf("provider called %d times, want 1 (no retry of a healthy stream)", got)
	}
	if got := h.sender.waitingPhases(); got != 0 {
		t.Errorf("a healthy stream emitted %d waiting phases, want 0", got)
	}
}

// TestStallContinuationIsBounded stops a provider that never finishes from
// looping forever: the partial answer stays, and the turn ends with a notice.
func TestStallContinuationIsBounded(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{{partial: "Half an answer."}}}
	h := newStallHarness(t, p, nil)

	stop, err := h.run(t)
	if err == nil {
		t.Fatal("expected the turn to stop once the continuation budget ran out")
	}
	if stop != string(acp.StopReasonRefused) {
		t.Errorf("stop reason = %q, want agent_refused", stop)
	}
	if !strings.Contains(err.Error(), "stopped sending data mid-answer") {
		t.Errorf("error = %q, want it to name the provider as the cause", err)
	}
	if got := p.callCount(); got != config.AgentDefaultLLMContinueMax+1 {
		t.Errorf("provider called %d times, want %d", got, config.AgentDefaultLLMContinueMax+1)
	}
	if len(h.assistantMessages()) == 0 {
		t.Error("the partial answer must survive in the transcript")
	}
}

// TestSilentRetryStopsImmediatelyOnCancel is the Stop path: the user must not
// have to sit out the pause.
func TestSilentRetryStopsImmediatelyOnCancel(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{{silent: true}}}
	h := newStallHarness(t, p, func(c *config.Agent) {
		c.LLMStallRetryDelaysMS = []int{int(time.Hour / time.Millisecond)}
		zero := 0
		c.LLMStallRetryMaxWaitMS = &zero // unbounded, so only the cancel can end it
	})

	waiting := make(chan struct{})
	h.sender.waiting = waiting
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	var stop string
	var err error
	go func() {
		defer close(done)
		stop, err = h.ag.Run(ctx, []acp.ContentBlock{{Type: "text", Text: "do the thing"}})
	}()

	// The first-token watchdog reissues once before entering the pause.
	// Cancelling during that request would test a different stop path.
	select {
	case <-waiting:
		cancel()
	case <-done:
		t.Fatalf("turn ended before the retry pause: stop=%q err=%v", stop, err)
	case <-time.After(10 * time.Second):
		t.Fatal("the provider never entered the retry pause")
	}

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after the turn was cancelled during the retry pause")
	}
	if err != nil {
		t.Errorf("cancelled turn returned an error: %v", err)
	}
	if stop != string(acp.StopReasonCancelled) {
		t.Errorf("stop reason = %q, want cancelled", stop)
	}
}

// TestReportedProviderFailuresAreRetried pins the exact error shapes seen against
// api.neuraldeep.ru. Both end a turn today; both are safe to replay because
// nothing reached the transcript.
func TestReportedProviderFailuresAreRetried(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{
			name: "unexpected EOF",
			err: fmt.Errorf("openai stream: %w", &url.Error{
				Op:  "Post",
				URL: "https://api.neuraldeep.ru/v1/chat/completions",
				Err: fmt.Errorf("unexpected EOF"),
			}),
		},
		{
			// internal/llm refuses this one on its own, because from inside a
			// provider a deadline cannot be told from the caller giving up.
			name: "client timeout while reading body",
			err: fmt.Errorf("openai stream: %w", &url.Error{
				Op:  "Post",
				URL: "https://api.neuraldeep.ru/v1/chat/completions",
				Err: fmt.Errorf("context deadline exceeded (Client.Timeout or context cancellation while reading body): %w", context.DeadlineExceeded),
			}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &stallProvider{script: []stallBehaviour{
				{err: tc.err},
				{answer: "Recovered."},
			}}
			h := newStallHarness(t, p, nil)

			stop, err := h.run(t)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if stop != string(acp.StopReasonEndTurn) {
				t.Errorf("stop reason = %q, want end_turn", stop)
			}
			if got := p.callCount(); got != 2 {
				t.Errorf("provider called %d times, want 2 (one failure, one answer)", got)
			}
		})
	}
}

// TestRefusedRequestIsNotRetried keeps a bad key or an unknown model from burning
// the whole retry budget: a request the endpoint rejected will be rejected again.
func TestRefusedRequestIsNotRetried(t *testing.T) {
	// The shape the SDK actually returns: a typed error carrying the status, which
	// is what llm.HTTPStatus reads. A 4xx is a verdict on the request, not on the
	// endpoint's health.
	p := &stallProvider{script: []stallBehaviour{
		{err: fmt.Errorf("openai stream: %w", &openai.Error{StatusCode: 401})},
	}}
	h := newStallHarness(t, p, nil)

	_, err := h.run(t)
	if err == nil {
		t.Fatal("expected a rejected request to end the turn")
	}
	if got := p.callCount(); got != 1 {
		t.Errorf("provider called %d times, want 1 (a refusal must not be retried)", got)
	}
}

// TestTransportFailureAfterDeltasIsCarriedOnNotReplayed is the duplication
// guard. A transport failure mid-stream returns no response at all, yet the
// deltas it managed to send are already on the user's screen: sending the same
// request again would show that text twice. Since upstream 1.2.9's provider
// recovery the turn goes on anyway - but by keeping the text once and asking
// the model to continue from it, never by replaying the request.
func TestTransportFailureAfterDeltasIsCarriedOnNotReplayed(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{deltaThenErr: "Half a sentence", err: fmt.Errorf("openai stream: unexpected EOF")},
		{answer: " and the rest."},
	}}
	h := newStallHarness(t, p, func(a *config.Agent) { a.LLMContinueErrorDelaysMS = []int{1} })

	if _, err := h.run(t); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := p.callCount(); got != 2 {
		t.Fatalf("provider called %d times, want the failed call and one continuation", got)
	}
	msgs := h.assistantMessages()
	if len(msgs) != 2 || msgs[0].Content != "Half a sentence" {
		t.Fatalf("assistant messages = %+v, want the delivered text kept once, then the rest", msgs)
	}
	// The second request carries the kept text and the nudge, so it is not the
	// first request sent again.
	second := p.request(2)
	var sawPartial, nudged bool
	for _, m := range second {
		if m.Role == llm.RoleAssistant && m.Content == "Half a sentence" {
			sawPartial = true
		}
		if m.Role == llm.RoleUser && m.Content == providerRecoveryNudge {
			nudged = true
		}
	}
	if !sawPartial || !nudged {
		t.Errorf("the continuation was a replay: partial=%v nudge=%v", sawPartial, nudged)
	}
}

// A provider failure cut the answer mid-line, and the model carries it on by
// writing that line again from its start (seen live on NeuralDeep after a
// connection reset). The kept text stops at the last line end, as the stall
// path's does, so the line reaches the answer once.
func TestTransportFailureMidLineKeepsTheTextUpToTheLastLineEnd(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{deltaThenErr: "1. The first point.\n2. The second po", err: fmt.Errorf("openai stream: unexpected EOF")},
		{answer: "2. The second point, whole.\n3. The third."},
	}}
	h := newStallHarness(t, p, func(a *config.Agent) { a.LLMContinueErrorDelaysMS = []int{1} })

	if _, err := h.run(t); err != nil {
		t.Fatalf("Run: %v", err)
	}
	msgs := h.assistantMessages()
	if len(msgs) != 2 || msgs[0].Content != "1. The first point.\n" {
		t.Fatalf("assistant messages = %+v, want the text kept up to its last line end", msgs)
	}
	if joined := msgs[0].Content + msgs[1].Content; strings.Count(joined, "2. The second") != 1 {
		t.Fatalf("answer = %q, want the cut line once", joined)
	}
}

// With agent.llm_continue off the same failure ends the turn with the error,
// and nothing is sent again.
func TestTransportFailureAfterDeltasEndsTheTurnWithContinueOff(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{deltaThenErr: "Half a sentence", err: fmt.Errorf("openai stream: unexpected EOF")},
		{answer: "Recovered."},
	}}
	off := false
	h := newStallHarness(t, p, func(a *config.Agent) { a.LLMContinue = &off })

	if _, err := h.run(t); err == nil {
		t.Fatal("expected the turn to surface the transport error")
	}
	if got := p.callCount(); got != 1 {
		t.Errorf("provider called %d times, want 1 (delivered output must never be replayed)", got)
	}
}

// TestCutStreamRunsWholeToolCalls: a stream the transport cut mid-answer may
// still have delivered whole tool calls - arguments that parse. Those are the
// step the model finished asking for: they run and the turn carries on from
// their results, instead of the whole step dying with the cut. The pair is
// fork(cut-keeps-complete-calls): upstream drops every call of an unfinished
// answer.
func TestCutStreamRunsWholeToolCalls(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{
			deltaThenErr: "Let me look at it first.",
			err:          fmt.Errorf("openai stream: stream truncated: connection closed before a terminal marker"),
			cutWithToolCalls: []llm.ToolCall{
				{ID: "call_1", Name: "read", InputJSON: `{"path":"billing.py"}`},
			},
		},
		{answer: "Read it; here is the summary."},
	}}
	h := newStallHarness(t, p, nil)

	stop, err := h.run(t)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stop != string(acp.StopReasonEndTurn) {
		t.Errorf("stop reason = %q, want end_turn", stop)
	}
	// The cut step's call ran: it is in the transcript and answered with a
	// result of its own, so no tool_call_id is left dangling.
	var sawCall, sawResult bool
	for _, m := range h.st.GetMessages() {
		for _, tc := range m.ToolCalls {
			if tc.ID == "call_1" {
				sawCall = true
			}
		}
		if m.Role == llm.RoleTool && m.ToolCallID == "call_1" {
			sawResult = true
		}
	}
	if !sawCall || !sawResult {
		t.Fatalf("the whole tool call did not run (persisted=%v result=%v); transcript: %+v",
			sawCall, sawResult, h.st.GetMessages())
	}
	// The next request is the ordinary one that carries the tool result - the
	// cut step was not thrown away and asked for again.
	for _, m := range p.request(2) {
		if m.Role == llm.RoleUser && (m.Content == providerRecoveryNudge || m.Content == streamStallNudge) {
			t.Errorf("the delivered tool step was replayed as a continuation; nudge %q", m.Content)
		}
	}
}

// TestCutStreamDropsHalfWrittenToolCalls: of the calls a cut caught mid-way,
// only those whose arguments arrived whole run. The half-written one is not
// persisted at all, so no tool_call_id is announced without a result.
func TestCutStreamDropsHalfWrittenToolCalls(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{
			deltaThenErr: "Two calls at once.",
			err:          fmt.Errorf("openai stream: stream truncated: connection closed before a terminal marker"),
			cutWithToolCalls: []llm.ToolCall{
				{ID: "call_whole", Name: "read", InputJSON: `{"path":"billing.py"}`},
				{ID: "call_half", Name: "read", InputJSON: `{"path":"a.g`},
			},
		},
		{answer: "Done."},
	}}
	h := newStallHarness(t, p, nil)

	if _, err := h.run(t); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var sawWhole, sawHalf bool
	for _, m := range h.st.GetMessages() {
		for _, tc := range m.ToolCalls {
			if tc.ID == "call_half" {
				sawHalf = true
			}
		}
		if m.Role == llm.RoleTool && m.ToolCallID == "call_half" {
			sawHalf = true
		}
		if m.Role == llm.RoleTool && m.ToolCallID == "call_whole" {
			sawWhole = true
		}
	}
	if sawHalf {
		t.Errorf("a tool call cut mid-JSON was persisted or ran; transcript: %+v", h.st.GetMessages())
	}
	if !sawWhole {
		t.Errorf("the whole tool call did not run; transcript: %+v", h.st.GetMessages())
	}
}

// TestStallContinuationDoesNotConsumeReactTurns is the twin of
// TestSilentRetryDoesNotConsumeReactTurns for the other provider failure. A
// connection that died mid-answer is not a reasoning step the model chose, so
// carrying on must not shrink max_turns either.
func TestStallContinuationDoesNotConsumeReactTurns(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{partial: "The first half."},
		{partial: " A bit more."},
		{answer: " And the rest."},
	}}
	h := newStallHarness(t, p, func(c *config.Agent) { c.MaxTurns = 1 })

	stop, err := h.run(t)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stop != string(acp.StopReasonEndTurn) {
		t.Errorf("stop reason = %q, want end_turn with max_turns 1 and two stalls", stop)
	}
	if got := p.callCount(); got != 3 {
		t.Errorf("provider called %d times, want 3", got)
	}
}

// hasNudge reports whether one request carried an LLM-facing user message with
// this text. Every nudge in the ReAct loop travels that way and none of them are
// persisted, so the request slice is the only place to look for them.
func hasNudge(msgs []llm.Message, want string) bool {
	for _, m := range msgs {
		if m.Role == llm.RoleUser && strings.Contains(m.Content, want) {
			return true
		}
	}
	return false
}

// TestRepeatedRestartTellsTheModelItIsRepeating is the reported bug. A hub that
// keeps dropping the same answer used to get the same polite "carry on" every
// time, and the model answered it by starting over - the operator watched the
// same opening paragraph arrive every few minutes. The second time an opening
// comes back, the model is told so instead.
func TestRepeatedRestartTellsTheModelItIsRepeating(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{{partial: "I will fix the compile errors. First the constants."}}}
	h := newStallHarness(t, p, nil)

	_, err := h.run(t)
	if err == nil {
		t.Fatal("expected the turn to stop once the continuation budget ran out")
	}
	if got := p.callCount(); got != config.AgentDefaultLLMContinueMax+1 {
		t.Fatalf("provider called %d times, want %d", got, config.AgentDefaultLLMContinueMax+1)
	}

	// The first continuation cannot know it is a repeat yet.
	if !hasNudge(p.request(2), "cut off part-way through") {
		t.Error("the first continuation did not carry the plain stall nudge")
	}
	// The second one does: the same opening came back.
	if !hasNudge(p.request(3), "begins the same way") {
		t.Error("the second continuation did not tell the model it was repeating itself")
	}
	for _, m := range h.st.GetMessages() {
		if strings.Contains(m.Content, "begins the same way") {
			t.Error("the repeat nudge leaked into the persisted transcript")
		}
	}
	if !strings.Contains(err.Error(), "restarted the same answer") {
		t.Errorf("error = %q, want it to name the restarts as well as the provider", err)
	}
	if !strings.Contains(err.Error(), "stopped sending data mid-answer") {
		t.Errorf("error = %q, want the provider still named as the cause", err)
	}
}

// TestRepeatedRestartAsksForAnAnswerWithToolsWithheld is the escalation: a model
// that keeps restarting is eventually made to answer from what it has, the same
// way a model with nothing left but a quarantined loop is.
func TestRepeatedRestartAsksForAnAnswerWithToolsWithheld(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{{partial: "I will fix the compile errors."}}}
	h := newStallHarness(t, p, nil)

	if _, err := h.run(t); err == nil {
		t.Fatal("expected the turn to stop once the continuation budget ran out")
	}
	if !hasNudge(p.request(4), "No tools are available on this request") {
		t.Error("the third continuation did not take the tools away and ask for the answer")
	}
}

// TestReasoningOnlyStallIsNotAskedToContinueFromNothing covers the partial that
// had no answer text: only reasoning got through, and an OpenAI-compatible
// endpoint replays that as an empty assistant message. "Continue from exactly
// where it stops" then points at nothing, which is what makes the model start
// over.
func TestReasoningOnlyStallIsNotAskedToContinueFromNothing(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{partialReason: "Let me work out which constants are wrong."},
		{answer: "The constants are fixed."},
	}}
	h := newStallHarness(t, p, nil)

	stop, err := h.run(t)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stop != string(acp.StopReasonEndTurn) {
		t.Errorf("stop reason = %q, want end_turn", stop)
	}
	if hasNudge(p.request(2), "Continue from exactly where it stops") {
		t.Error("a reasoning-only stall was told to continue from an empty message")
	}
	if !hasNudge(p.request(2), "only your internal reasoning") {
		t.Error("a reasoning-only stall did not get its own nudge")
	}
}

// A stream cut mid-answer parks the turn behind a bubble the client is still
// showing as streaming. Until the client is told, it has nothing to display: the
// row the live status renders in is hidden for as long as a bubble streams, so
// the operator watches a frozen half-answer with no sign the turn is alive.
func TestStallMidAnswerAnnouncesTheParkAndClearsIt(t *testing.T) {
	h := newStallHarness(t, &stallProvider{script: []stallBehaviour{
		{partial: "The first half of the answer."},
		{answer: " And the rest."},
	}}, nil)

	if _, err := h.run(t); err != nil {
		t.Fatalf("run: %v", err)
	}

	phases := h.sender.phases()
	park := -1
	for i, p := range phases {
		if p == acp.LLMRetryPhaseContinuing {
			park = i
			break
		}
	}
	if park < 0 {
		t.Fatalf("the mid-answer park was never announced, phases = %v", phases)
	}
	// ...and it must be taken back once the provider started delivering again,
	// or the label outlives the wait and lies over a live answer. Only a resumed
	// phase does that: "retrying" says an attempt went out, not that it answered.
	cleared := false
	for _, p := range phases[park+1:] {
		if p == acp.LLMRetryPhaseResumed {
			cleared = true
			break
		}
	}
	if !cleared {
		t.Errorf("the park was announced but never cleared, phases = %v", phases)
	}
}

// A turn that never stalls must stay silent: no park, no clear.
func TestHealthyTurnAnnouncesNoPark(t *testing.T) {
	h := newStallHarness(t, &stallProvider{script: []stallBehaviour{{answer: "All done."}}}, nil)

	if _, err := h.run(t); err != nil {
		t.Fatalf("run: %v", err)
	}

	for _, p := range h.sender.phases() {
		if p == acp.LLMRetryPhaseContinuing {
			t.Fatalf("a healthy turn announced a park: %v", h.sender.phases())
		}
	}
}

func TestInterruptedFileMarkersOnEmptyContinuation(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancelAfterTool=%v", cancel), func(t *testing.T) {
			last := stallBehaviour{}
			if cancel {
				last = stallBehaviour{streamedCall: &llm.ToolCall{ID: "second", Name: "read", InputJSON: `{"path":"file.txt"}`}, err: context.Canceled}
			}
			p := &stallProvider{script: []stallBehaviour{
				{streamedCall: &llm.ToolCall{ID: "first", Name: "share_file", InputJSON: `{"path":"file.txt"}`}},
				{partial: "partial"}, last,
			}}
			h := newStallHarness(t, p, nil)
			if err := os.WriteFile(filepath.Join(h.st.CWD, "file.txt"), []byte("report"), 0600); err != nil {
				t.Fatal(err)
			}
			stop, err := h.run(t)
			if !cancel && (err != nil || stop != string(acp.StopReasonEndTurn)) {
				t.Fatalf("stop=%q err=%v", stop, err)
			}
			h.sender.mu.Lock()
			defer h.sender.mu.Unlock()
			var markers string
			for _, m := range h.assistantMessages() {
				if strings.HasPrefix(m.Content, "partial") {
					markers = session.ArtifactMarkers(m.Artifacts)
					if m.Truncated || len(m.Artifacts) != 1 || m.Content != "partial\n\n"+markers {
						t.Fatalf("fragment=%+v events=%q", m, h.sender.events)
					}
				}
			}
			want := "call:first|partial|\n\n" + markers
			if cancel {
				want += "|call:second"
			}
			if got := strings.Join(h.sender.events, "|"); markers == "" || got != want {
				t.Fatalf("stop=%q err=%v events=%q, want %q", stop, err, got, want)
			}
		})
	}
}

func TestInterruptedToolRetryKeepsFileAfterContinuedText(t *testing.T) {
	for _, deltaOnly := range []bool{false, true} {
		t.Run(fmt.Sprintf("deltaOnly=%v", deltaOnly), func(t *testing.T) {
			p := &stallProvider{script: []stallBehaviour{
				{streamedCall: &llm.ToolCall{ID: "first", Name: "share_file", InputJSON: `{"path":"file.txt"}`}},
				{partial: "part"},
				{deltaOnly: deltaOnly, streamedCall: &llm.ToolCall{ID: "second", Name: "read", InputJSON: `{"path":"`}, err: fmt.Errorf("openai stream: 503 Service Unavailable")},
				{answer: "ial"},
			}}
			h := newStallHarness(t, p, nil)
			h.ag.cfg.Agent.LLMContinueErrorDelaysMS = []int{1}
			if err := os.WriteFile(filepath.Join(h.st.CWD, "file.txt"), []byte("report"), 0600); err != nil {
				t.Fatal(err)
			}
			stop, err := h.run(t)
			if err != nil || stop != string(acp.StopReasonEndTurn) {
				t.Fatalf("stop=%q err=%v", stop, err)
			}
			var text strings.Builder
			var markers string
			for _, msg := range h.assistantMessages() {
				text.WriteString(msg.Content)
				markers += session.ArtifactMarkers(msg.Artifacts)
			}
			h.sender.mu.Lock()
			defer h.sender.mu.Unlock()
			want := "partial\n\n" + markers
			if markers == "" || text.String() != want || strings.Join(h.sender.events, "") != "call:first"+want {
				t.Fatalf("history=%q events=%q want=%q", text.String(), h.sender.events, want)
			}
		})
	}
}

func TestInterruptedAnswerClosesBeforeRetainedTool(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{
		{streamedCall: &llm.ToolCall{ID: "first", Name: "share_file", InputJSON: `{"path":"file.txt"}`}},
		{partial: "partial"},
		{streamedCall: &llm.ToolCall{ID: "second", Name: "read", InputJSON: `{"path":"file.txt"}`}, err: fmt.Errorf("openai stream: 503 Service Unavailable")},
		{answer: "done"},
	}}
	h := newStallHarness(t, p, nil)
	if err := os.WriteFile(filepath.Join(h.st.CWD, "file.txt"), []byte("report"), 0600); err != nil {
		t.Fatal(err)
	}
	if stop, err := h.run(t); err != nil || stop != string(acp.StopReasonEndTurn) {
		t.Fatalf("stop=%q err=%v", stop, err)
	}
	h.sender.mu.Lock()
	defer h.sender.mu.Unlock()
	var markers string
	for _, msg := range h.assistantMessages() {
		if strings.HasPrefix(msg.Content, "partial") {
			markers = session.ArtifactMarkers(msg.Artifacts)
		}
	}
	want := "call:first|partial|\n\n" + markers + "|call:second|done"
	if got := strings.Join(h.sender.events, "|"); markers == "" || got != want {
		t.Fatalf("events=%q, want %q", got, want)
	}
}
