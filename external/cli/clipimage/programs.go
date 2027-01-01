//go:build cli

package clipimage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/hijera/foxxycode-agent/internal/platform"
)

// maxProgramOutput bounds what a clipboard program may print: the picture as
// hex (osascript) is twice its size, as base64 (PowerShell) a third more.
const maxProgramOutput = 2*MaxBytes + 64<<10

// errOutputTooLarge ends a program that printed more than a picture can be.
var errOutputTooLarge error = &BadImageError{Err: errors.New("the clipboard image is too large")}

// cappedBuffer keeps at most max bytes and fails the write past them, which
// ends the copy from the program's pipe.
type cappedBuffer struct {
	buf  bytes.Buffer
	max  int
	over bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.max {
		b.over = true
		return 0, errOutputTooLarge
	}
	return b.buf.Write(p)
}

// RunProgram runs a program and returns its standard output; a non-zero exit
// is an error carrying the exit status. ctx bounds it, and the pipes are
// given up a second after the program is killed, so a helper that leaves a
// child holding them does not hang the read.
func RunProgram(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	limit := maxProgramOutput
	if (name == "wl-paste" && len(args) > 0 && (args[0] == "--list-types" || args[len(args)-1] == "text/uri-list")) ||
		(name == "osascript" && len(args) > 0 && args[len(args)-1] == macFile) {
		limit = maxListBytes
	}
	out := &cappedBuffer{max: limit}
	cmd.Stdout = out
	cmd.WaitDelay = time.Second
	platform.HideConsoleWindow(cmd)
	platform.AdaptCommand(cmd)
	if err := cmd.Run(); err != nil {
		if out.over || errors.Is(err, errOutputTooLarge) {
			if limit == maxListBytes {
				return nil, errListTooLarge
			}
			return nil, errOutputTooLarge
		}
		return out.buf.Bytes(), err
	}
	return out.buf.Bytes(), nil
}

