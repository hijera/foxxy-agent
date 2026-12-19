//go:build http

package httpserver

import (
	"encoding/json"
	"testing"
)

func TestIDESnapshotIDFromHTTP(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{raw: `{"ideSnapshotId":"request-123"}`, want: "request-123"},
		{raw: `{"ideSnapshotId":"  "}`, want: ""},
		{raw: `{}`, want: ""},
		{raw: `not-json`, want: ""},
	} {
		if got := ideSnapshotIDFromHTTP(json.RawMessage(tc.raw)); got != tc.want {
			t.Errorf("ideSnapshotIDFromHTTP(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
