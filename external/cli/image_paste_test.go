//go:build cli

package cli

import (
	"context"
	"errors"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/external/cli/clipimage"
	"github.com/hijera/foxxycode-agent/external/cli/markup/xwindow"
	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/remote"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// settle runs what the paste worker posts to the UI loop until the paste is
// over.
func settle(t *testing.T, a *App) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for a.imageBusy {
		select {
		case msg := <-a.updatesCh:
			a.applyLoopMessage(msg)
		case <-deadline:
			t.Fatal("the paste never finished")
		}
	}
}

func multimodalApp(t *testing.T) *App {
	t.Helper()
	a := newTestApp(t)
	cfg := a.config()
	cfg.Models = []config.ModelEntry{{Model: "stub/eyes", Multimodal: true}}
	a.modelID = "stub/eyes"
	return a
}

func copiedPicture() (clipimage.Image, error) {
	return clipimage.Image{Data: []byte("png-bytes"), MIME: "image/png", Picture: image.NewRGBA(image.Rect(0, 0, 4, 3))}, nil
}

func TestPasteRefusedForAModelWithoutPictures(t *testing.T) {
	a := newTestApp(t)
	a.config().Models = []config.ModelEntry{{Model: "stub/blind"}}
	a.modelID = "stub/blind"
	read := false
	a.imgIO = imageIO{read: func(context.Context) (clipimage.Image, error) { read = true; return copiedPicture() }}
	a.pasteImage()
	if read || a.imageBusy {
		t.Fatal("the clipboard was read for a model that takes no pictures")
	}
	if got := transcriptText(a); !strings.Contains(got, "does not take pictures") {
		t.Fatalf("no refusal in the transcript:\n%s", got)
	}
}

func TestPasteWithAnEmptyClipboardSaysSo(t *testing.T) {
	a := multimodalApp(t)
	a.imgIO = imageIO{read: func(context.Context) (clipimage.Image, error) { return clipimage.Image{}, clipimage.ErrNoImage }}
	a.pasteImage()
	settle(t, a)
	if !strings.Contains(transcriptText(a), "No picture in the clipboard") || !a.editor.IsEmpty() {
		t.Fatalf("an empty clipboard: editor %q, transcript:\n%s", a.editor.Text(), transcriptText(a))
	}
}

func TestPasteWhileTheLastOneIsOpenWaits(t *testing.T) {
	a := multimodalApp(t)
	release := make(chan struct{})
	a.imgIO = imageIO{
		read: func(context.Context) (clipimage.Image, error) { return copiedPicture() },
		edit: func(context.Context, image.Image) ([]byte, bool, error) {
			<-release
			return []byte("marked"), true, nil
		},
	}
	a.pasteImage()
	a.pasteImage()
	if !strings.Contains(transcriptText(a), "still being read or marked up") {
		t.Fatal("a second paste during the first did not say it waits")
	}
	close(release)
	settle(t, a)
	if got := strings.Count(a.editor.Text(), "[image #"); got != 1 {
		t.Fatalf("editor %q holds %d pictures, want 1", a.editor.Text(), got)
	}
}

func TestAWindowThatDoesNotOpenAttachesThePictureAsCopied(t *testing.T) {
	a := multimodalApp(t)
	a.imgIO = imageIO{
		read: func(context.Context) (clipimage.Image, error) { return copiedPicture() },
		edit: func(context.Context, image.Image) ([]byte, bool, error) {
			return nil, false, xwindow.ErrOpen
		},
	}
	a.pasteImage()
	settle(t, a)
	parts := a.imagePartsFor(a.editor.Text())
	if len(parts) != 1 || !strings.HasSuffix(parts[0].DataURL, "cG5nLWJ5dGVz") {
		t.Fatalf("parts %+v, want the copied bytes", parts)
	}
	if !strings.Contains(transcriptText(a), "did not open") {
		t.Fatalf("the failure was not reported:\n%s", transcriptText(a))
	}
}

func TestImagePartsFollowTheMarkersOfThePrompt(t *testing.T) {
	a := multimodalApp(t)
	a.attachImage([]byte("one"), "image/png", "")
	a.attachImage([]byte("two"), "image/jpeg", "shot.jpg")
	a.attachImage([]byte("three"), "image/png", "")
	parts := a.imagePartsFor("see [image #3] and [image #1], again [image #3], and [image #9]")
	if len(parts) != 2 {
		t.Fatalf("parts %+v, want #3 and #1 once each", parts)
	}
	if parts[0].Name != "pasted-3.png" || parts[1].Name != "pasted-1.png" {
		t.Fatalf("names %q %q", parts[0].Name, parts[1].Name)
	}
	if !strings.HasPrefix(a.imagePartsFor("[image #2]")[0].DataURL, "data:image/jpeg;base64,") {
		t.Fatal("a JPEG lost its type")
	}
	if a.imagePartsFor("no markers") != nil {
		t.Fatal("a prompt without markers carried pictures")
	}
}

func TestOnlyTheLatestPicturesAreKept(t *testing.T) {
	a := multimodalApp(t)
	for i := 0; i < maxPastedImages+3; i++ {
		a.attachImage([]byte{byte(i)}, "image/png", "")
		a.editor.SetText("") // a sent prompt is now history
	}
	if len(a.pasted) != maxPastedImages {
		t.Fatalf("kept %d pictures", len(a.pasted))
	}
	if len(a.imagePartsFor("[image #1]")) != 0 || len(a.imagePartsFor("[image #35]")) != 1 {
		t.Fatal("the oldest pictures were not the ones dropped")
	}
}

// In-process a model with no models row takes no pictures (the send boundary
// would drop them), so the paste says so at once.
func TestPasteRefusedForAModelTheConfigDoesNotList(t *testing.T) {
	a := newTestApp(t)
	a.modelID = "stub/unlisted"
	read := false
	a.imgIO = imageIO{read: func(context.Context) (clipimage.Image, error) { read = true; return copiedPicture() }}
	a.pasteImage()
	if read || !strings.Contains(transcriptText(a), "takes no pictures") {
		t.Fatalf("an unlisted model: read %v, transcript:\n%s", read, transcriptText(a))
	}
	if !strings.Contains(transcriptText(a), "is not in models") {
		t.Fatalf("the refusal points at a row that does not exist:\n%s", transcriptText(a))
	}
	// Over --remote the server's catalogue decides, even against a local row
	// that says otherwise.
	a.remoteURL = "http://127.0.0.1:1"
	if !a.modelTakesPictures() {
		t.Fatal("a remote console refused a model only the server knows")
	}
	a.config().Models = []config.ModelEntry{{Model: "stub/unlisted"}}
	if !a.modelTakesPictures() {
		t.Fatal("a stale local row refused a remote model")
	}
}

func TestAClipboardThatDoesNotAnswerFreesThePaste(t *testing.T) {
	old := clipboardReadTimeout
	clipboardReadTimeout = 50 * time.Millisecond
	t.Cleanup(func() { clipboardReadTimeout = old })
	a := multimodalApp(t)
	a.imgIO = imageIO{read: func(ctx context.Context) (clipimage.Image, error) {
		<-ctx.Done()
		return clipimage.Image{}, ctx.Err()
	}}
	a.pasteImage()
	settle(t, a)
	if !strings.Contains(transcriptText(a), "its owner did not answer") {
		t.Fatalf("a stuck clipboard was not reported:\n%s", transcriptText(a))
	}
	if a.imageBusy {
		t.Fatal("a stuck clipboard left the paste busy")
	}
}

func TestAPictureIsNotAttachedForAModelSwitchedMeanwhile(t *testing.T) {
	a := multimodalApp(t)
	release := make(chan struct{})
	a.imgIO = imageIO{
		read: func(context.Context) (clipimage.Image, error) { return copiedPicture() },
		edit: func(context.Context, image.Image) ([]byte, bool, error) {
			<-release
			return []byte("marked"), true, nil
		},
	}
	a.pasteImage()
	a.config().Models = append(a.config().Models, config.ModelEntry{Model: "stub/blind"})
	a.modelID = "stub/blind"
	close(release)
	settle(t, a)
	if strings.Contains(a.editor.Text(), "[image #") {
		t.Fatalf("a picture reached the prompt of a model that takes none: %q", a.editor.Text())
	}
}

