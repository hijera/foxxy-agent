package fs

import "testing"

func TestApplyV4APatchAnchoredInsertionWithFinalNewline(t *testing.T) {
	original := "one\ntwo\nthree\n\nfour\n"
	got, err := applyV4APatch(original, "@@ two\n+inserted\n*** End Patch\n")
	if err != nil {
		t.Fatal(err)
	}
	want := "one\ntwo\ninserted\nthree\n\nfour\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestApplyV4APatchDashedDeletionIsNotMetadata(t *testing.T) {
	got, err := applyV4APatch("one\n-- heading\nthree\n", "@@\n--- heading\n+replacement\n*** End Patch")
	if err != nil {
		t.Fatal(err)
	}
	want := "one\nreplacement\nthree\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
