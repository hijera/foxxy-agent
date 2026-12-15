package config_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/config"
)

func TestCompactionDefaults(t *testing.T) {
	var c config.CompactionConfig
	c.Normalize()
	c.ApplyDefaults()

	if !c.CompactionEnabled() {
		t.Error("compaction should default to enabled")
	}
	if c.Engine != config.CompactionEngineCoddy {
		t.Errorf("Engine = %q, want %q (default)", c.Engine, config.CompactionEngineCoddy)
	}
	if c.ThresholdPercent != config.CompactionDefaultThresholdCoddy {
		t.Errorf("ThresholdPercent = %d, want %d (coddy default)", c.ThresholdPercent, config.CompactionDefaultThresholdCoddy)
	}
	if got := c.EffectiveKeepRecentTurns(); got != config.CompactionDefaultKeepRecentTurns {
		t.Errorf("EffectiveKeepRecentTurns = %d, want %d", got, config.CompactionDefaultKeepRecentTurns)
	}

}

func TestResultEvictionDefaults(t *testing.T) {
	var r config.ResultEviction
	if !r.IsEnabled() {
		t.Fatal("result eviction must be enabled by default")
	}
	if got := r.EffectiveKeepRecent(); got != config.ResultEvictionDefaultKeepRecent {
		t.Fatalf("keep_recent = %d, want %d", got, config.ResultEvictionDefaultKeepRecent)
	}
	if got := r.EffectiveMinResultBytes(); got != config.ResultEvictionDefaultMinResultBytes {
		t.Fatalf("min_result_bytes = %d, want %d", got, config.ResultEvictionDefaultMinResultBytes)
	}
}

func TestResultEvictionExplicitValues(t *testing.T) {
	off := false
	zero := 0
	r := config.ResultEviction{Enabled: &off, KeepRecent: &zero, MinResultBytes: &zero}
	if r.IsEnabled() {
		t.Fatal("explicit enabled:false must disable")
	}
	if r.EffectiveKeepRecent() != 0 || r.EffectiveMinResultBytes() != 0 {
		t.Fatal("explicit zero result-eviction values must be preserved")
	}
}

func TestResultEvictionValidate(t *testing.T) {
	neg := -1
	if err := (&config.ResultEviction{KeepRecent: &neg}).Validate(); err == nil {
		t.Fatal("expected error for negative keep_recent")
	}
	if err := (&config.ResultEviction{MinResultBytes: &neg}).Validate(); err == nil {
		t.Fatal("expected error for negative min_result_bytes")
	}
	cfg := &config.Config{Compaction: config.CompactionConfig{ResultEviction: config.ResultEviction{KeepRecent: &neg}}}
	if err := cfg.Compaction.Validate(cfg); err == nil {
		t.Fatal("CompactionConfig.Validate must surface result_eviction errors")
	}
}

func TestCompactionExplicitDisablePreserved(t *testing.T) {
	off := false
	c := config.CompactionConfig{Enabled: &off}
	c.ApplyDefaults()
	if c.CompactionEnabled() {
		t.Error("explicit compaction.enable=false must be preserved")
	}
}

func TestCompactionCanDisableOnlyAutomation(t *testing.T) {
	off := false
	c := config.CompactionConfig{AutoEnabled: &off}
	if !c.IsEnabled() || c.IsAutoEnabled() {
		t.Fatalf("manual and automatic switches are not independent: %+v", c)
	}
}

func TestLegacyCompactionKeepsTheEffectiveThreshold(t *testing.T) {
	for _, tc := range []struct{ threshold, want int }{{0, 85}, {10, 50}, {90, 90}, {250, 99}} {
		c := config.CompactionConfig{Engine: "opencode", ThresholdPercent: tc.threshold}
		c.Normalize()
		c.ApplyDefaults()
		if c.Engine != config.CompactionEngineCoddy || c.ThresholdPercent != tc.want {
			t.Errorf("threshold %d: engine %q, threshold %d, want Coddy and %d", tc.threshold, c.Engine, c.ThresholdPercent, tc.want)
		}
	}
}

func TestCompactionCoddyThresholdNotClamped(t *testing.T) {
	// A current config accepts the full 1..100 range.
	c := config.CompactionConfig{ThresholdPercent: 10}
	c.ApplyDefaults()
	if c.ThresholdPercent != 10 {
		t.Errorf("coddy ThresholdPercent = %d, want unclamped 10", c.ThresholdPercent)
	}
}

func TestCompactionKeepRecentExplicitZero(t *testing.T) {
	zero := 0
	c := config.CompactionConfig{KeepRecentTurns: &zero}
	c.ApplyDefaults()
	if got := c.EffectiveKeepRecentTurns(); got != 0 {
		t.Errorf("EffectiveKeepRecentTurns = %d, want explicit 0", got)
	}
}

