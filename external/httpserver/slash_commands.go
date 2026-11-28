//go:build http

package httpserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/session"
	"github.com/hijera/foxxycode-agent/internal/skills"
)

// slashListCacheEntry caches one skill catalog per resolved workspace cwd
// (not per session): two sessions rooted in the same folder share it, and the
// signature over the expanded skill directories invalidates it on change.
type slashListCacheEntry struct {
	signature string
	sums      []skills.SkillSummary
}

func (s *Server) skillDirsSignature(cwd string) string {
	var parts []string
	home := ""
	if s.activeCfg() != nil {
		home = strings.TrimSpace(s.activeCfg().Paths.Home)
	}
	for _, d := range s.activeCfg().Skills.Dirs {
		exp := filepath.Clean(skills.ExpandConfiguredPath(d, cwd, home))
		st, err := os.Stat(exp)
		if err != nil {
			parts = append(parts, fmt.Sprintf("%s:missing", exp))
			continue
		}
		parts = append(parts, fmt.Sprintf("%s:%d:%d", exp, st.Size(), st.ModTime().UnixNano()))
	}
	return strings.Join(parts, "|")
}

func (s *Server) listSkillSummariesCached(cwdAbs string) ([]skills.SkillSummary, error) {
	cleanCWD := filepath.Clean(cwdAbs)
	sig := s.skillDirsSignature(cleanCWD) + "|cwd:" + cleanCWD

	s.slashMu.Lock()
	if ent, ok := s.slashCache[cleanCWD]; ok && ent.signature == sig {
		out := append([]skills.SkillSummary(nil), ent.sums...)
		s.slashMu.Unlock()
		return out, nil
	}
	s.slashMu.Unlock()

	loader := skills.NewLoader(s.activeCfg().Skills.Dirs)
	loaded, err := loader.LoadAll(cleanCWD, s.activeCfg().Paths.Home, s.activeCfg().Skills.ManagedDir(s.activeCfg().Paths.Home))
	if err != nil {
		return nil, err
	}
	sums := skills.ListSkills(loaded)

	s.slashMu.Lock()
	s.slashCache[cleanCWD] = slashListCacheEntry{signature: sig, sums: append([]skills.SkillSummary(nil), sums...)}
	s.slashMu.Unlock()

	return sums, nil
}

// resolveSessionCWD picks the workspace a cwd-scoped listing describes (skills,
// slash commands, workspace context and files): the cwd of the session named
// by X-FoxxyCode-Session-ID, loading a persisted session on demand, or the server
// default cwd without the header. A malformed id is answered with 400 and an
// unknown session with 404; the function writes that response itself and
// reports false so the handler returns.
func (s *Server) resolveSessionCWD(w http.ResponseWriter, r *http.Request) (string, bool) {
	sid := strings.TrimSpace(r.Header.Get("X-FoxxyCode-Session-ID"))
	if sid == "" {
		cwd, err := session.EffectiveSessionCWD("", s.requestDefaultCWD(r))
		if err != nil {
			http.Error(w, `{"error":{"message":"invalid default cwd"}}`, http.StatusInternalServerError)
			return "", false
		}
		ap, err := filepath.Abs(cwd)
		if err != nil {
			http.Error(w, `{"error":{"message":"invalid cwd"}}`, http.StatusInternalServerError)
			return "", false
		}
		return ap, true
	}
	if err := session.ValidateFolderSessionID(sid); err != nil {
		http.Error(w, `{"error":{"message":"invalid X-FoxxyCode-Session-ID"}}`, http.StatusBadRequest)
		return "", false
	}
	st := s.mgr.SessionByID(sid)
	if st == nil {
		fs := s.mgr.FileStore()
		if fs != nil && fs.HasPersistedSnapshot(sid) {
			if _, err := s.mgr.HandleSessionLoad(r.Context(), acp.SessionLoadParams{
				SessionID: sid,
			}); err != nil {
				http.Error(w, `{"error":{"message":"session not found"}}`, http.StatusNotFound)
				return "", false
			}
			st = s.mgr.SessionByID(sid)
		}
	}
	if st == nil {
		http.Error(w, `{"error":{"message":"session not found"}}`, http.StatusNotFound)
		return "", false
	}
	ap, err := filepath.Abs(st.GetCWD())
	if err != nil {
		http.Error(w, `{"error":{"message":"invalid session cwd"}}`, http.StatusInternalServerError)
		return "", false
	}
	return ap, true
}

func (s *Server) foxxycodeSlashCommandsGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	pageStr := strings.TrimSpace(q.Get("page"))
	pageSizeStr := strings.TrimSpace(q.Get("page_size"))
	if pageStr == "" || pageSizeStr == "" {
		http.Error(w, `{"error":{"message":"page and page_size query parameters are required"}}`, http.StatusBadRequest)
		return
	}
	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		http.Error(w, `{"error":{"message":"page must be a positive integer"}}`, http.StatusBadRequest)
		return
	}
	pageSize, err := strconv.Atoi(pageSizeStr)
	if err != nil || pageSize < 1 || pageSize > 200 {
		http.Error(w, `{"error":{"message":"page_size must be between 1 and 200"}}`, http.StatusBadRequest)
		return
	}

	cwdAbs, ok := s.resolveSessionCWD(w, r)
	if !ok {
		return
	}

	sums, err := s.listSkillSummariesCached(cwdAbs)
	if err != nil {
		http.Error(w, `{"error":{"message":"failed to load skills"}}`, http.StatusInternalServerError)
		return
	}
	// The fork's unified catalog puts settings and deterministic actions ahead
	// of skills so every client sees the same commands in one slash menu.
	cfg := s.activeCfg()
	var st *session.State
	if sid := strings.TrimSpace(r.Header.Get("X-FoxxyCode-Session-ID")); sid != "" {
		st = s.mgr.SessionByID(sid)
	}
	builtins := session.BuiltinCommandRows(cfg, st, session.ActionCommandRows(cfg))
	rows := make([]skills.SkillSummary, 0, len(builtins)+len(sums))
	for _, row := range builtins {
		rows = append(rows, skills.SkillSummary{Name: row.Name, Description: row.Description, Hint: row.Hint})
	}
	sums = append(rows, sums...)
	prefix := strings.TrimSpace(q.Get("prefix"))
	filtered := skills.FilterSummariesByPrefix(sums, prefix)
	pageItems, total, hasMore := skills.PaginateSkillSummaries(filtered, page, pageSize)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"object":    "foxxycode.slash_commands_page",
		"items":     pageItems,
		"total":     total,
		"has_more":  hasMore,
		"page":      page,
		"page_size": pageSize,
	})
}

// foxxycodeCommandsGet lists settings commands with session-specific choices
// and deterministic actions. The unified slash catalog also contains these
// commands ahead of skill rows.
func (s *Server) foxxycodeCommandsGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	cfg := s.activeCfg()
	var st *session.State
	if sid := strings.TrimSpace(r.Header.Get("X-FoxxyCode-Session-ID")); sid != "" {
		st = s.mgr.SessionByID(sid)
	}
	items := session.BuiltinCommandRows(cfg, st, session.ActionCommandRows(cfg))
	if prefix := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(r.URL.Query().Get("prefix")), "/")); prefix != "" {
		filtered := items[:0:0]
		for _, it := range items {
			if strings.HasPrefix(it.Name, prefix) {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"object": "foxxycode.commands",
		"items":  items,
	})
}
