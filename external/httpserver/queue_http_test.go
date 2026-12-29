//go:build http

package httpserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/remote"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// postQueue queues body on the running turn of s and decodes the answer.
func postQueue(t *testing.T, s *queueHTTPState, body string) (int, map[string]interface{}) {
	t.Helper()
	res, err := http.Post(s.queueURL(""), "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	out := map[string]interface{}{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func runningQueueStand(t *testing.T, textOnly bool) *queueHTTPState {
	t.Helper()
	s := &queueHTTPState{}
	s.reset()
	s.textOnlyModel = textOnly
	t.Cleanup(s.close)
	if err := s.startServer(); err != nil {
		t.Fatal(err)
	}
	if err := s.haveSession(); err != nil {
		t.Fatal(err)
	}
	if err := s.turnIsRunning(); err != nil {
		t.Fatal(err)
	}
	return s
}

// A model that reads no images gets none, the rule POST /v1/responses applies
// to an ordinary prompt: the text is queued without the image, and the answer
// says how many attachments were dropped so the client can show it rather than
// a queue row that quietly lost them. An image alone leaves nothing to queue at
// all, and is refused as that - never as an empty message.
func TestQueueHTTPDropsImagesForATextOnlyModel(t *testing.T) {
	s := runningQueueStand(t, true)
	status, out := postQueue(t, s, `{"text":"inspect","inline_files":[{"name":"pixel.png","data_url":"`+queueFeatureImage+`"}]}`)
	msg, _ := out["message"].(map[string]interface{})
	if status != http.StatusCreated || msg["text"] != "inspect" || msg["imageParts"] != nil {
		t.Fatalf("text with an image for a text-only model: %d %v", status, out)
	}
	if got := out["images_dropped"]; got != float64(1) {
		t.Fatalf("images_dropped = %v, want 1: the drop must be named in the answer", got)
	}
	rows, err := s.srv.mgr.QueuedTurnMessages(s.sessionID)
	if err != nil || len(rows) != 1 || len(rows[0].ImageParts) != 0 {
		t.Fatalf("queued rows = %+v, %v; want the text without the image", rows, err)
	}
	status, out = postQueue(t, s, `{"text":"","inline_files":[{"name":"pixel.png","data_url":"`+queueFeatureImage+`"}]}`)
	errObj, _ := out["error"].(map[string]interface{})
	if status != http.StatusBadRequest || errObj["code"] != "model_not_multimodal" {
		t.Fatalf("an image alone for a text-only model answered %d %v, want 400 model_not_multimodal", status, out)
	}
	if msg, _ := errObj["message"].(string); !strings.Contains(msg, "attachment") {
		t.Fatalf("the refusal says %q, want it to name the attachments it cannot queue", msg)
	}
}

// A multimodal model keeps what the request carried, and says nothing about
// drops: the field is for the loss, not for the ordinary case.
func TestQueueHTTPKeepsImagesForAMultimodalModel(t *testing.T) {
	s := runningQueueStand(t, false)
	status, out := postQueue(t, s, `{"text":"inspect","inline_files":[{"name":"pixel.png","data_url":"`+queueFeatureImage+`"}]}`)
	msg, _ := out["message"].(map[string]interface{})
	if status != http.StatusCreated || msg["text"] != "inspect" {
		t.Fatalf("text with an image for a multimodal model: %d %v", status, out)
	}
	if parts, _ := msg["imageParts"].([]interface{}); len(parts) != 1 {
		t.Fatalf("imageParts = %v, want the one attachment kept", msg["imageParts"])
	}
	if _, named := out["images_dropped"]; named {
		t.Fatalf("a kept attachment was reported as dropped: %v", out)
	}
	rows, err := s.srv.mgr.QueuedTurnMessages(s.sessionID)
	if err != nil || len(rows) != 1 || len(rows[0].ImageParts) != 1 {
		t.Fatalf("queued rows = %+v, %v; want the text with its image", rows, err)
	}
}

// Only a file carried in the request is taken: a URL the server or a browser
// would have to fetch, or a data URI that is not a base64 one of some media
// type, is refused.
func TestQueueHTTPRefusesAnInlineFileThatIsNotAFileDataURL(t *testing.T) {
	s := runningQueueStand(t, false)
	for _, dataURL := range []string{
		"https://example.com/pixel.png",
		"data:image/png,not-base64",
		"DATA:image/png;base64,QQ==",
		"data:image/png;BASE64,QQ==",
		"data:image/png;base64,",
		"data:;base64,YQ==",
	} {
		status, out := postQueue(t, s, `{"text":"inspect","inline_files":[{"name":"x","data_url":"`+dataURL+`"}]}`)
		errObj, _ := out["error"].(map[string]interface{})
		if status != http.StatusBadRequest || errObj["code"] != "invalid_request" {
			t.Fatalf("data_url %q answered %d %v, want 400 invalid_request", dataURL, status, out)
		}
	}
	if rows, err := s.srv.mgr.QueuedTurnMessages(s.sessionID); err != nil || len(rows) != 0 {
		t.Fatalf("refused files were queued: %+v, %v", rows, err)
	}
}

// The composer's picker takes any file, not only pictures, and an ordinary
// prompt through POST /v1/responses forwards each one to the session's assets.
// The queue takes the same set: a PDF that sends must also queue.
func TestQueueHTTPKeepsANonImageAttachment(t *testing.T) {
	s := runningQueueStand(t, false)
	status, out := postQueue(t, s, `{"text":"inspect","inline_files":[{"name":"report.pdf","data_url":"data:application/pdf;base64,JVBERi0="}]}`)
	msg, _ := out["message"].(map[string]interface{})
	if status != http.StatusCreated || msg["text"] != "inspect" {
		t.Fatalf("text with a PDF for a multimodal model: %d %v", status, out)
	}
	rows, err := s.srv.mgr.QueuedTurnMessages(s.sessionID)
	if err != nil || len(rows) != 1 || len(rows[0].ImageParts) != 1 {
		t.Fatalf("queued rows = %+v, %v; want the text with its file", rows, err)
	}
}

// Settings commands at the start of the text apply at once and the rest is
// queued. Both happen on one request, so the 201 carries the notice of what
// the commands changed beside the queued message: a model switch applied this
// way must not be silent for the client that sent it.
func TestQueueHTTPAnswersAQueuedMessageWithTheSettingsNotice(t *testing.T) {
	s := runningQueueStand(t, false)
	status, out := postQueue(t, s, `{"text":"/model openai/gpt-4o\ninspect"}`)
	msg, _ := out["message"].(map[string]interface{})
	if status != http.StatusCreated || msg["text"] != "inspect" {
		t.Fatalf("commands with queued text: %d %v", status, out)
	}
	notice, _ := out["notice"].(string)
	if strings.TrimSpace(notice) == "" {
		t.Fatalf("the 201 dropped the notice of the commands it applied: %v", out)
	}
}

func TestQueueResponseUsesOneCurrentSnapshot(t *testing.T) {
	st := &session.State{ID: "sess_queue_snapshot"}
	st.OpenMessageQueue()
	msg, err := st.EnqueueMessage("withdraw before the response")
	if err != nil {
		t.Fatal(err)
	}
	if !st.CancelQueuedMessage(msg.ID) {
		t.Fatal("queued message was not removed")
	}

	w := httptest.NewRecorder()
	writeQueue(w, http.StatusCreated, st.GetID(), st, msg.Wire(), 0, "")
	var got struct {
		Messages []session.QueuedMessage `json:"messages"`
		Message  session.QueuedMessage   `json:"message"`
		Version  uint64                  `json:"version"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Messages) != 0 || got.Version != st.QueueVersion() {
		t.Fatalf("queue response mixed snapshots: %s; current version %d has no messages", w.Body.String(), st.QueueVersion())
	}
	if got.Message.ID != msg.ID {
		t.Fatalf("the enqueue receipt disappeared after the message was withdrawn: %s", w.Body.String())
	}
}

func TestQueueResponsesRemainConsistentDuringMutations(t *testing.T) {
	st := &session.State{ID: "sess_queue_concurrent"}
	var snapshots sync.Map
	st.SetQueueNotifier(func() {
		messages, version := st.QueueSnapshot()
		snapshots.Store(version, messages)
	})
	st.OpenMessageQueue()
	finished := make(chan struct{})
	var writerErr error
	go func() {
		defer close(finished)
		for i := 0; i < 1024; i++ {
			if _, err := st.EnqueueMessage("follow-up"); err != nil {
				writerErr = err
				return
			}
			st.ClearQueuedMessages()
		}
	}()
	t.Cleanup(func() { <-finished })

	type response struct {
		Messages []session.QueuedMessage `json:"messages"`
		Version  uint64                  `json:"version"`
	}
	responses := make([]response, 2048)
	for i := range responses {
		w := httptest.NewRecorder()
		writeQueue(w, http.StatusOK, st.GetID(), st, nil, 0, "")
		if err := json.Unmarshal(w.Body.Bytes(), &responses[i]); err != nil {
			t.Fatal(err)
		}
	}
	<-finished
	if writerErr != nil {
		t.Fatal(writerErr)
	}
	for _, got := range responses {
		want, ok := snapshots.Load(got.Version)
		if !ok || !slices.EqualFunc(got.Messages, want.([]session.QueuedMessage), func(a, b session.QueuedMessage) bool { return reflect.DeepEqual(a, b) }) {
			t.Fatalf("version %d: response messages %+v, recorded snapshot %+v", got.Version, got.Messages, want)
		}
	}
}

func TestQueueRefusesWholeMessageWhenFilesRequired(t *testing.T) {
	s := runningQueueStand(t, true)
	status, out := postQueue(t, s, `{"text":"inspect","require_inline_files":true,"inline_files":[{"name":"pixel.png","data_url":"`+queueFeatureImage+`"}]}`)
	rows, err := s.srv.mgr.QueuedTurnMessages(s.sessionID)
	if err != nil || status != http.StatusBadRequest || len(rows) != 0 {
		t.Fatalf("queue: %d %v rows=%d err=%v", status, out, len(rows), err)
	}
}

func TestRemoteTakeBackLargePicture(t *testing.T) {
	s := runningQueueStand(t, false)
	h, err := remote.NewHandler(remote.Options{BaseURL: s.ts.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	part := acp.ImagePartRef{Marker: 1, Name: "big.png", DataURL: "data:image/png;base64," + strings.Repeat("AAAA", (1<<20)+1)}
	msg, queued, _, err := h.EnqueueFollowUpWithLocale(t.Context(), s.sessionID, "inspect [image #1]", "console", session.QueueModeAfterTurn, []acp.ImagePartRef{part}, "en")
	if err != nil || !queued {
		t.Fatalf("queue: %v %v", queued, err)
	}
	rows, err := h.QueuedTurnMessages(s.sessionID)
	if err != nil || len(rows) != 1 || len(rows[0].ImageParts) != 1 || rows[0].ImageParts[0].EncodedBytes != len(part.DataURL) || rows[0].ImageParts[0].DataURL != "" {
		t.Fatalf("missing encoded length in queue listing: %v", err)
	}
	// A client with a smaller budget must leave the entire message in place.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, s.queueURL("/"+msg.ID)+"?max_response_bytes=4194304", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("small budget: HTTP %d", resp.StatusCode)
	}
	taken, left, err := h.TakeBackQueuedTurnMessage(s.sessionID, msg.ID)
	if err != nil || len(taken.ImageParts) != 1 || taken.ImageParts[0] != part || taken.Text != msg.Text || len(left) != 0 {
		t.Fatalf("take back: %v, got %d files, %d waiting", err, len(taken.ImageParts), len(left))
	}
}

func TestQueueTakeBackRejectsStaleSnapshot(t *testing.T) {
	s := runningQueueStand(t, false)
	mgr := s.srv.mgr
	msg, _, err := mgr.EnqueueTurnMessage(s.sessionID, "first")
	if err != nil {
		t.Fatal(err)
	}
	st := mgr.SessionByID(s.sessionID)
	_, version := st.QueueSnapshot()
	if _, _, err := mgr.EnqueueTurnMessage(s.sessionID, "second"); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.TakeBackQueuedTurnMessageAtVersion(s.sessionID, msg.ID, version); err == nil {
		t.Fatal("removed from a changed queue")
	}
	if rows := st.QueuedMessages(); len(rows) != 2 || rows[0].ID != msg.ID {
		t.Fatalf("queue changed: %+v", rows)
	}
}

func TestRemoteQueueAcknowledgesLargeText(t *testing.T) {
	s := runningQueueStand(t, false)
	h, err := remote.NewHandler(remote.Options{BaseURL: s.ts.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	part := acp.ImagePartRef{Name: "chart.png", DataURL: queueFeatureImage}
	text := strings.Repeat("a", 2<<20) + " [image #1]"
	msg, ok, _, err := h.EnqueueFollowUpWithLocale(t.Context(), s.sessionID, text, "console", session.QueueModeAfterTurn, []acp.ImagePartRef{part}, "en")
	if err != nil || !ok || msg.ID == "" || msg.Text != text {
		t.Fatalf("queue receipt: id=%q queued=%t err=%v", msg.ID, ok, err)
	}
}

func TestEmptyTakebackBudget(t *testing.T) {
	s := runningQueueStand(t, false)
	status, _ := postQueue(t, s, `{"text":"inspect","mode":"after_turn","inline_files":[{"name":"pixel.png","data_url":"`+queueFeatureImage+`"}]}`)
	rows, err := s.srv.mgr.QueuedTurnMessages(s.sessionID)
	if err != nil || status != http.StatusCreated || len(rows) != 1 {
		t.Fatalf("queue: %d %d %v", status, len(rows), err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, s.queueURL("/"+rows[0].ID)+"?max_response_bytes=", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	left, err := s.srv.mgr.QueuedTurnMessages(s.sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusBadRequest || len(left) != 1 {
		t.Fatalf("empty budget: HTTP %d, %d rows left, expected HTTP 400 and 1 row", res.StatusCode, len(left))
	}
}

func TestQueueHTTPRejectsInvalidMarkerBeforeEnqueue(t *testing.T) {
	s := runningQueueStand(t, false)
	for _, v := range []string{"-1", "0", "null", "1.5"} {
		status, _ := postQueue(t, s, `{"text":"inspect","inline_files":[{"data_url":"`+queueFeatureImage+`","marker":`+v+`}]}`)
		rows, err := s.srv.mgr.QueuedTurnMessages(s.sessionID)
		if err != nil || status != http.StatusBadRequest || len(rows) != 0 {
			t.Fatalf("marker %s: HTTP %d, rows=%d, err=%v", v, status, len(rows), err)
		}
	}
}

func TestRequiredFilesRefusedBeforeStartingStreamOrQueue(t *testing.T) {
	s := runningQueueStand(t, false)
	files := make([]acp.ImagePartRef, llm.MaxRequestPictures+1)
	for i := range files {
		files[i].DataURL = queueFeatureImage
	}
	client, err := remote.NewHandler(remote.Options{BaseURL: s.ts.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if _, _, _, err := client.EnqueueFollowUpWithMode(t.Context(), s.sessionID, "look", "console", session.QueueModeSteer, files); err == nil {
		t.Fatal("oversized batch queued")
	}
	s.release()
	<-s.turnDone
	_, err = client.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{
		SessionID: s.sessionID, Prompt: []acp.ContentBlock{{Type: "text", Text: "look"}}, ImageParts: files,
	}, &recordingClientSender{}, nil)
	if !remote.ImagesRefused(err) {
		t.Fatalf("expected a refusal before the stream so the console can restore its draft, got %v", err)
	}
}

func TestRejectedChangesMode(t *testing.T) {
	s := runningQueueStand(t, false)
	before := s.srv.mgr.SessionByID(s.sessionID).GetMode()
	var pics []string
	for i := 0; i <= llm.MaxRequestPictures; i++ {
		pics = append(pics, `{"name":"a.png","data_url":"`+queueFeatureImage+`"}`)
	}
	status, out := postQueue(t, s, `{"text":"/ask\ninspect","require_inline_files":true,"inline_files":[`+strings.Join(pics, ",")+`]}`)
	if status != 400 || out["error"].(map[string]any)["code"] != "picture_budget_exceeded" {
		t.Fatalf("fixture %d %v", status, out)
	}
	if after := s.srv.mgr.SessionByID(s.sessionID).GetMode(); before != after {
		t.Fatalf("rejected 21 pictures, mode switched from %s to %s", before, after)
	}
}

func TestQueueFullLeavesModeUnchanged(t *testing.T) {
	s := runningQueueStand(t, false)
	st := s.srv.mgr.SessionByID(s.sessionID)
	before := st.GetMode()
	for i := 0; i < session.MaxQueuedMessages; i++ {
		if _, err := st.EnqueueMessage("wait"); err != nil {
			t.Fatal(err)
		}
	}
	reserved := st.ReserveQueuedMessages()
	defer st.CommitQueuedMessages(len(reserved))
	if len(reserved) != session.MaxQueuedMessages || len(st.QueuedMessages()) != 0 {
		t.Fatal("expected only reserved slots")
	}
	status, out := postQueue(t, s, `{"text":"/ask\ninspect","require_inline_files":true,"inline_files":[{"name":"a.png","data_url":"`+queueFeatureImage+`"}]}`)
	if status != 409 || out["error"].(map[string]any)["code"] != "queue_full" {
		t.Fatalf("fixture %d %v", status, out)
	}
	if after := st.GetMode(); after != before {
		t.Fatalf("rejected 409 queue_full changed mode %q -> %q", before, after)
	}
}
