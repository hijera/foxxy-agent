package remote

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// The server pins a session on its first prompt, so a change asked for before
// that is held here and rides in as commands with that prompt. When another
// surface creates the session in the meantime and the snapshot that arrives
// already arms that change, the held copy is obsolete: SessionSettings must
// list the override once, and the first prompt must not ask for it again.
func TestSessionSettingsListsAnOverrideTheSnapshotCarriesOnce(t *testing.T) {
	mini := "remote/mini"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			// The session does not exist until its first prompt.
			http.Error(w, `{"error":{"message":"session not found"}}`, http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"object":"list","data":[
			{"id":"agent","owned_by":"foxxycode"},
			{"id":"remote/mini","owned_by":"remote"}]}`))
	}))
	defer srv.Close()

	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	h.SetServer(&collectSender{})
	if _, err := h.ApplySessionSettings(context.Background(), "sess_x", session.SettingsChange{
		Model: &mini, Turns: 2, Source: "remote",
	}); err != nil {
		t.Fatalf("ApplySessionSettings: %v", err)
	}

	// Held for a session the server has not created yet: listed once.
	snap, err := h.SessionSettings("sess_x")
	if err != nil {
		t.Fatal(err)
	}
	assertArmedOverrides(t, snap.Overrides, []acp.TurnOverride{
		{Setting: session.SettingModel, Value: mini, TurnsLeft: 2},
	})

	// Another surface creates the session; the snapshot that comes back
	// already carries the change, now one turn further along.
	h.mirrorSettings("sess_x", acp.SessionSettings{
		SessionID: "sess_x", Version: 3, Model: mini, Mode: "agent", PermissionMode: "ask",
		Overrides: []acp.TurnOverride{{Setting: session.SettingModel, Value: mini, TurnsLeft: 1}},
	})
	snap, err = h.SessionSettings("sess_x")
	if err != nil {
		t.Fatal(err)
	}
	assertArmedOverrides(t, snap.Overrides, []acp.TurnOverride{
		{Setting: session.SettingModel, Value: mini, TurnsLeft: 1},
	})

	// The held copy is gone, so the first prompt does not arm it a second
	// time (which would put its turns back to two).
	if pending := session.FormatSettingsCommands(h.takePendingSettings(h.session("sess_x")).pendingSettings); pending != "" {
		t.Fatalf("first prompt would still send %q", pending)
	}
}

// A setting the snapshot does not arm stays held and listed: that is the
// whole point of the pending copy, and nothing may swallow it.
func TestSessionSettingsKeepsAnOverrideTheSnapshotDoesNotCarry(t *testing.T) {
	mini, high := "remote/mini", "high"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			http.Error(w, `{"error":{"message":"session not found"}}`, http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"agent","owned_by":"foxxycode"}]}`))
	}))
	defer srv.Close()

	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	h.SetServer(&collectSender{})
	if _, err := h.ApplySessionSettings(context.Background(), "sess_x", session.SettingsChange{
		Model: &mini, Reasoning: &high, Turns: 2, Source: "remote",
	}); err != nil {
		t.Fatalf("ApplySessionSettings: %v", err)
	}

	// The snapshot arms only the model; the level of the same change is
	// still ours to send.
	h.mirrorSettings("sess_x", acp.SessionSettings{
		SessionID: "sess_x", Version: 4, Model: mini, PermissionMode: "ask",
		Overrides: []acp.TurnOverride{{Setting: session.SettingModel, Value: mini, TurnsLeft: 2}},
	})
	snap, err := h.SessionSettings("sess_x")
	if err != nil {
		t.Fatal(err)
	}
	assertArmedOverrides(t, snap.Overrides, []acp.TurnOverride{
		{Setting: session.SettingModel, Value: mini, TurnsLeft: 2},
		{Setting: session.SettingReasoning, Value: high, TurnsLeft: 2},
	})
	if pending := session.FormatSettingsCommands(h.takePendingSettings(h.session("sess_x")).pendingSettings); pending != "/reasoning high --count=2" {
		t.Fatalf("first prompt would send %q, want the reasoning command only", pending)
	}

	// An active-only override is the running turn's own value, not an armed
	// one: it covers nothing and both stay listed.
	h2, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	h2.SetServer(&collectSender{})
	if _, err := h2.ApplySessionSettings(context.Background(), "sess_y", session.SettingsChange{
		Model: &mini, Turns: 2, Source: "remote",
	}); err != nil {
		t.Fatalf("ApplySessionSettings: %v", err)
	}
	h2.mirrorSettings("sess_y", acp.SessionSettings{
		SessionID: "sess_y", Version: 2, Model: "remote/other", PermissionMode: "ask",
		Overrides: []acp.TurnOverride{{Setting: session.SettingModel, Value: "remote/other", Active: true}},
	})
	snap, err = h2.SessionSettings("sess_y")
	if err != nil {
		t.Fatal(err)
	}
	assertArmedOverrides(t, snap.Overrides, []acp.TurnOverride{
		{Setting: session.SettingModel, Value: "remote/other", Active: true},
		{Setting: session.SettingModel, Value: mini, TurnsLeft: 2},
	})
}

