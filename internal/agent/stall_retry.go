package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
)

// stallRetry paces re-issuing an LLM call that produced no output at all.
//
// A saturated gateway answers nothing for minutes: the first-token watchdog cuts
// the stream, and without this the turn dies and the user restarts it by hand.
// internal/llm's own retry layer cannot help here - it classifies the watchdog's
// cancellation as a user Stop (it cannot tell the two apart) and its ladder is
// seconds, not minutes.
//
// Reissues share llm_retry_max with transport retries. This ladder adds
// minute-scale pauses, bounded separately by llm_stall_retry_max_wait_ms.
type stallRetry struct {
	enabled bool
	// delays is the pause before each attempt; the last entry repeats for every
	// attempt past the end of the slice, which is what makes "then every five
	// minutes" a schedule rather than an extra knob.
	delays  []time.Duration
	maxWait time.Duration // 0 = unbounded
	waited  time.Duration
	retries int
}

func newStallRetry(a *config.Agent) stallRetry {
	return stallRetry{
		enabled: a.LLMStallRetryEnabled(),
		delays:  a.EffectiveLLMStallRetryDelays(),
		maxWait: a.EffectiveLLMStallRetryMaxWait(),
	}
}

// next reports the pause before the next attempt, and whether the budget allows
// one at all. The budget is checked against the pause about to be taken, so the
// loop gives up now rather than sleeping into a deadline it has already passed.
func (s *stallRetry) next() (time.Duration, bool) {
	if !s.enabled || len(s.delays) == 0 {
		return 0, false
	}
	i := s.retries
	if i >= len(s.delays) {
		i = len(s.delays) - 1
	}
	d := s.delays[i]
	if s.maxWait > 0 && s.waited+d > s.maxWait {
		return 0, false
	}
	s.retries++
	s.waited += d
	return d, true
}

// wait pauses for d, returning an error the moment the turn is cancelled. The
// pause is minutes long, so a user Stop must end the turn rather than sit it out:
// that is why this selects on the context instead of sleeping.
func (s *stallRetry) wait(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// attempts is how many retries have been handed out, for logging and for the
// give-up notice.
func (s *stallRetry) attempts() int { return s.retries }

// spent is the total pause taken so far, for the give-up notice.
func (s *stallRetry) spent() time.Duration { return s.waited }

// stallRetryableError reports whether a failed LLM call is worth waiting out.
//
// It is only ever consulted once the caller has established that the turn context
// is alive, the user did not stop the turn, and nothing reached the transcript -
// so replaying is always *safe* by that point. This decides whether it is
// *useful*, and the default leans towards trying again: a saturated gateway
// fails in many shapes, and sitting out a pause costs far less than handing the
// user an error they will retype "continue" at.
func stallRetryableError(err error) bool {
	if err == nil {
		return false
	}
	if llm.IsRetryableProviderError(err) {
		return true
	}
	// internal/llm refuses to retry a deadline because from inside a provider a
	// deadline is indistinguishable from the caller giving up. Here it is not: the
	// turn context was checked and is alive, so this deadline belongs to the
	// provider - providers[].timeout_ms, or the transport's response-header
	// timeout - and is exactly the "Client.Timeout ... while reading body" failure
	// a struggling hub produces.
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	// A refused request stays refused. A bad key, an unknown model or a malformed
	// payload will fail identically in five minutes, so those end the turn at once
	// instead of burning the retry budget. 408 and 429 are timing, not refusal,
	// and are already retryable above.
	if code := llm.HTTPStatus(err); code >= 400 && code < 500 {
		return false
	}
	return true
}

// How many times one turn may be asked to carry on after the provider stopped
// sending data mid-answer is agent.llm_continue_max (default 3). Deliberately
// not shared with the loop guard's nudge budget: a saturated hub is an
// infrastructure fault, not model misbehaviour, and letting it spend that
// budget would disarm the runaway-loop protection.

// continueDelay is the pause before the nth continuation of a turn (0-based
// count of those already made), from a list whose last entry repeats.
func continueDelay(delays []time.Duration, n int) time.Duration {
	if len(delays) == 0 {
		return 0
	}
	if n >= len(delays) {
		n = len(delays) - 1
	}
	if n < 0 {
		n = 0
	}
	if delays[n] < 0 {
		return 0
	}
	return delays[n]
}

// sleepCtx waits d or until ctx ends, whichever comes first. A non-positive d
// returns at once.
func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// continueOffError ends a turn the stall guard cut when carrying on is off
// (agent.llm_continue: false, or llm_continue_max: 0): the partial answer is
// kept, and the notice names the setting that would have carried it on.
func continueOffError(idle time.Duration) error {
	return fmt.Errorf("stopped: the provider stopped sending data mid-answer (no progress for %v); carrying on a cut answer is off (agent.llm_continue)", idle)
}

// humanDuration rounds a duration for a message a person reads: whole
// seconds once it is a second or more, milliseconds below that.
func humanDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d >= time.Second {
		return d.Round(time.Second).String()
	}
	return d.Round(time.Millisecond).String()
}

