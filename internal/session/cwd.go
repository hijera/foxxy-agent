package session

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/gitws"
)

// EffectiveSessionCWD resolves the filesystem working directory for a new session.
// If clientCWD is empty or whitespace, defaultCWD is used. Result is absolute.
func EffectiveSessionCWD(clientCWD, defaultCWD string) (string, error) {
	s := strings.TrimSpace(clientCWD)
	if s == "" {
		s = strings.TrimSpace(defaultCWD)
	}
	if s == "" {
		return "", fmt.Errorf("session cwd is empty")
	}
	abs, err := filepath.Abs(s)
	if err != nil {
		return "", fmt.Errorf("resolve cwd: %w", err)
	}
	return abs, nil
}

// CWDInScope reports whether cwd is root itself or a directory beneath it.
// An empty root matches everything (no scope requested); an empty cwd never matches.
// Both sides are compared in their canonical form (CanonicalWorkspacePath:
// absolute, cleaned, symlinks resolved), case-insensitively where the default
// filesystem folds case, so a session stored under one spelling of a project is
// in scope for any other spelling of it.
func CWDInScope(cwd, root string) bool {
	return NewWorkspaceScope(root)(cwd)
}

// NewWorkspaceScope returns the CWDInScope test for one root, resolving the
// root once and each distinct cwd once. A listing asks it for every stored
// session, and resolving symlinks costs a filesystem call per path component,
// so the IDE History poll does not pay that per row.
func NewWorkspaceScope(root string) func(cwd string) bool {
	r := CanonicalWorkspacePath(filepath.FromSlash(root))
	if r == "" {
		return func(string) bool { return true }
	}
	if caseInsensitivePaths {
		r = strings.ToLower(r)
	}
	prefix := r
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	seen := map[string]bool{}
	return func(cwd string) bool {
		key := strings.TrimSpace(cwd)
		if key == "" {
			return false
		}
		if in, ok := seen[key]; ok {
			return in
		}
		c := CanonicalWorkspacePath(filepath.FromSlash(key))
		if caseInsensitivePaths {
			c = strings.ToLower(c)
		}
		in := c == r || strings.HasPrefix(c, prefix)
		seen[key] = in
		return in
	}
}

// SetSessionWorkspace switches the session working directory and reloads its
// skills, rules, hooks and slash catalog. Configured MCP replacement is deferred
// until explicit activation or the next turn, through the trust gate. The target
// must exist; another spelling of the same workspace only stores the spelling.
func (m *Manager) SetSessionWorkspace(ctx context.Context, st *State, dir string) error {
	abs, err := ValidateWorkspaceDir(dir)
	if err != nil {
		return err
	}
	if m.SessionTurnActiveInProcess(st.GetID()) {
		return ErrSessionTurnBusy
	}
	unlock, err := m.acquirePromptTurnLock(st.GetID(), st)
	if err != nil {
		return err
	}
	defer unlock()
	return m.setSessionWorkspace(ctx, st, abs, false)
}

// SetSessionWorkspaceDuringTurn moves a session whose caller owns its turn lock.
// Startup remains asynchronous, but the next model step waits for its new servers.
func (m *Manager) SetSessionWorkspaceDuringTurn(ctx context.Context, st *State, dir string) error {
	abs, err := ValidateWorkspaceDir(dir)
	if err != nil {
		return err
	}
	if err := m.setSessionWorkspace(ctx, st, abs, true); err != nil {
		return err
	}
	return st.WaitMCPReady(ctx)
}

func (m *Manager) setSessionWorkspace(ctx context.Context, st *State, abs string, connect bool) error {
	prevCWD := st.GetCWD()
	st.SetCWD(abs)
	if SameWorkspacePath(prevCWD, abs) {
		return nil
	}
	// Keep slow MCP handshakes off the request path; the next turn waits for readiness.
	m.supersedeBackgroundMCP(st)
	st.resetMCPNoAnswer()
	if connect {
		st.replaceConfiguredMCPClients(nil)
		m.startBackgroundMCPConnect(st)
	} else {
		st.markMCPReloadPending()
	}
	m.reloadWorkspaceCatalogs(ctx, st)
	return nil
}

// ValidateWorkspaceDir resolves dir to an absolute path and requires it to
// name an existing directory. It is the workspace switch's own check, exported
// so a caller can validate a target before handing it to session creation.
func ValidateWorkspaceDir(dir string) (string, error) {
	abs, err := EffectiveSessionCWD(dir, "")
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(abs)
	if err != nil || !fi.IsDir() {
		return "", fmt.Errorf("workspace folder not found: %s", abs)
	}
	return abs, nil
}

