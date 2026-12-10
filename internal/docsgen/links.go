package docsgen

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/docs"
)

// Problem is one finding of a check: the file it concerns and what is wrong.
type Problem struct {
	File    string
	Message string
}

func (p Problem) String() string { return p.File + ": " + p.Message }

// linkRE matches markdown links and images "](target)", reference-style
// definitions "[name]: target" and HTML "src=" or "href=" attributes. Only
// the target is captured.
var linkRE = regexp.MustCompile(`(?m)\]\(<([^>\n]+)>|(?:\]\(|(?:src|href)=")([^)"\s]+)[)"]|^\[[^\]\n]+\]:[ \t]+(?:<([^>\n]+)>|(\S+))`)

// htmlAnchorRE matches an explicit <a id="..."> or <a name="..."> target.
var htmlAnchorRE = regexp.MustCompile(`<a\s+(?:id|name)="([^"]+)"`)

// inlineCodeRE strips inline code spans for the same reason.
var inlineCodeRE = regexp.MustCompile("`[^`\n]*`")

func outsideFencedMarkdown(data string) string {
	lines := strings.Split(data, "\n")
	var f docs.Fence
	for i, line := range lines {
		if f.Step(line) {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

// CheckLinks verifies that every relative link and image in the given
// markdown files (paths relative to root) points at an existing file, and
// that a "#fragment" on a markdown target names a heading of that file.
// Absolute URLs and mailto: are not checked.
func CheckLinks(root string, files []string) []Problem {
	return CheckLinksIn(root, files, func(rel string) (string, error) {
		data, err := readFile(filepath.Join(root, rel))
		return string(data), err
	})
}

// CheckLinksIn is CheckLinks over the text read gives for each file: a run
// checks the links of the pages as it leaves them (a translation's links made
// right for its folder), not as the disk holds them before it writes. The
// headings a fragment names are read from the disk: a run moves no heading.
func CheckLinksIn(root string, files []string, read func(rel string) (string, error)) []Problem {
	return checkLinks(files, read, func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, rel))
		return err == nil
	})
}

func checkLinks(files []string, read func(string) (string, error), exists func(string) bool) []Problem {
	var problems []Problem
	headings := map[string]map[string]bool{}
	anchors := func(rel string) map[string]bool {
		if headings[rel] == nil {
			data, _ := read(rel)
			headings[rel] = anchorsInMarkdown(data)
		}
		return headings[rel]
	}
	for _, rel := range files {
		data, err := read(rel)
		if err != nil {
			problems = append(problems, Problem{rel, err.Error()})
			continue
		}
		text := inlineCodeRE.ReplaceAllString(outsideFencedMarkdown(data), "")
		dir := filepath.Dir(rel)
		for _, m := range linkRE.FindAllStringSubmatch(text, -1) {
			target := m[1]
			if target == "" {
				target = m[2]
			}
			if target == "" {
				target = m[3]
			}
			if target == "" {
				target = m[4]
			}
			if strings.HasPrefix(target, "{{") || strings.HasPrefix(target, "<") {
				continue
			}
			if strings.HasPrefix(target, "#") {
				// A fragment of this very page.
				if !anchors(rel)[normalFragment(target[1:])] {
					problems = append(problems, Problem{rel, "link " + target + ": no heading with that anchor on this page"})
				}
				continue
			}
			if u, err := url.Parse(target); err == nil && u.Scheme != "" {
				continue
			}
			if strings.HasPrefix(target, "/") {
				continue // a route or an absolute path, not a file of the tree
			}
			path, frag, _ := strings.Cut(target, "#")
			path, _ = url.PathUnescape(path)
			dest := filepath.ToSlash(filepath.Join(dir, path))
			if !exists(dest) {
				problems = append(problems, Problem{rel, "broken link " + target})
				continue
			}
			if frag == "" || !strings.HasSuffix(strings.ToLower(path), ".md") {
				continue
			}
			if !anchors(dest)[normalFragment(frag)] {
				problems = append(problems, Problem{rel, fmt.Sprintf("link %s: no heading with anchor #%s in %s", target, frag, path)})
			}
		}
	}
	sort.Slice(problems, func(i, j int) bool { return problems[i].String() < problems[j].String() })
	return problems
}

// normalFragment is a link's fragment as anchors are written: percent-decoded
// (a Cyrillic anchor may be written either way) and lower-cased.
func normalFragment(frag string) string {
	if u, err := url.PathUnescape(frag); err == nil {
		frag = u
	}
	return strings.ToLower(frag)
}

// headingAnchors returns the GitHub-style anchors of every heading in a file,
// read the way the binary's documentation reader reads them (internal/docs),
// so an anchor this check accepts is one every reader finds.
func anchorsInMarkdown(data string) map[string]bool {
	out := map[string]bool{}
	for _, m := range htmlAnchorRE.FindAllStringSubmatch(outsideFencedMarkdown(data), -1) {
		out[strings.ToLower(m[1])] = true
	}
	for _, h := range docs.ParseHeadings(data) {
		out[h.Anchor] = true
	}
	return out
}

// Slug converts a heading to the anchor GitHub generates for it: inline
// markup removed, lower-cased, punctuation dropped, spaces turned into hyphens.
func Slug(heading string) string { return docs.Anchor(heading) }
