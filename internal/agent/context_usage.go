package agent

import (
	"context"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// llmVisibleMessages returns the history window from the most recent summary
// onward. The transcript keeps the original turns for replay.
func (a *Agent) llmVisibleMessages() []llm.Message {
	return session.MessagesForLLM(a.state.GetMessages())
}

// setContextBreakdown stores and publishes the current model-window estimate.
// Provider token usage is intentionally separate: ACP usage_update is current
// context state, while the token_usage update tracks completed LLM calls.
func (a *Agent) setContextBreakdown(b *session.ContextBreakdown, persist bool) {
	if a == nil || b == nil {
		return
	}
	rs, ok := a.state.(rulesState)
	if !ok {
		return
	}
	cp := *b
	cp.Sum()
	if previous := rs.GetLastContextBreakdown(); previous != nil && cp.ProviderInputTokens == 0 &&
		previous.ProviderModel == a.requestModelID() {
		cp.ProviderInputTokens = previous.ProviderInputTokens
		cp.ProviderEstimateTokens = previous.ProviderEstimateTokens
		cp.ProviderModel = previous.ProviderModel
	}
	rs.SetLastContextBreakdown(&cp)

	if persist {
		if sd := strings.TrimSpace(a.state.GetPersistedSessionDir()); sd != "" {
			if err := session.WriteSessionContextBreakdown(sd, &cp); err != nil {
				a.log.Warn("persist context usage", "error", err)
			}
		}
	}

	if a.server == nil || a.cfg == nil {
		return
	}
	size, _ := a.contextWindow()
	if size <= 0 {
		return
	}
	_ = a.server.SendSessionUpdate(a.state.GetID(), acp.UsageUpdate{
		SessionUpdate: acp.UpdateTypeUsage,
		Used:          cp.EstimatedTotal,
		Size:          size,
	})
}

// contextWindowState resolves a model's window using the manager's cache.
type contextWindowState interface {
	ContextWindow(cfg *config.Config) (tokens int, source string)
	ContextWindowFor(cfg *config.Config, modelRef string) (tokens int, source string)
}

// contextWindowAwaiter is implemented by session.State: it reads the window
// of a model the session just switched to through its manager, waiting a
// bounded moment for a provider listing that has never answered.
type contextWindowAwaiter interface {
	AwaitContextWindow(ctx context.Context, cfg *config.Config, modelRef string)
}

// modelParametersState is implemented by session.State: the request
// parameters the provider's model listing says a model takes, nil when
// nothing is known (session.State.ModelParameters).
type modelParametersState interface {
	ModelParameters(cfg *config.Config, providerName, apiModel string) []string
}

// awaitContextWindow makes sure the window of model is known before the next
// request measures its context against it. A state without a manager behind
// it has only max_context_tokens and the default to go by, so it returns at
// once.
func (a *Agent) awaitContextWindow(ctx context.Context, model string) {
	if cw, ok := a.state.(contextWindowAwaiter); ok {
		cw.AwaitContextWindow(ctx, a.cfg, model)
	}
}

// requestModelID follows the transport that will serve the request. A
// mid-turn switch can fail after the session has selected the new model.
func (a *Agent) requestModelID() string {
	a.offerMu.RLock()
	offer := a.offer
	a.offerMu.RUnlock()
	if offer != nil {
		return offer.model
	}
	return a.state.EffectiveModelID(a.cfg)
}

// contextWindow is the window used for compaction and usage updates.
func (a *Agent) contextWindow() (tokens int, source string) {
	return a.contextWindowFor(a.requestModelID())
}

// A compaction summarizer may have a different window from the turn's model.
func (a *Agent) contextWindowFor(modelRef string) (tokens int, source string) {
	if strings.TrimSpace(modelRef) == "" {
		modelRef = a.requestModelID()
	}
	if cw, ok := a.state.(contextWindowState); ok {
		if modelRef == a.state.EffectiveModelID(a.cfg) {
			return cw.ContextWindow(a.cfg)
		}
		return cw.ContextWindowFor(a.cfg, modelRef)
	}
	ent := a.cfg.FindModelEntry(modelRef)
	switch {
	case ent == nil:
		return 0, ""
	case ent.MaxContextTokens > 0:
		return ent.MaxContextTokens, session.ContextWindowFromConfig
	default:
		return config.DefaultContextWindowTokens, session.ContextWindowDefault
	}
}

// refreshConversationContextUsage keeps the static categories from the most recent rendered
// system prompt and recalculates the transcript after compaction or a newly persisted message.
func (a *Agent) refreshConversationContextUsage(persist bool) {
	if a == nil {
		return
	}
	rs, ok := a.state.(rulesState)
	if !ok {
		return
	}
	b := rs.GetLastContextBreakdown()
	if b == nil {
		b = &session.ContextBreakdown{}
	}
	visible := a.prunedForLLM(a.llmVisibleMessages())
	b.Conversation = conversationTokens(visible, a.modelReadsImages())
	b.Summary = session.EstimateContextTokens(compactionSummaryText(visible))
	a.setContextBreakdown(b, persist)
}

// recordProviderInputTokens ties a provider's last input count to the prompt
// estimate captured just before the request went out (estimateAtSend), so the
// anchor always describes the same prompt the provider counted. A zero count
// means the provider did not report usage on this response; the previous
// anchor is kept, because a missing reading says nothing about the context
// size - the anchor only moves on a compaction or a model change.
func (a *Agent) recordProviderInputTokens(tokens, estimateAtSend int) {
	if tokens <= 0 {
		return
	}
	rs, ok := a.state.(rulesState)
	if !ok {
		return
	}
	b := rs.GetLastContextBreakdown()
	if b == nil {
		return
	}
	b.ProviderInputTokens = tokens
	b.ProviderEstimateTokens = estimateAtSend
	b.ProviderModel = a.requestModelID()
	rs.SetLastContextBreakdown(b)
}

func (a *Agent) clearProviderInputTokens() {
	if rs, ok := a.state.(rulesState); ok {
		if b := rs.GetLastContextBreakdown(); b != nil {
			b.ProviderInputTokens = 0
			b.ProviderEstimateTokens = 0
			b.ProviderModel = ""
			rs.SetLastContextBreakdown(b)
		}
	}
}
