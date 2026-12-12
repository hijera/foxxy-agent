//go:build !unix && !windows

package session

import "os"

func removeSessionBundleWithTurnLock(dir string, unlock func()) error {
	defer unlock()
	return os.RemoveAll(dir)
}