// RecoverManagedWorktreeCWD returns the repository root for a missing path
// below a managed <repo>/.foxxycode/worktrees/<name> directory. It never recovers
// arbitrary missing directories: the repository root must exist and be the
// main checkout of a Git repository.
func RecoverManagedWorktreeCWD(dir string) (string, bool) {
	abs, err := filepath.Abs(strings.TrimSpace(dir))
	if err != nil {
		return "", false
	}
	abs = filepath.Clean(abs)
	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		return "", false
	}

	for child, parent := abs, filepath.Dir(abs); child != parent; child, parent = parent, filepath.Dir(parent) {
		if filepath.Base(parent) != "worktrees" || filepath.Base(filepath.Dir(parent)) != ".foxxycode" {
			continue
		}
		repo := filepath.Dir(filepath.Dir(parent))
		info, err := os.Stat(repo)
		if err != nil || !info.IsDir() {
			return "", false
		}
		if CanonicalWorkspacePath(gitws.MainCheckoutRoot(repo)) != CanonicalWorkspacePath(repo) {
			return "", false
		}
		return repo, true
	}
	return "", false
}

// ReloadSessionWorkspace re-derives workspace-scoped state (configured MCP
// servers, skills, project rules, SessionStart hook context) after the
// workspace's files changed under the same cwd - an in-place branch checkout.
// The MCP re-dial is a fresh trust evaluation: a declaration the checkout
// replaced is approved again or stays cold.
func (m *Manager) ReloadSessionWorkspace(ctx context.Context, st *State) {
	m.reloadWorkspaceScopedState(ctx, st)
}

// reloadWorkspaceScopedState re-derives everything a session's workspace
// decides. The MCP re-dial goes through the same pending + prompt-turn-lock
// path a settings save uses, so it serializes against a turn in flight and a
// config reload; a turn holding the lock drains the parked reload on release.
func (m *Manager) reloadWorkspaceScopedState(ctx context.Context, st *State) {
	st.markMCPReloadPending()

	m.reloadWorkspaceCatalogs(ctx, st)
}

func (m *Manager) reloadWorkspaceCatalogs(ctx context.Context, st *State) {
	cwd := st.GetCWD()
	cfg := m.activeCfg()
	loadedSkills, err := m.loadSkills(cwd, cfg)
	if err != nil {
		m.log.Warn("failed to load skills on workspace switch", "error", err)
	}
	st.ReplaceSkills(loadedSkills)
	st.ReplaceRulesCatalog(DiscoverRules(cfg, cwd))
	m.runSessionStartHooks(ctx, st, hookSourceWorkspace)
	m.sendAvailableSlashCommands(st.GetID(), st)
}

// caseInsensitivePaths marks the platforms whose default filesystems fold
// case, so two spellings of a folder that differ only in case are one folder.
var caseInsensitivePaths = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

// CanonicalWorkspacePath returns the form two spellings of one folder share:
// absolute, cleaned, with symlinks resolved when the folder exists. Sessions
// keep the cwd as the client gave it (the console stores the logical $PWD of
// a symlinked checkout, an editor sends the physical path, a Windows client
// may differ in the drive letter's case), so every workspace filter compares
// this form rather than the stored string.
func CanonicalWorkspacePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return filepath.Clean(abs)
}

// SameWorkspacePath reports whether two paths name the same folder.
func SameWorkspacePath(a, b string) bool {
	return matchesWorkspace(CanonicalWorkspacePath(a), b)
}

// matchesWorkspace compares an already canonical filter with a stored path.
func matchesWorkspace(canonical, stored string) bool {
	c := CanonicalWorkspacePath(stored)
	if c == canonical {
		return true
	}
	return caseInsensitivePaths && strings.EqualFold(c, canonical)
}

// SessionsInWorkspace names the live sessions other than self that work in
// dir or below it: what removing dir would strand, a worktree two chats share
// included.
func (m *Manager) SessionsInWorkspace(dir, self string) []string {
	root := realPath(dir)
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []string
	for id, st := range m.sessions {
		if id == self || st == nil {
			continue
		}
		if cwd := st.GetCWD(); cwd != "" && within(realPath(cwd), root) {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}
