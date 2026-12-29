//go:build cli

// Package xdisplay owns the socket so cancellation can interrupt both X
// setup and synchronous replies, before an event loop is available.
package xdisplay

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/EvilFreelancer/coddy-agent/external/cli/xutil"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

const setupTimeout = 10 * time.Second

// Open returns a display and the cleanup that unregisters its cancellation
// callback. Only setup has a fixed deadline. Editing can take as long as needed.
func Open(ctx context.Context, display string) (*xutil.Conn, func(), error) {
	if display == "" {
		return nil, nil, xutil.ErrNoDisplay
	}
	i := strings.LastIndexByte(display, ':')
	if i < 0 {
		return nil, nil, errors.New("bad X display")
	}
	host := display[:i]
	number, screenName, _ := strings.Cut(display[i+1:], ".")
	n, err := strconv.ParseUint(number, 10, 16)
	if err != nil {
		return nil, nil, errors.New("bad X display number")
	}
	var screen uint64
	if screenName != "" {
		screen, err = strconv.ParseUint(screenName, 10, 16)
		if err != nil {
			return nil, nil, errors.New("bad X screen")
		}
	}
	network, addr := "unix", "/tmp/.X11-unix/X"+number
	switch {
	case strings.HasPrefix(host, "/"):
		addr, host = host+":"+number, ""
	case host == "" || host == "unix" || host == "unix/":
		host = ""
	default:
		network = "tcp"
		if proto, h, ok := strings.Cut(host, "/"); ok {
			network, host = proto, h
		}
		host = strings.Trim(host, "[]")
		addr = net.JoinHostPort(host, strconv.Itoa(6000+int(n)))
	}
	dialer := net.Dialer{Timeout: setupTimeout}
	raw, err := dialer.DialContext(ctx, network, addr)
	if err != nil {
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	cleanup := func() { stop(); _ = raw.Close() }
	if err = raw.SetDeadline(time.Now().Add(setupTimeout)); err != nil {
		cleanup()
		return nil, nil, err
	}
	// xgb's network constructor has no DISPLAY to look up in Xauthority.
	// Match TCP records to the actual peer, including when DISPLAY is a
	// DNS name with several addresses. Never resolve it a second time.
	if peer, ok := raw.RemoteAddr().(*net.TCPAddr); ok {
		host = peer.IP.String()
	}
	xgb.Logger.SetOutput(io.Discard)
	c, err := xgb.NewConnNetWithCookieHex(raw, cookie(host, number))
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	c.DisplayNumber, c.DefaultScreen = int(n), int(screen)
	setup := xproto.Setup(c)
	if setup == nil || int(screen) >= len(setup.Roots) {
		cleanup()
		return nil, nil, errors.New("the X server has no such screen")
	}
	if err = raw.SetDeadline(time.Time{}); err != nil {
		cleanup()
		return nil, nil, err
	}
	return &xutil.Conn{Conn: c, Setup: setup, Screen: &setup.Roots[screen]}, cleanup, nil
}

// cookie reads length-prefixed Xauthority records. A display without a
// matching record (for example Xvfb) can allow unauthenticated clients.
func cookie(host, display string) string {
	ip := net.ParseIP(host)
	if host == "" || host == "localhost" || ip.IsLoopback() {
		host, _ = os.Hostname()
	}
	path := os.Getenv("XAUTHORITY")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		path = filepath.Join(home, ".Xauthority")
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReader(f)
	var fallback string
	var localMatch bool
	for {
		var family uint16
		if binary.Read(r, binary.BigEndian, &family) != nil {
			return fallback
		}
		var fields [4][]byte
		for i := range fields {
			var size uint16
			if binary.Read(r, binary.BigEndian, &size) != nil {
				return fallback
			}
			fields[i] = make([]byte, size)
			if _, err := io.ReadFull(r, fields[i]); err != nil {
				return fallback
			}
		}
		const internet, internet6, local, wild = 0, 6, 256, 65535
		if (len(fields[1]) != 0 && string(fields[1]) != display) ||
			string(fields[2]) != "MIT-MAGIC-COOKIE-1" || len(fields[3]) != 16 {
			continue
		}
		addr := net.IP(fields[0])
		switch {
		case ip != nil && addr.Equal(ip) && ((family == internet && len(addr) == net.IPv4len) ||
			(family == internet6 && len(addr) == net.IPv6len && ip.To4() == nil)):
			return hex.EncodeToString(fields[3])
		case family == local && (ip == nil || ip.IsLoopback()) && string(fields[0]) == host:
			if ip == nil {
				return hex.EncodeToString(fields[3])
			}
			// Loopback can use the local cookie if no exact TCP entry follows.
			if !localMatch {
				fallback = hex.EncodeToString(fields[3])
				localMatch = true
			}
		case family == wild && fallback == "":
			fallback = hex.EncodeToString(fields[3])
		}
	}
}
