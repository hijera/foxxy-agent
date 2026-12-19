package session

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGoalChainMoveFallbackNeverReplacesAnotherTask(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skip("no exclusive rename")
	}
	dir := t.TempDir()
	archive, path := filepath.Join(dir, "started.md"), filepath.Join(dir, "next.md")
	const task = "\xff\xfeA\x00"
	if err := os.WriteFile(archive, []byte(task), 0600); err != nil {
		t.Fatal(err)
	}
	if err := moveGoalChainFile(archive, path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, []byte("different task"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := moveGoalChainFile(archive, path); !errors.Is(err, os.ErrExist) {
		t.Fatalf("move conflict = %v", err)
	}
	if data, err := os.ReadFile(archive); err != nil || string(data) != "different task" {
		t.Fatalf("lost archive %q, err = %v", data, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != task {
		t.Fatalf("restored %q, err = %v", data, err)
	}
}
