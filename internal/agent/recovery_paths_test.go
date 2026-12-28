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

func TestOutputLimitFinalizesSharedAnswerOnFailure(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		p := &outputLimitProvider{steps: []outputLimitStep{{calls: []llm.ToolCall{shareNotes}, stop: "tool_use"}, partialStep, {err: errors.New("bad request")}}}
		ag, st, sender := cutCallAgent(t, p, func(c *config.Config) {
			if deadline {
				c.Agent.LLMContinueErrorDelaysMS = []int{120000}
			}
		})
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		stop, err := ag.Run(ctx, []acp.ContentBlock{{Type: "text", Text: "write module"}})
		cancel()
		want := 3
		if deadline {
			want = 2
		}
		if p.calls != want || err == nil || errors.Is(err, context.DeadlineExceeded) != deadline || stop != string(acp.StopReasonRefused) {
			t.Fatalf("deadline=%v calls=%d stop=%s err=%v", deadline, p.calls, stop, err)
		}
		msgs := st.GetMessages()
		markers := strings.Count(strings.Join(agentChunks(sender), ""), "<foxxycode_file")
		if st.HasInterruptedAnswer() || len(msgs[len(msgs)-1].Artifacts) != 1 || markers != 1 {
			t.Errorf("deadline=%v open=%v artifacts=%d markers=%d", deadline, st.HasInterruptedAnswer(), len(msgs[len(msgs)-1].Artifacts), markers)
		}
	}
}

