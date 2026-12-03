package session_test

import (
	"io"
	"sync"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/session"
)

type blockingBrowserClose struct {
	started chan struct{}
	release chan struct{}
}

func (b blockingBrowserClose) Close() error {
	close(b.started)
	<-b.release
	return nil
}

func TestForgetLiveSessionOnlyBlocksTheClosingSession(t *testing.T) {
	m, _, cwd := managerWithStore(t)
	newSession := func() *session.State {
		t.Helper()
		result, err := m.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: cwd})
		if err != nil {
			t.Fatal(err)
		}
		return m.SessionByID(result.SessionID)
	}
	closing, other := newSession(), newSession()
	browser := blockingBrowserClose{started: make(chan struct{}), release: make(chan struct{})}
	closing.SessionBrowser(func() io.Closer { return browser })

	forgot := make(chan struct{})
	go func() {
		defer close(forgot)
		m.ForgetLiveSession(closing.ID)
	}()
	release := sync.OnceFunc(func() { close(browser.release) })
	defer func() {
		release()
		<-forgot
	}()
	<-browser.started

	unrelated := make(chan *session.State, 1)
	go func() {
		unrelated <- m.SessionByID(other.ID)
	}()
	select {
	case got := <-unrelated:
		if got != other {
			t.Fatal("forgetting a session changed the other live session")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the other session is blocked by browser shutdown")
	}

	type loadResult struct {
		state *session.State
		err   error
	}
	reopened := make(chan loadResult, 1)
	go func() {
		st, err := m.LoadPersistedSession(t.Context(), closing.ID, cwd)
		reopened <- loadResult{state: st, err: err}
	}()
	select {
	case <-reopened:
		t.Fatal("the closing session was reopened before its browser released the profile")
	case <-time.After(100 * time.Millisecond):
	}
	release()

	select {
	case result := <-reopened:
		if result.err != nil || result.state == nil || result.state == closing {
			t.Fatalf("load after close = %p, %v; want a fresh session state", result.state, result.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("session did not reopen after browser shutdown")
	}
}
