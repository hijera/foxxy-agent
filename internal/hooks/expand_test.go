package hooks

import (
	"os"
	"path/filepath"
	"testing"
)

// hooks.files keeps a leading ~ as written for the loader to resolve, whichever
// separator follows it: ~/hooks.json on Unix, ~\hooks.json on Windows. Both
// spellings must name the same file (PR #128; the skills and subagents loaders
// already accept both).
func TestExpandFileResolvesALeadingTilde(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no user home directory")
	}
	sep := string(filepath.Separator)
	for in, want := range map[string]string{
		"~":                                     home,
		"~/hooks.json":                          filepath.Join(home, "hooks.json"),
		"~" + sep + "team" + sep + "hooks.json": filepath.Join(home, "team", "hooks.json"),
	} {
		if got := expandFile(in, t.TempDir(), "/agent-home"); got != filepath.Clean(want) {
			t.Errorf("expandFile(%q) = %q, want %q", in, got, filepath.Clean(want))
		}
	}
}
