package remote

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
)

// A console attached over --remote is one client of a shared session: what
// someone queued in a browser reaches it as a message_queue frame on the
// server's event stream, and becomes the same session update a local manager
// would have published.
func TestEventsStreamDeliversTheMessageQueue(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/foxxycode/events" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "event: ready\ndata: {}\n\n")
		_, _ = fmt.Fprint(w, `event: message_queue`+"\n"+
			`data: {"object":"foxxycode.message_queue","sessionId":"sess_shared",`+
			`"messages":[{"id":"q_1","text":"check the Windows path too"}],"version":7}`+"\n\n")
		if fl != nil {
			fl.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	sender := &collectSender{}
	h.SetServer(sender)
	// Started explicitly, and stopped by Close: the subscription holds a
	// request open, so nothing may start one without owning its end.
	h.StartEvents()
	defer h.Close()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		sender.mu.Lock()
		updates := append([]interface{}(nil), sender.updates...)
		sender.mu.Unlock()
		for _, u := range updates {
			q, ok := u.(acp.MessageQueueUpdate)
			if !ok {
				continue
			}
			if q.SessionID != "sess_shared" {
				t.Fatalf("queue update for %q, want sess_shared", q.SessionID)
			}
			if q.Version != 7 {
				t.Fatalf("queue version = %d, want 7", q.Version)
			}
			if len(q.Messages) != 1 || q.Messages[0].Text != "check the Windows path too" {
				t.Fatalf("queue update carries %+v", q.Messages)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the events subscription never delivered the message queue")
}

// Close ends the subscription: a console that quits must not leave a request
// open against the server it was attached to.
func TestCloseStopsTheEventsSubscription(t *testing.T) {
	connects := make(chan struct{}, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connects <- struct{}{}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		<-r.Context().Done()
	}))
	defer srv.Close()

	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	h.SetServer(&collectSender{})
	h.StartEvents()
	select {
	case <-connects:
	case <-time.After(5 * time.Second):
		t.Fatal("the events subscription never connected")
	}

	done := make(chan struct{})
	go func() {
		h.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not stop the events subscription")
	}
}

// Nothing starts the subscription on its own: a caller that only registers a
// sender (an embedder, a test) must not be left with an open request it never
// asked for and would never close.
func TestSetServerDoesNotStartTheEventsSubscription(t *testing.T) {
	connects := make(chan struct{}, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connects <- struct{}{}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	h.SetServer(&collectSender{})
	select {
	case <-connects:
		t.Fatal("SetServer opened an events subscription by itself")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestEventsRefreshModelCapabilities(t *testing.T) {
	var enabled atomic.Bool
	reload := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			_, _ = fmt.Fprintf(w, `{"data":[{"id":"test","multimodal":%t}]}`, enabled.Load())
		case "/foxxycode/info":
			_, _ = fmt.Fprint(w, "{}")
		case "/foxxycode/events":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, "event: ready\ndata: {}\n\n")
			w.(http.Flusher).Flush()
			select {
			case <-reload:
			case <-r.Context().Done():
				return
			}
			_, _ = fmt.Fprint(w, "event: config_reloaded\ndata: {}\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.StartEvents()
	wait := func(want bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			if got, known := h.ModelMultimodal("test"); known && got == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("catalog did not refresh to multimodal=%t", want)
	}
	wait(false)
	enabled.Store(true)
	close(reload)
	wait(true)
}

func TestCreatedQueueMessageSurvivesTruncatedReceipt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprint(w, `{"message":`)
	}))
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	_, queued, notice, err := h.EnqueueFollowUp(t.Context(), "sess_test", "keep once", "console")
	if err != nil || !queued || notice == "" {
		t.Fatalf("queued=%t notice=%q err=%v", queued, notice, err)
	}
}

// The initial ready frame can invalidate the catalog while session/new
// is fetching it. The event worker might not have run by the time the
// first reply arrives. The caller still needs a populated model selector.
func TestNewSessionWaitsForCurrentCatalog(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			_, _ = fmt.Fprint(w, "{}")
			return
		}
		model := "remote/current"
		if calls.Add(1) == 1 {
			close(started)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			model = "remote/previous"
		}
		_, _ = fmt.Fprintf(w, `{"data":[{"id":%q,"default":true}]}`, model)
	}))
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	go func() {
		select {
		case <-started:
			h.invalidateCatalog()
			close(release)
		case <-t.Context().Done():
		}
	}()
	res, err := h.HandleSessionNew(t.Context(), acp.SessionNewParams{})
	if err != nil {
		t.Fatal(err)
	}
	for _, opt := range res.ConfigOptions {
		if opt.ID == "model" && opt.CurrentValue == "remote/current" {
			return
		}
	}
	t.Fatalf("new session did not receive the current model: %+v", res.ConfigOptions)
}

