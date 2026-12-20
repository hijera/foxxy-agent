package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/version"
)

// anthropicProvider implements Provider using the Anthropic API.
type anthropicProvider struct {
	client    anthropic.Client
	model     string
	maxTokens int
	temp      float64
	// tempSet sends temp even at zero: the caller asked for that value.
	tempSet         bool
	reasoningEffort string
	// Generation tuning taken from ProviderInput; see withTuning.
	stop          []string
	deterministic bool
}

// withTuning applies the same thinking choice to the request and its replay.
func (p *anthropicProvider) withTuning(in ProviderInput) *anthropicProvider {
	p.stop = in.Stop
	p.deterministic = in.Deterministic
	if in.NoThinking && p.reasoningEffort == "" {
		if t := config.ClaudeThinkingFor(p.model); t.OnByDefault && !t.AlwaysOn {
			p.reasoningEffort = reasoningOff
		}
	}
	return p
}

func newAnthropicProvider(model, apiKey, baseURL string, httpClient *http.Client, maxTokens int, temp float64, reasoningEffort string, userAgents ...string) *anthropicProvider {
	userAgent := ""
	if len(userAgents) > 0 {
		userAgent = userAgents[0]
	}
	opts := []option.RequestOption{option.WithMaxRetries(0), option.WithMiddleware(diagnosticMiddleware)}
	if userAgent == "foxxycode" {
		opts = append(opts, option.WithHeader("User-Agent", "Foxxycode/"+version.Get()))
	}
	if apiKey != "" {
		opts = append(opts, option.WithAPIKey(apiKey))
	}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	if httpClient != nil {
		opts = append(opts, option.WithHTTPClient(httpClient))
	}
	if maxTokens == 0 {
		maxTokens = 8192
	}
	return &anthropicProvider{
		client:          anthropic.NewClient(opts...),
		model:           model,
		maxTokens:       maxTokens,
		temp:            temp,
		reasoningEffort: reasoningEffort,
	}
}

// anthropicMinThinkingBudget is the smallest budget the Anthropic API accepts for extended thinking.
const anthropicMinThinkingBudget int64 = 1024

// thinkingEnabled reports whether the model thinks on this request, so its
// signed thinking has to be replayed in front of the tool calls it made.
func (p *anthropicProvider) thinkingEnabled() bool {
	if t := config.ClaudeThinkingFor(p.model); t.Adaptive {
		switch p.reasoningEffort {
		case reasoningOff:
			return false
		case "":
			return t.OnByDefault
		}
		return true
	}
	return anthropicThinkingBudget(p.reasoningEffort, p.maxTokens) >= anthropicMinThinkingBudget
}

// validateAnthropicReasoningEffort refuses a level the model cannot run before
// anything is sent: "off" for a model whose thinking cannot be turned off,
// which the API would answer with HTTP 400. The configuration never offers it
// for such a model (config.ReasoningOffOffered); this guards the callers that
// name a level of their own.
func validateAnthropicReasoningEffort(model, effort string) error {
	if effort == reasoningOff && config.ClaudeThinkingFor(model).AlwaysOn {
		return fmt.Errorf("reasoning_effort %q is not supported by model %q: its thinking cannot be turned off", effort, model)
	}
	return nil
}

// anthropicThinkingBudget maps a reasoning level to an extended-thinking token budget.
// Returns 0 when the level is empty/unknown (thinking disabled). The budget is a
// fraction of maxTokens, floored at the API minimum; callers must still ensure
// max_tokens stays strictly greater than the returned budget.
func anthropicThinkingBudget(level string, maxTokens int) int64 {
	if maxTokens <= 0 {
		maxTokens = 8192
	}
	var frac float64
	switch level {
	case "minimal":
		return anthropicMinThinkingBudget
	case "low":
		frac = 0.25
	case "medium":
		frac = 0.5
	case "high":
		frac = 0.75
	default:
		return 0
	}
	b := int64(float64(maxTokens) * frac)
	if b < anthropicMinThinkingBudget {
		b = anthropicMinThinkingBudget
	}
	// No upper clamp here: buildParams guarantees max_tokens stays greater than the budget
	// (bumping max_tokens when needed), so the budget never drops below the API minimum.
	return b
}

