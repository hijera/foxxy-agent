//go:build windows

package session

import (
	"os"
	"path/filepath"
	"syscall"
	"time"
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
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return os.Remove(dir)
	}
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return os.Remove(dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == sessionMetaFile || entry.Name() == turnLockFileName {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(filepath.Join(dir, sessionMetaFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	unlock()
	locked = false
	var lastErr error
	for attempt := 0; attempt < 20; attempt++ {
		lastErr = os.Remove(filepath.Join(dir, turnLockFileName))
		if lastErr == nil || os.IsNotExist(lastErr) {
			lastErr = os.Remove(dir)
			if lastErr == nil || os.IsNotExist(lastErr) {
				return nil
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return lastErr
}
