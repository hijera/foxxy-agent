package session

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
)

// A queue that was never opened belongs to no turn, so it refuses rather than
// holding words for a conversation that may be hours away.
func TestEnqueueRefusesWithoutATurn(t *testing.T) {
	st := &State{ID: "sess_queue_closed"}
	if _, err := st.EnqueueMessage("a follow-up"); !errors.Is(err, ErrNoActiveTurn) {
		t.Fatalf("enqueue on a closed queue = %v, want %v", err, ErrNoActiveTurn)
	}
	if st.MessageQueueOpen() {
		t.Fatal("the queue reports itself open before any turn started")
	}
}

func TestEnqueueNormalizesDocumentationLanguage(t *testing.T) {
	st := &State{ID: "sess_queue_lang"}
	st.OpenMessageQueue()
	msg, err := st.enqueueMessage("next", QueueModeAfterTurn, nil, "ru-RU")
	if err != nil {
		t.Fatal(err)
	}
	if msg.Lang != "ru" {
		t.Fatalf("lang = %q, want ru", msg.Lang)
	}
	msg, err = st.enqueueMessage("next", QueueModeAfterTurn, nil, "de_DE.UTF-8")
	if err != nil {
		t.Fatal(err)
	}
	if msg.Lang != "" {
		t.Fatalf("unsupported lang = %q, want empty for prompt inference", msg.Lang)
	}
}

func TestEnqueueTrimsAndRefusesEmpty(t *testing.T) {
	st := &State{ID: "sess_queue_empty"}
	st.OpenMessageQueue()
	if _, err := st.EnqueueMessage("   \n\t "); err == nil {
		t.Fatal("whitespace was accepted as a queued message")
	}
	msg, err := st.EnqueueMessage("  padded  ")
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if msg.Text != "padded" {
		t.Fatalf("queued text = %q, want %q", msg.Text, "padded")
	}
	if msg.ID == "" || msg.CreatedAt == "" {
		t.Fatalf("queued message is missing its identity: %+v", msg)
	}
}

