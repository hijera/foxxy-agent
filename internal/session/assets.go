package session

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"log/slog"
	"math"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hijera/foxxycode-agent/internal/llm"
)

const (
	assetThumbnailMaxEdge   = 160
	assetThumbnailMaxPixels = 40_000_000
)

// SavePartsToAssets decodes every ImagePart DataURL and writes it to
// <sessionDir>/assets/<name> (read-only, 0o444).  Duplicate base names are
// disambiguated by inserting _1, _2, … before the extension.  The FilePath
// field of each part is populated in-place; parts without a DataURL are left
// unchanged.  When sessionDir is empty the function is a no-op.
func SavePartsToAssets(parts []llm.ImagePart, sessionDir string) error {
	return saveParts(parts, sessionDir, nil)
}

// AssetUpload owns the originals and thumbnails written for a prompt until
// its runner starts. Keep the identity of each file, not just its name.
type AssetUpload struct {
	settings *pictureSettings
	route    *pictureRoute
	parts    []llm.ImagePart
	files    map[string]os.FileInfo
}

// StageAssets writes a prompt's files before settings are committed. Defer
// Discard on success. The manager keeps the files once it starts the runner.
func StageAssets(parts []llm.ImagePart, sessionDir string) (*AssetUpload, error) {
	u := &AssetUpload{parts: parts, files: make(map[string]os.FileInfo)}
	if err := saveParts(parts, sessionDir, u); err != nil {
		u.Discard()
		return nil, err
	}
	return u, nil
}

func (u *AssetUpload) commit() {
	if u != nil {
		u.files = nil
	}
}

// Discard removes only the files still owned by an unaccepted prompt.
func (u *AssetUpload) Discard() {
	if u == nil {
		return
	}
	for path, original := range u.files {
		current, err := os.Lstat(path)
		if err != nil || !os.SameFile(original, current) {
			continue
		}
		if runtime.GOOS == "windows" {
			_ = os.Chmod(path, 0o644)
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			slog.Warn("discard rejected attachment", "error", err)
		}
	}
	u.files = nil
}

func saveParts(parts []llm.ImagePart, sessionDir string, upload *AssetUpload) error {
	if sessionDir == "" || len(parts) == 0 {
		return nil
	}
	assetsDir := AssetsPath(sessionDir)
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return fmt.Errorf("assets dir: %w", err)
	}
	seen := make(map[string]int, len(parts))
	for i := range parts {
		p := &parts[i]
		if p.DataURL == "" {
			continue
		}
		data, err := decodeDataURLBytes(p.DataURL)
		if err != nil {
			continue // best-effort; leave FilePath empty
		}
		name, err := uniqueAssetName(assetsDir, p.Name, seen)
		if err != nil {
			return fmt.Errorf("check asset name: %w", err)
		}
		dest := filepath.Join(assetsDir, name)
		if err := upload.write(dest, data); err != nil {
			return fmt.Errorf("write asset %s: %w", name, err)
		}
		p.FilePath = dest
		p.ThumbnailPath = ""
		thumb, ok := makeImageThumbnail(data)
		if !ok {
			continue
		}
		if err := os.MkdirAll(AssetThumbnailsPath(sessionDir), 0o755); err != nil {
			slog.Warn("create session thumbnail directory", "error", err)
			continue
		}
		thumbPath := AssetThumbnailPath(sessionDir, name)
		if err := upload.write(thumbPath, thumb); err != nil {
			slog.Warn("write session thumbnail", "name", name, "error", err)
			continue
		}
		p.ThumbnailPath = thumbPath
	}
	return nil
}

// Distinguish a refusal before generation from an error after the model
// may have consumed the prompt. Only the former can restore a sent draft.
var (
	ErrInvalidInlineFile = errors.New("data_url must be a non-empty base64 data URI (data:<media type>;base64,...)")
	ErrAttachmentSave    = errors.New("could not save the attachments in the session")
)

// ValidateInlineFile checks the same base64 that SavePartsToAssets will
// decode. A file need not be a picture (it can be a PDF, for example).
func ValidateInlineFile(dataURL string) error {
	header, payload, ok := strings.Cut(dataURL, ",")
	media, base64Header := strings.CutSuffix(header, ";base64")
	media, data := strings.CutPrefix(media, "data:")
	if !ok || !data || !base64Header || payload == "" {
		return ErrInvalidInlineFile
	}
	kind, _, err := mime.ParseMediaType(media)
	if err != nil || !strings.Contains(kind, "/") {
		return ErrInvalidInlineFile
	}
	if decoded, err := base64.StdEncoding.DecodeString(payload); err != nil || len(decoded) == 0 {
		return ErrInvalidInlineFile
	}
	return nil
}

