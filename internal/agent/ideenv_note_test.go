package agent

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/ideenv"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

type endTurnProvider struct{}

func (endTurnProvider) Complete(context.Context, []llm.Message, []llm.ToolDefinition) (*llm.Response, error) {
	return &llm.Response{Content: "ok", StopReason: "end_turn"}, nil
}

func (endTurnProvider) Stream(_ context.Context, _ []llm.Message, _ []llm.ToolDefinition, onChunk func(llm.StreamChunk)) (*llm.Response, error) {
	onChunk(llm.StreamChunk{TextDelta: "ok"})
	return &llm.Response{Content: "ok", StopReason: "end_turn"}, nil
}

func TestRunInjectsIdeContextIntoUserMessage(t *testing.T) {
	t.Cleanup(ideenv.Reset)
	cwd := t.TempDir()
	ideenv.Set([]string{cwd + "/main.go"}, cwd+"/main.go", nil)

	st := &session.State{
		ID:         "sess_ide_ctx",
		CWD:        cwd,
		Mode:       session.ModeAgent,
		SessionDir: t.TempDir(),
	}
	ag := NewAgent(&config.Config{
		Providers: []config.ProviderConfig{{Name: "fake", Type: "openai", APIKey: "test"}},
		Models:    []config.ModelEntry{{Model: "fake/model", MaxTokens: 100}},
		Agent:     config.Agent{Model: "fake/model"},
	}, st, resumePermissionSender{}, nil)
	ag.providerFactory = func(llm.ProviderInput) (llm.Provider, error) { return endTurnProvider{}, nil }

	if _, err := ag.Run(context.Background(), []acp.ContentBlock{{Type: "text", Text: "hi"}}); err != nil {
		t.Fatal(err)
	}

	var userMsg string
	for _, m := range st.GetMessages() {
		if m.Role == llm.RoleUser {
			userMsg = m.Content
			break
		}
	}
	if !strings.Contains(userMsg, "<foxxycode_ide_context>") || !strings.Contains(userMsg, "main.go") {
		t.Fatalf("user message missing IDE context block: %q", userMsg)
	}
}

func TestRunConsumesOnlyTheMatchingPromptSnapshot(t *testing.T) {
	t.Cleanup(ideenv.Reset)
	cwd := t.TempDir()
	path := cwd + "/main.go"
	if err := os.WriteFile(path, []byte("private unsaved"), 0o644); err != nil {
		t.Fatal(err)
	}
	ideenv.SetWithBuffersForPrompt("request-1", cwd, []string{path}, path, nil, []ideenv.Buffer{{Path: path, Text: "private unsaved", Dirty: true}})
	cfg := &config.Config{
		Providers: []config.ProviderConfig{{Name: "fake", Type: "openai", APIKey: "test"}},
		Models:    []config.ModelEntry{{Model: "fake/model", MaxTokens: 100}},
		Agent:     config.Agent{Model: "fake/model"},
	}
	run := func(id string) string {
		st := &session.State{ID: "sess_" + id, CWD: cwd, Mode: session.ModeAgent, SessionDir: t.TempDir()}
		st.SetIDESnapshotID(id)
		ag := NewAgent(cfg, st, resumePermissionSender{}, nil)
		ag.providerFactory = func(llm.ProviderInput) (llm.Provider, error) { return endTurnProvider{}, nil }
		if _, err := ag.Run(context.Background(), []acp.ContentBlock{{Type: "text", Text: "hi"}}); err != nil {
			t.Fatal(err)
		}
		messages := st.GetMessages()
		return messages[len(messages)-2].Content
	}
	if got := run(""); strings.Contains(got, "private unsaved") {
		t.Fatalf("a background turn consumed the prompt snapshot: %q", got)
	}
	if got := run("request-1"); !strings.Contains(got, "private unsaved") {
		t.Fatalf("the intended prompt did not receive its snapshot: %q", got)
	}
	if got := run("request-1"); strings.Contains(got, "private unsaved") {
		t.Fatalf("the snapshot was consumed twice: %q", got)
	}
}