func TestDraftKeepsOnlyIndependentImagesOnQueueReturn(t *testing.T) {
	for _, action := range []string{"drop", "enqueue"} {
		a := multimodalApp(t)
		a.attachImage([]byte("x"), "image/png", "x.png")
		text := a.editor.PendingText()
		parts := a.imagePartsFor(text)
		a.editor.SetText("")
		u := queueResult{action: action, text: text, images: parts}
		if action == "enqueue" {
			u.err = errors.New("queue closed")
		}
		a.applyQueueResult(u)
		mgr := &dropBackend{}
		a.mgr = mgr
		a.enqueuePromptWithMode(a.editor.PendingText(), session.QueueModeSteer, false)
		if len(mgr.queued) != 1 {
			t.Errorf("%s requeued %d images", action, len(mgr.queued))
		}
		a.editor.SetText("")
		a.applyQueueResult(u)
		a.enqueuePromptWithMode("marker removed", session.QueueModeSteer, false)
		if len(mgr.queued) != 0 {
			t.Errorf("%s left a hidden image", action)
		}
		// An independent file with identical content still rides out.
		u.images = append(parts, parts...)
		a.applyQueueResult(u)
		a.enqueuePromptWithMode("marker removed", session.QueueModeSteer, false)
		if len(mgr.queued) != 1 {
			t.Errorf("%s lost independent file", action)
		}
	}
}

func TestSessionChangeDiscardsMarkupAndOldMarkers(t *testing.T) {
	a := multimodalApp(t)
	a.mgr = newReasoningApp(t).mgr
	a.adoptSession("a", nil, nil)
	a.modelID = "stub/eyes"
	a.attachImage([]byte("one"), "image/png", "")
	marker := a.editor.Text()
	a.editor.SetText("")
	started, release := make(chan struct{}), make(chan struct{})
	a.imgIO = imageIO{read: func(context.Context) (clipimage.Image, error) { return copiedPicture() }, edit: func(context.Context, image.Image) ([]byte, bool, error) {
		close(started)
		<-release
		return []byte("late"), true, nil
	}}
	a.pasteImage()
	<-started
	a.adoptSession("b", nil, nil)
	a.modelID = "stub/eyes"
	close(release)
	a.workers.Wait()
	for len(a.updatesCh) > 0 {
		a.applyLoopMessage(<-a.updatesCh)
	}
	if a.imageBusy || a.editor.Text() != "" || len(a.imagePartsFor(marker)) != 0 {
		t.Fatal("old paste or marker escaped to the new session")
	}
}

func TestClipboardTimeoutDiscardsLateRead(t *testing.T) {
	old := clipboardReadTimeout
	clipboardReadTimeout = 50 * time.Millisecond
	defer func() { clipboardReadTimeout = old }()
	release := make(chan struct{})
	defer close(release)
	a := multimodalApp(t)
	a.imgIO = imageIO{read: func(context.Context) (clipimage.Image, error) { <-release; return copiedPicture() }}
	a.pasteImage()
	settle(t, a)
	if a.editor.Text() != "" || !strings.Contains(transcriptText(a), "did not answer") {
		t.Fatal("late read did not time out")
	}
}

func TestImageBudgetKeepsDraftAndQueue(t *testing.T) {
	a := multimodalApp(t)
	a.attachImage([]byte("one"), "image/png", "")
	a.pendingQueueText = a.editor.Text()
	a.editor.SetText("")
	a.attachImage([]byte("two"), "image/png", "")
	if a.makeImageRoom(maxPastedBytes) || len(a.pasted) != 2 {
		t.Fatal("oversized paste evicted a live picture")
	}
	a.pendingQueueText = ""
	if !a.makeImageRoom(maxPastedBytes-len(a.pasted[2].dataURL)) || len(a.pasted) != 1 || len(a.imagePartsFor(a.editor.Text())) != 1 {
		t.Fatal("wrong picture evicted")
	}
}

type textRemote struct{ backend }

func (textRemote) ModelMultimodal(id string) (bool, bool) { return id == "stub/eyes", true }

func TestRemoteRefusesPicturesBeforePasteAndSend(t *testing.T) {
	a := multimodalApp(t)
	a.remoteURL = "http://127.0.0.1:1"
	a.mgr = textRemote{}
	a.attachImage([]byte("x"), "image/png", "x.png")
	text := a.editor.PendingText()
	a.editor.SetText("")
	a.modelID = "remote/text"
	a.pasteImage()
	if a.imageBusy {
		t.Fatal("read clipboard for a text model")
	}
	a.sendPrompt(text, nil, 0)
	if a.turnActive || a.editor.PendingText() != text {
		t.Fatal("lost draft on refusal")
	}
	a.editor.SetText("")
	a.enqueuePrompt(text)
	if a.editor.PendingText() != text {
		t.Fatal("lost draft on refused queue")
	}
}

func TestTakeBackSecondClientRebindsImageNumber(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "same"
	a.attachImage([]byte("local"), "image/png", "local.png")
	a.editor.SetText("")
	foreign := acp.ImagePartRef{Marker: 1, Name: "remote.png", DataURL: "data:image/png;base64,AAAA"}
	mgr := &dropBackend{rows: []session.QueuedMessage{{ID: "q1", Text: "inspect [image #1]"}}, taken: session.QueuedMessage{ID: "q1", Text: "inspect [image #1]", ImageParts: []acp.ImagePartRef{foreign}}}
	a.mgr = mgr
	a.dispatchQueueCommand("drop 1")
	if a.editor.PendingText() != "inspect [image #2]" {
		t.Fatalf("marker was not rebound: %q", a.editor.PendingText())
	}
	a.enqueuePromptWithMode(a.editor.PendingText(), session.QueueModeSteer, false)
	if len(mgr.queued) != 1 || mgr.queued[0].Name != foreign.Name || mgr.queued[0].DataURL != foreign.DataURL || mgr.queued[0].Marker != 2 {
		t.Fatalf("retrieved remote.png, resubmission: %+v", mgr.queued)
	}
	a.editor.SetText("")
	a.dispatchQueueCommand("drop 1")
	a.enqueuePromptWithMode("removed", session.QueueModeSteer, false)
	if len(mgr.queued) > 0 {
		t.Fatal("removed foreign picture stayed attached")
	}
	a.editor.SetText("")
	a.applyQueueResult(queueResult{action: "drop", text: "[image #1]"})
	if len(a.imagePartsFor(a.editor.PendingText())) != 0 {
		t.Fatal("plain marker recovered local picture")
	}
}

func TestCurrentModelQueue(t *testing.T) {
	a := multimodalApp(t)
	a.remoteURL = "http://127.0.0.1"
	a.mgr = textRemote{}
	a.modelID = "remote/text"
	a.remoteTurnActive = true
	a.foot.overrides = []acp.TurnOverride{{Setting: session.SettingModel, Value: "stub/eyes", Active: true, TurnsLeft: 0}}
	if !a.modelTakesPictures() {
		t.Errorf("running vision model rejected a paste, selected %s", a.pictureModel(""))
	}
	a.modelID = "stub/eyes"
	a.foot.overrides = []acp.TurnOverride{{Setting: session.SettingModel, Value: "remote/text", TurnsLeft: 1}}
	if !a.modelTakesPictures() {
		t.Errorf("running vision model rejected a paste due to next model %s", a.pictureModel(""))
	}
}

func TestRefusedPromptKeepsRememberedModel(t *testing.T) {
	a := multimodalApp(t)
	a.config().Models = append(a.config().Models, config.ModelEntry{Model: "stub/text"})
	a.rememberModel("stub/eyes")
	a.attachImage([]byte("x"), "image/png", "x.png")
	text := "/model stub/text inspect " + a.editor.PendingText()
	a.editor.SetText("")
	a.onSubmit(text)
	if a.editor.PendingText() != text {
		t.Fatal("the refused draft was not restored")
	}
	if got := loadConsoleState(a.config().Paths.Home).LastModel; got != "stub/eyes" {
		t.Fatalf("refused prompt changed the default model to %q", got)
	}
}

func TestLocalSubmissionChangedModel(t *testing.T) {
	a := multimodalApp(t)
	a.config().Models = append(a.config().Models, config.ModelEntry{Model: "stub/text"})
	a.attachImage([]byte("x"), "image/png", "x.png")
	text := "/model stub/text inspect " + a.editor.PendingText()
	a.editor.SetText("")
	mgr := &dropBackend{}
	a.mgr = mgr
	a.enqueuePromptWithMode(text, session.QueueModeSteer, false)
	if len(mgr.queued) > 0 || a.editor.PendingText() != text {
		t.Errorf("queued %d images for text-only model, draft=%q", len(mgr.queued), a.editor.Text())
	}
}

