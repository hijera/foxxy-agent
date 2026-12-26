// Package llm provides an abstraction over LLM providers.
package llm

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Role is the role of a conversation message.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// ImagePart is an image or file included in a multimodal user message.
type ImagePart struct {
	// DataURL is a data URI ("data:<mime>;base64,<bytes>") or an HTTPS image URL.
	DataURL string `json:"data_url"`
	// Name is the original file name (informational; not sent to the provider).
	Name string `json:"name,omitempty"`
	// FilePath is the absolute path where this file was saved on disk (session assets/).
	// When set the agent informs the model of this location so it can reference the file
	// directly without re-reading the base64 payload.
	FilePath string `json:"file_path,omitempty"`
	// ThumbnailPath is the absolute path of the persisted, bounded PNG preview
	// used by transcript clients. Providers never receive this file directly.
	ThumbnailPath string `json:"thumbnail_path,omitempty"`
	// MIMEType and Size describe the picture a part carries. A picture a tool
	// call showed the model is kept as its file (FilePath) with no DataURL,
	// and the agent builds the data URL from that file when a request goes
	// out, so the history holds no second, base64 copy of it.
	MIMEType string `json:"mime_type,omitempty"`
	Size     int    `json:"size,omitempty"`
}

// MessageSegment is one run of an assistant message's streamed text: what the
// model produced on one channel consecutively, before the stream switched.
type MessageSegment struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// Segment kinds of MessageSegment.Kind.
const (
	SegmentKindReasoning = "reasoning"
	SegmentKindContent   = "content"
)

// Message is a single turn in a conversation.
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
	// ImageParts, when non-empty, make this a multimodal user message. Only
	// supported for RoleUser; ignored on other roles and by providers that do
	// not support vision.
	ImageParts []ImagePart `json:"image_parts,omitempty"`
	// Artifacts are downloadable session-owned files published by a completed
	// share_file call. They are metadata only and never provider prompt content.
	Artifacts []Artifact `json:"artifacts,omitempty"`
	// BrowserScreenshot marks a synthetic live message for screenshot budgeting.
	BrowserScreenshot bool   `json:"-"`
	Reasoning         string `json:"reasoning,omitempty"`
	// ReasoningSignature is the provider signature for the reasoning block (Anthropic extended
	// thinking). It is replayed unmodified with the exact Reasoning text on later requests when
	// thinking is enabled and the turn has tool calls; otherwise the Anthropic API rejects it.
	ReasoningSignature string `json:"reasoning_signature,omitempty"`
	// ReasoningDurationMs wall clock between first streamed reasoning delta and UI-equivalent finish
	// (first non-whitespace text delta or first tool-call chunk); omitted when unset or zero.
	ReasoningDurationMs int64 `json:"reasoning_duration_ms,omitempty"`
	// Segments are the reasoning and content runs of an assistant message in
	// the order the stream produced them; concatenating the runs of one kind
	// reproduces Reasoning / Content. Stored only when that order is not one
	// of the trivial ones the flat fields already reconstruct - nothing, one
	// run, reasoning then content - so an ordinary message stays a flat pair.
	Segments []MessageSegment `json:"segments,omitempty"`
	// ReasoningTokens is what the reasoning of this step cost, as the provider
	// reported it (OpenAI-compatible usage.completion_tokens_details.reasoning_tokens,
	// the Codex backend's output_tokens_details.reasoning_tokens). It is there when
	// the provider kept the reasoning text to itself too; zero when it reported
	// nothing, which Anthropic and Devin never break out of the output.
	ReasoningTokens int `json:"reasoning_tokens,omitempty"`
	// Truncated marks text the next assistant message continues after an
	// output limit, a stalled stream or a provider failure. Preserve whitespace
	// at the join and concatenate the messages without inserting a separator.
	Truncated  bool       `json:"truncated,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"` // for RoleTool messages
	// Rules, on a RoleTool message, are the project rules the call brought
	// into play for the first time, rendered as the model reads them after
	// Content. They are kept apart from the output, which every surface shows
	// and the result eviction replaces, and are joined to it only in what the
	// provider is sent; written once with the result, they replay byte for
	// byte on every later request.
	Rules string `json:"rules,omitempty"`
	// Model is the YAML models[].model selector used to generate this assistant message (HTTP/FoxxyCode), if set.
	Model string `json:"model,omitempty"`
	// CreatedAt is RFC3339 timestamp in UTC when the message was appended to history (UI and FoxxyCode REST).
	CreatedAt string `json:"created_at,omitempty"`
	// PlanDocument holds a persisted design plan snapshot for the bundled UI (excluded from LLM prompts).
	PlanDocument *PlanDocumentSnapshot `json:"plan_document,omitempty"`
	// Compacted is a legacy OpenCode transcript flag for a message superseded
	// by a summary. Keep decoding it so archived rows stay out of model requests.
	Compacted bool `json:"compacted,omitempty"`
	// CompactionSummary marks a generated summary of earlier conversation history.
	// The messages the summary rows cover stay in the persisted transcript for
	// UI replay but are excluded from LLM prompts (see session.MessagesForLLM).
	CompactionSummary bool `json:"compaction_summary,omitempty"`
	// CompactionBlock marks a summary row that continues the summaries before
	// it instead of replacing them: it covers only the messages between the
	// previous summary row and itself, and the model reads it after them (see
	// session.LLMWindow). A summary row without it starts the chain, which is
	// what every row written before the chain existed does.
	CompactionBlock bool `json:"compaction_block,omitempty"`
	// CompactionPromptBytes locates the end of the opening request in an
	// in-turn summary, even when that request quotes another summary.
	CompactionPromptBytes int `json:"compaction_prompt_bytes,omitempty"`
	// Queued marks a user message the operator wrote while a turn was running, which that
	// turn read later (the message queue). It is sent to the model like any user message; a
	// client re-attaching to the turn uses it to tell the prompt the turn started from apart
	// from the follow-ups the turn's own stream will replay.
	Queued bool `json:"queued,omitempty"`
	// BackgroundWake marks a user-role message no person typed: the one a
	// finished notify_on_finish task started a turn with (excluded from what
	// the provider is sent; the Content still is).
	BackgroundWake *BackgroundWake `json:"background_wake,omitempty"`
	// GoalTurn marks a user-role message no person typed: the one the session
	// supervisor opened a goal turn with - the kickoff of a new goal, a
	// continuation after a check found work left, a recovery after a stalled
	// or failed turn. Surfaces show a one-line row instead of the text, which
	// the model reads like any other user message.
	GoalTurn *GoalTurn `json:"goal_turn,omitempty"`
	// FollowUp marks a steer or Stop hook message added during a turn. It
	// belongs to that turn and does not open one of its own, so a compaction
	// never takes it for the prompt being answered (session.OpeningPromptIndex).
	// Persisted with the transcript, so the distinction survives a restart.
	FollowUp bool `json:"follow_up,omitempty"`
}

