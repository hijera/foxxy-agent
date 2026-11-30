//go:build browser

package browser

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWaitForProfileRelease(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	profile := t.TempDir()
	port := listener.Addr().(*net.TCPAddr).Port
	data := fmt.Sprintf("%d\n/devtools/browser/test", port)
	if err := os.WriteFile(filepath.Join(profile, "DevToolsActivePort"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	released := make(chan struct{})
	time.AfterFunc(100*time.Millisecond, func() {
		_ = listener.Close()
		close(released)
	})
	waitForProfileRelease(profile, time.Second)
	select {
	case <-released:
	default:
		t.Fatal("profile was reported free while its DevTools listener was still open")
	}
	if profileInUse(profile) {
		t.Fatal("closed DevTools listener still marks the profile as occupied")
	}
}
