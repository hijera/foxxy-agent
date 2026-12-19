//go:build http

package httpserver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/hijera/foxxycode-agent/internal/config"
)

func TestDirectClaudeToolReplay(t *testing.T) {
	const user = `{"role":"user","content":"weather"}`
	const model = "local/claude-opus-5-5"
	const other = "local/claude-sonnet-5-5"
	for _, tc := range []struct {
		name, model, prompt, city string
		fresh, signed             bool
	}{
		{"same history", model, user, "Paris", false, true},
		{"different model", other, user, "Paris", false, false},
		{"changed arguments", model, user, "Oslo", false, false},
		{"changed prompt", model, `{"role":"user","content":"changed"}`, "Paris", false, false},
		{"new session", model, user, "Paris", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var lastRequest atomic.Value
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				lastRequest.Store(string(body))
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"msg","type":"message","role":"assistant","content":[{"type":"thinking","thinking":"plan","signature":"signed"},{"type":"text","text":"Checking.\n"},{"type":"tool_use","id":"call1","name":"get_weather","input":{"city":"Paris"}}],"stop_reason":"tool_use"}`)
			}))
			defer upstream.Close()
			_, srv, _ := testHTTPServerPersist(t)
			cfg := srv.activeCfg()
			cfg.Providers = []config.ProviderConfig{{Name: "local", Type: "anthropic", APIKey: "test", APIBase: upstream.URL}}
			cfg.Models = []config.ModelEntry{{Model: model}, {Model: other}}
			cfg.Agent.Model = model
			post := func(id, selected, messages string) *httptest.ResponseRecorder {
				body := `{"model":"` + selected + `","tools":[` + passthroughWeatherTool + `],"messages":[` + messages + `]}`
				r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
				r.Header.Set("X-FoxxyCode-Session-ID", id)
				w := httptest.NewRecorder()
				srv.Handler().ServeHTTP(w, r)
				if w.Code != http.StatusOK {
					t.Fatalf("status %d: %s", w.Code, w.Body)
				}
				return w
			}
			first := post("", model, user)
			id := first.Header().Get("X-FoxxyCode-Session-ID")
			if id == "" || strings.Contains(first.Body.String(), "signed") {
				t.Fatal("expected a session ID and no signature on the client wire")
			}
			if gjson.Get(first.Body.String(), "choices.0.message.content").Str != "Checking.\n" {
				t.Fatal("the echoed assistant text must match the signed response")
			}
			if tc.fresh {
				id = ""
			}
			msg := gjson.Get(first.Body.String(), "choices.0.message").Raw
			msg = strings.ReplaceAll(msg, "Paris", tc.city)
			post(id, tc.model, tc.prompt+","+msg+`,{"role":"tool","tool_call_id":"call1","content":"rain"}`)
			body, _ := lastRequest.Load().(string)
			blocks := gjson.Get(body, "messages.1.content").Array()
			if len(blocks) == 0 || blocks[len(blocks)-1].Get("type").Str != "tool_use" || gjson.Get(body, "thinking.type").Str != "adaptive" {
				t.Fatalf("expected adaptive tool call: %s", body)
			}
			if signed := blocks[0].Get("signature").Str == "signed" && blocks[0].Get("thinking").Str == "plan"; signed != tc.signed {
				t.Fatalf("signed=%v, want %v: %s", signed, tc.signed, body)
			}
		})
	}
}