func (p *anthropicProvider) Complete(ctx context.Context, messages []Message, tools []ToolDefinition) (*Response, error) {
	system, msgs, err := p.splitMessages(messages)
	if err != nil {
		return nil, err
	}
	params := p.buildParams(system, msgs, tools)
	resp, err := p.client.Messages.New(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("anthropic complete: %w", err)
	}
	return p.parseResponse(*resp)
}

func (p *anthropicProvider) Stream(ctx context.Context, messages []Message, tools []ToolDefinition, onChunk func(StreamChunk)) (*Response, error) {
	system, msgs, err := p.splitMessages(messages)
	if err != nil {
		return nil, err
	}
	params := p.buildParams(system, msgs, tools)

	stream := p.client.Messages.NewStreaming(ctx, params)
	defer func() { _ = stream.Close() }()

	var contentBuf strings.Builder
	var toolCalls []ToolCall
	var stopReason string
	var inputTokens, outputTokens, cachedInputTokens int
	var uncachedInput, cacheCreation, cacheRead int64
	var thinkingBuf strings.Builder
	// Every block of the answer by index, which is what its thinking is
	// replayed from (anthropicThinkingSignature).
	blockLog := anthropicBlockLog{}
	thinkingSignature := func() string { return anthropicThinkingSignature(blockLog.ordered()) }

	// Accumulate tool use blocks by index. The index is the block's position in
	// the whole answer, text and thinking blocks included, so the keys of this
	// map are not 0..n-1: a tool_use behind a text block sits at index 1.
	type toolUseAccum struct {
		id      string
		name    string
		initial string
		input   string
	}
	toolUseMap := make(map[int64]*toolUseAccum)

	// finalizeAnthropicToolUses returns every tool_use block started so far, in
	// the order the model wrote them.
	finalizeAnthropicToolUses := func() []ToolCall {
		indexes := make([]int64, 0, len(toolUseMap))
		for i := range toolUseMap {
			indexes = append(indexes, i)
		}
		sort.Slice(indexes, func(a, b int) bool { return indexes[a] < indexes[b] })
		var out []ToolCall
		for _, i := range indexes {
			acc := toolUseMap[i]
			out = append(out, ToolCall{ID: acc.id, Name: acc.name, InputJSON: acc.input})
		}
		return out
	}

	// emitted flips once any chunk reached the caller; a truncated stream
	// after that must not be retried, or the same deltas would stream twice.
	var emitted bool
	emit := func(c StreamChunk) {
		emitted = true
		onChunk(c)
	}
	// progress reports an event that advanced generation without delivering
	// anything, bypassing emit for the same reason as the openai path: the
	// emitted flag gates retry classification and must track deliveries only.
	// fork(progress-chunks): a frame with nothing to deliver still says the
	// model is writing, and never through emit (see openai_stream.go).
	progress := func() { onChunk(StreamChunk{Progress: true}) }

	// A gateway can put the first fragment in content_block_start. Keep
	// the visible stream and the signed replay in sync for both event types.
	writeText := func(b *anthropicStreamBlock, text string) {
		if text == "" {
			progress()
			return
		}
		contentBuf.WriteString(text)
		if b != nil {
			b.text.WriteString(text)
		}
		emit(StreamChunk{TextDelta: text})
	}
	writeThinking := func(b *anthropicStreamBlock, text string) {
		if text == "" {
			progress()
			return
		}
		// Separate thinking blocks for display only. Each signature covers
		// the original text of its block.
		if b != nil {
			if b.thinking.Len() == 0 && thinkingBuf.Len() > 0 {
				thinkingBuf.WriteString("\n\n")
				emit(StreamChunk{ReasoningDelta: "\n\n"})
			}
			b.thinking.WriteString(text)
		}
		thinkingBuf.WriteString(text)
		emit(StreamChunk{ReasoningDelta: text})
	}

	for stream.Next() {
		event := stream.Current()
		switch e := event.AsAny().(type) {
		case anthropic.ContentBlockDeltaEvent:
			switch d := e.Delta.AsAny().(type) {
			case anthropic.TextDelta:
				writeText(blockLog[e.Index], d.Text)
			case anthropic.ThinkingDelta:
				writeThinking(blockLog[e.Index], d.Thinking)
			case anthropic.SignatureDelta:
				if b := blockLog[e.Index]; b != nil {
					b.signature.WriteString(d.Signature)
				}
				progress()
			case anthropic.InputJSONDelta:
				// Fire regardless of the lookup: the bytes arrived either way, and
				// this is the Anthropic twin of the openai tool-argument case.
				if acc, ok := toolUseMap[e.Index]; ok && d.PartialJSON != "" {
					acc.input += d.PartialJSON
					// Argument fragments stay on emit: a retry after them would
					// replay the fragments into the same progress state, doubling
					// the counts. The announcement alone bypasses emit.
					emit(StreamChunk{ToolCallDelta: &ToolCall{ID: acc.id, Name: acc.name, InputJSON: d.PartialJSON}})
				}
				progress()
			}

		case anthropic.ContentBlockStopEvent:
			// Only the stop confirms a call without argument deltas. Its
			// initial input is usually {}, but a gateway may send it in full.
			if acc := toolUseMap[e.Index]; acc != nil && acc.input == "" {
				acc.input = acc.initial
			}
			if b := blockLog[e.Index]; b != nil {
				b.stopped = true
			}

		case anthropic.ContentBlockStartEvent:
			cb := e.ContentBlock
			switch cb.Type {
			case anthropicBlockThinking:
				b := &anthropicStreamBlock{kind: cb.Type}
				b.signature.WriteString(cb.Signature)
				blockLog[e.Index] = b
				writeThinking(b, cb.Thinking)
				continue
			case anthropicBlockRedacted:
				blockLog[e.Index] = &anthropicStreamBlock{kind: cb.Type, data: cb.Data}
			case anthropicBlockText:
				b := &anthropicStreamBlock{kind: cb.Type}
				blockLog[e.Index] = b
				writeText(b, cb.Text)
				continue
			case anthropicBlockToolUse:
				blockLog[e.Index] = &anthropicStreamBlock{kind: cb.Type, id: cb.ID}
				toolUseMap[e.Index] = &toolUseAccum{
					id:      cb.ID,
					name:    cb.Name,
					initial: cb.JSON.Input.Raw(),
				}
				// An announcement is a hint, not output: it goes to onChunk
				// directly, as the openai path does, so a stream cut while the
				// arguments are still arriving stays replayable.
				onChunk(StreamChunk{ToolCallNamed: &ToolCall{ID: cb.ID, Name: cb.Name}})
			}
			progress()

		case anthropic.MessageDeltaEvent:
			// A usage-only update may follow the terminal delta.
			if e.Delta.StopReason != "" {
				stopReason = mapAnthropicStopReason(string(e.Delta.StopReason))
			}
			if e.Usage.JSON.OutputTokens.Valid() {
				outputTokens = int(e.Usage.OutputTokens)
			}
			// A final delta normally carries only output usage. Anthropic may
			// also replace the input counters after a model fallback mid-stream.
			if anthropicDeltaReportsInput(e.Usage) {
				if e.Usage.JSON.InputTokens.Valid() {
					uncachedInput = e.Usage.InputTokens
				}
				if e.Usage.JSON.CacheCreationInputTokens.Valid() {
					cacheCreation = e.Usage.CacheCreationInputTokens
				}
				if e.Usage.JSON.CacheReadInputTokens.Valid() {
					cacheRead = e.Usage.CacheReadInputTokens
				}
				inputTokens = anthropicTotalInputTokens(uncachedInput, cacheCreation, cacheRead)
				cachedInputTokens = int(cacheRead)
			}
			progress()

		case anthropic.MessageStartEvent:
			outputTokens = int(e.Message.Usage.OutputTokens)
			uncachedInput = e.Message.Usage.InputTokens
			cacheCreation = e.Message.Usage.CacheCreationInputTokens
			cacheRead = e.Message.Usage.CacheReadInputTokens
			inputTokens = anthropicTotalInputTokens(uncachedInput, cacheCreation, cacheRead)
			cachedInputTokens = int(cacheRead)
			progress()
		}
	}

	fullContent := contentBuf.String()
	if err := stream.Err(); err != nil {
		if errors.Is(err, context.Canceled) {
			partialTools := finalizeAnthropicToolUses()
			if strings.TrimSpace(fullContent) != "" || len(partialTools) > 0 {
				sr := stopReason
				if sr == "" {
					if len(partialTools) > 0 {
						sr = "tool_use"
					} else {
						sr = "end_turn"
					}
				}
				return &Response{
					Content:            fullContent,
					ToolCalls:          partialTools,
					Reasoning:          thinkingBuf.String(),
					ReasoningSignature: thinkingSignature(),
					StopReason:         sr,
					InputTokens:        inputTokens,
					OutputTokens:       outputTokens,
					CachedInputTokens:  cachedInputTokens,
				}, fmt.Errorf("anthropic stream: %w", err)
			}
		}
		// The SDK decodes every framed event with json.Unmarshal, so an event
		// whose JSON stops short surfaces here as a syntax error at the end
		// of its input: a cut inside the event (issue #384), held to the
		// truncation contract of the branch below - the delivered text and
		// thinking and whole tool calls next to the error, with unfinished
		// tool_use blocks excluded and the decoder's error kept as the cause.
		// With nothing delivered the truncation error goes back alone, unlike the stall
		// branch, whose transport wrapper carries the guard's own error: here
		// the decoder's error is the more specific cause.
		if trunc := streamDecodeTruncation(err, emitted, 0); trunc != nil {
			truncErr := fmt.Errorf("anthropic stream: %w", trunc)
			whole := WholeToolCalls(finalizeAnthropicToolUses())
			if strings.TrimSpace(fullContent) != "" || strings.TrimSpace(thinkingBuf.String()) != "" || len(whole) > 0 {
				return &Response{
					Content:            fullContent,
					Reasoning:          thinkingBuf.String(),
					ReasoningSignature: thinkingSignature(),
					ToolCalls:          whole,
					InputTokens:        inputTokens,
					OutputTokens:       outputTokens,
					CachedInputTokens:  cachedInputTokens,
				}, truncErr
			}
			return nil, truncErr
		}
		// Same transport wrapper as the openai path: the emitted flag lets
		// classification retry status-less failures only while nothing was
		// delivered. HTTP errors keep their status reachable through Unwrap.
		// The whole tool calls survive it like the truncation below; content
		// alone stays out.
		if whole := WholeToolCalls(finalizeAnthropicToolUses()); len(whole) > 0 {
			return &Response{
				Content:            fullContent,
				Reasoning:          thinkingBuf.String(),
				ReasoningSignature: thinkingSignature(),
				ToolCalls:          whole,
				InputTokens:        inputTokens,
				OutputTokens:       outputTokens,
				CachedInputTokens:  cachedInputTokens,
			}, fmt.Errorf("anthropic stream: %w", &streamTransportError{cause: err, emitted: emitted})
		}
		return nil, fmt.Errorf("anthropic stream: %w", &streamTransportError{cause: err, emitted: emitted})
	}

	if stopReason == "" {
		// The stream ended without a stop_reason-bearing message_delta: the
		// terminal event never arrived and the response was cut
		// mid-generation. Mirror the openai path: keep the delivered text
		// and reasoning next to the truncation error, and the tool_use blocks
		// whose input arrived whole - fork(cut-keeps-complete-calls); a block
		// cut mid-JSON does not run.
		truncErr := fmt.Errorf("anthropic stream: %w", &streamTruncatedError{emitted: emitted})
		whole := WholeToolCalls(finalizeAnthropicToolUses())
		if strings.TrimSpace(fullContent) != "" || strings.TrimSpace(thinkingBuf.String()) != "" || len(whole) > 0 {
			return &Response{
				Content:            fullContent,
				Reasoning:          thinkingBuf.String(),
				ReasoningSignature: thinkingSignature(),
				ToolCalls:          whole,
				InputTokens:        inputTokens,
				OutputTokens:       outputTokens,
				CachedInputTokens:  cachedInputTokens,
			}, truncErr
		}
		return nil, truncErr
	}

	toolCalls = finalizeAnthropicToolUses()
	for i := range toolCalls {
		tc := toolCalls[i]
		emit(StreamChunk{ToolCall: &tc})
	}

	return &Response{
		Content:            fullContent,
		ToolCalls:          toolCalls,
		Reasoning:          thinkingBuf.String(),
		ReasoningSignature: thinkingSignature(),
		StopReason:         stopReason,
		InputTokens:        inputTokens,
		OutputTokens:       outputTokens,
		CachedInputTokens:  cachedInputTokens,
	}, nil
}