// exitCode is the exit status a failed run reports (*exec.ExitError has
// one), or -1.
func exitCode(err error) int {
	var ee interface{ ExitCode() int }
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

// wl-paste cannot distinguish an empty clipboard from an unreachable
// compositor on a failed --list-types. Only that failure permits X fallback.
var errWaylandUnavailable = errors.New("cannot query Wayland clipboard")

// readWayland asks wl-paste which types the clipboard offers and takes the
// best picture, or the first picture file of a copied file list.
func readWayland(ctx context.Context, run func(context.Context, string, ...string) ([]byte, error)) (Image, error) {
	types, err := run(ctx, "wl-paste", "--list-types")
	if err != nil {
		if errors.Is(err, errOutputTooLarge) || errors.Is(err, errListTooLarge) {
			return Image{}, err
		}
		if exitCode(err) == 1 {
			err = ErrNoImage
		}
		return Image{}, fmt.Errorf("%w: %w", errWaylandUnavailable, err)
	}
	if len(types) > maxListBytes {
		return Image{}, errListTooLarge
	}
	var offered []string
	for line := range strings.Lines(string(types)) {
		if len(offered) >= maxFormats {
			return Image{}, errListTooLarge
		}
		offered = append(offered, line)
	}
	t := pickType(offered)
	if t == "" {
		return Image{}, ErrNoImage
	}
	data, err := run(ctx, "wl-paste", "--no-newline", "--type", t)
	if err != nil {
		return Image{}, err // errOutputTooLarge says the picture is too large
	}
	if t == "text/uri-list" {
		if len(data) > maxListBytes {
			return Image{}, errListTooLarge
		}
		return fromURIList(ctx, string(data))
	}
	return fromBytes(ctx, data, "")
}

// The AppleScript coercions of the macOS reader: a PNG, else a TIFF (what
// some apps put on the pasteboard), else the path of a copied file.
const (
	macPNG  = "the clipboard as «class PNGf»"
	macTIFF = "the clipboard as «class TIFF»"
	macFile = "POSIX path of (the clipboard as «class furl»)"
)

func readMac(ctx context.Context, run func(context.Context, string, ...string) ([]byte, error)) (Image, error) {
	for _, script := range []string{macPNG, macTIFF} {
		out, err := run(ctx, "osascript", "-e", script)
		if errors.Is(err, errOutputTooLarge) {
			return Image{}, err
		}
		if err != nil {
			continue
		}
		if data, ok := parseAppleData(string(out)); ok {
			return fromBytes(ctx, data, "")
		}
	}
	out, err := run(ctx, "osascript", "-e", macFile)
	if errors.Is(err, errListTooLarge) || len(out) > maxListBytes {
		return Image{}, errListTooLarge
	}
	if err != nil {
		return Image{}, ErrNoImage
	}
	// osascript appends one newline. All other whitespace belongs to the path.
	return fromFile(ctx, strings.TrimSuffix(string(out), "\n"))
}

// parseAppleData reads the «data XXXX0123ABCD…» form osascript prints for
// binary clipboard contents.
func parseAppleData(s string) ([]byte, bool) {
	s = strings.TrimSpace(s)
	const open = "«data "
	if !strings.HasPrefix(s, open) || !strings.HasSuffix(s, "»") {
		return nil, false
	}
	body := strings.TrimSuffix(strings.TrimPrefix(s, open), "»")
	if len(body) < 4 {
		return nil, false
	}
	data, err := hex.DecodeString(body[4:]) // past the four-letter type code
	if err != nil {
		return nil, false
	}
	return data, true
}

// windowsScript prints the clipboard picture as base64 PNG, or "FILE:" and
// the copied paths on separate lines, or exits 3 when there is neither.
var windowsScript = fmt.Sprintf(`[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$img = [System.Windows.Forms.Clipboard]::GetImage()
if ($img -eq $null) {
  $files = [System.Windows.Forms.Clipboard]::GetFileDropList()
  if ($files.Count -eq 0) { exit 3 }
  if ($files.Count -gt %d) { exit 4 }
  $size = 0
  foreach ($path in $files) { $size += [Console]::OutputEncoding.GetByteCount($path) + 1 }
  if ($size -gt %d) { exit 4 }
  [Console]::Out.Write('FILE:' + ($files -join [char]10))
  exit 0
}
$pixels = [long]$img.Width * [long]$img.Height
if ($pixels -le 0 -or $pixels -gt %d) { exit 5 }
# A stream over an existing array cannot grow. Reserve space for PNG
# framing and filters without allocating the full limit for a small paste.
$limit = %d
$capacity = [int][Math]::Min([long]$limit, 65536L + 8L * $pixels + 32L * $img.Height)
$buffer = [byte[]]::new($capacity)
$ms = [System.IO.MemoryStream]::new($buffer)
try {
  $ms.SetLength(0)
  $img.Save($ms, [System.Drawing.Imaging.ImageFormat]::Png)
  if ($ms.Length -gt $limit -or $ms.Length -eq 0) { exit 5 }
  [Console]::Out.Write([Convert]::ToBase64String($buffer, 0, [int]$ms.Length))
} catch {
  if ($capacity -eq $limit) { exit 5 }
  throw
} finally {
  $ms.Dispose()
  $img.Dispose()
}`, maxFileEntries, maxListBytes, MaxPixels, MaxBytes)

func readWindows(ctx context.Context, run func(context.Context, string, ...string) ([]byte, error)) (Image, error) {
	out, err := run(ctx, "powershell", "-NoProfile", "-NonInteractive", "-STA", "-Command", windowsScript)
	if err != nil {
		switch exitCode(err) {
		case 3:
			return Image{}, ErrNoImage
		case 4:
			return Image{}, errListTooLarge
		case 5:
			return Image{}, tooLarge()
		}
		return Image{}, err
	}
	return parseWindows(ctx, string(out))
}

func parseWindows(ctx context.Context, out string) (Image, error) {
	if err := ctx.Err(); err != nil {
		return Image{}, err
	}
	if path, ok := strings.CutPrefix(out, "FILE:"); ok {
		return fromURIList(ctx, path)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(out))
	if err != nil || len(data) == 0 {
		return Image{}, ErrNoImage
	}
	return fromBytes(ctx, data, "")
}
