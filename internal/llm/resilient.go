package llm

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/openai/openai-go"

	"github.com/hijera/foxxycode-agent/internal/config"
)

const (
	defaultLLMRetryMax      = config.AgentDefaultLLMRetryMax
	defaultLLMRetryBase     = time.Second
	defaultLLMRetryMaxDelay = 60 * time.Second
)

// ResilientOptions configures retry and pacing for LLM calls.
type ResilientOptions struct {
	// Name and Model say which provider row the wrapper calls
	// (ProviderInput.Name and .Model): they label the CallEvent of every
	// attempt. A bare wrapper leaves them empty.
	Name, Model string

	RetryMax int
	// RetryDisabled means retries were explicitly turned off (llm_retry_max: 0):
	// a zero RetryMax alone still falls back to the default, so the zero value
	// of this struct keeps its historical behavior.
	RetryDisabled bool
	RetryBase     time.Duration
	RetryMaxDelay time.Duration
	MinInterval   time.Duration
	Logger        *slog.Logger
	// CallBudget bounds one call: the time this call may spend, its sleeps
	// on a limit included, before the caller's own timer would cut it (the
	// agent's first-token timer). A pause that would not fit fails fast as
	// a QuotaResetError. Zero means no such bound.
	CallBudget time.Duration
	// RetryBudget bounds the caller's unit of work (the agent's user turn):
	// what the Ledger already holds plus this call's own time, sleeps on a
	// limit included. Unset (RetryBudgetSet false) means the ladder alone;
	// set to zero it means no sleep on a limit at all, so every named
	// pause is reported and an unnamed 429 ends the call at once.
	RetryBudget    time.Duration
	RetryBudgetSet bool
	// Ledger, when set, receives every sleep taken after a 429 and its
	// total counts against RetryBudget.
	Ledger LimitLedger
}

func (o ResilientOptions) withDefaults() ResilientOptions {
	out := o
	if out.RetryDisabled {
		out.RetryMax = 0
	} else if out.RetryMax <= 0 {
		out.RetryMax = defaultLLMRetryMax
	}
	if out.RetryBase <= 0 {
		out.RetryBase = defaultLLMRetryBase
	}
	if out.RetryMaxDelay <= 0 {
		out.RetryMaxDelay = defaultLLMRetryMaxDelay
	}
	return out
}

// ResilientOptionsFromAgent maps config.Agent LLM pacing fields to provider
// options. retryMax is the config-resolved value (Agent.EffectiveLLMRetryMax):
// an explicit 0 disables retries entirely.
func ResilientOptionsFromAgent(retryMax, retryBaseMS, minIntervalMS int) ResilientOptions {
	opts := ResilientOptions{RetryMax: retryMax, RetryDisabled: retryMax == 0}
	if retryBaseMS > 0 {
		opts.RetryBase = time.Duration(retryBaseMS) * time.Millisecond
	}
	if minIntervalMS > 0 {
		opts.MinInterval = time.Duration(minIntervalMS) * time.Millisecond
	}
	return opts.withDefaults()
}

type resilientProvider struct {
	inner Provider
	opts  ResilientOptions
	mu    sync.Mutex
	last  time.Time
}

func wrapResilient(inner Provider, opts ResilientOptions) Provider {
	if inner == nil {
		return nil
	}
	return &resilientProvider{inner: inner, opts: opts.withDefaults()}
}

// log is where the wrapper's verdicts go: the logger the caller passed, else the
// process logger the entry points installed with SetDebugLogger. Resolved per
// call rather than at wrap time, and never slog.Default(): nothing installs the
// process logger as the default, so those lines went to stderr, which the
// editor plugins and the desktop app discard.
func (p *resilientProvider) log() *slog.Logger {
	if p.opts.Logger != nil {
		return p.opts.Logger
	}
	return debugLogger()
}

// Unwrap exposes the wrapped provider so optional interfaces (RawCompleter) can
// be reached through the resilience layer.
func (p *resilientProvider) Unwrap() Provider { return p.inner }

func (p *resilientProvider) Complete(ctx context.Context, messages []Message, tools []ToolDefinition) (*Response, error) {
	ctx, finish := startDiagnosticCall(ctx, "complete")
	defer finish()
	resp, err := p.callWithRetry(ctx, func(ctx context.Context, _ *attemptClock) (*Response, error) {
		return p.inner.Complete(ctx, messages, tools)
	})
	if !isVisionRejection(err, messages) {
		return resp, err
	}
	p.logVisionFallback(ctx, err)
	stripped := messagesWithoutImages(messages)
	return p.callWithRetry(ctx, func(ctx context.Context, clock *attemptClock) (*Response, error) {
		clock.retry = true
		return p.inner.Complete(ctx, stripped, tools)
	})
}