func TestMissedSettingsOnReconnect(t *testing.T) {
	// A server restart changed the session and reset the version counter.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/foxxycode/events":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, "event: ready\ndata: {}\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "/v1/models":
			_, _ = fmt.Fprint(w, `{"data":[{"id":"text","multimodal":false},{"id":"vision","multimodal":true,"default":true}]}`)
		case "/foxxycode/info":
			_, _ = fmt.Fprint(w, `{"toolsets":["new"]}`)
		case "/foxxycode/sessions/sess_x/activity":
			_, _ = fmt.Fprint(w, `{"sessionId":"sess_x","turnActive":false}`)
		case "/foxxycode/sessions/sess_x/queue":
			_, _ = fmt.Fprint(w, `{"sessionId":"sess_x","version":8,"messages":[]}`)
		case "/foxxycode/sessions/sess_x/messages":
			_, _ = fmt.Fprint(w, `{"settings":{"sessionId":"sess_x","version":2,"model":"vision","toolset":"new","toolsetChoices":["new","default"]}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.mirrorSettings("sess_x", acp.SessionSettings{SessionID: "sess_x", Version: 91, Model: "text", Toolset: "old", ToolsetChoices: []string{"old", "default"}})
	h.StartEvents()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		snap, _ := h.SessionSettings("sess_x")
		if snap.Model == "vision" && snap.Toolset == "new" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	snap, _ := h.SessionSettings("sess_x")
	if yes, known := h.ModelMultimodal("vision"); !yes || !known {
		t.Fatal("did not reload catalog")
	}
	t.Fatalf("after ready catalog contains vision, server uses vision/new, but client has %q/%q v%d", snap.Model, snap.Toolset, snap.Version)
}

// Drive the reconnect read synchronously to control the order of its
// response and live events in tests.
func (h *Handler) refreshSessionSettings(id string) {
	if refresh := h.prepareSettingsRefresh(id); refresh != nil {
		refresh()
	}
}

func TestReconnectSettingsDoNotOverwriteLiveChoice(t *testing.T) {
	t.Run("same process", func(t *testing.T) { checkSettingsRefresh(t, 11) })
	t.Run("restart", func(t *testing.T) { checkSettingsRefresh(t, 2) })
}

func checkSettingsRefresh(t *testing.T, version uint64) {
	started, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/foxxycode/sessions/sess_x/messages" || r.URL.Query().Get("limit") != "1" {
			http.NotFound(w, r)
			return
		}
		close(started)
		select {
		case <-release:
			_, _ = fmt.Fprint(w, `{"settings":{"sessionId":"sess_x","version":1,"model":"stale","toolset":"stale"}}`)
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.mirrorSettings("sess_x", acp.SessionSettings{SessionID: "sess_x", Version: 10, Model: "old"})
	done := make(chan struct{})
	go func() { defer close(done); h.refreshSessionSettings("sess_x") }()
	select {
	case <-started:
	case <-done:
		t.Fatal("no settings request")
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for settings")
	}
	h.applySettingsEvent(fmt.Sprintf(`{"sessionId":"sess_x","settings":{"sessionId":"sess_x","version":%d,"model":"new","toolset":"lean"}}`, version))
	close(release)
	<-done
	if got, err := h.SessionSettings("sess_x"); err != nil || got.Version != version || got.Model != "new" || got.Toolset != "lean" {
		t.Fatalf("late reconnect replaced live settings: %+v %v", got, err)
	}
}

func TestFailedInfoDoesNotMixCatalogs(t *testing.T) {
	var online atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_, _ = fmt.Fprint(w, `{"data":[{"id":"newmodel","default":true,"toolset":"newset"}]}`)
			return
		}
		if online.Load() {
			_, _ = fmt.Fprint(w, `{"toolsets":["newset"]}`)
			return
		}
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.serverToolsets = []string{"removed"}
	h.invalidateCatalog()
	if err = h.refreshModels(t.Context()); err != nil {
		t.Fatal(err)
	}
	snap, _ := h.SessionSettings("fresh")
	if snap.Model != "newmodel" || len(snap.ToolsetChoices) != 0 {
		t.Fatalf("mixed catalog: %+v", snap)
	}
	online.Store(true)
	if err = h.ensureModels(t.Context()); err != nil {
		t.Fatal(err)
	}
	snap, _ = h.SessionSettings("fresh")
	if snap.Toolset != "newset" || len(snap.ToolsetChoices) == 0 || snap.ToolsetChoices[0] != "newset" {
		t.Fatalf("catalog not refreshed: %+v", snap)
	}
}
