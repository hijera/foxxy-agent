//go:build miniapps

package foxxycode

import "testing"

func TestBuiltinToolNeedsInteractivePermissionMatchesRegisteredNames(t *testing.T) {
	unavailable := []string{
		"run_command", "ssh_run_command",
		"foxxycode_browser_click", "foxxycode_browser_fill", "foxxycode_browser_evaluate",
		"foxxycode_browser_hover", "foxxycode_browser_navigate", "foxxycode_browser_scroll",
		"foxxycode_browser_screenshot", "foxxycode_browser_close",
		"mcp__github__create_issue", "job_create", "job_update", "job_delete",
	}
	for _, name := range unavailable {
		if !builtinToolNeedsInteractivePermission(name) {
			t.Errorf("%q must be unavailable to unattended Mini Assistant execution", name)
		}
	}
	for _, name := range []string{"read", "write", "edit", "glob", "grep", "print_tree", "mkdir"} {
		if builtinToolNeedsInteractivePermission(name) {
			t.Errorf("%q must stay available to a reviewed Mini Assistant step", name)
		}
	}
}

func TestValidateBuiltinToolPathsChecksSuffixedKeys(t *testing.T) {
	workspace := t.TempDir()
	for _, key := range []string{"input_path", "log_file", "cache_dir"} {
		if err := validateBuiltinToolPaths("cmd_probe", map[string]any{key: "../outside.txt"}, workspace); err == nil {
			t.Errorf("key %q escaped the workspace unchecked", key)
		}
		if err := validateBuiltinToolPaths("cmd_probe", map[string]any{key: "inside.txt"}, workspace); err != nil {
			t.Errorf("key %q rejected a contained path: %v", key, err)
		}
	}
	if err := validateBuiltinToolPaths("cmd_probe", map[string]any{"codec": "../x"}, workspace); err != nil {
		t.Errorf("non-path key was containment-checked: %v", err)
	}
}
