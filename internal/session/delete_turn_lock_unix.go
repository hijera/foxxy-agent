//go:build unix

package session

import (
	"os"
	"path/filepath"
)

func removeSessionBundleWithTurnLock(dir string, unlock func()) error {
	defer unlock()
	// Remove admission metadata before RemoveAll can unlink the locked inode.
	// A process that creates and locks a replacement file afterwards sees no
	// session.json in the admission wrapper and cannot start a turn.
	if err := os.Remove(filepath.Join(dir, sessionMetaFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.RemoveAll(dir)
}
