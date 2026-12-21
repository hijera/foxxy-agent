package session

import (
	"strings"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/mention"
)

func (m *Manager) replayConversation(sessionID string, msgs []llm.Message, sessionDir string) error {
	sender := m.currentSender()
	if sender == nil {
		return nil
	}

	for i := 0; i < len(msgs); i++ {
		msg := msgs[i]

		// Messages superseded by auto-compaction are kept on disk but not re-rendered on reload.
		if msg.Compacted {
			continue
		}
		// Summaries use the user role for the provider. On replay they are
		// agent output. An in-turn summary repeats the original request.
		if msg.CompactionSummary {
			_ = sender.SendSessionUpdate(sessionID, acp.CompactionUpdate{
				SessionUpdate: acp.UpdateTypeCompaction,
				Phase:         acp.CompactionPhaseDone,
			})
			if text := strings.TrimSpace(SummaryReplayText(msg.Content)); text != "" {
				_ = sender.SendSessionUpdate(sessionID, acp.MessageChunkUpdate{
					SessionUpdate: "agent_message_chunk",
					Content:       acp.ContentBlock{Type: acp.ContentTypeText, Text: text},
				})
			}
			continue
		}

		switch msg.Role {
		case llm.RoleUser:
			// A woken turn's first message was not typed by anybody: it is
			// replayed as the wake it stands for, so a client shows what it
			// showed live - nothing, or a one-line note - instead of a
			// message from the user.
			if msg.BackgroundWake != nil {
				_ = sender.SendSessionUpdate(sessionID, BackgroundWakeUpdate(msg.BackgroundWake))
				continue
			}
			// A goal turn's first message is the supervisor's, not the
			// operator's: replayed as the row it was live.
			if msg.GoalTurn != nil {
				_ = m.server.SendSessionUpdate(sessionID, GoalTurnUpdate(msg.GoalTurn))
				continue
			}
			// The attachments a message was sent with ride in its content;
			// a client shows the mentions that brought them, not their bodies
			// (mention.ForDisplay, the web UI's stripFoxxyCodeAttachments twin),
			// and the files saved with it as [image #N] or [file: name], since
			// a text surface cannot show the picture (UserMessageText).
			content := userMessageText(msg.Content, msg.ImageParts)
			if content != "" {
				_ = sender.SendSessionUpdate(sessionID, acp.MessageChunkUpdate{
					SessionUpdate: "user_message_chunk",
					FollowUp:      msg.FollowUp,
					Content:       acp.ContentBlock{Type: acp.ContentTypeText, Text: content},
				})
			}

		case llm.RoleAssistant:
			if strings.TrimSpace(msg.Content) != "" {
				_ = sender.SendSessionUpdate(sessionID, acp.MessageChunkUpdate{
					SessionUpdate: "agent_message_chunk",
					Content:       acp.ContentBlock{Type: acp.ContentTypeText, Text: msg.Content},
				})
			}
			for _, tc := range msg.ToolCalls {
				_ = sender.SendSessionUpdate(sessionID, acp.ToolCallUpdate{
					SessionUpdate: acp.UpdateTypeToolCall,
					ToolCallID:    tc.ID,
					Title:         tc.Name,
					Kind:          ToolKind(tc.Name),
					Status:        "pending",
				})
			}
			for k := range msg.ToolCalls {
				tc := msg.ToolCalls[k]
				if i+1 >= len(msgs) || msgs[i+1].Role != llm.RoleTool {
					break
				}
				tm := msgs[i+1]
				i++
				display, pmeta := PreviewToolResultForSessionUpdate(tc.Name, tm.Content)
				pmeta = attachReplayTodoPlan(sessionDir, tm.ToolCallID, pmeta)
				var content []acp.ToolCallResultItem
				if display != "" {
					content = []acp.ToolCallResultItem{
						{Type: "content", Content: acp.ContentBlock{Type: acp.ContentTypeText, Text: display}},
					}
				}
				_ = sender.SendSessionUpdate(sessionID, acp.ToolCallStatusUpdate{
					SessionUpdate: acp.UpdateTypeToolCallUpdate,
					ToolCallID:    tm.ToolCallID,
					Status:        "completed",
					Content:       content,
					Meta:          pmeta,
				})
			}

		case llm.RoleTool:
			toolName := ""
			var planSnapshot []acp.PlanEntry
			if sd := strings.TrimSpace(sessionDir); sd != "" {
				if meta, err := ReadToolCallMeta(sd, msg.ToolCallID); err == nil && meta != nil {
					toolName = meta.Name
					planSnapshot = meta.PlanSnapshot
				}
			}
			display, pmeta := PreviewToolResultForSessionUpdate(toolName, msg.Content)
			pmeta = AttachTodoPlanMeta(pmeta, planSnapshot)
			var content []acp.ToolCallResultItem
			if display != "" {
				content = []acp.ToolCallResultItem{
					{Type: "content", Content: acp.ContentBlock{Type: acp.ContentTypeText, Text: display}},
				}
			}
			_ = sender.SendSessionUpdate(sessionID, acp.ToolCallStatusUpdate{
				SessionUpdate: acp.UpdateTypeToolCallUpdate,
				ToolCallID:    msg.ToolCallID,
				Status:        "completed",
				Content:       content,
				Meta:          pmeta,
			})

		default:
			continue
		}
	}

	return nil
}

// attachReplayTodoPlan adds the persisted plan snapshot of a todo tool call to the
// replayed tool_call_update meta, so a reopened session renders the same card the
// live turn did.
func attachReplayTodoPlan(sessionDir, toolCallID string, meta map[string]interface{}) map[string]interface{} {
	sd := strings.TrimSpace(sessionDir)
	if sd == "" || strings.TrimSpace(toolCallID) == "" {
		return meta
	}
	tcMeta, err := ReadToolCallMeta(sd, toolCallID)
	if err != nil || tcMeta == nil {
		return meta
	}
	return AttachTodoPlanMeta(meta, tcMeta.PlanSnapshot)
}

// UserMessageDisplayText is what a surface shows for the content of a user
// message: its attachments collapsed to the mentions that brought them
// (mention.ForDisplay) and the note of the files saved with the session's
// assets left out. It is the twin of the web UI's
// stripFoxxyCodeAttachmentsForUserDisplay.
func UserMessageDisplayText(content string) string {
	text, _ := displayPrompt(content)
	return text
}

// Collapse mentions before looking for asset notes. Their CDATA may
// contain examples of the same tags as the enclosing prompt.
func displayPrompt(content string) (text, withAssets string) {
	withAssets = mention.ForDisplay(content)
	return strings.TrimSpace(StripContextBlocks(withAssets, TagSessionAssets)), withAssets
}
