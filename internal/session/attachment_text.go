package session

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/llm"
)

// UserMessageText is what a text surface - the console, an editor over ACP -
// shows for the content of a user message: the display text
// (UserMessageDisplayText) with the files the message was sent with named in
// front of it, a picture as [image #N] and any other file as [file: name], so
// a picture attached in the web UI or a Telegram chat is still seen to be
// there. A prompt typed in the console names its pictures with those markers
// itself, and is shown as typed.
func UserMessageText(content string) string {
	return userMessageText(content, nil)
}

func userMessageText(content string, parts []llm.ImagePart) string {
	text, withAssets := displayPrompt(content)
	marks := attachmentPlaceholders(withAssets, text, parts)
	if len(marks) == 0 {
		return text
	}
	if text == "" {
		return strings.Join(marks, " ")
	}
	return strings.Join(marks, " ") + " " + text
}

var pictureMarker = regexp.MustCompile(`\[image #[0-9]+\]`)

// attachmentPlaceholders names the files the <foxxycode_session_assets> note of a
// message lists (filePathsNote in internal/agent: one "- <path>" line each,
// the original name in parentheses when the saved one differs).
func attachmentPlaceholders(content, text string, parts []llm.ImagePart) []string {
	const open, close = "<foxxycode_session_assets>", "</foxxycode_session_assets>"
	var out []string
	// Console numbering spans the session. A repeated reference to one
	// picture covers only one file, even when its number is not #1.
	var named map[string]bool
	images, next := 0, 0
	for {
		start := strings.Index(content, open)
		if start < 0 {
			return out
		}
		rest := content[start+len(open):]
		end := strings.Index(rest, close)
		if end < 0 {
			return out
		}
		for _, line := range strings.Split(rest[:end], "\n") {
			entry, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
			if !ok || entry == "" {
				continue
			}
			name := attachmentName(entry, parts)
			if isPictureName(name) {
				if named == nil {
					named = make(map[string]bool)
					for _, m := range pictureMarker.FindAllString(text, -1) {
						named[m] = true
					}
				}
				images++
				if images <= len(named) {
					continue
				}
				for {
					next++
					mark := fmt.Sprintf("[image #%d]", next)
					if !named[mark] {
						out = append(out, mark)
						break
					}
				}
			} else {
				out = append(out, "[file: "+name+"]")
			}
		}
		content = rest[end+len(close):]
	}
}

// Match the outer parentheses of the original name, which may have its
// own parentheses, as in "saved.pdf (book (copy).pdf)".
func attachmentName(entry string, parts []llm.ImagePart) string {
	// Match the complete asset line. A literal filename may itself end in
	// parentheses, and the saved and original names may both contain them.
	for _, p := range parts {
		if p.FilePath == "" || p.Name == "" {
			continue
		}
		if entry == p.FilePath || entry == p.FilePath+" ("+p.Name+")" {
			return p.Name
		}
	}
	if strings.HasSuffix(entry, ")") {
		depth := 0
		for i := len(entry) - 1; i > 0; i-- {
			switch entry[i] {
			case ')':
				depth++
			case '(':
				depth--
				if depth == 0 && entry[i-1] == ' ' {
					original := entry[i+1 : len(entry)-1]
					saved := filepath.Base(entry[:i-1])
					// Legacy notes can lack image parts. For extensionless
					// names only a collision suffix distinguishes the alias
					// "README_1 (README)" from the literal "photo (1)".
					if filepath.Ext(original) == "" || filepath.Ext(saved) == "" {
						suffix, ok := strings.CutPrefix(saved, original+"_")
						if n, err := strconv.Atoi(suffix); !ok || err != nil || n < 1 {
							return filepath.Base(entry)
						}
					}
					return original
				}
			}
		}
	}
	return filepath.Base(entry)
}

func isPictureName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff", ".svg", ".heic", ".avif":
		return true
	}
	return false
}
