package session_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/mention"
	"github.com/hijera/foxxycode-agent/internal/session"
)

func TestDeferredPromptUsesItsOwnDocumentationLanguage(t *testing.T) {
	var manager *session.Manager
	var languages []string
	runner := func(ctx context.Context, st *session.State, prompt []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
		st.AddMessage(acpToLLM(prompt))
		languages = append(languages, st.GetTurnLang())
		if len(languages) == 1 {
			if _, _, err := manager.EnqueueTurnMessageWithMode(st.ID, "объясни это", session.QueueModeAfterTurn, nil); err != nil {
				t.Fatal(err)
			}
			if _, _, _, err := manager.EnqueueFollowUpWithLocale(ctx, st.ID, "explain this", "web", session.QueueModeAfterTurn, nil, "ru-RU"); err != nil {
				t.Fatal(err)
			}
			if _, _, err := manager.EnqueueTurnMessageWithMode(st.ID, "one more thing", session.QueueModeAfterTurn, nil); err != nil {
				t.Fatal(err)
			}
		}
		return string(acp.StopReasonEndTurn), nil
	}
	manager, _, root := newSubagentTestManagerWithRunner(t, runner)
	parent := newParent(t, manager, root)
	prompt := []acp.ContentBlock{{Type: acp.ContentTypeText, Text: "start the work"}}
	if _, err := manager.HandleSessionPromptWithSender(context.Background(), acp.SessionPromptParams{
		SessionID: parent.ID, Prompt: prompt,
	}, noopSender{}, nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{"en", "ru", "ru", "en"}; !slices.Equal(languages, want) {
		t.Fatalf("languages %v, want %v", languages, want)
	}
}

// A "@foxxycode:" mention attaches the page in the language of the surface that
// started the turn, else in the language the person wrote the prompt in; the
// address stays the shared one either way.
func TestDocMentionFollowsTheTurnLanguageThenThePrompt(t *testing.T) {
	root := t.TempDir()
	m, sid := mentionTestManager(t, root)
	st := m.SessionByID(sid)
	resolve := func(text string) *acp.Resource {
		t.Helper()
		blocks := m.ResolvePromptMentions(context.Background(), st, []acp.ContentBlock{{Type: acp.ContentTypeText, Text: text}}, session.MentionScope{})
		for _, b := range blocks {
			if b.Resource != nil && b.Resource.Mention != nil && b.Resource.Mention.Kind == mention.KindDoc {
				return b.Resource
			}
		}
		t.Fatalf("no documentation attachment for %q", text)
		return nil
	}
	en := resolve("explain @foxxycode:features/mentions#what-the-model-receives")
	if en.URI != "foxxycode:features/mentions#what-the-model-receives" || !strings.HasPrefix(en.Text, "## What the model receives") || en.Mention.Name != "Mentions > What the model receives" {
		t.Fatalf("an English prompt gets the English section: %s %q\n%.200s", en.URI, en.Mention.Name, en.Text)
	}
	ru := resolve("объясни @foxxycode:features/mentions#what-the-model-receives")
	if ru.URI != en.URI || !strings.HasPrefix(ru.Text, "## Что получает модель") || ru.Mention.Name != "Упоминания > Что получает модель" {
		t.Fatalf("a Russian prompt gets the Russian section at the same address: %s %q\n%.200s", ru.URI, ru.Mention.Name, ru.Text)
	}
	st.SetTurnLang("ru")
	if got := resolve("explain @foxxycode:features/mentions#what-the-model-receives"); !strings.HasPrefix(got.Text, "## Что получает модель") {
		t.Fatalf("the surface's language wins over the prompt's:\n%.200s", got.Text)
	}
	st.SetTurnLang("en")
	if got := resolve("объясни @foxxycode:features/mentions#what-the-model-receives"); !strings.HasPrefix(got.Text, "## What the model receives") {
		t.Fatalf("an English surface gets English:\n%.200s", got.Text)
	}
	st.SetTurnLang("")
	if got := st.GetTurnLang(); got != "" {
		t.Fatalf("GetTurnLang = %q after clearing", got)
	}
}

// Completion of "@foxxycode:" names the pages and sections in the surface's
// language, and inserts the shared address; a Cyrillic query with no language
// searches the Russian titles.
func TestSearchMentionsDocumentationInRussian(t *testing.T) {
	root := t.TempDir()
	m, sid := mentionTestManager(t, root)
	search := func(q, lang string) []session.MentionCandidate {
		t.Helper()
		res, _ := m.SearchMentions(context.Background(), session.MentionSearch{SessionID: sid, Query: q, Lang: lang})
		return res.Items
	}
	all := search("foxxycode:", "ru")
	if len(all) == 0 || all[0].Insert != "@foxxycode:getting-started/quickstart" || all[0].Detail != "Быстрый старт" {
		t.Fatalf("the pages in Russian: %+v", all)
	}
	if got := search("foxxycode:features/mentions#what", "ru"); len(got) == 0 || got[0].Insert != "@foxxycode:features/mentions#what-the-model-receives" || got[0].Detail != "Упоминания › Что получает модель" {
		t.Fatalf("a section in Russian under its shared anchor: %+v", got)
	}
	if got := search("foxxycode:упоминания", ""); len(got) == 0 || got[0].Insert != "@foxxycode:features/mentions" {
		t.Fatalf("a Cyrillic query finds the Russian title: %+v", got)
	}
	if got := search("foxxycode:", ""); len(got) == 0 || got[0].Detail != "Quickstart" {
		t.Fatalf("no language is English: %+v", got)
	}
	// A surface locale the documentation is not written in is no clamp to
	// English, and neither is a named one when the query is Russian: the
	// picker searches the language the words are written in, the page the
	// draft would attach when it is sent.
	for _, lang := range []string{"uk", "en"} {
		if got := search("foxxycode:упоминания", lang); len(got) == 0 || got[0].Insert != "@foxxycode:features/mentions" {
			t.Fatalf("a Cyrillic query on a %q surface finds the Russian page: %+v", lang, got)
		}
	}
}

// The fallback to the other library runs whenever the query's words are
// written in the other language: an English query on a Russian surface finds
// the English page the draft would attach when it is sent.
func TestSearchMentionsFallsBackToTheQueryLanguage(t *testing.T) {
	root := t.TempDir()
	m, sid := mentionTestManager(t, root)
	search := func(q, lang string) []session.MentionCandidate {
		t.Helper()
		res, _ := m.SearchMentions(context.Background(), session.MentionSearch{SessionID: sid, Query: q, Lang: lang})
		return res.Items
	}
	got := search("foxxycode:behind", "ru")
	if len(got) == 0 || got[0].Insert != "@foxxycode:operate/proxy" {
		t.Fatalf("an English query on a Russian surface finds the English page: %+v", got)
	}
	got = search("foxxycode:features/mentions#what", "ru")
	if len(got) == 0 || got[0].Insert != "@foxxycode:features/mentions#what-the-model-receives" {
		t.Fatalf("an empty section result falls back to English: %+v", got)
	}
	got = search("foxxycode:mcp", "ru")
	if len(got) == 0 || !strings.Contains(got[0].Detail, "MCP") {
		t.Fatalf("a Russian result must not be replaced by the English fallback: %+v", got)
	}
}

func TestSearchMentionsCountsAllBilingualMatchesBeforeTruncating(t *testing.T) {
	root := t.TempDir()
	m, sid := mentionTestManager(t, root)
	search := func(limit int) session.MentionSearchResult {
		res, _ := m.SearchMentions(context.Background(), session.MentionSearch{SessionID: sid, Query: "foxxycode:mcp", Lang: "ru", Limit: limit})
		return res
	}
	all := search(session.MaxMentionLimit)
	one := search(1)
	if len(one.Items) != 1 || one.Total != all.Total || one.Total <= 2 {
		t.Fatalf("paged total = %d with %d items; full total = %d", one.Total, len(one.Items), all.Total)
	}
}

// A steer batch queued while a deferred prompt runs answers the turn it was
// written for and keeps that turn's language: the deferred prompt's language
// is its own and lasts its run only.
func TestSteerAfterADeferredPromptKeepsTheTurnLanguage(t *testing.T) {
	var manager *session.Manager
	var languages []string
	runner := func(ctx context.Context, st *session.State, prompt []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
		st.AddMessage(acpToLLM(prompt))
		languages = append(languages, st.GetTurnLang())
		switch len(languages) {
		case 1:
			if _, _, err := manager.EnqueueTurnMessageWithMode(st.ID, "объясни это", session.QueueModeAfterTurn, nil); err != nil {
				t.Fatal(err)
			}
		case 2:
			if _, _, err := manager.EnqueueTurnMessageWithMode(st.ID, "one more thing", session.QueueModeSteer, nil); err != nil {
				t.Fatal(err)
			}
		}
		return string(acp.StopReasonEndTurn), nil
	}
	manager, _, root := newSubagentTestManagerWithRunner(t, runner)
	parent := newParent(t, manager, root)
	prompt := []acp.ContentBlock{{Type: acp.ContentTypeText, Text: "start the work"}}
	if _, err := manager.HandleSessionPromptWithSender(context.Background(), acp.SessionPromptParams{
		SessionID: parent.ID, Prompt: prompt,
	}, noopSender{}, nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{"en", "ru", "en"}; !slices.Equal(languages, want) {
		t.Fatalf("languages %v, want %v", languages, want)
	}
}

// A queued follow-up resolves its mentions under the language the message
// itself carries, whatever the answering run's language is: the same steer
// message attaches the same documentation whether the turn boundary or the
// mid-run read picks it up.
func TestQueuedFollowUpResolvesMentionsInTheMessageLanguage(t *testing.T) {
	var manager *session.Manager
	var attached []string
	runs := 0
	runner := func(ctx context.Context, st *session.State, prompt []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
		st.AddMessage(acpToLLM(prompt))
		runs++
		if runs == 1 {
			// A steer message written on a Russian surface, queued against an
			// English turn: its text is English on purpose, so only its lang
			// can ask for the Russian section.
			if _, _, _, err := manager.EnqueueFollowUpWithLocale(ctx, st.ID,
				"explain @foxxycode:features/mentions#what-the-model-receives",
				"web", session.QueueModeSteer, nil, "ru"); err != nil {
				t.Fatal(err)
			}
		}
		for _, b := range prompt {
			if b.Resource != nil && b.Resource.Mention != nil && b.Resource.Mention.Kind == mention.KindDoc {
				attached = append(attached, b.Resource.Mention.Name)
			}
		}
		return string(acp.StopReasonEndTurn), nil
	}
	manager, _, root := newSubagentTestManagerWithRunner(t, runner)
	parent := newParent(t, manager, root)
	prompt := []acp.ContentBlock{{Type: acp.ContentTypeText, Text: "start the work"}}
	if _, err := manager.HandleSessionPromptWithSender(context.Background(), acp.SessionPromptParams{
		SessionID: parent.ID, Prompt: prompt,
	}, noopSender{}, nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Упоминания > Что получает модель"}; !slices.Equal(attached, want) {
		t.Fatalf("attached %v, want the Russian section %v", attached, want)
	}
}

func TestQueuedBatchDeduplicatesAttachmentsByLanguage(t *testing.T) {
	var manager *session.Manager
	runs := 0
	docAttachments := 0
	runner := func(ctx context.Context, st *session.State, prompt []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
		runs++
		if runs == 1 {
			for i := 0; i < 2; i++ {
				if _, _, _, err := manager.EnqueueFollowUpWithLocale(ctx, st.ID, "explain @foxxycode:features/mentions#what-the-model-receives", "web", session.QueueModeSteer, nil, "ru"); err != nil {
					t.Fatal(err)
				}
			}
			return string(acp.StopReasonEndTurn), nil
		}
		for _, block := range prompt {
			if block.Resource != nil && block.Resource.Mention != nil && block.Resource.Mention.Kind == mention.KindDoc {
				docAttachments++
			}
		}
		return string(acp.StopReasonEndTurn), nil
	}
	manager, _, root := newSubagentTestManagerWithRunner(t, runner)
	parent := newParent(t, manager, root)
	if _, err := manager.HandleSessionPromptWithSender(context.Background(), acp.SessionPromptParams{SessionID: parent.ID, Prompt: []acp.ContentBlock{{Type: acp.ContentTypeText, Text: "start"}}}, noopSender{}, nil); err != nil {
		t.Fatal(err)
	}
	if runs != 2 || docAttachments != 1 {
		t.Fatalf("runs = %d attachments = %d, want 2 and 1", runs, docAttachments)
	}
}

// A turn carries a language: the surface's when it names one the
// documentation is written in, else the language the person wrote the prompt
// in, its mentions aside. It lasts exactly the turn.
func TestTurnLanguageIsTheSurfacesElseThePrompts(t *testing.T) {
	seen := make(chan string, 1)
	runner := func(_ context.Context, st *session.State, prompt []acp.ContentBlock, _ acp.UpdateSender) (string, error) {
		st.AddMessage(acpToLLM(prompt))
		seen <- st.GetTurnLang()
		return string(acp.StopReasonEndTurn), nil
	}
	m, _, root := newSubagentTestManagerWithRunner(t, runner)
	parent := newParent(t, m, root)
	for _, tc := range []struct {
		text, surface, want string
	}{
		{"explain @foxxycode:features/mentions", "", "en"},
		{"объясни @foxxycode:features/mentions", "", "ru"},
		{"explain @foxxycode:features/mentions", "ru-RU", "ru"},
		{"объясни это", "en_US.UTF-8", "en"},
		// A locale the documentation is not written in does not clamp a
		// Cyrillic prompt to English.
		{"объясни это", "uk", "ru"},
		{"explain this", "de", "en"},
	} {
		var opts *session.PromptRunOpts
		if tc.surface != "" {
			opts = &session.PromptRunOpts{Lang: tc.surface}
		}
		prompt := []acp.ContentBlock{{Type: acp.ContentTypeText, Text: tc.text}}
		if _, err := m.HandleSessionPromptWithSender(context.Background(),
			acp.SessionPromptParams{SessionID: parent.ID, Prompt: prompt}, noopSender{}, opts); err != nil {
			t.Fatal(err)
		}
		if got := <-seen; got != tc.want {
			t.Errorf("prompt %q from a %q surface: turn language %q, want %q", tc.text, tc.surface, got, tc.want)
		}
		if got := parent.GetTurnLang(); got != "" {
			t.Fatalf("the turn language outlived its turn: %q", got)
		}
	}
}
