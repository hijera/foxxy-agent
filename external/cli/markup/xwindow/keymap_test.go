//go:build cli

package xwindow

import (
	"testing"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	"github.com/EvilFreelancer/coddy-agent/external/cli/markup"
)

func TestKeymapTypesBothGroupsAndBothCases(t *testing.T) {
	const group2 = 1 << 13
	k := &keymap{min: 10, per: 4, syms: []xproto.Keysym{
		'a', 'A', 0x6c6, 0x6e6, // a A ф Ф
		keysymReturn, 0, 0, 0,
		'2', '@', 0, 0, // no second group: types the first
		0xff1b, 0, 0, 0,
		0x6a3, 0x6b3, 0, 0, // ё Ё
		0x6d1, 0x6f1, 'z', 'Z', // я Я | z Z: a layout list that starts with Russian
	}}
	cases := []struct {
		code  xproto.Keycode
		state uint16
		want  markup.Key
	}{
		{10, 0, markup.Key{Rune: 'a', Base: 'a'}},
		{10, xproto.ModMaskShift, markup.Key{Rune: 'A', Base: 'a'}},
		{10, xproto.ModMaskLock, markup.Key{Rune: 'A', Base: 'a'}},
		{10, xproto.ModMaskLock | xproto.ModMaskShift, markup.Key{Rune: 'a', Base: 'a'}},
		{10, group2, markup.Key{Rune: 'ф', Base: 'a'}},
		{10, group2 | xproto.ModMaskShift, markup.Key{Rune: 'Ф', Base: 'a'}},
		{10, xproto.ModMaskControl, markup.Key{Rune: 'a', Ctrl: true, Base: 'a'}},
		{10, xproto.ModMaskControl | xproto.ModMaskShift, markup.Key{Rune: 'a', Ctrl: true, Base: 'a'}},
		{11, 0, markup.Key{Name: "enter"}},
		{12, group2, markup.Key{Rune: '2', Base: '2'}},
		{12, group2 | xproto.ModMaskShift, markup.Key{Rune: '@', Base: '2'}},
		{13, 0, markup.Key{Name: "escape"}},
		{14, 0, markup.Key{Rune: 'ё', Base: 'ё'}},
		{14, xproto.ModMaskShift, markup.Key{Rune: 'Ё', Base: 'ё'}},
		{15, xproto.ModMaskControl, markup.Key{Rune: 'я', Ctrl: true, Base: 'z'}},
		{15, group2, markup.Key{Rune: 'z', Base: 'z'}},
	}
	for _, c := range cases {
		got, ok := k.key(c.code, c.state)
		if !ok || got != c.want {
			t.Errorf("key %d state %#x = %+v %v, want %+v", c.code, c.state, got, ok, c.want)
		}
	}
	if _, ok := k.key(9, 0); ok {
		t.Error("a keycode below the mapping typed something")
	}
}

func TestKeysymRune(t *testing.T) {
	for sym, want := range map[xproto.Keysym]rune{
		'q':        'q',
		0xe9:       'é',
		0x6c1:      'а',
		0x6ff:      'Ъ',
		0x6b0:      '№',
		0x01000416: 'Ж',
		0x0100263a: '☺',
		0xffe1:     0, // Shift_L types nothing
	} {
		if got := keysymRune(sym); got != want {
			t.Errorf("keysym %#x = %q, want %q", sym, got, want)
		}
	}
}

// Model a two-group GetMap reply. Only the second group has a third
// and fourth level, selected with Mod3 here instead of the usual Mod5.
func TestLevelThreeFollowsModifierMap(t *testing.T) {
	reply := make([]byte, 40)
	xgb.Put16(reply[12:], 3)
	reply[15], reply[17], reply[20] = 2, 10, 1
	xgb.Put16(reply[18:], 8)
	const altGr = xproto.ModMask3
	const shifted = altGr | xproto.ModMaskShift
	reply = append(reply,
		1, 1, 0, 0, 2, 0, 0, 0,
		shifted, shifted, 0, 0, 4, 2, 1, 0,
		1, altGr, 2, altGr, 0, 0, 0, 0,
		1, shifted, 3, shifted, 0, 0, 0, 0,
		0, 0, 0, 0, 0, 0, 0, 0, // preserve masks
		0, 1, 0, 0, 2, 4, 0, 0, // two groups, four levels each
	)
	xgb.Put16(reply[len(reply)-2:], 8)
	for _, sym := range []uint32{'q', 'Q', 0, 0, 'q', 'Q', '@', '#'} {
		var b [4]byte
		xgb.Put32(b[:], sym)
		reply = append(reply, b[:]...)
	}
	for i := range reply {
		if parseXKBMap(reply[:i]) != nil {
			t.Fatalf("accepted truncated reply of %d bytes", i)
		}
	}
	k := parseXKBMap(reply)
	const group2 = 1 << 13
	for state, want := range map[uint16]rune{altGr: 'q', group2 | xproto.ModMask5: 'q', group2 | altGr: '@', group2 | shifted: '#'} {
		if got, ok := k.key(10, state); !ok || got.Rune != want {
			t.Errorf("state %d typed %q, want %q", state, got.Rune, want)
		}
	}
}

func TestShortcutUsesThirdLayout(t *testing.T) {
	k := &keymap{min: 10, groups: make([][4]keyGroup, 1)}
	k.groups[0][0].syms = []xproto.Keysym{0x6d1, 0x6f1}
	k.groups[0][1].syms = []xproto.Keysym{0x6d1, 0x6f1}
	k.groups[0][2].syms = []xproto.Keysym{'z', 'Z'}
	key, ok := k.key(10, xproto.ModMaskControl)
	if !ok || key.Base != 'z' {
		t.Errorf("Ctrl+Z with third group Latin: %+v", key)
	}
}

func TestNumericPadUsesXKBLevel(t *testing.T) {
	k := &keymap{min: 10, groups: make([][4]keyGroup, 1)}
	g := &k.groups[0][0]
	g.mask = xproto.ModMask2 | xproto.ModMaskShift
	g.levels = map[byte]byte{xproto.ModMask2: 1}
	g.syms = []xproto.Keysym{0xff95, 0xffb7}
	key, ok := k.key(10, xproto.ModMask2)
	if !ok || key.Rune != '7' {
		t.Errorf("NumLock keypad 7: ok=%v key=%+v", ok, key)
	}
}

func TestExplicitLayoutLevelsPreserveCase(t *testing.T) {
	k := &keymap{min: 10, per: 2, syms: []xproto.Keysym{0x01000131, 'I'}}
	got, ok := k.key(10, xproto.ModMaskShift|xproto.ModMaskLock)
	if !ok || got.Rune != 'ı' {
		t.Errorf("core Shift+Caps = %q, want ı", got.Rune)
	}
	k.groups = make([][4]keyGroup, 1)
	k.groups[0][0] = keyGroup{keyType: keyType{mask: xproto.ModMask5, levels: map[byte]byte{xproto.ModMask5: 2}}, syms: []xproto.Keysym{'q', 'Q', 'Æ'}}
	got, ok = k.key(10, xproto.ModMask5)
	if !ok || got.Rune != 'Æ' {
		t.Errorf("XKB AltGr = %q, want Æ", got.Rune)
	}
}
