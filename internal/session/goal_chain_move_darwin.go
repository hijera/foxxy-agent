package session

import "golang.org/x/sys/unix"

func moveGoalChainFile(consumed, path string) error {
	return unix.RenamexNp(consumed, path, unix.RENAME_EXCL)
}