func TestLateEditFailure(t *testing.T) {
	a := multimodalApp(t)
	a.imgIO = imageIO{
		read: func(context.Context) (clipimage.Image, error) { return copiedPicture() },
		edit: func(_ context.Context, pic image.Image) ([]byte, bool, error) {
			pic.(*image.RGBA).Pix[0] = 255
			return nil, false, errors.New("the X connection closed")
		},
	}
	a.pasteImage()
	settle(t, a)
	if parts := a.imagePartsFor(a.editor.Text()); len(parts) > 0 {
		t.Errorf("original attachment after edit error: %+v", parts)
	}
}

func TestQueueTabRejectedAttachment(t *testing.T) {
	a := multimodalApp(t)
	a.config().Models = append(a.config().Models, config.ModelEntry{Model: "stub/text"})
	a.queuePreference = session.QueueModeSteer
	a.turnActive = true
	mgr := &dropBackend{}
	a.mgr = mgr
	a.editor.SetText("screenshot")
	a.attachImage([]byte("one"), "image/png", "1.png")
	old := a.editor.PendingText()
	a.modelID = "stub/text"
	a.editor.HandleInput([]byte("\t"))
	if a.editor.PendingText() != old || len(mgr.queued) > 0 {
		t.Errorf("Before Tab %q, after %q, queued=%d", old, a.editor.PendingText(), len(mgr.queued))
	}
}

func TestQueueDeadPlusLiveMarker(t *testing.T) {
	a := multimodalApp(t)
	a.attachImage([]byte("one"), "image/png", "1.png")
	txt := "old [image #437] alias [image #01] see " + a.editor.PendingText()
	imgs := a.imagePartsFor(txt)
	a.editor.SetText("")
	mgr := &dropBackend{}
	a.mgr = mgr
	a.applyQueueResult(queueResult{action: "drop", text: txt, images: imgs})
	if got := a.editor.PendingText(); got != "old [image 437] alias [image #1] see [image #1]" || len(a.draftImages) != 0 {
		t.Fatalf("restored %q with %d hidden pictures", got, len(a.draftImages))
	}
	a.editor.SetText("all markers removed")
	a.enqueuePromptWithMode(a.editor.PendingText(), session.QueueModeSteer, false)
	if len(mgr.queued) != 0 {
		t.Errorf("removed markers, sent %q", mgr.queued[0].Name)
	}
}

func TestReplayedPictureCannotRecallLocalClipboard(t *testing.T) {
	a := multimodalApp(t)
	a.attachImage([]byte("one"), "image/png", "local.png")
	for _, text := range []string{"different client", "explicit [image #1]"} {
		display := session.UserMessageText(text + "\n\n<foxxycode_session_assets>\n- /tmp/their.png\n</foxxycode_session_assets>")
		if len(a.imagePartsFor(display)) != 0 {
			t.Errorf("replayed text %q attaches a local picture", display)
		}
	}
}

func TestQueueLegacyMarkersAreNotGuessed(t *testing.T) {
	a := multimodalApp(t)
	a.attachImage([]byte("one"), "image/png", "local.png")
	a.editor.SetText("")
	a.applyQueueResult(queueResult{action: "drop", text: "stale [image #1]", images: []acp.ImagePartRef{{Name: "other.png", DataURL: "data:image/png;base64,AAAA"}}})
	text := a.editor.PendingText()
	parts := a.imagePartsFor(text)
	if len(parts) != 1 || parts[0].Name != "other.png" || len(a.draftImages) != 0 || !strings.Contains(text, "[image 1]") {
		t.Fatalf("legacy return %q, files %+v", text, parts)
	}
}

func TestQueueDropReservesDraftAndPendingImagesBeforeDelete(t *testing.T) {
	for _, size := range []int{32, maxPastedBytes} {
		a := multimodalApp(t)
		part := acp.ImagePartRef{Name: "other.png", EncodedBytes: size}
		mgr := &dropBackend{rows: []session.QueuedMessage{{ID: "q", ImageParts: []acp.ImagePartRef{part}}}}
		a.mgr = mgr
		a.pendingQueueImages = []acp.ImagePartRef{{DataURL: "data:image/png;base64,AAAA"}}
		a.draftImages = []acp.ImagePartRef{{DataURL: "data:image/png;base64,AAAA"}}
		if size == 32 {
			for i := 0; i < maxPastedImages-2; i++ {
				a.attachImage([]byte("one"), "image/png", "1.png")
			}
		}
		a.dispatchQueueCommand("drop 1")
		if mgr.takenID != "" || len(a.draftImages) != 1 || len(a.pendingQueueImages) != 1 {
			t.Fatalf("deleted %q with no room for %d bytes", mgr.takenID, size)
		}
	}
}

func TestResumeClearsReturnedFilesAndCancelsPaste(t *testing.T) {
	a := newReasoningAppOver(t, func(base backend) backend { return base })
	orig := a.sessionID
	dest, err := a.mgr.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: a.config().Paths.CWD})
	if err != nil || dest.SessionID == orig {
		t.Fatalf("new session: %v", err)
	}
	a.applyQueueResult(queueResult{action: "drop", images: []acp.ImagePartRef{{Name: "private.png", DataURL: "data:image/png;base64,AAAA"}}})
	if len(a.draftImages) != 1 {
		t.Fatal("missing initial draft")
	}
	a.onSubmit("/resume")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a.imageBusy, a.imageCancel = true, cancel
	a.resumeInto(dest.SessionID)
	for a.switching {
		select {
		case m := <-a.updatesCh:
			a.applyLoopMessage(m)
		case <-time.After(4 * time.Second):
			t.Fatal("waiting for session")
		}
	}
	if a.sessionID != dest.SessionID {
		t.Fatal("wrong session")
	}
	if a.imageBusy || ctx.Err() == nil || len(a.takeDraftImages()) != 0 {
		t.Fatal("resumed session inherited a file or a clipboard operation")
	}
}

func TestResumeDuringQueueReturn(t *testing.T) {
	a := newReasoningAppOver(t, func(base backend) backend { return base })
	orig := a.sessionID
	dest, err := a.mgr.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: a.config().Paths.CWD})
	if err != nil || dest.SessionID == orig {
		t.Fatalf("new session: %v", err)
	}
	// A /queue drop started before /resume. Its answer arrives while the
	// asynchronous list of destinations is being prepared for this session.
	a.onSubmit("/resume")
	a.applyQueueResult(queueResult{action: "drop", text: "private A [image #5]", images: []acp.ImagePartRef{{Marker: 5, Name: "private.png", DataURL: "data:image/png;base64,AAAA"}}})
	if !strings.Contains(a.editor.PendingText(), "private A") || len(a.imagePartsFor(a.editor.PendingText())) != 1 {
		t.Fatal("missing initial draft")
	}
	a.resumeInto(dest.SessionID)
	for a.switching {
		select {
		case m := <-a.updatesCh:
			a.applyLoopMessage(m)
		case <-time.After(5 * time.Second):
			t.Fatal("waiting for session")
		}
	}
	if a.sessionID != dest.SessionID {
		t.Fatal("wrong session")
	}
	if s := a.editor.PendingText(); strings.Contains(s, "private A") {
		t.Fatalf("destination editor inherited %q from origin, resolves %d images", s, len(a.imagePartsFor(s)))
	}
}

type delayedQueueBackend struct {
	*dropBackend
	reject   chan struct{}
	giveBack chan struct{}
}

func (b *delayedQueueBackend) EnqueueFollowUpWithMode(ctx context.Context, sid, text, source string, mode session.QueueMode, parts []acp.ImagePartRef) (session.QueuedMessage, bool, string, error) {
	<-b.reject
	return session.QueuedMessage{}, false, "", errors.New("admission closed")
}
func (b *delayedQueueBackend) TakeBackQueuedTurnMessage(sid, id string) (session.QueuedMessage, []session.QueuedMessage, error) {
	<-b.giveBack
	return b.dropBackend.TakeBackQueuedTurnMessage(sid, id)
}