func (p *resilientProvider) Stream(ctx context.Context, messages []Message, tools []ToolDefinition, onChunk func(StreamChunk)) (*Response, error) {
	ctx, finish := startDiagnosticCall(ctx, "stream")
	defer finish()
	hasReceiver := onChunk != nil && ctx.Value(idleGuardOnlyKey{}) == nil
	started := time.Now()
	var first sync.Once
	// Only a request the endpoint refused outright can be safely re-issued: once a
	// delta has reached the caller, replaying the turn would duplicate output.
	// Atomic because a transport is free to deliver chunks from its own goroutine.
	var emitted atomic.Bool
	var attempt atomic.Int64
	guarded := func(c StreamChunk) {
		c.Attempt = int(attempt.Load())
		if c.TextDelta != "" || c.ReasoningDelta != "" || c.ToolCall != nil {
			emitted.Store(true)
			first.Do(func() { diagnosticEvent(ctx, "llm.first_chunk", "elapsed_ms", time.Since(started).Milliseconds()) })
		}
		if onChunk != nil {
			onChunk(c)
		}
	}
	resp, err := p.callWithRetry(ctx, func(ctx context.Context, clock *attemptClock) (*Response, error) {
		attempt.Add(1)
		return p.inner.Stream(ctx, messages, tools, clock.watch(guarded, hasReceiver))
	})
	if emitted.Load() || !isVisionRejection(err, messages) {
		return resp, err
	}
	p.logVisionFallback(ctx, err)
	stripped := messagesWithoutImages(messages)
	return p.callWithRetry(ctx, func(ctx context.Context, clock *attemptClock) (*Response, error) {
		clock.retry = true
		attempt.Add(1)
		return p.inner.Stream(ctx, stripped, tools, clock.watch(guarded, hasReceiver))
	})
}

// logVisionFallback reports the downgrade the same way from both transports: the
// turn survives, but the model is answering without having seen the picture, and
// that is worth a line in the log.
func (p *resilientProvider) logVisionFallback(ctx context.Context, err error) {
	p.log().WarnContext(ctx, "endpoint rejected image input; retrying without images",
		"error", err)
}

