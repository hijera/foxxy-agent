//go:build cli

package clipimage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/bmp"
)

func pngBytes(t testing.TB, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type fakeRun struct {
	answers map[string][]byte
	fail    map[string]error
	calls   []string
}

func (f *fakeRun) run(_ context.Context, name string, args ...string) ([]byte, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, key)
	if err, ok := f.fail[key]; ok {
		return nil, err
	}
	if out, ok := f.answers[key]; ok {
		return out, nil
	}
	return nil, errors.New("exit status 1")
}

type exitErr int

func (e exitErr) Error() string { return "exit status" }
func (e exitErr) ExitCode() int { return int(e) }

func env(goos string, vars map[string]string, bins ...string) Env {
	return Env{
		GOOS:   goos,
		Getenv: func(k string) string { return vars[k] },
		LookPath: func(b string) (string, error) {
			for _, have := range bins {
				if have == b {
					return "/usr/bin/" + b, nil
				}
			}
			return "", errors.New("not found")
		},
	}
}

func names(s []source) string {
	var out []string
	for _, x := range s {
		out = append(out, x.name)
	}
	return strings.Join(out, ",")
}

func TestPlanPicksTheDesktopsClipboard(t *testing.T) {
	x11 := func(context.Context, string) (Image, error) { return Image{}, ErrNoImage }
	cases := []struct {
		name string
		env  Env
		want string
	}{
		{"x11", env("linux", map[string]string{"DISPLAY": ":0"}), "x11"},
		{"wayland with xwayland", env("linux", map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "wayland-0"}, "wl-paste"), "wl-paste,x11"},
		{"wayland without wl-paste", env("linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}), ""},
		{"no desktop", env("linux", nil), ""},
		{"freebsd x11", env("freebsd", map[string]string{"DISPLAY": ":1"}), "x11"},
		{"macos", env("darwin", nil), "osascript"},
		{"windows", env("windows", nil), "powershell"},
	}
	for _, c := range cases {
		c.env.X11 = x11
		if got := names(plan(c.env)); got != c.want {
			t.Errorf("%s: plan %q, want %q", c.name, got, c.want)
		}
	}
	if _, err := Read(context.Background(), env("linux", nil)); err == nil || errors.Is(err, ErrNoImage) {
		t.Fatalf("no clipboard at all should say so, got %v", err)
	}
}

func TestWaylandFormatsPreventStaleX11Paste(t *testing.T) {
	for _, typ := range []string{"text/plain", "image/png"} {
		e := env("linux", map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "w"}, "wl-paste")
		e.Run = func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if args[0] == "--list-types" {
				return []byte(typ), nil
			}
			return []byte("damaged"), nil
		}
		e.X11 = func(context.Context, string) (Image, error) {
			t.Errorf("queried X11 after Wayland advertised %s", typ)
			return Image{}, ErrNoImage
		}
		if _, err := Read(t.Context(), e); err == nil || errors.Is(err, ErrNoImage) != (typ == "text/plain") {
			t.Errorf("%s: %v", typ, err)
		}
	}
}

func TestUnavailableWaylandFallsBackToX11(t *testing.T) {
	want := pngBytes(t, 3, 2)
	e := env("linux", map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "w"}, "wl-paste")
	// wl-paste exits 1 for an empty clipboard and for a compositor it cannot
	// reach alike (a stale WAYLAND_DISPLAY in tmux): X is asked next.
	f := &fakeRun{fail: map[string]error{"wl-paste --list-types": exitErr(1)}}
	e.Run = f.run
	x11Asked := false
	e.X11 = func(context.Context, string) (Image, error) { x11Asked = true; return fromBytes(t.Context(), want, "") }
	img, err := Read(context.Background(), e)
	if err != nil || !x11Asked || !bytes.Equal(img.Data, want) {
		t.Fatalf("a failing wl-paste kept X from answering: err %v, x11 asked %v", err, x11Asked)
	}
	// Both empty: no picture.
	e.X11 = func(context.Context, string) (Image, error) { return Image{}, ErrNoImage }
	if _, err := Read(context.Background(), e); !errors.Is(err, ErrNoImage) {
		t.Fatalf("both empty: %v", err)
	}
	// One empty and one holding a picture it cannot take: the person hears
	// why, not that the clipboard is empty.
	e.X11 = func(context.Context, string) (Image, error) {
		return fromBytes(t.Context(), []byte("not a picture"), "")
	}
	_, err = Read(context.Background(), e)
	var bad *BadImageError
	if !errors.As(err, &bad) || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("empty and undecodable: %v", err)
	}
	// One empty and one broken: the clipboard is empty, not broken.
	e.X11 = func(context.Context, string) (Image, error) { return Image{}, errors.New("connection refused") }
	if _, err := Read(context.Background(), e); !errors.Is(err, ErrNoImage) {
		t.Fatalf("empty and broken: %v", err)
	}
	// Only a broken source: its error.
	e.LookPath = func(string) (string, error) { return "", errors.New("none") }
	if _, err := Read(context.Background(), e); err == nil || errors.Is(err, ErrNoImage) {
		t.Fatalf("broken X alone: %v", err)
	}
}

