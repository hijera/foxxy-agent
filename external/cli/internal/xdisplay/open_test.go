//go:build cli

package xdisplay

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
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
