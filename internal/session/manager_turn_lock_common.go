package session

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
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
const turnAdmissionLockPrefix = ".foxxycode-turn-admission-"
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
	// filepath.EvalSymlinks does not resolve Windows junctions. Readlink does,
	// and the target's own manager must derive the same alias as a linked store.
	if info, err := os.Lstat(canonical); err == nil && info.Mode()&os.ModeIrregular != 0 {
		if resolved, err := os.Readlink(canonical); err == nil {
			if !filepath.IsAbs(resolved) {
				resolved = filepath.Join(filepath.Dir(canonical), resolved)
			}
			canonical = strings.TrimPrefix(resolved, `\\?\`)
		}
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
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	canonical := canonicalTurnAlias(dir)
	v, _ := turnAliasLocks.LoadOrStore(canonical, &sync.Mutex{})
	alias := v.(*sync.Mutex)
	if !alias.TryLock() {
		return nil, nil, ErrSessionTurnBusy
	}
	releaseAlias = func() { alias.Unlock() }
	if err := ctx.Err(); err != nil {
		releaseAlias()
		return nil, nil, err
	}
	if m.store == nil {
		return func() {}, releaseAlias, nil
	}
	deadline := time.Now().Add(maxWait)
	// The store-wide file has one identity through different mount paths of a
	// shared sessions volume. The canonical target file also joins a linked
	// store to the target's own store. Both are held only during admission.
	completeStore, err := m.lockTurnAdmissionPath(ctx, filepath.Join(m.store.Root, turnAdmissionLockFile), deadline)
	if err != nil {
		releaseAlias()
		return nil, nil, err
	}
	linked, linkErr := sessionBundleIsLink(dir)
	if linkErr != nil && !os.IsNotExist(linkErr) {
		completeStore()
		releaseAlias()
		return nil, nil, linkErr
	}
	if !linked {
		return completeStore, releaseAlias, nil
	}
	digest := sha256.Sum256([]byte(canonical))
	targetPath := filepath.Join(filepath.Dir(canonical), fmt.Sprintf("%s%x.lock", turnAdmissionLockPrefix, digest))
	completeTarget, err := m.lockTurnAdmissionPath(ctx, targetPath, deadline)
	if err != nil {
		completeStore()
		releaseAlias()
		return nil, nil, err
	}
	return func() {
		completeTarget()
		completeStore()
	}, releaseAlias, nil
}

func (m *Manager) lockTurnAdmissionPath(ctx context.Context, path string, deadline time.Time) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	mu := m.store.pathMutex(path)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !mu.TryLock() {
			if err := waitTurnAdmissionRetry(ctx, deadline); err != nil {
				return nil, err
			}
			continue
		}
		unlockFile, acquired, err := platform.TryLockFile(path)
		if err == nil && acquired {
			if ctxErr := ctx.Err(); ctxErr != nil {
				unlockFile()
				mu.Unlock()
				return nil, ctxErr
			}
			return func() {
				unlockFile()
				mu.Unlock()
			}, nil
		}
		if !platform.FileLockingAvailable && err == nil {
			mu.Unlock()
			return func() {}, nil
		}
		mu.Unlock()
		if err != nil {
			return nil, err
		}
		if err := waitTurnAdmissionRetry(ctx, deadline); err != nil {
			return nil, err
		}
	}
}

func waitTurnAdmissionRetry(ctx context.Context, deadline time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !time.Now().Before(deadline) {
		return ErrSessionTurnBusy
	}
	timer := time.NewTimer(turnLockRetryInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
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
// would otherwise be told the session is busy. It waits until the lock is free or maxWait
// elapses, then reports ErrSessionTurnBusy; cancellation returns the context error.
func (m *Manager) AcquireComposerTurnLockWaiting(ctx context.Context, sessionID string, st *State, maxWait time.Duration) (unlock func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
