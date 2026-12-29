//go:build cli

package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EvilFreelancer/coddy-agent/external/cli/xutil"
	"github.com/hijera/foxxycode-agent/external/cli/clipimage"
	"github.com/hijera/foxxycode-agent/external/cli/markup/xwindow"
	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/remote"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// Pictures in the prompt. ctrl+v (alt+v where the terminal keeps ctrl+v for
// its own paste) takes the picture the clipboard holds; on a desktop with an
// X display it first opens in the markup window (external/cli/markup), where
// Done attaches it as marked up and Cancel drops it. An attached picture is an
// [image #N] marker in the editor, deleted as one piece; the prompt sent
// carries the pictures whose markers it still holds, and the marker text, so
// the model can tell which picture a sentence means.

// pastedImage is a picture attached to the prompt being written.
type pastedImage struct {
	sessionID string
	dataURL   string
	name      string
}

// maxPastedImages bounds the pictures the console remembers: a prompt
// recalled from history attaches its pictures again while they are among the
// last this many.
const maxPastedImages = 32
const maxPastedBytes = 96 << 20 // encoded data URLs across all sessions

var imageMarkerRE = regexp.MustCompile(`\[image #(\d+)\]`)

// imageIO is how the console reads the clipboard and marks a picture up,
// replaced by tests.
type imageIO struct {
	read func(ctx context.Context) (clipimage.Image, error)
	// edit is nil without a display to open the markup window on.
	edit func(ctx context.Context, img image.Image) (png []byte, ok bool, err error)
}

// systemImageIO reads the desktop's clipboard and opens the markup window on
// the X display the environment names.
func systemImageIO(getenv func(string) string) imageIO {
	io := imageIO{read: func(ctx context.Context) (clipimage.Image, error) {
		return clipimage.Read(ctx, clipimage.Env{
			GOOS:     runtime.GOOS,
			Getenv:   getenv,
			LookPath: exec.LookPath,
			Run:      clipimage.RunProgram,
			X11:      clipimage.ReadX11,
		})
	}}
	if display := xutil.DisplayName(getenv); display != "" {
		io.edit = func(ctx context.Context, img image.Image) ([]byte, bool, error) {
			return xwindow.Edit(ctx, display, img)
		}
	}
	return io
}

// clipboardReadTimeout bounds reading the clipboard, so a helper program
// stuck on a frozen clipboard owner does not keep the paste busy for the
// rest of the session. The markup window has no bound: it waits for a person.
var clipboardReadTimeout = 15 * time.Second

// A follow-up, including after_turn, runs under the active turn's
// settings. A selection armed for the next standalone turn does not apply.
func (a *App) pictureModel(text string) string {
	return a.pictureModelFor(text, a.turnActive || a.remoteTurnActive)
}

func (a *App) pictureModelFor(text string, queued bool) string {
	if !queued {
		return session.PromptModelID(a.modelID, a.foot.overrides, text)
	}
	model := a.modelID
	for _, o := range a.foot.overrides {
		if o.Setting == session.SettingModel && o.Active {
			model = o.Value
			break
		}
	}
	return session.PromptModelID(model, nil, text)
}

func (a *App) modelTakesPictures() bool {
	return a.takesPictures(a.pictureModel(a.editor.PendingText()))
}

func (a *App) takesPictures(model string) bool {
	if a.remoteURL != "" {
		if catalog, ok := a.mgr.(interface{ ModelMultimodal(string) (bool, bool) }); ok {
			accepts, known := catalog.ModelMultimodal(model)
			return !known || accepts
		}
		return true
	}
	entry := a.config().FindModelEntry(model)
	return entry != nil && entry.Multimodal
}

// Recheck on submit: the model may have changed since paste. Leave the
// draft editable and keep the bytes on this computer when it cannot read them.
func (a *App) rejectImages(text string, independent []acp.ImagePartRef, queued bool) bool {
	if len(independent) == 0 && !imageMarkerRE.MatchString(text) {
		return false
	}
	model := a.pictureModelFor(text, queued)
	if a.takesPictures(model) || (len(independent) == 0 && len(a.imagePartsFor(text)) == 0) {
		return false
	}
	a.restoreDraft(text)
	a.restoreDraftImages(independent)
	a.refuseForModel(model)
	return true
}

func (a *App) refuseForModel(model string) {
	if a.remoteURL != "" {
		a.appendStatus(roleWarning, fmt.Sprintf("The remote model %s does not take pictures. Choose a multimodal model or remove the pictures.", model))
		return
	}
	if a.config().FindModelEntry(model) == nil {
		a.appendStatus(roleWarning, fmt.Sprintf("The model %s is not in models, so it takes no pictures: add it there with multimodal: true, or pick a model that has it", model))
		return
	}
	a.appendStatus(roleWarning, fmt.Sprintf("The model %s does not take pictures: set multimodal: true on its models row", model))
}

