package session

import (
	"context"
	"sync"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
)

type replayCaptureSender struct {
	mu  sync.Mutex
	ups []interface{}
}

func (c *replayCaptureSender) SendSessionUpdate(_ string, u interface{}) error {
	c.mu.Lock()
	c.ups = append(c.ups, u)
	c.mu.Unlock()
	return nil
}

func (c *replayCaptureSender) RequestPermission(context.Context, acp.PermissionRequestParams) (*acp.PermissionResult, error) {
	return &acp.PermissionResult{Outcome: "allow"}, nil
}

func (c *replayCaptureSender) RequestQuestion(context.Context, acp.QuestionRequestParams) (*acp.QuestionResult, error) {
	return &acp.QuestionResult{}, nil
}

// A reopened ACP session replays its transcript; a todo card only keeps its
// plan rows when the replayed tool_call_update carries the persisted snapshot.
func TestReplayConversationAttachesTodoPlanMetaFromToolCallMeta(t *testing.T) {
	sd := t.TempDir()
	snapshot := []acp.PlanEntry{
		{Content: "first", Status: "completed"},
		{Content: "second", Status: "pending"},
	}
	if err := MarkToolCallStarted(sd, "todo-1", "foxxycode_todo_item_update", "todo", "in_progress"); err != nil {
		t.Fatalf("MarkToolCallStarted: %v", err)
	}
	if err := WriteToolCallPlanSnapshot(sd, "todo-1", snapshot); err != nil {
		t.Fatalf("WriteToolCallPlanSnapshot: %v", err)
	}
	if err := MarkToolCallFinished(sd, "todo-1", "foxxycode_todo_item_update", "todo", "completed"); err != nil {
		t.Fatalf("MarkToolCallFinished: %v", err)
	}
	if err := MarkToolCallStarted(sd, "grep-1", "grep", "tool", "in_progress"); err != nil {
		t.Fatalf("MarkToolCallStarted grep: %v", err)
	}
	if err := MarkToolCallFinished(sd, "grep-1", "grep", "tool", "completed"); err != nil {
		t.Fatalf("MarkToolCallFinished grep: %v", err)
	}
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "plan it"},
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "todo-1", Name: "foxxycode_todo_item_update", InputJSON: `{"index":0,"status":"completed"}`}}},
		{Role: llm.RoleTool, ToolCallID: "todo-1", Content: "updated item 0"},
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "grep-1", Name: "grep", InputJSON: `{"pattern":"x"}`}}},
		{Role: llm.RoleTool, ToolCallID: "grep-1", Content: "no matches"},
	}

	sender := &replayCaptureSender{}
	m := &Manager{server: sender}
	if err := m.replayConversation("sess_replay_todo", msgs, sd); err != nil {
		t.Fatalf("replayConversation: %v", err)
	}

	var todoUpdate, grepUpdate *acp.ToolCallStatusUpdate
	for _, u := range sender.ups {
		upd, ok := u.(acp.ToolCallStatusUpdate)
		if !ok {
			continue
		}
		switch upd.ToolCallID {
		case "todo-1":
			todoUpdate = &upd
		case "grep-1":
			grepUpdate = &upd
		}
	}
	if todoUpdate == nil || grepUpdate == nil {
		t.Fatalf("missing replayed tool_call_update: todo=%v grep=%v", todoUpdate, grepUpdate)
	}
	fox, _ := todoUpdate.Meta["foxxycode"].(map[string]interface{})
	got, _ := fox["todoPlan"].([]acp.PlanEntry)
	if len(got) != 2 || got[1].Content != "second" {
		t.Fatalf("replayed todoPlan = %#v (meta %+v)", fox["todoPlan"], todoUpdate.Meta)
	}
	if fox, _ := grepUpdate.Meta["foxxycode"].(map[string]interface{}); fox != nil {
		if _, has := fox["todoPlan"]; has {
			t.Fatalf("grep update must not carry todoPlan: %+v", fox)
		}
	}
}

func TestReplayConversationDistinguishesSteerFromDeferredPrompt(t *testing.T) {
	sender := &replayCaptureSender{}
	m := &Manager{server: sender}
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "first"},
		{Role: llm.RoleUser, Queued: true, FollowUp: true, Content: "steer"},
		{Role: llm.RoleUser, Queued: true, Content: "next"},
	}
	if err := m.replayConversation("sess_follow", msgs, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if len(sender.ups) != len(msgs) {
		t.Fatal(sender.ups)
	}
	for i, u := range sender.ups {
		chunk, ok := u.(acp.MessageChunkUpdate)
		if !ok || chunk.FollowUp != msgs[i].FollowUp {
			t.Fatalf("frame %d: %+v", i, u)
		}
	}
}

