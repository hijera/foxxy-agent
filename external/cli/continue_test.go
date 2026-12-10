//go:build cli

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/session"
)

func writeSnapshotFixture(t *testing.T, root, id, cwd string, updatedAt time.Time) {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Marshal properly: Windows paths carry backslashes that would corrupt
	// hand-concatenated JSON.
	meta, err := json.Marshal(map[string]string{
		"id":        id,
		"cwd":       cwd,
		"updatedAt": updatedAt.UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session.json"), meta, 0o644); err != nil {
		t.Fatal(err)
	}
	// A conversation to continue holds a message: one nobody wrote in is left
	// out of the listing -c reads (issue #357).
	msgs := `{"version":1,"messages":[{"role":"user","content":"hello"}]}`
	if err := os.WriteFile(filepath.Join(dir, "messages.json"), []byte(msgs), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLatestSessionIDPicksTheNewestForThisFolder(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	other := filepath.Join(root, "elsewhere")
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	now := time.Now()
	writeSnapshotFixture(t, store.Root, "sess-old", work, now.Add(-2*time.Hour))
	writeSnapshotFixture(t, store.Root, "sess-new", work, now.Add(-1*time.Minute))
	writeSnapshotFixture(t, store.Root, "sess-other", other, now)

	id, err := latestSessionID(store, work, false)
	if err != nil {
		t.Fatalf("latestSessionID: %v", err)
	}
	if id != "sess-new" {
		t.Fatalf("picked %q, want sess-new", id)
	}
}

func TestLatestSessionIDFailsClearlyWhenTheFolderHasNoSessions(t *testing.T) {
	root := t.TempDir()
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	if err := os.MkdirAll(store.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := latestSessionID(store, filepath.Join(root, "empty"), false)
	if err == nil {
		t.Fatal("expected an error for a folder without sessions")
	}
}

func TestLatestPrintSessionFallsBackToUnmarkedLegacyRun(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	writeSnapshotFixture(t, store.Root, "sess-legacy-print", work, time.Now())
	id, err := latestSessionID(store, work, true)
	if err != nil {
		t.Fatal(err)
	}
	if id != "sess-legacy-print" {
		t.Fatalf("print continuation picked %q, want the legacy run", id)
	}
}

func TestLatestPrintSessionLegacyFallbackSkipsGatewaySessions(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	now := time.Now()
	writeSnapshotFixture(t, store.Root, "sess-legacy-print", work, now.Add(-time.Hour))
	writeSnapshotFixture(t, store.Root, "sess-gateway", work, now)
	metaPath := filepath.Join(store.Root, "sess-gateway", "session.json")
	meta, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	meta = []byte(strings.Replace(string(meta), `"updatedAt"`, `"origin":"gateway:telegram","updatedAt"`, 1))
	if err := os.WriteFile(metaPath, meta, 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := latestSessionID(store, work, true)
	if err != nil {
		t.Fatal(err)
	}
	if id != "sess-legacy-print" {
		t.Fatalf("print continuation picked %q, want the unmarked legacy run", id)
	}
}

func TestLatestPrintSessionLegacyFallbackRejectsAmbiguousSessions(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	now := time.Now()
	writeSnapshotFixture(t, store.Root, "sess-legacy-print", work, now.Add(-time.Hour))
	writeSnapshotFixture(t, store.Root, "sess-interactive", work, now)
	if _, err := latestSessionID(store, work, true); err == nil || !strings.Contains(err.Error(), "cannot identify") {
		t.Fatalf("ambiguous legacy continuation error = %v", err)
	}
}

func TestLatestPrintSessionIgnoresNewerInteractiveSessions(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	now := time.Now()
	writeSnapshotFixture(t, store.Root, "sess-print", work, now.Add(-time.Hour))
	writeSnapshotFixture(t, store.Root, "sess-interactive", work, now)
	metaPath := filepath.Join(store.Root, "sess-print", "session.json")
	meta, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	meta = []byte(strings.Replace(string(meta), `"updatedAt"`, `"origin":"print","updatedAt"`, 1))
	if err := os.WriteFile(metaPath, meta, 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := latestSessionID(store, work, true)
	if err != nil {
		t.Fatal(err)
	}
	if id != "sess-print" {
		t.Fatalf("print continuation picked %q, want sess-print", id)
	}
	id, err = latestSessionID(store, work, false)
	if err != nil {
		t.Fatal(err)
	}
	if id != "sess-interactive" {
		t.Fatalf("interactive continuation picked %q, want sess-interactive", id)
	}
}
