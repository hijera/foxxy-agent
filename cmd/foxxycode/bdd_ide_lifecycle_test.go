package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cucumber/godog"

	"github.com/hijera/foxxycode-agent/internal/bgtask"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func TestIDELifecycle(t *testing.T) {
	suite := godog.TestSuite{
		Name:    "ide-lifecycle",
		Options: &godog.Options{Format: "pretty", TestingT: t, Strict: true, Paths: []string{"../../features/ide_lifecycle.feature"}},
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			var mgr session.Manager
			var finish func()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			input, parent := io.Pipe()
			reader, output := io.Pipe()
			replies := bufio.NewReader(reader)
			t.Cleanup(func() { cancel(); _ = parent.Close(); _ = reader.Close() })
			context.AfterFunc(ctx, func() { _ = input.Close(); _ = output.Close() })
			sc.Step("^the IDE owns a server with an active turn$", func() {
				finish = mgr.MarkTurnActive("other-chat")
				go watchIDEParent(input, output, &mgr, bgtask.New(bgtask.Config{}), cancel)
			})
			check := func() error { _, err := io.WriteString(parent, "status 42\n"); return err }
			sc.Step("^the IDE checks for work before restarting$", check)
			sc.Step("^the turn finishes and the IDE checks again$", func() error { finish(); return check() })
			sc.Step("^the server reports (busy|idle) and keeps serving$", func(want string) error {
				line, err := replies.ReadString('\n')
				if err != nil || line != "foxxycode-status 42 "+want+"\n" || ctx.Err() != nil {
					return fmt.Errorf("reply %q, read %v, server %v", line, err, ctx.Err())
				}
				return nil
			})
			sc.Step("^the IDE closes its control pipe$", parent.Close)
			sc.Step("^the server requests normal shutdown$", func() error {
				<-ctx.Done()
				if ctx.Err() != context.Canceled {
					return ctx.Err()
				}
				return nil
			})
		},
	}
	if suite.Run() != 0 {
		t.Fatal("IDE lifecycle failed")
	}
}

type ideTask struct {
	done chan struct{}
	once sync.Once
}

func (h *ideTask) Wait() (int, error) { <-h.done; return 0, nil }
func (h *ideTask) Stop(time.Duration) error {
	h.once.Do(func() { close(h.done) })
	return nil
}
func (*ideTask) PID() int                    { return 0 }
func (*ideTask) ProcessStartedAt() time.Time { return time.Time{} }

func TestIDEActivityIncludesBackgroundWorkWithoutATurn(t *testing.T) {
	pool := bgtask.New(bgtask.Config{})
	defer pool.StopAll()
	_, err := pool.Launch(bgtask.Spec{SessionID: "other", Command: "job"}, func(string, io.Writer) (bgtask.Handle, error) {
		return &ideTask{done: make(chan struct{})}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	watchIDEParent(strings.NewReader("unknown\nstatus abc\n"), &out, &session.Manager{}, pool, func() {})
	if out.String() != "foxxycode-status abc busy\n" {
		t.Fatalf("unexpected status %q", out.String())
	}
}