func (p *resilientProvider) callWithRetry(ctx context.Context, fn func(context.Context, *attemptClock) (*Response, error)) (*Response, error) {
	var lastErr error
	start := time.Now()
	// What the caller's unit of work had spent on limits before this call:
	// this call's own sleeps are in the elapsed time already, so counting
	// the live ledger would book them twice.
	spentBefore := p.ledgerSpent()
	allowance := retryAllowanceFrom(ctx)
	for attempt := 0; attempt <= p.opts.RetryMax; attempt++ {
		// Inside the loop so llm_min_interval_ms paces retry attempts too, not
		// only fresh calls: the pause stacks with the retry delay below, and
		// the effective gap is whichever of the two is longer.
		if err := p.waitMinInterval(ctx); err != nil {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		attemptStart := time.Now()
		diagnosticEvent(ctx, "llm.attempt.start", "attempt", attempt+1)
		allowance.recordAttempt(attempt > 0)
		clock := &attemptClock{began: time.Now(), retry: attempt > 0}
		resp, err := fn(ctx, clock)
		p.observeAttempt(clock, resp, err)
		diagnosticEvent(ctx, "llm.attempt.end", "attempt", attempt+1, "elapsed_ms", time.Since(attemptStart).Milliseconds(), "status", httpStatusFromError(err), "failed", err != nil)
		p.markCallFinished()
		if err == nil {
			return resp, nil
		}
		lastErr = err
		// fork(cut-keeps-complete-calls): a partial response can carry a whole
		// tool call even before any text or finalized ToolCall chunk was emitted.
		// Hand it to the agent next to the error; replaying would discard that
		// delivered step and replace it with whatever the next request produces.
		if resp != nil && len(WholeToolCalls(resp.ToolCalls)) > 0 {
			return resp, err
		}
		if ctx.Err() != nil || !isRetryableLLMError(err) {
			// Every call that ends here was otherwise silent in the log: the
			// reason tells a guard's or a user's cancel from an error the
			// provider made final.
			reason := "not retryable"
			if ctx.Err() != nil {
				reason = "context ended: " + ctx.Err().Error()
				if cause := context.Cause(ctx); cause != nil && cause != ctx.Err() {
					reason += " (" + cause.Error() + ")"
				}
			}
			p.log().DebugContext(ctx, "LLM request failed; not retrying",
				"attempt", attempt+1,
				"took", time.Since(attemptStart).Round(time.Millisecond),
				"reason", reason,
				"error", err,
			)
			return resp, err
		}
		// After the retryable gate, so a 429 that arrived mid-stream (never
		// retryable once text was emitted) is never re-issued; before the
		// attempt gate, so retries disabled still fail typed.
		elapsed := time.Since(start)
		retriesLeft := p.opts.RetryMax - attempt
		if allowance != nil {
			retriesLeft = min(retriesLeft, allowance.Snapshot().Remaining)
		}
		if reset := p.quotaReset(err, retriesLeft, elapsed, spentBefore); reset != nil {
			return nil, reset
		}
		if retriesLeft == 0 {
			p.log().WarnContext(ctx, "LLM request failed; retries exhausted",
				"attempts", attempt+1,
				"took", time.Since(attemptStart).Round(time.Millisecond),
				"total", time.Since(start).Round(time.Millisecond),
				"error", err,
			)
			return resp, err
		}
		delay := retryDelayForError(err, attempt, p.opts.RetryBase, p.opts.RetryMaxDelay)
		if delay <= 0 {
			delay = p.opts.RetryBase
		}
		diagnosticEvent(ctx, "llm.retry.wait", "next_attempt", attempt+2, "delay_ms", delay.Milliseconds(), "status", httpStatusFromError(err))
		p.log().WarnContext(ctx, "LLM request failed; retrying",
			"attempt", attempt+1,
			"next_attempt", attempt+2,
			"max_attempts", p.opts.RetryMax+1,
			"delay", delay,
			"took", time.Since(attemptStart).Round(time.Millisecond),
			"error", err,
		)
		onLimit := httpStatusFromError(err) == 429
		bounded := p.opts.RetryBudgetSet || p.opts.CallBudget > 0
		if onLimit && bounded && delay > p.retryBudget(retriesLeft, elapsed, spentBefore) {
			// A 429 that named no pause takes the ordinary backoff only
			// while the caller's bounds allow, the call's own as much as
			// the unit of work's; past them the call ends with the
			// provider's own error rather than sleeping into the caller's
			// timer. No reset is invented for it: the typed error, and the
			// countdown built on it, stand for a moment the provider named.
			return resp, err
		}
		if !allowance.TakeRetry() {
			return resp, err
		}
		sleepStart := time.Now()
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			p.chargeLimitSleep(onLimit, time.Since(sleepStart))
			return resp, ctx.Err()
		case <-timer.C:
			p.chargeLimitSleep(onLimit, time.Since(sleepStart))
		}
	}
	return nil, lastErr
}

// ledgerSpent is what the caller's unit of work already spent on limits.
func (p *resilientProvider) ledgerSpent() time.Duration {
	if p.opts.Ledger == nil {
		return 0
	}
	return p.opts.Ledger.Spent()
}

// chargeLimitSleep books a sleep taken after a 429 to the caller's ledger.
func (p *resilientProvider) chargeLimitSleep(onLimit bool, d time.Duration) {
	if onLimit && p.opts.Ledger != nil && d > 0 {
		p.opts.Ledger.Charge(d)
	}
}

// quotaReset turns a 429 whose server-named pause (Retry-After, "Limit
// resets at", "retry in Ns") exceeds what the remaining retries could wait
// into a QuotaResetError. The loop still has retriesLeft waits of at
// most RetryMaxDelay each (none with retries disabled), and the caller may
// cap the total with RetryBudget (the agent passes its first-token timeout,
// which would cut a longer sleep anyway, and the wait's maximum when the
// wait is on, an explicit zero meaning no sleep on a limit at all): a pause
// inside that is retried as usual, a longer one could only end in the same
// 429 after the budget was burnt, so the caller learns of the reset at
// once, after this one request. A 429 that names no pause is never turned
// into a reset: its backoff is bounded by the budget in callWithRetry and
// the call ends with the provider's own error.
func (p *resilientProvider) quotaReset(err error, retriesLeft int, elapsed, spentBefore time.Duration) *QuotaResetError {
	if httpStatusFromError(err) != 429 {
		return nil
	}
	d, named := serverRetryDelay(err)
	if !named || d <= p.retryBudget(retriesLeft, elapsed, spentBefore) {
		return nil
	}
	return &QuotaResetError{ResetAt: time.Now().Add(d), Delay: d, Cause: err}
}

