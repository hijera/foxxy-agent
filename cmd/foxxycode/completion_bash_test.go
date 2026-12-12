package main

import (
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// completeBash runs the packaged bash completion over a command line split
// the way bash splits it, the last word being the one under the cursor, and
// returns what it offers. No foxxycode is on PATH, so nothing the completion asks
// the binary for is offered.
func completeBash(t *testing.T, words ...string) []string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("needs bash")
	}
	script := `source "$1"; shift; COMP_WORDS=("$@"); COMP_CWORD=$(( $# - 1 )); _foxxycode; printf '%s\n' "${COMPREPLY[@]}"`
	args := append([]string{"-c", script, "bash", "../../packaging/completions/foxxycode.bash"}, words...)
	cmd := exec.Command(bash, args...)
	cmd.Env = append(os.Environ(), "PATH="+t.TempDir())
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("completing %q: %v", words, err)
	}
	return strings.Fields(string(out))
}

// `foxxycode docs --lang=ru`, which bash splits into --lang, = and ru, names the
// language and not the verb, wherever it stands; after `--lang=` the
// languages are offered.
func TestBashCompletionOfDocsReadsLangWithAnEqualsSign(t *testing.T) {
	for _, tc := range []struct {
		words []string
		want  []string
	}{
		{[]string{"foxxycode", "docs", "--lang", "=", "ru", ""}, []string{"list", "search", "show", "--lang"}},
		{[]string{"foxxycode", "docs", "--lang", "=", "ru", "search", ""}, []string{"--limit", "--lang"}},
		{[]string{"foxxycode", "docs", "search", "--lang", "=", "ru", ""}, []string{"--limit", "--lang"}},
		{[]string{"foxxycode", "docs", "--lang", "ru", "search", ""}, []string{"--limit", "--lang"}},
		{[]string{"foxxycode", "docs", "--lang", "=", ""}, []string{"en", "ru"}},
		{[]string{"foxxycode", "docs", "--lang", "=", "r"}, []string{"ru"}},
		{[]string{"foxxycode", "docs", "--lang", ""}, []string{"en", "ru"}},
		// A bash whose COMP_WORDBREAKS has no "=" keeps the word whole.
		{[]string{"foxxycode", "docs", "--lang=r"}, []string{"--lang=ru"}},
		{[]string{"foxxycode", "docs", "--lang=ru", "search", ""}, []string{"--limit", "--lang"}},
		{[]string{"foxxycode", "docs", "show", "--l"}, []string{"--lang"}},
	} {
		if got := completeBash(t, tc.words...); !slices.Equal(got, tc.want) {
			t.Errorf("completing %q: %q, want %q", tc.words, got, tc.want)
		}
	}
}

func TestBashCompletionHonorsDocsOptionTerminator(t *testing.T) {
	for _, words := range [][]string{
		{"foxxycode", "docs", "show", "--", ""},
		{"foxxycode", "docs", "search", "proxy", "--", "--limit"},
	} {
		if got := completeBash(t, words...); slices.Contains(got, "--lang") || slices.Contains(got, "--limit") {
			t.Fatalf("completing %q offered flags after the terminator: %q", words, got)
		}
	}
}

func TestBashCompletionCountsFlagShapedWordsAfterDocsTerminator(t *testing.T) {
	got := completeBash(t, "foxxycode", "docs", "show", "--", "--lang", "")
	if slices.Contains(got, "features/mentions") {
		t.Fatalf("completion ignored a positional word after the terminator: %q", got)
	}
}

func TestBashCompletionDoesNotOfferFlagsAsLimitValue(t *testing.T) {
	for _, words := range [][]string{
		{"foxxycode", "docs", "search", "--limit", ""},
		{"foxxycode", "docs", "search", "--limit", "=", ""},
	} {
		if got := completeBash(t, words...); len(got) != 0 {
			t.Fatalf("completing %q: %q, want no suggestions", words, got)
		}
	}
}

func TestBashCompletionKeepsEphemeralAndScopesOriginValues(t *testing.T) {
	if got := completeBash(t, "foxxycode", "--e"); !slices.Contains(got, "--ephemeral") {
		t.Fatalf("bare console completion lost --ephemeral: %q", got)
	}
	if got := completeBash(t, "foxxycode", "skills", "--origin", ""); len(got) != 0 {
		t.Fatalf("origin values offered for skills: %q", got)
	}
	got := completeBash(t, "foxxycode", "sessions", "list", "--origin", "")
	for _, want := range []string{"local", "gateway", "print"} {
		if !slices.Contains(got, want) {
			t.Fatalf("sessions list origin completion lacks %q: %q", want, got)
		}
	}
}
