package llm

// Recognising a request the provider refused because it does not fit the
// model's context window.
//
// A provider has no error code for this that all of them share. OpenAI names
// it (context_length_exceeded); Anthropic, vLLM, llama.cpp, Gemini and a long
// tail of local backends and gateways describe it in words, in a 400, a 404, a
// 413 or a 422, and one llama.cpp build reports it as a frame inside an
// otherwise healthy stream. The classifier reads the typed code first, then
// the words, and only for the statuses a refusal of this kind arrives in: a
// limit (429) or an outage (5xx) that happens to say "too many tokens" is the
// wrapper's to retry, not a request to shrink.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/openai/openai-go"
	"github.com/tidwall/gjson"
)

// contextOverflowCode is the machine-readable code OpenAI (and Azure, and the
// gateways that copy its error object) sets on the refusal.
const contextOverflowCode = "context_length_exceeded"

// contextOverflowNeedles are the phrases, lower-cased, that mean "the prompt
// does not fit the window" in the answer of a refused request. They are phrases
// of the refusal itself and none is a bare "context" or "tokens": a 400 about a
// tool schema, a max_tokens above the model's output cap, a string or an array
// over its limit says a lot about tokens and is not this.
var contextOverflowNeedles = []string{
	contextOverflowCode,
	// LiteLLM's name for it, in front of whatever the upstream said.
	"contextwindowexceeded",
	"maximum context length exceeded",
	"maximum context length is exceeded",
	"exceeds the maximum context length",
	// OpenAI's newer wording: "Your input exceeds the context window of this
	// model", and the other tenses of it.
	"exceeds the context window",
	"exceeded the context window",
	"context window exceed",
	// llama.cpp: "the request exceeds the available context size", and the
	// type its newer builds put on the same answer.
	"exceeds the available context size",
	"exceed_context_size_error",
	// vLLM: "The decoder prompt (length N) is longer than the maximum model
	// length of M", and the same refusal in other servers.
	"longer than the maximum model length",
	"is longer than the model's context length",
	// Anthropic, llama.cpp, Vertex: "prompt is too long: N tokens > M maximum".
	"prompt is too long",
	// Anthropic, for the input and max_tokens together: "input length and
	// `max_tokens` exceed context limit: N + M > L".
	"exceed context limit",
	// Bedrock: "Input is too long for requested model."
	"input is too long for requested model",
	"maximum prompt length exceeded",
	"exceeds the maximum prompt length",
	// Moonshot: "Your request exceeded model token limit: N".
	"exceeded model token limit",
	// A gateway in front of a local model: "Request too long: N input tokens
	// over the limit of M".
	"input tokens over the limit",
	// LM Studio: "... the model is loaded with context length of only N
	// tokens, which is not enough. Try to load the model with a larger context
	// length, or provide a shorter input".
	"load the model with a larger context length",
	"context limit exceeded",
}

// A flattened error can include the model's limit while reporting an outage.
// Match status phrases at a word boundary so "4500 tokens" stays a count.
var modelUnavailable = regexp.MustCompile(`\b(?:429 too many requests|5\d\d (?:internal server error|bad gateway|service unavailable|gateway timeout)|failed to load (?:the )?model|model (?:is )?unavailable)\b`)

// A configuration error can also name a limit ("context limit is not
// configured"). Require a number when the message only states the limit.
var contextLengthRefusal = regexp.MustCompile(`\b(?:(?:maximum (?:context|prompt) length|context limit) is \d+|too large for model with \d+ maximum context length)\b`)

// Gemini names the input token count. The same wording about max_tokens
// describes an output cap, which shortening the prompt cannot fix.
var inputTokenRefusal = regexp.MustCompile(`\b(?:input(?: token count| length)?|prompt(?: token count)?|request)(?: \(\d+\))? exceeds the maximum number of tokens allowed\b`)

// "Too many tokens" can describe a cap on the completion alone. Explicit
// evidence that the combined request exceeded the window takes precedence.
var outputTokenCap = regexp.MustCompile(`\b(?:max_(?:completion_|output_)?tokens|(?:for|in) (?:the )?(?:completion|output|response)|(?:completion|output) tokens?)\b`)

// A numeric window size next to an output cap is ambiguous. These counts
// show that the provider measured the prompt or the combined request too.
var inputCount = regexp.MustCompile(`\b(?:prompt=\d+|\d+ (?:input tokens|in (?:the )?messages|of text input)|messages resulted in \d+ tokens)\b`)

var outputExceedsWindow = regexp.MustCompile(`\bmax_(?:completion_|output_)?tokens\b[^a-z]*exceeds (?:the )?(?:maximum context length|context window)\b`)
var combinedBudget = regexp.MustCompile(`\b(?:input|prompt)(?: tokens| length)?\s*(?:and|\+)\s*[^a-z]?max_(?:completion_|output_)?tokens\b`)

