package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestZshCompletionOffersLanguagesForDocsLangEquals(t *testing.T) {
	data, err := os.ReadFile("../../packaging/completions/foxxycode.zsh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "compset -P 1 '--lang\\='") {
		t.Fatal("zsh completion does not handle --lang=<locale>")
	}
	if !strings.Contains(text, "_values 'language' en ru") {
		t.Fatal("zsh completion does not offer English and Russian")
	}
	if !strings.Contains(text, "--) terminated=1 ;;") || !strings.Contains(text, "if (( terminated )); then") {
		t.Fatal("zsh completion does not track the option terminator")
	}
	if !strings.Contains(text, `elif [[ $verb == search ]] && { [[ $words[CURRENT-1] == --limit ]] || compset -P 1 '--limit\='; }; then`) {
		t.Fatal("zsh limit completion is not restricted to search or lacks then")
	}
}

func TestZshCompletionParses(t *testing.T) {
	shell, err := exec.LookPath("zsh")
	if err != nil {
		shell, err = exec.LookPath("bash")
	}
	if err != nil {
		t.Skip("needs zsh or bash for a syntax check")
	}
	if out, err := exec.Command(shell, "-n", "../../packaging/completions/foxxycode.zsh").CombinedOutput(); err != nil {
		t.Fatalf("completion does not parse: %v\n%s", err, out)
	}
}
