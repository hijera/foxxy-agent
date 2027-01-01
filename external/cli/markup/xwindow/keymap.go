//go:build cli

package xwindow

import (
	"io"
	"unicode"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	"github.com/EvilFreelancer/coddy-agent/external/cli/markup"
	"github.com/EvilFreelancer/coddy-agent/external/cli/xutil"
)

// XKB keeps the levels of each group separate. Without XKB we have
// only the core server's flattened keyboard mapping.
type keymap struct {
	min    xproto.Keycode
	per    int
	syms   []xproto.Keysym
	groups [][4]keyGroup
}

type keyType struct {
	mask   byte
	levels map[byte]byte
}

type keyGroup struct {
	keyType
	syms []xproto.Keysym
}

func loadKeymap(c *xutil.Conn) (*keymap, error) {
	if opcode := useXKB(c); opcode != 0 {
		// XkbGetMap on the core keyboard, requesting all key types
		// and key symbols. xgb does not generate bindings for XKB.
		buf := make([]byte, 28)
		buf[0], buf[1] = opcode, 8
		xgb.Put16(buf[2:], 7)
		xgb.Put16(buf[4:], 0x0100)
		xgb.Put16(buf[6:], 3)
		cookie := c.NewCookie(true, true)
		c.NewRequest(buf, cookie)
		if raw, err := cookie.Reply(); err == nil {
			if k := parseXKBMap(raw); k != nil {
				return k, nil
			}
		}
	}
	minK, maxK := c.Setup.MinKeycode, c.Setup.MaxKeycode
	r, err := xproto.GetKeyboardMapping(c.Conn, minK, byte(maxK-minK+1)).Reply()
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, io.ErrUnexpectedEOF
	}
	return &keymap{min: minK, per: int(r.KeysymsPerKeycode), syms: r.Keysyms}, nil
}

// parseXKBMap reads the two requested lists in the XkbGetMap reply.
// A core mapping loses the group of an extra level (for example the
// German @ appears in the same slot for both "us,de" and "de,us").
// Return nil on an incomplete reply so the core mapping still works.
func parseXKBMap(raw []byte) *keymap {
	if len(raw) < 40 || xgb.Get16(raw[12:]) != 3 || raw[14] != 0 || xgb.Get16(raw[18:]) == 0 || raw[20] == 0 {
		return nil
	}
	types := make([]keyType, int(raw[15]))
	k := &keymap{min: xproto.Keycode(raw[17]), groups: make([][4]keyGroup, int(raw[20]))}
	data := raw[40:]
	for i := range types {
		if len(data) < 8 {
			return nil
		}
		n := int(data[5])
		size := 8 + 8*n
		if data[6] != 0 { // optional preserve masks
			size += 4 * n
		}
		if len(data) < size {
			return nil
		}
		t := keyType{mask: data[0], levels: make(map[byte]byte, n)}
		for j := 0; j < n; j++ {
			entry := data[8+8*j:]
			if entry[0] != 0 {
				t.levels[entry[1]] = entry[2]
			}
		}
		types[i] = t
		data = data[size:]
	}
	for i := range k.groups {
		if len(data) < 8 {
			return nil
		}
		groups, width, n := int(data[4]&15), int(data[5]), int(xgb.Get16(data[6:]))
		if groups > 4 || n != groups*width || len(data) < 8+4*n {
			return nil
		}
		for group := 0; group < groups; group++ {
			index := int(data[group])
			if index >= len(types) {
				return nil
			}
			syms := make([]xproto.Keysym, width)
			for level := range syms {
				syms[level] = xproto.Keysym(xgb.Get32(data[8+4*(group*width+level):]))
			}
			k.groups[i][group] = keyGroup{keyType: types[index], syms: syms}
		}
		data = data[8+4*n:]
	}
	return k
}

// useXKB tells the server this client understands XKB state, so core key
// events carry the keyboard group. Without the extension the first group
// is all there is.
func useXKB(c *xutil.Conn) byte {
	ext, err := xproto.QueryExtension(c.Conn, uint16(len("XKEYBOARD")), "XKEYBOARD").Reply()
	if err != nil || ext == nil || !ext.Present {
		return 0
	}
	// XkbUseExtension: major opcode, minor 0, length 2, wanted version 1.0.
	buf := make([]byte, 8)
	buf[0] = ext.MajorOpcode
	buf[1] = 0
	xgb.Put16(buf[2:], 2)
	xgb.Put16(buf[4:], 1)
	xgb.Put16(buf[6:], 0)
	cookie := c.NewCookie(true, true)
	c.NewRequest(buf, cookie)
	reply, err := cookie.Reply()
	if err != nil || len(reply) < 2 || reply[1] == 0 {
		return 0
	}
	return ext.MajorOpcode
}

const (
	keysymReturn    = 0xff0d
	keysymKPEnter   = 0xff8d
	keysymEscape    = 0xff1b
	keysymBackSpace = 0xff08
)

