package session

import (
	"errors"
	"os"
	"syscall"
)

func sessionBundleIsLink(dir string) (bool, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return true, nil
	}
	if info.Mode()&os.ModeIrregular == 0 {
		return false, nil
	}
	// Go reports a Windows junction as irregular rather than as a symlink.
	// Readlink accepts only real symlinks and mount points; other reparse
	// points, including cloud placeholders, remain ordinary directories here.
	if _, err := os.Readlink(dir); err == nil {
		return true, nil
	} else if !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOENT) {
		return false, err
	}
	return false, nil
}
