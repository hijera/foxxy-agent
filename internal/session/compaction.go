package session

import (
	"slices"
	"strings"
	"time"

	"github.com/hijera/foxxycode-agent/internal/llm"
)

// compactionSummaryPreamble prefixes the generated summary so the LLM (and the
// transcript reader) knows earlier history was replaced by this message.
const compactionSummaryPreamble = "The earlier conversation was compacted. Summary of the compacted part:\n\n"

// LLMWindow returns what of the transcript the LLM reads: the absolute
// indexes of the summary rows of the chain, oldest first, and the index where
// the verbatim tail after the last of them begins. Without a summary row the
// whole transcript is the tail (blocks is nil, tailStart 0).
//
// A compaction inserts a block (llm.Message.CompactionBlock) at its boundary
// and never rewrites what is before it, so each block covers the messages
// between the previous summary row and itself. The chain is the last summary
// row that starts one (a row without the block mark: a merge of earlier
// blocks, or any row written before blocks existed) followed by every block
// after it. A transcript with several unmarked rows reads only the last: each
// already retold the one before it.
func LLMWindow(msgs []llm.Message) (blocks []int, tailStart int) {
	last := -1
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].CompactionSummary {
			last = i
			break
		}
	}
	if last < 0 {
		return nil, 0
	}
	for i := last; i >= 0; i-- {
		if !msgs[i].CompactionSummary {
			continue
		}
		blocks = append(blocks, i)
		if !msgs[i].CompactionBlock {
			break
		}
	}
	slices.Reverse(blocks)
	return blocks, last + 1
}

// MessagesForLLM returns the history visible to the LLM: the summary rows of
// the chain, oldest first, then everything after the last of them (LLMWindow).
// The messages the summaries cover stay in the persisted transcript for UI
// replay. Project the active prompt's images onto its in-turn row, including
// after a merge, without storing another copy of the image data in the bundle.
func MessagesForLLM(msgs []llm.Message) []llm.Message {
	blocks, tailStart := LLMWindow(msgs)
	if len(blocks) == 0 {
		return msgs
	}
	imageRow := -1
	open, ok := OpeningPromptIndex(msgs)
	if ok && open < tailStart && len(msgs[open].ImageParts) > 0 {
		for _, idx := range blocks {
			if idx > open {
				if _, _, inTurn := SplitInTurnSummary(msgs[idx]); inTurn {
					imageRow = idx
				}
				break
			}
		}
	}
	if len(blocks) == 1 && imageRow < 0 {
		return msgs[blocks[0]:]
	}
	out := make([]llm.Message, 0, len(blocks)+len(msgs)-tailStart)
	for _, i := range blocks {
		m := msgs[i]
		if i == imageRow {
			m.ImageParts = msgs[open].ImageParts
		}
		out = append(out, m)
	}
	return append(out, msgs[tailStart:]...)
}

// compactionBlockPreamble prefixes a summary row that continues the chain: the
// model reads it after the summaries before it, so it says what part it covers.
// It ends in the same words as compactionSummaryPreamble, which is where the
// web UI cuts a summary row.
const compactionBlockPreamble = "The conversation after the summary above was compacted as well. Summary of the compacted part:\n\n"

// inTurnSummaryPreamble follows the opening message of the turn at the start of
// the summary row an in-turn fold writes. It says what the text above it is: the
// row opens what the model reads of the turn, and without this line the
// request would read as a message of its own that the summary below it has
// nothing to do with. The wording names no author: a goal turn's instruction and
// a background wake's notice say who wrote them in their own first words. The
// line ends in the words the web UI cuts a summary row at, and it is the string
// the row is split on (SplitInTurnSummary), so every reader of a row finds the
// same boundary.
const inTurnSummaryPreamble = "The text above is the message this turn started with, verbatim. FoxxyCode compacted the conversation before this point, including the earlier steps of the work on it. Summary of the compacted part:\n\n"

const shortenedPromptPreamble = "The text above contains the beginning and end of the opening message. Its middle was omitted. The summary includes the earlier steps of the work on it. Summary of the compacted part:\n\n"

// StopHookPrefix marks the follow-up a Stop hook submits as the next user
// message, so the transcript says where it came from. The text after it is hook
// output, not something the user typed.
const StopHookPrefix = "[Stop hook] "

// isRealUser reports a user-role message that is not a compaction summary row.
func isRealUser(m llm.Message) bool {
	return m.Role == llm.RoleUser && !m.CompactionSummary
}

// OpeningPromptIndex returns the absolute index in msgs of the message the turn
// in progress opened with: the last real user message that is not a follow-up
// (FollowUp). A woken turn's or a goal turn's first message counts, it is that
// turn's request. ok is false when there is no such message.
//
// A Stop hook and a steer both set FollowUp. A person may type the same
// prefix, so unmarked messages always start a turn.
// The user messages after the opening prompt are follow-ups: they belong to the
// turn and never start a turn of their own. A transcript written before the
// marker existed has none, and its last user message counts as the opening one.
func OpeningPromptIndex(msgs []llm.Message) (int, bool) {
	for i := len(msgs) - 1; i >= 0; i-- {
		if isRealUser(msgs[i]) && !msgs[i].FollowUp {
			return i, true
		}
	}
	return 0, false
}

