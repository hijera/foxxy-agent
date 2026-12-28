package session

import "golang.org/x/sys/unix"

func moveGoalChainFile(consumed, path string) error {
	return unix.Renameat2(unix.AT_FDCWD, consumed, unix.AT_FDCWD, path, unix.RENAME_NOREPLACE)
}
