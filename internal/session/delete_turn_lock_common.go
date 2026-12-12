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
	// Go reports Windows reparse points, including junctions and cloud
	// placeholders, as irregular. Unlink every such directory itself rather
	// than risking a recursive delete through a target whose tag we do not know.
	return info.Mode()&os.ModeIrregular != 0, nil
}
