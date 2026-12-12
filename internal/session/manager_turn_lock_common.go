package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/hijera/foxxycode-agent/internal/platform"
)

// turnLockFileName is the per-bundle file whose byte range the cross-process turn lock is
// taken on (see manager_turn_lock_unix.go / manager_turn_lock_windows.go).
const turnLockFileName = ".foxxycode-turn.lock"
const turnAdmissionLockFile = ".foxxycode-turn-admission.lock"
const turnAdmissionMaxWait = 3 * time.Second

var turnAliasLocks sync.Map

func canonicalTurnAlias(dir string) string {
	canonical := filepath.Clean(dir)
	if abs, err := filepath.Abs(canonical); err == nil {
		canonical = abs
	}
	if resolved, err := filepath.EvalSymlinks(canonical); err == nil {
		canonical = resolved
	}
	canonical = filepath.Clean(canonical)
	if caseInsensitivePaths {
		canonical = strings.ToLower(canonical)
	}
	return canonical
}

// beginTurnAdmission excludes turns and linked-bundle deletion while the
// per-bundle lock is acquired. The in-process alias lock lives for the whole
// turn because Windows permits a second LockFileEx in one process. The shared
// nonblocking file lock covers only admission, never the turn itself.
func (m *Manager) beginTurnAdmission(ctx context.Context, dir string, maxWait time.Duration) (complete func(), releaseAlias func(), err error) {
	canonical := canonicalTurnAlias(dir)
	v, _ := turnAliasLocks.LoadOrStore(canonical, &sync.Mutex{})
	alias := v.(*sync.Mutex)
	if !alias.TryLock() {
		return nil, nil, ErrSessionTurnBusy
	}
	releaseAlias = func() { alias.Unlock() }
	if m.store == nil {
		return func() {}, releaseAlias, nil
	}
	if err := os.MkdirAll(m.store.Root, 0o755); err != nil {
		releaseAlias()
		return nil, nil, err
	}
	// One lock inside the shared store has the same identity through every
	// mount path. It is held only while a turn is admitted or a link is deleted.
	path := filepath.Join(m.store.Root, turnAdmissionLockFile)
	mu := m.store.pathMutex(path)
	deadline := time.Now().Add(maxWait)
	for {
		if !mu.TryLock() {
			if !waitTurnAdmissionRetry(ctx, deadline) {
				releaseAlias()
				return nil, nil, ErrSessionTurnBusy
			}
			continue
		}
		unlockFile, acquired, err := platform.TryLockFile(path)
		if err == nil && acquired {
			return func() {
				unlockFile()
				mu.Unlock()
			}, releaseAlias, nil
		}
		mu.Unlock()
		if err != nil {
			releaseAlias()
			return nil, nil, err
		}
		if !platform.FileLockingAvailable {
			return func() { mu.Unlock() }, releaseAlias, nil
		}
		if !waitTurnAdmissionRetry(ctx, deadline) {
			releaseAlias()
			return nil, nil, ErrSessionTurnBusy
		}
	}
}

func waitTurnAdmissionRetry(ctx context.Context, deadline time.Time) bool {
	if !time.Now().Before(deadline) {
		return false
	}
	timer := time.NewTimer(turnLockRetryInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// stubTurnMu serializes prompt turns per session when there is no persisted bundle directory
// or on platforms without flock (see manager_turn_lock_unix.go / manager_turn_lock_stub.go).
func (m *Manager) acquireStubTurnLock(sessionID string) (unlock func(), _ error) {
	v, _ := m.stubTurnMu.LoadOrStore(sessionID, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	if !mu.TryLock() {
		return nil, ErrSessionTurnBusy
	}
	return func() { mu.Unlock() }, nil
}

// turnLockRetryInterval paces AcquireComposerTurnLockWaiting between attempts.
const turnLockRetryInterval = 25 * time.Millisecond

// SetComposerTurnLockHookForTest installs a pause point before composer admission.
func (m *Manager) SetComposerTurnLockHookForTest(fn func(sessionID string)) {
	m.testHooks.beforeComposerTurnLock = fn
}

// AcquireComposerTurnLockWaiting is AcquireComposerTurnLock with a bounded wait for the
// previous turn to let go. A cancelled turn does not free the session the instant
// session/cancel returns - it still has to unwind, persist, and diff the workspace - so a
// user who hits Stop and immediately sends again (typically to retry on a faster model)
// would otherwise be told the session is busy. Waits until the lock is free, ctx ends, or
// maxWait elapses; then reports ErrSessionTurnBusy like the non-waiting call.
func (m *Manager) AcquireComposerTurnLockWaiting(ctx context.Context, sessionID string, st *State, maxWait time.Duration) (unlock func(), err error) {
	if hook := m.testHooks.beforeComposerTurnLock; hook != nil {
		hook(sessionID)
	}
	deadline := time.Now().Add(maxWait)
	for {
		unlock, err = m.acquireTurnLockWithReloadDrain(ctx, sessionID, st, time.Until(deadline))
		if err == nil || !errors.Is(err, ErrSessionTurnBusy) {
			return unlock, err
		}
		if maxWait <= 0 || !time.Now().Before(deadline) {
			return nil, ErrSessionTurnBusy
		}
		timer := time.NewTimer(turnLockRetryInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ErrSessionTurnBusy
		case <-timer.C:
		}
	}
}