// assertArmedOverrides checks the setting, value and turns of each override
// in order, treating an entry as active when want says so.
func assertArmedOverrides(t *testing.T, got, want []acp.TurnOverride) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("overrides = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Setting != want[i].Setting || got[i].Value != want[i].Value ||
			got[i].TurnsLeft != want[i].TurnsLeft || got[i].Active != want[i].Active {
			t.Fatalf("overrides[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestPermissionLaunchFlagKeepsSessionOnlyScope(t *testing.T) {
	mode := "bypass"
	t.Run("existing remote session", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPatch {
				http.NotFound(w, r)
				return
			}
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["permissionMode"] != mode || body["sessionOnly"] != true {
				t.Errorf("PATCH body = %+v, want session-only bypass", body)
			}
			_, _ = w.Write([]byte(`{"settings":{"sessionId":"sess_x","version":1,"permissionMode":"bypass"}}`))
		}))
		defer srv.Close()
		h, err := NewHandler(Options{BaseURL: srv.URL})
		if err != nil {
			t.Fatal(err)
		}
		h.SetServer(&collectSender{})
		if _, err := h.ApplySessionSettings(context.Background(), "sess_x", session.SettingsChange{PermissionMode: &mode, SessionOnly: true}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("deferred remote session", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, `{"error":{"message":"session not found"}}`, http.StatusNotFound)
		}))
		defer srv.Close()
		h, err := NewHandler(Options{BaseURL: srv.URL})
		if err != nil {
			t.Fatal(err)
		}
		h.SetServer(&collectSender{})
		if _, err := h.ApplySessionSettings(context.Background(), "sess_x", session.SettingsChange{PermissionMode: &mode, SessionOnly: true}); err != nil {
			t.Fatal(err)
		}
		if got := session.FormatSettingsCommands(h.takePendingSettings(h.session("sess_x")).pendingSettings); got != "/permissions bypass --session" {
			t.Fatalf("first prompt settings = %q, want session-only scope", got)
		}
	})
}