// pasteImage starts taking a picture from the clipboard (ctrl+v, alt+v).
func (a *App) pasteImage() {
	if a.imageBusy {
		a.appendStatus(roleDim, "The last picture is still being read or marked up")
		return
	}
	if !a.modelTakesPictures() {
		a.refuseForModel(a.pictureModel(a.editor.PendingText()))
		return
	}
	io := a.imgIO
	if io.read == nil {
		io = systemImageIO(os.Getenv)
		a.imgIO = io
	}
	ctx, cancel := context.WithCancel(a.workCtx)
	a.imageBusy, a.imageCancel = true, cancel
	generation, sid := a.imageGeneration, a.sessionID
	post := func(final bool, fn func()) {
		a.postUI(func() {
			if generation != a.imageGeneration || sid != a.sessionID {
				return
			}
			if final {
				a.imageBusy, a.imageCancel = false, nil
				defer cancel()
			}
			if ctx.Err() == nil {
				fn()
			}
		})
	}
	timeout := clipboardReadTimeout
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		readCtx, stop := context.WithTimeout(ctx, timeout)
		got, err := readPicture(readCtx, io.read)
		stop()
		if err != nil {
			post(true, func() {
				switch {
				case errors.Is(err, clipimage.ErrNoImage):
					a.appendStatus(roleDim, "No picture in the clipboard")
				case errors.Is(err, context.DeadlineExceeded):
					a.appendStatus(roleWarning, "Could not read the clipboard: its owner did not answer")
				default:
					a.appendStatus(roleWarning, "Could not read the clipboard: "+err.Error())
				}
			})
			return
		}
		if io.edit == nil || ctx.Err() != nil {
			post(true, func() { a.attachImage(got.Data, got.MIME, got.Name) })
			return
		}
		post(false, func() {
			a.appendStatus(roleDim, "Marking up the picture in its window: Done attaches it, Cancel drops it")
		})
		png, ok, err := io.edit(ctx, got.Picture)
		post(true, func() {
			switch {
			case errors.Is(err, xwindow.ErrOpen):
				a.appendStatus(roleWarning, "The markup window did not open ("+err.Error()+"): the picture is attached as copied")
				a.attachImage(got.Data, got.MIME, got.Name)
			case err != nil:
				a.appendStatus(roleWarning, "Markup failed. The picture was not attached: "+err.Error())
			case !ok:
				a.appendStatus(roleDim, "The picture was not attached")
			default:
				a.attachImage(png, "image/png", pngName(got.Name))
			}
		})
	}()
}

// An OS file operation (for example Stat on a network drive) may ignore
// cancellation. Its late result must never reach the editor.
func readPicture(ctx context.Context, read func(context.Context) (clipimage.Image, error)) (clipimage.Image, error) {
	type result struct {
		img clipimage.Image
		err error
	}
	done := make(chan result, 1)
	go func() {
		img, err := read(ctx)
		done <- result{img, err}
	}()
	select {
	case <-ctx.Done():
		return clipimage.Image{}, ctx.Err()
	case r := <-done:
		if ctx.Err() != nil {
			return clipimage.Image{}, ctx.Err()
		}
		return r.img, r.err
	}
}

func (a *App) cancelImagePaste() {
	a.imageGeneration++
	if a.imageCancel != nil {
		a.imageCancel()
		a.imageCancel = nil
	}
	a.imageBusy = false
}

func pngName(name string) string {
	if name == "" {
		return ""
	}
	if i := strings.LastIndex(name, "."); i > 0 {
		name = name[:i]
	}
	return name + ".png"
}

// attachImage keeps a picture and puts its marker into the editor, unless
// the model was switched to one that takes no pictures while it was on its
// way.
func (a *App) attachImage(data []byte, mime, name string) {
	if !a.modelTakesPictures() {
		a.refuseForModel(a.pictureModel(a.editor.PendingText()))
		return
	}
	prefix := "data:" + mime + ";base64,"
	if len(data) > clipimage.MaxBytes || !a.makeImageRoom(len(prefix)+base64.StdEncoding.EncodedLen(len(data))) {
		a.appendStatus(roleWarning, "Picture not attached. The clipboard limit is 50 MiB per file, 32 pictures and 96 MiB encoded in total. Remove a picture or send the draft first.")
		return
	}
	if a.pasted == nil {
		a.pasted = map[int]pastedImage{}
	}
	id := a.nextImageID(a.draftMarkerIDs())
	if name == "" {
		name = "pasted-" + strconv.Itoa(id) + extForMIME(mime)
	}
	a.pasted[id] = pastedImage{sessionID: a.sessionID, dataURL: prefix + base64.StdEncoding.EncodeToString(data), name: name}
	a.editor.InsertAtom(fmt.Sprintf("[image #%d]", id))
	a.screen.RequestRender()
}