// retryBudgetHeadroom is what a retried request keeps of the caller's
// budget for itself: a pause that ate the whole remainder would send the
// request out with nothing left for its first token.
const retryBudgetHeadroom = 5 * time.Second

// retryBudget is the longest server-requested pause the loop honours by
// waiting at the given attempt: the ladder's remaining waits, bounded by
// what is left of the call's own budget (elapsed is the time this call has
// taken, its sleeps included) and of the unit of work's budget (spentBefore
// is what the ledger held before this call). Each bound keeps headroom for
// the request after the pause (a quarter of a small budget, five seconds
// of a large one), so that request is not cut by the caller's timer.
func (p *resilientProvider) retryBudget(retriesLeft int, elapsed, spentBefore time.Duration) time.Duration {
	budget := p.opts.RetryMaxDelay * time.Duration(max(0, retriesLeft))
	if p.opts.CallBudget > 0 {
		if left := p.opts.CallBudget - elapsed - budgetHeadroom(p.opts.CallBudget); left < budget {
			budget = left
		}
	}
	if p.opts.RetryBudgetSet {
		if left := p.opts.RetryBudget - spentBefore - elapsed - budgetHeadroom(p.opts.RetryBudget); left < budget {
			budget = left
		}
	}
	return budget
}

func budgetHeadroom(budget time.Duration) time.Duration {
	headroom := budget / 4
	if headroom > retryBudgetHeadroom {
		headroom = retryBudgetHeadroom
	}
	return headroom
}

// WrapResilient applies the retry, pacing and quota-reset rules to any
// provider, for harnesses that drive the agent over a fake provider and
// still want the wrapper's own verdicts on its errors. NewProvider applies
// the same wrapper to the real ones.
func WrapResilient(inner Provider, opts ResilientOptions) Provider {
	return wrapResilient(inner, opts)
}