func TestToolsetSnapshotSupersedesHeldChoiceAndCatalog(t *testing.T) {
	h, err := NewHandler(Options{BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	st := h.session("test")
	pick := "lean"
	h.serverToolsets = []string{pick}
	st.pendingSettings = []session.SettingsChange{{Toolset: &pick, Turns: 1}}
	h.mirrorSettings("test", acp.SessionSettings{Toolset: "default", ToolsetChoices: []string{pick, "default"}, Overrides: []acp.TurnOverride{{Setting: session.SettingToolset, Value: "wide", TurnsLeft: 1}}})
	if got := session.FormatSettingsCommands(h.takePendingSettings(st).pendingSettings); got != "" {
		t.Errorf("client would override the server: %q", got)
	}
	h.mirrorSettings("test", acp.SessionSettings{})
	snap, _ := h.SessionSettings("test")
	if len(snap.ToolsetChoices) > 0 {
		t.Errorf("stale choices: %v", snap.ToolsetChoices)
	}
}

func TestRemoteQueueReportsDroppedFilesDespiteRequiredDelivery(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/foxxycode/info" {
			_, _ = w.Write([]byte(`{"requireInlineFiles":true}`))
			return
		}
		var req struct {
			Require bool `json:"require_inline_files"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !req.Require {
			t.Errorf("client did not require the files: %v", err)
		}
		_, _ = w.Write([]byte(`{"message":{"id":"q1"},"images_dropped":1}`))
	}))
	defer s.Close()
	h, err := NewHandler(Options{BaseURL: s.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, ok, notice, err := h.EnqueueFollowUpWithLocale(t.Context(), "sess_x", "inspect", "console", session.QueueModeSteer, []acp.ImagePartRef{{Name: "x.png", DataURL: "data:image/png;base64,AAAA"}}, "")
	if err != nil || !ok || !strings.Contains(notice, "dropped 1") {
		t.Fatalf("queue: %t %q %v", ok, notice, err)
	}
}

func TestOldServerNeverReceivesUnprotectedFiles(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/foxxycode/info" || r.Method != http.MethodGet {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"object":"foxxycode.info"}`))
	}))
	defer s.Close()
	h, err := NewHandler(Options{BaseURL: s.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	files := []acp.ImagePartRef{{Name: "shot.png", DataURL: "data:image/png;base64,AAAA"}}
	_, err = h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{SessionID: "sess_x", Prompt: []acp.ContentBlock{{Type: "text", Text: "look"}}, ImageParts: files}, &collectSender{}, nil)
	if !ImagesRefused(err) {
		t.Fatalf("prompt: %v", err)
	}
	_, ok, _, err := h.EnqueueFollowUpWithMode(t.Context(), "sess_x", "inspect", "console", session.QueueModeSteer, files)
	if ok || !ImagesRefused(err) {
		t.Fatalf("queue: %t %v", ok, err)
	}
}

func TestRefusedPendingSettingsYieldToNewerChoices(t *testing.T) {
	h, err := NewHandler(Options{BaseURL: "http://example.invalid"})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	st := h.session("fresh")
	preset, model, reasoning := "lean", "vision", "low"
	st.pendingSettings = []session.SettingsChange{{Toolset: &preset, Model: &model}, {Reasoning: &reasoning, Turns: 1}}
	held := h.takePendingSettings(st)
	h.restorePendingSettings(st, held)
	// A refused request can create the session before rejecting its picture.
	// The next toolset selection now reaches the server through PATCH.
	replacement := "default"
	st.supersedePending(session.SettingsChange{Toolset: &replacement})
	if got := session.FormatSettingsCommands(h.takePendingSettings(st).pendingSettings); got != "/model vision\n/reasoning low --count=1" {
		t.Fatalf("unexpected commands on retry: %q", got)
	}
}

