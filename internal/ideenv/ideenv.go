// Package ideenv holds the latest IDE editor state (open tabs, active file and
// a one-shot pre-send buffer snapshot) reported by IDE extensions over HTTP.
package ideenv

import (
	"strings"
	"sync"
	"time"

	"github.com/hijera/foxxycode-agent/internal/textutil"
	"github.com/hijera/foxxycode-agent/internal/workpath"
)

const maxSelectionBytes = 16 * 1024

const (
	maxBufferBytes = 8 * 1024
	maxBufferTotal = 32 * 1024
	maxBuffers     = 8
)

// Buffer is one open editor buffer. OriginalBytes is the document size before
// the ambient-context cap was applied.
type Buffer struct {
	Path          string
	Text          string
	Dirty         bool
	OriginalBytes int
}

// Selection is the current editor text selection: absolute file path, 1-based
// inclusive line range, and the selected text.
type Selection struct {
	File      string
	StartLine int
	EndLine   int
	Text      string
}

// Snapshot is the latest editor state reported by an IDE client.
type Snapshot struct {
	OpenFiles  []string
	ActiveFile string
	Selection  *Selection
	Buffers    []Buffer
	Workspace  string
	SnapshotID string
	At         time.Time
}

type promptSnapshot struct {
	id        string
	workspace string
	buffers   []Buffer
}

var (
	mu      sync.RWMutex
	current Snapshot
	pending *promptSnapshot
)

// Set stores editor state without buffer contents.
func Set(openFiles []string, activeFile string, sel *Selection) {
	SetWithBuffers(openFiles, activeFile, sel, nil)
}

// SetWithBuffers stores an unscoped snapshot. Buffer contents without a
// workspace are retained for compatibility but are never injected into a turn.
func SetWithBuffers(openFiles []string, activeFile string, sel *Selection, buffers []Buffer) {
	SetWithBuffersForWorkspace("", openFiles, activeFile, sel, buffers)
}

// SetWithBuffersForWorkspace stores a pre-send buffer snapshot bound to one IDE project.
func SetWithBuffersForWorkspace(workspace string, openFiles []string, activeFile string, sel *Selection, buffers []Buffer) {
	store(workspace, openFiles, activeFile, sel, buffers, true)
}

// SetWithBuffersForPrompt stores one submission's buffer snapshot independently
// of ambient tab updates. A newer pre-send replaces the older pending snapshot.
func SetWithBuffersForPrompt(id, workspace string, openFiles []string, activeFile string, sel *Selection, buffers []Buffer) {
	id = strings.TrimSpace(id)
	store(workspace, openFiles, activeFile, sel, buffers, true)
	cleaned := cleanBuffers(buffers)
	mu.Lock()
	if id == "" {
		pending = nil
	} else {
		pending = &promptSnapshot{id: id, workspace: strings.TrimSpace(workspace), buffers: cleaned}
	}
	current.SnapshotID = id
	mu.Unlock()
}

// SetForWorkspace updates tabs and selection while preserving a pre-send buffer
// snapshot from the same project. A buffers field is intentionally absent here.
func SetForWorkspace(workspace string, openFiles []string, activeFile string, sel *Selection) {
	store(workspace, openFiles, activeFile, sel, nil, false)
}

func store(workspace string, openFiles []string, activeFile string, sel *Selection, buffers []Buffer, buffersPresent bool) {
	cleaned := make([]string, 0, len(openFiles))
	for _, f := range openFiles {
		if f = strings.TrimSpace(f); f != "" {
			cleaned = append(cleaned, f)
		}
	}
	workspace = strings.TrimSpace(workspace)
	mu.Lock()
	next := Snapshot{
		OpenFiles:  cleaned,
		ActiveFile: strings.TrimSpace(activeFile),
		Selection:  cleanSelection(sel),
		Workspace:  workspace,
		At:         time.Now().UTC(),
	}
	if buffersPresent {
		next.Buffers = cleanBuffers(buffers)
	} else if current.Workspace == workspace && current.SnapshotID == "" {
		next.Buffers = current.Buffers
	}
	current = next
	mu.Unlock()
}

func cleanBuffers(buffers []Buffer) []Buffer {
	capacity := len(buffers)
	if capacity > maxBuffers {
		capacity = maxBuffers
	}
	out := make([]Buffer, 0, capacity)
	total := 0
	for _, b := range buffers {
		path := strings.TrimSpace(b.Path)
		if path == "" || len(out) >= maxBuffers {
			continue
		}
		originalBytes := len(b.Text)
		text := textutil.TailBytes(b.Text, maxBufferBytes)
		if strings.TrimSpace(text) == "" || total+len(text) > maxBufferTotal {
			continue
		}
		total += len(text)
		out = append(out, Buffer{Path: path, Text: strings.Clone(text), Dirty: b.Dirty, OriginalBytes: originalBytes})
	}
	if len(out) == 0 {
		return nil
	}
	return out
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

// Get returns a defensive copy of the latest editor snapshot.
func Get() Snapshot {
	mu.RLock()
	defer mu.RUnlock()
	cp := append([]string(nil), current.OpenFiles...)
	var sel *Selection
	if current.Selection != nil {
		s := *current.Selection
		sel = &s
	}
	bufs := append([]Buffer(nil), current.Buffers...)
	return Snapshot{OpenFiles: cp, ActiveFile: current.ActiveFile, Selection: sel, Buffers: bufs, Workspace: current.Workspace, SnapshotID: current.SnapshotID, At: current.At}
}

// ConsumeBuffers clears only the exact pre-send snapshot a matching turn used.
// A newer editor-state push is left intact for its own prompt.
func ConsumeBuffers(workspace string, at time.Time) {
	mu.Lock()
	if current.Workspace == workspace && current.At.Equal(at) && current.SnapshotID == "" {
		current.Buffers = nil
	}
	mu.Unlock()
}

// TakeBuffersForPrompt atomically claims the exact submission's buffers. A
// background turn has no ID and cannot consume a pending composer snapshot.
func TakeBuffersForPrompt(workspace, id string) []Buffer {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	if pending == nil || pending.id != id || strings.TrimSpace(pending.workspace) == "" || !workpath.Same(pending.workspace, workspace) {
		return nil
	}
	out := append([]Buffer(nil), pending.buffers...)
	pending = nil
	return out
}

// Reset clears the stored snapshot. Intended for tests.
func Reset() {
	mu.Lock()
	current = Snapshot{}
	pending = nil
	mu.Unlock()
}
