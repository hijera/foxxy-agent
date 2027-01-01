//go:build cli

package xdisplay

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestCookieUsesTheRequestedDisplayAndHost(t *testing.T) {
	var records bytes.Buffer
	add := func(host, display, data string) {
		records.Write(binary.BigEndian.AppendUint16(nil, 256))
		for _, field := range []string{host, display, "MIT-MAGIC-COOKIE-1", data} {
			records.Write(binary.BigEndian.AppendUint16(nil, uint16(len(field))))
			records.WriteString(field)
		}
	}
	const want = "0123456789abcdef"
	add("other", "20", "wrong-host-00000")
	add("local", "19", "wrong-screen-000")
	add("local", "20", want)
	path := filepath.Join(t.TempDir(), "authority")
	if err := os.WriteFile(path, records.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XAUTHORITY", path)
	if cookie("local", "20") != hex.EncodeToString([]byte(want)) || cookie("local", "10") != "" {
		t.Fatal("matched the wrong authority record")
	}
}

func TestCookieMatchesPeerAddressFamilyAndDisplay(t *testing.T) {
	var records bytes.Buffer
	add := func(family uint16, address net.IP, display, data string) {
		records.Write(binary.BigEndian.AppendUint16(nil, family))
		for _, field := range []string{string(address), display, "MIT-MAGIC-COOKIE-1", data} {
			records.Write(binary.BigEndian.AppendUint16(nil, uint16(len(field))))
			records.WriteString(field)
		}
	}
	v4, v6 := net.ParseIP("192.0.2.10").To4(), net.ParseIP("2001:db8::1")
	const want4, want6 = "0123456789abcdef", "fedcba9876543210"
	add(6, v4, "0", want6)
	add(0, v6, "0", want4)
	add(0, v4, "2", want6)
	add(0, v4, "0", want4)
	add(6, v6, "0", want6)
	path := filepath.Join(t.TempDir(), "authority")
	if err := os.WriteFile(path, records.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XAUTHORITY", path)
	for host, want := range map[string]string{"192.0.2.10": want4, "2001:db8::1": want6, "192.0.2.11": "", "2001:db8::2": ""} {
		if got := cookie(host, "0"); got != hex.EncodeToString([]byte(want)) {
			t.Errorf("wrong authority for %s", host)
		}
	}
}

func TestLoopbackPeerChoice(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	var records bytes.Buffer
	add := func(family uint16, address, data string) {
		records.Write(binary.BigEndian.AppendUint16(nil, family))
		for _, field := range []string{address, "0", "MIT-MAGIC-COOKIE-1", data} {
			records.Write(binary.BigEndian.AppendUint16(nil, uint16(len(field))))
			records.WriteString(field)
		}
	}
	unix, tcp := "local-synthetic!", "tcp-synthetic!!!"
	add(256, host, unix)
	add(0, string(net.ParseIP("127.0.0.1").To4()), tcp)
	p := filepath.Join(t.TempDir(), "authority")
	if err := os.WriteFile(p, records.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XAUTHORITY", p)
	if cookie("", "0") != hex.EncodeToString([]byte(unix)) {
		t.Fatal("wrong local choice")
	}
	if cookie("127.0.0.1", "0") != hex.EncodeToString([]byte(tcp)) {
		t.Fatalf("exact loopback record ignored, local selected=%t", cookie("127.0.0.1", "0") == hex.EncodeToString([]byte(unix)))
	}
}
