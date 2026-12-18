//go:build http

package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/permission"
	"github.com/hijera/foxxycode-agent/internal/plans"
	"github.com/hijera/foxxycode-agent/internal/session"
)

type planRunNoopSender struct{}

func (planRunNoopSender) SendSessionUpdate(string, interface{}) error { return nil }

// RequestPermission approves the run's prompts, except a forced one (a hook's
// ask, a command the safety check did not clear): a plan run has nobody to
// show it to.
func (planRunNoopSender) RequestPermission(_ context.Context, params acp.PermissionRequestParams) (*acp.PermissionResult, error) {
	if params.Forced {
		return &acp.PermissionResult{Outcome: permission.OutcomeCancelled, OptionID: permission.OptionReject}, nil
	}
	return &acp.PermissionResult{Outcome: "allow"}, nil
}

func (planRunNoopSender) RequestQuestion(context.Context, acp.QuestionRequestParams) (*acp.QuestionResult, error) {
	return &acp.QuestionResult{}, nil
}

func (s *Server) registerDesignPlanRoutes() {
	s.mux.HandleFunc("GET /foxxycode/sessions/{id}/plans", s.foxxycodeDesignPlansList)
	s.mux.HandleFunc("POST /foxxycode/sessions/{id}/plans", s.foxxycodeDesignPlansCreate)
	s.mux.HandleFunc("GET /foxxycode/sessions/{id}/plans/{slug}", s.foxxycodeDesignPlanGet)
	s.mux.HandleFunc("PUT /foxxycode/sessions/{id}/plans/{slug}", s.foxxycodeDesignPlanPut)
	s.mux.HandleFunc("PATCH /foxxycode/sessions/{id}/plans/{slug}", s.foxxycodeDesignPlanPatch)
	s.mux.HandleFunc("DELETE /foxxycode/sessions/{id}/plans/{slug}", s.foxxycodeDesignPlanDelete)
	s.mux.HandleFunc("POST /foxxycode/sessions/{id}/plans/{slug}/open-in-ide", s.foxxycodeDesignPlanOpenInIDE)
}

// foxxycodeDesignPlanOpenInIDE asks a connected editor plugin to open the plan file
// in its own editor ("Show in IDE" on the plan card). The path is resolved here from
// the session bundle rather than accepted from the caller, so this route cannot be
// used to open arbitrary files in the user's IDE.
func (s *Server) foxxycodeDesignPlanOpenInIDE(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	slug := strings.TrimSpace(r.PathValue("slug"))
	st := s.foxxycodeEnsureLoaded(w, r, id)
	if st == nil {
		return
	}
	sd := strings.TrimSpace(st.GetPersistedSessionDir())
	if sd == "" {
		http.Error(w, `{"error":{"message":"session not persisted"}}`, http.StatusBadRequest)
		return
	}
	// Read validates the slug and reports ErrNotFound for a plan that is not on disk,
	// so a stale card cannot make the IDE open a path that no longer exists.
	if _, err := plans.Read(sd, slug); err != nil {
		s.foxxycodePlanHTTPError(w, err)
		return
	}
	path, err := plans.FilePath(sd, slug)
	if err != nil {
		s.foxxycodePlanHTTPError(w, err)
		return
	}
	delivered := ideEvents.HasSubscribers()
	ideEvents.Broadcast(ideEvent{Type: "open_file", SessionID: id, Path: path})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"object":    "foxxycode.ide_open_file",
		"path":      path,
		"delivered": delivered,
	})
}

func (s *Server) foxxycodeDesignPlansList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	st := s.foxxycodeEnsureLoaded(w, r, id)
	if st == nil {
		return
	}
	sd := strings.TrimSpace(st.GetPersistedSessionDir())
	if sd == "" {
		http.Error(w, `{"error":{"message":"session not persisted"}}`, http.StatusBadRequest)
		return
	}
	items, err := plans.List(sd)
	if err != nil {
		s.foxxycodePlanHTTPError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"object": "foxxycode.design_plans",
		"plans":  items,
	})
}

func (s *Server) foxxycodeDesignPlansCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var body struct {
		Slug    string `json:"slug"`
		Content string `json:"content,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":{"message":"invalid JSON"}}`, http.StatusBadRequest)
		return
	}
	st := s.foxxycodeEnsureLoaded(w, r, id)
	if st == nil {
		return
	}
	sd := strings.TrimSpace(st.GetPersistedSessionDir())
	if sd == "" {
		http.Error(w, `{"error":{"message":"session not persisted"}}`, http.StatusBadRequest)
		return
	}
	doc, err := plans.Create(sd, strings.TrimSpace(body.Slug), body.Content)
	if err != nil {
		s.foxxycodePlanHTTPError(w, err)
		return
	}
	st.AppendPlanDocument(*doc)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(designPlanResponse(doc))
}

func (s *Server) foxxycodeDesignPlanGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	slug := strings.TrimSpace(r.PathValue("slug"))
	st := s.foxxycodeEnsureLoaded(w, r, id)
	if st == nil {
		return
	}
	sd := strings.TrimSpace(st.GetPersistedSessionDir())
	if sd == "" {
		http.Error(w, `{"error":{"message":"session not persisted"}}`, http.StatusBadRequest)
		return
	}
	doc, err := plans.Read(sd, slug)
	if err != nil {
		s.foxxycodePlanHTTPError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(designPlanResponse(doc))
}

