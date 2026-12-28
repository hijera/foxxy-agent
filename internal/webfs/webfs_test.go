package webfs

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
)

type partialDir struct{ fs.ReadDirFile }

func (d partialDir) ReadDir(n int) ([]fs.DirEntry, error) {
	entries, err := d.ReadDirFile.ReadDir(n)
	if err != nil {
		return nil, err
	}
	return entries, fs.ErrPermission
}

func TestReadDirFiltersPartialResults(t *testing.T) {
	files := fstest.MapFS{".env": {}, "index.html": {}}
	f, err := files.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	d := dotHiddenDir{File: f, dir: partialDir{f.(fs.ReadDirFile)}}
	entries, err := d.ReadDir(0)
	if !errors.Is(err, fs.ErrPermission) || len(entries) != 1 || entries[0].Name() != "index.html" {
		t.Fatalf("ReadDir returned %v, %v, want only index.html and permission error", entries, err)
	}
}

type failedStatFile struct {
	fs.File
	closed bool
}

func (f *failedStatFile) Open(string) (fs.File, error) { return f, nil }
func (f *failedStatFile) Stat() (fs.FileInfo, error)   { return nil, fs.ErrPermission }
func (f *failedStatFile) Close() error {
	f.closed = true
	return nil
}

func TestOpenClosesFileOnStatFailure(t *testing.T) {
	f := &failedStatFile{}
	got, err := (DotHiddenFS{Files: f}).Open("index.html")
	if got != nil || !errors.Is(err, fs.ErrPermission) || !f.closed {
		t.Fatalf("Open returned %v, %v, closed=%v", got, err, f.closed)
	}
}

func TestHasDotSegmentSeesEveryKindOfSeparator(t *testing.T) {
	for p, want := range map[string]bool{
		"/site/index.html": false,
		"/site/.env":       true,
		"/.git/config":     true,
		`/assets\.env`:     true,
		`/a\b/c.js`:        false,
		"/a/./b":           true,
	} {
		if got := HasDotSegment(p); got != want {
			t.Errorf("HasDotSegment(%q) = %v, want %v", p, got, want)
		}
	}
}
