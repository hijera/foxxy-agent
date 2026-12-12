//go:build windows

package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRemoveSessionBundleDoesNotFollowBundleJunction(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(target, "keep.txt")
	if err := os.WriteFile(keep, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, sessionMetaFile), []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "sess_link")
	if err := exec.Command("cmd", "/d", "/c", "mklink", "/J", link, target).Run(); err != nil {
		t.Skipf("junction unavailable: %v", err)
	}
	unlocked := false
	if err := removeSessionBundleWithTurnLock(link, func() { unlocked = true }); err != nil {
		t.Fatal(err)
	}
	if !unlocked {
		t.Fatal("the turn lock was not released")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("delete followed the bundle junction into its target: %v", err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("the bundle link still exists: %v", err)
	}
}

func TestRemoveSessionBundleRemovesMetadataDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sess_bad_meta")
	meta := filepath.Join(dir, sessionMetaFile)
	if err := os.MkdirAll(meta, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(meta, "child"), []byte("block"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	unlocked := false
	if err := removeSessionBundleWithTurnLock(dir, func() { unlocked = true }); err != nil {
		t.Fatal(err)
	}
	if !unlocked {
		t.Fatal("the turn lock was not released")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the bundle still exists: %v", err)
	}
}
