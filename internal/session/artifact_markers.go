package session

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/hijera/foxxycode-agent/internal/llm"
)

var foxxycodeFileMarker = regexp.MustCompile(`(?is)<foxxycode_file\s+id\s*=\s*(?:"[^"]*"|'[^']*')\s*/\s*>`)
var safeArtifactMarkerID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// StripArtifactMarkers removes UI-only placement markers before history leaves
// the server. The UI associates markers only with the artifacts persisted on
// the same assistant message; markers are never model instructions.
func StripArtifactMarkers(content string) string {
	if !foxxycodeFileMarker.MatchString(content) {
		return content
	}
	return strings.TrimSpace(WithoutArtifactMarkers(content))
}

// WithoutArtifactMarkers removes UI placements without normalizing surrounding
// whitespace, which may carry Markdown indentation in a document export.
func WithoutArtifactMarkers(content string) string {
	return foxxycodeFileMarker.ReplaceAllString(content, "")
}

// StripAssistantContent is StripArtifactMarkers for the text of an assistant
// message that may stand at the join of a truncated message and its
// continuation: whitespace at the start of the text is kept when keepStart is
// set (the message goes on from a truncated one) and at the end when keepEnd is
// set (the message is itself truncated), since that whitespace is part of one
// text that is joined with nothing between. A text of nothing but whitespace
// is nothing.
func StripAssistantContent(content string, keepStart, keepEnd bool) string {
	s := foxxycodeFileMarker.ReplaceAllString(content, "")
	core := strings.TrimSpace(s)
	if core == "" {
		return ""
	}
	if keepStart {
		core = s[:len(s)-len(strings.TrimLeftFunc(s, unicode.IsSpace))] + core
	}
	if keepEnd {
		core += s[len(strings.TrimRightFunc(s, unicode.IsSpace)):]
	}
	return core
}

// FollowsTruncated says whether an assistant message appended after msgs goes
// on from a truncated one: the last message that says anything is an assistant
// message marked Truncated. An assistant message with no text and no tool call
// is not in the way, a step that came back empty having nothing to join.
func FollowsTruncated(msgs []llm.Message) bool {
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m.Role == llm.RoleAssistant && strings.TrimSpace(m.Content) == "" && len(m.ToolCalls) == 0 {
			continue
		}
		return m.Role == llm.RoleAssistant && m.Truncated
	}
	return false
}

// ContinuedAnswer returns the text of msgs[i], an assistant message, with the
// truncated messages it goes on from in front of it: the whole answer the
// reader watched stream in when the output limit cut it off and the model went
// on, where the transcript holds it as several messages. The parts are joined
// as stored, with nothing between, and an empty step between two of them is
// passed over as FollowsTruncated passes it. A message that goes on from
// nothing is returned as it is.
func ContinuedAnswer(msgs []llm.Message, i int) string {
	text := msgs[i].Content
	for j := i - 1; j >= 0; j-- {
		m := msgs[j]
		if m.Role == llm.RoleAssistant && strings.TrimSpace(m.Content) == "" && len(m.ToolCalls) == 0 {
			continue
		}
		if m.Role != llm.RoleAssistant || !m.Truncated || len(m.ToolCalls) > 0 {
			break
		}
		text = m.Content + text
	}
	return text
}

// ArtifactMarkers renders placement markers for already-verified artifact
// associations. Callers must never pass client or model-supplied ids here.
func ArtifactMarkers(artifacts []llm.Artifact) string {
	markers := make([]string, 0, len(artifacts))
	for _, artifact := range artifacts {
		if safeArtifactMarkerID.MatchString(artifact.ID) {
			markers = append(markers, `<foxxycode_file id="`+artifact.ID+`"/>`)
		}
	}
	return strings.Join(markers, "\n")
}

// HasInterruptedAnswer reports whether a continued reply still has an
// open fragment. It may have to receive file markers before the next tool.
func (s *State) HasInterruptedAnswer() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.interruptedAnswerIndex() >= 0
}

// The caller holds s.mu.
func (s *State) interruptedAnswerIndex() int {
	for i := len(s.Messages) - 1; i >= 0; i-- {
		msg := &s.Messages[i]
		// A continuation may have called a tool without producing text.
		// Look past that exchange, but never past a new prompt or answer.
		if msg.Role == llm.RoleTool || (msg.Role == llm.RoleUser && msg.FollowUp) {
			continue
		}
		if msg.Role != llm.RoleAssistant {
			break
		}
		if strings.TrimSpace(msg.Content) == "" {
			continue
		}
		if !msg.Truncated || len(msg.ToolCalls) != 0 {
			break
		}
		return i
	}
	return -1
}

