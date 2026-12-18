package agent

import (
	"encoding/json"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/llm"
)

// The web UI draws a shared file's card from _meta.foxxycode.artifacts of the
// final tool_call_update (consumeComposerSse.ts); a key anywhere else leaves
// the card to the next reload.
func TestSharedArtifactMetaIsWhereTheWebUIReadsIt(t *testing.T) {
	meta := sharedArtifactMeta(map[string]interface{}{"foxxycode": map[string]interface{}{"todoPlan": "kept"}}, "sess_1",
		llm.Artifact{ID: "a1", Name: "report.pdf", SHA256: "abc", Size: 3, SourcePath: "/w/report.pdf", SourceRelativePath: "report.pdf"})
	raw, _ := json.Marshal(meta)
	var wire struct {
		Artifacts any `json:"artifacts"`
		FoxxyCode struct {
			TodoPlan  string `json:"todoPlan"`
			Artifacts []struct {
				ID          string `json:"id"`
				URL         string `json:"url"`
				RevealURL   string `json:"revealUrl"`
				SourceState string `json:"sourceState"`
			} `json:"artifacts"`
		} `json:"foxxycode"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if wire.Artifacts != nil {
		t.Fatalf("artifacts at the top of _meta: %s", raw)
	}
	if len(wire.FoxxyCode.Artifacts) != 1 || wire.FoxxyCode.Artifacts[0].ID != "a1" || wire.FoxxyCode.Artifacts[0].URL != "/foxxycode/sessions/sess_1/artifacts/a1" || wire.FoxxyCode.Artifacts[0].RevealURL != "/foxxycode/sessions/sess_1/artifacts/a1/reveal" {
		t.Fatalf("foxxycode.artifacts %s", raw)
	}
	// The file was copied a moment ago, so its card opens it.
	if wire.FoxxyCode.Artifacts[0].SourceState != "present" {
		t.Fatalf("the source of a file shared just now is not present: %s", raw)
	}
	if wire.FoxxyCode.TodoPlan != "kept" {
		t.Fatalf("the rest of foxxycode was lost: %s", raw)
	}
}
