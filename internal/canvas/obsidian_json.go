package canvas

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Obsidian saves a .canvas file with a stringify of its own (Xb and Yb of its
// app bundle, read from version 1.14.4), and a file FoxxyCode writes follows it to
// the byte, so neither side's save shows in a diff as the other's formatting:
//
//   - a value that is not an object (a string, a number, a boolean) is
//     JSON.stringify'd; null counts as an object, as typeof says in
//     JavaScript;
//   - an array whose elements are all such values, and an object whose
//     values all are, go on one line as JSON.stringify writes them;
//   - any other array or object is written one element or key per line,
//     each line indented by one more tab, a comma after every element but
//     the last;
//   - the lines are joined with "\n", with no newline after the last.

const maxCanvasDepth = 128

var errFormattedSize = fmt.Errorf("the canvas file would exceed %d MB", maxDocumentBytes>>20)

// obsidianStringify walks validated JSON without decoding each nested value
// again at every level. Look ahead only to the first child container, null or
// closing delimiter to decide whether to indent the current container.
func obsidianStringify(raw json.RawMessage) ([]byte, error) {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return nil, err
	}
	src := compact.Bytes()
	var out bytes.Buffer
	var spread [maxCanvasDepth]bool
	var tabs [maxCanvasDepth + 1]byte
	tabs[0] = '\n'
	for i := 1; i < len(tabs); i++ {
		tabs[i] = '\t'
	}
	depth := 0
	for i := 0; i < len(src); i++ {
		c := src[i]
		var before, after []byte
		value := src[i : i+1]
		switch c {
		case '{', '[':
			if depth >= maxCanvasDepth {
				return nil, errors.New("canvas JSON nesting limit exceeded")
			}
			spread[depth] = spreadContainer(src[i+1:])
			depth++
			if spread[depth-1] {
				after = tabs[:depth+1]
			}
		case '}', ']':
			depth--
			if spread[depth] {
				before = tabs[:depth+1]
			}
		case ',':
			if spread[depth-1] {
				after = tabs[:depth+1]
			}
		case '"':
			end := stringEnd(src, i)
			value = src[i:end]
			if bytes.IndexByte(value, '\\') >= 0 {
				var s string
				if err := json.Unmarshal(value, &s); err != nil {
					return nil, err
				}
				// encoding/json substitutes U+FFFD for lone UTF-16
				// surrogates. Keep the validated token when decoding
				// could have discarded an extension's original value.
				if !strings.ContainsRune(s, utf8.RuneError) {
					encoded, err := encodeJSON(s)
					if err != nil {
						return nil, err
					}
					value = encoded
				}
			}
			i = end - 1
		}
		if out.Len()+len(before)+len(value)+len(after) > maxDocumentBytes {
			return nil, errFormattedSize
		}
		out.Write(before)
		out.Write(value)
		out.Write(after)
	}
	return out.Bytes(), nil
}

// stringEnd returns the byte after a quoted string in already valid JSON.
func stringEnd(src []byte, start int) int {
	for i := start + 1; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(src)
}

func spreadContainer(src []byte) bool {
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '"':
			i = stringEnd(src, i) - 1
		case '{', '[', 'n': // null is an object in JavaScript
			return true
		case '}', ']':
			return false
		}
	}
	return false
}

// geometryKeys are what Obsidian's node getData writes after the other keys
// of a node, its colour after them.
var geometryKeys = []string{"x", "y", "width", "height"}

// groupOwnKeys are the fields a group node's getData writes after the
// geometry and the colour: its setData takes them out of the node's other
// keys (a text, file or link node keeps its text, file, subpath or url among
// them).
var groupOwnKeys = []string{"label", "background"}

// obsidianOrder puts the keys of a node FoxxyCode wrote in the order Obsidian's
// getData gives a node it changed (read from version 1.14.4): every other key
// in its order, then x, y, width and height, then color, then a group's label
// and background. A node FoxxyCode did not touch keeps its order, as Obsidian
// keeps one it did not change.
func (o *object) obsidianOrder() {
	var own []string
	if o.str("type") == NodeGroup {
		own = groupOwnKeys
	}
	in := func(k string, list []string) bool {
		for _, x := range list {
			if k == x {
				return true
			}
		}
		return false
	}
	var out object
	for _, m := range *o {
		if m.Key != "color" && !in(m.Key, geometryKeys) && !in(m.Key, own) {
			out = append(out, m)
		}
	}
	for _, k := range append(append(append([]string{}, geometryKeys...), "color"), own...) {
		if v, ok := o.get(k); ok {
			out = append(out, member{Key: k, Value: v})
		}
	}
	*o = out
}
