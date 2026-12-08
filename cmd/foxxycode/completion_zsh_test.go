package main

import (
	"os"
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
}
