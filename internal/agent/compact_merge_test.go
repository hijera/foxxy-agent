package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// Exercise a merge in isolation, without first adding a new block.
func (a *Agent) mergeChain(ctx context.Context, chain []compactionCandidate, instructions string, limit int, progress compactionProgress) (int, error) {
	merge, err := a.planChainMerge(ctx, a.state.GetMessages(), chain, instructions, limit, progress)
	if merge.count > 0 {
		a.state.InsertCompactionSummary(merge.index, merge.row)
	}
	return merge.count, err
}

// chainBlock is a block of the chain whose summary is about tokens estimate
// tokens long and names itself.
func chainBlock(name string, tokens int) llm.Message {
	return session.NewCompactionBlockMessage(name+" "+strings.Repeat("x", tokens*3), "m", true)
}

func TestChainMergeCount(t *testing.T) {
	// A window of 30000 tokens: the chain may take 9900, a merge aims at 4950.
	const window = 30000
	b := func(name string) llm.Message { return chainBlock(name, 2000) }
	turn := func(n int) []llm.Message {
		return []llm.Message{userText(fmt.Sprintf("q%d", n)), {Role: llm.RoleAssistant, Content: "a"}}
	}
	cases := []struct {
		name  string
		msgs  []llm.Message
		wantK int
		ok    bool
	}{
		{
			name: "a chain within its share is left alone",
			msgs: concatMsgs(turn(1), []llm.Message{b("b1")}, turn(2), []llm.Message{b("b2")}, turn(3)),
		},
		{
			name: "an outgrown chain merges its earliest rows down to the aim",
			// Six rows of ~2000: 12000 > 9900; merging five leaves ~2000 and a
			// merged row counted as long as the longest it retells, 4000 <= 4950.
			msgs: concatMsgs(
				turn(1), []llm.Message{b("b1")}, turn(2), []llm.Message{b("b2")}, turn(3), []llm.Message{b("b3")},
				turn(4), []llm.Message{b("b4")}, turn(5), []llm.Message{b("b5")}, turn(6), []llm.Message{b("b6")}, turn(7)),
			wantK: 5, ok: true,
		},
		{
			name: "the rows of the turn in progress go last, when the earlier ones are not enough",
			// The turn's prompt was folded by an in-turn fold: q4 is before b4, so
			// b4..b6 are the turn's. Merging b1..b3 would leave 6000 and the merged
			// row; b4 and b5 go as well, the newest row stays.
			msgs: concatMsgs(
				turn(1), []llm.Message{b("b1")}, turn(2), []llm.Message{b("b2")}, turn(3), []llm.Message{b("b3")},
				[]llm.Message{userText("q4"), {Role: llm.RoleAssistant, Content: "step"}}, []llm.Message{b("b4")},
				[]llm.Message{{Role: llm.RoleAssistant, Content: "step"}}, []llm.Message{b("b5")},
				[]llm.Message{{Role: llm.RoleAssistant, Content: "step"}}, []llm.Message{b("b6")},
				[]llm.Message{{Role: llm.RoleAssistant, Content: "step"}}),
			wantK: 5, ok: true,
		},
		{
			name: "one row that may go is no merge",
			msgs: concatMsgs(
				turn(1), []llm.Message{chainBlock("b1", 6000)},
				[]llm.Message{userText("q2"), {Role: llm.RoleAssistant, Content: "step"}}, []llm.Message{chainBlock("b2", 6000)},
				[]llm.Message{{Role: llm.RoleAssistant, Content: "step"}}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			k, ok := chainMergeCount(tc.msgs, window)
			if k != tc.wantK || ok != tc.ok {
				t.Fatalf("chainMergeCount = %d, %v; want %d, %v", k, ok, tc.wantK, tc.ok)
			}
		})
	}
}

