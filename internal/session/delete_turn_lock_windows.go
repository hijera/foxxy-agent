//go:build windows

package session

import (
	"os"
	"path/filepath"
)

func removeSessionBundleWithTurnLock(dir string, unlock func()) error {
	// Windows cannot unlink the open lock file. Remove the session payload while
	// admission is locked, then remove only the lock and empty directory. The
	// admission wrapper's session.json recheck closes the interval after unlock.
	locked := true
	defer func() {
		if locked {
			unlock()
		}
	}()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == turnLockFileName {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	unlock()
	locked = false
	if err := os.Remove(filepath.Join(dir, turnLockFileName)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
