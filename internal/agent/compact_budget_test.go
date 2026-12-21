package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func TestInTurnCountsSummaryChainOnce(t *testing.T) {
	st := inTurnSession(t, "audit this project", 6)
	st.InsertCompactionSummary(0, chainBlock("A", 300))
	agent := inTurnAgent(t, st, config.Compaction{}, &compactCannedProvider{t: t, summary: "sum"})
	msgs := st.GetMessages()
	chain := session.EstimateContextTokens(compactionSummaryText(msgs))
	prefix := session.EstimateContextTokens(session.NewInTurnCompactionSummaryMessage("audit this project", "", "").Content)
	two, _ := session.TurnStepSplitIndex(msgs, 2)
	need := tailTokens(msgs, two) + prefix + chain
	per := config.CompactionDefaultThresholdPercent * inTurnAimPercent
	window := (need*10000 + per - 1) / per
	agent.cfg.Models[0].MaxContextTokens = window
	agent.refreshConversationContextUsage(false)
	plan, err := agent.planInTurn(CompactOptions{}, msgs, 0, msgs)
	if err != nil {
		t.Fatal(err)
	}
	if plan.keptSteps != 2 {
		t.Fatalf("steps %d want 2; budget %d overhead %d chain %d", plan.keptSteps, need, agent.requestOverhead(), chain)
	}
}

func TestInTurnMergeUsesProviderRecoveryLimit(t *testing.T) {
	st := inTurnSession(t, "audit", 5)
	for i := 0; i < 5; i++ {
		st.InsertCompactionSummary(0, chainBlock("X", 2000))
	}
	ag := inTurnAgent(t, st, config.Compaction{}, &compactCannedProvider{t: t, summary: "sum"})
	ag.cfg.Models[0].MaxContextTokens = 128000
	res, err := ag.CompactSession(context.Background(), CompactOptions{InTurn: true, Recovery: true, LimitTokens: 8000})
	if err != nil {
		t.Fatal(err)
	}
	n := session.EstimateContextTokens(compactionSummaryText(session.MessagesForLLM(st.GetMessages())))
	if n > 8000 {
		t.Fatalf("%d tokens in chain exceed 8000, merged=%d", n, res.MergedSummaries)
	}
}

func TestCompactionDropsOptionalEarlierSummariesOnOverflow(t *testing.T) {
	p := &compactSizeRefusingProvider{limit: 5000, summary: "ok", refusal: func(int) error { return errors.New("400 Bad Request: this model's maximum context length is exceeded") }}
	ag := compactTestAgent(t, seededCompactState(t, 2), config.Compaction{}, &compactCannedProvider{t: t, summary: "ok"})
	chain := []compactionCandidate{{provider: p, modelID: "fake/model"}}
	for _, earlier := range []string{"", strings.Repeat("SummaryE ", 670)} {
		p.requests = nil
		_, _, _, err := ag.foldCompactionHead(context.Background(), chain, earlier, longHead(1, 1000), "", 10000, nil)
		want := 1
		if earlier != "" {
			want++
		}
		if len(p.requests) != want {
			t.Errorf("reference length %d: got %d calls, want %d", len(earlier), len(p.requests), want)
		}
		if err != nil {
			t.Errorf("fold failed: %v", err)
		}
	}
}

func TestInTurnPromptKeepsImages(t *testing.T) {
	msgs := fixtureTurn("use this screenshot", 6, 1, 600)
	msgs[0].ImageParts = []llm.ImagePart{{DataURL: "data:image/png;base64,AAAA", Name: "reference.png"}}
	st := stateOf(t, msgs)
	ag := inTurnAgent(t, st, config.Compaction{}, &compactCannedProvider{t: t, summary: "sum"})
	ag.cfg.Models[0].Multimodal = true
	prior, _ := selectPictures(session.MessagesForLLM(st.GetMessages()), true, nil)
	if len(prior) != 1 {
		t.Fatal("invalid fixture")
	}
	_, err := ag.CompactSession(context.Background(), CompactOptions{InTurn: true})
	if err != nil {
		t.Fatal(err)
	}
	current, _ := selectPictures(session.MessagesForLLM(st.GetMessages()), true, nil)
	if len(current) != 1 {
		t.Fatalf("after folding current prompt, attached pictures: %d", len(current))
	}
	st.AddMessage(userText("next turn"))
	if kept, _ := selectPictures(session.MessagesForLLM(st.GetMessages()), true, nil); len(kept) != 0 {
		t.Fatal("the new turn inherited the old prompt's picture")
	}
}

func TestEvictionCountsTheSystemPromptOnce(t *testing.T) {
	half, one, on := 50, 1, true
	comp := config.Compaction{ResultEviction: config.ResultEviction{Enabled: &on, StartPercent: &half, MinResultBytes: &one}}
	f := newRecoveryFixture(t, &recoveryProvider{}, comp)
	sys := strings.Repeat("X", 45000)
	hist := []llm.Message{{Role: llm.RoleUser, Content: "read file"}}
	req := append([]llm.Message{{Role: llm.RoleSystem, Content: sys}}, hist...)
	conv, sysT := conversationTokens(hist, false), session.EstimateContextTokens(sys)
	f.st.SetLastContextBreakdown(&session.ContextBreakdown{SystemPrompt: sysT, Conversation: conv, EstimatedTotal: sysT + conv})
	if f.ag.evictionDue(hist) || f.ag.evictionDue(req) {
		t.Fatalf("history plus prompt %d+%d < 24576 but read/grep gate open at send", conv, sysT)
	}
}
