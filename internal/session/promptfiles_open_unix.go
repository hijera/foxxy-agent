//go:build unix

package session

import (
	"os"
	"syscall"
)

func openAttachmentFile(root *os.Root, path string) (*os.File, error) {
	f, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, ErrFolderAttach
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, ErrNotRegularFile
	}
	return f, nil
}