// A compaction that leaves the chain over its share merges the earliest rows
// into one row that starts the chain: inserted after the last row it retells,
// with the rows after it and the new block untouched, and the transcript
// keeping every row it replaced.
func TestCompactSessionMergesAnOutgrownChain(t *testing.T) {
	var parts [][]llm.Message
	for i := 1; i <= 5; i++ {
		parts = append(parts,
			[]llm.Message{userText(fmt.Sprintf("question %d", i)), {Role: llm.RoleAssistant, Content: fmt.Sprintf("answer %d", i)}},
			[]llm.Message{chainBlock(fmt.Sprintf("B%d", i), 2000)})
	}
	parts = append(parts,
		[]llm.Message{userText("question 6"), {Role: llm.RoleAssistant, Content: "answer 6"}},
		[]llm.Message{userText("question 7"), {Role: llm.RoleAssistant, Content: "answer 7"}})
	st := stateOf(t, parts...)
	keep := 1
	provider := &compactCannedProvider{t: t, summary: "SUMMARY"}
	ag := compactTestAgent(t, st, config.Compaction{KeepRecentTurns: &keep}, provider)
	ag.cfg.Models[0].MaxContextTokens = 30000

	res, err := ag.CompactSession(context.Background(), CompactOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Five rows of ~2000 and the new one of a few tokens against a share of
	// 9900: merging four leaves ~2000, and with a merged row as long as one of
	// them ~4000, under the aim of 4950.
	if res.MergedSummaries != 4 {
		t.Fatalf("merged %d rows, want 4", res.MergedSummaries)
	}
	if len(provider.requests) != 2 {
		t.Fatalf("the summarizer was called %d times, want the fold and the merge", len(provider.requests))
	}
	merge := provider.requests[1][1].Content
	for i := 1; i <= 5; i++ {
		if in, want := strings.Contains(merge, fmt.Sprintf("B%d ", i)), i <= 4; in != want {
			t.Fatalf("row B%d in the merge request = %v, want %v", i, in, want)
		}
	}

	window := windowOf(st)
	if !window[0].CompactionSummary || window[0].CompactionBlock {
		t.Fatalf("the window does not open with the merged row: %+v", window[0])
	}
	if !strings.Contains(window[1].Content, "B5 ") {
		t.Fatalf("the row after the merge is not B5: %q", firstChars(window[1].Content, 120))
	}
	if !window[2].CompactionBlock || !strings.HasSuffix(window[2].Content, "SUMMARY") {
		t.Fatalf("the new block is not after B5: %+v", window[2])
	}
	if got := summaryRowsOf(st); got != 7 {
		t.Fatalf("the transcript holds %d summary rows, want the 5 before, the new block and the merge", got)
	}
	// The merged row sits right after B4 in the transcript.
	msgs := st.GetMessages()
	for i, m := range msgs {
		if m.CompactionSummary && !m.CompactionBlock {
			if !strings.Contains(msgs[i-1].Content, "B4 ") {
				t.Fatalf("the merged row follows %q, want B4", firstChars(msgs[i-1].Content, 60))
			}
		}
	}

	// The merge left room: the next compaction adds a block and merges nothing,
	// so the rows before it stay the bytes the provider cached.
	before := windowOf(st)[:3]
	st.AddMessage(userText("question 8"))
	st.AddMessage(llm.Message{Role: llm.RoleAssistant, Content: "answer 8"})
	res, err = ag.CompactSession(context.Background(), CompactOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.MergedSummaries != 0 {
		t.Fatalf("the compaction after a merge merged %d rows again", res.MergedSummaries)
	}
	after := windowOf(st)
	for i := range before {
		if after[i].Content != before[i].Content {
			t.Fatalf("row %d changed after a compaction with no merge", i)
		}
	}
}

// A merge the summarizer fails leaves the compaction done: the new block is in,
// the chain is as it was, and the failure is the merge's alone.
func TestCompactSessionKeepsTheBlockWhenTheMergeFails(t *testing.T) {
	var parts [][]llm.Message
	for i := 1; i <= 5; i++ {
		parts = append(parts,
			[]llm.Message{userText(fmt.Sprintf("question %d", i)), {Role: llm.RoleAssistant, Content: "a"}},
			[]llm.Message{chainBlock(fmt.Sprintf("B%d", i), 2000)})
	}
	parts = append(parts,
		[]llm.Message{userText("question 6"), {Role: llm.RoleAssistant, Content: "a"}},
		[]llm.Message{userText("question 7"), {Role: llm.RoleAssistant, Content: "a"}})
	st := stateOf(t, parts...)
	keep := 1
	provider := &failSecondProvider{compactCannedProvider: compactCannedProvider{t: t, summary: "SUMMARY"}}
	ag := compactTestAgent(t, st, config.Compaction{KeepRecentTurns: &keep}, provider)
	ag.cfg.Models[0].MaxContextTokens = 30000

	res, err := ag.CompactSession(context.Background(), CompactOptions{})
	if err != nil {
		t.Fatalf("the compaction failed with its merge: %v", err)
	}
	if res.MergedSummaries != 0 || res.MergeError == "" {
		t.Fatalf("result = %+v, want no rows merged and the merge's failure reported", res)
	}
	if got := summaryRowsOf(st); got != 6 {
		t.Fatalf("the transcript holds %d summary rows, want the 5 before and the new block", got)
	}
}

// failSecondProvider answers the first summarization call and refuses the rest.
type failSecondProvider struct {
	compactCannedProvider
}

func (p *failSecondProvider) Complete(ctx context.Context, messages []llm.Message, tools []llm.ToolDefinition) (*llm.Response, error) {
	if len(p.requests) >= 1 {
		p.requests = append(p.requests, messages)
		return nil, fmt.Errorf("503 Service Unavailable")
	}
	return p.compactCannedProvider.Complete(ctx, messages, tools)
}

// chainTokens is what the summary rows of the window take, in estimate tokens.
func chainTokens(st *session.State) int {
	n := 0
	for _, m := range windowOf(st) {
		if m.CompactionSummary {
			n += session.EstimateContextTokens(m.Content)
		}
	}
	return n
}

// One long turn folded again and again keeps its chain within its share of the
// window. Its own folds are all it has to merge, so they are merged too, into a
// row that keeps the turn's prompt in front: the model still reads the prompt
// exactly once, and the turn can go on folding on a small window (#490).
func TestALongTurnFoldedManyTimesKeepsItsChainWithinItsShare(t *testing.T) {
	const prompt = "UNIQUE-REQUEST-TEXT: audit every module and report."
	const window = 30000
	st := inTurnSession(t, prompt, 6)
	provider := &compactCannedProvider{t: t, summary: "WORK " + strings.Repeat("x", 1500*3)}
	ag := compactTestAgent(t, st, config.Compaction{}, provider)
	ag.cfg.Models[0].MaxContextTokens = window
	share := window * compactionChainSharePercent / 100

	merged := 0
	for fold := 1; fold <= 20; fold++ {
		if fold > 1 {
			for _, m := range steps(fmt.Sprintf("f%d_", fold), 6) {
				st.AddMessage(m)
			}
		}
		res, err := ag.CompactSession(context.Background(), CompactOptions{InTurn: true})
		if err != nil {
			t.Fatalf("fold %d: %v", fold, err)
		}
		merged += res.MergedSummaries
		if got := chainTokens(st); got > share {
			t.Fatalf("fold %d: the chain takes %d tokens, over its share of %d", fold, got, share)
		}
		window := windowOf(st)
		if got := strings.Count(transcriptText(window), prompt); got != 1 {
			t.Fatalf("fold %d: the window holds the prompt %d times, want once", fold, got)
		}
		if !strings.HasPrefix(window[0].Content, prompt+"\n\n") {
			t.Fatalf("fold %d: the window does not open with the prompt: %q", fold, firstChars(window[0].Content, 120))
		}
		if issues := session.ValidateToolPairing(window); len(issues) > 0 {
			t.Fatalf("fold %d: malformed tool-call history: %v", fold, issues)
		}
	}
	if merged == 0 {
		t.Fatal("twenty folds of one turn never merged its rows")
	}
}

// A summarizer with a smaller window than the session's (compaction.model)
// reads the earlier summaries within its own budget: the oldest of them are
// left out of its request before any pass is refused, and the compaction goes
// through the configured summarizer.
func TestEarlierSummariesFitASmallerSummarizer(t *testing.T) {
	var parts [][]llm.Message
	for i := 1; i <= 3; i++ {
		parts = append(parts,
			[]llm.Message{userText(fmt.Sprintf("question %d", i)), {Role: llm.RoleAssistant, Content: "answer"}},
			[]llm.Message{chainBlock(fmt.Sprintf("B%d", i), 3000)})
	}
	parts = append(parts, fixtureTurn("question 4", 40, 1, 1500), []llm.Message{userText("question 5"), {Role: llm.RoleAssistant, Content: "answer"}})
	st := stateOf(t, parts...)
	keep := 1
	const small = 8000
	provider := &compactShrinkingProvider{t: t, limit: small * 3, summary: "SUMMARY"}
	ag := compactTestAgent(t, st, config.Compaction{KeepRecentTurns: &keep, Model: "fake/small"}, provider)
	ag.cfg.Models[0].MaxContextTokens = 128000
	ag.cfg.Models = append(ag.cfg.Models, config.ModelEntry{Model: "fake/small", MaxTokens: 100, MaxContextTokens: small})

	res, err := ag.CompactSession(context.Background(), CompactOptions{})
	if err != nil {
		t.Fatalf("the compaction failed: %v", err)
	}
	if provider.refusals > 0 || res.Model != "fake/small" {
		t.Fatalf("%d request(s) did not fit the summarizer's window; summarized by %s", provider.refusals, res.Model)
	}
	if !strings.Contains(transcriptText(provider.requests[0]), "B3 ") {
		t.Fatal("the newest earlier summary is not in the request")
	}
}

// A session that moved to a model with a smaller window carries a chain written
// for the larger one, larger than the new window by itself. The compaction still
// goes through, and the merge after it brings the chain back within its share
// of the window the session works with now.
func TestAChainLargerThanANewWindowIsMergedAfterTheCompaction(t *testing.T) {
	var parts [][]llm.Message
	for i := 1; i <= 12; i++ {
		parts = append(parts,
			[]llm.Message{userText(fmt.Sprintf("question %d", i)), {Role: llm.RoleAssistant, Content: "answer"}},
			[]llm.Message{chainBlock(fmt.Sprintf("B%d", i), 3000)})
	}
	parts = append(parts,
		[]llm.Message{userText("question 13"), {Role: llm.RoleAssistant, Content: "answer"}},
		[]llm.Message{userText("question 14"), {Role: llm.RoleAssistant, Content: "answer"}})
	st := stateOf(t, parts...)
	keep := 1
	const window = 32000
	provider := &compactShrinkingProvider{t: t, limit: window * 3, summary: "SUMMARY"}
	ag := compactTestAgent(t, st, config.Compaction{KeepRecentTurns: &keep}, provider)
	ag.cfg.Models[0].MaxContextTokens = window

	res, err := ag.CompactSession(context.Background(), CompactOptions{})
	if err != nil {
		t.Fatalf("the compaction failed: %v", err)
	}
	if provider.refusals > 0 {
		t.Fatalf("%d request(s) did not fit the summarizer's window", provider.refusals)
	}
	if res.MergedSummaries == 0 || res.MergeError != "" {
		t.Fatalf("result = %+v, want the chain merged", res)
	}
	if got, share := chainTokens(st), window*compactionChainSharePercent/100; got > share {
		t.Fatalf("the chain takes %d tokens after the merge, over its share of %d", got, share)
	}
}

// The merged row is counted when a merge decides how many rows to retell, so a
// summarizer that writes it as long as the rows it was given still brings the
// chain down to the aim, half of its share: the room the next blocks take
// before the next merge, during which the prefix the provider cached holds.
// The merge request asks for no more than that length.
func TestAMergeLeavesRoomForTheNextBlocks(t *testing.T) {
	st := seededCompactState(t, 2)
	keep := 1
	provider := &compactCannedProvider{t: t, summary: "S " + strings.Repeat("x", 2000*3)}
	ag := compactTestAgent(t, st, config.Compaction{KeepRecentTurns: &keep}, provider)
	const window = 30000
	ag.cfg.Models[0].MaxContextTokens = window
	aim := window * compactionChainSharePercent / 100 * compactionChainAimPercent / 100

	var merges []int
	for i := 1; i <= 14; i++ {
		res, err := ag.CompactSession(context.Background(), CompactOptions{})
		if err != nil {
			t.Fatalf("compaction %d: %v", i, err)
		}
		if res.MergedSummaries > 0 {
			if got := chainTokens(st); got > aim {
				t.Fatalf("compaction %d merged the chain down to %d tokens, over the aim of %d", i, got, aim)
			}
			merges = append(merges, i)
			if req := transcriptText(provider.requests[len(provider.requests)-1]); !strings.Contains(req, "no longer than the longest") {
				t.Fatalf("the merge request does not bound the merged row:\n%s", firstChars(req, 400))
			}
		}
		st.AddMessage(userText(fmt.Sprintf("question %d", i+2)))
		st.AddMessage(llm.Message{Role: llm.RoleAssistant, Content: "answer"})
	}
	if len(merges) < 2 {
		t.Fatalf("merges at compactions %v, want the chain merged more than once over 14 compactions", merges)
	}
}

// A merge that takes the row carrying the turn's prompt writes the prompt in
// front of the merged row, so the prompt is counted on top of the merged
// summary when the merge decides how many rows to retell: with a long prompt
// the merge still brings the chain down to the aim.
func TestAMergeOfTheTurnsRowsCountsItsPrompt(t *testing.T) {
	prompt := "AUDIT-REQUEST " + strings.Repeat("p", 2500*3)
	first := session.NewInTurnCompactionSummaryMessage(prompt, "first steps "+strings.Repeat("s", 100*3), "m")
	first.CompactionBlock = true
	parts := [][]llm.Message{{userText(prompt)}, steps("a", 1), {first}}
	for i := 2; i <= 14; i++ {
		parts = append(parts, steps(fmt.Sprintf("b%d_", i), 1), []llm.Message{chainBlock(fmt.Sprintf("B%d", i), 600)})
	}
	parts = append(parts, steps("c", 1), []llm.Message{chainBlock("NEW", 100)})
	st := stateOf(t, parts...)
	// The summarizer writes the merged summary as long as the longest row it
	// retells, the most it is asked for.
	provider := &compactCannedProvider{t: t, summary: "MERGED " + strings.Repeat("m", 600*3)}
	ag := compactTestAgent(t, st, config.Compaction{}, provider)
	const window = 30000
	ag.cfg.Models[0].MaxContextTokens = window
	chain, err := ag.compactionChain("", "")
	if err != nil {
		t.Fatal(err)
	}

	k, err := ag.mergeChain(context.Background(), chain, "", 0, nil)
	if err != nil || k == 0 {
		t.Fatalf("merge = %d, %v; want a merge", k, err)
	}
	if aim := window * compactionChainSharePercent / 100 * compactionChainAimPercent / 100; chainTokens(st) > aim {
		t.Fatalf("the merge of %d rows left the chain at %d tokens, over the aim of %d", k, chainTokens(st), aim)
	}
	if got := strings.Count(transcriptText(windowOf(st)), "AUDIT-REQUEST"); got != 1 {
		t.Fatalf("the window holds the prompt %d times, want once", got)
	}
}

type interruptedSummaryProvider struct{ compactCannedProvider }

func (p *interruptedSummaryProvider) Complete(context.Context, []llm.Message, []llm.ToolDefinition) (*llm.Response, error) {
	return &llm.Response{Content: "The user asked to", StopReason: "max_tokens"}, nil
}

func TestMergeChainRejectsTruncatedSummary(t *testing.T) {
	st := stateOf(t, []llm.Message{chainBlock("A", 1200), chainBlock("B", 1200), chainBlock("C", 1200)})
	p := &interruptedSummaryProvider{}
	ag := inTurnAgent(t, st, config.Compaction{}, p)
	chain := []compactionCandidate{{provider: p, modelID: "fake/model"}}
	before := transcriptText(windowOf(st))
	n, err := ag.mergeChain(t.Context(), chain, "", 8192, nil)
	if err == nil || n != 0 || transcriptText(windowOf(st)) != before {
		t.Fatalf("interrupted merge changed the chain: merged=%d err=%v", n, err)
	}
	fallback := &compactCannedProvider{t: t, summary: "complete summary"}
	chain = append(chain, compactionCandidate{provider: fallback, modelID: "fake/backup"})
	n, err = ag.mergeChain(t.Context(), chain, "", 8192, nil)
	row := windowOf(st)[0]
	if err != nil || n != 2 || row.Model != "fake/backup" || !strings.Contains(row.Content, fallback.summary) {
		t.Fatalf("fallback merge: merged=%d model=%s err=%v", n, row.Model, err)
	}
}

func TestMergeChainRejectsGrowth(t *testing.T) {
	st := stateOf(t, []llm.Message{chainBlock("A", 500), chainBlock("B", 500), chainBlock("C", 500)})
	p := &compactCannedProvider{t: t, summary: strings.Repeat("x", 11000)}
	ag := inTurnAgent(t, st, config.Compaction{}, p)
	chain := []compactionCandidate{{provider: p, modelID: "fake/model"}}
	before := transcriptText(windowOf(st))
	n, err := ag.mergeChain(t.Context(), chain, "", 4096, nil)
	if len(p.requests) != 1 || err == nil || n != 0 || len(st.GetMessages()) != 3 || transcriptText(windowOf(st)) != before {
		t.Fatalf("oversized merge: calls=%d merged=%d stored=%d err=%v", len(p.requests), n, len(st.GetMessages()), err)
	}
}

func TestAutoCompactKeepsShortExchangeWhenChainWouldGrow(t *testing.T) {
	st := stateOf(t, []llm.Message{
		chainBlock("A", 700), chainBlock("B", 700),
		userText("old"), {Role: llm.RoleAssistant, Content: "old reply"},
		userText(strings.Repeat("long task ", 600)),
	})
	keep := 1
	p := &failSecondProvider{compactCannedProvider{t: t, summary: "short summary"}}
	ag, logs := windowAgent(t, st, config.Compaction{KeepRecentTurns: &keep}, p, 4096, 0, 3500)
	before := ag.inTurnRequestTokens(1)
	if ag.maybeAutoCompact(t.Context()) || len(p.requests) != 2 || len(st.GetMessages()) != 5 || ag.inTurnRequestTokens(1) != before {
		t.Fatalf("unsuccessful merge should leave the shorter exchange in place: %s", logs)
	}
}

func TestMergeRetriesWholeBlocksBelowMinimumChunkSize(t *testing.T) {
	a, b := chainBlock("A", 120), chainBlock("B", 120)
	a.Content += " KEEP_PRICES_IN_CENTS"
	b.Content = "REPORT_TOTAL " + b.Content
	st := stateOf(t, []llm.Message{a, b, chainBlock("C", 1150)})
	p := &compactSizeRefusingProvider{
		limit: 1500, summary: "merged",
		refusal: func(int) error { return fmt.Errorf("400 Bad Request: this model's maximum context length is exceeded") },
	}
	ag := inTurnAgent(t, st, config.Compaction{}, p)
	n, err := ag.mergeChain(t.Context(), []compactionCandidate{{provider: p, modelID: "fake/model"}}, "", 4096, nil)
	if err != nil || n != 2 || p.refused != 1 || len(p.requests) != 3 {
		t.Fatalf("merged=%d err=%v refusals=%d requests=%d", n, err, p.refused, len(p.requests))
	}
	// The failed batch is already smaller than the minimum chunk budget.
	// Retry each complete row, carrying the first summary into the next pass.
	for i, block := range []llm.Message{a, b} {
		input := transcriptText(p.requests[i+1])
		if !strings.Contains(input, block.Content) || (i == 1 && !strings.Contains(input, p.summary)) {
			t.Errorf("pass %d did not receive its whole block and prior summary: %s", i+1, input)
		}
	}
}

func TestMergeChainPreservesRequirementsFromShortenedPrompt(t *testing.T) {
	const constraint = "Leave every file in /migrations unchanged."
	prompt := strings.Repeat("a", 6000) + constraint + strings.Repeat("b", 6000)
	prefix := carriedPrompt([]llm.Message{userText(prompt)}, inTurnPromptPrefix(prompt, 30000))
	if !prefix.Shortened || strings.Contains(prefix.Text, constraint) {
		t.Fatal("the requirement must be visible only in the summary")
	}
	summary := strings.Repeat("work ", 580) + constraint + strings.Repeat("done ", 680) + "end"
	for _, tc := range []struct {
		name          string
		window, limit int
		wantRefusal   bool
	}{
		{"smaller window", 4096, 100000, false},
		{"provider refusal", 30000, 5000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := stateOf(t, []llm.Message{
				userText(prompt), prefix.SummaryMessage(summary, "m"),
				chainBlock("B", 1200), chainBlock("C", 1200),
			})
			p := &compactSizeRefusingProvider{
				limit: tc.limit, summary: constraint,
				refusal: func(int) error { return fmt.Errorf("400 Bad Request: this model's maximum context length is exceeded") },
			}
			ag := inTurnAgent(t, st, config.Compaction{}, p)
			ag.cfg.Models[0].MaxContextTokens = tc.window
			n, err := ag.mergeChain(t.Context(), []compactionCandidate{{provider: p, modelID: "fake/model"}}, "", 4096, nil)
			if err != nil || n != 2 || (p.refused > 0) != tc.wantRefusal {
				t.Fatalf("merged=%d err=%v refusals=%d", n, err, p.refused)
			}
			// A refused request and the summary carried between passes do
			// not count as the provider having seen the original text.
			var accepted strings.Builder
			for _, req := range p.requests {
				text := req[len(req)-1].Content
				if len(text) <= p.limit {
					_, body, _ := strings.Cut(text, "<transcript>\n")
					body, _, _ = strings.Cut(body, "</transcript>")
					accepted.WriteString(body)
				}
			}
			if !strings.Contains(accepted.String(), summary) {
				t.Fatal("the accepted passes did not cover the original summary in full")
			}
			if got, _, ok := session.SplitInTurnSummary(windowOf(st)[0]); !ok || got != prefix.Text {
				t.Fatal("merge changed the opening prefix")
			}
		})
	}
}

func TestInTurnMergeKeepsImageWhenPromptQuotesSummary(t *testing.T) {
	prompt := session.NewCompactionSummaryMessage("the bug", "m").Content + "\n\nFix the issue in the screenshot."
	u := userText(prompt)
	u.ImageParts = []llm.ImagePart{{Name: "shot.png", DataURL: "data:image/png;base64,AAAA"}}
	st := stateOf(t, []llm.Message{u}, steps("a", 5))
	p := &compactCannedProvider{t: t, summary: "earlier steps"}
	ag := inTurnAgent(t, st, config.Compaction{}, p)
	if _, err := ag.CompactSession(t.Context(), CompactOptions{InTurn: true}); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		row := windowOf(st)[0]
		got, _, ok := session.SplitInTurnSummary(row)
		if !ok || got != prompt || len(row.ImageParts) != 1 || row.ImageParts[0].Name != "shot.png" {
			t.Fatalf("prompt=%q ok=%v images=%d", got, ok, len(row.ImageParts))
		}
	}
	check()
	st.AddMessage(chainBlock("B", 1500))
	st.AddMessage(chainBlock("C", 1500))
	n, err := ag.mergeChain(t.Context(), []compactionCandidate{{provider: p, modelID: "fake/model"}}, "", 4096, nil)
	if err != nil || n != 2 {
		t.Fatalf("merged=%d err=%v", n, err)
	}
	check()
}

