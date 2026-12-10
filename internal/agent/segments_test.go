package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// chunkStream replays its chunks in order and answers with resp, so a test can
// script exactly how a stream interleaved the two channels.
type chunkStream struct {
	chunks []llm.StreamChunk
	resp   llm.Response
}

func (p *chunkStream) Complete(context.Context, []llm.Message, []llm.ToolDefinition) (*llm.Response, error) {
	return nil, errors.New("Complete must not be used here")
}

func (p *chunkStream) Stream(_ context.Context, _ []llm.Message, _ []llm.ToolDefinition, onChunk func(llm.StreamChunk)) (*llm.Response, error) {
	for _, c := range p.chunks {
		onChunk(c)
	}
	out := p.resp
	return &out, nil
}

// runSegmentedTurn runs one streamed turn over the scripted chunks and returns
// the assistant message it persisted.
func runSegmentedTurn(t *testing.T, chunks []llm.StreamChunk, resp llm.Response) llm.Message {
	t.Helper()
	cfg := &config.Config{
		Providers: []config.ProviderConfig{{Name: "fake", Type: "openai", APIKey: "test"}},
		Models:    []config.ModelEntry{{Model: "fake/model", MaxTokens: 100}},
		Agent:     config.Agent{Model: "fake/model", MaxTurns: 5},
	}
	st := &session.State{ID: "sess_segments", CWD: t.TempDir(), Mode: session.ModeAgent, SessionDir: t.TempDir()}
	ag := NewAgent(cfg, st, &loopGuardSender{}, nil)
	ag.providerFactory = func(llm.ProviderInput) (llm.Provider, error) {
		return &chunkStream{chunks: chunks, resp: resp}, nil
	}
	stop, err := ag.Run(context.Background(), []acp.ContentBlock{{Type: "text", Text: "go"}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stop != string(acp.StopReasonEndTurn) {
		t.Fatalf("stop = %q, want end_turn", stop)
	}
	msgs := st.GetMessages()
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == llm.RoleAssistant {
			return msgs[i]
		}
	}
	t.Fatal("no assistant message persisted")
	return llm.Message{}
}

func assertSegments(t *testing.T, got, want []llm.MessageSegment) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("segments = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("segments = %+v, want %+v", got, want)
		}
	}
}

// A stream that runs content -> reasoning -> content keeps that order on the
// persisted message: the flat fields alone would put the thinking first.
func TestStreamSegmentsPersistInStreamOrder(t *testing.T) {
	msg := runSegmentedTurn(t,
		[]llm.StreamChunk{
			{TextDelta: "hello "},
			{ReasoningDelta: "think"},
			{TextDelta: "world"},
		},
		llm.Response{Content: "hello world", Reasoning: "think", StopReason: "end_turn"},
	)
	if msg.Content != "hello world" || msg.Reasoning != "think" {
		t.Fatalf("flat fields = content %q reasoning %q", msg.Content, msg.Reasoning)
	}
	assertSegments(t, msg.Segments, []llm.MessageSegment{
		{Kind: llm.SegmentKindContent, Text: "hello "},
		{Kind: llm.SegmentKindReasoning, Text: "think"},
		{Kind: llm.SegmentKindContent, Text: "world"},
	})
}

// The default shape - reasoning then content - stores no segments: the flat
// fields already reconstruct it, and a segments field on every message would
// churn every session file. Content before reasoning does get stored.
func TestStreamSegmentsStorageRule(t *testing.T) {
	t.Run("reasoning then content stores none", func(t *testing.T) {
		msg := runSegmentedTurn(t,
			[]llm.StreamChunk{{ReasoningDelta: "think"}, {TextDelta: "hello"}},
			llm.Response{Content: "hello", Reasoning: "think", StopReason: "end_turn"},
		)
		if len(msg.Segments) != 0 {
			t.Fatalf("segments = %+v, want none for the default order", msg.Segments)
		}
	})
	t.Run("content then reasoning is kept", func(t *testing.T) {
		msg := runSegmentedTurn(t,
			[]llm.StreamChunk{{TextDelta: "hi"}, {ReasoningDelta: "think"}},
			llm.Response{Content: "hi", Reasoning: "think", StopReason: "end_turn"},
		)
		assertSegments(t, msg.Segments, []llm.MessageSegment{
			{Kind: llm.SegmentKindContent, Text: "hi"},
			{Kind: llm.SegmentKindReasoning, Text: "think"},
		})
	})
}

func TestSegmentsForStorage(t *testing.T) {
	r := llm.MessageSegment{Kind: llm.SegmentKindReasoning, Text: "r"}
	c := llm.MessageSegment{Kind: llm.SegmentKindContent, Text: "c"}
	cases := []struct {
		name string
		runs []llm.MessageSegment
		want bool
	}{
		{"empty", nil, false},
		{"one reasoning run", []llm.MessageSegment{r}, false},
		{"one content run", []llm.MessageSegment{c}, false},
		{"reasoning then content", []llm.MessageSegment{r, c}, false},
		{"content then reasoning", []llm.MessageSegment{c, r}, true},
		{"content split by reasoning", []llm.MessageSegment{c, r, c}, true},
		{"reasoning split by content", []llm.MessageSegment{r, c, r}, true},
	}
	for _, tc := range cases {
		if got := segmentsForStorage(tc.runs) != nil; got != tc.want {
			t.Errorf("%s: stored = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The writers store trimmed variants of the streamed text; the runs must
// concatenate to exactly what is stored, or the message stores none.
func TestSegmentsFromLedgerAlignsTrimmedText(t *testing.T) {
	var l segmentLedger
	l.add(llm.SegmentKindContent, "ab")
	l.add(llm.SegmentKindReasoning, "  t  ")
	l.add(llm.SegmentKindContent, "cd")
	// reasoning stored TrimSpace'd, content cut back to "ab" at a resume boundary
	assertSegments(t, segmentsFromLedger(&l, "t", "ab"), []llm.MessageSegment{
		{Kind: llm.SegmentKindContent, Text: "ab"},
		{Kind: llm.SegmentKindReasoning, Text: "t"},
	})
}

func TestSegmentsFromLedgerKeepsTheLoopGuardMarker(t *testing.T) {
	var l segmentLedger
	l.add(llm.SegmentKindContent, "y")
	l.add(llm.SegmentKindReasoning, "x")
	l.add(llm.SegmentKindContent, "y")
	// trimRepeatedTail keeps the first "y" and appends the truncation marker
	assertSegments(t, segmentsFromLedger(&l, "x", "y"+loopGuardTruncationMarker), []llm.MessageSegment{
		{Kind: llm.SegmentKindContent, Text: "y" + loopGuardTruncationMarker},
		{Kind: llm.SegmentKindReasoning, Text: "x"},
	})
}

func TestSegmentsFromLedgerDropsUnalignableRuns(t *testing.T) {
	var l segmentLedger
	l.add(llm.SegmentKindContent, "hello")
	// the reader's answer text grew past what the client saw: no runs describe it
	if got := segmentsFromLedger(&l, "", "hello world"); got != nil {
		t.Fatalf("segments = %+v, want none", got)
	}
	// whitespace-only reasoning trimmed to nothing empties its run, the content
	// runs around it merge, and the flat fields say all there is
	var w segmentLedger
	w.add(llm.SegmentKindContent, "hi")
	w.add(llm.SegmentKindReasoning, "   ")
	w.add(llm.SegmentKindContent, "hello")
	if got := segmentsFromLedger(&w, "", "hihello"); got != nil {
		t.Fatalf("segments = %+v, want none", got)
	}
}
