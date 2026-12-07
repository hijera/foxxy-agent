//go:build miniapps

package foxxycode

import (
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/external/miniapps/api"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/platform"
	"github.com/hijera/foxxycode-agent/internal/tools"
)

func TestModelBindingRejectsUnconfiguredProviderEndpoint(t *testing.T) {
	cfg := &config.Config{
		Providers: []config.ProviderConfig{{Name: "fake", Type: "openai", APIBase: "https://example.test"}},
		Models:    []config.ModelEntry{{Model: "fake/fake-model"}},
	}
	_, _, err := modelConfigForBinding(cfg, api.ModelBinding{ID: "binding", Selection: "fixed", Model: "fake/fake-model", Provider: api.ProviderIdentity{Type: "openai", BaseURL: "http://127.0.0.1:8080"}})
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("unconfigured model endpoint error = %v", err)
	}
}

func TestAgentGuardRejectsPermissionBearingTools(t *testing.T) {
	registry := tools.NewRegistryForEnvironment(&config.Config{}, platform.CurrentEnvironment())
	registry.Register(&tools.Tool{Definition: llm.ToolDefinition{Name: "dangerous_custom"}, RequiresPermission: true})
	workspace := t.TempDir()
	if err := guardMiniAppAgentToolCall(registry, "dangerous_custom", `{}`, workspace); err == nil || !strings.Contains(err.Error(), "interactive") {
		t.Fatalf("permission-bearing background tool error = %v", err)
	}
	if err := guardMiniAppAgentToolCall(registry, "write", `{"path":"inside.txt","content":"ok"}`, workspace); err != nil {
		t.Fatalf("reviewed confined write was rejected: %v", err)
	}
}
