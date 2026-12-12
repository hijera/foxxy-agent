package session

import "os"

func sessionBundleIsLink(dir string) (bool, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return true, nil
	}
	if info.Mode()&os.ModeIrregular != 0 {
		// Junctions and symlink reparse points have a readable target. Cloud
		// placeholders can be real directories without one: they must go through
		// ordinary payload removal rather than a single-entry unlink.
		_, err := os.Readlink(dir)
		return err == nil, nil
	}
	return false, nil
}