func TestAfterTurnWaitsWhileSteerIsTaken(t *testing.T) {
	st := &State{ID: "sess_queue_modes"}
	st.OpenMessageQueue()
	if _, err := st.EnqueueMessageWithMode("next turn", QueueModeAfterTurn, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.EnqueueMessageWithMode("correct this step", QueueModeSteer, nil); err != nil {
		t.Fatal(err)
	}
	if got := st.TakeQueuedMessages(); len(got) != 1 || got[0].Text != "correct this step" {
		t.Fatalf("steer drain = %+v", got)
	}
	if got := st.QueuedMessages(); len(got) != 1 || got[0].Mode != QueueModeAfterTurn {
		t.Fatalf("waiting queue = %+v", got)
	}
	if got, ok := st.TakeQueuedMessagesOrClose(); !ok || len(got) != 1 || got[0].Text != "next turn" {
		t.Fatalf("next turn = %+v, %v", got, ok)
	}
}

// The boundary answers what was written for the ending turn first, as one
// batch, and only then starts the deferred prompts, one per run, oldest first.
func TestBoundaryTakesSteerBatchBeforeEachAfterTurnMessage(t *testing.T) {
	st := &State{ID: "sess_queue_boundary_order"}
	st.OpenMessageQueue()
	for _, q := range []struct {
		text string
		mode QueueMode
	}{
		{"deferred one", QueueModeAfterTurn},
		{"steer one", QueueModeSteer},
		{"deferred two", QueueModeAfterTurn},
		{"steer two", QueueModeSteer},
	} {
		if _, err := st.EnqueueMessageWithMode(q.text, q.mode, nil); err != nil {
			t.Fatal(err)
		}
	}
	var runs [][]string
	for {
		batch, more := st.TakeQueuedMessagesOrClose()
		if !more {
			break
		}
		var texts []string
		for _, m := range batch {
			texts = append(texts, m.Text)
		}
		runs = append(runs, texts)
	}
	want := [][]string{{"steer one", "steer two"}, {"deferred one"}, {"deferred two"}}
	if fmt.Sprint(runs) != fmt.Sprint(want) {
		t.Fatalf("boundary runs = %v, want %v", runs, want)
	}
	if st.MessageQueueOpen() {
		t.Fatal("the boundary found nothing and left the queue open")
	}
}

// A message taken by the boundary and put back (its run was stopped before it
// read it) waits at the head of the queue, ahead of what arrived meanwhile.
func TestReturnedMessagesWaitFirst(t *testing.T) {
	st := &State{ID: "sess_queue_returned"}
	st.OpenMessageQueue()
	if _, err := st.EnqueueMessageWithMode("deferred", QueueModeAfterTurn, nil); err != nil {
		t.Fatal(err)
	}
	taken, ok := st.TakeQueuedMessagesOrClose()
	if !ok || len(taken) != 1 {
		t.Fatalf("boundary took %+v, %v", taken, ok)
	}
	if _, err := st.EnqueueMessageWithMode("written later", QueueModeAfterTurn, nil); err != nil {
		t.Fatal(err)
	}
	before := st.QueueVersion()
	st.ReturnQueuedMessages(taken)
	got := st.QueuedMessages()
	if len(got) != 2 || got[0].Text != "deferred" || got[1].Text != "written later" {
		t.Fatalf("queue after the return = %+v", got)
	}
	if st.QueueVersion() <= before {
		t.Fatal("returning messages did not move the queue version")
	}
}

func TestRetainedMessageCanSwitchToSteerBeforeNextTurn(t *testing.T) {
	st := &State{ID: "sess_queue_retained"}
	st.OpenMessageQueue()
	msg, err := st.EnqueueMessageWithMode("next turn", QueueModeAfterTurn, nil)
	if err != nil {
		t.Fatal(err)
	}
	st.CloseMessageQueue()
	if !st.SetQueuedMessageMode(msg.ID, QueueModeSteer) {
		t.Fatal("retained message missing")
	}
	st.OpenMessageQueue()
	if got := st.TakeQueuedMessages(); len(got) != 1 || got[0].ID != msg.ID {
		t.Fatalf("next turn steer = %+v", got)
	}
}

// A row switched to the other mode before the boundary reads it is taken as
// what it is now: a message moved to steer joins the batch for the ending
// turn, one moved to after_turn waits for a run of its own.
func TestModeSwitchBeforeTheBoundaryIsHonoured(t *testing.T) {
	st := &State{ID: "sess_queue_boundary_switch"}
	st.OpenMessageQueue()
	late, err := st.EnqueueMessageWithMode("late change", QueueModeAfterTurn, nil)
	if err != nil {
		t.Fatal(err)
	}
	soon, err := st.EnqueueMessageWithMode("can wait", QueueModeSteer, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !st.SetQueuedMessageMode(late.ID, QueueModeSteer) || !st.SetQueuedMessageMode(soon.ID, QueueModeAfterTurn) {
		t.Fatal("mode switch failed")
	}
	if got, ok := st.TakeQueuedMessagesOrClose(); !ok || len(got) != 1 || got[0].ID != late.ID {
		t.Fatalf("boundary batch = %+v, %v; want the message switched to steer", got, ok)
	}
	if got, ok := st.TakeQueuedMessagesOrClose(); !ok || len(got) != 1 || got[0].ID != soon.ID {
		t.Fatalf("next run = %+v, %v; want the message switched to after_turn", got, ok)
	}
}

func TestQueueIsCapped(t *testing.T) {
	st := &State{ID: "sess_queue_cap"}
	st.OpenMessageQueue()
	for i := 0; i < MaxQueuedMessages; i++ {
		if _, err := st.EnqueueMessage(fmt.Sprintf("message %d", i)); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
	if _, err := st.EnqueueMessage("one too many"); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("enqueue past the cap = %v, want %v", err, ErrQueueFull)
	}
	if got := len(st.QueuedMessages()); got != MaxQueuedMessages {
		t.Fatalf("queue holds %d messages, want %d", got, MaxQueuedMessages)
	}
}

func TestCancelRemovesOnlyThatMessage(t *testing.T) {
	st := &State{ID: "sess_queue_cancel"}
	st.OpenMessageQueue()
	first, _ := st.EnqueueMessage("first")
	second, _ := st.EnqueueMessage("second")
	third, _ := st.EnqueueMessage("third")

	if !st.CancelQueuedMessage(second.ID) {
		t.Fatal("cancelling a queued message reported it missing")
	}
	if st.CancelQueuedMessage(second.ID) {
		t.Fatal("cancelling the same message twice reported it present")
	}
	if st.CancelQueuedMessage("q_nothing") {
		t.Fatal("cancelling an unknown id reported it present")
	}
	left := st.QueuedMessages()
	if len(left) != 2 || left[0].ID != first.ID || left[1].ID != third.ID {
		t.Fatalf("queue after the cancel = %+v, want %s then %s", left, first.ID, third.ID)
	}
}

// QueuedMessages hands back a copy: a caller that rewrites what it was given
// must not be rewriting the queue.
func TestQueuedMessagesIsACopy(t *testing.T) {
	st := &State{ID: "sess_queue_copy"}
	st.OpenMessageQueue()
	if _, err := st.EnqueueMessage("original"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	snapshot := st.QueuedMessages()
	snapshot[0].Text = "rewritten"
	if got := st.QueuedMessages()[0].Text; got != "original" {
		t.Fatalf("the queue was mutated through its snapshot: %q", got)
	}
}

func TestQueuedImagePartsAreCopied(t *testing.T) {
	st := &State{ID: "sess_queue_image_copy"}
	st.OpenMessageQueue()
	parts := []acp.ImagePartRef{{Name: "original.png", DataURL: "data:image/png;base64,YQ=="}}
	if _, err := st.EnqueueMessageWithMode("image", QueueModeSteer, parts); err != nil {
		t.Fatal(err)
	}
	parts[0].Name = "changed.png"
	rows := st.QueuedMessages()
	rows[0].ImageParts[0].Name = "snapshot.png"
	if got := st.QueuedMessages()[0].ImageParts[0].Name; got != "original.png" {
		t.Fatalf("queued image mutated: %q", got)
	}
}

// What a queue snapshot says an attachment weighs: the bytes its base64
// payload decodes to, never a negative number - for canonical payloads,
// unpadded ones, ones padded more than the final quartet and ones wrapped
// across lines alike.
func TestQueuedImageSizeBytes(t *testing.T) {
	for _, tc := range []struct {
		name, dataURL string
		want          int
		mime          string
	}{
		{"one byte", "data:image/png;base64,YQ==", 1, "image/png"},
		{"two bytes", "data:image/jpeg;base64,YWI=", 2, "image/jpeg"},
		{"three bytes", "data:image/png;base64,YWJj", 3, "image/png"},
		{"padding in more than the last quartet", "data:image/png;base64,YQ==YQ==", 2, "image/png"},
		{"unpadded one byte", "data:image/png;base64,YQ", 1, "image/png"},
		{"unpadded two bytes", "data:image/png;base64,YWI", 2, "image/png"},
		{"wrapped across lines", "data:image/png;base64,YQ==\r\nYQ==", 2, "image/png"},
		{"padding with no payload", "data:image/png;base64,A=", 0, "image/png"},
		{"a single padding mark", "data:image/png;base64,=", 0, "image/png"},
		{"not base64 at all", "data:image/png,raw", 0, "image/png"},
		{"not a data URI", "https://example.invalid/x.png", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := queuedImage(acp.ImagePartRef{Name: "x.png", DataURL: tc.dataURL})
			if got.SizeBytes != tc.want {
				t.Errorf("size = %d, want %d (%q)", got.SizeBytes, tc.want, tc.dataURL)
			}
			if got.MimeType != tc.mime {
				t.Errorf("mime = %q, want %q", got.MimeType, tc.mime)
			}
		})
	}
}

// The read-side twin of the enqueue gate: a message queued while the model took
// images is delivered without them - and names what it lost - once the model is
// one that takes none. Never a failed turn over pictures queued earlier.
func TestQueuedImagesForModel(t *testing.T) {
	parts := []acp.ImagePartRef{
		{Name: "shot.png", DataURL: "data:image/png;base64,YQ=="},
		{Name: "", DataURL: "data:image/png;base64,YWI="},
	}
	cfg := &config.Config{Models: []config.ModelEntry{
		{Model: "p/multimodal", Multimodal: true},
		{Model: "p/text", Multimodal: false},
	}}
	kept, note := QueuedImagesForModel(cfg, "p/multimodal", parts)
	if len(kept) != 2 || kept[0].Name != "shot.png" || note != "" {
		t.Fatalf("multimodal model: kept=%+v note=%q, want both images and no note", kept, note)
	}
	for _, tc := range []struct{ name, modelID string }{
		{"text-only model", "p/text"},
		{"unknown model fails closed", "p/unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kept, note := QueuedImagesForModel(cfg, tc.modelID, parts)
			if len(kept) != 0 {
				t.Fatalf("kept %d images, want none", len(kept))
			}
			// The note names every lost attachment - an unnamed one as "image" -
			// under the marker the model and the client already know.
			if !strings.Contains(note, "[image not shown] shot.png, image") {
				t.Errorf("the note does not name the lost images: %q", note)
			}
		})
	}
	kept, note = QueuedImagesForModel(nil, "p/multimodal", parts)
	if len(kept) != 0 || note == "" {
		t.Fatalf("no config: kept=%d note=%q, want the images dropped", len(kept), note)
	}
	if kept, note := QueuedImagesForModel(cfg, "p/text", nil); len(kept) != 0 || note != "" {
		t.Fatalf("a message with no images: kept=%d note=%q", len(kept), note)
	}
}

// The mid-turn drain leaves the queue open, so the next step can be corrected
// too; the boundary drain closes it only when it finds nothing.
func TestTakeQueuedMessagesKeepsTheQueueOpen(t *testing.T) {
	st := &State{ID: "sess_queue_drain"}
	st.OpenMessageQueue()
	if _, err := st.EnqueueMessage("first"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if got := st.TakeQueuedMessages(); len(got) != 1 {
		t.Fatalf("drained %d messages, want 1", len(got))
	}
	if !st.MessageQueueOpen() {
		t.Fatal("the mid-turn drain closed the queue")
	}
	if _, err := st.EnqueueMessage("second"); err != nil {
		t.Fatalf("enqueue after the drain: %v", err)
	}
}

func TestTakeQueuedMessagesOrCloseClosesOnlyWhenEmpty(t *testing.T) {
	st := &State{ID: "sess_queue_boundary"}
	st.OpenMessageQueue()
	if _, err := st.EnqueueMessage("late follow-up"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	got, more := st.TakeQueuedMessagesOrClose()
	if !more || len(got) != 1 {
		t.Fatalf("boundary drain = (%d, %v), want one message and more", len(got), more)
	}
	if !st.MessageQueueOpen() {
		t.Fatal("a boundary drain that found work closed the queue")
	}

	got, more = st.TakeQueuedMessagesOrClose()
	if more || len(got) != 0 {
		t.Fatalf("second boundary drain = (%d, %v), want nothing and done", len(got), more)
	}
	if st.MessageQueueOpen() {
		t.Fatal("the boundary drain found nothing and left the queue open")
	}
	if _, err := st.EnqueueMessage("too late"); !errors.Is(err, ErrNoActiveTurn) {
		t.Fatalf("enqueue after the boundary closed = %v, want %v", err, ErrNoActiveTurn)
	}
}

// Opening a turn's queue never inherits what an earlier turn did not read.
func TestOpenMessageQueueDropsWhatTheLastTurnLeft(t *testing.T) {
	st := &State{ID: "sess_queue_reopen"}
	st.OpenMessageQueue()
	if _, err := st.EnqueueMessage("from the old turn"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	st.OpenMessageQueue()
	if got := st.QueuedMessages(); len(got) != 0 {
		t.Fatalf("the new turn inherited %d messages", len(got))
	}
}

func TestCloseMessageQueueReturnsLeftoversOnce(t *testing.T) {
	st := &State{ID: "sess_queue_close"}
	st.OpenMessageQueue()
	if _, err := st.EnqueueMessage("never read"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if left := st.CloseMessageQueue(); len(left) != 1 {
		t.Fatalf("close returned %d leftovers, want 1", len(left))
	}
	if left := st.CloseMessageQueue(); len(left) != 0 {
		t.Fatalf("the second close returned %d leftovers, want none", len(left))
	}
}

// The ordinary path closes the queue twice - the boundary drain finds nothing,
// then the turn releases - and the second close must say nothing: a version and
// a frame spent on "still empty" is noise every client has to apply.
func TestASecondCloseChangesNothing(t *testing.T) {
	st := &State{ID: "sess_queue_close_twice"}
	notifications := 0
	st.SetQueueNotifier(func() { notifications++ })
	st.OpenMessageQueue()

	_, closed := st.TakeQueuedMessagesOrClose()
	if closed {
		t.Fatal("an empty queue reported work to do")
	}
	afterFirst := notifications
	_, version := st.QueueSnapshot()

	st.CloseMessageQueue()
	if notifications != afterFirst {
		t.Fatalf("the second close announced itself (%d notifications, want %d)", notifications, afterFirst)
	}
	if _, v := st.QueueSnapshot(); v != version {
		t.Fatalf("the second close spent a version: %d then %d", version, v)
	}
}

func TestQueuedPromptBlocksJoinsInOrder(t *testing.T) {
	blocks := QueuedPromptBlocks([]QueuedMessage{{Text: "first"}, {Text: "second"}})
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want one prompt", len(blocks))
	}
	if want := "first\n\nsecond"; blocks[0].Text != want {
		t.Fatalf("prompt = %q, want %q", blocks[0].Text, want)
	}
}

// The queue is written by whoever is watching and read by the turn's goroutine,
// so the two must not need a lock of the caller's own.
func TestQueueIsSafeUnderConcurrentWritersAndDrains(t *testing.T) {
	st := &State{ID: "sess_queue_race"}
	st.OpenMessageQueue()

	var wg sync.WaitGroup
	var mu sync.Mutex
	read := map[string]bool{}
	accepted := map[string]bool{}

	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			// The cap is small on purpose, so a full queue is an ordinary
			// answer here rather than a failure. Only what the queue accepted
			// is something it then owes the turn.
			msg, err := st.EnqueueMessage(fmt.Sprintf("m%d", i))
			if err != nil {
				continue
			}
			mu.Lock()
			accepted[msg.ID] = true
			mu.Unlock()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			for _, m := range st.TakeQueuedMessages() {
				mu.Lock()
				if read[m.ID] {
					mu.Unlock()
					t.Errorf("message %s was read twice", m.ID)
					return
				}
				read[m.ID] = true
				mu.Unlock()
			}
		}
	}()
	wg.Wait()

	left := map[string]bool{}
	for _, m := range st.CloseMessageQueue() {
		if read[m.ID] {
			t.Fatalf("message %s was both read and left in the queue", m.ID)
		}
		left[m.ID] = true
	}
	// Accepting a message is a promise: it is either read by the turn or still
	// waiting when the turn ends. Anything in neither set was dropped in the
	// middle, which is the failure this test exists to catch.
	mu.Lock()
	defer mu.Unlock()
	for id := range accepted {
		if !read[id] && !left[id] {
			t.Fatalf("message %s was accepted and then lost: neither read nor left in the queue", id)
		}
	}
	if len(accepted) == 0 {
		t.Fatal("the queue accepted nothing; the test proved nothing")
	}
}

func TestManagerQueueRefusesUnknownSession(t *testing.T) {
	m := &Manager{}
	if _, _, err := m.EnqueueTurnMessage("sess_missing", "text"); err == nil ||
		!strings.Contains(err.Error(), "session not found") {
		t.Fatalf("enqueue on a missing session = %v, want a not-found error", err)
	}
	if _, _, err := m.EnqueueTurnMessage("  ", "text"); err == nil {
		t.Fatal("enqueue accepted an empty session id")
	}
}

// Every change announces itself once through the notifier the manager installs,
// and the snapshot it reads back names the version of exactly that content.
func TestQueueNotifierFiresOnEveryChangeWithAMatchingSnapshot(t *testing.T) {
	st := &State{ID: "sess_queue_notify"}
	type seen struct {
		texts   []string
		version uint64
	}
	var mu sync.Mutex
	var got []seen
	st.SetQueueNotifier(func() {
		msgs, v := st.QueueSnapshot()
		texts := make([]string, 0, len(msgs))
		for _, m := range msgs {
			texts = append(texts, m.Text)
		}
		mu.Lock()
		got = append(got, seen{texts: texts, version: v})
		mu.Unlock()
	})

	st.OpenMessageQueue()
	first, err := st.EnqueueMessage("first")
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if _, err := st.EnqueueMessage("second"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if !st.CancelQueuedMessage(first.ID) {
		t.Fatal("cancel reported the message missing")
	}
	st.TakeQueuedMessages()
	st.CloseMessageQueue()

	mu.Lock()
	defer mu.Unlock()
	wantTexts := [][]string{
		{},                  // open
		{"first"},           // enqueue
		{"first", "second"}, // enqueue
		{"second"},          // cancel
		{},                  // drain
		{},                  // close
	}
	if len(got) != len(wantTexts) {
		t.Fatalf("notifier fired %d times, want %d: %+v", len(got), len(wantTexts), got)
	}
	for i, want := range wantTexts {
		if len(got[i].texts) != len(want) {
			t.Fatalf("notification %d carried %v, want %v", i, got[i].texts, want)
		}
		for j := range want {
			if got[i].texts[j] != want[j] {
				t.Fatalf("notification %d carried %v, want %v", i, got[i].texts, want)
			}
		}
		if i > 0 && got[i].version <= got[i-1].version {
			t.Fatalf("version did not advance at notification %d: %d then %d",
				i, got[i-1].version, got[i].version)
		}
	}
}

// A cancel that takes the last message and a drain that takes it first must not
// be able to hand a watcher a stale list under a fresh version: the snapshot is
// read under the same lock the change was made under.
func TestQueueSnapshotPairsContentWithItsOwnVersion(t *testing.T) {
	st := &State{ID: "sess_queue_snapshot"}
	st.OpenMessageQueue()
	if _, err := st.EnqueueMessage("only"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	msgs, v1 := st.QueueSnapshot()
	if len(msgs) != 1 {
		t.Fatalf("snapshot holds %d messages, want 1", len(msgs))
	}
	st.TakeQueuedMessages()
	empty, v2 := st.QueueSnapshot()
	if len(empty) != 0 {
		t.Fatalf("snapshot after the drain holds %d messages", len(empty))
	}
	if v2 <= v1 {
		t.Fatalf("version did not advance across the drain: %d then %d", v1, v2)
	}
}

// The version is process-wide, so a session whose live state is rebuilt does
// not publish numbers a client has already applied and would now ignore.
func TestQueueVersionDoesNotRestartWithTheState(t *testing.T) {
	first := &State{ID: "sess_queue_epoch"}
	first.OpenMessageQueue()
	if _, err := first.EnqueueMessage("before"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	_, highWater := first.QueueSnapshot()

	rebuilt := &State{ID: "sess_queue_epoch"}
	rebuilt.OpenMessageQueue()
	if _, v := rebuilt.QueueSnapshot(); v <= highWater {
		t.Fatalf("the rebuilt session published version %d, at or below the %d a client already applied", v, highWater)
	}
}

func TestQueuedAttachmentLaterSuccessReplacesFailure(t *testing.T) {
	failed := acp.ContentBlock{Resource: &acp.Resource{URI: "https://example.com", Text: "Not inlined: timeout", InlineFailed: true}}
	succeeded := acp.ContentBlock{Resource: &acp.Resource{URI: "https://example.com", Text: "page body"}}
	claimed := map[string]int{}
	out := claimQueuedAttachment(nil, claimed, "url|https://example.com", failed)
	out = claimQueuedAttachment(out, claimed, "url|https://example.com", succeeded)
	if len(out) != 1 || out[0].Resource.Text != "page body" {
		t.Fatalf("attachments = %+v, want only the successful fetch", out)
	}
	out = claimQueuedAttachment(out, claimed, "url|https://example.com", failed)
	if len(out) != 1 || out[0].Resource.Text != "page body" {
		t.Fatalf("a later failure replaced the successful fetch: %+v", out)
	}

	prefixed := acp.ContentBlock{Resource: &acp.Resource{URI: "https://example.com", Text: "Not inlined: this is the file's first line"}}
	claimed = map[string]int{}
	out = claimQueuedAttachment(nil, claimed, "url|https://example.com", prefixed)
	out = claimQueuedAttachment(out, claimed, "url|https://example.com", failed)
	if len(out) != 1 || out[0].Resource.Text != prefixed.Resource.Text {
		t.Fatalf("successful text with the old marker prefix was replaced: %+v", out)
	}
}

func TestSteerBatchesRespectModelPictureBudget(t *testing.T) {
	for _, midTurn := range []bool{false, true} {
		st := &State{}
		st.OpenMessageQueue()
		pictures := make([]acp.ImagePartRef, llm.MaxRequestPictures+1)
		for i := range pictures {
			pictures[i].DataURL = "data:image/png;base64,AAAA"
		}
		if _, err := st.EnqueueMessageWithMode("too many", QueueModeSteer, pictures); !errors.Is(err, ErrPictureBudget) || len(st.QueuedMessages()) != 0 {
			t.Fatalf("oversized message admitted: %v", err)
		}
		for _, files := range [][]acp.ImagePartRef{pictures[1:], pictures[:1]} {
			if _, err := st.EnqueueMessageWithMode("batch", QueueModeSteer, files); err != nil {
				t.Fatal(err)
			}
		}
		var first []QueuedMessage
		if midTurn {
			first = st.TakeQueuedMessages()
		} else {
			first, _ = st.TakeQueuedMessagesOrClose()
		}
		if len(first) != 1 || len(first[0].ImageParts) != llm.MaxRequestPictures || len(st.QueuedMessages()) != 1 {
			t.Fatal("steer consumed more than one request's pictures")
		}
		if next := st.TakeQueuedMessages(); len(next) != 1 || len(next[0].ImageParts) != 1 {
			t.Fatal("lost the next batch")
		}
	}
}

func TestQueueReasoningValidatedUnderSettingsLock(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{
		Providers: []config.ProviderConfig{{Name: "p1", Type: "openai"}},
		Models: []config.ModelEntry{
			{Model: "p1/gpt-5", ReasoningDefault: "medium"},
			{Model: "p1/gpt-4o"},
		},
		Agent: config.Agent{Model: "p1/gpt-5"},
		Paths: config.Paths{Home: root, CWD: root},
	}
	m := NewManager(cfg, nil, nil, slog.Default(), root, nil)
	res, err := m.HandleSessionNew(t.Context(), acp.SessionNewParams{CWD: root})
	if err != nil {
		t.Fatal(err)
	}
	st := m.SessionByID(res.SessionID)
	st.OpenMessageQueue()
	st.settingsWriteMu.Lock()
	result := make(chan error, 1)
	go func() {
		_, _, _, err := m.EnqueueFollowUpWithLocale(t.Context(), res.SessionID, "/reasoning high\ninspect", "web", QueueModeSteer, nil, "en")
		result <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st.queueMu.Lock()
		n := st.queueReserved
		st.queueMu.Unlock()
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			st.settingsWriteMu.Unlock()
			t.Fatal("queue did not reserve a slot before validation")
		}
		time.Sleep(time.Millisecond)
	}
	model := "p1/gpt-4o"
	ch := SettingsChange{Model: &model}
	values, err := m.validateSettingsChange(st, ch)
	if err == nil {
		m.writeSettings(st, ch, values)
	}
	st.settingsWriteMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	high := "high"
	if _, err := m.validateSettingsChange(st, SettingsChange{Reasoning: &high}); err == nil {
		t.Fatal("fixture model supports high")
	}
	if err := <-result; err == nil || st.GetSelectedReasoning() == "high" {
		t.Fatalf("queued invalid choice %s for %s", st.GetSelectedReasoning(), st.GetSelectedModelID())
	}
	if len(st.QueuedMessages()) != 0 || st.queueReserved != 0 {
		t.Fatal("failed validation left a message or consumed a slot")
	}
}

func TestPictureRouteReservesOnlyTheOriginalChoice(t *testing.T) {
	cfg := &config.Config{Models: []config.ModelEntry{{Model: "stub/vision", Multimodal: true}}, Agent: config.Agent{Model: "stub/vision"}}
	m := NewManager(cfg, nil, nil, slog.Default(), t.TempDir(), nil)
	st := &State{ID: "sess_picture"}
	st.ArmTurnOverride(SettingToolset, "lean", 1)
	st.preparePictureTurn("stub/vision")
	if got := st.TurnOverrides(); len(got) != 1 || !got[0].Active || got[0].TurnsLeft != 0 {
		t.Fatalf("reservation counted twice: %+v", got)
	}
	st.EndTurnSettings()
	if got := st.TurnOverrides(); len(got) != 1 || got[0].Active || got[0].TurnsLeft != 1 {
		t.Fatalf("refusal spent an override: %+v", got)
	}
	u := &AssetUpload{route: st.preparePictureTurn("stub/vision")}
	st.ArmTurnOverride(SettingToolset, "lean", 1)
	if err := m.commitUpload(st, u, false); err != nil {
		t.Fatal(err)
	}
	st.EndTurnSettings()
	if got := st.TurnOverrides(); len(got) != 1 || got[0].Active || got[0].TurnsLeft != 1 || got[0].Value != "lean" {
		t.Fatalf("commit spent a newer --once: %+v", got)
	}
}

func TestPictureSettingsConflictKeepsOnlyEarlierAndConcurrentChoices(t *testing.T) {
	cfg := &config.Config{Models: []config.ModelEntry{{Model: "stub/vision", Multimodal: true}}, Agent: config.Agent{Model: "stub/vision"}}
	m := NewManager(cfg, nil, nil, slog.Default(), t.TempDir(), nil)
	st := &State{ID: "sess_picture"}
	st.ArmTurnOverride(SettingMode, "plan", 2)
	toolset, mode, permission := "default", "ask", "ask"
	changes := []SettingsChange{{Toolset: &toolset}, {Mode: &mode, PermissionMode: &permission, Turns: 1}}
	u := &AssetUpload{}
	if _, err := m.admitPictureSettings(st.ID, st, changes, &PromptRunOpts{RequirePictures: true}, u); err != nil {
		t.Fatal(err)
	}
	if st.GetSelectedToolset() != "" || len(st.TurnOverrides()) != 1 {
		t.Fatal("unaccepted settings visible during preparation")
	}
	st.SetSelectedModelID("stub/vision")
	if err := m.commitUpload(st, u, false); !errors.Is(err, ErrSettingsChanged) {
		t.Fatalf("want conflict, got %v", err)
	}
	st.EndTurnSettings()
	if got := st.TurnOverrides(); len(got) != 1 || got[0].Value != "plan" || got[0].TurnsLeft != 2 || st.GetSelectedToolset() != "" || st.GetSelectedModelID() != "stub/vision" {
		t.Fatalf("refusal changed settings: %+v, tools %q, model %q", got, st.GetSelectedToolset(), st.GetSelectedModelID())
	}
}

func TestEmptySteerPollPreservesTakeBackVersion(t *testing.T) {
	st := &State{ID: "sess_queue"}
	st.OpenMessageQueue()
	row, err := st.EnqueueMessageWithMode("after", QueueModeAfterTurn, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, v := st.QueueSnapshot()
	if got := st.ReserveQueuedMessages(); len(got) != 0 {
		t.Fatal(got)
	}
	rows, v2 := st.QueueSnapshot()
	if _, _, ok := st.takeBackQueuedMessage(row.ID, v); !ok {
		t.Fatalf("unchanged after_turn %v, version %d -> %d, take-back rejected", rows, v, v2)
	}
}

func TestPictureRouteRejectsConfigReload(t *testing.T) {
	cfg := &config.Config{Models: []config.ModelEntry{{Model: "stub/vision", Multimodal: true}}, Agent: config.Agent{Model: "stub/vision"}}
	m := NewManager(cfg, nil, nil, slog.Default(), t.TempDir(), nil)
	st := &State{ID: "sess_picture"}
	u := &AssetUpload{}
	if _, err := m.admitPictureSettings(st.ID, st, nil, &PromptRunOpts{RequirePictures: true}, u); err != nil {
		t.Fatal(err)
	}
	defer st.EndTurnSettings()
	// Same model ID, different capability while a mention is resolving.
	m.ReplaceConfig(&config.Config{Models: []config.ModelEntry{{Model: "stub/vision"}}, Agent: cfg.Agent})
	if err := m.commitUpload(st, u, false); !errors.Is(err, ErrSettingsChanged) {
		t.Fatalf("expected refusal after reload, got %v", err)
	}
}
