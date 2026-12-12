//go:build !unix && !windows

package session

import (
	"context"
	"strings"
	"time"
)

func (m *Manager) acquirePromptTurnLock(sessionID string, st *State) (unlock func(), _ error) {
	_ = strings.TrimSpace(st.GetPersistedSessionDir())
	return m.acquireStubTurnLock(sessionID)
}

func (m *Manager) acquirePromptTurnLockWithAdmissionWait(_ context.Context, sessionID string, st *State, _ time.Duration) (unlock func(), _ error) {
	return m.acquirePromptTurnLock(sessionID, st)
}

// TurnLockHeld is unsupported on this platform; always false.
func TurnLockHeld(sessionDir string) bool {
	_ = sessionDir
	return false
}