func TestDropDuringQueueRefusal(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.remoteURL = "http://example.invalid"
	pic := acp.ImagePartRef{Name: "one.png", DataURL: "data:image/png;base64,AAAA"}
	row := session.QueuedMessage{ID: "q", Text: "second message", ImageParts: []acp.ImagePartRef{pic}}
	listing := row
	listing.ImageParts = []acp.ImagePartRef{{Name: pic.Name, EncodedBytes: len(pic.DataURL)}}
	mgr := &delayedQueueBackend{&dropBackend{rows: []session.QueuedMessage{listing}, taken: row}, make(chan struct{}), make(chan struct{})}
	a.mgr = mgr
	// First draft has 32 small, independently attached images taken back
	// from the queue. Submit, then take another row back before the reply.
	var files []acp.ImagePartRef
	for i := 0; i < maxPastedImages; i++ {
		files = append(files, pic)
	}
	a.restoreDraftImages(files)
	a.enqueuePromptWithMode("first message", session.QueueModeSteer, false)
	a.dispatchQueueCommand("drop 1")
	receive := func() {
		t.Helper()
		select {
		case m := <-a.updatesCh:
			a.applyLoopMessage(m)
		case <-time.After(time.Second * 5):
			t.Fatal("queue response did not arrive")
		}
	}
	receive() // Listing, may issue DELETE if the client thinks it has room.
	deleting := a.returningImages.count > 0
	close(mgr.reject)
	receive() // Admission refused. 32 files return to the editor.
	close(mgr.giveBack)
	if deleting {
		receive()
	}
	a.workers.Wait()
	if len(a.draftImages) != maxPastedImages || !strings.Contains(a.editor.PendingText(), "first message") {
		t.Fatal("missing refused draft")
	}
	if mgr.takenID != "" && !strings.Contains(a.editor.PendingText(), row.Text) {
		t.Fatalf("row %q was removed despite full reservation; editor lost %q and its file", mgr.takenID, row.Text)
	}
}

func TestLargerThanAnnouncedDropWaitsForRoom(t *testing.T) {
	a := multimodalApp(t)
	for i := 0; i < maxPastedImages; i++ {
		a.attachImage([]byte("one"), "image/png", "one.png")
	}
	before := a.editor.PendingText()
	other := acp.ImagePartRef{Name: "other.png", DataURL: "data:image/png;base64,AAAA", Marker: 1}
	a.applyQueueResult(queueResult{action: "drop", text: "other [image #1]", images: []acp.ImagePartRef{other}})
	if a.editor.PendingText() != before || len(a.pasted)+len(a.draftImages) > maxPastedImages {
		t.Fatal("oversized reply displaced the draft or exceeded the paste limit")
	}
	a.editor.SetText("")
	a.applyQueueResult(queueResult{action: "enqueue", text: before, images: a.imagePartsFor(before)})
	text := a.editor.PendingText()
	if files := a.imagePartsFor(text); !strings.Contains(text, "other") || len(files) != 1 || files[0].Name != other.Name {
		t.Fatalf("returned row not restored: %q, %d files", text, len(files))
	}
}

func TestPictureBudgetRefusalRestoresDraft(t *testing.T) {
	for _, refusal := range []error{session.ErrPictureBudget, session.ErrAttachmentSave, session.ErrInvalidInlineFile, session.ErrSessionTurnBusy, session.ErrPicturePlanRefused} {
		t.Run(refusal.Error(), func(t *testing.T) {
			a := multimodalApp(t)
			a.sessionID = "active"
			a.mgr = &dropBackend{}
			for i := 0; i < 2; i++ {
				a.attachImage([]byte("x"), "image/png", "local.png")
			}
			text := "look " + a.editor.PendingText()
			a.editor.SetText("")
			file := acp.ImagePartRef{Name: "other.png", DataURL: "data:image/png;base64,AAAA"}
			files := []acp.ImagePartRef{file}
			a.holdPromptImages(text, files, 1)
			row := newUserMessage(a.theme, inertImageMarkers(text))
			a.chat.AddChild(row)
			a.applyLoopMessage(updateMsg{sessionID: a.sessionID, update: turnDone{
				sessionID: a.sessionID, text: text, row: row, images: append(files, a.imagePartsFor(text)...), err: refusal,
			}})
			if a.editor.PendingText() != text || len(a.imagePartsFor(text)) != 2 || len(a.draftImages) != 1 || a.draftImages[0] != file || a.sendingImages != (imageBudget{}) {
				t.Fatal("the complete draft was not restored on refusal")
			}
		})
	}
}

func applyNextQueueReply(t *testing.T, a *App) {
	t.Helper()
	select {
	case m := <-a.updatesCh:
		a.applyLoopMessage(m)
	case <-time.After(5 * time.Second):
		t.Fatal("no reply")
	}
}

// A message uses one live marker and an unbound number. While the server
// is considering the first draft the operator pastes a second picture.
func TestRetryMarkerBinding(t *testing.T) {
	for _, remove := range []bool{false, true} {
		name := "unchanged"
		if remove {
			name = "removed"
		}
		t.Run(name, func(t *testing.T) { retryWithLaterPaste(t, remove) })
	}
}

func retryWithLaterPaste(t *testing.T, remove bool) {
	t.Helper()
	a := multimodalApp(t)
	a.sessionID = "active"
	a.remoteURL = "http://example.invalid"
	b := &delayedQueueBackend{&dropBackend{}, make(chan struct{}), make(chan struct{})}
	a.mgr = b
	a.attachImage([]byte("A"), "image/png", "A.png")
	first := a.editor.PendingText() + " see also [image #2]"
	a.editor.SetText("")
	if len(a.imagePartsFor(first)) != 1 {
		t.Fatal("first draft must carry A only")
	}
	a.enqueuePromptWithMode(first, session.QueueModeSteer, false)
	a.attachImage([]byte("B"), "image/png", "B.png")
	close(b.reject)
	applyNextQueueReply(t, a)
	a.workers.Wait()
	text := a.editor.PendingText()
	if remove {
		text = strings.ReplaceAll(text, "[image #1]", "")
	}
	a.editor.SetText("")
	a.mgr = b.dropBackend
	a.enqueuePromptWithMode(text, session.QueueModeSteer, false)
	applyNextQueueReply(t, a)
	a.workers.Wait()
	files := b.queued
	if remove {
		if len(files) != 1 || files[0].Name != "B.png" {
			t.Fatalf("removed marker A, expected B only, retry sent %+v", files)
		}
		return
	}
	if len(files) != 2 || files[0].Name != "A.png" || files[1].Name != "B.png" {
		t.Fatalf("refusal merged two drafts, expected A and B once, got %+v for %q", files, text)
	}
}

func TestOversizeReturnAllowsInterrupt(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "first"
	files := make([]acp.ImagePartRef, maxPastedImages+1)
	for i := range files {
		files[i] = acp.ImagePartRef{Name: "other.png", DataURL: "data:image/png;base64,QQ=="}
	}
	a.applyQueueResult(queueResult{action: "drop", text: "other", images: files})
	a.handleGlobalKey([]byte{3})
	if a.lastCtrlC.IsZero() || len(a.heldReturns) != 1 || len(a.heldReturns[0].ImageParts) != len(files) {
		t.Fatal("expected an exit confirmation without losing the oversized reply")
	}
}

func TestClearHeldReturn(t *testing.T) {
	for _, action := range []string{"Ctrl+C", "Backspace", "switch session"} {
		t.Run(action, func(t *testing.T) {
			a := multimodalApp(t)
			a.sessionID = "first"
			for i := 0; i < maxPastedImages; i++ {
				a.attachImage([]byte("x"), "image/png", "a.png")
			}
			p := acp.ImagePartRef{Name: "other.png", DataURL: "data:image/png;base64,QQ==", Marker: 1}
			a.applyQueueResult(queueResult{action: "drop", text: "other [image #1]", images: []acp.ImagePartRef{p}})
			if len(a.heldReturns) != 1 {
				t.Fatal("did not hold the oversized reply")
			}
			switch action {
			case "Ctrl+C":
				a.editor.SetText("")
				a.handleGlobalKey([]byte{3})
			case "Backspace":
				a.editor.SetText("x")
				a.dispatchInput([]byte{127})
			case "switch session":
				a.switchSession("other")
				if !a.editor.IsEmpty() || len(a.heldReturns) > 0 {
					t.Fatal("returned content crossed sessions")
				}
				a.switchSession("first")
			}
			text := a.editor.PendingText()
			if parts := a.imagePartsFor(text); !strings.Contains(text, "other") || len(a.heldReturns) != 0 || len(parts) != 1 || parts[0].DataURL != p.DataURL {
				t.Fatalf("held return not restored: %q, %d files", text, len(parts))
			}
		})
	}
}

