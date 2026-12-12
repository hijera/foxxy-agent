//go:build unix

package session

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestOpenAttachmentFileSetsCloseOnExec(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("note"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	f, err := openAttachmentFile(root, filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	flags, err := unix.FcntlInt(f.Fd(), unix.F_GETFD, 0)
	if err != nil {
		t.Fatal(err)
	}
	if flags&syscall.FD_CLOEXEC == 0 {
		t.Fatal("attachment descriptor is inherited by child processes")
	}
}

func TestOpenAttachmentFileRejectsFIFONonBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "attachment.fifo")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	f, err := openAttachmentFile(root, filepath.Base(path))
	if f != nil {
		_ = f.Close()
		t.Fatal("a FIFO was opened as an attachment")
	}
	if !errors.Is(err, ErrNotRegularFile) {
		t.Fatalf("FIFO open error = %v, want ErrNotRegularFile", err)
	}
}

func TestReadWorkspaceUTF8RejectsSocketBeforeOpen(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "attachment.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	if _, _, err := ReadWorkspaceUTF8(root, "attachment.sock"); !errors.Is(err, ErrNotRegularFile) {
		t.Fatalf("socket attachment error = %v, want ErrNotRegularFile", err)
	}
}
