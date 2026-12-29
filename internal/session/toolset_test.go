package session_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// toolsetTestConfig is settingsTestConfig with two presets, the Qwen model
// naming one of them as its own.
func toolsetTestConfig() *config.Config {
	cfg := settingsTestConfig()
	cfg.Toolsets = []config.Toolset{
		{Name: "coding", Tools: []string{"read", "grep", "edit"}},
		{Name: "no-net", DisallowedTools: []string{"webfetch", "websearch"}},
	}
	for i := range cfg.Models {
		if cfg.Models[i].Model == "nd/qwen3.8-27b" {
			cfg.Models[i].Toolset = "coding"
		}
	}
	return cfg
}

// toolsetRecorder notes the toolset choice every turn ran with.
type toolsetRecorder struct{ turns []string }

func (r *toolsetRecorder) run(_ context.Context, st *session.State, _ []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
	r.turns = append(r.turns, st.EffectiveToolset())
	return string(acp.StopReasonEndTurn), nil
}

func TestParseToolsetCommand(t *testing.T) {
	line, err := session.ParseSettingsCommands("/model nd/qwen3.8-27b /toolset no-net --once review this")
	if err != nil {
		t.Fatal(err)
	}
	if line.Session.Model == nil || *line.Session.Model != "nd/qwen3.8-27b" || line.Session.Toolset != nil {
		t.Fatalf("session change = %+v", line.Session)
	}
	if len(line.Turns) != 1 || line.Turns[0].Toolset == nil || *line.Turns[0].Toolset != "no-net" || line.Turns[0].Turns != 1 {
		t.Fatalf("turn changes = %+v", line.Turns)
	}
	if line.Rest != "review this" {
		t.Fatalf("rest = %q", line.Rest)
	}
	if _, err := session.ParseSettingsCommands("/toolset"); err == nil {
		t.Fatal("/toolset without a value was accepted")
	}
	v := "coding"
	if got := session.FormatSettingsCommands([]session.SettingsChange{{Toolset: &v, Turns: 2}}); got != "/toolset coding --count=2" {
		t.Fatalf("formatted = %q", got)
	}
}

