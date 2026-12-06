//go:build http

package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// The messages endpoint carries the segment runs of an assistant row when the
// stored message has them, in the order the stream produced them.
func TestFoxxyCodeMessagesIncludeSegments(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	sessRoot := filepath.Join(root, "sessions")
	if err := os.MkdirAll(filepath.Join(home, "memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sessRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	runner := func(_ context.Context, st *session.State, prompt []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
		var sb strings.Builder
		for _, b := range prompt {
			if b.Type == "text" {
				sb.WriteString(b.Text)
			}
		}
		st.AddMessage(llm.Message{Role: llm.RoleUser, Content: strings.TrimSpace(sb.String())})
		st.AddMessage(llm.Message{
			Role:      llm.RoleAssistant,
			Content:   "hello world",
			Reasoning: "think",
			Segments: []llm.MessageSegment{
				{Kind: llm.SegmentKindContent, Text: "hello "},
				{Kind: llm.SegmentKindReasoning, Text: "think"},
				{Kind: llm.SegmentKindContent, Text: "world"},
			},
		})
		return string(acp.StopReasonEndTurn), nil
	}
	cfg := &config.Config{
		Paths:  config.Paths{Home: home, CWD: "/tmp"},
		Models: []config.ModelEntry{{Model: "openai/gpt-4o", MaxTokens: 100, Temperature: 0.2}},
		Agent:  config.Agent{Model: "openai/gpt-4o"},
	}
	store := &session.FileStore{Root: sessRoot}
	mgr := session.NewManager(cfg, noopSender{}, runner, slog.Default(), "/tmp", store)
	srv := New(cfg, mgr, slog.Default(), "/tmp")
	t.Cleanup(srv.Drain)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	sid := "sess_segments"
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/responses", strings.NewReader(
		`{"model":"agent","input":"hi","stream":false}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-FoxxyCode-Session-ID", sid)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = ioReadAllClose(res.Body)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("prompt status %d", res.StatusCode)
	}

	msgReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/foxxycode/sessions/"+sid+"/messages", nil)
	msgReq.Header.Set("X-FoxxyCode-Session-ID", sid)
	msgRes, err := http.DefaultClient.Do(msgReq)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := ioReadAllClose(msgRes.Body)
	if msgRes.StatusCode != http.StatusOK {
		t.Fatalf("messages status %d %s", msgRes.StatusCode, b)
	}
	var body struct {
		Messages []struct {
			Role     string `json:"role"`
			Segments []struct {
				Kind string `json:"kind"`
				Text string `json:"text"`
			} `json:"segments"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatal(err)
	}
	var segs []struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
	for _, m := range body.Messages {
		if m.Role == "assistant" {
			segs = m.Segments
		}
	}
	want := []struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	}{
		{Kind: "content", Text: "hello "},
		{Kind: "reasoning", Text: "think"},
		{Kind: "content", Text: "world"},
	}
	if len(segs) != len(want) {
		t.Fatalf("segments = %+v, want %+v", segs, want)
	}
	for i := range want {
		if segs[i] != want[i] {
			t.Fatalf("segments = %+v, want %+v", segs, want)
		}
	}
}

// A message without runs answers no segments field at all.
func TestLlmMsgsToFoxxyCodeOpenAIOmitsEmptySegments(t *testing.T) {
	out := llmMsgsToFoxxyCodeOpenAI([]llm.Message{{Role: llm.RoleAssistant, Content: "a"}})
	if _, ok := out[0]["segments"]; ok {
		t.Fatalf("expected no segments, got %#v", out[0]["segments"])
	}
}
