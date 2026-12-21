package agent

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
	"github.com/hijera/foxxycode-agent/internal/skills"
	"github.com/hijera/foxxycode-agent/internal/tools"
)

func TestOutputLimitAfterEmptyReplayUsesRemainingStep(t *testing.T) {
	p := &outputLimitProvider{steps: []outputLimitStep{{stop: "end_turn"}, partialStep, answered}}
	ag, _ := outputLimitAgent(t, p, func(c *config.Config) { c.Agent.MaxTurns = 2 })
	stop, err := runOutputLimitTurn(ag)
	if stop != "end_turn" || err != nil || p.calls != 3 {
		t.Fatalf("stop %s err %v calls %d, want end_turn after 3 calls", stop, err, p.calls)
	}
}

func TestOutputLimitAutoCompactionKeepsEveryFragment(t *testing.T) {
	adjust, arm := armedCompaction()
	p := &outputLimitProvider{steps: []outputLimitStep{partialStep, {text: " second chunk", stop: "max_tokens", during: arm}, answered}}
	ag, st := outputLimitAgent(t, p, adjust)
	stop, err := runOutputLimitTurn(ag)
	if err != nil || p.calls != 3 {
		t.Fatalf("stop %s err %v calls %d", stop, err, p.calls)
	}
	msgs := st.GetMessages()
	if got := session.ContinuedAnswer(msgs, len(msgs)-1); got != partialText+" second chunkDone." {
		t.Fatalf("answer lost part: %q", got)
	}
}

func TestOverflowAfterEmptyReplayUsesRemainingStep(t *testing.T) {
	p := &outputLimitProvider{steps: []outputLimitStep{{stop: "end_turn"}, {err: errors.New(mlxContextLimitRefusal)}, answered}}
	ag, st := outputLimitAgent(t, p, func(c *config.Config) { c.Agent.MaxTurns = 2; c.Models[0].MaxContextTokens = 49152 })
	addEarlierTurn(st)
	stop, err := runOutputLimitTurn(ag)
	if err != nil || p.calls != 3 {
		t.Fatalf("stop %s err %v calls %d", stop, err, p.calls)
	}
}

type compactingStallProvider struct {
	*stallProvider
	arm func()
}

func (p *compactingStallProvider) Stream(ctx context.Context, messages []llm.Message, defs []llm.ToolDefinition, onChunk func(llm.StreamChunk)) (*llm.Response, error) {
	p.arm()
	return p.stallProvider.Stream(ctx, messages, defs, onChunk)
}

func (p *compactingStallProvider) Complete(context.Context, []llm.Message, []llm.ToolDefinition) (*llm.Response, error) {
	return &llm.Response{Content: "Earlier turn summary."}, nil
}

func TestPromptCacheCompactionKeepsStallNudge(t *testing.T) {
	adjust, arm := armedCompaction()
	p := &compactingStallProvider{&stallProvider{script: []stallBehaviour{{partial: "Here is half"}, {answer: " and the rest."}}}, arm}
	ag, st := outputLimitAgent(t, p, func(c *config.Config) {
		adjust(c)
		n := 60
		c.Agent.LLMStreamIdleTimeoutMS = &n
		c.Agent.LLMStallRetryDelaysMS = []int{1}
	})
	addEarlierTurn(st)
	stop, err := runOutputLimitTurn(ag)
	if err != nil || p.calls != 2 || !compacted(p.seen[1]) {
		t.Fatalf("stop %s err %v calls %d", stop, err, p.calls)
	}
	if countNudges(p.seen[1], streamStallNudge) != 1 {
		t.Fatalf("missing nudge: %s", tailLines(strings.Join(requestHistory(p.seen[1]), "\n"), 3))
	}
}

func TestOutputLimitChildReportHasOneNotice(t *testing.T) {
	p := &outputLimitProvider{steps: []outputLimitStep{partialStep}}
	ag, st := outputLimitAgent(t, p, llmRetryMax(0))
	ag.subagent = &session.SubagentMeta{Name: "reader", Tools: []string{"read"}}
	stop, err := runOutputLimitTurn(ag)
	if err != nil {
		t.Fatal(err)
	}
	report := subagentReport(st.GetMessages(), &acp.SessionPromptResult{StopReason: acp.StopReason(stop), StopNotice: st.TakeTurnStopNotice()})
	if report != partialText+"\n\n"+subagentOutputLimitNotice {
		t.Fatalf("duplicated notice: %q", report)
	}
}

func TestStallRetryOverloadedProviderBeforeFirstChunk(t *testing.T) {
	p := &stallProvider{script: []stallBehaviour{{err: apiRefusal(t, 529, `{"message":"overloaded"}`)}, {answer: "Recovered."}}}
	h := newStallHarness(t, p, nil)
	stop, err := h.run(t)
	if p.callCount() != 2 || err != nil {
		t.Fatalf("calls=%d, stop=%s, err=%v", p.callCount(), stop, err)
	}
}