// A quota can also arrive as HTTP 413, even when the prompt fits the model.
var tokenRateLimit = regexp.MustCompile(`\b(?:rate[ _-]limit|tpm\b|tokens (?:per |in (?:the )?(?:last |past )?)(?:\d+ )?(?:sec|min|hour|day))`)

// IsContextOverflow reports whether err is a provider's refusal of a request
// that does not fit the model's context window - the prompt, or the prompt and
// the completion it asked room for, is larger than the window. Such a request
// fails the same way every time it is sent as it is, so the resilient wrapper
// does not retry it; what helps is sending less.
//
// An error without a status (an in-stream frame, a Codex failure event, a
// provider that flattens its answer to text) is judged by its words alone; one
// with a status only when that is 400, 404, 413 or 422, and a typed
// context_length_exceeded code is enough in any status. A phrase that also
// words a rate limit counts only next to a status. A
// cancellation or a deadline is never one, whatever it wraps.
func IsContextOverflow(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	// A broken SSE frame quotes model output in its diagnostic. Those bytes
	// cannot establish that the provider refused the request.
	var undecodable *streamUndecodableError
	if IsStreamTruncated(err) || errors.As(err, &undecodable) {
		return false
	}
	var oai *openai.Error
	if errors.As(err, &oai) && oai.Code == contextOverflowCode {
		return true
	}
	var sse *streamServerError
	if errors.As(err, &sse) && sse.providerCode == contextOverflowCode {
		return true
	}
	status := UpstreamStatus(err)
	switch status {
	case 0, 400, 404, 413, 422:
	default:
		return false
	}
	text := strings.ToLower(overflowText(err))
	if status == 0 && outageStatusFromText(text) != 0 {
		return false
	}
	if modelUnavailable.MatchString(text) || tokenRateLimit.MatchString(text) {
		return false
	}
	if inputTokenRefusal.MatchString(text) {
		return true
	}
	// A provider may quote the context window while rejecting the output
	// budget alone. Shortening history cannot make that budget valid.
	if outputExceedsWindow.MatchString(text) && !combinedBudget.MatchString(text) {
		return false
	}
	for _, needle := range contextOverflowNeedles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	outputCap := outputTokenCap.MatchString(text) || (sse != nil && outputTokenCap.MatchString(sse.param)) ||
		(oai != nil && outputTokenCap.MatchString(oai.Param))
	if contextLengthRefusal.MatchString(text) {
		return !outputCap || inputCount.MatchString(text) || combinedBudget.MatchString(text) || overflowSumPattern.MatchString(text)
	}
	// Cohere and similar providers may only say "too many tokens".
	return status != 0 && strings.Contains(text, "too many tokens") && !outputCap
}

// overflowText is what the provider said, for the classifier to read.
func overflowText(err error) string {
	var detailed *codexDetailError
	if errors.As(err, &detailed) {
		// The Codex backend answers {"detail": ...}, which the client drops;
		// codexRequestError has read the body for it already.
		return detailed.detail + "\n" + clientText(err)
	}
	return clientText(err)
}

// clientText is the body of the answer a typed client error stands for. The
// OpenAI client keeps only the body's "error" field, so a flat body (vLLM's
// {"object":"error","message":...}, Cohere's, Mistral's) and a plain-text one
// leave the typed error empty; then the response the client attached is read,
// and where there is none the error's own text is the last resort. The label
// a caller wrapped the error in and the address of the request are no part of
// the answer, which is why a typed error is not read through Error() while it
// has a body.
func clientText(err error) string {
	var oai *openai.Error
	var ant *anthropic.Error
	var resp *http.Response
	switch {
	case errors.As(err, &oai):
		if raw := oai.RawJSON(); raw != "" {
			return raw
		}
		if oai.Message != "" {
			return oai.Message
		}
		resp = oai.Response
	case errors.As(err, &ant):
		if raw := ant.RawJSON(); raw != "" {
			return raw
		}
		resp = ant.Response
	}
	if body := keptBody(resp); body != "" {
		return body
	}
	return errorText(err)
}

// errorText is err.Error() for an error built without the parts its message
// reads (a client error with no request), which would otherwise panic.
func errorText(err error) (text string) {
	defer func() {
		if recover() != nil {
			text = ""
		}
	}()
	return err.Error()
}

// keptBodyLimit is how much of a failed response the classifier reads.
const keptBodyLimit = 64 << 10

// keptBodyMu serializes the read-and-put-back of keptBody, so two
// classifications of the same error cannot each take half of the body.
var keptBodyMu sync.Mutex

