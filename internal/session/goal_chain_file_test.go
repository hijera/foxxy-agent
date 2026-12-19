package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestGoalChainCopyFallbackNeverReplacesAnotherTask(t *testing.T) {
	dir := t.TempDir()
	archive, path := filepath.Join(dir, "started.md"), filepath.Join(dir, "next.md")
	const task = "\xff\xfeA\x00"
	if err := os.WriteFile(archive, []byte(task), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyGoalChainFile(archive, path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, []byte("different task"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyGoalChainFile(archive, path); !errors.Is(err, os.ErrExist) {
		t.Fatalf("copy conflict = %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != task {
		t.Fatalf("restored %q, err = %v", data, err)
	}
}