func (p *resilientProvider) waitMinInterval(ctx context.Context) error {
	if p.opts.MinInterval <= 0 {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last.IsZero() {
		return nil
	}
	wait := p.opts.MinInterval - time.Since(p.last)
	if wait <= 0 {
		return nil
	}
	diagnosticEvent(ctx, "llm.pacing.wait", "delay_ms", wait.Milliseconds())
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (p *resilientProvider) markCallFinished() {
	if p.opts.MinInterval <= 0 {
		return
	}
	p.mu.Lock()
	p.last = time.Now()
	p.mu.Unlock()
}

var limitResetRE = regexp.MustCompile(`(?i)Limit resets at:\s*([0-9]{4}-[0-9]{2}-[0-9]{2}\s+[0-9]{2}:[0-9]{2}:[0-9]{2})\s*UTC`)

func parseLimitResetDelay(err error) (time.Duration, bool) {
	if err == nil {
		return 0, false
	}
	m := limitResetRE.FindStringSubmatch(err.Error())
	if len(m) != 2 {
		return 0, false
	}
	t, parseErr := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(m[1]), time.UTC)
	if parseErr != nil {
		return 0, false
	}
	d := time.Until(t)
	if d < 0 {
		return 0, false
	}
	return d + 200*time.Millisecond, true
}

// retryInRE matches the relative "retry in 31s" phrase gateways print in
// 429 bodies (api.neuraldeep.ru among them) when no absolute reset time is
// present.
var retryInRE = regexp.MustCompile(`(?i)\bretry in\s+([0-9]+(?:\.[0-9]+)?)\s*s(?:ec(?:onds?)?)?\b`)

func parseRetryInDelay(err error) (time.Duration, bool) {
	if err == nil {
		return 0, false
	}
	m := retryInRE.FindStringSubmatch(err.Error())
	if len(m) != 2 {
		return 0, false
	}
	secs, parseErr := strconv.ParseFloat(m[1], 64)
	if parseErr != nil || secs <= 0 {
		return 0, false
	}
	return time.Duration(secs * float64(time.Second)), true
}

// responseHeadersFromError digs the response headers out of a wrapped SDK
// error. FoxxyCode owns retries (features/llm_retry_ownership.feature), so the
// header parsing the SDKs would have done lives here instead.
func responseHeadersFromError(err error) (http.Header, bool) {
	var oai *openai.Error
	if errors.As(err, &oai) && oai.Response != nil {
		return oai.Response.Header, true
	}
	var ant *anthropic.Error
	if errors.As(err, &ant) && ant.Response != nil {
		return ant.Response.Header, true
	}
	return nil, false
}

// parseRetryAfterHeaders reads the server-requested pause from response
// headers: Retry-After-Ms (milliseconds) first — the more precise header
// wins, matching the SDKs' own order — then Retry-After as either delay
// seconds or an HTTP-date. Unparsable or non-positive values fall through
// so the next delay source gets its chance.
func parseRetryAfterHeaders(err error) (time.Duration, bool) {
	h, ok := responseHeadersFromError(err)
	if !ok {
		return 0, false
	}
	if ms := strings.TrimSpace(h.Get("Retry-After-Ms")); ms != "" {
		if v, parseErr := strconv.ParseFloat(ms, 64); parseErr == nil && v > 0 {
			return time.Duration(v * float64(time.Millisecond)), true
		}
	}
	ra := strings.TrimSpace(h.Get("Retry-After"))
	if ra == "" {
		return 0, false
	}
	if v, parseErr := strconv.ParseFloat(ra, 64); parseErr == nil {
		if v > 0 {
			return time.Duration(v * float64(time.Second)), true
		}
		return 0, false
	}
	if t, parseErr := http.ParseTime(ra); parseErr == nil {
		if d := time.Until(t); d > 0 {
			// HTTP-dates carry second resolution; the same pad as
			// parseLimitResetDelay absorbs clock skew.
			return d + 200*time.Millisecond, true
		}
	}
	return 0, false
}

// serverRetryDelay extracts the pause the server asked for, in priority
// order: response headers, the absolute "Limit resets at: ... UTC" body
// phrase, the relative "retry in Ns" body phrase.
func serverRetryDelay(err error) (time.Duration, bool) {
	if d, ok := parseRetryAfterHeaders(err); ok {
		return d, true
	}
	if d, ok := parseLimitResetDelay(err); ok {
		return d, true
	}
	if d, ok := parseRetryInDelay(err); ok {
		return d, true
	}
	return 0, false
}

func retryDelayForError(err error, attempt int, base, maxDelay time.Duration) time.Duration {
	if d, ok := serverRetryDelay(err); ok {
		if d > maxDelay {
			return maxDelay
		}
		return d
	}
	if base <= 0 {
		base = defaultLLMRetryBase
	}
	delay := base << attempt
	if delay > maxDelay {
		delay = maxDelay
	}
	return delay
}

func isRetryableLLMError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	// The message of an in-band error can itself describe a transport
	// failure. Never replay a delivered delta, whatever the message says.
	var sse *streamServerError
	if errors.As(err, &sse) && sse.emitted {
		return false
	}
	// Retrying a context refusal requires a smaller request, even when
	// the provider wraps it in an otherwise retryable status.
	if IsContextOverflow(err) {
		return false
	}
	// Ahead of the deadline gate: a dial that ran out of time matches
	// context.DeadlineExceeded just like the caller's own timer does, and
	// the caller's timer is already ruled out by the ctx.Err() check in
	// callWithRetry before this classification runs.
	if isDialFailure(err) {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var reset *QuotaResetError
	if errors.As(err, &reset) {
		// The pause behind it is beyond the budget by definition.
		return false
	}
	var trunc *streamTruncatedError
	if errors.As(err, &trunc) {
		// A truncated stream is a transient transport failure worth the
		// configured retries, but only while nothing reached the caller:
		// replaying after emitted deltas would show the same text twice.
		return !trunc.emitted
	}
	var und *streamUndecodableError
	if errors.As(err, &und) {
		// A frame that is not JSON is a corrupt stream, not a cut: final
		// before and after output, whatever status or transport phrase the
		// frame's text happens to hold. This branch sits after the truncation
		// branch on purpose. A frame cut inside its JSON is a truncation that
		// wraps this error as its cause, and that one is retried while
		// nothing reached the caller.
		return false
	}
	var transport *streamTransportError
	if errors.As(err, &transport) && transport.emitted {
		// Same emitted contract for transport failures mid-stream; a fresh
		// one falls through to normal classification of its cause.
		return false
	}
	var stalled *streamStalledError
	if errors.As(err, &stalled) {
		// A stall before any delta reached the caller (after one, the wrapper
		// above already refused): the server took the request and never
		// answered it, the same wager as a connection cut before output.
		// Upstream 1.1.47's rule; the fork's guard sits outside this wrapper
		// (stream_idle_guard.go), so it only fires for a stall another layer
		// reports.
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	switch httpStatusFromError(err) {
	case 429, 408, 500, 502, 503, 504:
		return true
	}
	return isTransientTransportError(err)
}

// isTransientTransportError reports network-level failures that carry no
// HTTP status yet are worth repeating: the connection died, not the request.
// The substring needles cover error types the standard library keeps
// internal (http2 bundle errors) or stringified along the way.
func isTransientTransportError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	if errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ECONNABORTED) || isWinsockConnectionDrop(err) {
		return true
	}
	// Winsock reports the same failures under its own numbers, which the
	// portable constants above do not match on Windows: a reset arrives as
	// "wsarecv: An existing connection was forcibly closed by the remote host".
	// An abort (10053) is how Windows reports a connection its own network
	// stack dropped - a VPN or a proxy going away - the connection, not the
	// request, died.
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case wsaeconnreset, wsaeconnaborted, wsaeconnrefused:
			return true
		}
	}
	s := err.Error()
	for _, needle := range []string{
		// An RST_STREAM from the peer (INTERNAL_ERROR, REFUSED_STREAM, ...):
		// net/http prints it as "stream error: stream ID N; CODE; received
		// from peer", with no "http2:" prefix (upstream 1.1.47). The
		// connection lives on; the one request on that stream died.
		"stream error: stream ID",
		"http2: server sent GOAWAY",
		// The HTTP/2 health check (proxy_http_client.go) closed a connection that
		// stopped answering: the request died with it, a new connection will not.
		"http2: client connection lost",
		"connection reset by peer",
		// The same deaths as the Unix and Windows systems word them once an
		// error has been flattened to its text: ECONNABORTED, then Winsock's
		// WSAECONNRESET and WSAECONNABORTED (see isWinsockConnectionDrop).
		"software caused connection abort",
		"forcibly closed by the remote host",
		"aborted by the software in your host machine",
		"unexpected EOF",
		// The connection opened but the server never finished the handshake,
		// so the request itself was never sent.
		"net/http: TLS handshake timeout",
	} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

