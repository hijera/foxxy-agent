package session

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCanonicalTurnAliasFoldsCaseOnlyOnCaseInsensitivePlatforms(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "CaseSensitive")
	canonical := canonicalTurnAlias(dir)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		if canonical != strings.ToLower(canonical) {
			t.Fatalf("canonical alias = %q, want folded case", canonical)
		}
		return
	}
	if canonical != filepath.Clean(dir) {
		t.Fatalf("canonical alias = %q, want case preserved as %q", canonical, dir)
	}
}
