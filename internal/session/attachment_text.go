package session

import (
	"fmt"
	"path/filepath"
	"strings"
)

// UserMessageText is what a text surface - the console, an editor over ACP -
// shows for the content of a user message: the display text
// (UserMessageDisplayText) with the files the message was sent with named in
// front of it, a picture as [image #N] and any other file as [file: name], so
// a picture attached in the web UI or a Telegram chat is still seen to be
// there. A prompt typed in the console names its pictures with those markers
// itself, and is shown as typed.
func UserMessageText(content string) string {
	text := UserMessageDisplayText(content)
	marks := attachmentPlaceholders(content, text)
	if len(marks) == 0 {
		return text
	}
	if text == "" {
		return strings.Join(marks, " ")
	}
	return strings.Join(marks, " ") + " " + text
}

// attachmentPlaceholders names the files the <foxxycode_session_assets> note of a
// message lists (filePathsNote in internal/agent: one "- <path>" line each,
// the original name in parentheses when the saved one differs).
func attachmentPlaceholders(content, text string) []string {
	const open, close = "<foxxycode_session_assets>", "</foxxycode_session_assets>"
	var out []string
	images := 0
	for {
		start := strings.Index(content, open)
		if start < 0 {
			return out
		}
		rest := content[start+len(open):]
		end := strings.Index(rest, close)
		if end < 0 {
			end = len(rest)
		}
		for _, line := range strings.Split(rest[:end], "\n") {
			entry, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
			if !ok || entry == "" {
				continue
			}
			name := attachmentName(entry)
			if isPictureName(name) {
				images++
				mark := fmt.Sprintf("[image #%d]", images)
				if !strings.Contains(text, mark) {
					out = append(out, mark)
				}
			} else {
				out = append(out, "[file: "+name+"]")
			}
		}
		if end == len(rest) {
			return out
		}
		content = rest[end+len(close):]
	}
}

// Match the outer parentheses of the original name, which may have its
// own parentheses, as in "saved.pdf (book (copy).pdf)".
func attachmentName(entry string) string {
	if strings.HasSuffix(entry, ")") {
		depth := 0
		for i := len(entry) - 1; i > 0; i-- {
			switch entry[i] {
			case ')':
				depth++
			case '(':
				depth--
				if depth == 0 && entry[i-1] == ' ' {
					return entry[i+1 : len(entry)-1]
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
