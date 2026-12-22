package session

// What the model can already read is asked for in front of every tool call, to
// decide whether the rule that call is about to bring in is new. The answer is
// folded into the session as the history grows rather than rebuilt each time:
// the deliverable set only grows between compactions, so the same walk of a
// thousand messages behind a hundred calls is work the calls have in common.

import (
	"strings"

	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/mention"
)

// DeliveredRuleBodies returns the rule attachments the LLM-visible window of the
// history carries, keyed by the path each attachment names with the body it
// holds: the ones a user message mentioned, the ones a tool result brought in.
// Summary rows carry no rules except the user-prompt prefix of an in-turn
// summary, so what a compaction folded away comes with the next matching call.
//
// The walk is kept between calls and extended over appended messages. It starts
// over when the history is edited rather than appended and rebuilds the visible
// chain when a new compaction summary arrives.
//
// The map is a copy: a caller records in it what it is about to attach as it
// goes, and that is its own bookkeeping rather than something the history says.
func (s *State) DeliveredRuleBodies() map[string]string {
	s.deliveredMu.Lock()
	defer s.deliveredMu.Unlock()
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.deliveredValid || s.deliveredEditRev != s.msgEditRev || s.deliveredCount > len(s.Messages) {
		s.deliveredValid = true
		s.deliveredBodies = nil
		s.deliveredCount = 0
		s.deliveredEditRev = s.msgEditRev
	}
	collect := func(m llm.Message) {
		var text string
		switch {
		case m.CompactionSummary:
			text, _, _ = SplitInTurnSummary(m.Content)
		case m.Role == llm.RoleUser:
			text = m.Content
		case m.Role == llm.RoleTool:
			text = m.Rules
		default:
			return
		}
		if !strings.Contains(text, `kind="rule"`) {
			return
		}
		if s.deliveredBodies == nil {
			s.deliveredBodies = make(map[string]string, 4)
		}
		for _, blk := range mention.Blocks(text) {
			if blk.Kind == mention.KindRule {
				s.deliveredBodies[blk.Path] = blk.Body(text)
			}
		}
	}
	for i := s.deliveredCount; i < len(s.Messages); i++ {
		m := s.Messages[i]
		s.deliveredCount = i + 1
		if m.CompactionSummary {
			s.deliveredBodies = nil
			for _, visible := range MessagesForLLM(s.Messages[:i+1]) {
				collect(visible)
			}
			continue
		}
		collect(m)
	}
	out := make(map[string]string, len(s.deliveredBodies))
	for path, body := range s.deliveredBodies {
		out[path] = body
	}
	return out
}
