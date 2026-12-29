package agent

import (
	"strings"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// readQueuedMessages folds the follow-ups written during this turn into the
// conversation and reports whether there were any.
//
// A queued message becomes an ordinary user message: appended to the slice the
// next request is built from, added to the transcript (so the answer that
// follows has a visible cause, and a compaction rebuild keeps it), and sent to
// the clients watching as the message itself, so it appears in the conversation
// where it was read.
//
// The shorter queue is not announced from here. The drain is a change like any
// other, and the session announces it through the notifier the manager
// installed, so every client of a shared session hears about it with the same
// payload and the same version - not only whoever is reading this turn.
func (a *Agent) readQueuedMessages(messages *[]llm.Message) (bool, error) {
	queued := a.state.ReserveQueuedMessages()
	if len(queued) == 0 {
		return false, nil
	}
	sessionID := a.state.GetID()
	for i, q := range queued {
		images, droppedNote, saveErr := session.PrepareQueuedFiles(a.cfg, a.state.EffectiveModelID(a.cfg), a.state.GetPersistedSessionDir(), q)
		if droppedNote != "" {
			a.log.Warn("queued images dropped for a model that takes none", "session_id", sessionID, "images", len(q.ImageParts))
		}
		if saveErr != nil {
			a.log.Warn("save queued files to assets", "error", saveErr)
			a.state.DeferUnreadMessages(queued[i:])
			return false, session.ErrQueuedAttachmentSave
		}
		content := a.resolveQueuedMessage(q.Text, q.Lang)
		if note := filePathsNote(images); note != "" {
			content += "\n\n" + note
		}
		if droppedNote != "" {
			if strings.TrimSpace(content) == "" {
				content = droppedNote
			} else {
				content += "\n\n" + droppedNote
			}
		}
		// The follow-up's own mentions resolve now, as it enters the
		// conversation, and ride in its message (mentions.go).
		msg := llm.Message{
			Role:       llm.RoleUser,
			Content:    content,
			ImageParts: images,
			CreatedAt:  time.Now().UTC().Format(time.RFC3339),
			FollowUp:   true,
			Queued:     true,
		}
		*messages = append(*messages, msg)
		// The frame goes out before the message is persisted, like every other
		// frame a message describes: a client that reloads between the two reads
		// the message in the transcript and is not replayed the frame on top of it.
		_ = a.server.SendSessionUpdate(sessionID, acp.MessageChunkUpdate{
			SessionUpdate: acp.UpdateTypeUserMessageChunk,
			FollowUp:      msg.FollowUp,
			Content:       acp.ContentBlock{Type: acp.ContentTypeText, Text: content},
		})
		a.state.AddMessage(msg)
		a.state.CommitQueuedMessages(1)
	}
	a.log.Info("read queued messages", "session_id", sessionID, "messages", len(queued))
	a.refreshConversationContextUsage(true)
	return true, nil
}
