//go:build miniapps

package miniapps

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestUploadedInputIsCopiedAndDeclaredResultSurvivesReload(t *testing.T) {
	store := NewStore(t.TempDir())
	app := coreValidApp()
	app.Inputs[0].Validation = Validation{Extensions: []string{".txt"}}
	app.Outputs = []Output{{ID: "download", Type: "file", Value: "result.txt", Renderer: "download"}}
	if err := store.CreateDraft(app, &SourceEvidence{}); err != nil {
		t.Fatal(err)
	}
	app, _ = store.GetDraft(app.ID)
	upload, err := store.PutUpload(app, "source", "hello world.txt", bytes.NewBufferString("uploaded contents"))
	if err != nil {
		t.Fatal(err)
	}
	runner := NewRunner(store, Executors{Tool: &runnerTestTool{fn: func(_ context.Context, req ToolRequest) (any, error) {
		args := req.Arguments.(map[string]any)
		data, err := os.ReadFile(filepath.Join(req.Workspace, args["path"].(string)))
		if err != nil {
			return nil, err
		}
		return "done", os.WriteFile(filepath.Join(req.Workspace, "result.txt"), data, 0o600)
	}}})
	run, err := runner.RunPortable(context.Background(), app, map[string]any{"source": map[string]any{"upload_id": upload.ID}}, nil)
	if err != nil || run.Status != RunSucceeded {
		t.Fatalf("run=%+v err=%v", run, err)
	}
	if len(run.Files) != 1 || run.Files[0].Name != "result.txt" {
		t.Fatalf("files=%+v", run.Files)
	}
	reloaded := NewStore(store.Root())
	file, _, err := reloaded.OpenRunFile(run.ID, run.Files[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(file)
	if err != nil || string(data) != "uploaded contents" {
		t.Fatalf("data=%q err=%v", data, err)
	}
}

func TestUploadRejectsWrongInputAndChangedRevision(t *testing.T) {
	store := NewStore(t.TempDir())
	app := coreValidApp()
	if _, err := store.PutUpload(app, "unknown", "a.txt", bytes.NewBufferString("a")); err == nil {
		t.Fatal("unknown input accepted")
	}
	app.Revision = "revision-one"
	upload, err := store.PutUpload(app, "source", "a.txt", bytes.NewBufferString("a"))
	if err != nil {
		t.Fatal(err)
	}
	app.Revision = "revision-two"
	if _, err := store.UploadForInput(app, app.Inputs[0], upload.ID); err == nil {
		t.Fatal("stale upload accepted")
	}
	if _, err := store.PutUpload(app, "source", "../a.txt", bytes.NewBufferString("a")); err == nil {
		t.Fatal("unsafe filename accepted")
	}
}

func TestSlowUploadDoesNotBlockDraftMutation(t *testing.T) {
	store := NewStore(t.TempDir())
	app := coreValidApp()
	if err := store.CreateDraft(app, nil); err != nil {
		t.Fatal(err)
	}
	reader := &blockingUploadReader{started: make(chan struct{}), release: make(chan struct{})}
	result := make(chan error, 1)
	go func() {
		_, err := store.PutUpload(app, "source", "slow.txt", reader)
		result <- err
	}()
	select {
	case <-reader.started:
	case <-time.After(2 * time.Second):
		close(reader.release)
		t.Fatal("upload did not begin reading its body")
	}
	second := coreValidApp()
	second.ID = "unrelated-draft"
	created := make(chan error, 1)
	go func() { created <- store.CreateDraft(second, nil) }()
	select {
	case err := <-created:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(500 * time.Millisecond):
		close(reader.release)
		if err := <-result; err != nil {
			t.Fatalf("slow upload failed after release: %v", err)
		}
		t.Fatal("slow upload held the store mutation lock")
	}
	close(reader.release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

type blockingUploadReader struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (r *blockingUploadReader) Read(p []byte) (int, error) {
	r.once.Do(func() { close(r.started) })
	<-r.release
	return copy(p, []byte("contents")), io.EOF
}

// Windows device names and trailing dot/space spellings round-trip through
// manifests and download headers, where Win32 re-interprets them; uploads
// reject them outright.
func TestUploadRejectsWindowsReservedNames(t *testing.T) {
	store := NewStore(t.TempDir())
	app := coreValidApp()
	for _, name := range []string{"CON", "con.txt", "NUL", "com1", "lpt9.TXT", "report.txt.", "report.txt ", "aux"} {
		if _, err := store.PutUpload(app, "source", name, bytes.NewBufferString("a")); err == nil {
			t.Fatalf("reserved Windows name %q accepted", name)
		}
	}
	if _, err := store.PutUpload(app, "source", "console.log", bytes.NewBufferString("a")); err != nil {
		t.Fatalf("an ordinary name containing a reserved word was rejected: %v", err)
	}
}

func TestUploadEnforcesContentAndSizeAndResultRejectsTampering(t *testing.T) {
	store := NewStore(t.TempDir())
	app := coreValidApp()
	maximum := int64(3)
	app.Inputs[0].Validation.MaxTotalBytes = &maximum
	if _, err := store.PutUpload(app, "source", "data.txt", bytes.NewBufferString("1234")); !errors.Is(err, ErrUploadTooLarge) {
		t.Fatalf("size err=%v", err)
	}
	app.Inputs[0].Validation = Validation{MediaTypes: []string{"image/png"}}
	if _, err := store.PutUpload(app, "source", "fake.png", bytes.NewBufferString("not an image")); err == nil {
		t.Fatal("declared image accepted non-image content")
	}
	app.Inputs[0].Validation = Validation{}
	upload, uploadErr := store.PutUpload(app, "source", "console.txt", bytes.NewBufferString("ok"))
	if uploadErr != nil {
		t.Fatal(uploadErr)
	}
	app.Outputs = []Output{{ID: "download", Type: "file", Value: "result.txt"}}
	runner := NewRunner(store, Executors{Tool: &runnerTestTool{fn: func(_ context.Context, req ToolRequest) (any, error) {
		return "ok", os.WriteFile(filepath.Join(req.Workspace, "result.txt"), []byte("original"), 0o600)
	}}})
	run, err := runner.RunPortable(context.Background(), app, map[string]any{"source": map[string]any{"upload_id": upload.ID}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(run.LogPath), "workspace", "result.txt")
	if err := os.WriteFile(path, []byte("modified"), 0o600); err != nil {
		t.Fatal(err)
	}
	if file, _, err := store.OpenRunFile(run.ID, run.Files[0].ID); err == nil {
		_ = file.Close()
		t.Fatal("changed result accepted")
	}
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if file, _, err := store.OpenRunFile(run.ID, run.Files[0].ID); err == nil {
		_ = file.Close()
		t.Fatal("linked result accepted")
	}
}

func TestVerificationUploadSurvivesStagingRemoval(t *testing.T) {
	store := NewStore(t.TempDir())
	app := coreValidApp()
	if err := store.CreateDraft(app, &SourceEvidence{}); err != nil {
		t.Fatal(err)
	}
	app, _ = store.GetDraft(app.ID)
	upload, err := store.PutUpload(app, "source", "source.txt", bytes.NewBufferString("private source fixture"))
	if err != nil {
		t.Fatal(err)
	}
	inputs := map[string]any{"source": map[string]any{"upload_id": upload.ID}}
	if err := store.RecordFileInputs(app, inputs); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteUpload(app.ID, upload.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(store.Root()).UploadForInput(app, app.Inputs[0], upload.ID); err != nil {
		t.Fatalf("pinned fixture lost: %v", err)
	}
}

// A file input handed over as a raw path — the shape fixture replays and
// distilled command documents use — binds to the declared extension rule just
// like an upload reference does. Existence is not demanded: a command profile
// may receive a path for bytes the operator supplies out of band, so a
// recording run against a path with no file still succeeds.
func TestRunAppliesDeclaredExtensionsToRawFileInputs(t *testing.T) {
	store := NewStore(t.TempDir())
	app := coreValidApp()
	runner := NewRunner(store, Executors{Tool: &runnerTestTool{}})

	app.Inputs[0].Validation.Extensions = []string{".mp3"}
	run, err := runner.RunPortable(context.Background(), app, map[string]any{"source": "take.txt"}, nil)
	if err == nil || run.Status != RunFailed || !strings.Contains(run.Error, "expects a .mp3 file") {
		t.Fatalf("extension mismatch = %#v, error=%v", run, err)
	}

	run, err = runner.RunPortable(context.Background(), app, map[string]any{"source": "take.mp3"}, nil)
	if err != nil || run.Status != RunSucceeded {
		t.Fatalf("matching extension = %#v, error=%v", run, err)
	}

	app.Inputs[0].Validation.Extensions = nil
	run, err = runner.RunPortable(context.Background(), app, map[string]any{"source": "take.mp3"}, nil)
	if err != nil || run.Status != RunSucceeded {
		t.Fatalf("undeclared extensions = %#v, error=%v", run, err)
	}
}
