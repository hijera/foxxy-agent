package session

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

func TestGoalChainUTF32ObjectiveLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "next.txt")
	for _, tc := range []struct {
		name        string
		bom, letter []byte
	}{
		{"little endian", []byte{0xff, 0xfe, 0, 0}, []byte{'A', 0, 0, 0}},
		{"big endian", []byte{0, 0, 0xfe, 0xff}, []byte{0, 0, 0, 'A'}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := append(tc.bom, bytes.Repeat(tc.letter, MaxGoalObjectiveRunes)...)
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			got, err := readGoalChainFile(path)
			if err != nil || got != strings.Repeat("A", MaxGoalObjectiveRunes) {
				t.Fatalf("read %d bytes: %v", len(got), err)
			}
			if err := os.WriteFile(path, append(data, tc.letter...), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := readGoalChainFile(path); err == nil {
				t.Fatal("accepted oversized UTF-32 objective")
			}
		})
	}
}
