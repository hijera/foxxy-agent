package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/bgtask"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// Only the IDE that owns this process has the write end of its stdin pipe.
// Checking work does not change it. Closing the pipe (also on IDE exit)
// requests the same supervisor shutdown as an interrupt, including on Windows.
func watchIDEParent(in io.Reader, out io.Writer, mgr *session.Manager, tasks *bgtask.Pool, stop context.CancelFunc) {
	defer stop()
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 || fields[0] != "status" {
			continue
		}
		status := "idle"
		if len(mgr.ActiveTurnSessionIDs()) != 0 || len(tasks.CountUnfinished()) != 0 {
			status = "busy"
		}
		_, _ = fmt.Fprintln(out, "foxxycode-status", fields[1], status)
	}
	mgr.CancelLocalTurns()
}