// FinishInterruptedAnswer closes the last fragment when the turn ends or
// a continuation starts a tool call without supplying more answer text.
// It returns the new placements for the live stream exactly once.
func (s *State) FinishInterruptedAnswer() string {
	s.mu.Lock()
	i := s.interruptedAnswerIndex()
	if i < 0 {
		s.mu.Unlock()
		return ""
	}
	msg := &s.Messages[i]
	msg.Truncated = false
	placePendingArtifacts(s.Messages[:i], msg)
	markers := ArtifactMarkers(msg.Artifacts)
	s.markMessagesEdited()
	s.mu.Unlock()
	s.touchPersist()
	return markers
}

// AssistantSegments keeps the streaming order when file placements were added
// after the segment ledger was sealed. Also used for older saved histories.
// If a model marker was removed (possibly across runs), fall back to the
// authoritative content and reasoning rather than replaying stale text.
func AssistantSegments(m llm.Message) []llm.MessageSegment {
	if m.Role != llm.RoleAssistant || len(m.Segments) == 0 {
		return m.Segments
	}
	var text strings.Builder
	for _, seg := range m.Segments {
		if seg.Kind == llm.SegmentKindContent {
			text.WriteString(seg.Text)
		}
	}
	if text.String() == m.Content {
		return m.Segments
	}
	markers := ArtifactMarkers(m.Artifacts)
	suffix := "\n\n" + markers
	if markers == "" || !strings.HasSuffix(m.Content, suffix) {
		return nil
	}
	body := strings.TrimSuffix(m.Content, suffix)
	original := strings.TrimRightFunc(text.String(), unicode.IsSpace)
	// Older histories trimmed both ends when appending the markers.
	trimStart := body != original
	if trimStart && body != strings.TrimLeftFunc(original, unicode.IsSpace) {
		return nil
	}
	out := append([]llm.MessageSegment(nil), m.Segments...)
	if trimStart {
		for i := range out {
			if out[i].Kind == llm.SegmentKindContent {
				out[i].Text = strings.TrimLeftFunc(out[i].Text, unicode.IsSpace)
				if out[i].Text != "" {
					break
				}
			}
		}
	}
	for i := len(out) - 1; i >= 0; i-- {
		if out[i].Kind == llm.SegmentKindContent {
			out[i].Text = strings.TrimRightFunc(out[i].Text, unicode.IsSpace)
			if out[i].Text != "" {
				break
			}
		}
	}
	return append(out, llm.MessageSegment{Kind: llm.SegmentKindContent, Text: suffix})
}

func placePendingArtifacts(msgs []llm.Message, assistant *llm.Message) {
	if assistant.Role != llm.RoleAssistant {
		return
	}
	// A direct client echoes the exact text accompanying a signed tool call.
	// Trimming either end would break the history match on the next request.
	signedCall := len(assistant.ToolCalls) != 0 && assistant.ReasoningSignature != ""
	if signedCall && strings.TrimSpace(assistant.Content) == "" {
		return
	}
	if len(assistant.Segments) != 0 {
		defer func() { assistant.Segments = AssistantSegments(*assistant) }()
	}
	if foxxycodeFileMarker.MatchString(assistant.Content) || strings.TrimSpace(assistant.Content) == "" {
		assistant.Content = StripAssistantContent(assistant.Content, signedCall || FollowsTruncated(msgs), signedCall || assistant.Truncated)
	}
	// A truncated text and the message that goes on from it are one text,
	// joined with nothing between, so markers after it would stand inside that
	// text. A truncated message takes none: the message that completes the
	// answer takes them.
	// Appending a placement would add separators and trim the signed
	// text on replay. Leave these files pending for the next answer.
	if signedCall || assistant.Content == "" || assistant.Truncated {
		return
	}
	// A stopped turn can leave tool results with no final text. Never
	// attach those files to an unrelated answer in the next turn.
	if start, ok := OpeningPromptIndex(msgs); ok {
		msgs = msgs[start:]
	}
	placed := make(map[string]struct{})
	for _, msg := range msgs {
		if msg.Role != llm.RoleAssistant {
			continue
		}
		for _, artifact := range msg.Artifacts {
			if artifact.ID != "" {
				placed[artifact.ID] = struct{}{}
			}
		}
	}
	for _, artifact := range assistant.Artifacts {
		if artifact.ID != "" {
			placed[artifact.ID] = struct{}{}
		}
	}
	var pending []llm.Artifact
	for _, msg := range msgs {
		if msg.Role != llm.RoleTool {
			continue
		}
		for _, artifact := range msg.Artifacts {
			if artifact.ID == "" {
				continue
			}
			if _, ok := placed[artifact.ID]; ok {
				continue
			}
			placed[artifact.ID] = struct{}{}
			pending = append(pending, artifact)
		}
	}
	if len(pending) == 0 {
		return
	}
	assistant.Artifacts = append(assistant.Artifacts, pending...)
	assistant.Content = strings.TrimRightFunc(assistant.Content, unicode.IsSpace) + "\n\n" + ArtifactMarkers(pending)
}