func TestAPictureDeclaringTooManyPixelsIsRefusedBeforeDecoding(t *testing.T) {
	// A one-pixel PNG whose header is rewritten to claim 12000x12000:
	// decoding it would hold half a gigabyte.
	data := pngBytes(t, 1, 1)
	ihdr := data[8:] // past the signature: length, "IHDR", width, height, ...
	binary.BigEndian.PutUint32(ihdr[8:], 12000)
	binary.BigEndian.PutUint32(ihdr[12:], 12000)
	binary.BigEndian.PutUint32(ihdr[8+13:], crc32.ChecksumIEEE(ihdr[4:8+13]))
	_, err := fromBytes(t.Context(), data, "")
	if err == nil || !strings.Contains(err.Error(), "12000x12000") {
		t.Fatalf("a 144-megapixel picture: %v", err)
	}
}

func TestProgramOutputIsCapped(t *testing.T) {
	b := &cappedBuffer{max: 4}
	if _, err := b.Write([]byte("abcd")); err != nil || b.over {
		t.Fatalf("a write up to the cap: %v, over %v", err, b.over)
	}
	if _, err := b.Write([]byte("e")); !errors.Is(err, errOutputTooLarge) || !b.over {
		t.Fatalf("a write past the cap: %v", err)
	}
	// A picture too large for wl-paste's pipe is reported as too large,
	// not as an empty clipboard.
	f := &fakeRun{
		answers: map[string][]byte{"wl-paste --list-types": []byte("image/png\n")},
		fail:    map[string]error{"wl-paste --no-newline --type image/png": errOutputTooLarge},
	}
	_, err := readWayland(context.Background(), f.run)
	var bad *BadImageError
	if !errors.As(err, &bad) {
		t.Fatalf("an oversized wl-paste answer: %v", err)
	}
}

func TestReadWaylandTakesTheBestPicture(t *testing.T) {
	data := pngBytes(t, 4, 4)
	f := &fakeRun{answers: map[string][]byte{
		"wl-paste --list-types":                  []byte("text/plain\nimage/jpeg\nimage/png\n"),
		"wl-paste --no-newline --type image/png": data,
	}}
	img, err := readWayland(context.Background(), f.run)
	if err != nil {
		t.Fatal(err)
	}
	if img.MIME != "image/png" || !bytes.Equal(img.Data, data) || img.Picture.Bounds().Dx() != 4 {
		t.Fatalf("got %s %d bytes", img.MIME, len(img.Data))
	}
	f = &fakeRun{answers: map[string][]byte{"wl-paste --list-types": []byte("text/plain\nUTF8_STRING\n")}}
	if _, err := readWayland(context.Background(), f.run); !errors.Is(err, ErrNoImage) {
		t.Fatalf("text only: %v", err)
	}
}

func TestACopiedFileIsReadFromItsPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shot one.png")
	if err := os.WriteFile(path, pngBytes(t, 5, 5), 0o600); err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(dir, "notes.txt")
	_ = os.WriteFile(notes, []byte("hi"), 0o600)
	uri := "file://" + filepath.ToSlash(path)
	if !strings.HasPrefix(filepath.ToSlash(path), "/") {
		uri = "file:///" + filepath.ToSlash(path)
	}
	uri = strings.ReplaceAll(uri, " ", "%20")
	list := "# copied\nfile://" + filepath.ToSlash(notes) + "\n" + uri + "\n"
	f := &fakeRun{answers: map[string][]byte{
		"wl-paste --list-types":                      []byte("text/uri-list\n"),
		"wl-paste --no-newline --type text/uri-list": []byte(list),
	}}
	img, err := readWayland(context.Background(), f.run)
	if filepath.Separator != '/' {
		// A file URI of a drive path does not round-trip through url.Parse
		// the same way; the Windows reader names its file directly.
		img, err = parseWindows(t.Context(), "FILE:"+path)
	}
	if err != nil {
		t.Fatal(err)
	}
	if img.Name != "shot one.png" || img.MIME != "image/png" {
		t.Fatalf("got name %q mime %q", img.Name, img.MIME)
	}
}

