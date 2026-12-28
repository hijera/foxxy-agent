package agent

// Compaction inside the turn being answered.
//
// The automatic trigger folds earlier user turns and keeps the prompt being
// answered verbatim. A turn that is one prompt and dozens of tool steps has no
// earlier turn, so nothing was ever folded while its results grew past the
// model's window, and when the provider finally refused the request the turn
// ended on that refusal (issue #490).
//
// The in-turn fold takes the same road as every other compaction - the
// summarizer chain, the multi-pass fold, the hooks and the summary row - and
// differs in where it cuts. The boundary is a step of the turn: an assistant
// message with the tool results after it, so a batch of parallel calls is never
// split. The steps before it are summarized; the latest ones stay as they were.
// The prompt cannot be summarized away - a model that is not told what it was
// asked answers nothing - so the summary row, which opens what the model reads
// of the turn, begins with the prompt itself, verbatim, capped to a
// share of the window, and only then carries the summary.
//
// How many steps stay is decided by a budget, not only by inTurnKeepRecentSteps:
// the fold aims the next request at half of the share of the window that
// triggers compaction. Without that aim, a fold that kept four huge steps would
// leave the request over the threshold and fold again at the next step.

import (
	"strings"

	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

const (
	// inTurnKeepRecentSteps is the most steps of the turn an in-turn fold keeps
	// verbatim; the budget keeps fewer when they would not fit.
	inTurnKeepRecentSteps = 4
	// inTurnAimPercent is how much of the threshold share of the window an
	// in-turn fold aims the next request at. The fold aims at half of it, so the
	// turn has room for its next steps (and for the summary, which the budget
	// does not count) before the trigger fires again.
	inTurnAimPercent = 50
	// Leave room for the new summary when deciding whether earlier turns
	// alone will suffice. The actual summary is checked before replay.
	recoverySummarySharePercent = 10
	// inTurnPromptSharePercent is the most of the window, in estimate tokens, the
	// prompt at the start of the summary row may take. A prompt that is a pasted
	// log must not be the thing that fills the window the fold exists to clear.
	inTurnPromptSharePercent = 10
	// inTurnPromptMinTokens is the least that cap is, so a small window still
	// carries a request of a few paragraphs whole.
	inTurnPromptMinTokens = 300
)

// inTurnPromptCutMarker replaces the middle of a prompt too long to be carried
// whole at the start of the summary row. The full text stays in the transcript.
const inTurnPromptCutMarker = "\n[... %d characters omitted from the middle of this request by FoxxyCode to keep it within its share of the context window ...]\n"

// inTurnSplitRequest is everything the choice of an in-turn boundary reads.
type inTurnSplitRequest struct {
	// msgs is the whole transcript. Every index is absolute.
	msgs []llm.Message
	// tailTokens measures a candidate from an absolute transcript index.
	// The projection can drop rows without changing the boundary.
	tailTokens func(int) int
	// keepSteps is the most steps kept (inTurnKeepRecentSteps).
	keepSteps int
	// recovery marks a request the provider refused: the floor is no step kept
	// instead of one (all fragments of an interrupted answer
	// stay together as one step), and a regular split is preferred
	// while the turn in progress fits.
	recovery bool
	// budget is how many tokens the kept steps may take: the target less the
	// request's overhead, the summary rows of the chain and the prompt at the
	// start of the summary row. It may
	// be negative; then nothing fits and the floor is taken.
	budget int
	// regularBudget is the same for a regular split, which writes no prompt in
	// front of the summary.
	regularBudget int
}

// inTurnSplit is where a fold cuts.
type inTurnSplit struct {
	// idx is the absolute index of the first message that stays verbatim; the
	// summary row is inserted there. len(msgs) means nothing stays.
	idx int
	// keptSteps is how many steps of the turn stay (step boundaries only).
	keptSteps int
	// regular marks the boundary of a user turn, the one the regular compaction
	// would use: the prompt stays an ordinary message and the row has no prompt
	// in front.
	regular bool
}

// chooseInTurnSplit picks the boundary of an in-turn fold. The candidates are
// the step boundaries from the cap down to the floor - one kept step for the
// automatic trigger, none for a recovery unless the turn ends on an answer the
// model is asked to continue. Keep the most steps that fit, or the floor if
// even that many steps exceed the budget.
//
// A recovery looks at the regular split first: when earlier turns can be folded
// and the turn in progress, from its prompt on, fits what is left, folding them
// keeps the prompt an ordinary message and the turn untouched. A turn with no
// step at all (its first request was the refused one) has nothing else to fold.
// ErrNothingToCompact is the answer when there is no boundary to cut at.
func chooseInTurnSplit(r inTurnSplitRequest) (inTurnSplit, error) {
	steps := session.TurnStepCount(r.msgs)
	hasSteps := steps > 0

	if r.recovery {
		// The regular candidate cuts at user turns only, and a follow-up the
		// user sent during this turn is not one: it would fold the opening prompt.
		last := len(r.msgs) - 1
		if open, ok := session.OpeningPromptIndex(r.msgs); ok {
			last = open
		}
		if idx, ok := session.CompactionSplitIndexUpTo(r.msgs, 1, last); ok {
			// CompactSession rejects a head made up entirely of /compact
			// exchanges. Try the tool steps instead of spending the recovery
			// attempt on a boundary that cannot produce a summary.
			_, start := session.LLMWindow(r.msgs)
			if idx > start && !onlyCompactCommands(r.msgs[start:idx]) &&
				(!hasSteps || r.tailTokens(idx) <= r.regularBudget) {
				return inTurnSplit{idx: idx, regular: true}, nil
			}
		}
	}
	if !hasSteps {
		return inTurnSplit{}, ErrNothingToCompact
	}

	floor := 1
	if r.recovery && !session.FollowsTruncated(r.msgs) {
		floor = 0
	}
	var last inTurnSplit
	found := false
	// At most steps-1 can stay (the head holds a step at least, or nothing at
	// all in a recovery), whatever the cap says.
	for k := min(r.keepSteps, steps-1); k >= floor; k-- {
		idx, ok := session.TurnStepSplitIndex(r.msgs, k)
		if !ok {
			continue
		}
		last, found = inTurnSplit{idx: idx, keptSteps: k}, true
		if r.tailTokens(idx) <= r.budget {
			return last, nil
		}
	}
	if !found {
		return inTurnSplit{}, ErrNothingToCompact
	}
	// None fits: the loop ended on the floor.
	return last, nil
}

// inTurnTargetTokens is the size an in-turn fold aims the next request at: the
// share of the limit that triggers compaction, halved (inTurnAimPercent). limit
// is the window for the automatic trigger and, for a recovery, the limit the
// refusal revealed in FoxxyCode's estimate units.
func inTurnTargetTokens(limit, thresholdPercent int) int {
	if limit <= 0 {
		return 0
	}
	// Million-token windows can overflow a 32-bit intermediate product.
	return int(int64(limit) * int64(thresholdPercent) * inTurnAimPercent / 10000)
}

// inTurnPromptPrefix is what goes in front of the summary: the opening prompt,
// verbatim when it fits its share of the limit, else cut in the middle with a
// marker of its own that says so, so both ends of it survive.
func inTurnPromptPrefix(prompt string, limit int) string {
	maxTokens := max(inTurnPromptMinTokens, limit*inTurnPromptSharePercent/100)
	if session.EstimateContextTokens(prompt) <= maxTokens {
		return prompt
	}
	return elideToTokensMarked(prompt, maxTokens, inTurnPromptCutMarker)
}

// promptShareLimit is the limit the share of the prefix is taken of: the limit
// the next request has to fit under, else the session's window.
func (a *Agent) promptShareLimit(limitTokens int) int {
	limit := limitTokens
	if limit <= 0 {
		limit, _ = a.contextWindow()
	}
	if limit <= 0 {
		// A session with no model entry has no window to go by.
		limit = config.DefaultContextWindowTokens
	}
	return limit
}

// inTurnPrefix is the prefix of the summary row of an in-turn fold that cuts at
// split, and ok says whether the row has one: it has when the turn's opening
// prompt lies in the tail before the split and carries text or images. A prompt before
// the tail was folded already, and an earlier in-turn row of the chain carries
// it in front of its own summary, so the model reads it there once.
func (a *Agent) inTurnPrefix(msgs []llm.Message, split, limit int) (prefix string, ok bool) {
	open, found := session.OpeningPromptIndex(msgs)
	if _, tailStart := session.LLMWindow(msgs); open < tailStart {
		found = false
	}
	if !found || open >= split {
		return "", false
	}
	if strings.TrimSpace(msgs[open].Content) == "" {
		if len(msgs[open].ImageParts) > 0 {
			return "[Image attachment]", true
		}
		return "", false
	}
	return inTurnPromptPrefix(msgs[open].Content, limit), true
}

// Compare with the stored request rather than guessing from marker text
// the user could have typed. A picture-only request uses a synthetic label.
func carriedPrompt(msgs []llm.Message, text string) session.InTurnPrompt {
	open, ok := session.OpeningPromptIndex(msgs)
	shortened := ok && text != "" && strings.TrimSpace(msgs[open].Content) != "" && text != msgs[open].Content
	return session.InTurnPrompt{Text: text, Shortened: shortened}
}

func withInTurnSummaryInstructions(instructions string, shortened bool) string {
	promptNote := "That message stays verbatim ahead of your summary, so do not repeat it. "
	if shortened {
		promptNote = "Only the beginning and end of the opening message stay ahead of your summary. " +
			"Preserve all requirements, constraints and exact values from the omitted middle, including any already captured in earlier summaries. "
	}
	note := "The transcript ends in the middle of the agent's work on the message this turn started with. " +
		promptNote + "Summarize what was done for it so far, what it found, the files touched, and what remains to be done."
	if instructions == "" {
		return note
	}
	return instructions + "\n\n" + note
}

// requestOverhead is what a request carries besides the conversation - the
// system message, the tool definitions, the rules - read off the last context
// estimate. It does not move with a fold.
func (a *Agent) requestOverhead() int {
	if rs, ok := a.state.(rulesState); ok {
		if b := rs.GetLastContextBreakdown(); b != nil && b.EstimatedTotal > b.Conversation {
			return max(0, b.EstimatedTotal-b.Conversation-b.Summary)
		}
	}
	return 0
}

// providerScale is how many tokens the provider counted for each token FoxxyCode
// estimated, read off the last request that came back with a count: the
// provider's input tokens over the estimate of that same prompt (the context
// breakdown's ProviderInputTokens and ProviderEstimateTokens). It is 1 when
// there is no such pair, which is the case before the first response and after a
// compaction, and when either number is not positive. The trigger measures the
// context by the provider's count, so an in-turn fold scales its aim by it.
func (a *Agent) providerScale() float64 {
	rs, ok := a.state.(rulesState)
	if !ok {
		return 1
	}
	b := rs.GetLastContextBreakdown()
	if b == nil || b.ProviderInputTokens <= 0 || b.ProviderEstimateTokens <= 0 {
		return 1
	}
	return float64(b.ProviderInputTokens) / float64(b.ProviderEstimateTokens)
}

// inTurnPlan is the boundary of an in-turn compaction and what goes in front of
// the summary written for it.
type inTurnPlan struct {
	inTurnSplit
	// prompt is the text that begins the summary row of a step boundary, already
	// capped; empty for a regular boundary and for a history with no prompt.
	prompt session.InTurnPrompt
}

// planInTurn decides where an in-turn compaction cuts, and the prompt that goes
// in front of its summary. opts.LimitTokens is the limit the next request has to
// fit under; unset, it is the session's window.
func (a *Agent) planInTurn(opts CompactOptions, msgs []llm.Message, viewOffset int, visible []llm.Message) (*inTurnPlan, error) {
	comp := &a.cfg.Compaction
	limit := a.promptShareLimit(opts.LimitTokens)
	target := inTurnTargetTokens(limit, comp.EffectiveThresholdPercent())
	if !opts.Recovery {
		// The trigger counts the provider's tokens and the budget below counts
		// FoxxyCode's estimate: a provider that counts denser would otherwise see a
		// kept tail that lands over the threshold and folds again at the next
		// step. A recovery's limit is already in estimate units.
		if s := a.providerScale(); s > 1 {
			target = int(float64(target) / s)
		}
	}
	overhead := a.requestOverhead()

	prefixTokens := 0
	var prompt session.InTurnPrompt
	if prefix, ok := a.inTurnPrefix(msgs, len(msgs), limit); ok {
		prompt = carriedPrompt(msgs, prefix)
		prefixTokens = session.EstimateContextTokens(prompt.SummaryMessage("", "").Content)
		open, _ := session.OpeningPromptIndex(msgs)
		kept, _ := selectPictures(msgs[open:open+1], a.modelReadsImages(), nil)
		prefixTokens += len(kept) * imageTokensEach
	}
	regularPreamble := session.EstimateContextTokens(session.NewCompactionSummaryMessage("", "").Content)
	// The summary rows of the chain stay in every request after the fold, in
	// front of what it keeps, so they come off both budgets. A merge after the
	// fold can only make them smaller.
	blocks, tailStart := session.LLMWindow(msgs)
	chain := visible[:tailStart-viewOffset]
	chainTokens := conversationTokens(chain, a.modelReadsImages()) + session.EstimateContextTokens(compactionSummaryText(chain))

	choice, err := chooseInTurnSplit(inTurnSplitRequest{
		msgs: msgs,
		tailTokens: func(idx int) int {
			// Removing the head can close the result-eviction gate. Measure
			// the candidate by itself, before adding the unknown new summary.
			tail := a.prunedForLLM(visible[idx-viewOffset:])
			return conversationTokens(tail, a.modelReadsImages())
		},
		keepSteps:     inTurnKeepRecentSteps,
		recovery:      opts.Recovery,
		budget:        target - overhead - chainTokens - prefixTokens,
		regularBudget: limit - overhead - chainTokens - regularPreamble - limit*recoverySummarySharePercent/100,
	})
	if err != nil {
		return nil, err
	}
	plan := &inTurnPlan{inTurnSplit: choice}
	if !choice.regular {
		plan.prompt = prompt
		if prompt.Text == "" {
			// Later folds keep the first block's prefix where it is.
			_, prior, _ := turnPromptRow(msgs, blocks)
			plan.prompt.Shortened = carriedPrompt(msgs, prior).Shortened
		}
	}
	return plan, nil
}

// inTurnRequestTokens is the size of the next request after a fold, in the
// provider's tokens as far as they are known: what every request carries besides
// the conversation, plus the window the fold left, scaled by scale (the
// providerScale read before the fold, since a compaction clears it).
func (a *Agent) inTurnRequestTokens(scale float64) int {
	window := session.MessagesForLLM(a.state.GetMessages())
	n := a.projectedRequestTokens(a.prunedForLLM(window))
	return int(float64(n) * scale)
}

// projectedRequestTokens measures the current summary chain once. The last
// breakdown may describe an older chain and already includes the system prompt.
func (a *Agent) projectedRequestTokens(msgs []llm.Message) int {
	if len(msgs) > 0 && msgs[0].Role == llm.RoleSystem {
		msgs = msgs[1:]
	}
	return a.requestOverhead() + conversationTokens(msgs, a.modelReadsImages()) +
		session.EstimateContextTokens(compactionSummaryText(msgs))
}
