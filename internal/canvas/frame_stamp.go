package canvas

import (
	"crypto/sha256"
	"fmt"
)

// ReportStamp identifies the loaded page and its assets. A navigation
// within one directory or a rotation invalidates reports, a drag does not.
func (f Frame) ReportStamp() string {
	key := fmt.Sprintf("%s\x00%s\x00%s\x00%d\x00%s", f.Workspace, f.Root, f.Path, f.Gen, Stamp(f.Workspace, f.Root))
	sum := sha256.Sum256([]byte(key))
	return fmt.Sprintf("%x", sum[:16])
}
