//go:build cli

package xwindow

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

func TestWindowSetupTimeoutAfterHandshake(t *testing.T) {
	t.Setenv("XAUTHORITY", filepath.Join(t.TempDir(), "empty"))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second))
	port := ln.Addr().(*net.TCPAddr).Port
	if port < 6000 {
		t.Skip("test needs a high port")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, _, err := edit(ctx, fmt.Sprintf("127.0.0.1:%d", port-6000), image.NewRGBA(image.Rect(0, 0, 8, 8)), time.Second)
		result <- err
	}()
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	var head [12]byte
	if _, err := io.ReadFull(c, head[:]); err != nil {
		t.Fatal(err)
	}
	n := xgb.Pad(int(xgb.Get16(head[6:]))) + xgb.Pad(int(xgb.Get16(head[8:])))
	if _, err := io.CopyN(io.Discard, c, int64(n)); err != nil {
		t.Fatal(err)
	}
	visual := xproto.VisualInfo{
		VisualId: 2, Class: xproto.VisualClassTrueColor,
		RedMask: 0xff0000, GreenMask: 0xff00, BlueMask: 0xff,
	}
	root := xproto.ScreenInfo{
		Root: 1, RootDepth: 24, RootVisual: 2, WidthInPixels: 1024, HeightInPixels: 768,
		AllowedDepthsLen: 1,
		AllowedDepths:    []xproto.DepthInfo{{Depth: 24, VisualsLen: 1, Visuals: []xproto.VisualInfo{visual}}},
	}
	setup := xproto.SetupInfo{
		Status: 1, ProtocolMajorVersion: 11,
		ResourceIdBase: 0x100000, ResourceIdMask: 0xfffff,
		MaximumRequestLength: 65535, MinKeycode: 8, MaxKeycode: 255,
		RootsLen: 1, Roots: []xproto.ScreenInfo{root},
		PixmapFormatsLen: 1, PixmapFormats: []xproto.Format{{Depth: 24, BitsPerPixel: 32, ScanlinePad: 32}},
	}
	raw := setup.Bytes()
	xgb.Put16(raw[6:], uint16((len(raw)-8)/4))
	if _, err := c.Write(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(c, head[:4]); err != nil {
		t.Fatal(err)
	}
	if head[0] != 98 {
		t.Fatalf("expected QueryExtension, got opcode %d", head[0])
	}
	select {
	case err := <-result:
		if !errors.Is(err, ErrOpen) {
			t.Fatalf("open: %v", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for an X11 reply after the handshake")
	}
}