// key turns a press of code with the given state into an editor key; ok is
// false for a key that types nothing the editor uses (a modifier alone).
func (k *keymap) key(code xproto.Keycode, state uint16) (markup.Key, bool) {
	if k == nil || code < k.min {
		return markup.Key{}, false
	}
	row := int(code - k.min)
	if k.groups != nil && row >= len(k.groups) {
		return markup.Key{}, false
	}
	at := func(group, level int) xproto.Keysym {
		if k.groups != nil {
			syms := k.groups[row][group].syms
			if level >= len(syms) {
				return 0
			}
			return syms[level]
		}
		base := row * k.per
		i := group*2 + level
		if i >= k.per || base+i >= len(k.syms) {
			return 0
		}
		return k.syms[base+i]
	}
	group := int(state>>13) & 3
	if (k.groups == nil && group > 1) || (at(group, 0) == 0 && at(group, 1) == 0) {
		group = 0
	}
	ctrl := state&xproto.ModMaskControl != 0
	var sym xproto.Keysym
	var singleCase, shift bool
	if k.groups != nil {
		// XKB's key type already maps Shift, Lock and level selectors.
		// An unmatched combination selects level zero.
		g := k.groups[row][group]
		sym = at(group, int(g.levels[byte(state)&g.mask]))
	} else {
		lower, upper := at(group, 0), at(group, 1)
		if state&xproto.ModMask5 != 0 && at(group, 4) != 0 {
			lower, upper = at(group, 4), at(group, 5)
		}
		shift = state&xproto.ModMaskShift != 0
		if state&xproto.ModMaskLock != 0 && unicode.IsLetter(keysymRune(lower)) {
			shift = !shift
		}
		singleCase = upper == 0
		sym = lower
		if shift && !singleCase {
			sym = upper
		}
	}
	switch sym {
	case keysymReturn, keysymKPEnter:
		return markup.Key{Name: "enter", Ctrl: ctrl}, true
	case keysymEscape:
		return markup.Key{Name: "escape", Ctrl: ctrl}, true
	case keysymBackSpace:
		return markup.Key{Name: "backspace", Ctrl: ctrl}, true
	}
	r := keysymRune(sym)
	if r == 0 {
		return markup.Key{}, false
	}
	groups := 2 // The core map stores AltGr levels after the two group pairs.
	if k.groups != nil {
		groups = len(k.groups[row])
	}
	plain := shortcutRune(at, groups)
	// Only synthesize a missing case in a single-symbol core mapping.
	if singleCase && unicode.IsLetter(r) {
		if shift {
			r = unicode.ToUpper(r)
		} else {
			r = unicode.ToLower(r)
		}
	}
	if ctrl {
		r = unicode.ToLower(r)
	}
	return markup.Key{Rune: r, Ctrl: ctrl, Base: plain}, true
}

// shortcutRune is the letter a key stands for as a shortcut: the first Latin
// letter its groups type unshifted, so a layout list that starts with Russian
// still finds p, r or z; else whatever the first group types.
func shortcutRune(at func(group, level int) xproto.Keysym, groups int) rune {
	for g := 0; g < groups; g++ {
		if r := keysymRune(at(g, 0)); r < unicode.MaxASCII && unicode.IsLetter(r) {
			return r
		}
	}
	return keysymRune(at(0, 0))
}

// keysymRune is the character a keysym types: Latin-1 keysyms are their
// code points, Unicode keysyms carry theirs above 0x01000000, and the
// legacy Cyrillic block is looked up.
func keysymRune(sym xproto.Keysym) rune {
	switch {
	case sym >= 0xffb0 && sym <= 0xffb9: // KP_0 through KP_9
		return '0' + rune(sym-0xffb0)
	case sym >= 0x20 && sym <= 0x7e, sym >= 0xa0 && sym <= 0xff:
		return rune(sym)
	case sym >= 0x01000100 && sym <= 0x0110ffff:
		return rune(sym - 0x01000000)
	case sym >= 0x6a1 && sym <= 0x6ff:
		return cyrillic[sym-0x6a1]
	}
	return 0
}

// cyrillic maps the keysyms 0x6a1 to 0x6ff (X11 keysymdef.h) to Unicode.
var cyrillic = [...]rune{
	// 0x6a1 - 0x6af
	'ђ', 'ѓ', 'ё', 'є', 'ѕ', 'і', 'ї', 'ј', 'љ', 'њ', 'ћ', 'ќ', 'ґ', 'ў', 'џ',
	// 0x6b0 - 0x6bf
	'№', 'Ђ', 'Ѓ', 'Ё', 'Є', 'Ѕ', 'І', 'Ї', 'Ј', 'Љ', 'Њ', 'Ћ', 'Ќ', 'Ґ', 'Ў', 'Џ',
	// 0x6c0 - 0x6df
	'ю', 'а', 'б', 'ц', 'д', 'е', 'ф', 'г', 'х', 'и', 'й', 'к', 'л', 'м', 'н', 'о',
	'п', 'я', 'р', 'с', 'т', 'у', 'ж', 'в', 'ь', 'ы', 'з', 'ш', 'э', 'щ', 'ч', 'ъ',
	// 0x6e0 - 0x6ff
	'Ю', 'А', 'Б', 'Ц', 'Д', 'Е', 'Ф', 'Г', 'Х', 'И', 'Й', 'К', 'Л', 'М', 'Н', 'О',
	'П', 'Я', 'Р', 'С', 'Т', 'У', 'Ж', 'В', 'Ь', 'Ы', 'З', 'Ш', 'Э', 'Щ', 'Ч', 'Ъ',
}