// CompactionSplitIndex returns the absolute index in msgs where the kept tail
// begins when compacting with keepRecentTurns: the boundary sits at the
// keepRecentTurns-th from last opening prompt of the verbatim tail after
// the last summary row (LLMWindow; keepRecentTurns 0 keeps nothing verbatim).
// The head to summarize is msgs[tailStart:idx]: the summaries of the chain are
// never folded again. ok is false when the tail has no full user turn to fold
// away.
//
// A tail that opens with an assistant step or a follow-up after the last
// summary belongs to a turn whose prompt an in-turn fold took away. That
// row counts as the start of a turn, so the remainder can be folded the way any
// older turn is once a new prompt arrives; a summary followed by a user message
// is a regular compaction and stays out of the count.
func CompactionSplitIndex(msgs []llm.Message, keepRecentTurns int) (idx int, ok bool) {
	return CompactionSplitIndexUpTo(msgs, keepRecentTurns, len(msgs)-1)
}

// CompactionSplitIndexUpTo is CompactionSplitIndex for a turn in progress: only
// the user messages up to and including the one at index lastTurnStart (the
// turn's opening prompt, OpeningPromptIndex) are turn boundaries. The user
// messages after it are follow-ups to the same turn, and a split at one of them
// would fold the opening prompt into a plain summary, which is what the automatic
// compaction exists never to do.
func CompactionSplitIndexUpTo(msgs []llm.Message, keepRecentTurns, lastTurnStart int) (idx int, ok bool) {
	if keepRecentTurns < 0 {
		keepRecentTurns = 0
	}
	blocks, start := LLMWindow(msgs)
	var userIdx []int
	if len(blocks) > 0 && start < len(msgs) && (msgs[start].Role == llm.RoleAssistant || msgs[start].FollowUp) {
		userIdx = append(userIdx, start-1)
	}
	for i := start; i < len(msgs) && i <= lastTurnStart; i++ {
		if isRealUser(msgs[i]) && !msgs[i].FollowUp {
			userIdx = append(userIdx, i)
		}
	}
	if len(userIdx) <= keepRecentTurns {
		return 0, false
	}
	if keepRecentTurns == 0 {
		return len(msgs), true
	}
	return userIdx[len(userIdx)-keepRecentTurns], true
}

// TurnStepSplitIndex returns the absolute index in msgs where the last
// keepSteps steps of the turn being answered begin, for a fold that stays
// inside the turn. A step is an assistant message with the tool results that
// follow it, so a kept step starts at an assistant message. A batch of
// parallel calls is never cut between its call and its results, and the head
// ends on a complete batch.
//
// The turn starts after its opening prompt (OpeningPromptIndex): the follow-ups
// the user sent during the turn belong to it, so the steps before a follow-up
// are steps of this turn as well. When a fold hid the opening prompt behind a
// summary row, that row at the start of the window is where the turn starts
// (an earlier in-turn fold took the prompt away and left the rest of the turn
// behind it). Steps of earlier turns are not counted. keepSteps below zero
// counts as zero. Zero still keeps follow-ups after the last complete step,
// since the provider may never have seen them. ok is false
// when the turn has no more steps than keepSteps, or when there is no turn.
func TurnStepSplitIndex(msgs []llm.Message, keepSteps int) (idx int, ok bool) {
	if keepSteps < 0 {
		keepSteps = 0
	}
	steps := turnSteps(msgs)
	if len(steps) <= keepSteps {
		return 0, false
	}
	if keepSteps == 0 {
		idx = len(msgs)
		for idx > steps[len(steps)-1] && isRealUser(msgs[idx-1]) && msgs[idx-1].FollowUp {
			idx--
		}
		return idx, true
	}
	return steps[len(steps)-keepSteps], true
}

// TurnStepCount is how many steps the turn being answered has: the length of
// the run TurnStepSplitIndex counts back from. 0 when there is no turn.
func TurnStepCount(msgs []llm.Message) int {
	return len(turnSteps(msgs))
}

// turnSteps returns the absolute indexes of the assistant messages that open
// the steps of the turn being answered, in order (see TurnStepSplitIndex for
// what the turn is).
func turnSteps(msgs []llm.Message) []int {
	blocks, start := LLMWindow(msgs)
	from := -1
	if p, ok := OpeningPromptIndex(msgs); ok && p >= start {
		from = p
	}
	if from < 0 && len(blocks) > 0 {
		from = start - 1
	}
	if from < 0 {
		return nil
	}
	var steps []int
	continuing := false
	for i := from + 1; i < len(msgs); i++ {
		m := msgs[i]
		if m.Role != llm.RoleAssistant {
			continuing = false
			continue
		}
		if isUIOnlyRow(m) {
			continue
		}
		// Keep every fragment of ContinuedAnswer together, including
		// empty attempts between the cutoff and the continuation.
		if !continuing {
			steps = append(steps, i)
		}
		if len(m.ToolCalls) != 0 || strings.TrimSpace(m.Content) != "" {
			continuing = m.Truncated && len(m.ToolCalls) == 0
		}
	}
	return steps
}