func TestInterruptedSSEReconcilesDefault(t *testing.T) {
	const sid = "sess_0123456789abcdef01234567"
	for _, outcome := range []string{"http502", "interruptedSSE", "settingsRejectedInSSE"} {
		t.Run(outcome, func(t *testing.T) {
			attempts := make(chan responsesRequest, 2)
			var failCheck atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == "PATCH" && r.URL.Path == "/foxxycode/sessions/"+sid:
					http.Error(w, `{"error":{"message":"session not found"}}`, 404)
				case r.URL.Path == "/foxxycode/info":
					_, _ = w.Write([]byte(`{"requireInlineFiles":true,"toolsets":["lean","review"]}`))
				case r.URL.Path == "/foxxycode/sessions/"+sid+"/messages":
					if failCheck.Load() {
						http.Error(w, "unavailable", http.StatusServiceUnavailable)
						return
					}
					// The server created the session but never installed the persistent
					// toolset. A later client did not change it, nor is any override armed.
					_, _ = w.Write([]byte(`{"settings":{"sessionId":"` + sid + `","mode":"agent","toolset":"default","version":1,"toolsetChoices":["lean","review","default"]}}`))
				case r.URL.Path == "/v1/responses":
					var req responsesRequest
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						t.Error(err)
					}
					attempts <- req
					if strings.Contains(req.Input, "first") {
						if outcome == "http502" {
							http.Error(w, "upstream disconnected", http.StatusBadGateway)
							return
						}
						w.Header().Set("Content-Type", "text/event-stream")
						if outcome == "interruptedSSE" {
							_, _ = w.Write([]byte(": keepalive\n\n"))
							return
						}
						_, _ = w.Write([]byte("event: error\ndata: {\"error\":{\"message\":\"/model needs a value\"}}\n\ndata: [DONE]\n\n"))
						return
					}
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = w.Write([]byte("data: [DONE]\n\n"))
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
			preset, once := "lean", "plan"
			for _, ch := range []session.SettingsChange{{Toolset: &preset, Source: "console"}, {Mode: &once, Turns: 1, Source: "console"}} {
				if _, err = h.ApplySessionSettings(t.Context(), sid, ch); err != nil {
					t.Fatal(err)
				}
			}
			prompt := func(text string) error {
				_, err := h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: text}}}, &collectSender{}, nil)
				return err
			}
			user := "first"
			if outcome == "settingsRejectedInSSE" {
				user = "/model\nfirst"
			}
			if err = prompt(user); err == nil {
				t.Fatal("expected first request to fail")
			}
			initial := <-attempts
			if !strings.Contains(initial.Input, "/toolset lean") || !strings.Contains(initial.Input, "/plan --count=1") {
				t.Fatalf("missing initial choices: %q", initial.Input)
			}
			failCheck.Store(true)
			_, err = h.HandleSessionPromptWithSender(t.Context(), acp.SessionPromptParams{
				SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: "inspect"}},
				ImageParts: []acp.ImagePartRef{{Name: "save.png", DataURL: "data:image/png;base64,QQ=="}},
			}, &collectSender{}, nil)
			if !ImagesRefused(err) || len(attempts) != 0 {
				t.Fatalf("failed preflight: %v, unexpected POSTs: %d", err, len(attempts))
			}
			failCheck.Store(false)
			if err = prompt("retry"); err != nil {
				t.Fatal(err)
			}
			retry := <-attempts
			if !strings.Contains(retry.Input, "/toolset lean") || strings.Contains(retry.Input, "/plan --count=1") {
				t.Fatalf("retry sent %q, expected the persistent toolset alone", retry.Input)
			}
		})
	}
}

func TestPendingCommandsFollowNewerServerChanges(t *testing.T) {
	for _, when := range []string{"before refusal", "after refusal"} {
		t.Run(when, func(t *testing.T) {
			h, err := NewHandler(Options{BaseURL: "http://example.invalid"})
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			st := h.session("fresh")
			preset, model, reasoning := "lean", "stub/text", "low"
			st.pendingSettings = []session.SettingsChange{{Toolset: &preset, Model: &model, Reasoning: &reasoning}}
			held := h.takePendingSettings(st)
			if when == "after refusal" {
				h.restorePendingSettings(st, held)
			}
			for _, e := range []string{
				`{"sessionId":"fresh","source":"web","settings":{"version":1,"model":"stub/text","toolset":"default"}}`,
				`{"sessionId":"fresh","source":"web","settings":{"version":2,"model":"stub/vision","toolset":"review"}}`,
				`{"sessionId":"fresh","source":"web","settings":{"version":1,"model":"stub/text","toolset":"lean","reasoning":"other"}}`,
			} {
				h.applySettingsEvent(e)
			}
			if when == "before refusal" {
				h.restorePendingSettings(st, held)
			}
			if got := session.FormatSettingsCommands(h.takePendingSettings(st).pendingSettings); got != "/reasoning low" {
				t.Fatalf("expected only the untouched setting on retry, got %q", got)
			}
		})
	}
}

