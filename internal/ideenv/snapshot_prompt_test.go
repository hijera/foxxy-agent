package ideenv

import (
	"testing"
	"time"
)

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

func TestPromptBuffersStayPrivateAndIndependent(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	for _, id := range []string{"first", "second"} {
		SetWithBuffersForPrompt(id, "/ws", nil, "", nil, []Buffer{{Path: "/ws/a", Text: id, OriginalBytes: 9000}})
		if len(Get().Buffers) != 0 {
			t.Fatal("private text exposed to ambient readers")
		}
	}
	if TakeBuffersForPrompt("/other", "first") != nil {
		t.Fatal("wrong workspace claimed snapshot")
	}
	for _, id := range []string{"second", "first"} {
		got := TakeBuffersForPrompt("/ws", id)
		if len(got) != 1 || got[0].Text != id || got[0].OriginalBytes != 9000 {
			t.Fatalf("%s: %+v", id, got)
		}
	}
	SetWithBuffersForPrompt("expired", "/ws", nil, "", nil, []Buffer{{Path: "a", Text: "private"}})
	mu.Lock()
	pending[0].at = time.Now().Add(-6 * time.Minute)
	mu.Unlock()
	if TakeBuffersForPrompt("/ws", "expired") != nil {
		t.Fatal("claimed expired snapshot")
	}
}