func TestSwitchFooter(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "first"
	a.foot.SetToolset("narrow")
	a.switchSession("other")
	a.applyLoopMessage(updateMsg{sessionID: "other", update: statusErr{msg: "load failed", always: true}})
	if a.foot.toolset != "" {
		t.Fatalf("after load failure the footer shows %q from the old session", a.foot.toolset)
	}
}

// The server accepts a take-back, but the reply arrives after switching.
func TestDropDuringSessionSwitch(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "first"
	a.remoteURL = "http://example.invalid"
	p := acp.ImagePartRef{Name: "A.png", Marker: 1, DataURL: "data:image/png;base64,QQ=="}
	row := session.QueuedMessage{ID: "first-row", Text: "private [image #1]", ImageParts: []acp.ImagePartRef{p}}
	b := &delayedQueueBackend{&dropBackend{rows: []session.QueuedMessage{row}, taken: row}, make(chan struct{}), make(chan struct{})}
	a.mgr = b
	a.dispatchQueueCommand("drop 1")
	applyNextQueueReply(t, a)
	if a.returningImages.count != 1 {
		t.Fatal("DELETE was not started")
	}
	a.tasksReading = true // This stub covers the queue only.
	a.switchSession("other")
	close(b.giveBack)
	applyNextQueueReply(t, a)
	a.workers.Wait()
	if a.editor.PendingText() != "" || len(a.draftImages) != 0 {
		t.Fatal("another session received the old draft")
	}
	a.switchSession("first")
	if parts := a.imagePartsFor(a.editor.PendingText()); b.takenID != row.ID || !strings.Contains(a.editor.PendingText(), "private") || len(parts) != 1 || parts[0].DataURL != p.DataURL {
		t.Fatalf("removed %q, no draft and no copy of its attachment on return", b.takenID)
	}
}

func TestRejectedAfterSessionChange(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.remoteURL = "http://example.invalid"
	a.tasksReading = true
	b := &delayedQueueBackend{&dropBackend{}, make(chan struct{}), make(chan struct{})}
	a.mgr = b
	a.attachImage([]byte("A"), "image/png", "A.png")
	first := "private " + a.editor.PendingText()
	a.editor.SetText("")
	a.enqueuePromptWithMode(first, session.QueueModeSteer, false)
	a.switchSession("other")
	close(b.reject)
	applyNextQueueReply(t, a)
	a.workers.Wait()
	if !a.editor.IsEmpty() || len(a.draftImages) != 0 {
		t.Fatal("cross-session delivery")
	}
	a.switchSession("active")
	if s := a.editor.PendingText(); !strings.Contains(s, "private") || len(a.imagePartsFor(s)) != 1 {
		t.Fatalf("queue rejected; recovered %q and %d files", s, len(a.imagePartsFor(s)))
	}
}
func TestLiveDraftMeetsDrop(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.editor.SetText("unrelated [image #1]")
	if len(a.imagePartsFor(a.editor.PendingText())) > 0 {
		t.Fatal("prebound")
	}
	f := acp.ImagePartRef{Name: "other.png", Marker: 7, DataURL: "data:image/png;base64,QQ=="}
	a.applyQueueResult(queueResult{action: "drop", text: "other [image #7]", images: []acp.ImagePartRef{f}})
	text := a.editor.PendingText()
	_, rest, ok := strings.Cut(text, "\n")
	if !ok {
		t.Fatalf("bad fixture %q", text)
	}
	a.editor.SetText("")
	b := &dropBackend{}
	a.mgr = b
	a.enqueuePromptWithMode(rest, session.QueueModeSteer, false)
	if len(b.queued) > 0 {
		t.Fatalf("took back %q, removed returned line, sent %q with %q", text, rest, b.queued[0].Name)
	}
}

func TestRejectedAfterRoundTrip(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.remoteURL = "http://example.invalid"
	a.tasksReading = true
	b := &delayedQueueBackend{&dropBackend{}, make(chan struct{}), make(chan struct{})}
	a.mgr = b
	a.attachImage([]byte("A"), "image/png", "A.png")
	first := "private " + a.editor.PendingText()
	a.editor.SetText("")
	a.enqueuePromptWithMode(first, session.QueueModeSteer, false)
	a.switchSession("other")
	for i := 0; i < maxPastedImages; i++ {
		a.attachImage([]byte("B"), "image/png", "B.png")
		a.editor.SetText("")
	}
	a.switchSession("active")
	close(b.reject)
	applyNextQueueReply(t, a)
	a.workers.Wait()
	text := a.editor.PendingText()
	files := append(a.imagePartsFor(text), a.draftImages...)
	if len(files) != 1 || files[0].Name != "A.png" {
		t.Fatalf("recovered %q with %d files", text, len(files))
	}
}

type attachmentTabBackend struct{ *dropBackend }

func (*attachmentTabBackend) SearchMentions(context.Context, session.MentionSearch) (session.MentionSearchResult, error) {
	return session.MentionSearchResult{}, nil
}
func TestTabFileOnly(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.queuePreference = session.QueueModeSteer
	a.remoteTurnActive = true
	b := &attachmentTabBackend{&dropBackend{}}
	a.mgr = b
	f := acp.ImagePartRef{Name: "other.png", DataURL: "data:image/png;base64,AAAA"}
	a.applyQueueResult(queueResult{action: "drop", images: []acp.ImagePartRef{f}})
	if len(a.draftImages) != 1 || !a.editor.IsEmpty() {
		t.Fatal("fixture")
	}
	a.dispatchInput([]byte{9})
	if len(b.queued) != 1 || b.queued[0].Name != f.Name {
		t.Fatalf("Tab queued %d files, left %d in editor", len(b.queued), len(a.draftImages))
	}
}

func TestStaleToolset(t *testing.T) {
	a := multimodalApp(t)
	h, err := remote.NewHandler(remote.Options{BaseURL: "http://example.invalid"})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	a.mgr = h
	a.tasksReading = true
	a.sessionID = "active"
	a.configOpts = []acp.ConfigOption{{ID: "toolset", CurrentValue: "old-lean"}}
	a.switchSession("other")
	a.applyLoopMessage(updateMsg{sessionID: "other", update: statusErr{msg: "load failed", always: true}})
	if opt := a.toolsetOption(); opt != nil && opt.CurrentValue == "old-lean" {
		t.Fatalf("after load failure, /toolset still reports %q", opt.CurrentValue)
	}
}

