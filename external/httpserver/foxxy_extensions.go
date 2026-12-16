//go:build http

package httpserver

// registerFoxxyExtensions keeps fork-only routes out of the shared Coddy route
// table. They use the same mux, authentication and request limits as the core.
func (s *Server) registerFoxxyExtensions() {
	s.registerProjectRoutes()
	s.registerOnboardingRoutes()
	s.mux.HandleFunc("POST /foxxycode/workspace/relativize", s.foxxycodeWorkspaceRelativizePost)
	s.mux.HandleFunc("POST /foxxycode/completion", s.foxxycodeCompletionPost)
	s.mux.HandleFunc("GET /foxxycode/completion/config", s.foxxycodeCompletionConfigGet)
	s.mux.HandleFunc("GET /foxxycode/completion/stats", s.foxxycodeCompletionStatsGet)
	s.mux.HandleFunc("POST /foxxycode/completion/feedback", s.foxxycodeCompletionFeedbackPost)
	s.mux.HandleFunc("GET /foxxycode/sessions/{id}/export", s.foxxycodeSessionExportGet)
	s.mux.HandleFunc("POST /foxxycode/sessions/{id}/export/file", s.foxxycodeSessionExportFilePost)
	s.mux.HandleFunc("GET /foxxycode/sessions/{id}/debug", s.foxxycodeSessionDebugGet)
	s.mux.HandleFunc("POST /foxxycode/stream-tickets", s.foxxycodeStreamTicketPost)
	s.registerIDERoutes()
}