// The name the schema and the example config give the default engine is read
// as the coddy engine, so a file written with either spelling validates and
// runs the same engine.
func TestCompactionFoxxyCodeEngineIsAliasOfCoddy(t *testing.T) {
	c := config.CompactionConfig{Engine: "foxxycode"}
	c.Normalize()
	c.ApplyDefaults()
	if c.Engine != config.CompactionEngineCoddy {
		t.Fatalf("engine foxxycode resolved to %q, want %q", c.Engine, config.CompactionEngineCoddy)
	}
	cfg := &config.Config{Compaction: config.CompactionConfig{Engine: "foxxycode"}}
	cfg.Compaction.ApplyDefaults()
	if err := cfg.Compaction.Validate(cfg); err != nil {
		t.Fatalf("engine foxxycode must validate, got %v", err)
	}
}

func TestCompactionValidateEngine(t *testing.T) {
	cfg := &config.Config{Compaction: config.CompactionConfig{Engine: "bogus"}}
	cfg.Compaction.Normalize()
	cfg.Compaction.ApplyDefaults()
	if err := cfg.Compaction.Validate(cfg); err == nil {
		t.Error("expected error for unknown compaction.engine")
	}
}

func TestCompactionValidateModelReference(t *testing.T) {
	on := true
	cfg := &config.Config{
		Compaction: config.CompactionConfig{Enabled: &on, Model: "missing/model"},
	}
	cfg.Compaction.ApplyDefaults()
	if err := cfg.Compaction.Validate(cfg); err == nil {
		t.Error("expected error for unknown compaction.model")
	}

	// Disabled compaction should not validate the model reference.
	off := false
	cfg.Compaction.Enabled = &off
	if err := cfg.Compaction.Validate(cfg); err != nil {
		t.Errorf("disabled compaction should skip model validation, got %v", err)
	}
}

// descendant walks the properties of a JSON-schema-shaped document by name.
func descendant(t *testing.T, node map[string]interface{}, path ...string) map[string]interface{} {
	t.Helper()
	for _, name := range path {
		props, ok := node["properties"].(map[string]interface{})
		if !ok {
			t.Fatalf("no properties before %q", name)
		}
		next, ok := props[name].(map[string]interface{})
		if !ok {
			t.Fatalf("no property %q", name)
		}
		node = next
	}
	return node
}

// describedSchemas returns the two documents a person reads a key by: the
// published config.schema.json and the Settings form's UISchemaMap.
func describedSchemas(t *testing.T) map[string]map[string]interface{} {
	t.Helper()
	var schema map[string]interface{}
	if err := json.Unmarshal(config.ConfigSchemaJSON(), &schema); err != nil {
		t.Fatal(err)
	}
	return map[string]map[string]interface{}{"config.schema.json": schema, "UISchemaMap": config.UISchemaMap()}
}

// result_eviction also collapses the listings of a fixed set of tools, so the
// section no longer calls itself read/grep only and names each listing tool it
// takes.
func TestResultEvictionDescriptionsNameTheListingTools(t *testing.T) {
	for name, root := range describedSchemas(t) {
		section := descendant(t, root, "compaction", "result_eviction")
		title, _ := section["title"].(string)
		desc, _ := section["description"].(string)
		if strings.Contains(strings.ToLower(title), "read/grep") {
			t.Errorf("%s: the section still calls itself read/grep only: %q", name, title)
		}
		for _, tool := range []string{"glob", "print_tree", "websearch", "webfetch"} {
			if !strings.Contains(desc, tool) {
				t.Errorf("%s: the description of compaction.result_eviction does not name %s: %q", name, tool, desc)
			}
		}
	}
}

// The fold of a long turn's earlier steps and the recovery from a request the
// provider refused as too large are part of automatic compaction, with no
// switch of their own: compaction has no in_turn section, and the description
// of auto_enable, in both documents a person reads the key by, names both.
func TestAutoEnableDescriptionsNameTheInTurnFoldAndTheRecovery(t *testing.T) {
	for name, root := range describedSchemas(t) {
		section := descendant(t, root, "compaction")
		props, _ := section["properties"].(map[string]interface{})
		if _, ok := props["in_turn"]; ok {
			t.Errorf("%s: compaction still has an in_turn section", name)
		}
		desc, _ := descendant(t, section, "auto_enable")["description"].(string)
		for _, want := range []string{"earlier steps", "refuses"} {
			if !strings.Contains(desc, want) {
				t.Errorf("%s: the description of compaction.auto_enable does not mention %q: %q", name, want, desc)
			}
		}
	}
}