func TestMergePreservesCompleteRowsAcrossRefusals(t *testing.T) {
	broken := &compactCannedProvider{t: t, err: apiRefusal(t, 400, `{"message":"Invalid schema for response_format"}`)}
	working := &compactCannedProvider{t: t, summary: "summary"}
	chain := []compactionCandidate{{provider: broken, modelID: "fake/broken"}, {provider: working, modelID: "fake/model"}}
	const marker = "KEEP_PRICES_IN_CENTS"
	b := chainBlock("B", 350)
	b.Content += " " + marker + " " + strings.Repeat("Y", 1050)
	st := stateOf(t, []llm.Message{chainBlock("A", 600), b, chainBlock("C", 450)})
	ag := inTurnAgent(t, st, config.Compaction{}, working)
	if !strings.Contains(transcriptText(windowOf(st)), marker) {
		t.Fatal("missing initial marker")
	}
	n, err := ag.mergeChain(t.Context(), chain, "", 4096, nil)
	if err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	var sent strings.Builder
	for _, req := range working.requests {
		sent.WriteString(transcriptText(req))
	}
	if !strings.Contains(sent.String(), marker) {
		t.Fatal("the fallback never saw the requirement in the middle of the second summary")
	}
}

func TestAutoCompactSkipsUnproductiveBoundary(t *testing.T) {
	st := stateOf(t, []llm.Message{
		chainBlock("A", 100), userText("ok"), {Role: llm.RoleAssistant, Content: "yes"},
		userText(strings.Repeat("continue ", 300)),
	})
	keep := 1
	p := &compactCannedProvider{t: t, summary: "short summary"}
	ag, logs := windowAgent(t, st, config.Compaction{KeepRecentTurns: &keep}, p, 4096, 2300, 1040)
	for i := 0; i < 2; i++ {
		if ag.maybeAutoCompact(t.Context()) || len(p.requests) != 1 {
			t.Fatalf("repeated the same unproductive fold at step %d: calls=%d", i, len(p.requests))
		}
		for _, m := range fixtureStep(fmt.Sprint(i), 1, 1200) {
			st.AddMessage(m)
		}
		ag.refreshConversationContextUsage(false)
	}
	before := ag.inTurnRequestTokens(1)
	if !ag.maybeAutoCompact(t.Context()) || ag.inTurnRequestTokens(1) >= before || len(p.requests) != 2 {
		t.Fatalf("expected a smaller in-turn fold as soon as two steps were available: calls=%d, %s", len(p.requests), logs)
	}
}