func (s *Server) foxxycodeDesignPlanPut(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	slug := strings.TrimSpace(r.PathValue("slug"))
	var reqBody struct {
		Content *string `json:"content,omitempty"`
		Body    *string `json:"body,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		http.Error(w, `{"error":{"message":"invalid JSON"}}`, http.StatusBadRequest)
		return
	}
	st := s.foxxycodeEnsureLoaded(w, r, id)
	if st == nil {
		return
	}
	sd := strings.TrimSpace(st.GetPersistedSessionDir())
	if sd == "" {
		http.Error(w, `{"error":{"message":"session not persisted"}}`, http.StatusBadRequest)
		return
	}
	var doc *plans.Document
	var err error
	switch {
	case reqBody.Body != nil:
		bootstrap := ""
		if reqBody.Content != nil {
			bootstrap = *reqBody.Content
		} else {
			bootstrap = st.PlanDocumentContentBySlug(slug)
		}
		doc, err = plans.WriteBodyWithFallback(sd, slug, *reqBody.Body, bootstrap)
	case reqBody.Content != nil && strings.TrimSpace(*reqBody.Content) != "":
		doc, err = plans.Write(sd, slug, *reqBody.Content)
	default:
		http.Error(w, `{"error":{"message":"content or body required"}}`, http.StatusBadRequest)
		return
	}
	if err != nil {
		s.foxxycodePlanHTTPError(w, err)
		return
	}
	st.UpdatePlanDocumentFromWrite(*doc)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"object": "foxxycode.design_plan_updated",
		"plan":   designPlanResponse(doc),
	})
}

func (s *Server) foxxycodeDesignPlanPatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	slug := strings.TrimSpace(r.PathValue("slug"))
	var body struct {
		RunPlan bool `json:"runPlan"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":{"message":"invalid JSON"}}`, http.StatusBadRequest)
		return
	}
	if !body.RunPlan {
		http.Error(w, `{"error":{"message":"unsupported patch"}}`, http.StatusBadRequest)
		return
	}
	st := s.foxxycodeEnsureLoaded(w, r, id)
	if st == nil {
		return
	}
	// RunPlan switches the session to agent mode and runs with the full tool set,
	// which a read-only ask session must never do implicitly: the client switches
	// the mode first, then runs. Same rule as the runPlanSlug prompt metadata.
	if st.GetMode() == string(session.ModeAsk) {
		http.Error(w, `{"error":{"message":"plan cannot be run in ask mode: switch to agent mode first"}}`, http.StatusConflict)
		return
	}
	// Running a plan is a turn; a child session's transcript is read-only.
	if rejectSubagentTurn(w, st) {
		return
	}
	result, err := s.mgr.RunPlan(r.Context(), id, slug, planRunNoopSender{})
	if err != nil {
		s.foxxycodePlanHTTPError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"object":     "foxxycode.design_plan_run",
		"stopReason": result.StopReason,
	})
}

func (s *Server) foxxycodeDesignPlanDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	slug := strings.TrimSpace(r.PathValue("slug"))
	st := s.foxxycodeEnsureLoaded(w, r, id)
	if st == nil {
		return
	}
	sd := strings.TrimSpace(st.GetPersistedSessionDir())
	if sd == "" {
		http.Error(w, `{"error":{"message":"session not persisted"}}`, http.StatusBadRequest)
		return
	}
	if err := plans.Delete(sd, slug); err != nil {
		s.foxxycodePlanHTTPError(w, err)
		return
	}
	st.MarkPlanDocumentDiscarded(slug)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"object": "foxxycode.design_plan_deleted",
		"slug":   slug,
	})
}

func designPlanResponse(doc *plans.Document) map[string]interface{} {
	out := map[string]interface{}{
		"slug":    doc.Slug,
		"name":    doc.Name,
		"content": doc.Content,
		"body":    doc.Body,
	}
	if o := strings.TrimSpace(doc.Overview); o != "" {
		out["overview"] = o
	}
	if len(doc.Todos) > 0 {
		out["todos"] = doc.Todos
	}
	if !doc.UpdatedAt.IsZero() {
		out["updatedAt"] = doc.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return out
}

func (s *Server) foxxycodePlanHTTPError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, plans.ErrNotFound):
		http.Error(w, `{"error":{"message":"plan not found"}}`, http.StatusNotFound)
	case errors.Is(err, plans.ErrExists):
		http.Error(w, `{"error":{"message":"plan already exists"}}`, http.StatusConflict)
	case errors.Is(err, plans.ErrInvalidSlug):
		http.Error(w, `{"error":{"message":"invalid plan slug"}}`, http.StatusBadRequest)
	case errors.Is(err, session.ErrSessionTurnBusy):
		writeSessionBusy(w, "", "session busy")
	case isSubagentReadOnly(err):
		writeSubagentsError(w, http.StatusConflict, err.Error())
	default:
		s.log.Error("design plan", "error", err)
		http.Error(w, `{"error":{"message":"request failed"}}`, http.StatusInternalServerError)
	}
}
