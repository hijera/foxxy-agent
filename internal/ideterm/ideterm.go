// Package ideterm holds IDE terminal snapshots (every open terminal plus its
// recent output), keyed by workspace so concurrent editor windows stay isolated.
package ideterm

import (
	"strings"
	"sync"
	"time"

	"github.com/hijera/foxxycode-agent/internal/idehost/scope"
	"github.com/hijera/foxxycode-agent/internal/textutil"
)

const maxOutputBytes = 16 * 1024

type Terminal struct {
	ID          string
	Name        string
	Shell       string
	Cwd         string
	LastCommand string
	Output      string
	Active      bool
}

type Snapshot struct {
	Terminals []Terminal
	At        time.Time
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

// Set stores the latest terminal snapshot for the optional workspace.
func Set(terminals []Terminal, cwd ...string) {
	cleaned := make([]Terminal, 0, len(terminals))
	for _, tm := range terminals {
		tm.Name = strings.TrimSpace(tm.Name)
		if tm.Name == "" {
			continue
		}
		tm.Output = textutil.TailBytes(tm.Output, maxOutputBytes)
		cleaned = append(cleaned, tm)
	}
	mu.Lock()
	current[bucket(cwd)] = Snapshot{Terminals: cleaned, At: time.Now().UTC()}
	mu.Unlock()
}

// Get returns a copy of the latest terminal snapshot for the optional workspace.
func Get(cwd ...string) Snapshot {
	mu.RLock()
	defer mu.RUnlock()
	key := bucket(cwd)
	snap, ok := current[key]
	if !ok && key != "" {
		snap = current[""]
	}
	cp := make([]Terminal, len(snap.Terminals))
	copy(cp, snap.Terminals)
	return Snapshot{Terminals: cp, At: snap.At}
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