// ErrPictureBudget lets a client refuse a prompt instead of quietly
// answering a question about a picture the provider would never see.
var ErrPictureBudget = errors.New("the pictures could not be fitted into the model request")

// PreparedPictures holds only the substitutions needed to send this set of
// pictures. The original data URLs still belong to the draft, queue and assets.
type PreparedPictures struct {
	copies       map[string]string
	count, bytes int
}

// PreparePictures checks delivery before acknowledging a queue entry or
// opening an HTTP stream. Do the expensive encoding once, outside queue locks.
func PreparePictures(parts []llm.ImagePart) (*PreparedPictures, error) {
	if len(parts) == 0 {
		return nil, nil
	}
	fitted := slices.Clone(parts)
	if err := fitPromptPictures(fitted); err != nil {
		return nil, err
	}
	p := &PreparedPictures{}
	for i, part := range fitted {
		if !llm.IsPicture(part) {
			continue
		}
		p.count++
		p.bytes += len(part.DataURL)
		if original := parts[i].DataURL; original != part.DataURL {
			if p.copies == nil {
				p.copies = make(map[string]string)
			}
			p.copies[original] = part.DataURL
		}
	}
	return p, nil
}

// Apply replaces the inline bytes only after the originals have been saved.
func (p *PreparedPictures) Apply(parts []llm.ImagePart) {
	if p == nil || len(p.copies) == 0 {
		return
	}
	for i := range parts {
		if small, ok := p.copies[parts[i].DataURL]; ok {
			parts[i].DataURL = small
		}
	}
}

// fitPromptPictures changes only the inline copy, reserving an equal share
// for each member of an oversized album.
func fitPromptPictures(parts []llm.ImagePart) error {
	count, total := 0, 0
	for _, p := range parts {
		if llm.IsPicture(p) {
			count++
			total += len(p.DataURL)
		}
	}
	if count > llm.MaxRequestPictures {
		return ErrPictureBudget
	}
	if count == 0 {
		return nil
	}
	share := llm.MaxRequestPictureBytes
	if total > share {
		share /= count
	}
	const prefix = "data:image/png;base64,"
	for i, p := range parts {
		if !llm.IsPicture(p) {
			continue
		}
		_, payload, _ := strings.Cut(p.DataURL, ",")
		if len(payload) <= llm.MaxPicturePayloadBytes && len(p.DataURL) <= share {
			continue
		}
		data, err := decodeDataURLBytes(p.DataURL)
		if err != nil {
			return ErrPictureBudget
		}
		// Four bytes per pixel, with headroom for PNG framing and filters.
		limit := min(llm.MaxPicturePayloadBytes, share-len(prefix))
		edge := int(math.Sqrt(float64(base64.StdEncoding.DecodedLen(limit)) * 0.95 / 4))
		small, ok := scaledPNG(data, assetThumbnailMaxPixels, edge)
		if !ok || base64.StdEncoding.EncodedLen(len(small)) > limit {
			return ErrPictureBudget
		}
		parts[i].DataURL = prefix + base64.StdEncoding.EncodeToString(small)
	}
	return nil
}

// makeImageThumbnail returns a PNG bounded to assetThumbnailMaxEdge while
// preserving aspect ratio. Unsupported or unreasonably large images keep their
// original asset but do not get a transcript preview.
func makeImageThumbnail(data []byte) ([]byte, bool) {
	return makeImageThumbnailWithin(data, assetThumbnailMaxPixels)
}

// makeImageThumbnailWithin is makeImageThumbnail for pictures of at most
// maxPixels: the whole picture is decoded to make the preview.
func makeImageThumbnailWithin(data []byte, maxPixels int64) ([]byte, bool) {
	return scaledPNG(data, maxPixels, assetThumbnailMaxEdge)
}

