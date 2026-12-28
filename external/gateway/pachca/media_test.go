//go:build gateway || gateway.pachca

package pachca

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/pachcafake"
)

// lockedBuffer is a log sink the worker goroutines may write while a test
// reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// A message with nothing written - what Pachca delivers for a file sent on
// its own - is answered: the bot reads text only, and the person would
// otherwise hear nothing (issue #509). A mention with no words is dropped
// with a reason in the log.
func TestMessageWithoutTextIsAnsweredAndLogged(t *testing.T) {
	e := newTestEnv(t, pachcafake.Options{IgnoreSelfMessages: true}, nil)
	logs := &lockedBuffer{}
	e.bot.log = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	e.startAt(t)

	e.dm(t, 1, "")
	e.tickUntilQuiet(t, 2)
	chat := e.fake.PersonalChat(1)
	waitFor(t, func() bool {
		for _, x := range e.fake.Messages(chat) {
			if x.UserID == e.fake.BotUserID() && strings.Contains(x.Content, "text") {
				return true
			}
		}
		return false
	}, "the answer to a message without text")
	if !strings.Contains(logs.String(), `msg="pachca: update refused" reason="no text"`) {
		t.Fatalf("the refusal was not logged:\n%s", logs.String())
	}

	e.dm(t, 1, "@foxxycode_bot")
	e.tickUntilQuiet(t, 2)
	waitFor(t, func() bool {
		return strings.Contains(logs.String(), `msg="pachca: update ignored" reason="empty message"`)
	}, "the logged drop")
	time.Sleep(50 * time.Millisecond)
	if e.runner.promptCount() != 0 {
		t.Fatal("a message without text ran a turn")
	}
	answers := 0
	for _, x := range e.fake.Messages(chat) {
		if x.UserID == e.fake.BotUserID() {
			answers++
		}
	}
	if answers != 1 {
		t.Fatalf("%d answers, want one to the message without text and none to the bare mention", answers)
	}
}

func TestFileNoticeWaitsBehindEarlierReply(t *testing.T) {
	e := newTestEnv(t, pachcafake.Options{IgnoreSelfMessages: true}, nil)
	gate := make(chan struct{})
	e.runner.mu.Lock()
	e.runner.gate = gate
	e.runner.mu.Unlock()
	e.startAt(t)
	e.dm(t, 1, "first")
	e.dm(t, 1, "")
	e.tickUntilQuiet(t, 2)
	waitFor(t, func() bool { return e.runner.promptCount() == 1 && len(e.fake.Events()) == 0 }, "the first turn and the queued file")
	notices := func() int {
		n := 0
		for _, x := range e.fake.Messages(e.fake.PersonalChat(1)) {
			if x.UserID == e.fake.BotUserID() && strings.Contains(x.Content, "only read text") {
				n++
			}
		}
		return n
	}
	before := notices()
	close(gate)
	e.bot.inFlight.Wait()
	if before != 0 || notices() != 1 || e.runner.promptCount() != 1 {
		t.Fatalf("file notices before=%d after=%d turns=%d", before, notices(), e.runner.promptCount())
	}
}