func TestRejectedBeforeTurn(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/foxxycode/info":
			_, _ = w.Write([]byte(`{"requireInlineFiles":true}`))
		case "/v1/responses":
			http.Error(w, `{"error":{"message":"session workspace changed during attachment hydration; retry the request"}}`, http.StatusConflict)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	h, err := remote.NewHandler(remote.Options{BaseURL: ts.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	a.mgr = h
	a.remoteURL = ts.URL
	files := []acp.ImagePartRef{{Name: "other.png", DataURL: "data:image/png;base64,AAAA"}}
	text := "look"
	_, refusal := h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{SessionID: a.sessionID, Prompt: []acp.ContentBlock{{Type: "text", Text: text}}, ImageParts: files}, noopUpdateSender{}, nil)
	if refusal == nil || !strings.Contains(refusal.Error(), "retry the request") {
		t.Fatalf("fixture %v", refusal)
	}
	a.holdPromptImages(text, files, 1)
	row := newUserMessage(a.theme, inertImageMarkers(text))
	a.chat.AddChild(row)
	a.applyLoopMessage(updateMsg{sessionID: a.sessionID, update: turnDone{sessionID: a.sessionID, text: text, row: row, images: files, err: refusal}})
	if a.editor.PendingText() != text || len(a.draftImages) != 1 || a.draftImages[0] != files[0] {
		t.Fatalf("pre-turn 409, recovered %q and %d files", a.editor.PendingText(), len(a.draftImages))
	}
}

func TestPendingLiteralCannotClaimALaterPaste(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.queuePreference = ""
	a.remoteTurnActive = true
	b := &attachmentTabBackend{&dropBackend{}}
	a.mgr = b
	const original = "describe the syntax [image #1]"
	a.onSubmit(original)
	if !a.queueChoicePending() || len(a.imagePartsFor(a.pendingQueueText)) != 0 {
		t.Fatal("expected an unbound draft")
	}
	a.attachImage([]byte("private"), "image/png", "private.png")
	if a.editor.IsEmpty() {
		t.Fatal("paste failed")
	}
	if !a.handleGlobalKey([]byte{3}) || !a.editor.IsEmpty() {
		t.Fatal("could not clear the second draft")
	}
	if !a.handleGlobalKey([]byte("1")) || b.queuedTo == "" {
		t.Fatal("queue confirmation failed")
	}
	if len(b.queued) > 0 {
		t.Fatalf("queued %q with deleted file %q", b.queuedTo, b.queued[0].Name)
	}
}

func TestInactiveBusyReturnsOriginalDraft(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.remoteURL = "http://example.invalid"
	a.tasksReading = true
	a.mgr = &attachmentTabBackend{&dropBackend{}}
	a.turnSessionID = a.sessionID
	a.turnActive = true
	files := []acp.ImagePartRef{{Name: "only.png", DataURL: "data:image/png;base64,QQ=="}}
	text := "look"
	a.holdPromptImages(text, files, 1)
	row := newUserMessage(a.theme, text)
	a.chat.AddChild(row)
	a.pendingSwitch = func() { a.switchSession("other") }
	a.applyLoopMessage(updateMsg{sessionID: "active", update: turnDone{sessionID: "active", row: row, text: text, images: files, err: remote.ErrSessionBusy}})
	if a.sessionID != "other" || len(a.draftImages) != 0 {
		t.Fatal("unexpected session")
	}
	a.switchSession("active")
	if len(a.draftImages) != 1 || a.editor.PendingText() != text {
		t.Fatalf("after remote 409 session_busy and resume: %q, %d files", a.editor.PendingText(), len(a.draftImages))
	}
}

type pendingModelBackend struct {
	*attachmentTabBackend
	entered, release chan struct{}
	sent             chan int
	failure          error
}

func (*pendingModelBackend) SessionByID(string) *session.State { return nil }

func (b *pendingModelBackend) ApplySessionSettings(_ context.Context, _ string, ch session.SettingsChange) (acp.SessionSettings, error) {
	close(b.entered)
	<-b.release
	return acp.SessionSettings{Model: *ch.Model}, b.failure
}

func (b *pendingModelBackend) HandleSessionPromptWithSender(_ context.Context, p acp.SessionPromptParams, _ acp.UpdateSender, _ *session.PromptRunOpts) (*acp.SessionPromptResult, error) {
	b.sent <- len(p.ImageParts)
	return nil, nil
}

func TestPendingModelBeforeAttachment(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("failure=%t", fail), func(t *testing.T) {
			a := multimodalApp(t)
			a.sessionID = "active"
			a.tasksReading = true
			a.remoteURL = "http://example.invalid"
			b := &pendingModelBackend{attachmentTabBackend: &attachmentTabBackend{&dropBackend{}}, entered: make(chan struct{}), release: make(chan struct{}), sent: make(chan int, 1)}
			if fail {
				b.failure = errors.New("model unavailable")
			}
			a.mgr = b
			defer a.Close()
			defer a.stopSpinner()
			a.draftImages = []acp.ImagePartRef{{Name: "only.png", DataURL: "data:image/png;base64,QQ=="}}
			a.onSubmit("/model replacement")
			select {
			case <-b.entered:
			case <-time.After(5 * time.Second):
				close(b.release)
				t.Fatal("model change did not start")
			}
			a.onSubmit("inspect")
			blocked := !a.turnActive && len(a.draftImages) == 0
			close(b.release)
			a.workers.Wait()
			if !blocked {
				t.Fatal("the prompt overtook /model")
			}
			for a.settingsTail[a.sessionID] != nil {
				applyNextQueueReply(t, a)
			}
			a.workers.Wait()
			if fail {
				if len(b.sent) != 0 || a.editor.PendingText() != "inspect" || len(a.draftImages) != 1 {
					t.Fatal("failed selection lost or submitted the draft")
				}
			} else if a.modelID != "replacement" || len(b.sent) != 1 || <-b.sent != 1 {
				t.Fatal("the file did not follow the confirmed model")
			}
		})
	}
}

func TestSwitchDuringDropLookup(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.remoteURL = "http://example.invalid"
	a.tasksReading = true
	row := session.QueuedMessage{ID: "q1", Text: "keep private"}
	b := &dropBackend{rows: []session.QueuedMessage{row}, taken: row}
	a.mgr = b
	a.dispatchQueueCommand("drop 1")
	a.switchSession("other")
	applyNextQueueReply(t, a)
	a.workers.Wait()
	applyNextQueueReply(t, a)
	if !a.editor.IsEmpty() {
		t.Fatal("another session received the take-back")
	}
	a.switchSession("active")
	if a.editor.PendingText() != row.Text {
		t.Fatal("missing take-back")
	}
	if b.takenID != "q1" {
		t.Fatalf("no DELETE for accepted /queue drop command, pending text %q", a.editor.PendingText())
	}
}

func TestAcrossSessionsShareAttachmentBudget(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.remoteURL = "http://example.invalid"
	a.tasksReading = true
	b := &delayedQueueBackend{&dropBackend{}, make(chan struct{}), make(chan struct{})}
	a.mgr = b
	files := make([]acp.ImagePartRef, 20)
	for i := range files {
		files[i] = acp.ImagePartRef{Name: fmt.Sprintf("a%d.png", i), DataURL: "data:image/png;base64,QQ=="}
	}
	a.applyQueueResult(queueResult{action: "drop", text: "A", images: files})
	text := a.editor.PendingText()
	a.editor.SetText("")
	a.enqueuePromptWithMode(text, session.QueueModeSteer, false)
	a.switchSession("other")
	defer func() { close(b.reject); a.workers.Wait() }()
	for i := 0; i <= maxPastedImages-len(files); i++ {
		a.attachImage([]byte("B"), "image/png", "B.png")
	}
	pending := a.otherReturns["active"].sendingImages.count
	if pending != len(files) {
		t.Fatal("missing reservation")
	}
	if pending+len(a.pasted) > maxPastedImages {
		t.Fatalf("%d files awaiting admission plus %d pictures in next session exceed %d", pending, len(a.pasted), maxPastedImages)
	}
}

type orderedModelBackend struct {
	*attachmentTabBackend
	entered, release chan struct{}
	model            string
	sent             chan string
}

func (*orderedModelBackend) SessionByID(string) *session.State { return nil }
func (b *orderedModelBackend) ApplySessionSettings(_ context.Context, _ string, ch session.SettingsChange) (acp.SessionSettings, error) {
	if *ch.Model == "trusted" {
		close(b.entered)
		<-b.release
	}
	b.model = *ch.Model
	return acp.SessionSettings{Model: b.model}, nil
}
func (b *orderedModelBackend) HandleSessionPromptWithSender(_ context.Context, p acp.SessionPromptParams, _ acp.UpdateSender, _ *session.PromptRunOpts) (*acp.SessionPromptResult, error) {
	b.sent <- fmt.Sprintf("%s (%d files)", b.model, len(p.ImageParts))
	return nil, nil
}
func (b *orderedModelBackend) HandleSessionSetConfigOption(ctx context.Context, p acp.SessionSetConfigOptionParams) (*acp.SessionSetConfigOptionResult, error) {
	_, err := b.ApplySessionSettings(ctx, p.SessionID, session.SettingsChange{Model: &p.Value})
	return &acp.SessionSetConfigOptionResult{}, err
}

func TestAttachmentBetweenModelSelections(t *testing.T) {
	for _, picker := range []bool{false, true} {
		t.Run(fmt.Sprintf("picker=%t", picker), func(t *testing.T) {
			a := multimodalApp(t)
			a.sessionID = "active"
			a.remoteURL = "http://example.invalid"
			a.tasksReading = true
			a.config().Paths.Home = t.TempDir()
			b := &orderedModelBackend{
				attachmentTabBackend: &attachmentTabBackend{&dropBackend{}},
				entered:              make(chan struct{}), release: make(chan struct{}),
				sent: make(chan string, 1), model: "previous",
			}
			a.mgr = b
			defer a.Close()
			defer a.stopSpinner()
			if picker {
				a.setModel("trusted")
			} else {
				a.onSubmit("/model trusted")
			}
			select {
			case <-b.entered:
			case <-time.After(5 * time.Second):
				close(b.release)
				t.Fatal("model selection did not start")
			}
			a.attachImage([]byte("private"), "image/png", "private.png")
			body := a.editor.PendingText()
			a.editor.SetText("")
			a.onSubmit(body)
			a.onSubmit("/model later")
			close(b.release)
			a.workers.Wait()
			for a.settingsTail[a.sessionID] != nil {
				applyNextQueueReply(t, a)
			}
			a.workers.Wait()
			select {
			case sent := <-b.sent:
				if sent != "trusted (1 files)" || b.model != "later" {
					t.Fatalf("file routed to %s, final model %s", sent, b.model)
				}
			default:
				t.Fatal("attachment was not sent")
			}
		})
	}
}

