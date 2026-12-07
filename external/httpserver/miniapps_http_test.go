//go:build http && miniapps

package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hijera/foxxycode-agent/external/miniapps"
	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func newMiniAppsHTTPTestServer(t *testing.T) (*httptest.Server, *Server) {
	t.Helper()
	cfg := &config.Config{
		Paths:     config.Paths{Home: t.TempDir(), CWD: t.TempDir()},
		Providers: []config.ProviderConfig{{Name: "fake", Type: "openai", APIKey: "test"}},
		Models:    []config.ModelEntry{{Model: "fake/model"}},
		Agent:     config.Agent{Model: "fake/model"},
	}
	mgr := session.NewManager(cfg, noopSender{}, func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return "", nil
	}, slog.Default(), cfg.Paths.CWD, &session.FileStore{Root: t.TempDir()})
	srv := New(cfg, mgr, slog.Default(), cfg.Paths.CWD)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { ts.Close(); srv.Drain() })
	return ts, srv
}

func miniAppsTestDocument() map[string]any {
	return map[string]any{
		"schema_version": "1.0.0", "kind": "foxxycode.miniapp", "id": "greeting-app",
		"metadata":    map[string]any{"name": "Greeting", "goal": "Write greeting"},
		"workflow":    []any{map[string]any{"id": "step-write", "kind": "tool", "title": "Write", "tool": "write", "arguments": map[string]any{"path": "greeting.txt", "content": "hello"}}},
		"permissions": map[string]any{"tools": []string{"write"}},
		"success":     map[string]any{"mode": "all", "checks": []any{map[string]any{"kind": "step", "step": "step-write", "status": "succeeded"}}},
		"runtime":     map[string]any{"log_scope": "global", "operator_event_level": "status", "diagnostic_tool_events": "sanitized"},
	}
}

type httpMiniAppAssistantTestProvider struct {
	content string
}

func (p *httpMiniAppAssistantTestProvider) Complete(context.Context, []llm.Message, []llm.ToolDefinition) (*llm.Response, error) {
	return &llm.Response{Content: p.content}, nil
}

func (*httpMiniAppAssistantTestProvider) Stream(context.Context, []llm.Message, []llm.ToolDefinition, func(llm.StreamChunk)) (*llm.Response, error) {
	return nil, nil
}