func TestMacReaderParsesAppleScriptData(t *testing.T) {
	data := pngBytes(t, 2, 2)
	out := "«data PNGf" + strings.ToUpper(hex.EncodeToString(data)) + "»\n"
	got, ok := parseAppleData(out)
	if !ok || !bytes.Equal(got, data) {
		t.Fatal("the PNGf form did not decode")
	}
	if _, ok := parseAppleData("missing value"); ok {
		t.Fatal("plain text decoded as data")
	}
	f := &fakeRun{answers: map[string][]byte{"osascript -e " + macPNG: []byte(out)}}
	img, err := readMac(context.Background(), f.run)
	if err != nil || img.MIME != "image/png" {
		t.Fatalf("readMac: %v %s", err, img.MIME)
	}
	f = &fakeRun{}
	if _, err := readMac(context.Background(), f.run); !errors.Is(err, ErrNoImage) {
		t.Fatalf("an empty pasteboard: %v", err)
	}
}

func TestWindowsReader(t *testing.T) {
	data := pngBytes(t, 2, 3)
	img, err := parseWindows(t.Context(), base64.StdEncoding.EncodeToString(data)+"\r\n")
	if err != nil || img.Picture.Bounds().Dy() != 3 {
		t.Fatalf("base64 PNG: %v", err)
	}
	f := &fakeRun{fail: map[string]error{}}
	f.fail["powershell -NoProfile -NonInteractive -STA -Command "+windowsScript] = exitErr(3)
	if _, err := readWindows(context.Background(), f.run); !errors.Is(err, ErrNoImage) {
		t.Fatalf("exit 3 is an empty clipboard, got %v", err)
	}
}

func TestFormatsAModelDoesNotTakeBecomePNG(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 3))
	src.Set(1, 1, color.RGBA{0xff, 0, 0, 0xff})
	var buf bytes.Buffer
	if err := bmp.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	img, err := fromBytes(t.Context(), buf.Bytes(), "pic.bmp")
	if err != nil {
		t.Fatal(err)
	}
	if img.MIME != "image/png" || img.Name != "pic.png" {
		t.Fatalf("bmp became %s named %q", img.MIME, img.Name)
	}
	if _, err := png.Decode(bytes.NewReader(img.Data)); err != nil {
		t.Fatalf("the converted data is not PNG: %v", err)
	}
	if _, err := fromBytes(t.Context(), []byte("not a picture"), ""); err == nil || errors.Is(err, ErrNoImage) {
		t.Fatalf("garbage: %v", err)
	}
	if _, err := fromBytes(t.Context(), nil, ""); !errors.Is(err, ErrNoImage) {
		t.Fatalf("empty: %v", err)
	}
}

func TestProgramPipeCannotBypassLimit(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if _, err := w.Write([]byte("12345678")); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	b := &cappedBuffer{max: 4}
	if n, err := io.Copy(b, r); n > 4 || !errors.Is(err, errOutputTooLarge) || !b.over {
		t.Fatalf("copied %d bytes, over=%v, err=%v", n, b.over, err)
	}
}

func TestURIListOnlyLocalFilesAndImageErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo.png")
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	var bad *BadImageError
	if _, err := fromURIList(t.Context(), path+"\nnotes.txt"); !errors.As(err, &bad) {
		t.Fatalf("lost error: %v", err)
	}
	if err := os.WriteFile(path, pngBytes(t, 2, 2), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := fromURIList(t.Context(), "file://remote/"+strings.TrimPrefix(filepath.ToSlash(path), "/")); !errors.Is(err, ErrNoImage) {
		t.Fatalf("remote URI: %v", err)
	}
	if _, err := fromURIList(t.Context(), "file://localhost/"+strings.TrimPrefix(filepath.ToSlash(path), "/")); err != nil {
		t.Fatalf("localhost URI: %v", err)
	}
}

func TestXHandshakeHonorsCancellation(t *testing.T) {
	t.Setenv("XAUTHORITY", filepath.Join(t.TempDir(), "empty"))
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	display := fmt.Sprintf("127.0.0.1:%d", ln.Addr().(*net.TCPAddr).Port-6000)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := ReadX11(ctx, display); done <- err }()
	_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second))
	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(conn, make([]byte, 12)); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("handshake succeeded without a reply")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation did not end the handshake")
	}
	if _, err := io.Copy(io.Discard, conn); err != nil {
		t.Errorf("client left its connection open: %v", err)
	}
}

func TestWindowsFileListOverflow(t *testing.T) {
	_, err := readWindows(t.Context(), func(context.Context, string, ...string) ([]byte, error) { return nil, exitErr(4) })
	if !errors.Is(err, errListTooLarge) {
		t.Fatalf("oversized list: %v", err)
	}
}

func TestWindowsPathOutputEncoding(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("requires Windows PowerShell")
	}
	prefix, _, _ := strings.Cut(windowsScript, "Add-Type")
	raw, err := RunProgram(t.Context(), "powershell", "-NoProfile", "-NonInteractive", "-STA", "-Command", prefix+"[Console]::Out.Write('FILE:пример.png')")
	if err != nil || string(raw) != "FILE:пример.png" {
		t.Fatalf("path %q, err=%v", raw, err)
	}
}