func TestInactiveReturnsCountAgainstPasteBudget(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "A"
	a.remoteURL = "http://example.invalid"
	a.tasksReading = true
	files := make([]acp.ImagePartRef, 20)
	for i := range files {
		files[i] = acp.ImagePartRef{Name: fmt.Sprintf("%02d.png", i), DataURL: "data:image/png;base64,QQ=="}
	}
	row := session.QueuedMessage{ID: "q1", Text: "keep", ImageParts: files}
	a.mgr = &dropBackend{rows: []session.QueuedMessage{row}, taken: row}
	a.dispatchQueueCommand("drop 1")
	a.switchSession("B")
	applyNextQueueReply(t, a)
	a.workers.Wait()
	applyNextQueueReply(t, a)
	for i := 0; i <= maxPastedImages-len(files); i++ {
		a.attachImage([]byte("B"), "image/png", "B.png")
	}
	held := len(a.otherReturns["A"].heldReturns[0].ImageParts)
	if len(a.pasted)+held > maxPastedImages {
		t.Fatalf("%d files from an ordinary take-back in A plus %d in B exceed %d", held, len(a.pasted), maxPastedImages)
	}
}

func TestHistoryRecallRetiresPendingPaste(t *testing.T) {
	a := multimodalApp(t)
	a.editor.AddToHistory("other")
	a.editor.SetText("first")
	release := make(chan struct{})
	a.imgIO = imageIO{read: func(ctx context.Context) (clipimage.Image, error) { <-release; return copiedPicture() }}
	a.pasteImage()
	a.editor.HandleInput([]byte{1})
	a.editor.HandleInput([]byte("\x1b[A"))
	pending := a.editor.PendingText()
	close(release)
	settle(t, a)
	if pending != "other" {
		t.Fatalf("history not recalled: %q", pending)
	}
	if len(a.imagePartsFor(a.editor.PendingText())) > 0 {
		t.Fatalf("paste followed history replacement to %q", a.editor.PendingText())
	}
}

func TestTypingDuringPasteKeepsOriginalDraft(t *testing.T) {
	a := multimodalApp(t)
	a.editor.SetText("first")
	release := make(chan struct{})
	a.imgIO = imageIO{read: func(context.Context) (clipimage.Image, error) { <-release; return copiedPicture() }}
	a.pasteImage()
	a.editor.HandleInput([]byte("!"))
	close(release)
	settle(t, a)
	text := a.editor.PendingText()
	if !strings.HasPrefix(text, "first!") || len(a.imagePartsFor(text)) != 1 {
		t.Fatalf("paste lost while editing the same draft: %q", text)
	}
}

func TestLiteralHistoryNeverBindsLaterPaste(t *testing.T) {
	a := multimodalApp(t)
	m := &dropBackend{}
	a.mgr = m
	a.turnActive = true
	a.queuePreference = session.QueueModeSteer
	a.editor.SetText("explain the literal [image #1]")
	a.editor.HandleInput([]byte("\r"))
	if m.queuedTo == "" || len(m.queued) > 0 {
		t.Fatal("first submission failed", m.queuedTo)
	}
	a.attachImage([]byte("private"), "image/png", "private.png")
	a.editor.SetText("")
	a.editor.HandleInput([]byte("\x1b[A"))
	if a.editor.PendingText() == "" {
		t.Fatal("history is empty")
	}
	a.editor.HandleInput([]byte("\r"))
	if len(m.queued) > 0 {
		t.Fatalf("recalled text %q now sends %s", m.queuedTo, m.queued[0].Name)
	}
}

type permissionTurnBackend struct {
	*attachmentTabBackend
	permissions                               chan string
	started, finish, changed, reply, selected chan struct{}
}

func (*permissionTurnBackend) SessionByID(string) *session.State { return nil }

func (b *permissionTurnBackend) ApplySessionSettings(_ context.Context, _ string, ch session.SettingsChange) (acp.SessionSettings, error) {
	if ch.PermissionMode != nil {
		b.permissions <- *ch.PermissionMode
		if *ch.PermissionMode == "ask" {
			close(b.changed)
		}
	}
	if ch.Model != nil {
		close(b.selected)
		return acp.SessionSettings{Model: *ch.Model}, nil
	}
	return acp.SessionSettings{PermissionMode: "ask"}, nil
}

func (b *permissionTurnBackend) HandleSessionPromptWithSender(_ context.Context, p acp.SessionPromptParams, sender acp.UpdateSender, _ *session.PromptRunOpts) (*acp.SessionPromptResult, error) {
	close(b.started)
	select {
	case <-b.reply:
		_ = sender.SendSessionUpdate(p.SessionID, acp.MessageChunkUpdate{SessionUpdate: acp.UpdateTypeAgentMessageChunk})
	case <-b.finish:
	}
	<-b.finish
	return nil, nil
}

func TestPermissionDuringAttachmentTurn(t *testing.T) {
	for _, withFile := range []bool{false, true} {
		a := multimodalApp(t)
		a.sessionID = "active"
		a.remoteURL = "http://example.invalid"
		a.tasksReading = true
		b := &permissionTurnBackend{
			permissions:          make(chan string, 2),
			attachmentTabBackend: &attachmentTabBackend{&dropBackend{}},
			started:              make(chan struct{}), finish: make(chan struct{}), changed: make(chan struct{}),
			reply: make(chan struct{}), selected: make(chan struct{}),
		}
		a.mgr = b
		a.editor.SetText("inspect")
		if withFile {
			a.attachImage([]byte("private"), "image/png", "private.png")
		}
		a.editor.HandleInput([]byte("\r"))
		select {
		case <-b.started:
		case <-time.After(5 * time.Second):
			close(b.finish)
			a.Close()
			t.Fatal("prompt did not start")
		}
		if withFile {
			a.onSubmit("/model later /permissions bypass")
		}
		a.onSubmit("/permissions ask")
		delayed := false
		select {
		case <-b.changed:
		case <-time.After(time.Second):
			delayed = true
		}
		if withFile {
			select {
			case <-b.selected:
				t.Error("model changed before routing the picture")
			default:
			}
			close(b.reply)
			select {
			case <-b.selected:
			case <-time.After(5 * time.Second):
				t.Error("model still blocked after first response")
			}
		}
		close(b.finish)
		a.workers.Wait()
		a.stopSpinner()
		a.Close()
		close(b.permissions)
		var applied []string
		for mode := range b.permissions {
			applied = append(applied, mode)
		}
		if strings.Join(applied, ",") != "ask" {
			t.Errorf("delayed command changed permissions: %v", applied)
		}
		if delayed {
			select {
			case <-b.changed:
				t.Errorf("withFile=%t: permission change only applied after turn ended", withFile)
			default:
				t.Fatal("permission change never applied")
			}
		}
	}
}

type failedPickBackend struct {
	*attachmentTabBackend
	started, finish chan struct{}
	sent            chan string
}

func (*failedPickBackend) SessionByID(string) *session.State { return nil }

func (b *failedPickBackend) ApplySessionSettings(_ context.Context, _ string, ch session.SettingsChange) (acp.SessionSettings, error) {
	if *ch.Model == "broken" {
		close(b.started)
		<-b.finish
		return acp.SessionSettings{}, context.DeadlineExceeded
	}
	return acp.SessionSettings{Model: *ch.Model}, nil
}

func (b *failedPickBackend) HandleSessionPromptWithSender(_ context.Context, p acp.SessionPromptParams, _ acp.UpdateSender, _ *session.PromptRunOpts) (*acp.SessionPromptResult, error) {
	b.sent <- p.Prompt[0].Text
	return nil, nil
}