// A supplied draft without a revision used to skip the staleness check and
// silently adopt the stored one, so the assistant could reason about an editor
// snapshot that no longer matched what was saved.
func TestMiniAppsAssistantRequiresARevisionWithASuppliedDraft(t *testing.T) {
	ts, srv := newMiniAppsHTTPTestServer(t)
	body, _ := json.Marshal(miniAppsTestDocument())
	created, err := http.Post(ts.URL+"/foxxycode/miniapps", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	if err := created.Body.Close(); err != nil {
		t.Fatal(err)
	}
	// Stubbed so a regression fails on the status code instead of quietly
	// reaching the real provider endpoint.
	provider := &httpMiniAppAssistantTestProvider{content: `{"reply":"ok"}`}
	srv.miniAppsHTTPState().modelBackend.SetProviderFactory(func(llm.ProviderInput) (llm.Provider, error) { return provider, nil })

	draft := miniAppsTestDocument()
	delete(draft, "revision")
	requestBody, _ := json.Marshal(map[string]any{"message": "Добавь поле", "draft": draft})
	request, _ := http.NewRequest(http.MethodPost, ts.URL+"/foxxycode/miniapps/greeting-app/assistant", strings.NewReader(string(requestBody)))
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusBadRequest {
		data, _ := io.ReadAll(response.Body)
		t.Fatalf("assistant status %d: %s", response.StatusCode, data)
	}
	data, _ := io.ReadAll(response.Body)
	if !strings.Contains(string(data), "revision_required") {
		t.Fatalf("error body = %s", data)
	}
}

func TestMiniAppsAssistantProposesWithoutSaving(t *testing.T) {
	ts, srv := newMiniAppsHTTPTestServer(t)
	body, _ := json.Marshal(miniAppsTestDocument())
	created, err := http.Post(ts.URL+"/foxxycode/miniapps", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	if err := created.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create status %d", created.StatusCode)
	}

	draftResponse, err := http.Get(ts.URL + "/foxxycode/miniapps/greeting-app/draft")
	if err != nil {
		t.Fatal(err)
	}
	var draft miniapps.MiniApp
	if err := json.NewDecoder(draftResponse.Body).Decode(&draft); err != nil {
		if closeErr := draftResponse.Body.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		t.Fatal(err)
	}
	if err := draftResponse.Body.Close(); err != nil {
		t.Fatal(err)
	}
	proposed := draft
	proposed.Inputs = append(proposed.Inputs, miniapps.Input{ID: "project", Type: "string", Title: "Project", Required: true, UI: miniapps.InputUI{Control: "text"}})
	proposedJSON, _ := json.Marshal(proposed)
	provider := &httpMiniAppAssistantTestProvider{content: `{"reply":"Добавил поле проекта.","changes":["Добавлено поле project"],"draft":` + string(proposedJSON) + `}`}
	srv.miniAppsHTTPState().modelBackend.SetProviderFactory(func(llm.ProviderInput) (llm.Provider, error) { return provider, nil })

	requestBody, _ := json.Marshal(map[string]any{
		"message": "Добавь обязательное поле проекта",
		"history": []miniapps.DraftAssistantMessage{{Role: "user", Content: "Сделай форму удобнее"}},
		"draft":   draft,
	})
	request, _ := http.NewRequest(http.MethodPost, ts.URL+"/foxxycode/miniapps/greeting-app/assistant", strings.NewReader(string(requestBody)))
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(response.Body)
		t.Fatalf("assistant status %d: %s", response.StatusCode, data)
	}
	var result miniapps.DraftAssistantResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Reply == "" || len(result.Draft.Inputs) != len(draft.Inputs)+1 {
		t.Fatalf("assistant result = %+v", result)
	}

	unchangedResponse, err := http.Get(ts.URL + "/foxxycode/miniapps/greeting-app/draft")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unchangedResponse.Body.Close() }()
	var unchanged miniapps.MiniApp
	if err := json.NewDecoder(unchangedResponse.Body).Decode(&unchanged); err != nil {
		t.Fatal(err)
	}
	if len(unchanged.Inputs) != len(draft.Inputs) {
		t.Fatalf("assistant saved its proposal: before=%d after=%d", len(draft.Inputs), len(unchanged.Inputs))
	}
}

