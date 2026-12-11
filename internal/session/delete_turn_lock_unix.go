//go:build unix

package session

import (
	"os"
	"path/filepath"
)

func removeSessionBundleWithTurnLock(dir string, unlock func()) error {
	defer unlock()
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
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
	// Remove admission metadata before RemoveAll can unlink the locked inode.
	// A process that creates and locks a replacement file afterwards sees no
	// session.json in the admission wrapper and cannot start a turn.
	if err := os.RemoveAll(filepath.Join(dir, sessionMetaFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.RemoveAll(dir)
}
