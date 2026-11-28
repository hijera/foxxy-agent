//go:build http

package httpserver

import (
	"net/http"
	"strings"
)

// WorkspaceHeader selects the client workspace when one server hosts several
// editor windows. A session header still wins for requests about an existing
// session; this header supplies the default when there is no session yet.
const WorkspaceHeader = "X-FoxxyCode-Workspace"

func (s *Server) requestDefaultCWD(r *http.Request) string {
	if cwd := strings.TrimSpace(r.Header.Get(WorkspaceHeader)); cwd != "" {
		return cwd
	}
	return s.sessionDefaultCWD()
}

// requestIDECWD keeps unscoped clients in the legacy bucket. Scoped readers
// fall back to it, so an older editor still works with a dedicated backend.
func (s *Server) requestIDECWD(r *http.Request) string {
	if strings.TrimSpace(r.Header.Get(WorkspaceHeader)) == "" {
		return ""
	}
	return s.requestDefaultCWD(r)
}