// keptBody is the head of a failed response's body, as far as keptBodyLimit.
// The clients put the body back in the response after reading it for their
// error ("so that debugging utilities can conveniently dump the response"),
// and it is put back here too: the next classification reads the same bytes,
// and whoever dumps the response reads all of them, a body past the limit
// included.
func keptBody(resp *http.Response) string {
	if resp == nil {
		return ""
	}
	// Before the first look at resp.Body: another classification may be
	// replacing it.
	keptBodyMu.Lock()
	defer keptBodyMu.Unlock()
	if resp.Body == nil || resp.Body == http.NoBody {
		return ""
	}
	head, err := io.ReadAll(io.LimitReader(resp.Body, keptBodyLimit))
	if err == nil && len(head) < keptBodyLimit {
		// All of it: an in-memory copy takes the place of the reader.
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(head))
	} else {
		resp.Body = replayedBody{Reader: io.MultiReader(bytes.NewReader(head), resp.Body), Closer: resp.Body}
	}
	return string(head)
}

// replayedBody reads a head already taken from a body, then the rest of it.
type replayedBody struct {
	io.Reader
	io.Closer
}

// OverflowDetail is what a refusal says about the sizes involved, in the
// provider's own tokens. A field is zero when the refusal does not give it.
type OverflowDetail struct {
	// Prompt is the size the provider counted for the request. Where the
	// provider counts the room asked for the completion in the same figure
	// (a request of N tokens against a window of M), it is that figure.
	Prompt int
	// Limit is the largest request the provider accepts.
	Limit int
}

var (
	// The limit, in the wording of each provider. The first group of a pattern
	// is the number.
	overflowLimitPatterns = mustCompileAll(
		`maximum context length is (\d+)`,
		`(\d+) maximum context length`,
		`context window of (\d+)`,
		`context limit is (\d+)`,
		`"n_ctx":\s*(\d+)`,
		`tokens > (\d+) maximum`,
		`over the limit of (\d+)`,
		`maximum prompt length is (\d+)`,
		`maximum number of tokens allowed \((\d+)\)`,
		`context length of only (\d+)`,
		`exceeded model token limit: (\d+)`,
		`exceeds the limit of (\d+)`,
	)
	// The size of the request, likewise.
	overflowPromptPatterns = mustCompileAll(
		`prompt=(\d+)`,
		`prompt contains (\d+) tokens`,
		`input length (\d+) exceeds`,
		`resulted in (\d+) tokens`,
		`you requested (?:about )?(\d+) tokens`,
		`your request has (\d+) input tokens`,
		`prompt is too long: (\d+) tokens`,
		`"n_prompt_tokens":\s*(\d+)`,
		`(\d+) input tokens over the limit`,
		`request contains (\d+) tokens`,
		`input token count \((\d+)\)`,
	)
	// Anthropic's refusal of an input that fits with no room left for the
	// completion: "N + M > L", the input, the max_tokens it asked, the window.
	overflowSumPattern = regexp.MustCompile(`(\d+) \+ (\d+) > (\d+)`)
)

func mustCompileAll(patterns ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		out[i] = regexp.MustCompile(p)
	}
	return out
}

// OverflowDetailOf reads the sizes out of a refusal IsContextOverflow
// recognises: how large the provider found the request and how large it may
// be. It is the zero value for any other error and for a refusal that gives no
// numbers; the first gives the agent nothing to say about sizes, the second
// leaves it with its own estimate.
func OverflowDetailOf(err error) OverflowDetail {
	if !IsContextOverflow(err) {
		return OverflowDetail{}
	}
	text := overflowText(err)
	// A JSON encoder can escape the comparison sign in "N + M > L".
	// Read the decoded message alongside the original numeric fields.
	if strings.Contains(text, `\`) {
		for _, field := range []string{"error.message", "message"} {
			if msg := gjson.Get(text, field); msg.Type == gjson.String {
				text = msg.Str + "\n" + text
				break
			}
		}
	}
	text = strings.ToLower(text)
	var d OverflowDetail
	if m := overflowSumPattern.FindStringSubmatch(text); m != nil {
		input, asked, limit := atoiOrZero(m[1]), atoiOrZero(m[2]), atoiOrZero(m[3])
		if input > 0 && asked > 0 && limit > 0 {
			d.Prompt, d.Limit = input+asked, limit
		}
	}
	if d.Limit == 0 {
		d.Limit = firstNumber(overflowLimitPatterns, text)
	}
	if d.Prompt == 0 {
		d.Prompt = firstNumber(overflowPromptPatterns, text)
	}
	return d
}

// firstNumber is the number captured by the first pattern that matches text.
func firstNumber(patterns []*regexp.Regexp, text string) int {
	for _, re := range patterns {
		if m := re.FindStringSubmatch(text); m != nil {
			if n := atoiOrZero(m[1]); n > 0 {
				return n
			}
		}
	}
	return 0
}

// maxOverflowFigure is the largest size a refusal is believed to report. No
// window is near a billion tokens, and a figure past it is a refusal's noise
// that arithmetic on sizes must not meet.
const maxOverflowFigure = 1_000_000_000

func atoiOrZero(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > maxOverflowFigure {
		return 0
	}
	return n
}