// streamStallNudge asks the model to resume a response the transport cut short.
// LLM-facing only; never persisted to the transcript, the same contract as
// streamLoopNudge and emptyAssistantContinuationNudge.
const streamStallNudge = "Your previous response was cut off part-way through: the connection stopped delivering data before you finished. Everything you had produced is in the message above. Continue from exactly where it stops - do not repeat, restate or summarise anything you already wrote, and do not start over."

// stallNoTextNudge replaces streamStallNudge when the cut answer carried no
// visible text at all - only reasoning. OpenAI-compatible endpoints do not treat
// reasoning as conversation content, so "continue from exactly where it stops"
// points the model at an effectively empty message, and it answers that by
// thinking the whole thing through again from the top.
const stallNoTextNudge = "Your previous response was cut off before you wrote any answer text: only your internal reasoning got through, and it is not part of this conversation. Do not think it all through again from the start. Take the next concrete action now - make the tool call you had decided on, or write the reply - and keep it short enough to survive the connection."

// stallAbortError is the notice surfaced when the provider keeps cutting the
// answer short and the continuation budget runs out. restarts, when any were
// detected, says the model answered each continuation by starting the same reply
// over rather than carrying it on - the two halves of the failure the operator
// watched, in one line.
func stallAbortError(idle time.Duration, continued, restarts int) error {
	msg := fmt.Sprintf("stopped: the provider stopped sending data mid-answer (no progress for %v) and did not finish after %d continuation attempts", idle, continued)
	if restarts > 0 {
		msg += fmt.Sprintf("; the model restarted the same answer %d times instead of continuing it", restarts)
	}
	return errors.New(msg)
}

// stallGaveUpSuffix explains a wait the user sat through, so the error that ends
// a turn says why it took so long. Empty when nothing was ever retried, which
// keeps the message identical to the pre-retry wording.
func stallGaveUpSuffix(s *stallRetry) string {
	if s.attempts() == 0 {
		return ""
	}
	return fmt.Sprintf("; gave up after %d retries over %v", s.attempts(), s.spent())
}

// waitForStalledProvider pauses before re-issuing a call the provider answered
// with nothing at all. Only such calls reach here: nothing was delivered, so the
// replay is exact and cannot duplicate anything in the transcript.
//
// It reports whether the caller should retry. A false retry with cancelled set
// means the turn was stopped during the pause and the caller must return a clean
// cancellation rather than an error.
func (a *Agent) waitForStalledProvider(ctx context.Context, s *stallRetry, sessionID, reason string) (retry bool, cancelled bool) {
	d, ok := s.next()
	if !ok {
		return false, false
	}
	a.reportProviderRecovery(errors.New(reason), d, s.attempts(), a.cfg.Agent.EffectiveLLMRetryMax())
	a.log.Warn("provider produced no output; waiting before retry",
		"reason", reason, "attempt", s.attempts(), "delay", d, "waited", s.spent())
	_ = a.server.SendSessionUpdate(sessionID, acp.LLMRetryUpdate{
		SessionUpdate: acp.UpdateTypeLLMRetry,
		Phase:         acp.LLMRetryPhaseWaiting,
		Attempt:       s.attempts(),
		DelayMS:       d.Milliseconds(),
	})
	if err := s.wait(ctx, d); err != nil {
		return false, true
	}
	if a.state.IsUserCancelledTurn() {
		return false, true
	}
	_ = a.server.SendSessionUpdate(sessionID, acp.LLMRetryUpdate{
		SessionUpdate: acp.UpdateTypeLLMRetry,
		Phase:         acp.LLMRetryPhaseRetrying,
		Attempt:       s.attempts(),
	})
	return true, false
}