// Neither a paste nor a take-back may turn literal text in another
// draft into a live attachment. Marker numbers are never reused.
func (a *App) draftMarkerIDs() map[int]bool {
	reserved := make(map[int]bool)
	for _, draft := range []string{a.editor.PendingText(), a.pendingQueueText} {
		for _, match := range imageMarkerRE.FindAllStringSubmatch(draft, -1) {
			if id, err := strconv.Atoi(match[1]); err == nil {
				reserved[id] = true
			}
		}
	}
	return reserved
}

func (a *App) nextImageID(reserved map[int]bool) int {
	for {
		a.pastedSeq++
		if !reserved[a.pastedSeq] {
			return a.pastedSeq
		}
	}
}

func extForMIME(mime string) string {
	switch mime {
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	}
	return ".png"
}

// imagePartsFor is the pictures a prompt's markers name, in the order they
// first appear. A marker of a picture the console no longer holds stays plain
// text; one it still holds attaches that picture, whether the marker was
// pasted, recalled from history or typed.
func (a *App) imagePartsFor(text string) []acp.ImagePartRef {
	var parts []acp.ImagePartRef
	seen := map[int]bool{}
	for _, m := range imageMarkerRE.FindAllStringSubmatch(text, -1) {
		id, err := strconv.Atoi(m[1])
		if err != nil || seen[id] {
			continue
		}
		seen[id] = true
		if img, ok := a.pasted[id]; ok && img.sessionID == a.sessionID {
			parts = append(parts, acp.ImagePartRef{DataURL: img.dataURL, Name: img.name, Marker: id})
		}
	}
	return parts
}

// Held markers stay in pasted. Independent files leave the draft on submit,
// but may come back on refusal, so reserve their slots and bytes as well.
func (a *queueReturns) holdPromptImages(text string, independent []acp.ImagePartRef, delta int) {
	cost := imageCost(independent)
	a.sendingImages.count = max(0, a.sendingImages.count+delta*cost.count)
	a.sendingImages.bytes = max(0, a.sendingImages.bytes+delta*cost.bytes)
	if !imageMarkerRE.MatchString(text) {
		return
	}
	if a.imagePins == nil {
		a.imagePins = make(map[string]int)
	}
	a.imagePins[text] += delta
	if a.imagePins[text] <= 0 {
		delete(a.imagePins, text)
	}
}

// makeImageRoom evicts the oldest history first. A failed paste must not
// break a marker in the editor, a pending request or the displayed queue.
func (a *App) makeImageRoom(size int) bool {
	return a.makeRoomForImages(1, size)
}

type imageBudget struct{ count, bytes int }

func imageCost(images []acp.ImagePartRef) imageBudget {
	cost := imageBudget{count: len(images)}
	for _, file := range images {
		if cost.count > maxPastedImages || cost.bytes > maxPastedBytes || file.EncodedBytes > maxPastedBytes {
			return imageBudget{count: cost.count, bytes: maxPastedBytes + 1}
		}
		switch {
		case file.DataURL != "":
			cost.bytes += len(file.DataURL)
		case file.EncodedBytes > 0:
			cost.bytes += file.EncodedBytes
		default:
			// A server from before encodedBytes can return at most one
			// bounded take-back response for the entire row.
			cost.bytes = max(cost.bytes, remote.QueueResponseLimit)
		}
	}
	return cost
}

func (a *App) makeRoomForImages(count, size int) bool {
	return a.reserveImageRoom(imageBudget{count, size}, "")
}