// isUIOnlyRow reports a transcript row that only the UI shows: a plan document
// snapshot, an assistant-role row with no text, no reasoning and no tool calls.
// It can sit between an assistant message and the results of its calls, so it is
// no step of its own and no place to split at.
func isUIOnlyRow(m llm.Message) bool {
	return m.PlanDocument != nil && strings.TrimSpace(m.Content) == "" && len(m.ToolCalls) == 0 && strings.TrimSpace(m.Reasoning) == ""
}

// InTurnPrompt is the part of the opening request carried ahead of a
// summary. A shortened request needs a distinct label even after a merge.
type InTurnPrompt struct {
	Text      string
	Shortened bool
}

// SummaryMessage keeps the prompt and the summary together in the replay
// window. The original pictures stay in the transcript.
func (p InTurnPrompt) SummaryMessage(summary, model string) llm.Message {
	preamble := inTurnSummaryPreamble
	if p.Shortened {
		preamble = shortenedPromptPreamble
	}
	m := NewCompactionSummaryMessage(summary, model)
	m.CompactionPromptBytes = len(p.Text)
	m.Content = p.Text + "\n\n" + preamble + strings.TrimSpace(summary)
	return m
}

// NewInTurnCompactionSummaryMessage carries the whole opening request.
func NewInTurnCompactionSummaryMessage(prompt, summary, model string) llm.Message {
	return InTurnPrompt{Text: prompt}.SummaryMessage(summary, model)
}

// SplitInTurnSummary returns the opening request and generated summary.
// New rows record the boundary in bytes. Check the separator there before
// slicing, since a persisted row may be incomplete or edited.
func SplitInTurnSummary(row llm.Message) (prompt, summary string, ok bool) {
	content := row.Content
	if n := row.CompactionPromptBytes; n != 0 {
		if n < 0 || n > len(content) {
			return "", "", false
		}
		for _, preamble := range []string{inTurnSummaryPreamble, shortenedPromptPreamble} {
			if tail, found := strings.CutPrefix(content[n:], "\n\n"+preamble); found {
				return content[:n], tail, true
			}
		}
		return "", "", false
	}
	// Older rows have only their text. A plain summary can itself quote an
	// in-turn row, so exclude the plain headers before locating a separator.
	if strings.HasPrefix(content, compactionSummaryPreamble) || strings.HasPrefix(content, compactionBlockPreamble) {
		return "", "", false
	}
	at := strings.Index(content, "\n\n"+inTurnSummaryPreamble)
	short := strings.Index(content, "\n\n"+shortenedPromptPreamble)
	if short >= 0 && (at < 0 || short < at) {
		return content[:short], content[short+2+len(shortenedPromptPreamble):], true
	}
	if at < 0 {
		return "", "", false
	}
	return content[:at], content[at+2+len(inTurnSummaryPreamble):], true
}

// SummaryReplayText is the text of a summary row as a client that replays the
// transcript is shown it. A plain row is shown as stored. An in-turn row starts
// with the opening message, which the replay has already shown at its own place,
// so it is shown from its preamble on.
func SummaryReplayText(row llm.Message) string {
	if prompt, _, ok := SplitInTurnSummary(row); ok {
		return row.Content[len(prompt)+2:]
	}
	return row.Content
}

// NewCompactionSummaryMessage builds the transcript row holding a generated
// summary. It uses the user role so every provider replays it as plain
// conversation input (tool results already travel as user-role messages).
func NewCompactionSummaryMessage(summary, model string) llm.Message {
	return llm.Message{
		Role:              llm.RoleUser,
		Content:           compactionSummaryPreamble + strings.TrimSpace(summary),
		CompactionSummary: true,
		Model:             model,
		CreatedAt:         time.Now().UTC().Format(time.RFC3339),
	}
}

// NewCompactionBlockMessage builds the summary row a compaction inserts at its
// boundary: a block of the chain (llm.Message.CompactionBlock), which leaves the
// summary rows before it as they are. continues says the chain already has a
// row, so this one is read after it and its preamble says so.
func NewCompactionBlockMessage(summary, model string, continues bool) llm.Message {
	m := NewCompactionSummaryMessage(summary, model)
	m.CompactionBlock = true
	if continues {
		m.Content = compactionBlockPreamble + strings.TrimSpace(summary)
	}
	return m
}

// InsertCompactionSummary inserts msg at index idx (append when out of range)
// and persists the session.
func (s *State) InsertCompactionSummary(idx int, msg llm.Message) {
	s.mu.Lock()
	if idx < 0 || idx > len(s.Messages) {
		idx = len(s.Messages)
	}
	s.Messages = append(s.Messages[:idx], append([]llm.Message{msg}, s.Messages[idx:]...)...)
	// An insert is an append only when it lands at the end; anywhere else it
	// rewrites the tail, and persistence must encode the history afresh.
	if idx == len(s.Messages)-1 {
		s.markMessagesAppended()
	} else {
		s.markMessagesEdited()
	}
	s.mu.Unlock()
	s.touchPersist()
}
