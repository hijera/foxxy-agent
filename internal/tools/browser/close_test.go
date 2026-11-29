//go:build browser

package browser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/hijera/foxxycode-agent/internal/platform"
)

// The root tab owns the browser context, while child tabs have their own
// cancellation functions. Closing that page must leave the other tab usable,
// and ending the session must still wait for the whole Chrome process tree.
func TestCloseWaitsAfterRootTabClosed(t *testing.T) {
	newTestManager(t)
	profile := profileDirFor(t.TempDir())
	b, err := launch(testBrowserConfig(), profile)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			b.close()
		}
	})
	root := b.currentID
	id, err := b.newTab()
	if err != nil {
		t.Fatalf("new tab: %v", err)
	}
	if err := b.selectTab(id); err != nil {
		t.Fatalf("select child tab: %v", err)
	}
	if err := b.closeTab(root); err != nil {
		t.Fatalf("close root tab: %v", err)
	}
	var result int
	if err := b.run(chromedp.Evaluate("1 + 1", &result)); err != nil || result != 2 {
		t.Fatalf("child tab after root closes: result=%d, err=%v", result, err)
	}
	tree := platform.CaptureProcessTree(b.chromePID)
	defer tree.Release()
	b.close()
	closed = true
	if !tree.WaitExit(0) {
		t.Error("close returned while a Chrome child process was still running")
	}
	if err := os.RemoveAll(profile); err != nil {
		t.Errorf("profile is still held after closing multiple tabs: %v", err)
	}
}

// Closing a browser has to mean Chrome and everything it spawned are gone, not
// only the one process chromedp started. Chrome's renderers, GPU process and
// crashpad handler are separate processes that leave a moment later, and until
// the crashpad handler does it keeps CrashpadMetrics-active.pma mapped inside
// the profile directory - which on Windows makes that directory undeletable.
//
// The symptom was a test suite that cleaned up after itself fine on its own and
// failed to on a busy machine, because the race is with how long Chrome's
// children take to notice the browser is gone.
func TestCloseWaitsForEverythingChromeSpawned(t *testing.T) {
	newTestManager(t)

	profile := profileDirFor(t.TempDir())
	b, err := launch(testBrowserConfig(), profile)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if b.chromePID == 0 {
		t.Fatal("launch recorded no Chrome process, so close has nothing to wait for")
	}

	// Captured while Chrome is still running, for the same reason close does it
	// there: once the leader is gone nothing can tell its children from a
	// stranger holding its pid.
	tree := platform.CaptureProcessTree(b.chromePID)
	defer tree.Release()

	b.close()

	// Zero grace: close is the thing that was supposed to have waited.
	if !tree.WaitExit(0) {
		t.Error("close() returned while a process Chrome had spawned was still running")
	}
	if err := os.RemoveAll(profile); err != nil {
		t.Errorf("the profile directory is still held after close(): %v", err)
	}
}

// Chrome records a clean shutdown in the profile itself. Process-exit and
// directory-removal assertions also pass when Chrome is killed, so they cannot
// catch a regression that skips the graceful DevTools shutdown.
func TestCloseLeavesProfileMarkedAsCleanlyExited(t *testing.T) {
	newTestManager(t)

	profile := profileDirFor(t.TempDir())
	b, err := launch(testBrowserConfig(), profile)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			b.close()
		}
	})

	b.close()
	closed = true

	preferencesPath := filepath.Join(profile, "Default", "Preferences")
	data, err := os.ReadFile(preferencesPath)
	if err != nil {
		t.Fatalf("read Chrome preferences after close: %v", err)
	}
	var preferences struct {
		Profile struct {
			ExitType string `json:"exit_type"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(data, &preferences); err != nil {
		t.Fatalf("decode Chrome preferences after close: %v", err)
	}
	if preferences.Profile.ExitType != "Normal" {
		t.Errorf("Chrome profile exit_type = %q, want %q after graceful close", preferences.Profile.ExitType, "Normal")
	}
}

// The Chrome command is chromedp's, and the only hook onto it also replaces
// chromedp's own setup of it. Losing the pid is what silently turns close back
// into the version that did not wait, so it is worth one assertion of its own.
func TestLaunchRecordsTheChromeProcess(t *testing.T) {
	newTestManager(t)

	b, err := launch(testBrowserConfig(), "")
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	defer b.close()

	if b.chromePID <= 0 {
		t.Fatalf("chromePID = %d, want the pid of the browser chromedp started", b.chromePID)
	}
	if b.chromePID == os.Getpid() {
		t.Fatal("chromePID is this process, not the browser")
	}
}

// A session restart closes its browser and launches the next one on the same
// profile directory with no pause in between. close asks Chrome to exit through
// DevTools so the profile is written by the time it returns: a browser killed
// mid-write leaves the directory held (Windows) or half-written, and the launch
// that follows is what trips over it.
func TestCloseLeavesTheProfileReadyForTheNextLaunch(t *testing.T) {
	newTestManager(t)

	profile := profileDirFor(t.TempDir())
	first, err := launch(testBrowserConfig(), profile)
	if err != nil {
		t.Fatalf("first launch: %v", err)
	}
	if err := first.run(chromedp.Navigate("data:text/html,<title>closed</title>")); err != nil {
		t.Fatalf("navigate before close: %v", err)
	}

	started := time.Now()
	first.close()
	if elapsed := time.Since(started); elapsed >= browserExitGrace {
		t.Errorf("close() took %v: the graceful shutdown ran out its budget instead of finishing", elapsed)
	}

	// Straight away, with no pause: this is the sequence a session restart runs.
	second, err := launch(testBrowserConfig(), profile)
	if err != nil {
		t.Fatalf("launch on the profile close() released: %v", err)
	}
	defer second.close()

	var title string
	if err := second.run(chromedp.Title(&title)); err != nil {
		t.Fatalf("run in the reopened browser: %v", err)
	}
}
