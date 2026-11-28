//go:build browser

package browser

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/tooling"
)

// TestRegisterBuiltinsMatchesToolNames keeps the exported name list and the
// actual registration from drifting: the untagged registry test in internal/tools
// spells its names by hand, because a file without the browser tag cannot see
// either list.
func TestRegisterBuiltinsMatchesToolNames(t *testing.T) {
	var registered []string
	RegisterBuiltins(func(tool *tooling.Tool) {
		registered = append(registered, tool.Definition.Name)
	}, &config.Config{Browser: config.BrowserConfig{Enabled: true}})

	names := ToolNames()
	sort.Strings(registered)
	sort.Strings(names)
	if !reflect.DeepEqual(registered, names) {
		t.Fatalf("registered %v, ToolNames() = %v", registered, names)
	}
}

// TestCaptureOptionsAreAdvertisedWhereTheyApply holds the screenshot switch to
// the tools that can honour it: every action of a tool offering the switch must
// end in a capture, and the tabs tool, whose listing and close actions produce
// no page, must not offer one.
func TestCaptureOptionsAreAdvertisedWhereTheyApply(t *testing.T) {
	byName := map[string]*tooling.Tool{}
	RegisterBuiltins(func(tool *tooling.Tool) { byName[tool.Definition.Name] = tool }, &config.Config{
		Browser: config.BrowserConfig{
			Enabled:            true,
			ScreenshotSettings: &config.BrowserScreenshotSettings{ModelDecides: true},
		},
	})

	for _, name := range ToolNames() {
		tool := byName[name]
		if tool == nil {
			t.Fatalf("%s is not registered", name)
		}
		schema, _ := tool.Definition.InputSchema.(map[string]interface{})
		properties, _ := schema["properties"].(map[string]interface{})
		_, hasScreenshot := properties["screenshot"]
		_, hasPrompt := properties["screenshot_prompt"]
		if name == "foxxycode_browser_screenshot" {
			// The dedicated tool always captures, so it carries the prompt and
			// no switch that could turn the capture off.
			if !hasPrompt || hasScreenshot {
				t.Fatalf("%s offers screenshot=%v and screenshot_prompt=%v", name, hasScreenshot, hasPrompt)
			}
			continue
		}
		if hasScreenshot != hasPrompt {
			t.Fatalf("%s offers screenshot=%v and screenshot_prompt=%v", name, hasScreenshot, hasPrompt)
		}
		if prompt, ok := properties["screenshot_prompt"].(map[string]interface{}); ok {
			description, _ := prompt["description"].(string)
			if !strings.Contains(description, "screenshot is true") {
				t.Fatalf("%s does not say a prompt needs screenshot: true (got %q)", name, description)
			}
		}
	}

	if _, ok := byName["foxxycode_browser_tabs"].Definition.InputSchema.(map[string]interface{})["properties"].(map[string]interface{})["screenshot"]; ok {
		t.Fatal("the tabs tool advertises a capture switch its list and close actions ignore")
	}
}
