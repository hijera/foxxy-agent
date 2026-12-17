package idehost

import (
	"strings"
	"sync"

	"github.com/hijera/foxxycode-agent/internal/workpath"
)

// Event is one structured edit event delivered to native editor clients (e.g. the
// IntelliJ plugin) over the /foxxycode/ide/events stream.
type Event struct {
	// "edit_proposed" | "edit_applied" | "open_file" | "reveal_file" | "open_diff" | "tool_execute".
	// open_file opens the path in the editor; reveal_file selects it in the OS
	// file manager, which is what a downloaded PDF or DOCX needs. tool_execute
	// asks the client to execute a tool call (see ArgsJSON/Nonce) and answer on
	// POST /foxxycode/ide/tool-result.
	Type       string `json:"type"`
	ToolCallID string `json:"toolCallId,omitempty"`
	SessionID  string `json:"sessionId,omitempty"`
	Path       string `json:"path"` // absolute path
	Before     string `json:"before"`
	After      string `json:"after"`
	// ToolName, ArgsJSON and Nonce are set on tool_execute only: which tool
	// the model called (built-in or MCP name), the effective arguments after
	// PreToolUse rewrites, and the token its result must echo. Cwd is the session
	// workspace the call runs in. Deadline is the epoch-ms moment after which the
	// client must not start work; a dispatched call whose outcome is unknown is
	// never repeated locally.
	ToolName string `json:"tool,omitempty"`
	ArgsJSON string `json:"args,omitempty"`
	Nonce    string `json:"nonce,omitempty"`
	Cwd      string `json:"cwd,omitempty"`
	Deadline int64  `json:"deadline,omitempty"`
}

type subscription struct {
	handles   map[string]struct{}
	workspace string
}

// Hub broadcasts edit notifications and routes tool execution to one capable
// client in the same workspace. Subscribers that fall behind never block the agent.
type Hub struct {
	mu   sync.Mutex
	subs map[chan Event]subscription
}

// NewHub creates an independent host event stream.
func NewHub() *Hub { return &Hub{subs: make(map[chan Event]subscription)} }

// Subscribe registers a subscriber that declares no tool executions.
func (h *Hub) Subscribe() chan Event { return h.SubscribeHandled(nil) }

// SubscribeHandled registers a subscriber that can execute the named tool
// calls through the editor. Names are matched exactly as the model called the
// tool, so MCP names ("server__tool") work. The optional workspace is required
// before a nonempty-call workspace can be routed to this subscriber.
func (h *Hub) SubscribeHandled(handles []string, workspace ...string) chan Event {
	set := make(map[string]struct{}, len(handles))
	for _, name := range handles {
		if name = strings.TrimSpace(name); name != "" {
			set[name] = struct{}{}
		}
	}
	ws := ""
	if len(workspace) > 0 {
		ws = strings.TrimSpace(workspace[0])
	}
	ch := make(chan Event, 64)
	h.mu.Lock()
	h.subs[ch] = subscription{handles: set, workspace: ws}
	h.mu.Unlock()
	return ch
}

func workspaceMatches(subscriber, event string) bool {
	if event == "" {
		return subscriber == ""
	}
	return subscriber != "" && workpath.Same(subscriber, event)
}

// HandlesTool reports whether a connected client in this workspace declared
// itself able to execute the named tool call.
func (h *Hub) HandlesTool(name string, workspace ...string) bool {
	cwd := ""
	if len(workspace) > 0 {
		cwd = workspace[0]
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, sub := range h.subs {
		if !workspaceMatches(sub.workspace, cwd) {
			continue
		}
		if _, all := sub.handles["*"]; all {
			return true
		}
		if _, ok := sub.handles[name]; ok {
			return true
		}
	}
	return false
}

func (h *Hub) Unsubscribe(ch chan Event) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

// DispatchTool sends an execution request to exactly one capable subscriber in
// the event workspace. Selection and delivery share the subscription lock, so a
// disconnected client cannot be selected. Full queues are skipped; false means
// nothing was sent and the caller can fall back immediately. Other clients never
// learn the nonce.
func (h *Hub) DispatchTool(ev Event) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch, sub := range h.subs {
		if !workspaceMatches(sub.workspace, ev.Cwd) {
			continue
		}
		_, all := sub.handles["*"]
		_, named := sub.handles[ev.ToolName]
		if !all && !named {
			continue
		}
		select {
		case ch <- ev:
			return true
		default:
		}
	}
	return false
}

func (h *Hub) Broadcast(ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- ev:
		default: // drop for slow subscribers
		}
	}
}

// HasSubscribers reports whether any IDE client is connected. Used to avoid computing
// diff previews when nobody is listening.
func (h *Hub) HasSubscribers() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs) > 0
}
