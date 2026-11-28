// Package idecopy holds rings of recently copied IDE candidates, keyed by
// workspace. The chat composer classifies a paste only against the window that
// produced it, never against another project sharing the server.
package idecopy

import (
	"strings"
	"sync"
	"time"

	"github.com/hijera/foxxycode-agent/internal/idehost/scope"
)

const (
	KindFile     = "file"
	KindTerminal = "terminal"
)

const (
	maxCandidates     = 5
	candidateTTL      = 15 * time.Minute
	maxCandidateBytes = 64 * 1024
)

type Candidate struct {
	Kind         string
	PathAbs      string
	StartLine    int
	EndLine      int
	TerminalName string
	Text         string
	At           time.Time
}

var (
	mu    sync.RWMutex
	rings = map[string][]Candidate{}
)

func bucket(cwd []string) string {
	if len(cwd) == 0 {
		return ""
	}
	return scope.Key(cwd[0])
}

func Normalize(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.TrimRight(s, "\n")
}

// Offer records a copy candidate in the optional workspace's ring.
func Offer(c Candidate, cwd ...string) {
	if strings.TrimSpace(c.Text) == "" || len(c.Text) > maxCandidateBytes {
		return
	}
	if c.At.IsZero() {
		c.At = time.Now().UTC()
	}
	key := bucket(cwd)
	mu.Lock()
	defer mu.Unlock()
	ring := rings[key]
	if len(ring) > 0 && sameSource(ring[0], c) && Normalize(ring[0].Text) == Normalize(c.Text) {
		ring[0].At = c.At
		rings[key] = ring
		return
	}
	ring = append([]Candidate{c}, ring...)
	if len(ring) > maxCandidates {
		ring = ring[:maxCandidates]
	}
	rings[key] = ring
}

func sameSource(a, b Candidate) bool {
	return a.Kind == b.Kind && a.PathAbs == b.PathAbs && a.TerminalName == b.TerminalName &&
		a.StartLine == b.StartLine && a.EndLine == b.EndLine
}

func MatchFile(text string, cwd ...string) (Candidate, bool) {
	return match(KindFile, text, cwd...)
}

func MatchTerminal(text string, cwd ...string) (Candidate, bool) {
	return match(KindTerminal, text, cwd...)
}

func match(kind, text string, cwd ...string) (Candidate, bool) {
	want := Normalize(text)
	if want == "" {
		return Candidate{}, false
	}
	cutoff := time.Now().Add(-candidateTTL)
	mu.RLock()
	defer mu.RUnlock()
	key := bucket(cwd)
	ring, ok := rings[key]
	if !ok && key != "" {
		ring = rings[""]
	}
	for _, c := range ring {
		if c.Kind != kind || c.At.Before(cutoff) {
			continue
		}
		if Normalize(c.Text) == want {
			return c, true
		}
	}
	return Candidate{}, false
}

// Candidates returns a copy of one workspace's ring, newest first.
func Candidates(cwd ...string) []Candidate {
	mu.RLock()
	defer mu.RUnlock()
	key := bucket(cwd)
	ring, ok := rings[key]
	if !ok && key != "" {
		ring = rings[""]
	}
	cp := make([]Candidate, len(ring))
	copy(cp, ring)
	return cp
}

// Reset clears every ring. Intended for tests.
func Reset() {
	mu.Lock()
	rings = map[string][]Candidate{}
	mu.Unlock()
}

func ResetWorkspace(cwd string) {
	mu.Lock()
	delete(rings, scope.Key(cwd))
	mu.Unlock()
}