// lineReadsComplete reports whether a trailing line reads as a finished line
// rather than a fragment the stream cut mid-write. Closing formatting alone
// is not a boundary: "2. **Safety**" can still be the start of a list item.
func lineReadsComplete(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		// Nothing after the line end: nothing was cut.
		return true
	}
	// A standalone closing brace or code fence ends a structural line.
	if line == "}" || line == "```" || line == "~~~" {
		return true
	}
	// Preserve sentence punctuation inside a closing quote or Markdown span,
	// but do not mistake the quote/span itself for a completed sentence.
	line = strings.TrimRight(line, "»\"'”’)]}`*_ \t\r")
	r, _ := utf8.DecodeLastRuneInString(line)
	if !strings.ContainsRune(".!?…", r) {
		return false
	}
	// A bare ordered-list marker ("2.") has not delivered its item yet.
	if r == '.' && strings.Trim(line[:len(line)-1], "0123456789") == "" {
		return false
	}
	return true
}

// trimToResumeBoundary cuts a stalled partial answer back to a point the model can
// resume from cleanly.
//
// A stream can stop anywhere - mid-word, mid-list-item - and a model asked to
// carry on restarts the line it was interrupted in rather than continuing the
// fragment. Measured live against qwen3.6 on api.neuraldeep.ru: a partial ending
// "1. Use the" came back as "1. Use the1. Use the active voice ...", duplicating
// the fragment at the seam no matter how firmly the nudge says not to repeat.
//
// Dropping the unfinished trailing line makes both model behaviours safe: whether
// it repeats that line or starts the next one, the text joins up exactly once.
// A trailing line that reads complete stays whole instead: a cut that took only
// the tail of the stream must not cost a line the model will never write again -
// it carries on with the NEXT line, and the dropped one is gone for good.
// Prose with no line breaks falls back to the last sentence end. A partial with
// neither is left alone - keeping text the user watched arrive beats discarding
// all of it to avoid a seam.
func trimToResumeBoundary(s string) string {
	i := strings.LastIndexByte(s, '\n')
	line := s
	if i >= 0 {
		line = s[i+1:]
	}
	if lineReadsComplete(line) {
		return s
	}
	if i >= 0 {
		return s[:i+1]
	}
	if j := strings.LastIndexAny(s, ".!?"); j >= 0 && j+1 < len(s) {
		return s[:j+1]
	}
	return s
}

// persistStalledMessage stores the partial assistant message from a stream the
// stall guard cut, and reports whether anything was worth keeping.
//
// Tool calls are deliberately dropped. The whole ones never reach here - the
// loop runs them like a delivered tool step (fork(cut-keeps-complete-calls)) -
// so what is left are calls whose JSON arguments were cut mid-write; and every
// tool_call_id an assistant message announces must get a result, or
// OpenAI-compatible endpoints reject the next request in the conversation.
// Replaying an invalid call is worse than losing it.
func (a *Agent) persistStalledMessage(
	response *llm.Response,
	reasoningBuf *strings.Builder,
	segments *segmentLedger,
	reasonClockStart, reasonClockEnd time.Time,
) bool {
	content := ""
	if response != nil {
		content = trimToResumeBoundary(response.Content)
	}
	reasonRaw := reasoningBuf.String()
	reasonTrim := strings.TrimSpace(reasonRaw)
	reasonStore, reasonSig := reasoningForStorage(reasonTrim, reasonRaw, response)

	if strings.TrimSpace(content) == "" && strings.TrimSpace(reasonStore) == "" {
		return false
	}

	var reasoningMs int64
	if reasonTrim != "" && !reasonClockStart.IsZero() {
		end := reasonClockEnd
		if end.IsZero() {
			end = time.Now()
		}
		if d := end.Sub(reasonClockStart); d > 0 {
			reasoningMs = d.Milliseconds()
		}
	}

	a.addAssistantMessage(llm.Message{
		Role:    llm.RoleAssistant,
		Content: content,
		// Keep the line boundary chosen by trimToResumeBoundary.
		Truncated:           strings.HasSuffix(content, "\n"),
		Reasoning:           reasonStore,
		ReasoningSignature:  reasonSig,
		ReasoningDurationMs: reasoningMs,
		Segments:            segmentsFromLedger(segments, reasonStore, content),
		Model:               a.state.EffectiveModelID(a.cfg),
		CreatedAt:           time.Now().UTC().Format(time.RFC3339),
	})
	a.refreshConversationContextUsage(true)
	return true
}