func scaledPNG(data []byte, maxPixels int64, edge int) ([]byte, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, false
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if pixels <= 0 || pixels > maxPixels {
		return nil, false
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	srcBounds := src.Bounds()
	srcW, srcH := srcBounds.Dx(), srcBounds.Dy()
	dstW, dstH := srcW, srcH
	if srcW > edge || srcH > edge {
		if srcW >= srcH {
			dstW = edge
			dstH = max(1, srcH*edge/srcW)
		} else {
			dstH = edge
			dstW = max(1, srcW*edge/srcH)
		}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		sy := srcBounds.Min.Y + y*srcH/dstH
		for x := 0; x < dstW; x++ {
			sx := srcBounds.Min.X + x*srcW/dstW
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, dst); err != nil {
		return nil, false
	}
	return encoded.Bytes(), true
}

// decodeDataURLBytes decodes the payload of a data URI.
// Supports base64-encoded and plain (URL-encoded) data URIs.
func decodeDataURLBytes(dataURL string) ([]byte, error) {
	comma := strings.IndexByte(dataURL, ',')
	if comma < 0 {
		return []byte(dataURL), nil
	}
	header := dataURL[:comma]
	payload := dataURL[comma+1:]
	if strings.Contains(strings.ToLower(header), ";base64") {
		return base64.StdEncoding.DecodeString(payload)
	}
	return []byte(payload), nil
}

// Use a portable component even when a session moves to another OS.
// ImagePart.Name remains the name supplied by the user.
var reservedDevice = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9¹²³]|lpt[1-9¹²³]|conin\$|conout\$) *($|\.)`)

func assetName(name string) string {
	name = name[strings.LastIndexAny(name, "/\\")+1:]
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("<>:\"|?*", r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimRight(name, " .")
	// Leave room for collision counters and the thumbnail suffix. Trimming
	// the shortened stem can expose a device name or remove the whole stem.
	const maxBytes = 180
	if len(name) > maxBytes {
		ext := filepath.Ext(name)
		if len(ext) > 32 {
			ext = ""
		}
		end := maxBytes - len(ext)
		for !utf8.RuneStart(name[end]) {
			end--
		}
		name = strings.TrimRight(name[:end], " .") + ext
	}
	if name == "" {
		return "file"
	}
	if reservedDevice.MatchString(name) {
		// Reserve a byte for the prefix even for a long device-name extension.
		if len(name) == maxBytes {
			_, size := utf8.DecodeLastRuneInString(name)
			name = strings.TrimRight(name[:len(name)-size], " .")
		}
		name = "_" + name
	}
	return name
}

// uniqueAssetName returns a base name that does not collide with an existing
// file in assetsDir. seen tracks how often each name was requested.
func uniqueAssetName(assetsDir, name string, seen map[string]int) (string, error) {
	base := assetName(name)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	for n := seen[base]; ; n++ {
		candidate := base
		if n > 0 {
			candidate = fmt.Sprintf("%s_%d%s", stem, n, ext)
		}
		// A dangling link also occupies a name. A lookup failure other
		// than a missing file is not permission to replace it.
		_, err := os.Lstat(filepath.Join(assetsDir, candidate))
		if os.IsNotExist(err) {
			seen[base] = n + 1
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
}

// writeReadOnly writes data to path atomically and sets permissions to 0o444.
func writeReadOnly(path string, data []byte) error {
	return (*AssetUpload)(nil).write(path, data)
}

func (u *AssetUpload) write(path string, data []byte) error {
	if u != nil {
		// A thumbnail with no matching original may already exist.
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			if err == nil {
				return os.ErrExist
			}
			return err
		}
	}
	// Write via a temp file in the same directory for atomicity.
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".asset.tmp.")
	if err != nil {
		return err
	}
	tmp := f.Name()
	committed := false
	defer func() {
		if !committed {
			if runtime.GOOS == "windows" {
				_ = os.Chmod(tmp, 0o644)
			}
			_ = os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	var original os.FileInfo
	if u != nil {
		// Lstat may resolve the file ID lazily on Windows. Capture it
		// from our open handle before another file can take its name.
		original, err = f.Stat()
		if err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o444); err != nil {
		return err
	}
	// Windows cannot replace a destination with the read-only attribute set.
	if runtime.GOOS == "windows" {
		if err := os.Chmod(path, 0o644); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		if runtime.GOOS == "windows" {
			_ = os.Chmod(path, 0o444)
		}
		return err
	}
	committed = true
	if u != nil {
		u.files[path] = original
	}
	return nil
}