// Winsock's codes for an established connection that died under the request:
// WSAECONNABORTED when the local stack gave up on it, WSAECONNRESET when the
// remote host forcibly closed it. Go's net package returns them on Windows as
// a bare syscall.Errno, which matches neither syscall.ECONNRESET (on Windows
// an invented value of Go's own) nor the "connection reset by peer" text, and
// only the windows build of syscall names them; the values are spelled out
// so every build classifies them, and no Unix errno comes near them.
const (
	wsaeConnAborted syscall.Errno = 10053
	wsaeConnReset   syscall.Errno = 10054
)

// isWinsockConnectionDrop reports a Windows socket error that means the
// connection died, not the request (issue #389).
func isWinsockConnectionDrop(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && (errno == wsaeConnReset || errno == wsaeConnAborted)
}

// isDialFailure reports a connection that was never established: a dial
// that timed out or found no route, or a name lookup that failed for the
// moment. The request did not leave the client, so repeating it cannot
// duplicate work. A name that does not resolve at all is configuration, not
// a network hiccup. Callers rule out a canceled context first.
func isDialFailure(err error) bool {
	var op *net.OpError
	if !errors.As(err, &op) || op.Op != "dial" {
		return false
	}
	var dns *net.DNSError
	if errors.As(err, &dns) && dns.IsNotFound {
		return false
	}
	return true
}

