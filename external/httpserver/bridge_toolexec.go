//go:build http

package httpserver

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/session"
	toolfs "github.com/hijera/foxxycode-agent/internal/tools/fs"
)

// ExecuteToolCall implements acp.ToolExecutor: offers the call to connected
// IDE clients as a tool_execute event on /foxxycode/ide/events and waits for
// POST /foxxycode/ide/tool-result. Returns not_handled when no client declared
// the tool, so the agent runs the call locally.
func (s *Sender) ExecuteToolCall(ctx context.Context, req acp.ToolExecutionRequest) (acp.ToolExecutionResult, error) {
	notHandled := acp.ToolExecutionResult{Status: acp.ToolExecNotHandled}
	sid := strings.TrimSpace(req.SessionID)
	tcid := strings.TrimSpace(req.ToolCallID)
	name := strings.TrimSpace(req.ToolName)
	if sid == "" || tcid == "" || name == "" {
		return notHandled, fmt.Errorf("sessionId, toolCallId and toolName are required")
	}
	if err := ctx.Err(); err != nil {
		return acp.ToolExecutionResult{Status: acp.ToolExecHandled, Err: "cancelled before IDE dispatch"}, err
	}
	// A session that switched to another workspace (a worktree) must not have a
	// client attached to this checkout execute its calls: the paths would land in
	// the wrong tree. The session's cwd travels with the request for exactly this
	// comparison and for the client's own relative-path resolution.
	s.mu.Lock()
	cwd := s.cwd
	sd := s.sessionDir
	s.mu.Unlock()
	if reqCwd := strings.TrimSpace(req.Cwd); reqCwd != "" && !session.SameWorkspacePath(reqCwd, cwd) {
		return notHandled, nil
	}
	if !ideEvents.HandlesTool(name, cwd) {
		return notHandled, nil
	}
	nonce, err := newIDENonce()
	if err != nil {
		return notHandled, err
	}
	// Registered before dispatch, so a result that arrives the instant a
	// client learns of the request already has somewhere to land.
	ch := registerToolExecWait(tcid, nonce)
	defer unregisterToolExecWait(tcid, ch)

	ev := ideEvent{
		Type:       "tool_execute",
		ToolCallID: tcid,
		SessionID:  sid,
		ToolName:   name,
		ArgsJSON:   req.ArgsJSON,
		Nonce:      nonce,
		Cwd:        cwd,
	}
	// The agent's answer window travels with the request. A client must not start
	// work after it expires; the agent will report an unknown outcome rather than
	// repeat a call that may already have run.
	if dl, ok := ctx.Deadline(); ok {
		ev.Deadline = dl.UnixMilli()
	}
	// Filesystem write tools carry the resolved diff, so the client applies
	// exactly what the local write would have produced (and can refuse on a
	// buffer that no longer matches `before`).
	preview := req.Preview
	if preview == nil {
		// Direct senders may not have computed an agent-side preview.
		path, before, after, ok, err := toolfs.EditPreview(name, req.ArgsJSON, cwd, sd)
		if err != nil {
			return notHandled, nil
		}
		if ok {
			preview = &acp.ToolEditPreview{Path: path, Before: before, After: after}
		}
	}
	if preview != nil {
		if !utf8.Valid(preview.Before) || !utf8.Valid(preview.After) {
			return notHandled, nil
		}
		ev.Path = preview.Path
		ev.Before = string(preview.Before)
		ev.After = string(preview.After)
	}
	if err := ctx.Err(); err != nil {
		return acp.ToolExecutionResult{Status: acp.ToolExecHandled, Err: "cancelled before IDE dispatch"}, err
	}
	if !ideEvents.DispatchTool(ev) {
		return notHandled, nil
	}

	select {
	case res := <-ch:
		return res, nil
	case <-ctx.Done():
		if res, ok := cancelToolExecWait(tcid, ch); ok {
			return res, nil
		}
		res := acp.ToolExecutionResult{
			Status: acp.ToolExecHandled,
			Err:    "IDE execution outcome is unknown after " + ctx.Err().Error() + "; inspect the command or file effect before retrying",
		}
		return res, ctx.Err()
	}
}