// splitMessages extracts the system message and converts messages to Anthropic format.
func (p *anthropicProvider) splitMessages(messages []Message) (string, []anthropic.MessageParam, error) {
	if err := validateAnthropicReasoningEffort(p.model, p.reasoningEffort); err != nil {
		return "", nil, err
	}
	var system string
	var result []anthropic.MessageParam
	var skippedTrailingAssistant bool

	for _, m := range messages {
		if m.Role == RoleSystem {
			system = m.Content
			continue
		}

		switch m.Role {
		case RoleUser:
			result = append(result, anthropic.NewUserMessage(anthropicUserBlocks(m)...))
			skippedTrailingAssistant = false

		case RoleAssistant:
			// Thinking requires the signed thinking blocks to be replayed
			// unchanged (in front of the tool_use they lead to) when thinking is
			// on, or the API rejects the turn.
			blocks := anthropicAssistantBlocks(m, p.thinkingEnabled())
			if len(blocks) == 0 {
				// Nothing in this assistant turn can be replayed: no text, no
				// call, and no thinking this request takes back.
				skippedTrailingAssistant = true
				continue
			}
			result = append(result, anthropic.NewAssistantMessage(blocks...))
			skippedTrailingAssistant = false

		case RoleTool:
			if skippedTrailingAssistant {
				return "", nil, fmt.Errorf("anthropic: tool result follows an assistant turn with no replayable content")
			}
			result = append(result, anthropic.NewUserMessage(
				anthropic.NewToolResultBlock(m.ToolCallID, m.Content, false),
			))
			skippedTrailingAssistant = false
		}
	}

	if skippedTrailingAssistant {
		return "", nil, fmt.Errorf("anthropic: final assistant turn has no replayable content")
	}
	return system, result, nil
}

