package session

import (
	"testing"

	"github.com/hijera/foxxycode-agent/internal/mention"
)

func TestUserMessageTextNamesTheFilesAMessageCameWith(t *testing.T) {
	note := func(lines ...string) string {
		s := "\n\n<foxxycode_session_assets>Uploaded files saved to session assets (read-only). You can read or copy them:\n"
		for _, l := range lines {
			s += l + "\n"
		}
		return s + "</foxxycode_session_assets>"
	}
	cases := []struct{ name, content, want string }{
		{
			"only the picture already named is skipped",
			"See [image #1]" + note("- /a/a.png", "- /a/b.jpg", "- /a/book.pdf (book (copy).pdf)"),
			"[image 2] [file: book (copy).pdf] See [image 1]",
		},
		{
			"console numbers remain visible without activating the clipboard",
			"[image #1] what is circled here?" + note("- /h/sessions/s/assets/pasted-1.png"),
			"[image 1] what is circled here?",
		},
		{
			"numbering continues across prompts",
			"describe [image #2]" + note("- /a/pasted-2.png"),
			"describe [image 2]",
		},
		{
			"repeated marker leaves one unnamed picture",
			"[image #7] and [image #7]" + note("- /a/shared.png", "- /a/cat.png"),
			"[image 1] [image 7] and [image 7]",
		},
		{
			"pictures and a file sent from the web UI",
			"describe them" + note(
				"- /h/sessions/s/assets/pasted-1.png",
				"- /h/sessions/s/assets/shot_1.jpg (shot.jpg)",
				"- /h/sessions/s/assets/report.pdf",
			),
			"[image 1] [image 2] [file: report.pdf] describe them",
		},
		{
			"a picture alone",
			note("- /h/sessions/s/assets/photo.webp"),
			"[image 1]",
		},
		{
			"literal parentheses and disambiguated names",
			"hello" + note("- /a/photo (1)", "- /a/photo (1)_1 (photo (1))", "- /a/notes (final (copy))", "- /a/README_1 (README)"),
			"[file: photo (1)] [file: photo (1)] [file: notes (final (copy))] [file: README] hello",
		},
		{
			"no files",
			"just text",
			"just text",
		},
	}
	for _, c := range cases {
		got := UserMessageText(c.content)
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		// A surface may apply it to text a replay already rendered.
		if again := UserMessageText(got); again != got {
			t.Errorf("%s: applied twice it gave %q", c.name, again)
		}
	}
	// The digest a model reads keeps the plain display text.
	if got := UserMessageDisplayText("describe them" + note("- /a/pasted-1.png")); got != "describe them" {
		t.Errorf("UserMessageDisplayText changed: %q", got)
	}
}

func TestUserMessageTextOnlyNamesCompleteTopLevelAssetNotes(t *testing.T) {
	note := "<foxxycode_session_assets>\n- /a/report.pdf\n</foxxycode_session_assets>"
	txt := "@doc.md\n" + mention.Attachment{Path: "doc.md", Body: note}.XML()
	if got := UserMessageText(txt); got != "@doc.md" {
		t.Fatalf("from CDATA: %q", got)
	}
	if got := UserMessageText(txt + "\n" + note); got != "[file: report.pdf] @doc.md" {
		t.Fatalf("with an uploaded file: %q", got)
	}
	if got := attachmentPlaceholders("<foxxycode_session_assets>\n- /a/report.pdf", "", nil); len(got) != 0 {
		t.Fatalf("incomplete note: %q", got)
	}
}