func (a *App) reserveImageRoom(cost imageBudget, droppingID string) bool {
	for _, extra := range []imageBudget{imageCost(a.draftImages), imageCost(a.pendingQueueImages), a.returningImages, a.sendingImages} {
		cost.count += extra.count
		cost.bytes += extra.bytes
	}
	// Inactive requests still own their independent files. Marker-bound
	// pictures already count in the shared paste cache.
	addHeld := func(rows []session.QueuedMessage) {
		for _, row := range rows {
			held := imageCost(row.ImageParts)
			cost.count += held.count
			cost.bytes += held.bytes
		}
	}
	addHeld(a.heldReturns)
	for _, r := range a.otherReturns {
		addHeld(r.heldReturns)
		cost.count += r.sendingImages.count + r.returningImages.count
		cost.bytes += r.sendingImages.bytes + r.returningImages.bytes
	}
	count, total := cost.count, cost.bytes
	for _, p := range a.pasted {
		total += len(p.dataURL)
	}
	if total <= maxPastedBytes && len(a.pasted)+count <= maxPastedImages {
		return true
	}
	live := map[int]bool{}
	protect := func(text string) {
		for _, m := range imageMarkerRE.FindAllStringSubmatch(text, -1) {
			id, _ := strconv.Atoi(m[1])
			live[id] = true
		}
	}
	protect(a.editor.PendingText())
	protect(a.pendingQueueText)
	for text := range a.imagePins {
		protect(text)
	}
	for _, r := range a.otherReturns {
		for text := range r.imagePins {
			protect(text)
		}
	}
	for _, row := range a.queue.Rows() {
		if droppingID == "" || row.ID != droppingID {
			protect(row.Text)
		}
	}
	var ids []int
	for id := range a.pasted {
		if !live[id] {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	for i, id := range ids {
		total -= len(a.pasted[id].dataURL)
		if total <= maxPastedBytes && len(a.pasted)-i-1+count <= maxPastedImages {
			for _, k := range ids[:i+1] {
				delete(a.pasted, k)
			}
			return true
		}
	}
	return false
}

// A submitted prompt carries the bindings it had when it left the editor.
// A paste made while the server is deciding can give a previously unbound
// number a meaning in the new draft, but never in the refused one.
func submittedDraft(text string, files []acp.ImagePartRef) (string, []acp.ImagePartRef) {
	if !strings.Contains(text, "[image #") {
		return text, files
	}
	bound := make(map[int]bool)
	var independent []acp.ImagePartRef
	for _, file := range files {
		if file.Marker > 0 && !bound[file.Marker] {
			bound[file.Marker] = true
			continue
		}
		file.Marker = 0
		independent = append(independent, file)
	}
	text = imageMarkerRE.ReplaceAllStringFunc(text, func(marker string) string {
		id, _ := strconv.Atoi(marker[len("[image #") : len(marker)-1])
		if bound[id] {
			return marker
		}
		return inertImageMarkers(marker)
	})
	return text, independent
}

func inertImageMarkers(text string) string {
	return imageMarkerRE.ReplaceAllString(text, "[image $1]")
}

// A number has meaning only within the queued message. Resolve it to the
// returned bytes, never to an unrelated local image that has the same id.
func (a *App) restoreQueueImages(text string, images []acp.ImagePartRef) (string, []acp.ImagePartRef) {
	markers := imageMarkerRE.FindAllStringSubmatch(text, -1)
	if len(markers) == 0 {
		images = slices.Clone(images)
		for i := range images {
			images[i].Marker = 0
		}
		return text, images
	}
	present := make(map[int]bool)
	for _, m := range markers {
		if id, err := strconv.Atoi(m[1]); err == nil {
			present[id] = true
		}
	}
	if a.pasted == nil {
		a.pasted = make(map[int]pastedImage)
	}
	reserved := a.draftMarkerIDs()
	bind := func(p acp.ImagePartRef) string {
		id := p.Marker
		if old, ok := a.pasted[id]; !ok || old.sessionID != a.sessionID || old.name != p.Name || old.dataURL != p.DataURL {
			// A literal marker in the other draft must not acquire this
			// file when we prepend the returned message.
			id = a.nextImageID(reserved)
			a.pasted[id] = pastedImage{sessionID: a.sessionID, dataURL: p.DataURL, name: p.Name}
		}
		return fmt.Sprintf("[image #%d]", id)
	}
	link := make(map[int]string)
	var independent []acp.ImagePartRef
	for _, p := range images {
		if p.Marker > 0 && present[p.Marker] && link[p.Marker] == "" {
			link[p.Marker] = bind(p)
		} else {
			p.Marker = 0
			independent = append(independent, p)
		}
	}
	if len(link) == 0 {
		// Old clients didn't send bindings. Give every file its own
		// removable marker instead of guessing from the order or count.
		var marks []string
		for _, p := range independent {
			marks = append(marks, bind(p))
		}
		return strings.TrimSpace(strings.Join(marks, " ") + " " + inertImageMarkers(text)), nil
	}
	text = imageMarkerRE.ReplaceAllStringFunc(text, func(marker string) string {
		id, err := strconv.Atoi(marker[len("[image #") : len(marker)-1])
		if err == nil && link[id] != "" {
			return link[id]
		}
		return inertImageMarkers(marker)
	})
	return text, independent
}