func TestPromptCacheRebuiltRequestKeepsCutWriteAfterSilentFailure(t *testing.T) {
	for _, compact := range []bool{false, true} {
		adjust, arm := armedCompaction()
		p := &outputLimitProvider{steps: []outputLimitStep{cutWriteStep("", cutWrite("call_w")), {reasoning: "thinking", err: errConnectionReset}, answered}}
		if compact {
			p.steps[1].during = arm
		}
		ag, st := outputLimitAgent(t, p, func(c *config.Config) { adjust(c); c.Agent.LLMRetryBaseMS = 1 })
		addEarlierTurn(st)
		stop, err := runOutputLimitTurn(ag)
		if err != nil || p.calls != 3 {
			t.Fatalf("err=%v calls=%d stop=%s", err, p.calls, stop)
		}
		got := countNudges(p.seen[2], cutOffToolCallNudge("write"))
		if got != 1 || compacted(p.seen[2]) != compact {
			t.Errorf("compacted=%v (want %v), dropped call instructions=%d", compacted(p.seen[2]), compact, got)
		}
	}
}

func TestOutputLimitPausePropagatesDeadline(t *testing.T) {
	p := &outputLimitProvider{steps: []outputLimitStep{partialStep, answered}}
	ag, st := outputLimitAgent(t, p, func(c *config.Config) { c.Agent.LLMContinueErrorDelaysMS = []int{120000} })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stop, err := ag.Run(ctx, []acp.ContentBlock{{Type: "text", Text: "write module"}})
	if p.calls != 1 {
		t.Fatalf("expected 1 call, got %d", p.calls)
	}
	if !errors.Is(err, context.DeadlineExceeded) || stop != string(acp.StopReasonRefused) {
		t.Fatalf("deadline surfaced as %s, err=%v, user cancelled=%v, notice=%q", stop, err, st.IsUserCancelledTurn(), st.TakeTurnStopNotice())
	}
}

func TestOutputLimitDeliversScreenshotsFromCompletedCalls(t *testing.T) {
	for _, cut := range []bool{false, true} {
		step := cutWriteStep("", llm.ToolCall{ID: "call_r", Name: "fake_browser_shot", InputJSON: "{}"}, cutWrite("call_w"))
		if !cut {
			step.calls = step.calls[:1]
			step.stop = "tool_use"
		}
		p := &outputLimitProvider{steps: []outputLimitStep{step, answered}}
		ag, _, _ := cutCallAgent(t, p, func(c *config.Config) { c.Models[0].Multimodal = true })
		ag.registry.Register(&tools.Tool{
			Definition: llm.ToolDefinition{Name: "fake_browser_shot", InputSchema: map[string]interface{}{"type": "object"}},
			Execute: func(_ context.Context, _ string, env *tools.Env) (string, error) {
				env.AddBrowserScreenshot("data:image/png;base64,AA==", "", "page.png", "")
				return "ok", nil
			},
		})
		stop, err := runOutputLimitTurn(ag)
		if err != nil || p.calls != 2 {
			t.Fatalf("%v %v", stop, err)
		}
		found := false
		for _, m := range p.seen[1] {
			if m.BrowserScreenshot {
				found = true
			}
		}
		if !found || len(ag.pendingToolImages) != 0 {
			t.Errorf("cut=%v screenshot sent=%v, stale buffer=%d", cut, found, len(ag.pendingToolImages))
		}
	}
}

func TestLoadSkillHintRequiresOfferedTool(t *testing.T) {
	child := &session.SubagentMeta{Name: "explore", ParentSessionID: "sess_parent", TaskID: "bg_1", Depth: 1, Tools: []string{"read"}}
	for _, tc := range []struct {
		mode session.Mode
		meta *session.SubagentMeta
	}{{session.ModeDocs, nil}, {session.ModeAgent, child}} {
		ag, st, _ := modelToolsAgentMeta(t, tc.mode, "", tc.meta, toolRow{Model: "fake/model"})
		st.ReplaceSkills([]*skills.Skill{{Name: "SKILL", FilePath: filepath.Join("skills", "code-review", "SKILL.md"), Description: "review code", Content: "body"}})
		mode := string(tc.mode)
		defs := ag.currentToolDefinitions(mode)
		for _, def := range defs {
			if def.Name == "load_skill" {
				t.Fatal("expected tool to be unavailable")
			}
		}
		prompt := ag.buildSystemPrompt(mode, nil, defs)
		if strings.Contains(prompt, loadSkillHint) {
			t.Errorf("mode=%s tools=%v, advertised load_skill", mode, sortedNames(defs))
		}
	}
}