func TestReplayUsesOriginalAttachmentName(t *testing.T) {
	sender := &replayCaptureSender{}
	m := &Manager{server: sender}
	msg := llm.Message{Role: llm.RoleUser, Content: "hello\n<foxxycode_session_assets>\n- /a/photo (1)\n- /a/saved (name (copy))\n</foxxycode_session_assets>",
		ImageParts: []llm.ImagePart{{FilePath: "/a/photo (1)", Name: "photo (1)"}, {FilePath: "/a/saved", Name: "name (copy)"}}}
	if err := m.replayConversation("sess_assets", []llm.Message{msg}, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if len(sender.ups) != 1 {
		t.Fatal(sender.ups)
	}
	frame, ok := sender.ups[0].(acp.MessageChunkUpdate)
	if !ok || frame.Content.Text != "[file: photo (1)] [file: name (copy)] hello" {
		t.Fatalf("replayed %+v", frame)
	}
}

func TestReplayInterruptedAnswerBeforeSilentTool(t *testing.T) {
	var st State
	st.AddMessage(llm.Message{Role: llm.RoleUser, Content: "start"})
	st.AddMessage(llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "one", Name: "share_file"}}})
	st.AddMessage(sharedBy("one", markerA))
	st.AddMessage(llm.Message{Role: llm.RoleAssistant, Content: "partial", Truncated: true})
	st.AddMessage(llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "two", Name: "share_file"}}})
	st.AddMessage(sharedBy("two", markerB))
	live := st.FinishInterruptedAnswer()
	sender := &replayCaptureSender{}
	m := &Manager{server: sender}
	if err := m.replayConversation("sess_interrupted", st.GetMessages(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	var answer string
	for _, update := range sender.ups {
		switch u := update.(type) {
		case acp.MessageChunkUpdate:
			if u.SessionUpdate == acp.UpdateTypeAgentMessageChunk {
				answer += u.Content.Text
			}
		case acp.ToolCallUpdate:
			if u.ToolCallID == "two" && answer != "partial\n\n"+live {
				t.Fatalf("before second tool: %q", answer)
			}
		}
	}
	if answer != "partial\n\n"+ArtifactMarkers([]llm.Artifact{markerA}) {
		t.Fatalf("replayed %q", answer)
	}
}

func TestSummaryReplayKeepsQuotedAssetBlocks(t *testing.T) {
	sender := &replayCaptureSender{}
	m := &Manager{server: sender}
	const quote = "Example\n<foxxycode_session_assets>\n- /a/b.jpg\n</foxxycode_session_assets>"
	for _, msg := range []llm.Message{NewCompactionSummaryMessage(quote, "model"), NewInTurnCompactionSummaryMessage("prompt", quote, "model")} {
		sender.ups = nil
		if err := m.replayConversation("sess_summary", []llm.Message{msg}, t.TempDir()); err != nil {
			t.Fatal(err)
		}
		if len(sender.ups) != 2 {
			t.Fatal(sender.ups)
		}
		chunk, ok := sender.ups[1].(acp.MessageChunkUpdate)
		if !ok || chunk.Content.Text != SummaryReplayText(msg.Content) {
			t.Fatalf("summary changed: %+v", sender.ups)
		}
	}
}

func TestConfigReloadSkipsReplacedSession(t *testing.T) {
	sender := &replayCaptureSender{}
	m := &Manager{server: sender, sessions: map[string]*State{
		"a": {ID: "a", Mode: ModeAgent},
		"b": {ID: "b", Mode: ModeAgent},
	}}
	m.cfgAt.Store(&config.Config{})
	var seen []acp.SessionSettings
	m.AddSessionSettingsObserver(func(u acp.SessionSettingsUpdate) {
		seen = append(seen, u.Settings)
		if len(seen) != 1 {
			return
		}
		id := "a"
		if u.Settings.SessionID == id {
			id = "b"
		}
		reopened := &State{ID: id, Mode: ModeAsk}
		m.mu.Lock()
		m.sessions[id] = reopened
		m.mu.Unlock()
		m.PublishSessionSettings(id, reopened, "", "new")
	})
	m.republishSessionSettings()
	if len(seen) != 2 || seen[1].Mode != "ask" || seen[1].Version <= seen[0].Version {
		t.Fatalf("replaced session published stale settings: %+v", seen)
	}
	options := 0
	for _, up := range sender.ups {
		if _, ok := up.(acp.ConfigOptionUpdate); ok {
			options++
		}
	}
	if options != 1 {
		t.Fatalf("sent %d option updates, want only the live session", options)
	}
}