func TestLateToolsetLookupPreservesNewerChoice(t *testing.T) {
	lookup, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/foxxycode/info" {
			http.NotFound(w, r)
			return
		}
		close(lookup)
		select {
		case <-release:
			_, _ = w.Write([]byte(`{"toolsets":["lean"]}`))
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	lean, later := "lean", "default"
	h.serverToolsets = []string{lean}
	done := make(chan error, 1)
	go func() {
		_, err := h.ApplySessionSettings(t.Context(), "sess_x", session.SettingsChange{Toolset: &lean})
		done <- err
	}()
	select {
	case <-lookup:
	case err := <-done:
		t.Fatalf("expected a pending toolset lookup, got %v", err)
	case <-t.Context().Done():
		t.Fatal("lookup timed out")
	}
	_, err = h.ApplySessionSettings(t.Context(), "sess_x", session.SettingsChange{Toolset: &later})
	close(release)
	if first := <-done; first != nil || err != nil {
		t.Fatalf("requests: %v, %v", first, err)
	}
	if snap, err := h.SessionSettings("sess_x"); err != nil || snap.Toolset != later {
		t.Fatalf("late lookup reset the toolset: %+v, %v", snap, err)
	}
	if got := session.FormatSettingsCommands(h.takePendingSettings(h.session("sess_x")).pendingSettings); got != "/toolset default" {
		t.Fatalf("next prompt would send %q", got)
	}
}

func TestOldPatchPreservesNewerToolset(t *testing.T) {
	first, created := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			http.NotFound(w, r)
			return
		}
		select {
		case <-first:
			http.NotFound(w, r)
		default:
			close(first)
			select {
			case <-created:
				_, _ = w.Write([]byte(`{"settings":{"toolset":"lean","version":1}}`))
			case <-r.Context().Done():
			}
		}
	}))
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.serverToolsets = []string{"lean"}
	call := func(v string) error {
		_, err := h.HandleSessionSetConfigOption(t.Context(), acp.SessionSetConfigOptionParams{SessionID: "sess_x", ConfigID: "toolset", Value: v})
		return err
	}
	done := make(chan error, 1)
	go func() { done <- call("lean") }()
	select {
	case <-first:
	case err := <-done:
		t.Fatalf("no first request: %v", err)
	case <-time.After(5 * time.Second):
		close(created)
		t.Fatal("no PATCH")
	}
	last := call("default")
	close(created)
	if prev := <-done; prev != nil || last != nil {
		t.Fatalf("requests %v %v", prev, last)
	}
	if got := session.FormatSettingsCommands(h.takePendingSettings(h.session("sess_x")).pendingSettings); got != "/toolset default" {
		t.Fatalf("newer /toolset default lost before next prompt, held %q", got)
	}
}

func TestLateSelectorReplyPreservesNewerChoice(t *testing.T) {
	for _, field := range []string{"model", "reasoning"} {
		t.Run(field, func(t *testing.T) {
			start, release := make(chan struct{}), make(chan struct{})
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "PATCH" {
					select {
					case <-start:
					default:
						close(start)
						<-release
					}
				}
				http.NotFound(w, r)
			}))
			defer ts.Close()
			h, err := NewHandler(Options{BaseURL: ts.URL})
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			h.models = []remoteModel{{ID: "first", ReasoningLevels: []string{"first", "second"}}, {ID: "second"}}
			h.defModel = "first"
			call := func(v string) error {
				_, err := h.HandleSessionSetConfigOption(t.Context(), acp.SessionSetConfigOptionParams{SessionID: "sess_new", ConfigID: field, Value: v})
				return err
			}
			done := make(chan error, 1)
			go func() { done <- call("first") }()
			select {
			case <-start:
			case err := <-done:
				t.Fatal(err)
			case <-time.After(4 * time.Second):
				close(release)
				t.Fatal("no PATCH")
			}
			last := call("second")
			close(release)
			if err := <-done; err != nil || last != nil {
				t.Fatal(err, last)
			}
			p := h.takePendingSettings(h.session("sess_new"))
			got := p.pendingModel
			if field == "reasoning" {
				got = p.pendingReasoning
			}
			if got != "second" {
				t.Fatalf("first prompt will use %s=%s, expected second", field, got)
			}
		})
	}
}

