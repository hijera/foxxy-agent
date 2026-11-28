// Package ideenv holds IDE editor snapshots (open tabs + active file), keyed by
// workspace so one server can host several editor windows without mixing their
// context. Calls without a workspace use the legacy default bucket.
package ideenv

import (
	"strings"
	"sync"
	"time"

	"github.com/hijera/foxxycode-agent/internal/idehost/scope"
	"github.com/hijera/foxxycode-agent/internal/textutil"
)

const maxSelectionBytes = 16 * 1024

type Selection struct {
	File      string
	StartLine int
	EndLine   int
	Text      string
}

type Snapshot struct {
	OpenFiles  []string
	ActiveFile string
	Selection  *Selection
	At         time.Time
}

var (
	mu      sync.RWMutex
	current = map[string]Snapshot{}
)

func bucket(cwd []string) string {
	if len(cwd) == 0 {
		return ""
	}
	return scope.Key(cwd[0])
}

// Set stores the latest editor snapshot for the optional workspace.
func Set(openFiles []string, activeFile string, sel *Selection, cwd ...string) {
	cleaned := make([]string, 0, len(openFiles))
	for _, f := range openFiles {
		if f = strings.TrimSpace(f); f != "" {
			cleaned = append(cleaned, f)
		}
	}
	mu.Lock()
	current[bucket(cwd)] = Snapshot{
		OpenFiles:  cleaned,
		ActiveFile: strings.TrimSpace(activeFile),
		Selection:  cleanSelection(sel),
		At:         time.Now().UTC(),
	}
	mu.Unlock()
}

func cleanSelection(sel *Selection) *Selection {
	if sel == nil {
		return nil
	}
	file := strings.TrimSpace(sel.File)
	if file == "" || sel.StartLine < 1 || sel.EndLine < sel.StartLine || strings.TrimSpace(sel.Text) == "" {
		return nil
	}
	return &Selection{File: file, StartLine: sel.StartLine, EndLine: sel.EndLine, Text: textutil.TailBytes(sel.Text, maxSelectionBytes)}
}

// Get returns a copy of the latest editor snapshot for the optional workspace.
func Get(cwd ...string) Snapshot {
	mu.RLock()
	defer mu.RUnlock()
	key := bucket(cwd)
	snap, ok := current[key]
	if !ok && key != "" {
		snap = current[""]
	}
	cp := make([]string, len(snap.OpenFiles))
	copy(cp, snap.OpenFiles)
	var sel *Selection
	if snap.Selection != nil {
		s := *snap.Selection
		sel = &s
	}
	return Snapshot{OpenFiles: cp, ActiveFile: snap.ActiveFile, Selection: sel, At: snap.At}
}

// Reset clears every snapshot. Intended for tests.
func Reset() {
	mu.Lock()
	current = map[string]Snapshot{}
	mu.Unlock()
}

func ResetWorkspace(cwd string) {
	mu.Lock()
	delete(current, scope.Key(cwd))
	mu.Unlock()
}
