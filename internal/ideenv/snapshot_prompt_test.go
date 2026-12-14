package ideenv

import "testing"

func TestTakeBuffersForPromptClaimsOnlyTheIntendedSnapshot(t *testing.T) {
	t.Cleanup(Reset)
	SetWithBuffersForPrompt("prompt-1", "/ws", nil, "", nil, []Buffer{{Path: "/ws/a.go", Text: "private", Dirty: true}})
	if got := TakeBuffersForPrompt("/ws", "background"); len(got) != 0 {
		t.Fatalf("a background turn took the intended prompt buffers: %v", got)
	}
	first := TakeBuffersForPrompt("/ws", "prompt-1")
	if len(first) != 1 || first[0].Text != "private" {
		t.Fatalf("intended prompt did not receive its buffers: %v", first)
	}
	if second := TakeBuffersForPrompt("/ws", "prompt-1"); len(second) != 0 {
		t.Fatalf("the same snapshot was consumed twice: %v", second)
	}
}

func TestSetForWorkspaceDoesNotDropAnotherWorkspacesPrompt(t *testing.T) {
	t.Cleanup(Reset)
	SetWithBuffersForPrompt("prompt-1", "/ws-a", nil, "", nil, []Buffer{{Path: "/ws-a/a.go", Text: "private"}})
	SetForWorkspace("/ws-b", []string{"/ws-b/b.go"}, "/ws-b/b.go", nil)
	if got := TakeBuffersForPrompt("/ws-a", "prompt-1"); len(got) != 1 {
		t.Fatal("another workspace replaced the pending prompt snapshot")
	}
}