func TestFirstSnapshotKeepsRefusedDefaultsVisible(t *testing.T) {
	h, err := NewHandler(Options{BaseURL: "http://example.invalid"})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	st := h.session("fresh")
	preset := "lean"
	st.pendingSettings = []session.SettingsChange{{Toolset: &preset}}
	held := h.takePendingSettings(st)
	h.restorePendingSettings(st, held)
	for i, choice := range []string{"default", "narrow"} {
		h.mirrorSettings("fresh", acp.SessionSettings{Version: uint64(i + 1), Toolset: choice, ToolsetChoices: []string{"default", "lean", "narrow"}})
		snap, err := h.SessionSettings("fresh")
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"lean", "narrow"}[i]
		if snap.Toolset != want {
			t.Fatalf("snapshot %d showed %q, want %q", i+1, snap.Toolset, want)
		}
	}
	if got := session.FormatSettingsCommands(h.takePendingSettings(st).pendingSettings); got != "" {
		t.Fatalf("retry would override newer selection: %q", got)
	}
}

func TestConfirmedPatchesFollowServerVersion(t *testing.T) {
	for _, field := range []string{"toolset", "model", "reasoning"} {
		t.Run(field, func(t *testing.T) { testConfirmedPatchOrder(t, field) })
	}
}

func testConfirmedPatchOrder(t *testing.T, field string) {
	first, resume := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PATCH" {
			http.NotFound(w, r)
			return
		}
		select {
		case <-first:
			_, _ = io.WriteString(w, `{"settings":{"toolset":"narrow","model":"narrow","reasoning":"low","version":1}}`)
		default:
			close(first)
			select {
			case <-resume:
				_, _ = io.WriteString(w, `{"settings":{"toolset":"lean","model":"lean","reasoning":"high","version":2}}`)
			case <-r.Context().Done():
			}
		}
	}))
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.models = []remoteModel{{ID: "lean", ReasoningLevels: []string{"low", "high"}}, {ID: "narrow"}}
	h.defModel = "lean"
	want, other := "lean", "narrow"
	if field == "reasoning" {
		want, other = "high", "low"
	}
	write := func(v string) error {
		if field != "toolset" {
			_, err := h.HandleSessionSetConfigOption(t.Context(), acp.SessionSetConfigOptionParams{SessionID: "sess_x", ConfigID: field, Value: v})
			return err
		}
		_, err := h.ApplySessionSettings(t.Context(), "sess_x", session.SettingsChange{Toolset: &v})
		return err
	}
	done := make(chan error, 1)
	go func() { done <- write(want) }()
	select {
	case <-first:
	case <-time.After(5 * time.Second):
		close(resume)
		t.Fatal("no PATCH")
	}
	last := write(other)
	close(resume)
	if prev := <-done; prev != nil || last != nil {
		t.Fatalf("requests %v %v", prev, last)
	}
	snap, err := h.SessionSettings("sess_x")
	if err != nil {
		t.Fatal(err)
	}
	if snap.Version != 2 || snap.Toolset != "lean" || snap.Model != "lean" || snap.Reasoning != "high" {
		t.Errorf("expected full server snapshot v2, got %+v", snap)
	}
}