// anthropicUserBlocks is a user message as the Messages API takes it: the
// text, with every attached file that is not a picture appended as a labelled
// block the way the other providers carry it, then the pictures as image
// blocks - base64 data from a data URL, an https address as it is. A message
// of pictures alone sends no empty text block, which the API refuses.
func anthropicUserBlocks(m Message) []anthropic.ContentBlockParamUnion {
	text := m.Content
	var images []anthropic.ContentBlockParamUnion
	for _, ip := range m.ImageParts {
		kind, mime, payload := sortAttachment(ip)
		switch {
		case kind == attachedPicture && payload != "":
			images = append(images, anthropic.NewImageBlockBase64(mime, payload))
		case kind == attachedPicture:
			images = append(images, anthropic.NewImageBlock(anthropic.URLImageSourceParam{URL: ip.DataURL}))
		default:
			text += attachmentText(ip, kind, mime)
		}
	}
	if text == "" && len(images) > 0 {
		return images
	}
	return append([]anthropic.ContentBlockParamUnion{anthropic.NewTextBlock(text)}, images...)
}

func (p *anthropicProvider) buildParams(system string, messages []anthropic.MessageParam, tools []ToolDefinition) anthropic.MessageNewParams {
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(p.model),
		MaxTokens: int64(p.maxTokens),
		Messages:  messages,
	}

	if system != "" {
		params.System = []anthropic.TextBlockParam{{Type: "text", Text: system}}
	}

	budget := anthropicThinkingBudget(p.reasoningEffort, p.maxTokens)
	if thinking := config.ClaudeThinkingFor(p.model); thinking.Adaptive {
		// These models refuse a thinking budget: the level is the output
		// effort, and no level keeps the model's own default (thinking on or
		// off, by model). The summarized display gives the chat readable
		// reasoning; the API default sends thinking blocks with empty text.
		switch {
		case p.reasoningEffort == reasoningOff:
			params.Thinking = anthropic.ThinkingConfigParamUnion{OfDisabled: &anthropic.ThinkingConfigDisabledParam{}}
		case p.reasoningEffort == "" && !thinking.OnByDefault:
			// Opus 4.7 and 4.8 think only when a request asks them to.
		default:
			params.Thinking = anthropic.ThinkingConfigParamUnion{OfAdaptive: &anthropic.ThinkingConfigAdaptiveParam{
				Display: anthropic.ThinkingConfigAdaptiveDisplaySummarized,
			}}
			if p.reasoningEffort != "" {
				params.OutputConfig.Effort = anthropic.OutputConfigEffort(p.reasoningEffort)
			}
		}
		// Adaptive models do not take sampling parameters, even with thinking
		// disabled. Validate rejects a caller's non-default temperature.
	} else if budget >= anthropicMinThinkingBudget {
		// Extended thinking requires room for a response beyond the thinking budget
		// and forbids a custom temperature (only the default is allowed).
		if params.MaxTokens <= budget {
			params.MaxTokens = budget + anthropicMinThinkingBudget
		}
		params.Thinking = anthropic.ThinkingConfigParamOfEnabled(budget)
		// Only a temperature the caller asked for travels next to thinking.
		// Anthropic takes nothing but 1 there, and RequestOptions.Validate
		// refuses any other value before a direct request gets this far.
		if p.tempSet {
			params.Temperature = anthropic.Float(p.temp)
		}
	} else if p.temp > 0 || p.tempSet {
		params.Temperature = anthropic.Float(p.temp)
	} else if p.deterministic {
		params.Temperature = anthropic.Float(0)
	}
	if len(p.stop) > 0 {
		params.StopSequences = p.stop
	}

	if len(tools) > 0 {
		anthTools := make([]anthropic.ToolUnionParam, len(tools))
		for i, t := range tools {
			schemaBytes, _ := json.Marshal(t.InputSchema)
			var schemaMap map[string]interface{}
			_ = json.Unmarshal(schemaBytes, &schemaMap)

			var propsRaw interface{}
			if schemaMap != nil {
				propsRaw = schemaMap["properties"]
			}

			tp := anthropic.ToolParam{
				Name:        t.Name,
				Description: anthropic.String(t.Description),
				InputSchema: anthropic.ToolInputSchemaParam{
					Type:       "object",
					Properties: propsRaw,
				},
			}
			anthTools[i] = anthropic.ToolUnionParam{OfTool: &tp}
		}
		params.Tools = anthTools
	}

	return params
}