// The session keeps the toolset it picked; the selector shows it, or the
// model's own while it picked none; default picks none; a name the
// configuration does not have is refused.
func TestApplySessionToolset(t *testing.T) {
	m := session.NewManager(toolsetTestConfig(), noopSender{}, noopRunner, slog.Default(), "", nil)
	res, err := m.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	snap, err := m.SessionSettings(res.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Toolset != "default" || strings.Join(snap.ToolsetChoices, ",") != "coding,no-net,default" {
		t.Fatalf("a session on a model without a toolset = %q of %v", snap.Toolset, snap.ToolsetChoices)
	}

	model := "nd/qwen3.8-27b"
	if snap, err = m.ApplySessionSettings(ctx, res.SessionID, session.SettingsChange{Model: &model}); err != nil {
		t.Fatal(err)
	}
	st := m.SessionByID(res.SessionID)
	if snap.Toolset != "coding" || st.GetSelectedToolset() != "" || st.EffectiveToolset() != "" {
		t.Fatalf("on the model naming coding: snapshot %q, picked %q", snap.Toolset, st.GetSelectedToolset())
	}

	for _, pick := range []string{"no-net", "default"} {
		v := pick
		if snap, err = m.ApplySessionSettings(ctx, res.SessionID, session.SettingsChange{Toolset: &v}); err != nil {
			t.Fatal(err)
		}
		if snap.Toolset != pick || st.GetSelectedToolset() != pick || st.EffectiveToolset() != pick {
			t.Fatalf("picked %s: snapshot %q, stored %q", pick, snap.Toolset, st.GetSelectedToolset())
		}
	}
	// A pick of the session survives a switch of its model.
	other := "p1/gpt-5"
	if snap, err = m.ApplySessionSettings(ctx, res.SessionID, session.SettingsChange{Model: &other}); err != nil || snap.Toolset != "default" {
		t.Fatalf("after a model switch = %q, %v", snap.Toolset, err)
	}

	bad := "codding"
	if _, err := m.ApplySessionSettings(ctx, res.SessionID, session.SettingsChange{Toolset: &bad}); err == nil ||
		!strings.Contains(err.Error(), `unknown toolset "codding" (configured: coding, no-net; default offers every tool)`) {
		t.Fatalf("an unknown toolset: %v", err)
	}
}

// Without a preset there is nothing to pick: the snapshot carries no toolset,
// the menus no /toolset, and only default is accepted.
func TestNoToolsetsNoChoice(t *testing.T) {
	m := session.NewManager(settingsTestConfig(), noopSender{}, noopRunner, slog.Default(), "", nil)
	res, err := m.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := m.SessionSettings(res.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Toolset != "" || len(snap.ToolsetChoices) != 0 {
		t.Fatalf("snapshot = %q of %v, want none", snap.Toolset, snap.ToolsetChoices)
	}
	for _, row := range session.BuiltinCommandRows(settingsTestConfig(), m.SessionByID(res.SessionID), nil) {
		if row.Name == "toolset" {
			t.Fatalf("the menu offers /toolset without a preset: %+v", row)
		}
	}
	def := "default"
	if _, err := m.ApplySessionSettings(context.Background(), res.SessionID, session.SettingsChange{Toolset: &def}); err != nil {
		t.Fatalf("default without a preset: %v", err)
	}

	cfg := toolsetTestConfig()
	var row *session.CommandRow
	for _, r := range session.BuiltinCommandRows(cfg, nil, nil) {
		if r.Name == "toolset" {
			rr := r
			row = &rr
		}
	}
	if row == nil || row.Setting != "toolset" || strings.Join(row.Choices, ",") != "coding,no-net,default" {
		t.Fatalf("the /toolset row = %+v", row)
	}
}

// --once and --count=N hold a toolset for their turns and leave the session's
// own pick alone.
func TestToolsetTurnOverride(t *testing.T) {
	rec := &toolsetRecorder{}
	m := session.NewManager(toolsetTestConfig(), noopSender{}, rec.run, slog.Default(), "", nil)
	res, err := m.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, text := range []string{"/toolset coding", "/toolset no-net --once first", "second"} {
		if _, err := m.HandleSessionPromptWithSender(ctx, acp.SessionPromptParams{SessionID: res.SessionID, Prompt: promptText(text)}, noopSender{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(rec.turns, " "); got != "no-net coding" {
		t.Fatalf("turns ran with %q, want no-net then coding", got)
	}
	if st := m.SessionByID(res.SessionID); st.GetSelectedToolset() != "coding" || len(st.TurnOverrides()) != 0 {
		t.Fatalf("session = %q, overrides %+v", st.GetSelectedToolset(), st.TurnOverrides())
	}
}

// The pick is the session's, kept in its session.json across a restart.
func TestSessionToolsetSurvivesARestart(t *testing.T) {
	root := t.TempDir()
	cfg := toolsetTestConfig()
	store := &session.FileStore{Root: t.TempDir()}
	m := session.NewManager(cfg, noopSender{}, noopRunner, slog.Default(), root, store)
	ctx := context.Background()
	res, err := m.HandleSessionNew(ctx, acp.SessionNewParams{CWD: root})
	if err != nil {
		t.Fatal(err)
	}
	pick := "no-net"
	if _, err := m.ApplySessionSettings(ctx, res.SessionID, session.SettingsChange{Toolset: &pick}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(m.SessionByID(res.SessionID)); err != nil {
		t.Fatal(err)
	}
	again := session.NewManager(cfg, noopSender{}, noopRunner, slog.Default(), root, store)
	if _, err := again.HandleSessionLoad(ctx, acp.SessionLoadParams{SessionID: res.SessionID, CWD: root}); err != nil {
		t.Fatal(err)
	}
	if st := again.SessionByID(res.SessionID); st == nil || st.GetSelectedToolset() != "no-net" {
		t.Fatalf("restored session = %+v", st)
	}
}

// An editor sees the toolset as a config option while there are presets, and
// sets it the way it sets the model.
func TestToolsetConfigOption(t *testing.T) {
	m := session.NewManager(toolsetTestConfig(), noopSender{}, noopRunner, slog.Default(), "", nil)
	ctx := context.Background()
	res, err := m.HandleSessionNew(ctx, acp.SessionNewParams{CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	out, err := m.HandleSessionSetConfigOption(ctx, acp.SessionSetConfigOptionParams{SessionID: res.SessionID, ConfigID: "toolset", Value: "coding"})
	if err != nil {
		t.Fatal(err)
	}
	var opt *acp.ConfigOption
	for i := range out.ConfigOptions {
		if out.ConfigOptions[i].ID == "toolset" {
			opt = &out.ConfigOptions[i]
		}
	}
	if opt == nil || opt.CurrentValue != "coding" || len(opt.Options) != 3 || opt.Options[2].Value != "default" {
		t.Fatalf("toolset option = %+v", opt)
	}
	if _, ok := session.ToolsetOption(settingsTestConfig(), m.SessionByID(res.SessionID)); ok {
		t.Fatal("a configuration without presets offers a toolset option")
	}
}

// A reload that adds or removes a preset publishes every live session's
// settings again, so a surface that shows one offers the toolset at once; a
// reload that leaves the presets alone publishes nothing.
func TestConfigReloadRepublishesTheToolsetChoice(t *testing.T) {
	sender := &captureSender{}
	m := session.NewManager(settingsTestConfig(), sender, noopRunner, slog.Default(), "", nil)
	res, err := m.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	var seen []acp.SessionSettings
	remove := m.AddSessionSettingsObserver(func(u acp.SessionSettingsUpdate) { seen = append(seen, u.Settings) })
	defer remove()

	m.ReplaceConfig(settingsTestConfig())
	if len(seen) != 0 {
		t.Fatalf("a reload without a toolset change published %+v", seen)
	}
	sender.mu.Lock()
	sender.ups = nil
	sender.mu.Unlock()
	m.ReplaceConfig(toolsetTestConfig())
	if len(seen) != 1 || seen[0].SessionID != res.SessionID || strings.Join(seen[0].ToolsetChoices, ",") != "coding,no-net,default" {
		t.Fatalf("after adding presets = %+v", seen)
	}
	// An editor's selectors follow too: the config options carry the toolset.
	offered := false
	sender.mu.Lock()
	for _, u := range sender.ups {
		if up, ok := u.(acp.ConfigOptionUpdate); ok {
			for _, o := range up.ConfigOptions {
				if o.ID == "toolset" && len(o.Options) == 3 {
					offered = true
				}
			}
		}
	}
	sender.mu.Unlock()
	if !offered {
		t.Fatal("the editor was not sent a toolset config option")
	}
	m.ReplaceConfig(settingsTestConfig())
	if len(seen) != 2 || len(seen[1].ToolsetChoices) != 0 {
		t.Fatalf("after removing them = %+v", seen)
	}
}

func TestConfigReloadDefaultModelUpdatesToolset(t *testing.T) {
	m := session.NewManager(toolsetTestConfig(), noopSender{}, noopRunner, slog.Default(), "", nil)
	res, err := m.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	var seen []acp.SessionSettings
	remove := m.AddSessionSettingsObserver(func(u acp.SessionSettingsUpdate) { seen = append(seen, u.Settings) })
	defer remove()
	next := toolsetTestConfig()
	next.Agent.Model = "nd/qwen3.8-27b"
	m.ReplaceConfig(next)
	if len(seen) != 1 || seen[0].SessionID != res.SessionID || seen[0].Toolset != "coding" {
		t.Fatalf("model change published %+v", seen)
	}
}

// A client keeps the highest version, even when reload and mode events arrive out of order.
func TestToolsetReloadKeepsLatestSessionSettings(t *testing.T) {
	a, b := settingsTestConfig(), toolsetTestConfig()
	a.Paths.Home = t.TempDir()
	b.Paths.Home = a.Paths.Home
	m := session.NewManager(a, nil, noopRunner, slog.New(slog.DiscardHandler), "", nil)
	ctx := context.Background()
	res, err := m.HandleSessionNew(ctx, acp.SessionNewParams{CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var last acp.SessionSettings
	defer m.AddSessionSettingsObserver(func(u acp.SessionSettingsUpdate) {
		mu.Lock()
		defer mu.Unlock()
		if u.Settings.Version > last.Version {
			last = u.Settings
		}
	})()
	for i := 0; i < 200; i++ {
		mode := "ask"
		cfg := b
		if i%2 != 0 {
			mode = "agent"
			cfg = a
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			m.ReplaceConfig(cfg)
		}()
		snap, err := m.ApplySessionSettings(ctx, res.SessionID, session.SettingsChange{Mode: &mode})
		if err != nil {
			t.Fatal(err)
		}
		<-done
		if version := m.SessionByID(res.SessionID).PublishedSettingsVersion(); version != last.Version {
			t.Fatalf("published version %d, highest event %d", version, last.Version)
		}
		if last.Mode != mode || (len(last.ToolsetChoices) > 0) != (cfg == b) {
			t.Fatalf("round %d: applied %s at v%d, latest event v%d mode=%s toolsets=%v", i, mode, snap.Version, last.Version, last.Mode, last.ToolsetChoices)
		}
	}
}

func TestSessionReloadNotifiesEveryOpenSession(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FOXXYCODE_HOME", dir)
	path := filepath.Join(dir, "config.yaml")
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("agent: {max_turns: 8}\n")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	m := session.NewManager(cfg, noopSender{}, noopRunner, slog.Default(), dir, nil)
	seen := make(map[string][]string)
	for range 2 {
		res, err := m.HandleSessionNew(ctx, acp.SessionNewParams{CWD: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		seen[res.SessionID] = nil
	}
	defer m.AddSessionSettingsObserver(func(u acp.SessionSettingsUpdate) {
		id := u.Settings.SessionID
		seen[id] = append(seen[id], strings.Join(u.Settings.ToolsetChoices, ","))
	})()
	write("toolsets:\n  - name: coding\n    tools: [read]\n")
	for id := range seen {
		if _, err := m.ReloadConfigForSession(ctx, m.SessionByID(id)); err != nil {
			t.Fatal(err)
		}
	}
	for id, changes := range seen {
		if len(changes) != 1 || changes[0] != "coding,default" {
			t.Fatalf("session %s saw %v, want one update with coding,default", id, changes)
		}
	}
}

type optionSender struct {
	noopSender
	onOptions func([]acp.ConfigOption)
}

func (s *optionSender) SendSessionUpdate(_ string, update interface{}) error {
	if u, ok := update.(acp.ConfigOptionUpdate); ok && s.onOptions != nil {
		s.onOptions(u.ConfigOptions)
	}
	return nil
}

// Change mode while a reload's update is in flight. A sender can call
// back into the manager, so holding a lock across delivery would deadlock.
func TestConfigReloadDeliversNewestOptionsLast(t *testing.T) {
	s := &optionSender{}
	m := session.NewManager(settingsTestConfig(), s, noopRunner, slog.Default(), "", nil)
	ctx := context.Background()
	res, err := m.HandleSessionNew(ctx, acp.SessionNewParams{CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	var modes []string
	changed := false
	s.onOptions = func(opts []acp.ConfigOption) {
		if !changed {
			changed = true
			mode := "ask"
			if _, err := m.ApplySessionSettings(ctx, res.SessionID, session.SettingsChange{Mode: &mode}); err != nil {
				t.Fatal(err)
			}
		}
		for _, opt := range opts {
			if opt.ID == "mode" {
				modes = append(modes, opt.CurrentValue)
			}
		}
	}
	m.ReplaceConfig(toolsetTestConfig())
	if strings.Join(modes, ",") != "agent,ask" {
		t.Fatalf("delivered modes %v, want agent then ask", modes)
	}
}

func TestReloadPublishesEffectiveModelToolset(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FOXXYCODE_HOME", dir)
	path := filepath.Join(dir, "config.yaml")
	write := func(rule string) {
		t.Helper()
		body := `providers:
  - name: local
    type: openai
models:
  - model: local/qwen
    toolset: coding
agent:
  model: local/qwen
toolsets:
  - name: coding
    ` + rule + "\n"
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("tools: [read]")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s := &optionSender{}
	m := session.NewManager(cfg, s, noopRunner, slog.Default(), dir, nil)
	res, err := m.HandleSessionNew(ctx, acp.SessionNewParams{CWD: dir})
	if err != nil {
		t.Fatal(err)
	}
	var settings, options []string
	defer m.AddSessionSettingsObserver(func(u acp.SessionSettingsUpdate) {
		settings = append(settings, u.Settings.Toolset)
	})()
	s.onOptions = func(opts []acp.ConfigOption) {
		for _, opt := range opts {
			if opt.ID == "toolset" {
				options = append(options, opt.CurrentValue)
			}
		}
	}
	for _, rule := range []string{"tools: []", "disallowed_tools: [read]", "tools: []"} {
		write(rule)
		if _, err := m.ReloadConfigForSession(ctx, m.SessionByID(res.SessionID)); err != nil {
			t.Fatal(err)
		}
	}
	m.ReplaceConfig(cfg)
	const want = "default,coding,default,coding"
	if strings.Join(settings, ",") != want || strings.Join(options, ",") != want {
		t.Fatalf("settings %v, ACP %v, want %s", settings, options, want)
	}
}

func TestReloadPublishesFallbackForRemovedModel(t *testing.T) {
	a, b := toolsetTestConfig(), toolsetTestConfig()
	for i, m := range b.Models {
		if m.Model == "nd/qwen3.8-27b" {
			b.Models[0], b.Models[i] = b.Models[i], b.Models[0]
			break
		}
	}
	root := t.TempDir()
	store := &session.FileStore{Root: t.TempDir()}
	orig := toolsetTestConfig()
	orig.Models = append(orig.Models, config.ModelEntry{Model: "p1/retired"})
	m := session.NewManager(orig, noopSender{}, noopRunner, slog.Default(), root, store)
	res, err := m.HandleSessionNew(context.Background(), acp.SessionNewParams{CWD: root})
	if err != nil {
		t.Fatal(err)
	}
	id := "p1/retired"
	ctx := context.Background()
	if _, err := m.ApplySessionSettings(ctx, res.SessionID, session.SettingsChange{Model: &id}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(m.SessionByID(res.SessionID)); err != nil {
		t.Fatal(err)
	}
	sender := &optionSender{}
	m = session.NewManager(a, sender, noopRunner, slog.Default(), root, store)
	if _, err := m.HandleSessionLoad(ctx, acp.SessionLoadParams{SessionID: res.SessionID, CWD: root}); err != nil {
		t.Fatal(err)
	}
	if m.SessionByID(res.SessionID).GetSelectedModelID() != id {
		t.Fatal("model lost")
	}
	var seen acp.SessionSettings
	defer m.AddSessionSettingsObserver(func(u acp.SessionSettingsUpdate) { seen = u.Settings })()
	var toolset string
	sender.onOptions = func(opts []acp.ConfigOption) {
		for _, opt := range opts {
			if opt.ID == "toolset" {
				toolset = opt.CurrentValue
			}
		}
	}
	m.ReplaceConfig(b)
	if seen.Model != b.Models[0].Model || seen.Toolset != "coding" || toolset != "coding" {
		t.Fatalf("settings %s/%s, ACP toolset %q", seen.Model, seen.Toolset, toolset)
	}
}

func TestLastTemporaryChoiceWinsAcrossDurations(t *testing.T) {
	line, err := session.ParseSettingsCommands("/toolset base /toolset lean --once /toolset default --count=2 /model vision --count=2 /toolset narrow --once ask")
	if err != nil {
		t.Fatal(err)
	}
	if line.Session.Toolset == nil || *line.Session.Toolset != "base" || len(line.Turns) != 2 {
		t.Fatalf("defaults or independent overrides lost: %+v", line)
	}
	for _, ch := range line.Turns {
		if ch.Turns == 1 && ch.Toolset != nil && *ch.Toolset == "narrow" && ch.Model == nil {
			continue
		}
		if ch.Turns == 2 && ch.Model != nil && *ch.Model == "vision" && ch.Toolset == nil {
			continue
		}
		t.Fatalf("unexpected override: %+v", ch)
	}
}

func TestLaterDefaultWinsOverTemporaryModel(t *testing.T) {
	input := "/model vision --once /model plain inspect"
	line, err := session.ParseSettingsCommands(input)
	if err != nil || line.Session.Model == nil || *line.Session.Model != "plain" || line.Rest != "inspect" {
		t.Fatalf("fixture %+v %v", line, err)
	}
	if got := session.PromptModelID("start", nil, input); got != "plain" {
		t.Fatalf("last model plain, attachment preflight selected %q with %d temporary overrides", got, len(line.Turns))
	}
}