func TestEmptyPatchPreservesUnrelatedSettings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer srv.Close()
	h, err := NewHandler(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	const sid = "sess_x"
	h.mirrorSettings(sid, acp.SessionSettings{Version: 8, Model: "vision", Reasoning: "high", Toolset: "dev", PermissionMode: "ask", ToolsetChoices: []string{"dev", "default"},
		Overrides: []acp.TurnOverride{{Setting: session.SettingReasoning, Value: "low", TurnsLeft: 2}}})
	mode := "plan"
	for _, turns := range []int{1, 0} {
		snap, err := h.ApplySessionSettings(t.Context(), sid, session.SettingsChange{Mode: &mode, Turns: turns})
		if err != nil {
			t.Fatal(err)
		}
		after, _ := h.SessionSettings(sid)
		for _, got := range []acp.SessionSettings{snap, after} {
			if got.Version != 8 || got.Toolset != "dev" || len(got.ToolsetChoices) != 2 || got.Reasoning != "high" || got.PermissionMode != "ask" ||
				len(got.Overrides) != 1+turns || got.Overrides[0].Value != "low" || (turns == 0 && got.Mode != mode) ||
				(turns == 1 && (got.Mode == mode || got.Overrides[1].Value != mode)) {
				t.Fatalf("204 for turns=%d: %+v", turns, got)
			}
		}
		if len(h.takePendingSettings(h.session(sid)).pendingSettings) != 0 {
			t.Fatal("confirmed PATCH would be replayed")
		}
	}
}

func TestEmptySelectorPatchDisarmsPreviousModel(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer ts.Close()
	h, err := NewHandler(Options{BaseURL: ts.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.models = []remoteModel{{ID: "vision", Multimodal: true}, {ID: "text"}}
	sid := "sess_x"
	h.mirrorSettings(sid, acp.SessionSettings{Version: 8, Model: "text", Overrides: []acp.TurnOverride{{Setting: session.SettingModel, Value: "text", TurnsLeft: 1}}})
	_, err = h.HandleSessionSetConfigOption(t.Context(), acp.SessionSetConfigOptionParams{SessionID: sid, ConfigID: "model", Value: "vision"})
	if err != nil {
		t.Fatal(err)
	}
	snap, _ := h.SessionSettings(sid)
	if got := session.PromptModelID(snap.Model, snap.Overrides, ""); got != "vision" {
		t.Fatalf("selected=%q, next=%q stale=%+v", snap.Model, got, snap.Overrides)
	}
}

func TestRetrySettingsAfterVersionReset(t *testing.T) {
	for _, concurrent := range []bool{false, true} {
		var h *Handler
		const sid = "sess_retry"
		var reads atomic.Uint64
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if concurrent {
				h.mirrorSettings(sid, acp.SessionSettings{Version: 101, Mode: "plan"})
			}
			n := reads.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"settingsRevision": n + 2,
				"settings":         acp.SessionSettings{Version: n + 3, Mode: "ask", PermissionMode: "ask", WrittenDefaults: []string{"permission_mode"}},
			})
		}))
		var err error
		h, err = NewHandler(Options{BaseURL: srv.URL})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(srv.Close)
		t.Cleanup(func() { h.Close() })
		st := h.session(sid)
		bypass := "bypass"
		st.pendingSettings = []session.SettingsChange{{PermissionMode: &bypass}}
		h.mirrorSettings(sid, acp.SessionSettings{Version: 100, Mode: "agent"})
		probe, err := h.probeSettings(t.Context(), sid)
		snap, _ := h.SessionSettings(sid)
		if concurrent {
			if err == nil || probe.Revision != nil || snap.Version != 101 || snap.Mode != "plan" {
				t.Fatalf("overtaken read: %+v, %v, settings=%+v", probe, err, snap)
			}
		} else if err != nil || probe.Revision == nil || *probe.Revision != 4 || snap.Version != 5 || snap.Mode != "ask" || snap.PermissionMode != "ask" {
			t.Fatalf("fresh read after restart: %+v, %v, settings=%+v", probe, err, snap)
		}
	}
}
