package agent

import (
	"strings"
	"unicode"

	"github.com/hijera/foxxycode-agent/internal/llm"
)

// segmentLedger records the reasoning and content runs of one streamed LLM call
// in the order the deltas arrived: consecutive deltas of the same kind merge
// into one run, and a delta of the other kind opens the next. The message
// writers snapshot it so a transcript can rebuild the rows the way the stream
// produced them - the flat Reasoning and Content fields lose that order.
type segmentLedger struct {
	runs []llm.MessageSegment
}

// add appends a streamed delta to the run the channel is on, opening a new run
// when the channel switches. Empty deltas record nothing.
func (l *segmentLedger) add(kind, text string) {
	if l == nil || text == "" {
		return
	}
	if n := len(l.runs); n > 0 && l.runs[n-1].Kind == kind {
		l.runs[n-1].Text += text
		return
	}
	l.runs = append(l.runs, llm.MessageSegment{Kind: kind, Text: text})
}

// snapshot copies the recorded runs in arrival order.
func (l *segmentLedger) snapshot() []llm.MessageSegment {
	if l == nil || len(l.runs) == 0 {
		return nil
	}
	out := make([]llm.MessageSegment, len(l.runs))
	copy(out, l.runs)
	return out
}

// segmentsFromLedger returns the runs to persist on an assistant message whose
// stored fields hold reasoning and content, or nil when the runs say nothing
// those fields do not already say. The writers store a trimmed variant of the
// streamed text, so the runs are first aligned to the stored text
// (alignSegmentRuns), and a run order the flat fields already reconstruct
// stores none (segmentsForStorage).
func segmentsFromLedger(l *segmentLedger, reasoning, content string) []llm.MessageSegment {
	runs := l.snapshot()
	var ok bool
	if runs, ok = alignSegmentRuns(runs, llm.SegmentKindReasoning, reasoning); !ok {
		return nil
	}
	if runs, ok = alignSegmentRuns(runs, llm.SegmentKindContent, content); !ok {
		return nil
	}
	return segmentsForStorage(mergeSegmentRuns(runs))
}

// mergeSegmentRuns joins runs of one kind left adjacent when an alignment
// emptied the run that stood between them: consecutive deltas of the same kind
// are one run.
func mergeSegmentRuns(runs []llm.MessageSegment) []llm.MessageSegment {
	out := make([]llm.MessageSegment, 0, len(runs))
	for _, r := range runs {
		if r.Text == "" {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Kind == r.Kind {
			out[n-1].Text += r.Text
			continue
		}
		out = append(out, r)
	}
	return out
}

// segmentsForStorage keeps the runs only when their order is not one of the
// trivial shapes the flat Reasoning and Content fields already reconstruct:
// nothing, one run of either kind, or reasoning then content. Anything else -
// content before reasoning, or more than one run of a kind - is what the fields
// cannot say and what the transcript rebuild needs; writing segments for every
// message would churn every session file.
func segmentsForStorage(runs []llm.MessageSegment) []llm.MessageSegment {
	switch {
	case len(runs) < 2:
		return nil
	case len(runs) == 2 && runs[0].Kind == llm.SegmentKindReasoning && runs[1].Kind == llm.SegmentKindContent:
		return nil
	}
	return runs
}

// alignSegmentRuns rewrites the runs of one kind so their texts concatenate to
// want and reports whether that is possible. The ledger records the raw stream
// while the message writers store a trimmed variant of it: whitespace at the
// edges, a tail trimToResumeBoundary or trimRepeatedTail dropped (the latter
// appends loopGuardTruncationMarker to what it keeps). The rewrite drops what
// the writer dropped. When want is no such variant of the raw text - the
// reader's answer text and the emitted deltas disagreed - no runs describe the
// stored field and the message stores none.
func alignSegmentRuns(runs []llm.MessageSegment, kind, want string) ([]llm.MessageSegment, bool) {
	have := ""
	for _, r := range runs {
		if r.Kind == kind {
			have += r.Text
		}
	}
	if have == want {
		return runs, true
	}
	// The loop-guard writer appends the truncation marker to the prefix it
	// keeps: take it off while matching the raw stream and put it back at the end.
	marker := ""
	w := want
	if strings.HasSuffix(w, loopGuardTruncationMarker) {
		w = strings.TrimSuffix(w, loopGuardTruncationMarker)
		marker = loopGuardTruncationMarker
	}
	// want covers a prefix of the raw text, either as written or with the edge
	// whitespace the writers trim off kept out of the runs.
	keep := -1
	trimEdges := false
	switch {
	case strings.HasPrefix(have, w):
		keep = len(w)
	case w != "":
		lead := len(have) - len(strings.TrimLeftFunc(have, unicode.IsSpace))
		if strings.HasPrefix(have[lead:], w) {
			keep = lead + len(w)
			trimEdges = true
		}
	}
	if keep < 0 {
		return nil, false
	}
	out := make([]llm.MessageSegment, 0, len(runs))
	kept := 0
	for _, r := range runs {
		if r.Kind != kind {
			out = append(out, r)
			continue
		}
		if kept == keep {
			continue
		}
		take := min(len(r.Text), keep-kept)
		text := r.Text[:take]
		kept += take
		if text != "" {
			out = append(out, llm.MessageSegment{Kind: kind, Text: text})
		}
	}
	if trimEdges {
		out = trimSegmentEdges(out, kind)
	}
	if marker != "" {
		last := -1
		for i, r := range out {
			if r.Kind == kind {
				last = i
			}
		}
		if last < 0 {
			return nil, false
		}
		out[last].Text += marker
	}
	// The invariant of llm.Message.Segments: the runs of one kind concatenate
	// to exactly the stored field. A rewrite that cannot hold it stores none.
	got := ""
	for _, r := range out {
		if r.Kind == kind {
			got += r.Text
		}
	}
	if got != want {
		return nil, false
	}
	return out, true
}

// trimSegmentEdges trims whitespace off the edges of the runs of one kind and
// drops the runs that trim empties: the whitespace a writer's TrimSpace took
// off may span several runs interleaved with the other channel.
func trimSegmentEdges(runs []llm.MessageSegment, kind string) []llm.MessageSegment {
	idx := make([]int, 0, len(runs))
	for i, r := range runs {
		if r.Kind == kind {
			idx = append(idx, i)
		}
	}
	for _, i := range idx {
		t := strings.TrimLeftFunc(runs[i].Text, unicode.IsSpace)
		if t != "" || t == runs[i].Text {
			runs[i].Text = t
			break
		}
		runs[i].Text = ""
	}
	for i := len(idx) - 1; i >= 0; i-- {
		j := idx[i]
		t := strings.TrimRightFunc(runs[j].Text, unicode.IsSpace)
		if t != "" || t == runs[j].Text {
			runs[j].Text = t
			break
		}
		runs[j].Text = ""
	}
	out := make([]llm.MessageSegment, 0, len(runs))
	for _, r := range runs {
		if r.Kind == kind && r.Text == "" {
			continue
		}
		out = append(out, r)
	}
	return out
}
