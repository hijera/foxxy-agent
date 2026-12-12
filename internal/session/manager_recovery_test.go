package session_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func TestStaleInitializationMarkerDoesNotOverwriteCompletedSession(t *testing.T) {
	root := t.TempDir()
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	id := "sess_stale_marker"
	a := session.NewManager(testConfig(), noopSender{}, noopRunner, slog.Default(), root, store)
	a.SetPreferredSessionID(id)
	if _, err := a.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: root}); err != nil {
		t.Fatal(err)
	}
	a.SessionByID(id).AddMessage(llm.Message{Role: llm.RoleUser, Content: "durable history"})
	if _, err := a.HandleSessionPrompt(context.Background(), acp.SessionPromptParams{
		SessionID: id,
		Prompt:    []acp.ContentBlock{{Type: acp.ContentTypeText, Text: "persist"}},
	}); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(store.SessionPath(id), ".foxxycode-initializing")
	if err := os.WriteFile(marker, []byte("initializing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b := session.NewManager(testConfig(), noopSender{}, noopRunner, slog.Default(), root, store)
	b.SetPreferredSessionID(id)
	if _, err := b.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: root}); err != nil {
		t.Fatal(err)
	}
	snap, err := store.ReadSnapshot(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Messages) == 0 {
		t.Fatal("session/new replaced the completed transcript with an empty one")
	}
}

func TestIncompleteInitializationMarkerIsNotLoadedOrOverwritten(t *testing.T) {
	root := t.TempDir()
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	id := "sess_incomplete_marker"
	if _, err := store.EnsureLayout(id); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(store.SessionPath(id), ".foxxycode-initializing")
	if err := os.WriteFile(marker, []byte("initializing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := session.NewManager(testConfig(), noopSender{}, noopRunner, slog.Default(), root, store)
	m.SetPreferredSessionID(id)
	if _, err := m.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: root}); err == nil {
		t.Fatal("an incomplete initialization was overwritten")
	}
	if _, err := m.HandleSessionLoad(context.Background(), acp.SessionLoadParams{SessionID: id}); err == nil {
		t.Fatal("an incomplete initialization was loaded")
	}
}

func TestDeferredRollbackPreservesPreexistingData(t *testing.T) {
	root := t.TempDir()
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	id := "sess_deferred_rollback"
	dir := store.SessionPath(id)
	if err := os.MkdirAll(filepath.Join(dir, "session.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(dir, "messages.json")
	if err := os.WriteFile(sentinel, []byte("recoverable transcript bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := session.NewManager(testConfig(), noopSender{}, noopRunner, slog.Default(), root, store)
	m.SetDeferNewSessionBundle(true)
	m.SetPreferredSessionID(id)
	if _, err := m.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: root}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.HandleSessionPrompt(context.Background(), acp.SessionPromptParams{
		SessionID: id,
		Prompt:    []acp.ContentBlock{{Type: acp.ContentTypeText, Text: "force save"}},
	}); err == nil {
		t.Fatal("the malformed pre-existing bundle unexpectedly saved")
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("rollback removed pre-existing data: %v", err)
	}
}

func TestCancelledAdmissionDoesNotAcquire(t *testing.T) {
	root := t.TempDir()
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	m := session.NewManager(testConfig(), noopSender{}, noopRunner, slog.Default(), root, store)
	res, err := m.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: root})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	unlock, err := m.AcquireComposerTurnLockWaiting(ctx, res.SessionID, m.SessionByID(res.SessionID), 0)
	if unlock != nil {
		unlock()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled admission returned unlock=%v err=%v", unlock != nil, err)
	}
}

func TestUnrelatedSessionsHaveIndependentCreationAdmission(t *testing.T) {
	root := t.TempDir()
	store := &session.FileStore{Root: filepath.Join(root, "sessions")}
	a := session.NewManager(testConfig(), noopSender{}, noopRunner, slog.Default(), root, store)
	b := session.NewManager(testConfig(), noopSender{}, noopRunner, slog.Default(), root, store)
	entered := make(chan struct{})
	release := make(chan struct{})
	a.SetInitialSaveHookForTest(func(string) {
		close(entered)
		<-release
	})
	aDone := make(chan error, 1)
	go func() {
		_, err := a.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: root})
		aDone <- err
	}()
	<-entered
	bDone := make(chan error, 1)
	go func() {
		_, err := b.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: root})
		bDone <- err
	}()
	select {
	case err := <-bDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("an unrelated session waited for another id's initial save")
	}
	close(release)
	if err := <-aDone; err != nil {
		t.Fatal(err)
	}
}

func TestPreferredSessionIDAccessRace(t *testing.T) {
	m := session.NewManager(testConfig(), noopSender{}, noopRunner, slog.Default(), t.TempDir(), nil)
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for range 100 {
			m.SetPreferredSessionID("sess_preferred_race")
			m.SetNextSessionOrigin("print")
		}
	}()
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _ = m.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: t.TempDir()})
		}()
	}
	close(start)
	wg.Wait()
}