func (p *anthropicProvider) parseResponse(resp anthropic.Message) (*Response, error) {
	r := &Response{
		StopReason: mapAnthropicStopReason(string(resp.StopReason)),
		InputTokens: anthropicTotalInputTokens(resp.Usage.InputTokens,
			resp.Usage.CacheCreationInputTokens, resp.Usage.CacheReadInputTokens),
		OutputTokens:      int(resp.Usage.OutputTokens),
		CachedInputTokens: int(resp.Usage.CacheReadInputTokens),
	}

	var blocks []anthropicReplayBlock
	for _, block := range resp.Content {
		switch b := block.AsAny().(type) {
		case anthropic.TextBlock:
			r.Content += b.Text
			blocks = append(blocks, anthropicReplayBlock{Type: anthropicBlockText, Text: b.Text})
		case anthropic.ThinkingBlock:
			if b.Thinking != "" && r.Reasoning != "" {
				r.Reasoning += "\n\n"
			}
			r.Reasoning += b.Thinking
			blocks = append(blocks, anthropicReplayBlock{Type: anthropicBlockThinking, Thinking: b.Thinking, Signature: b.Signature})
		case anthropic.RedactedThinkingBlock:
			blocks = append(blocks, anthropicReplayBlock{Type: anthropicBlockRedacted, Data: b.Data})
		case anthropic.ToolUseBlock:
			r.ToolCalls = append(r.ToolCalls, ToolCall{
				ID:        b.ID,
				Name:      b.Name,
				InputJSON: string(b.Input),
			})
			blocks = append(blocks, anthropicReplayBlock{Type: anthropicBlockToolUse, ID: b.ID})
		}
	}
	r.ReasoningSignature = anthropicThinkingSignature(blocks)

	return r, nil
}

// Anthropic reports uncached input, cache writes and cache reads separately.
// Response.InputTokens includes all three, like OpenAI prompt_tokens does.
func anthropicTotalInputTokens(input, cacheCreation, cacheRead int64) int {
	return int(input + cacheCreation + cacheRead)
}

// anthropicDeltaReportsInput says whether a message_delta carries input
// counters to take over. They are cumulative, so the ones present replace what
// message_start said. A delta whose input counters add up to zero reports
// nothing: no prompt has zero input, and an Anthropic-compatible gateway that
// fills the fields with zeros must not erase the counts it sent at the start.
func anthropicDeltaReportsInput(u anthropic.MessageDeltaUsage) bool {
	var input int64
	if u.JSON.InputTokens.Valid() {
		input += u.InputTokens
	}
	if u.JSON.CacheCreationInputTokens.Valid() {
		input += u.CacheCreationInputTokens
	}
	if u.JSON.CacheReadInputTokens.Valid() {
		input += u.CacheReadInputTokens
	}
	return input > 0
}

func mapAnthropicStopReason(reason string) string {
	switch reason {
	case "tool_use":
		return "tool_use"
	case "end_turn":
		return "end_turn"
	case "max_tokens":
		return "max_tokens"
	default:
		return reason
	}
}
