package agent

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/tooling"
	"github.com/hijera/foxxycode-agent/internal/tools"
	toolfs "github.com/hijera/foxxycode-agent/internal/tools/fs"
)

// toolDelegateTimeout bounds how long the agent waits for a delegated result.
// After delivery an expired wait has an unknown outcome and is never repeated
// locally; the model must inspect the effect before deciding whether to retry.
const toolDelegateTimeout = 60 * time.Second

func delegableTool(name string) bool {
	switch name {
	case "read", "write", "edit", "apply_patch", "plan_write", "mkdir", "rm", "mv", "touch", "run_command":
		return true
	}
	// MCP tools are explicit external capabilities; runtime-owned tools such as
	// todos, questions, background tasks and session configuration stay local.
	return strings.Contains(name, "__")
}

// tryDelegateToolCall offers a tool call to a connected client (an IDE plugin
// executing it through the editor). handled is false when the call must run
// locally: no delegate on this surface, the client declined the call, or the
// delegate failed before taking it. A turn cancelled while the delegate was
// deciding is not a fallback - the call ends cancelled like any other.
func (a *Agent) tryDelegateToolCall(ctx context.Context, tc llm.ToolCall, env *tooling.Env, sessionID string) (handled bool, result string, err error) {
	ex, ok := a.server.(acp.ToolExecutor)
	if !ok || ex == nil {
		return false, "", nil
	}
	// A subagent's calls stay local: its transcript is private to the run and
	// the surface of the parent must not execute work named by the child.
	if a.subagent != nil || !delegableTool(tc.Name) {
		return false, "", nil
	}
	if err := ctx.Err(); err != nil {
		return true, "", err
	}
	// The edit preview is computed before the client runs the call: afterwards
	// the disk may already hold the new content and the transforms would read
	// it as their input. On success it stands in for the notifyFileEdit the
	// executing tool would have fired, so the transcript row and the
	// edit_applied event are the same either way.
	cwd := ""
	sessionDir := ""
	if env != nil {
		cwd = env.CWD
		sessionDir = env.SessionDir
	}
	absPath, before, after, isEdit, previewErr := toolfs.EditPreview(tc.Name, tc.InputJSON, cwd, sessionDir)
	if previewErr != nil {
		return false, "", nil
	}
	if err := ctx.Err(); err != nil {
		return true, "", err
	}

	dctx, cancel := context.WithTimeout(ctx, toolDelegateTimeout)
	defer cancel()
	res, derr := ex.ExecuteToolCall(dctx, acp.ToolExecutionRequest{
		SessionID:  sessionID,
		ToolCallID: strings.TrimSpace(tc.ID),
		ToolName:   tc.Name,
		ArgsJSON:   tc.InputJSON,
		Cwd:        cwd,
	})
	if derr != nil {
		if res.Status == acp.ToolExecHandled {
			if strings.TrimSpace(res.Err) != "" {
				return true, "", errors.New(res.Err)
			}
			return true, "", derr
		}
		if ctx.Err() != nil {
			return true, "", ctx.Err()
		}
		return false, "", nil
	}
	if res.Status != acp.ToolExecHandled {
		if ctx.Err() != nil {
			return true, "", ctx.Err()
		}
		return false, "", nil
	}
	if strings.TrimSpace(res.Err) != "" {
		return true, "", errors.New(res.Err)
	}
	// The bookkeeping the local tools leave behind: a filesystem write fires
	// OnFileEdit (the transcript row and edit_applied), a plan write records
	// the plan document and its update. Everything else has none.
	switch tc.Name {
	case "write", "edit", "apply_patch":
		if isEdit {
			toolfs.NotifyFileEdit(env, tc.Name, absPath, before, after)
		}
	case "plan_write":
		tools.NotifyPlanWrite(env, tc.InputJSON)
	}
	return true, res.Output, nil
}
