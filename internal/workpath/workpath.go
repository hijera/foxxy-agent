package workpath

import (
	"path/filepath"
	"runtime"
	"strings"
)

var caseInsensitive = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

// Canonical returns the form two spellings of one folder share.
func Canonical(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return filepath.Clean(abs)
}

// Same reports whether two paths name the same folder.
func Same(a, b string) bool {
	ca, cb := Canonical(a), Canonical(b)
	if ca == cb {
		return true
	}
	return caseInsensitive && strings.EqualFold(ca, cb)
}

// CaseInsensitive reports whether the platform's default filesystem folds case.
func CaseInsensitive() bool { return caseInsensitive }