// FoldSplitAnswers rejoins assistant fragments for replay. Signed steps
// must stay intact until the destination provider is known.
func FoldSplitAnswers(msgs []Message) []Message {
	return foldSplitAnswers(msgs, true)
}

func foldSplitAnswers(msgs []Message, keepSigned bool) []Message {
	out := make([]Message, 0, len(msgs))
	for _, m := range msgs {
		if n := len(out); n > 0 && foldsInto(out[n-1], m, keepSigned) {
			out[n-1] = joinAnswers(out[n-1], m)
			continue
		}
		out = append(out, m)
	}
	return out
}

func foldsInto(prev, next Message, keepSigned bool) bool {
	return prev.Role == RoleAssistant && next.Role == RoleAssistant &&
		len(prev.ToolCalls) == 0 &&
		(!keepSigned || (prev.ReasoningSignature == "" && next.ReasoningSignature == "")) &&
		prev.PlanDocument == nil && next.PlanDocument == nil &&
		len(prev.ImageParts) == 0 && len(next.ImageParts) == 0
}

func joinAnswers(prev, next Message) Message {
	joined := next
	switch {
	case prev.Truncated:
		joined.Content = prev.Content + next.Content
	case strings.TrimSpace(next.Content) == "":
		joined.Content = prev.Content
	case strings.TrimSpace(prev.Content) == "":
		joined.Content = next.Content
	default:
		joined.Content = prev.Content + "\n\n" + next.Content
	}
	return joined
}

type Artifact struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	SHA256             string `json:"sha256"`
	Size               int64  `json:"size"`
	SourcePath         string `json:"source_path,omitempty"`
	SourceRelativePath string `json:"source_relative_path,omitempty"`
}

