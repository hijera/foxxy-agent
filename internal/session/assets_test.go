package session

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
)

func makeDataURL(mime, content string) string {
	enc := base64.StdEncoding.EncodeToString([]byte(content))
	return "data:" + mime + ";base64," + enc
}

func TestSavePartsToAssets_NoOp(t *testing.T) {
	// No sessionDir — nothing written, no error.
	parts := []llm.ImagePart{{DataURL: makeDataURL("text/plain", "hello"), Name: "a.txt"}}
	if err := SavePartsToAssets(parts, ""); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if parts[0].FilePath != "" {
		t.Fatalf("expected empty FilePath, got %q", parts[0].FilePath)
	}
}

func TestSavePartsToAssets_SingleFile(t *testing.T) {
	dir := t.TempDir()
	content := "The secret number is 42."
	parts := []llm.ImagePart{
		{DataURL: makeDataURL("text/plain", content), Name: "note.txt"},
	}
	if err := SavePartsToAssets(parts, dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := filepath.Join(AssetsPath(dir), "note.txt")
	if parts[0].FilePath != want {
		t.Fatalf("FilePath = %q, want %q", parts[0].FilePath, want)
	}
	got, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(got) != content {
		t.Fatalf("content = %q, want %q", string(got), content)
	}
	// Verify read-only permissions.
	fi, _ := os.Stat(want)
	if fi.Mode().Perm() != 0o444 {
		t.Fatalf("perm = %o, want 0444", fi.Mode().Perm())
	}
}

func TestSavePartsToAssets_MultipleFiles(t *testing.T) {
	dir := t.TempDir()
	parts := []llm.ImagePart{
		{DataURL: makeDataURL("text/plain", "file1"), Name: "doc.txt"},
		{DataURL: makeDataURL("text/plain", "file2"), Name: "doc.txt"}, // duplicate name
		{DataURL: makeDataURL("text/plain", "file3"), Name: "img.png"},
	}
	if err := SavePartsToAssets(parts, dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assetsDir := AssetsPath(dir)

	// First file should keep its name.
	if parts[0].FilePath != filepath.Join(assetsDir, "doc.txt") {
		t.Errorf("parts[0].FilePath = %q, want doc.txt", parts[0].FilePath)
	}
	// Duplicate should get a disambiguated name.
	if parts[1].FilePath == parts[0].FilePath {
		t.Errorf("duplicate file should have different path")
	}
	if parts[1].FilePath == "" {
		t.Errorf("duplicate file path should not be empty")
	}
	// Third file: different name, no collision.
	if parts[2].FilePath != filepath.Join(assetsDir, "img.png") {
		t.Errorf("parts[2].FilePath = %q, want img.png", parts[2].FilePath)
	}

	// All three files must have distinct paths and readable content.
	paths := map[string]bool{}
	for i, p := range parts {
		if paths[p.FilePath] {
			t.Errorf("parts[%d]: duplicate FilePath %q", i, p.FilePath)
		}
		paths[p.FilePath] = true
		if _, err := os.ReadFile(p.FilePath); err != nil {
			t.Errorf("parts[%d]: read %q: %v", i, p.FilePath, err)
		}
	}
}

func TestSavePartsToAssets_EmptyDataURL(t *testing.T) {
	dir := t.TempDir()
	parts := []llm.ImagePart{
		{DataURL: "", Name: "empty.txt"},
	}
	if err := SavePartsToAssets(parts, dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if parts[0].FilePath != "" {
		t.Fatalf("empty DataURL should leave FilePath empty")
	}
}

func TestSavePartsToAssets_CreatesPersistedImageThumbnail(t *testing.T) {
	dir := t.TempDir()
	src := image.NewRGBA(image.Rect(0, 0, 320, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 320; x++ {
			src.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y), B: 120, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, src); err != nil {
		t.Fatal(err)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
	parts := []llm.ImagePart{{DataURL: dataURL, Name: "wide.png"}}

	if err := SavePartsToAssets(parts, dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if parts[0].ThumbnailPath == "" {
		t.Fatal("expected ThumbnailPath to be populated")
	}
	if filepath.Dir(parts[0].ThumbnailPath) != AssetThumbnailsPath(dir) {
		t.Fatalf("thumbnail path %q is outside thumbnail directory", parts[0].ThumbnailPath)
	}
	f, err := os.Open(parts[0].ThumbnailPath)
	if err != nil {
		t.Fatalf("open thumbnail: %v", err)
	}
	defer func() { _ = f.Close() }()
	thumb, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode thumbnail: %v", err)
	}
	if got := thumb.Bounds().Dx(); got != 160 {
		t.Fatalf("thumbnail width = %d, want 160", got)
	}
	if got := thumb.Bounds().Dy(); got != 40 {
		t.Fatalf("thumbnail height = %d, want 40", got)
	}
}

// A name a client chose - a messenger's document name, a browser's file
// name - never lands outside the assets folder: "..", "." and a path are
// reduced to a plain name inside it.
func TestSavePartsToAssets_NamesStayInsideTheFolder(t *testing.T) {
	dir := t.TempDir()
	parts := []llm.ImagePart{
		{DataURL: makeDataURL("text/plain", "one"), Name: ".."},
		{DataURL: makeDataURL("text/plain", "two"), Name: "."},
		{DataURL: makeDataURL("text/plain", "three"), Name: "../../escape.txt"},
	}
	if err := SavePartsToAssets(parts, dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, p := range parts {
		if filepath.Dir(p.FilePath) != AssetsPath(dir) {
			t.Fatalf("part %d (%q) saved at %q, outside %q", i, p.Name, p.FilePath, AssetsPath(dir))
		}
	}
	if filepath.Base(parts[2].FilePath) != "escape.txt" {
		t.Fatalf("a path kept more than its last element: %q", parts[2].FilePath)
	}
}

func TestAssetNamesArePortableAndKeepOriginalMetadata(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"CON.pdf", "lpt1.txt", "dir\\bad:name?.pdf", strings.Repeat("ф", 257) + ".pdf"} {
		parts := []llm.ImagePart{{DataURL: makeDataURL("application/pdf", "pdf"), Name: name}}
		if err := SavePartsToAssets(parts, dir); err != nil {
			t.Fatal(err)
		}
		got := filepath.Base(parts[0].FilePath)
		if got == name || parts[0].Name != name || !utf8.ValidString(got) || len(got) > 200 || strings.ContainsAny(got, "\\:?") || filepath.Ext(got) != filepath.Ext(name) {
			t.Fatalf("asset %q was stored as %q", name, got)
		}
	}
}

func TestShortenedAssetNamesArePortable(t *testing.T) {
	for name, want := range map[string]string{
		"CON" + strings.Repeat(" ", 177) + "x":     "_CON",
		"NUL" + strings.Repeat(" ", 177) + "x.png": "_NUL.png",
		strings.Repeat(" ", 180) + "x":             "file",
	} {
		if got := assetName(name); got != want {
			t.Errorf("assetName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestThumbnailFailureKeepsOriginalsAndContinues(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(AssetThumbnailPath(dir, "first.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	url := makeDataURL("image/png", data.String())
	parts := []llm.ImagePart{{Name: "first.png", DataURL: url}, {Name: "second.png", DataURL: url}}
	if err := SavePartsToAssets(parts, dir); err != nil {
		t.Fatal(err)
	}
	for _, p := range parts {
		if saved, err := os.ReadFile(p.FilePath); err != nil || !bytes.Equal(saved, data.Bytes()) {
			t.Fatalf("saved %q: %v", p.Name, err)
		}
	}
	if parts[0].ThumbnailPath != "" || parts[1].ThumbnailPath == "" {
		t.Fatal("only the second preview should be available")
	}
}

func TestUniqueAssetNameRequiresConfirmedAbsence(t *testing.T) {
	// A NUL in the parent path fails lookup on all supported platforms.
	for _, n := range []int{0, 1} {
		got, err := uniqueAssetName("invalid\x00dir", "file.png", map[string]int{"file.png": n})
		if err == nil || got != "" {
			t.Fatalf("counter %d: assumed %q was free after a lookup error", n, got)
		}
	}
}

func TestFitPromptPicturesAlbumBudget(t *testing.T) {
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	// Trailing bytes make the original files large without generating
	// multiple huge images. Each fits alone, but not all six together.
	picture := makeDataURL("image/png", raw.String()+strings.Repeat("x", 3<<20))
	parts := []llm.ImagePart{{DataURL: makeDataURL("text/plain", "hi")}}
	for i := 0; i < 6; i++ {
		parts = append(parts, llm.ImagePart{DataURL: picture, FilePath: "original.png"})
	}
	if err := fitPromptPictures(parts); err != nil {
		t.Fatal(err)
	}
	size := 0
	for _, p := range parts[1:] {
		size += len(p.DataURL)
		data, err := decodeDataURLBytes(p.DataURL)
		if err != nil || p.FilePath != "original.png" {
			t.Fatalf("picture: %s %v", p.FilePath, err)
		}
		if _, err := png.Decode(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
	}
	if size > llm.MaxRequestPictureBytes || parts[0].DataURL != makeDataURL("text/plain", "hi") {
		t.Fatal("album exceeds request limit or changed its document")
	}
}

func TestFitPromptPicturesRejectsUnusableOversizedImage(t *testing.T) {
	parts := []llm.ImagePart{{DataURL: "data:image/png;base64," + strings.Repeat("A", llm.MaxPicturePayloadBytes+4)}}
	if err := fitPromptPictures(parts); err != ErrPictureBudget {
		t.Fatalf("expected size refusal, got %v", err)
	}
}

func TestQueuedPictureKeepsOriginalAndDeliversSmallerCopy(t *testing.T) {
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	original := raw.String() + strings.Repeat("x", 4<<20)
	file := acp.ImagePartRef{Name: "screen.png", DataURL: makeDataURL("image/png", original), Marker: 7}
	st := &State{}
	st.OpenMessageQueue()
	row, err := st.EnqueueMessageWithMode("[image #7]", QueueModeAfterTurn, []acp.ImagePartRef{file})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := st.TakeBackQueuedMessage(row.ID); !ok || len(got.ImageParts) != 1 || got.ImageParts[0] != file {
		t.Fatal("take-back did not return the original file and marker")
	}
	st.ReturnQueuedMessages([]QueuedMessage{row})
	batch, _ := st.TakeQueuedMessagesOrClose()
	cfg := &config.Config{Models: []config.ModelEntry{{Model: "stub/vision", Multimodal: true}}}
	delivered, note, err := PrepareQueuedFiles(cfg, "stub/vision", t.TempDir(), batch...)
	if err != nil || note != "" || len(delivered) != 1 {
		t.Fatalf("deliver %d files: %v %s", len(delivered), err, note)
	}
	saved, err := os.ReadFile(delivered[0].FilePath)
	if err != nil || string(saved) != original {
		t.Fatalf("original changed: %v", err)
	}
	data, err := decodeDataURLBytes(delivered[0].DataURL)
	if err != nil || len(delivered[0].DataURL) > llm.MaxPicturePayloadBytes {
		t.Fatalf("inline bytes: %d, err=%v", len(data), err)
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
}

func TestDiscardUploadKeepsEarlierFilesAndRemovesNewPreviews(t *testing.T) {
	dir := t.TempDir()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	part := llm.ImagePart{Name: "same.png", DataURL: makeDataURL("image/png", data.String())}
	saved := []llm.ImagePart{part}
	if err := SavePartsToAssets(saved, dir); err != nil {
		t.Fatal(err)
	}
	rejected := []llm.ImagePart{part}
	u, err := StageAssets(rejected, dir)
	if err != nil {
		t.Fatal(err)
	}
	u.Discard()
	for _, path := range []string{saved[0].FilePath, saved[0].ThumbnailPath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{rejected[0].FilePath, rejected[0].ThumbnailPath} {
		if _, err := os.Stat(path); path == "" || !os.IsNotExist(err) {
			t.Errorf("rejected upload at %q: %v", path, err)
		}
	}
}

func TestDiscardUploadKeepsReplacement(t *testing.T) {
	parts := []llm.ImagePart{{Name: "pic.png", DataURL: makeDataURL("image/png", "original")}}
	u, err := StageAssets(parts, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := parts[0].FilePath
	if err := os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	u.Discard()
	if got, err := os.ReadFile(path); err != nil || string(got) != "replacement" {
		t.Fatalf("replacement after discard: %q, %v", got, err)
	}
}