func TestWindowsFileListChecksLocalPathsAndSkipsOtherFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(path, pngBytes(t, 2, 2), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if _, err := parseWindows(t.Context(), "FILE:shot.png"); !errors.Is(err, ErrNoImage) {
		t.Errorf("relative path: %v", err)
	}
	if runtime.GOOS == "windows" {
		if _, err := parseWindows(t.Context(), "FILE:\\\\?\\"+path); !errors.Is(err, ErrNoImage) {
			t.Errorf("device path: %v", err)
		}
	}
	img, err := parseWindows(t.Context(), "FILE:"+filepath.Join(dir, "readme.txt")+"\r\n"+path)
	if err != nil || img.Name != "shot.png" {
		t.Fatalf("file list: %q, %v", img.Name, err)
	}
}

func TestOversizeWaylandListDoesNotFallBackToX11(t *testing.T) {
	e := env("linux", map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "w"}, "wl-paste")
	e.Run = func(context.Context, string, ...string) ([]byte, error) { return nil, errListTooLarge }
	e.X11 = func(context.Context, string) (Image, error) {
		t.Fatal("queried X11 after wl-paste exceeded the format list limit")
		return Image{}, nil
	}
	if _, err := Read(t.Context(), e); !errors.Is(err, errListTooLarge) {
		t.Fatalf("list types: %v", err)
	}
}

func TestWaylandListFailureIsNotAnEmptyClipboard(t *testing.T) {
	_, err := readWayland(t.Context(), func(context.Context, string, ...string) ([]byte, error) { return nil, errOutputTooLarge })
	if !errors.Is(err, errOutputTooLarge) {
		t.Fatalf("list types: %v", err)
	}
}

func TestCopiedPathKeepsSpace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "other.png")
	if err := os.WriteFile(path, pngBytes(t, 2, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	// The requested file is absent. Its name ends in a space, before the
	// line break added by osascript. A distinct file without the space exists.
	requested := path + " "
	if _, err := fromFile(t.Context(), requested); err == nil {
		t.Fatal("test requires distinct path handling")
	}
	got, err := readMac(t.Context(), func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if len(args) > 0 && args[len(args)-1] == macFile {
			return []byte(requested + "\n"), nil
		}
		return nil, errors.New("no clipboard bitmap")
	})
	if err == nil {
		t.Fatalf("copied only the name with a trailing space, attached %q", got.Name)
	}
}

func TestClipboardListsPreservePathAndLimitMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "other.png")
	if err := os.WriteFile(path, pngBytes(t, 2, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{path + " ", " " + path} {
		if _, err := fromURIList(t.Context(), line+"\r\n"); err == nil {
			t.Errorf("unexpected URI match %q", line)
		}
		if _, err := parseWindows(t.Context(), "FILE:"+line); err == nil {
			t.Errorf("unexpected file match %q", line)
		}
	}
	for _, prefix := range []string{strings.Repeat("#\n", 4096), strings.Repeat("#", 1<<20) + "\n"} {
		if _, err := fromURIList(t.Context(), prefix+path); err == nil {
			t.Error("accepted oversized metadata")
		}
	}
	calls := 0
	_, err := readWayland(t.Context(), func(_ context.Context, _ string, args ...string) ([]byte, error) {
		calls++
		return []byte(strings.Repeat("text/plain\n", 4096) + "image/png"), nil
	})
	if err == nil || calls != 1 {
		t.Fatalf("unbounded format list: %v, %d calls", err, calls)
	}
}

func TestCancelledClipboardListStopsBeforeOpeningNextFile(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	_, err := readWayland(ctx, func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if args[0] == "--list-types" {
			return []byte("text/uri-list"), nil
		}
		cancel()
		return []byte(strings.Repeat("relative.png\n", maxFileEntries+1)), nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled list was still scanned: %v", err)
	}
}

func TestWindowsImageBoundsBeforeEncoding(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("requires Windows PowerShell")
	}
	capture := func(image string) ([]byte, error) {
		script := strings.Replace(windowsScript, "[System.Windows.Forms.Clipboard]::GetImage()", image, 1)
		return RunProgram(t.Context(), "powershell", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	}
	_, err := capture("[PSCustomObject]@{Width=65536; Height=65536}")
	if exitCode(err) != 5 {
		t.Fatalf("pixel limit should stop before calling Save: %v", err)
	}
	out, err := capture("[System.Drawing.Bitmap]::new(8, 4)")
	if err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(string(out))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 8 || cfg.Height != 4 {
		t.Fatalf("invalid capture %v %v", cfg, err)
	}
}