// PlanDocumentSnapshot is a persisted design plan row in the session transcript.
type PlanDocumentSnapshot struct {
	Slug      string `json:"slug"`
	Name      string `json:"name,omitempty"`
	Overview  string `json:"overview,omitempty"`
	Content   string `json:"content"`
	Body      string `json:"body,omitempty"`
	Path      string `json:"path,omitempty"`
	Discarded bool   `json:"discarded,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// ToolCall represents a tool invocation requested by the LLM.
type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	InputJSON string `json:"input"` // raw JSON arguments
}

// WholeToolCalls keeps the calls whose arguments arrived as a complete JSON
// value. fork(cut-keeps-complete-calls): a stream cut mid-answer may still have
// delivered whole calls - those are the step the model finished asking for and
// they run next to the error, while a call whose JSON was cut mid-write must
// never run: replaying an invalid call is worse than losing it. Empty
// arguments cannot be told from arguments that never started, so the call is
// dropped; a model that means "no arguments" sends {}.
func WholeToolCalls(in []ToolCall) []ToolCall {
	var out []ToolCall
	for _, tc := range in {
		if strings.TrimSpace(tc.ID) == "" || strings.TrimSpace(tc.Name) == "" {
			continue
		}
		if !json.Valid([]byte(tc.InputJSON)) {
			continue
		}
		out = append(out, tc)
	}
	return out
}

// ToolDefinition describes a tool available to the LLM.
type ToolDefinition struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema interface{} `json:"input_schema"` // JSON Schema object
}

// Response is the LLM's reply to a completion request.
type Response struct {
	Content   string
	ToolCalls []ToolCall
	// Reasoning is the exact (unmodified) reasoning text, when the provider returns one.
	Reasoning string
	// ReasoningSignature pairs with Reasoning for providers that sign reasoning blocks (Anthropic).
	ReasoningSignature string
	// StopReason explains why generation stopped.
	// "end_turn" | "tool_use" | "max_tokens"
	StopReason string
	// InputTokens and OutputTokens are for usage tracking. InputTokens is the
	// whole prompt, like OpenAI prompt_tokens: a provider that reports cache
	// reads and cache writes apart from the rest (Anthropic, Devin) adds them in.
	InputTokens  int
	OutputTokens int
	// CachedInputTokens is the part of InputTokens the provider served from its
	// prompt cache instead of processing again (OpenAI
	// usage.prompt_tokens_details.cached_tokens, Anthropic
	// cache_read_input_tokens). Zero when the provider reports nothing, which
	// is not the same as a miss - most OpenAI-compatible servers omit it.
	CachedInputTokens int
	// ReasoningTokens is the part of OutputTokens the model spent reasoning, when
	// the provider breaks it out (see Message.ReasoningTokens); zero otherwise.
	ReasoningTokens int
}

// StreamChunk is a single chunk streamed from the LLM.
type StreamChunk struct {
	TextDelta      string
	ReasoningDelta string
	ToolCall       *ToolCall
	// ToolCallNamed carries a call the model has only begun to write: the name
	// is known, the arguments are still streaming. It exists so a surface can
	// say what is happening while that takes seconds, and it is never the call
	// itself - anything that executes a call, forwards it to a client or
	// persists it waits for ToolCall.
	// ToolCallDelta carries only an argument fragment, never an executable call.
	ToolCallDelta *ToolCall
	ToolCallNamed *ToolCall
	// Attempt is the 1-based request attempt that produced this chunk, assigned
	// by the resilience wrapper. Consumers accumulating argument previews reset
	// them when it changes; zero means the provider was not wrapped.
	Attempt      int
	StopReason   string
	InputTokens  int
	OutputTokens int
	// Progress marks a frame that advanced generation without delivering anything
	// to the caller: a tool call's argument fragment, a thinking-block signature,
	// a usage-only frame. It exists so a mid-stream stall watchdog can tell "the
	// model is still writing" from "the connection is open and dead", and it
	// carries no content by construction. Consumers that switch on the content
	// fields ignore it for free.
	Progress bool
}

// Provider is the interface all LLM backends must implement.
type Provider interface {
	// Complete sends a non-streaming completion request.
	Complete(ctx context.Context, messages []Message, tools []ToolDefinition) (*Response, error)

	// Stream sends a streaming completion request, calling onChunk for each chunk.
	Stream(ctx context.Context, messages []Message, tools []ToolDefinition, onChunk func(StreamChunk)) (*Response, error)
}

// ProviderInput selects an LLM backend and connection parameters.
type ProviderInput struct {
	// Name is the providers[].name entry this input came from. It is
	// diagnostic only: every error the provider returns is prefixed with it
	// and the address it reached, so a user running several providers can
	// tell which entry of their config failed. Empty leaves errors bare.
	Name      string
	Type      string
	Model     string
	APIKey    string
	BaseURL   string
	UserAgent string
	ProxyURL  string
	// AuthPath is the FoxxyCode-managed OAuth credential file for providers that use
	// browser sign-in instead of an API key.
	AuthPath string
	// NoCLILogin keeps a codex or devin row with no credential at AuthPath off
	// the machine-wide CLI login of its type (the Codex CLI's auth.json, the
	// Devin CLI's credentials): that login is one account and serves one row,
	// config.Config.CLILoginRow. The zero value lets the row use it.
	NoCLILogin  bool
	MaxTokens   int
	Temperature float64
	// TemperatureSet marks Temperature as asked for on the request rather than
	// read from the model's configuration, where zero means "not configured":
	// a set temperature is sent as is, zero included, and next to a reasoning
	// level too, where a configured one is left out.
	TemperatureSet bool
	// ReasoningEffort is the reasoning level name, "off" to disable thinking where
	// the model supports it, or empty to keep the backend default.
	// OpenAI maps it to reasoning_effort; Anthropic maps it to an extended-thinking
	// token budget, or to output_config.effort for adaptive-thinking models.
	ReasoningEffort string
	// SupportedParameters is what the provider's model listing says the model
	// takes (supported_parameters, which OpenRouter-style aggregators publish),
	// nil when nothing is known. An OpenAI-compatible request reads it to send
	// the reasoning level the way the model takes it: the unified reasoning
	// object where reasoning_effort is not listed, and the Qwen3 chat-template
	// switch only where it is listed or nothing is known.
	SupportedParameters []string
	// RetryMax is the number of retries after the first failed attempt (default 3).
	RetryMax int
	// RetryDisabled turns retries off entirely (config llm_retry_max: 0). A zero
	// RetryMax alone still falls back to the default.
	RetryDisabled bool
	// RetryBase is the initial backoff between retries (default 1s).
	RetryBase time.Duration
	// RetryMaxDelay caps retry backoff (default 60s).
	RetryMaxDelay time.Duration
	// CallBudget bounds one call's time, sleeps on a limit included, to
	// what the caller's own timer allows (the agent's first-token timer);
	// zero means no such bound (see ResilientOptions.CallBudget).
	CallBudget time.Duration
	// RetryBudget caps the total the caller's unit of work spends on limits,
	// the LimitLedger's total plus this call; a longer pause fails fast as
	// a QuotaResetError. It counts only with RetryBudgetSet: unset means
	// the RetryMaxDelay ladder alone, set to zero means no sleep on a limit
	// at all (see ResilientOptions.RetryBudget).
	RetryBudget    time.Duration
	RetryBudgetSet bool
	// LimitLedger, when set, is charged with every sleep the wrapper takes
	// after a 429 and its total counts against RetryBudget, so the budget
	// spans the caller's unit of work (see ResilientOptions.Ledger).
	LimitLedger LimitLedger
	// MinInterval enforces a minimum gap between consecutive LLM calls (default 0).
	MinInterval time.Duration
	// DisableStream turns off the streaming transport (models[].stream: false):
	// Stream then issues one blocking request and replays the finished response.
	DisableStream bool
	// Timeout, when positive, bounds the entire HTTP request including the
	// streamed body read (providers[].timeout_ms). Zero means no client
	// timeout; the turn context stays the only bound.
	Timeout time.Duration
	// StreamIdleTimeout, when positive, is how long a streamed response may
	// deliver nothing after its first chunk before the stream is cut as
	// stalled (agent.llm_stream_idle_timeout_ms): the call then fails with an
	// error IsStreamStalled recognises, next to whatever was delivered. Zero
	// means no such guard. A blocking answer (stream: false) arrives in one
	// piece and is never guarded.
	StreamIdleTimeout time.Duration
	// Stop lists sequences at which generation halts; the matched sequence is
	// not part of the returned text. Inline completion uses it to stop at the
	// line the caret's suffix already holds instead of spending the token budget
	// re-typing it.
	Stop []string
	// Deterministic sends temperature 0 explicitly. A zero Temperature alone is
	// treated as "unset" and leaves the provider's own default in force, which
	// for most servers is well above 0.
	Deterministic bool
	// NoThinking pins reasoning off for models whose thinking is a serving-side
	// default rather than an effort tier (Qwen3: chat_template_kwargs.enable_thinking).
	// Without it a small max_tokens budget can be spent entirely inside the
	// thinking block, leaving an empty answer.
	NoThinking bool
}

// neuralDeepBaseURL is the default NeuralDeep deployment; neuralDeepEndpoints
// holds the full allowlist a provider may select from.
const neuralDeepBaseURL = "https://api.neuraldeep.ru/v1"

// providerBaseURL resolves the base URL a provider type actually talks to.
// neuraldeep may only pick one of its official deployments; every other type
// keeps the configured value (empty means the SDK default applies).
func providerBaseURL(providerType, configured string) string {
	if providerType == "neuraldeep" {
		// Pinned to the official deployments: api_base picks between them and
		// anything else falls back to the default, so a hub-issued key cannot
		// be aimed at an arbitrary host. FOXXYCODE_NEURALDEEP_BASE_URL still
		// redirects the process as a whole for tests and stands.
		return neuralDeepAPIBase(configured)
	}
	return strings.TrimSpace(configured)
}

// neuralDeepEffectiveKey resolves the request credential for a neuraldeep
// provider: an explicit api_key (or command/env, already merged into APIKey)
// wins; otherwise the key stored by `foxxycode providers login` is used.
func neuralDeepEffectiveKey(explicit, authPath string) string {
	if strings.TrimSpace(explicit) != "" {
		return explicit
	}
	key, err := LoadNeuralDeepKey(authPath)
	if err != nil {
		return ""
	}
	return key
}

// NewProvider creates the appropriate Provider from a model definition.
func NewProvider(p ProviderInput) (Provider, error) {
	// The shared transport for the proxy setting (transport.go), never the SDK
	// default client: the proxy is honoured either way, the environment's or the
	// system's when none is set.
	hc, err := providerHTTPClient(p.ProxyURL, p.Timeout)
	if err != nil {
		return nil, err
	}
	var inner Provider
	switch p.Type {
	case "openai":
		op := newOpenAIProvider(p.Model, p.APIKey, providerBaseURL(p.Type, p.BaseURL), hc, p.MaxTokens, p.Temperature, p.ReasoningEffort, p.UserAgent).withTuning(p)
		op.tempSet = p.TemperatureSet
		op.modelParams = p.SupportedParameters
		inner = op
	case "anthropic":
		ap := newAnthropicProvider(p.Model, p.APIKey, providerBaseURL(p.Type, p.BaseURL), hc, p.MaxTokens, p.Temperature, p.ReasoningEffort, p.UserAgent).withTuning(p)
		ap.tempSet = p.TemperatureSet
		inner = ap
	case "neuraldeep":
		op := newOpenAIProvider(p.Model, neuralDeepEffectiveKey(p.APIKey, p.AuthPath), providerBaseURL(p.Type, p.BaseURL), hc, p.MaxTokens, p.Temperature, p.ReasoningEffort, "").withTuning(p)
		op.tempSet = p.TemperatureSet
		op.modelParams = p.SupportedParameters
		inner = op
	case "codex":
		// Codex uses ChatGPT OAuth credentials. APIKey and the configured BaseURL are
		// intentionally ignored: OAuth tokens go to the official Codex backend unless
		// the process itself opts out through FOXXYCODE_CODEX_BASE_URL.
		inner = newCodexProvider(p.Model, p.AuthPath, !p.NoCLILogin, codexBaseURL(), hc, p.MaxTokens, p.ReasoningEffort)
	case "devin":
		// A Devin session token reaches the Devin API server only: api_base is
		// ignored, and FOXXYCODE_DEVIN_API_SERVER_URL moves the process as a whole.
		inner = newDevinProvider(p, hc)
	default:
		return nil, &UnsupportedProviderError{Provider: p.Type}
	}
	if p.DisableStream {
		// Inside the resilient wrap: a retry then re-issues a blocking call that has
		// emitted nothing yet, instead of replaying deltas a caller already consumed.
		inner = newBlockingProvider(inner)
	}
	// The stall guard sits outside the resilient wrap, so its clock spans a
	// replayed attempt (stream_idle_guard.go); the label outside both, so
	// retry classification reads the untouched upstream error, and only what
	// leaves for the caller carries the label.
	return labelProvider(WithStreamIdleGuard(applyResilientWrap(inner, p), p.StreamIdleTimeout), p), nil
}

// UnsupportedProviderError is returned when the provider type is unknown.
type UnsupportedProviderError struct {
	Provider string
}

func (e *UnsupportedProviderError) Error() string {
	return "unsupported LLM provider: " + e.Provider
}