func TestMiniAppsCapabilityAndCatalogDraftRevision(t *testing.T) {
	ts, _ := newMiniAppsHTTPTestServer(t)
	capability, err := http.Get(ts.URL + "/foxxycode/capabilities")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = capability.Body.Close() }()
	if capability.StatusCode != http.StatusOK {
		t.Fatalf("capability status %d", capability.StatusCode)
	}
	var capabilityBody struct {
		Capabilities map[string]bool `json:"capabilities"`
	}
	if err := json.NewDecoder(capability.Body).Decode(&capabilityBody); err != nil {
		t.Fatal(err)
	}
	if !capabilityBody.Capabilities["miniapps"] {
		t.Fatal("miniapps capability was not advertised")
	}
	body, _ := json.Marshal(miniAppsTestDocument())
	response, err := http.Post(ts.URL+"/foxxycode/miniapps", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusCreated {
		data, _ := io.ReadAll(response.Body)
		t.Fatalf("create status %d: %s", response.StatusCode, data)
	}
	var app struct {
		Revision string `json:"revision"`
		ID       string `json:"id"`
	}
	if err := json.NewDecoder(response.Body).Decode(&app); err != nil {
		t.Fatal(err)
	}
	if app.ID != "greeting-app" || app.Revision == "" {
		t.Fatalf("created app = %+v", app)
	}
	getDraft, err := http.Get(ts.URL + "/foxxycode/miniapps/greeting-app/draft")
	if err != nil {
		t.Fatal(err)
	}
	var update map[string]any
	if err := json.NewDecoder(getDraft.Body).Decode(&update); err != nil {
		t.Fatal(err)
	}
	_ = getDraft.Body.Close()
	update["revision"] = app.Revision
	update["metadata"] = map[string]any{"name": "Greeting v2", "goal": "Write greeting"}
	updateBody, _ := json.Marshal(update)
	request, _ := http.NewRequest(http.MethodPut, ts.URL+"/foxxycode/miniapps/greeting-app/draft", strings.NewReader(string(updateBody)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", app.Revision)
	updated, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = updated.Body.Close()
	if updated.StatusCode != http.StatusOK {
		t.Fatalf("update status %d", updated.StatusCode)
	}
	stale, _ := http.NewRequest(http.MethodPut, ts.URL+"/foxxycode/miniapps/greeting-app/draft", strings.NewReader(string(updateBody)))
	stale.Header.Set("Content-Type", "application/json")
	stale.Header.Set("If-Match", app.Revision)
	conflict, err := http.DefaultClient.Do(stale)
	if err != nil {
		t.Fatal(err)
	}
	_ = conflict.Body.Close()
	if conflict.StatusCode != http.StatusConflict {
		t.Fatalf("stale update status %d, want 409", conflict.StatusCode)
	}
}

func TestMiniAppsAuthoringSourceOmitsFixtureBytes(t *testing.T) {
	ts, srv := newMiniAppsHTTPTestServer(t)
	var app miniapps.MiniApp
	raw, _ := json.Marshal(miniAppsTestDocument())
	if err := json.Unmarshal(raw, &app); err != nil {
		t.Fatal(err)
	}
	if err := srv.miniAppsHTTPState().store.CreateDraft(app, &miniapps.SourceEvidence{FixtureFiles: map[string][]byte{"secret.txt": []byte("secret fixture")}}); err != nil {
		t.Fatal(err)
	}
	response, err := http.Get(ts.URL + "/foxxycode/miniapps/greeting-app/authoring/source")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("source status=%d body=%s", response.StatusCode, body)
	}
	if strings.Contains(string(body), "c2VjcmV0") || strings.Contains(string(body), "secret fixture") {
		t.Fatalf("fixture bytes leaked in source response: %s", body)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	manifest, _ := decoded["fixture_files"].([]any)
	if len(manifest) != 1 {
		t.Fatalf("fixture manifest=%#v", decoded["fixture_files"])
	}
}

func TestMiniAppsRunEndpointsAcceptAsyncJobIDImmediately(t *testing.T) {
	ts, srv := newMiniAppsHTTPTestServer(t)
	state := srv.miniAppsHTTPState()
	app := miniapps.MiniApp{
		SchemaVersion: miniapps.SchemaVersion, Kind: miniapps.KindMiniApp, ID: "async-run-app", State: miniapps.StateDraft,
		Metadata:    miniapps.Metadata{Name: "Async", Goal: "Run async"},
		Permissions: miniapps.Permissions{Tools: []string{"write"}},
		Workflow:    []miniapps.Step{{ID: "write", Kind: "tool", Title: "Write", Tool: "write", Arguments: map[string]any{"path": "x.txt", "content": "x"}}},
		Success:     miniapps.SuccessSpec{Mode: "all", Checks: []miniapps.SuccessCheck{{Kind: "step", Step: "write", Status: string(miniapps.TraceActionSucceeded)}}},
		Runtime:     miniapps.RuntimePolicy{LogScope: "global", OperatorEventLevel: "status", DiagnosticToolEvents: "sanitized"},
	}
	if err := state.store.CreateDraft(app, &miniapps.SourceEvidence{AcceptedResult: "ignored"}); err != nil {
		t.Fatal(err)
	}
	body := strings.NewReader(`{"inputs":{}}`)
	response, err := http.Post(ts.URL+"/foxxycode/miniapps/async-run-app/test-runs", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusAccepted {
		data, _ := io.ReadAll(response.Body)
		t.Fatalf("start run status %d: %s", response.StatusCode, data)
	}
	var job struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(response.Body).Decode(&job); err != nil {
		t.Fatal(err)
	}
	if job.ID == "" {
		t.Fatal("start run did not return async job id")
	}
	status, err := http.Get(ts.URL + "/foxxycode/miniapp-runs/" + job.ID)
	if err != nil {
		t.Fatal(err)
	}
	_ = status.Body.Close()
	if status.StatusCode != http.StatusOK {
		t.Fatalf("GET by async job id status %d", status.StatusCode)
	}
	events, err := http.Get(ts.URL + "/foxxycode/miniapp-runs/" + job.ID + "/events")
	if err != nil {
		t.Fatal(err)
	}
	eventBody, _ := io.ReadAll(events.Body)
	_ = events.Body.Close()
	if events.StatusCode != http.StatusOK || !strings.Contains(string(eventBody), "data: [DONE]") {
		t.Fatalf("run events status=%d body=%s", events.StatusCode, eventBody)
	}
	if !strings.Contains(string(eventBody), "id: 1\n") {
		t.Fatalf("run events omitted SSE id: %s", eventBody)
	}
}

func TestMiniAppsSSEResumeUsesLastEventID(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/foxxycode/miniapp-runs/run/events", nil)
	request.Header.Set("Last-Event-ID", "17")
	if got := parseMiniAppsAfter(request); got != 17 {
		t.Fatalf("Last-Event-ID parsed as %d", got)
	}
	request.URL.RawQuery = "after=3"
	if got := parseMiniAppsAfter(request); got != 3 {
		t.Fatalf("after query did not override header: %d", got)
	}
}

func TestMiniAppsCatalogDraftCanPassItsOwnChecksAndRelease(t *testing.T) {
	ts, srv := newMiniAppsHTTPTestServer(t)
	body, _ := json.Marshal(miniAppsTestDocument())
	created, err := http.Post(ts.URL+"/foxxycode/miniapps", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	var draft miniapps.MiniApp
	if err := json.NewDecoder(created.Body).Decode(&draft); err != nil {
		t.Fatal(err)
	}
	_ = created.Body.Close()
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create status %d", created.StatusCode)
	}

	started, err := http.Post(ts.URL+"/foxxycode/miniapps/greeting-app/test-runs", "application/json", strings.NewReader(`{"inputs":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	startBody, _ := io.ReadAll(started.Body)
	_ = started.Body.Close()
	if started.StatusCode != http.StatusAccepted {
		t.Fatalf("test start status %d: %s", started.StatusCode, startBody)
	}
	var job miniapps.AsyncJob
	if err := json.Unmarshal(startBody, &job); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		job, err = srv.miniAppsHTTPState().service.GetJob(job.ID)
		if err != nil {
			t.Fatal(err)
		}
		if job.Status == miniapps.JobSucceeded || job.Status == miniapps.JobFailed || job.Status == miniapps.JobCancelled || job.Status == miniapps.JobInterrupted {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if job.Status != miniapps.JobSucceeded || job.Report == nil || !job.Report.Passed {
		t.Fatalf("manual draft test = %+v", job)
	}

	releaseBody, _ := json.Marshal(map[string]any{"version": "1.0.0", "approved": true, "expected_revision": draft.Revision})
	released, err := http.Post(ts.URL+"/foxxycode/miniapps/greeting-app/release", "application/json", strings.NewReader(string(releaseBody)))
	if err != nil {
		t.Fatal(err)
	}
	releaseResponse, _ := io.ReadAll(released.Body)
	_ = released.Body.Close()
	if released.StatusCode != http.StatusCreated {
		t.Fatalf("release status %d: %s", released.StatusCode, releaseResponse)
	}
}

func TestMiniAppsConfirmationInfersSingleWaitingStep(t *testing.T) {
	ts, srv := newMiniAppsHTTPTestServer(t)
	state := srv.miniAppsHTTPState()
	app := miniapps.MiniApp{
		SchemaVersion: miniapps.SchemaVersion, Kind: miniapps.KindMiniApp, ID: "confirm-run-app", State: miniapps.StateDraft,
		Metadata: miniapps.Metadata{Name: "Confirmation", Goal: "Confirm an action"},
		Workflow: []miniapps.Step{{ID: "confirm", Kind: "confirm", Title: "Approve action", Message: "Approve this action?"}},
		Success:  miniapps.SuccessSpec{Mode: "all", Checks: []miniapps.SuccessCheck{{Kind: "step", Step: "confirm", Status: string(miniapps.RunSucceeded)}}},
		Outputs:  []miniapps.Output{{ID: "result", Type: "boolean", Value: miniapps.Ref{Ref: "steps.confirm.outputs.result"}}},
		Runtime:  miniapps.RuntimePolicy{LogScope: "global", OperatorEventLevel: "status", DiagnosticToolEvents: "sanitized"},
	}
	if err := state.store.CreateDraft(app, &miniapps.SourceEvidence{AcceptedResult: true}); err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(ts.URL+"/foxxycode/miniapps/confirm-run-app/test-runs", "application/json", strings.NewReader(`{"inputs":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	var initial miniapps.AsyncJob
	if err := json.NewDecoder(response.Body).Decode(&initial); err != nil {
		_ = response.Body.Close()
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusAccepted || initial.ID == "" {
		t.Fatalf("start response status=%d job=%+v", response.StatusCode, initial)
	}
	var waiting miniapps.AsyncJob
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		status, getErr := http.Get(ts.URL + "/foxxycode/miniapp-runs/" + initial.ID)
		if getErr == nil {
			var current miniapps.AsyncJob
			decodeErr := json.NewDecoder(status.Body).Decode(&current)
			_ = status.Body.Close()
			if decodeErr == nil {
				if current.Status == miniapps.JobWaitingForConfirm {
					waiting = current
					break
				}
				if current.Status == miniapps.JobSucceeded || current.Status == miniapps.JobFailed || current.Status == miniapps.JobCancelled || current.Status == miniapps.JobInterrupted {
					t.Fatalf("run became terminal before confirmation: %+v", current)
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if waiting.ID == "" || waiting.RunID == "" {
		t.Fatalf("run did not reach confirmation: %+v", waiting)
	}
	confirmation, err := http.Post(ts.URL+"/foxxycode/miniapp-runs/"+initial.ID+"/confirmation", "application/json", strings.NewReader(`{"approved":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var resumed miniapps.AsyncJob
	_ = json.NewDecoder(confirmation.Body).Decode(&resumed)
	_ = confirmation.Body.Close()
	if confirmation.StatusCode != http.StatusAccepted {
		t.Fatalf("confirmation status=%d job=%+v", confirmation.StatusCode, resumed)
	}
	if resumed.Status == miniapps.JobWaitingForConfirm {
		t.Fatalf("confirmation did not resume run: %+v", resumed)
	}
}

func TestMiniAppsDiffArtifactsFollowTranscriptTurns(t *testing.T) {
	dir := t.TempDir()
	if err := storeMiniAppsLegacyDiff(dir, 1, &miniAppsLegacyDiff{Changes: []miniAppsLegacyChange{
		{Path: "a.txt", After: &miniAppsLegacyFile{Content: []byte("old")}},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := storeMiniAppsLegacyDiff(dir, 2, &miniAppsLegacyDiff{Changes: []miniAppsLegacyChange{
		{Path: "b.txt", After: &miniAppsLegacyFile{Content: []byte("new")}},
	}}); err != nil {
		t.Fatal(err)
	}
	evidence := []miniapps.TraceCallEvidence{
		{ID: "a", Status: miniapps.TraceActionSucceeded, Arguments: `{"path":"a.txt"}`},
		{ID: "b", Status: miniapps.TraceActionSucceeded, Arguments: `{"path":"b.txt"}`},
	}
	fixtures := addMiniAppsDiffArtifacts(dir, evidence, map[string]int{"a": 1, "b": 2})
	if len(evidence[0].Artifacts) != 1 || evidence[0].Artifacts[0].SizeBytes != 3 {
		t.Fatalf("a artifacts = %#v", evidence[0].Artifacts)
	}
	if len(evidence[1].Artifacts) != 1 || evidence[1].Artifacts[0].Path != "b.txt" || evidence[1].Artifacts[0].SizeBytes != 3 {
		t.Fatalf("b artifacts = %#v", evidence[1].Artifacts)
	}
	if string(fixtures["a.txt"]) != "old" || string(fixtures["b.txt"]) != "new" {
		t.Fatalf("fixture files = %#v", fixtures)
	}
}

func TestMiniAppsTraceEvidenceFallsBackToPersistedMessages(t *testing.T) {
	dir := t.TempDir()
	if err := storeMiniAppsLegacyDiff(dir, 1, &miniAppsLegacyDiff{Changes: []miniAppsLegacyChange{{
		Path: "from-message.txt", After: &miniAppsLegacyFile{Content: []byte("fixture")},
	}}}); err != nil {
		t.Fatal(err)
	}
	messages := []llm.Message{
		{Role: llm.RoleUser, Content: "write a file"},
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "message-call", Name: "write", InputJSON: `{"path":"from-message.txt","content":"fixture"}`}}},
		{Role: llm.RoleTool, ToolCallID: "message-call", Content: "wrote file"},
	}
	evidence, fixtures := readMiniAppsTraceEvidence(dir, messages)
	if len(evidence) != 1 || evidence[0].Status != miniapps.TraceActionSucceeded {
		t.Fatalf("message evidence = %#v", evidence)
	}
	if len(evidence[0].Artifacts) != 1 || string(fixtures["from-message.txt"]) != "fixture" {
		t.Fatalf("message artifacts=%#v fixtures=%#v", evidence[0].Artifacts, fixtures)
	}
}

func storeMiniAppsLegacyDiff(dir string, turn int, diff *miniAppsLegacyDiff) error {
	data, err := json.Marshal(diff)
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "diffs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, fmt.Sprintf("turn_%d.json", turn)), data, 0o600)
}

func TestMiniAppsNewSessionArtifactsUseSuccessfulWriteEvidence(t *testing.T) {
	evidence := []miniapps.TraceCallEvidence{
		{Name: "write", Status: miniapps.TraceActionSucceeded, Arguments: `{"path":"out.txt","content":"original"}`},
		{Name: "write", Status: miniapps.TraceActionFailed, Arguments: `{"path":"failed.txt","content":"bad"}`},
		{Name: "write", Status: miniapps.TraceActionSucceeded, Arguments: `{"path":"../escape.txt","content":"bad"}`},
		{Name: "read", Status: miniapps.TraceActionSucceeded, Arguments: `{"path":"read.txt","content":"bad"}`},
	}
	fixtures := addMiniAppsDiffArtifacts(t.TempDir(), evidence, nil)
	if len(fixtures) != 1 || string(fixtures["out.txt"]) != "original" || len(evidence[0].Artifacts) != 1 {
		t.Fatalf("fixtures=%v evidence=%+v", fixtures, evidence)
	}
	for _, item := range evidence[1:] {
		if len(item.Artifacts) != 0 {
			t.Fatalf("unexpected artifact: %+v", item)
		}
	}
}

// The miniapps routes sit behind the same authGate as the rest of /foxxycode:
// one token-authenticated round trip pins that protection, which pattern
// classification alone only implies.
func TestMiniAppsRoutesRequireAuthentication(t *testing.T) {
	cfg := &config.Config{
		Paths:      config.Paths{Home: t.TempDir(), CWD: t.TempDir()},
		Providers:  []config.ProviderConfig{{Name: "fake", Type: "openai", APIKey: "test"}},
		Models:     []config.ModelEntry{{Model: "fake/model"}},
		Agent:      config.Agent{Model: "fake/model"},
		HTTPServer: config.HTTPServerConfig{AuthToken: "s3cret"},
	}
	mgr := session.NewManager(cfg, noopSender{}, func(context.Context, *session.State, []acp.ContentBlock, acp.UpdateSender) (string, error) {
		return "", nil
	}, slog.Default(), cfg.Paths.CWD, &session.FileStore{Root: t.TempDir()})
	srv := New(cfg, mgr, slog.Default(), cfg.Paths.CWD)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { ts.Close(); srv.Drain() })

	if got := authGET(t, ts.URL+"/foxxycode/miniapps", ""); got != http.StatusUnauthorized {
		t.Fatalf("catalog without a token: %d want 401", got)
	}
	if got := authGET(t, ts.URL+"/foxxycode/miniapps", "wrong"); got != http.StatusUnauthorized {
		t.Fatalf("catalog with a wrong token: %d want 401", got)
	}
	if got := authGET(t, ts.URL+"/foxxycode/miniapps", "s3cret"); got != http.StatusOK {
		t.Fatalf("catalog with the token: %d want 200", got)
	}
}

// Cancelling a terminal job is the normal flow after a finished run; the
// service answers idempotently with the unchanged terminal job.
func TestMiniAppsCancellingATerminalJobIsIdempotent(t *testing.T) {
	ts, srv := newMiniAppsHTTPTestServer(t)
	state := srv.miniAppsHTTPState()
	app := miniapps.MiniApp{
		SchemaVersion: miniapps.SchemaVersion, Kind: miniapps.KindMiniApp, ID: "cancel-terminal-app", State: miniapps.StateDraft,
		Metadata:    miniapps.Metadata{Name: "Cancel", Goal: "Finish fast"},
		Permissions: miniapps.Permissions{Tools: []string{"write"}},
		Workflow:    []miniapps.Step{{ID: "write", Kind: "tool", Title: "Write", Tool: "write", Arguments: map[string]any{"path": "x.txt", "content": "x"}}},
		Success:     miniapps.SuccessSpec{Mode: "all", Checks: []miniapps.SuccessCheck{{Kind: "step", Step: "write", Status: string(miniapps.TraceActionSucceeded)}}},
		Runtime:     miniapps.RuntimePolicy{LogScope: "global", OperatorEventLevel: "status", DiagnosticToolEvents: "sanitized"},
	}
	if err := state.store.CreateDraft(app, &miniapps.SourceEvidence{AcceptedResult: "ignored"}); err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(ts.URL+"/foxxycode/miniapps/cancel-terminal-app/test-runs", "application/json", strings.NewReader(`{"inputs":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	var started struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(response.Body).Decode(&started); err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if started.ID == "" {
		t.Fatal("start run did not return async job id")
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		job, err := state.service.GetJob(started.ID)
		if err != nil {
			t.Fatal(err)
		}
		if miniAppsJobTerminal(job.Status) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job never reached a terminal state: %+v", job)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancelled, err := http.Post(ts.URL+"/foxxycode/miniapp-runs/"+started.ID+"/cancel", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	cancelBody, _ := io.ReadAll(cancelled.Body)
	_ = cancelled.Body.Close()
	if cancelled.StatusCode != http.StatusOK {
		t.Fatalf("cancel of a terminal job status %d: %s", cancelled.StatusCode, cancelBody)
	}
	var job struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(cancelBody, &job); err != nil {
		t.Fatal(err)
	}
	if job.Status != string(miniapps.JobFailed) {
		t.Fatalf("cancel changed the terminal status: %+v", job)
	}
}

// The per-input byte limit returns 413 through the HTTP layer too: the store
// enforces it and the handler maps it onto the documented payload-too-large
// response.
func TestMiniAppsUploadRejectsInputOverItsByteLimit(t *testing.T) {
	ts, srv := newMiniAppsHTTPTestServer(t)
	state := srv.miniAppsHTTPState()
	limit := int64(3)
	app := miniapps.MiniApp{
		SchemaVersion: miniapps.SchemaVersion, Kind: miniapps.KindMiniApp, ID: "upload-limit-app", State: miniapps.StateDraft,
		Metadata:    miniapps.Metadata{Name: "Upload limit", Goal: "Bound uploads"},
		Inputs:      []miniapps.Input{{ID: "source", Type: "file", Title: "Source", Required: true, UI: miniapps.InputUI{Control: "file"}, Validation: miniapps.Validation{MaxTotalBytes: &limit}}},
		Permissions: miniapps.Permissions{Tools: []string{"read", "write"}},
		Workflow: []miniapps.Step{
			{ID: "read-source", Kind: "tool", Title: "Read", Tool: "read", Arguments: map[string]any{"path": miniapps.Ref{Ref: "inputs.source"}}},
			{ID: "write-result", Kind: "tool", Title: "Write", Tool: "write", Arguments: map[string]any{"path": "result.txt", "content": miniapps.Ref{Ref: "steps.read-source.outputs.result"}}},
		},
		Outputs: []miniapps.Output{{ID: "download", Type: "file", Value: "result.txt", Renderer: "download"}},
		Success: miniapps.SuccessSpec{Mode: "all", Checks: []miniapps.SuccessCheck{{Kind: "step", Step: "write-result", Status: "succeeded"}}},
		Runtime: miniapps.RuntimePolicy{LogScope: "local", OperatorEventLevel: "status", DiagnosticToolEvents: "sanitized"},
	}
	if err := state.store.CreateDraft(app, &miniapps.SourceEvidence{AcceptedResult: "ignored"}); err != nil {
		t.Fatal(err)
	}
	payload := &bytes.Buffer{}
	writer := multipart.NewWriter(payload)
	part, err := writer.CreateFormFile("file", "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("1234")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	draft, err := state.store.GetDraft("upload-limit-app")
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, ts.URL+"/foxxycode/miniapps/upload-limit-app/inputs/source/uploads?revision="+url.QueryEscape(draft.Revision), payload)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	responseBody, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload status %d: %s", response.StatusCode, responseBody)
	}
}