func TestSecondSelectionOwnsItsPrompt(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.remoteURL = "http://example.invalid"
	a.tasksReading = true
	b := &failedPickBackend{&attachmentTabBackend{&dropBackend{}}, make(chan struct{}), make(chan struct{}), make(chan string, 2)}
	a.mgr = b
	defer a.Close()
	defer a.stopSpinner()
	a.onSubmit("/model broken")
	select {
	case <-b.started:
	case <-time.After(5 * time.Second):
		close(b.finish)
		t.Fatal("selection did not start")
	}
	a.onSubmit("first")
	a.onSubmit("/model replacement")
	a.onSubmit("second")
	close(b.finish)
	for a.settingsTail[a.sessionID] != nil {
		applyNextQueueReply(t, a)
	}
	a.workers.Wait()
	if a.modelID != "replacement" {
		t.Fatalf("second choice failed: %s", a.modelID)
	}
	if len(b.sent) != 1 || <-b.sent != "second" {
		t.Fatalf("the second selection worked, but its prompt was not sent, editor=%q", a.editor.PendingText())
	}
}

func TestLocalRefusalRestoresAttachmentDraft(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		busy       bool
	}{
		{"invalidFlag", "/model stub/eyes --count=0 inspect ", false},
		{"busyShell", "inspect ", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := multimodalApp(t)
			defer a.Close()
			a.shellActive = tc.busy
			a.editor.SetText(tc.text)
			a.attachImage([]byte("picture"), "image/png", "example.png")
			original := a.editor.PendingText()
			a.editor.HandleInput([]byte("\r"))
			if got := a.editor.PendingText(); got != original || len(a.imagePartsFor(got)) != 1 {
				t.Errorf("rejected %q, draft %q, attached %d", original, got, len(a.imagePartsFor(got)))
			}
		})
	}
}

func TestInvalidCommandKeepsIndependentFileWithText(t *testing.T) {
	a := multimodalApp(t)
	defer a.Close()
	a.restoreTakenMessage("review", []acp.ImagePartRef{{Name: "invoice.pdf", DataURL: "data:application/pdf;base64,QQ=="}})
	a.editor.SetText("/model stub/eyes --count=0 review")
	a.editor.HandleInput([]byte("\r"))
	if a.editor.PendingText() != "/model stub/eyes --count=0 review" || len(a.draftImages) != 1 || a.draftImages[0].Name != "invoice.pdf" {
		t.Error("command refusal separated the independent file from its draft")
	}
}

type busyModelBackend struct {
	*orderedModelBackend
	queuedTo chan string
}

func (b *busyModelBackend) HandleSessionPromptWithSender(_ context.Context, p acp.SessionPromptParams, _ acp.UpdateSender, _ *session.PromptRunOpts) (*acp.SessionPromptResult, error) {
	b.sent <- b.model
	return nil, remote.ErrSessionBusy
}
func (b *busyModelBackend) EnqueueFollowUpWithLocale(_ context.Context, _, _, _ string, _ session.QueueMode, images []acp.ImagePartRef, _ string) (session.QueuedMessage, bool, string, error) {
	if len(images) == 1 {
		b.queuedTo <- b.model
	}
	return session.QueuedMessage{}, true, "", nil
}
func TestBusyRetryPrecedesLaterSelection(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.remoteURL = "http://example.invalid"
	a.tasksReading = true
	a.config().Paths.Home = t.TempDir()
	b := &busyModelBackend{
		orderedModelBackend: &orderedModelBackend{
			attachmentTabBackend: &attachmentTabBackend{&dropBackend{}},
			sent:                 make(chan string, 1), model: "trusted",
		},
		queuedTo: make(chan string, 1),
	}
	a.mgr = b
	defer a.Close()
	defer a.stopSpinner()
	a.attachImage([]byte("private"), "image/png", "private.png")
	body := a.editor.PendingText()
	a.editor.SetText("")
	a.onSubmit(body)
	a.onSubmit("/model later")
	a.workers.Wait()
	select {
	case first := <-b.sent:
		if first != "trusted" {
			t.Fatal(first)
		}
	case <-time.After(time.Second):
		t.Fatal("no initial submit")
	}
	applyNextQueueReply(t, a)
	a.workers.Wait()
	select {
	case second := <-b.queuedTo:
		if second != "trusted" {
			t.Errorf("first request trusted, busy retry queued under %s", second)
		}
	case <-time.After(time.Second):
		t.Fatal("no retry")
	}
}

func TestInvalidToolsetRestoresPictureDraft(t *testing.T) {
	a := newReasoningAppOver(t, func(base backend) backend {
		base.(*session.Manager).Cfg().Models[0].Multimodal = true
		return base
	})
	defer a.Close()
	a.editor.SetText("/toolset missing inspect ")
	a.attachImage([]byte("image"), "image/png", "image.png")
	before := a.editor.PendingText()
	a.editor.HandleInput([]byte("\r"))
	timeout := time.After(5 * time.Second)
	for a.turnActive {
		select {
		case u := <-a.updatesCh:
			a.applyLoopMessage(u)
		case <-timeout:
			t.Fatal("prompt did not return")
		}
	}
	got := a.editor.PendingText()
	if parts := a.imagePartsFor(got); got != before || len(parts) != 1 || parts[0].Name != "image.png" || !strings.Contains(transcriptText(a), "unknown toolset") {
		t.Fatalf("refused draft %q became %q with %d files, chat: %s", before, got, len(parts), transcriptText(a))
	}
}

func TestQueueChoiceReturnsToOriginalSession(t *testing.T) {
	a := newReasoningApp(t)
	defer a.Close()
	a.config().Models[0].Multimodal = true
	a.remoteTurnActive = true
	a.queuePreference = ""
	old := a.sessionID
	a.restoreTakenMessage("lost follow-up ", []acp.ImagePartRef{{Name: "back.png", DataURL: "data:image/png;base64,QQ=="}})
	a.attachImage([]byte("marked"), "image/png", "marked.png")
	a.dispatchInput([]byte("\t"))
	if !strings.HasPrefix(a.pendingQueueText, "lost follow-up") || len(a.pendingQueueImages) != 1 {
		t.Fatalf("precondition: %q, %d", a.pendingQueueText, len(a.pendingQueueImages))
	}
	a.editor.SetText("/new")
	a.dispatchInput([]byte("\r"))
	for a.switching {
		applyNextQueueReply(t, a)
	}
	if a.sessionID == old {
		t.Fatal("no session switch")
	}
	a.workers.Wait()
	if !a.editor.IsEmpty() || len(a.draftImages) != 0 {
		t.Fatal("draft leaked into the new session")
	}
	a.switchSession(old)
	marked := a.imagePartsFor(a.editor.PendingText())
	if len(marked) != 1 || marked[0].Name != "marked.png" {
		t.Fatalf("marker binding lost: %+v", marked)
	}
	if !strings.HasPrefix(a.editor.PendingText(), "lost follow-up") || len(a.draftImages) != 1 || a.draftImages[0].Name != "back.png" {
		t.Fatalf("original session: pending=%q, files=%d, draft=%q, attachments=%d, held=%d", a.pendingQueueText, len(a.pendingQueueImages), a.editor.PendingText(), len(a.draftImages), len(a.heldReturns))
	}
}

func TestGoalResumeWaitsForModel(t *testing.T) {
	a := multimodalApp(t)
	a.sessionID = "active"
	a.remoteURL = "http://example.invalid"
	a.tasksReading = true
	a.config().Paths.Home = t.TempDir()
	b := &orderedModelBackend{attachmentTabBackend: &attachmentTabBackend{&dropBackend{}}, entered: make(chan struct{}), release: make(chan struct{}), sent: make(chan string, 1), model: "previous"}
	a.mgr = b
	defer a.Close()
	defer a.stopSpinner()
	a.onSubmit("/model trusted")
	select {
	case <-b.entered:
	case <-time.After(5 * time.Second):
		close(b.release)
		t.Fatal("model selection did not start")
	}
	a.submitMenuPrompt(goalResumePrompt)
	select {
	case sent := <-b.sent:
		t.Errorf("resume dispatched during model change: %s", sent)
	default:
	}
	close(b.release)
	a.workers.Wait()
	for a.settingsTail[a.sessionID] != nil {
		applyNextQueueReply(t, a)
	}
	a.workers.Wait()
	select {
	case got := <-b.sent:
		if got != "trusted (0 files)" {
			t.Fatalf("resume used %s", got)
		}
	default:
		t.Fatal("resume was not sent after model selection")
	}
}