func TestOutputLimitDeliversScreenshotsFromCompletedCalls(t *testing.T) {
	for _, retry := range []struct {
		name string
		step *outputLimitStep
	}{
		{name: "direct"},
		{"empty", &outputLimitStep{stop: "end_turn"}},
		{"output limit", &partialStep},
		{"connection reset", &outputLimitStep{text: "first half", err: errConnectionReset}},
	} {
		t.Run(retry.name, func(t *testing.T) {
			for _, tc := range []struct{ cut, fold bool }{{}, {cut: true}, {fold: true}, {cut: true, fold: true}} {
				adjust, arm := armedCompaction()
				step := cutWriteStep("", llm.ToolCall{ID: "call_r", Name: "fake_browser_shot", InputJSON: "{}"}, cutWrite("call_w"))
				if !tc.cut {
					step.calls = step.calls[:1]
					step.stop = "tool_use"
				}
				steps := []outputLimitStep{step}
				if retry.step != nil {
					steps = append(steps, *retry.step)
				}
				if tc.fold {
					steps[len(steps)-1].during = arm
				}
				p := &outputLimitProvider{steps: append(steps, answered)}
				ag, st, _ := cutCallAgent(t, p, func(c *config.Config) {
					adjust(c)
					c.Models[0].MaxContextTokens = 128000
					c.Models[0].Multimodal = true
				})
				addEarlierTurn(st)
				ag.registry.Register(&tools.Tool{
					Definition: llm.ToolDefinition{Name: "fake_browser_shot", InputSchema: map[string]interface{}{"type": "object"}},
					Execute: func(_ context.Context, _ string, env *tools.Env) (string, error) {
						env.AddBrowserScreenshot("data:image/png;base64,AA==", "", "page.png", "")
						return "ok", nil
					},
				})
				stop, err := runOutputLimitTurn(ag)
				if err != nil || p.calls != len(p.steps) {
					t.Fatalf("%v %v", stop, err)
				}
				shots := 0
				for _, m := range p.seen[len(steps)] {
					if m.BrowserScreenshot {
						shots += len(m.ImageParts)
					}
					if (m.Content == cutOffToolCallNudge("write") || (retry.step != nil && retry.step.text != "" && m.Content == retry.step.text)) && shots != 1 {
						t.Fatal("retry text preceded its screenshot")
					}
				}
				if compacted(p.seen[len(steps)]) != tc.fold || shots != 1 || len(ag.pendingToolImages) != 0 {
					t.Errorf("%+v compacted=%v shots=%d stale buffer=%d", tc, compacted(p.seen[len(steps)]), shots, len(ag.pendingToolImages))
				}
				for _, m := range st.GetMessages() {
					if m.BrowserScreenshot {
						t.Fatal("browser screenshot persisted as a user message")
					}
				}
			}
		})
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

func TestOutputLimitQuotaWaitPreservesRecoveryAcrossCompaction(t *testing.T) {
	adjust, arm := armedCompaction()
	q := quotaReset(0)
	fault := outputLimitStep{err: q, during: func() {
		arm()
		q.ResetAt = time.Now().Add(100 * time.Millisecond)
	}}
	p := &outputLimitProvider{steps: []outputLimitStep{cutWriteStep("", cutWrite("call_w")), fault, answered}}
	ag, st := outputLimitAgent(t, p, func(c *config.Config) {
		adjust(c)
		c.Models[0].MaxContextTokens = 128000
		c.Agent.WaitForLimitReset = true
	})
	addEarlierTurn(st)
	if stop, err := runOutputLimitTurn(ag); err != nil || stop != "end_turn" || p.calls != 3 || !compacted(p.seen[2]) {
		t.Fatalf("expected a successful replay after compaction, got %s after %d calls, err=%v", stop, p.calls, err)
	}
	for i := 1; i < 3; i++ {
		if got := countNudges(p.seen[i], cutOffToolCallNudge("write")); got != 1 {
			t.Errorf("request %d carried %d retry instructions, want 1", i+1, got)
		}
	}
}

func TestOutputLimitQuotaWaitDoesNotRenewBudget(t *testing.T) {
	q := quotaReset(0)
	fault := outputLimitStep{err: q, during: func() { q.ResetAt = time.Now().Add(100 * time.Millisecond) }}
	p := &outputLimitProvider{steps: []outputLimitStep{cutOff, cutOff, fault, cutOff, answered}}
	ag, _ := outputLimitAgent(t, p, func(c *config.Config) { c.Agent.WaitForLimitReset = true })
	if stop, err := runOutputLimitTurn(ag); err != nil || stop != "max_tokens" || p.calls != 4 {
		t.Fatalf("expected max_tokens after four calls, got %s after %d calls, err=%v", stop, p.calls, err)
	}
}

func TestOutputLimitAfterPermissionResumeSetsStopNotice(t *testing.T) {
	p := &outputLimitProvider{steps: []outputLimitStep{partialStep}}
	ag, st := outputLimitAgent(t, p, llmRetryMax(0))
	st.AddMessage(userText("continue"))
	stop, err := ag.continueReAct(context.Background(), "agent", &tools.Env{})
	if got := st.TakeTurnStopNotice(); err != nil || stop != "max_tokens" || got != plainOutputLimitNotice {
		t.Fatalf("resumed turn ended with %s, err=%v, notice=%q", stop, err, got)
	}
}

func TestOutputLimitClosesSharedAnswerBeforeNotice(t *testing.T) {
	p := &outputLimitProvider{steps: []outputLimitStep{{calls: []llm.ToolCall{shareNotes}, stop: "tool_use"}, partialStep, answered}}
	ag, st, sender := cutCallAgent(t, p, llmRetryMax(0))
	if stop, err := runOutputLimitTurn(ag); err != nil || stop != "max_tokens" {
		t.Fatalf("stop %s err %v", stop, err)
	}
	msgs := st.GetMessages()
	answer, notice := msgs[len(msgs)-2], msgs[len(msgs)-1]
	if answer.Truncated || len(answer.Artifacts) != 1 || len(notice.Artifacts) != 0 {
		t.Fatal("the shared file must close the interrupted answer before its notice")
	}
	chunks := strings.Join(agentChunks(sender), "")
	if strings.Count(chunks, "<foxxycode_file") != 1 || strings.Index(chunks, "<foxxycode_file") >= strings.Index(chunks, strings.TrimSpace(notice.Content)) {
		t.Fatalf("expected one marker before the notice in %q", chunks)
	}
	if _, err := runOutputLimitTurn(ag); err != nil {
		t.Fatal(err)
	}
	texts := assistantTexts(p.seen[2])
	if len(texts) != 1 || texts[0] != partialText+"\n\n"+notice.Content {
		t.Fatalf("expected a paragraph break before the notice, got %q", texts)
	}
}

func TestPromptCacheSignedToolCallPreservesWhitespace(t *testing.T) {
	for _, txt := range []string{"  inspect\n", " \n"} {
		step := outputLimitStep{reasoning: "think", signature: "sig", text: txt, calls: []llm.ToolCall{shareNotes}, stop: "tool_use"}
		p := &outputLimitProvider{steps: []outputLimitStep{step, answered, answered}}
		ag, st, _ := cutCallAgent(t, p, nil)
		for range 2 {
			if _, err := runOutputLimitTurn(ag); err != nil {
				t.Fatal(err)
			}
		}
		for _, history := range [][]llm.Message{p.seen[1], st.GetMessages(), p.seen[2]} {
			found := false
			for _, m := range history {
				if m.ReasoningSignature == "sig" && len(m.ToolCalls) == 1 {
					found = true
					if m.Content != txt {
						t.Errorf("signed tool call text = %q, want %q", m.Content, txt)
					}
				}
			}
			if !found {
				t.Fatal("missing signed tool call")
			}
		}
	}
}

func TestOverflowRecoveryDoesNotRenewEmptyReplyRetries(t *testing.T) {
	empty := outputLimitStep{stop: "end_turn"}
	p := &outputLimitProvider{steps: []outputLimitStep{empty, {err: errors.New(mlxContextLimitRefusal)}, empty, answered}}
	ag, st := outputLimitAgent(t, p, func(c *config.Config) {
		llmRetryMax(1)(c)
		c.Models[0].MaxContextTokens = 49152
	})
	addEarlierTurn(st)
	stop, err := runOutputLimitTurn(ag)
	if err == nil || p.calls != 3 || stop != string(acp.StopReasonRefused) {
		t.Fatalf("calls=%d stop=%s err=%v, expected refusal after one empty replay and one overflow recovery", p.calls, stop, err)
	}
}