func httpStatusFromError(err error) int {
	if err == nil {
		return 0
	}
	var oai *openai.Error
	if errors.As(err, &oai) && oai.StatusCode > 0 {
		return oai.StatusCode
	}
	var sse *streamServerError
	if errors.As(err, &sse) {
		// The typed streamed error is authoritative: no fallthrough to the
		// substring matcher below, whose needles could occur inside the
		// server-provided message text. After chunks already reached the
		// caller the error must not classify as retryable at all: replaying
		// the request would emit the same deltas a second time.
		if sse.emitted {
			return 0
		}
		return sse.code
	}
	// Typed like streamServerError above: a truncation's cause and an
	// undecodable frame carry server bytes (the OpenAI reader's frame
	// snippet), which must not be read as a status. Neither has one.
	var trunc *streamTruncatedError
	if errors.As(err, &trunc) {
		return 0
	}
	var und *streamUndecodableError
	if errors.As(err, &und) {
		return 0
	}
	var ant *anthropic.Error
	if errors.As(err, &ant) && ant.StatusCode > 0 {
		return ant.StatusCode
	}
	var dev *devinAPIError
	if errors.As(err, &dev) {
		// Authoritative like the typed stream error above: the server's
		// message may hold digits of its own (a trace ID).
		return dev.status
	}
	s := err.Error()
	if code := outageStatusFromText(s); code != 0 {
		return code
	}
	// The fallback also sees counts in the middle of a message. Remove
	// complete counts before looking for a status anywhere in the text.
	s = tokenCountInError.ReplaceAllString(s, "")
	for _, code := range []int{429, 408, 500, 502, 503, 504} {
		needle := strconv.Itoa(code)
		if strings.Contains(s, needle+" ") || strings.Contains(s, `"code":"`+needle+`"`) {
			return code
		}
	}
	return 0
}

const tokenCountSuffix = `\s+(?:(?:input|output|prompt|completion)\s+)?tokens?\b`

var (
	tokenCountInError   = regexp.MustCompile(`(?i)\b\d+` + tokenCountSuffix)
	labeledOutageStatus = regexp.MustCompile(`(?i)\b(?:http(?:/\d+(?:\.\d+)?)?|status(?: code)?)(?:\s*[:=]\s*|\s+)(408|429|5\d\d)\b`)
	leadingOutageStatus = regexp.MustCompile(`(?i)(?:^|\b(?:codex|openai|anthropic) (?:stream|complete):)\s*(408|429|5\d\d)\b(` + tokenCountSuffix + `)?`)
)

// A flattened error can start with a bare status, including just after
// the provider prefix. Keep "503 input tokens" a count in that position.
func outageStatusFromText(text string) int {
	match := labeledOutageStatus.FindStringSubmatch(text)
	if match == nil {
		match = leadingOutageStatus.FindStringSubmatch(text)
		if match == nil || match[2] != "" {
			return 0
		}
	}
	code, _ := strconv.Atoi(match[1])
	return code
}

// HTTPStatus returns the HTTP status behind a provider error, or 0 when the error is not an
// HTTP failure. Lets a caller that does not retry (inline completion) still tell a rate limit
// from a broken model.
func HTTPStatus(err error) int { return httpStatusFromError(err) }

// IsRetryableProviderError reports whether err describes a failing endpoint rather than a
// rejected request: the same classification the retry layer uses, exposed so the agent loop
// can apply its own much longer schedule to the same failures. The seconds-scale retries in
// this file absorb a hiccup; a saturated gateway is out for minutes.
func IsRetryableProviderError(err error) bool { return isRetryableLLMError(err) }

// RetryDelayHint returns the pause a rate-limiting server asked for - a Retry-After header or a
// "retry in Ns" body - when the error carries one.
func RetryDelayHint(err error) (time.Duration, bool) { return serverRetryDelay(err) }

// WithAgentResilience copies agent LLM pacing settings into ProviderInput.
// retryMax is the config-resolved value; an explicit 0 disables retries.
func WithAgentResilience(in ProviderInput, retryMax, retryBaseMS, minIntervalMS int) ProviderInput {
	ro := ResilientOptionsFromAgent(retryMax, retryBaseMS, minIntervalMS)
	in.RetryMax = ro.RetryMax
	in.RetryDisabled = ro.RetryDisabled
	in.RetryBase = ro.RetryBase
	in.RetryMaxDelay = ro.RetryMaxDelay
	in.MinInterval = ro.MinInterval
	return in
}

func applyResilientWrap(p Provider, in ProviderInput) Provider {
	return wrapResilient(p, ResilientOptions{
		Name:           in.Name,
		Model:          in.Model,
		RetryMax:       in.RetryMax,
		RetryDisabled:  in.RetryDisabled,
		RetryBase:      in.RetryBase,
		RetryMaxDelay:  in.RetryMaxDelay,
		MinInterval:    in.MinInterval,
		CallBudget:     in.CallBudget,
		RetryBudget:    in.RetryBudget,
		RetryBudgetSet: in.RetryBudgetSet,
		Ledger:         in.LimitLedger,
	}.withDefaults())
}
