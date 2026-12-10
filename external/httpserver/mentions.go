//go:build http

package httpserver

// GET /foxxycode/mentions answers the "@" picker of the composer and of a console
// in remote mode: session.Manager.SearchMentions over the session's workspace,
// the folders typed so far, and the meta references. The same search serves
// the local console, so every surface offers the same candidates.

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/session"
)

func (s *Server) foxxycodeMentionsGet(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 0
	if v := strings.TrimSpace(q.Get("limit")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > session.MaxMentionLimit {
			http.Error(w, `{"error":{"message":"limit must be between 1 and 200"}}`, http.StatusBadRequest)
			return
		}
		limit = n
	}
	cwd, ok := s.resolveListingCWD(w, r)
	if !ok {
		return
	}
	refresh := false
	switch strings.ToLower(strings.TrimSpace(q.Get("refresh"))) {
	case "1", "true", "yes":
		refresh = true
	}
	res, _ := s.mgr.SearchMentions(r.Context(), session.MentionSearch{
		SessionID: strings.TrimSpace(r.Header.Get("X-FoxxyCode-Session-ID")),
		CWD:       cwd,
		Query:     q.Get("q"),
		Limit:     limit,
		Refresh:   refresh,
		Lang:      strings.TrimSpace(q.Get("lang")),
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"object":          "foxxycode.mentions",
		"items":           res.Items,
		"total":           res.Total,
		"indexing":        res.Indexing,
		"index_truncated": res.IndexTruncated,
	})
}

// POST /foxxycode/mentions/check tells the composer which "@" mentions of a draft
// sending would attach, and over which part of each token, so it highlights
// those and leaves a package name ("npm install @google/genai") or a handle
// as the text it is. The resolver runs dry: nothing is read or fetched.
func (s *Server) foxxycodeMentionsCheckPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
		Lang string `json:"lang"`
	}
	body := http.MaxBytesReader(w, r.Body, session.MaxMentionCheckBytes+4096)
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, `{"error":{"message":"the draft is too long to check"}}`, http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, `{"error":{"message":"invalid JSON body"}}`, http.StatusBadRequest)
		return
	}
	if len(req.Text) > session.MaxMentionCheckBytes {
		http.Error(w, `{"error":{"message":"the draft is too long to check"}}`, http.StatusRequestEntityTooLarge)
		return
	}
	cwd, ok := s.resolveListingCWD(w, r)
	if !ok {
		return
	}
	mentions := s.mgr.CheckMentions(r.Context(), session.MentionCheck{
		SessionID: strings.TrimSpace(r.Header.Get("X-FoxxyCode-Session-ID")),
		CWD:       cwd,
		Text:      req.Text,
		Lang:      req.Lang,
	})
	if mentions == nil {
		mentions = []session.CheckedMention{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"object":   "foxxycode.mention_check",
		"mentions": mentions,
	})
}
