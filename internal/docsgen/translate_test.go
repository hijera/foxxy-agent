package docsgen

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/hijera/foxxycode-agent/internal/config"
)

// translatedTree writes a small documentation tree with its Russian twin:
// a map of one group, a page outside docs/, the hub and its translation, and
// the Russian map. Every Russian file is current unless a test changes it.
func translatedTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, NavFile, "groups:\n  - id: g\n    title: Guide\n    summary: The guide.\n    pages:\n      - path: g/start.md\n        title: Start\n        summary: Run it.\n      - path: ../CONTRIBUTING.md\n        title: Contributing\n        summary: Outside.\n")
	write(t, root, "CONTRIBUTING.md", "# Contributing\n")
	write(t, root, HubFile, "# FoxxyCode documentation\n\nOne binary.\n\n<!-- docsgen:nav:start -->\n<!-- docsgen:nav:end -->\n")
	write(t, root, "docs/g/start.md", "# Start\n\nRun [it](#install).\n\n## Install\n\nDownload.\n\n### Details\n\nMore.\n")
	write(t, root, "docs/ru/nav.yaml", "groups:\n  g:\n    title: Руководство\n    summary: Руководство.\n    en:\n      title: Guide\n      summary: The guide.\npages:\n  g/start.md:\n    title: Начало\n    summary: Запустите.\n    en:\n      title: Start\n      summary: Run it.\n  ../CONTRIBUTING.md:\n    title: Участие\n    summary: Вне дерева.\n    en:\n      title: Contributing\n      summary: Outside.\n")
	ruStart := "# Начало\n\nЗапустите [это](#установка).\n\n## Установка\n\nСкачайте.\n\n### Подробности\n\nЕщё.\n"
	write(t, root, "docs/ru/g/start.md", ruStart+"\n"+StampLine(SourceDigest(readText(t, root, "docs/g/start.md")))+"\n")
	ruHub := "# Документация FoxxyCode\n\nОдин бинарник.\n\n<!-- docsgen:nav:start -->\n<!-- docsgen:nav:end -->\n"
	write(t, root, "docs/ru/README.md", ruHub+"\n"+StampLine(SourceDigest(readText(t, root, HubFile)))+"\n")
	return root
}

func readText(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func checkRussian(t *testing.T, root string) []Problem {
	t.Helper()
	nav, err := LoadNav(root)
	if err != nil {
		t.Fatal(err)
	}
	return CheckTranslation(root, nav, "ru", nil)
}

func wantProblem(t *testing.T, problems []Problem, file, fragment string) {
	t.Helper()
	for _, p := range problems {
		if p.File == file && strings.Contains(p.Message, fragment) {
			return
		}
	}
	t.Fatalf("no problem %q on %s in:\n%v", fragment, file, problems)
}

func TestACurrentTranslationPasses(t *testing.T) {
	root := translatedTree(t)
	for _, file := range []string{"docs/ru/llms.txt", "docs/ru/llms-full.txt"} {
		write(t, root, file, "published documentation")
	}
	if problems := checkRussian(t, root); len(problems) != 0 {
		t.Fatalf("a current translation has problems: %v", problems)
	}
	nav, _ := LoadNav(root)
	// The Russian tree is the translation's to check: the map check of the
	// English tree does not report its pages.
	for _, p := range CheckNav(root, nav) {
		if strings.HasPrefix(p.File, "docs/ru/") {
			t.Fatalf("CheckNav reports the Russian tree: %v", p)
		}
	}
}

func TestRussianConfigOutlineKeepsConfigurationKeys(t *testing.T) {
	const source = "# Config\n\n## Notes\n\n### `autocomplete`\n\n### `prompts`\n"
	const swapped = "# Конфигурация\n\n## Заметки\n\n### `prompts` (раздел)\n\n### `autocomplete`\n"
	const file = "docs/ru/reference/config.md"
	wantProblem(t, checkHeadings(file, ConfigRefFile, swapped, source), file, "must keep the configuration key")
}

// The digest follows what the English page says, not what docsgen generates
// into it or how the checkout ends its lines.
func TestSourceDigestIgnoresOnlyRealGeneratedBlocks(t *testing.T) {
	a := "# Page\n\n```md\n<!-- docsgen:nav:start -->\nold example\n<!-- docsgen:nav:end -->\n```\n"
	b := strings.Replace(a, "old example", "new example", 1)
	if SourceDigest(a) == SourceDigest(b) {
		t.Fatal("edited fenced example has the same source digest")
	}
}

func TestStampOnlyAtDocumentEnd(t *testing.T) {
	text := "# Page\n\n```md\n<!-- docsgen:source sha256=0123456789abcdef -->\n```\n"
	if _, ok := ReadStamp(text); ok {
		t.Fatal("stamp example inside a fence was read as the page stamp")
	}
	if got := SetStamp(text, "fedcba9876543210"); !strings.Contains(got, "0123456789abcdef") {
		t.Fatal("stamping deleted the example")
	}
	stamped := SetStamp("# Page\n\nText.\n", "fedcba9876543210")
	if normalizeSource(stamped) != normalizeSource("# Page\n\nText.\n") {
		t.Fatal("a stamp-only edit counts as translated prose")
	}
}

func TestSourceDigestIgnoresGeneratedBlocksAndLineEndings(t *testing.T) {
	a := SourceDigest("# Page\n\nText.\n\n<!-- docsgen:config:start -->\n| old table |\n<!-- docsgen:config:end -->\n")
	b := SourceDigest("# Page\r\n\r\nText.  \r\n\r\n<!-- docsgen:config:start -->\r\n| new table |\r\n| row |\r\n<!-- docsgen:config:end -->\r\n\r\n")
	if a != b {
		t.Fatalf("digest changed with the generated block or the line endings: %s %s", a, b)
	}
	if c := SourceDigest("# Page\n\nOther text.\n"); c == a {
		t.Fatal("digest did not change with the text")
	}
	if len(a) != 16 {
		t.Fatalf("digest %q is not 16 hex characters", a)
	}
	if got := StampLine("0123456789abcdef"); got != "<!-- docsgen:source sha256=0123456789abcdef -->" {
		t.Fatalf("StampLine = %q", got)
	}
	if d, ok := ReadStamp("# P\n\ntext\n\n<!-- docsgen:source sha256=0123456789abcdef -->\n"); !ok || d != "0123456789abcdef" {
		t.Fatalf("ReadStamp = %q %v", d, ok)
	}
}

func TestAnEnglishChangeMakesItsTranslationStale(t *testing.T) {
	root := translatedTree(t)
	write(t, root, "docs/g/start.md", "# Start\n\nRun [it](#install) twice.\n\n## Install\n\nDownload.\n\n### Details\n\nMore.\n")
	problems := checkRussian(t, root)
	wantProblem(t, problems, "docs/ru/g/start.md", "translates an older docs/g/start.md")
	for _, p := range problems {
		if strings.Contains(p.Message, "docs-stamp") {
			t.Fatalf("the report offers the restamp as the next step: %v", p)
		}
	}
	// The hub's introduction is translated too.
	write(t, root, HubFile, "# FoxxyCode documentation\n\nOne static binary.\n\n<!-- docsgen:nav:start -->\n<!-- docsgen:nav:end -->\n")
	wantProblem(t, checkRussian(t, root), "docs/ru/README.md", "translates an older docs/README.md")
}

func TestPublishedLLMSFilesAreNotReportedAsForeignTranslations(t *testing.T) {
	root := translatedTree(t)
	write(t, root, "docs/ru/llms.txt", "index\n")
	write(t, root, "docs/ru/llms-full.txt", "everything\n")
	if problems := checkRussian(t, root); len(problems) != 0 {
		t.Fatalf("published llms files are reported as foreign: %v", problems)
	}
}

func TestATranslationMustExistAndStartWithItsTitle(t *testing.T) {
	root := translatedTree(t)
	if err := os.Remove(filepath.Join(root, "docs/ru/g/start.md")); err != nil {
		t.Fatal(err)
	}
	wantProblem(t, checkRussian(t, root), "docs/ru/g/start.md", "missing")

	root = translatedTree(t)
	write(t, root, "docs/ru/g/start.md", strings.Replace(readText(t, root, "docs/ru/g/start.md"), "# Начало", "# Старт", 1))
	wantProblem(t, checkRussian(t, root), "docs/ru/g/start.md", "# Начало")

	root = translatedTree(t)
	write(t, root, "docs/ru/g/orphan.md", "# Сирота\n")
	write(t, root, "docs/ru/notes.txt", "x\n")
	problems := checkRussian(t, root)
	wantProblem(t, problems, "docs/ru/g/orphan.md", "no English page")
	wantProblem(t, problems, "docs/ru/notes.txt", "does not belong")

	root = translatedTree(t)
	write(t, root, "docs/ru/g/start.md", strings.TrimSuffix(strings.SplitAfter(readText(t, root, "docs/ru/g/start.md"), "Ещё.\n")[0], ""))
	wantProblem(t, checkRussian(t, root), "docs/ru/g/start.md", "no stamp")
}

func TestTheRussianMapFollowsTheEnglishOne(t *testing.T) {
	root := translatedTree(t)
	write(t, root, NavFile, strings.Replace(readText(t, root, NavFile), "summary: Run it.", "summary: Run it now.", 1))
	wantProblem(t, checkRussian(t, root), "docs/ru/nav.yaml", "g/start.md")

	root = translatedTree(t)
	write(t, root, NavFile, readText(t, root, NavFile)+"      - path: g/more.md\n        title: More\n        summary: More.\n")
	write(t, root, "docs/g/more.md", "# More\n")
	problems := checkRussian(t, root)
	wantProblem(t, problems, "docs/ru/nav.yaml", "no entry for page g/more.md")
	wantProblem(t, problems, "docs/ru/g/more.md", "missing")
}

func TestHeadingsMustMatchTheSource(t *testing.T) {
	root := translatedTree(t)
	ru := readText(t, root, "docs/ru/g/start.md")
	write(t, root, "docs/ru/g/start.md", strings.Replace(ru, "### Подробности", "## Подробности", 1))
	wantProblem(t, checkRussian(t, root), "docs/ru/g/start.md", "heading 3")

	root = translatedTree(t)
	write(t, root, "docs/ru/g/start.md", strings.Replace(ru, "### Подробности\n\nЕщё.\n", "", 1))
	wantProblem(t, checkRussian(t, root), "docs/ru/g/start.md", "headings")

	// A heading left in Latin script that spells another heading's shared
	// anchor could not be addressed by its own.
	root = translatedTree(t)
	write(t, root, "docs/ru/g/start.md", strings.Replace(ru, "### Подробности", "### Install", 1))
	wantProblem(t, checkRussian(t, root), "docs/ru/g/start.md", "#install")
}

func TestRussianTypographyOutsideCode(t *testing.T) {
	root := translatedTree(t)
	ru := readText(t, root, "docs/ru/g/start.md")
	bad := strings.Replace(ru, "Скачайте.", "Скачайте — «архив», он агентский.\n\n---\n\nТак. `a — b` в коде можно.", 1)
	write(t, root, "docs/ru/g/start.md", bad)
	problems := checkRussian(t, root)
	for _, want := range []string{"em dash", "guillemet", "агентск", "horizontal rule"} {
		wantProblem(t, problems, "docs/ru/g/start.md", want)
	}
	for _, p := range problems {
		if strings.Contains(p.Message, "a — b") {
			t.Fatalf("inline code was checked: %v", p)
		}
	}
}

func TestRussianImageAltTextIsTranslated(t *testing.T) {
	root := translatedTree(t)
	ru := readText(t, root, "docs/ru/g/start.md")
	bad := strings.Replace(ru, "Скачайте.", "Скачайте.\n\n![A board in the Files window](../../assets/a.png)\n\n"+
		"![Доска в окне \"Файлы\"](../../assets/b.png) ![dark](../../assets/c.png)\n\n"+
		"```markdown\n![An example in a code block](x.png)\n```", 1)
	write(t, root, "docs/ru/g/start.md", bad)
	problems := checkRussian(t, root)
	wantProblem(t, problems, "docs/ru/g/start.md", "A board in the Files window")
	for _, p := range problems {
		for _, fine := range []string{"Доска", "dark", "An example in a code block"} {
			if strings.Contains(p.Message, fine) {
				t.Fatalf("a translated, one-word or fenced alt text was reported: %v", p)
			}
		}
	}
}

func TestConfigDescriptionsFollowTheSchema(t *testing.T) {
	schema := []byte(`{"type":"object","properties":{
	  "agent":{"type":"object","description":"The loop.","properties":{
	    "max_turns":{"type":"integer","description":"Cap on rounds."}}}}}`)
	root := translatedTree(t)
	write(t, root, "docs/ru/config-descriptions.yaml", "agent:\n  en: \"The loop.\"\n  ru: \"Цикл.\"\nagent.max_turns:\n  en: \"Cap on rounds.\"\n  ru: \"Предел ходов.\"\n")
	if problems := CheckConfigDescriptions(root, "ru", schema); len(problems) != 0 {
		t.Fatalf("current descriptions: %v", problems)
	}
	write(t, root, "docs/ru/config-descriptions.yaml", "agent:\n  en: \"The old loop.\"\n  ru: \"Цикл.\"\ngone.key:\n  en: \"x\"\n  ru: \"y\"\n")
	problems := CheckConfigDescriptions(root, "ru", schema)
	wantProblem(t, problems, "docs/ru/config-descriptions.yaml", "agent: the English description changed")
	wantProblem(t, problems, "docs/ru/config-descriptions.yaml", "agent.max_turns: no Russian description")
	wantProblem(t, problems, "docs/ru/config-descriptions.yaml", "gone.key: not a key of the schema")
}

func TestRussianConfigReferenceUsesTheTranslation(t *testing.T) {
	schema := `{"type":"object","properties":{
	  "logger":{"type":"object","description":"Logging.","properties":{
	    "level":{"type":"string","enum":["debug","info"],"description":"Verbosity."},
	    "outputs":{"type":"array","items":{"type":"string"},"description":"Sinks."}}},
	  "agent":{"type":"object","properties":{"max_turns":{"type":["integer","null"],"description":"Cap."}}}}}`
	ru := map[string]string{"logger": "Журнал.", "logger.level": "Подробность.", "logger.outputs": "Приёмники.", "agent.max_turns": "Предел."}
	out, err := ConfigReferenceLang([]byte(schema), map[string]string{"logger.level": "info"}, "ru", ru)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"### `logger`\n\nЖурнал.",
		"| Ключ | Тип | По умолчанию | Описание |",
		"| `logger.level` | строка, одно из `debug`, `info` | info | Подробность. |",
		"| `logger.outputs` | список строк |  | Приёмники. |",
		"| `agent.max_turns` | целое число или null |  | Предел. |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

// The Russian changelog is derived from the English one, offline: a Russian
// title and introduction, the release notes as published.
func TestRussianChangelogKeepsTheReleaseNotes(t *testing.T) {
	en := "# Changelog\n\nRelease notes of every published version.\n\n## v1.2.0 - 2026-10-01\n\nFixed — a thing.\n\n[Release page](https://example/1).\n"
	ru := RussianChangelog(en)
	if !strings.HasPrefix(ru, "# История изменений\n\n") {
		t.Fatalf("title:\n%s", ru)
	}
	if !strings.HasSuffix(ru, "## v1.2.0 - 2026-10-01\n\nFixed — a thing.\n\n[Release page](https://example/1).\n") {
		t.Fatalf("release notes not kept as published:\n%s", ru)
	}
}

func TestRussianHubLinksRootPagesFromItsFolder(t *testing.T) {
	root := translatedTree(t)
	nav, err := LoadNav(root)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := LoadTranslatedNav(root, "ru")
	if err != nil {
		t.Fatal(err)
	}
	hub := RenderHubLang(nav, tr)
	for _, want := range []string{"## Руководство\n\nРуководство.\n", "- [Начало](g/start.md) - Запустите.", "- [Участие](../../CONTRIBUTING.md) - Вне дерева."} {
		if !strings.Contains(hub, want) {
			t.Fatalf("missing %q in the Russian hub:\n%s", want, hub)
		}
	}
}

// A stamp is written only over a page whose translation moved since HEAD,
// unless the caller says the English change needs no Russian one.
func TestStampRefusesAnUnchangedTranslation(t *testing.T) {
	root := translatedTree(t)
	gitInit(t, root)
	gitCommitAll(t, root)
	write(t, root, "docs/g/start.md", "# Start\n\nRun [it](#install) now.\n\n## Install\n\nDownload.\n\n### Details\n\nMore.\n")
	if _, err := Stamp(root, []string{"docs/ru/g/start.md"}, false); err == nil || !strings.Contains(err.Error(), "-unchanged") {
		t.Fatalf("an unchanged translation was stamped: %v", err)
	}
	if _, err := Stamp(root, []string{"docs/ru/g/start.md"}, true); err != nil {
		t.Fatalf("-unchanged: %v", err)
	}
	if problems := checkRussian(t, root); len(problems) != 0 {
		t.Fatalf("after the stamp: %v", problems)
	}
	write(t, root, "docs/g/start.md", "# Start\n\nRun [it](#install) at once.\n\n## Install\n\nDownload.\n\n### Details\n\nMore.\n")
	write(t, root, "docs/ru/g/start.md", strings.Replace(readText(t, root, "docs/ru/g/start.md"), "Запустите", "Сразу запустите", 1))
	if _, err := Stamp(root, []string{"docs/ru/g/start.md"}, false); err != nil {
		t.Fatalf("a changed translation was refused: %v", err)
	}
	if _, err := Stamp(root, []string{"docs/g/start.md"}, false); err == nil {
		t.Fatal("an English page was stamped")
	}
}

func gitCommitAll(t *testing.T, root string) {
	t.Helper()
	for _, args := range [][]string{
		{"-c", "user.email=t@example.com", "-c", "user.name=t", "add", "-A"},
		{"-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-q", "-m", "tree"},
	} {
		if out, err := gitCmd(root, args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func TestSiteRendersTheRussianLayer(t *testing.T) {
	root := translatedTree(t)
	nav, err := LoadNav(root)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := LoadTranslatedNav(root, "ru")
	if err != nil {
		t.Fatal(err)
	}
	hub := readText(t, root, "docs/ru/README.md")
	idx := RenderLLMSIndexLang(nav, tr, "ru", hub, DefaultRawBase)
	if !strings.Contains(idx, "- [Начало](https://raw.githubusercontent.com/hijera/foxxy-agent/main/docs/ru/g/start.md): Запустите.") {
		t.Fatalf("ru/llms.txt:\n%s", idx)
	}
	full, err := RenderLLMSFullLang(nav, tr, "ru", func(rel string) (string, error) {
		return readText(t, root, rel), nil
	}, DefaultRawBase)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(full, "Скачайте.") || strings.Contains(full, "docsgen:source") {
		t.Fatalf("ru/llms-full.txt:\n%s", full)
	}
}

// The site layer is rendered from the tree as the run leaves it, under the
// raw base the run names: a Russian page whose links the run made right reads
// that way in ru/llms-full.txt, though the disk still holds the link as the
// translator copied it.
func TestSiteLayerFollowsTheRunsTree(t *testing.T) {
	root := translatedTree(t)
	write(t, root, ConfigRefFile, "# Config\n\n<!-- docsgen:"+MarkerConfig+":start -->\n<!-- docsgen:"+MarkerConfig+":end -->\n")
	write(t, root, AssetIndex, "# Assets\n\n<!-- docsgen:"+MarkerAssets+":start -->\n<!-- docsgen:"+MarkerAssets+":end -->\n")
	// The translator copied the English link; the run makes it Russian.
	write(t, root, "docs/ru/g/start.md", strings.Replace(readText(t, root, "docs/ru/g/start.md"), "[это](#установка)", "[это](#install)", 1))
	const raw = "https://example.test/raw/branch"
	res, err := Generate(Options{Root: root, SkipCLI: true, RawBase: raw})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Files["docs/ru/g/start.md"], "[это](#установка)") {
		t.Fatalf("the run localizes the link:\n%s", res.Files["docs/ru/g/start.md"])
	}
	full := res.Files["docs/ru/llms-full.txt"]
	for _, want := range []string{"Source: " + raw + "/docs/ru/g/start.md", "Запустите [это](#установка)."} {
		if !strings.Contains(full, want) {
			t.Errorf("ru/llms-full.txt lacks %q:\n%s", want, full)
		}
	}
	if strings.Contains(full, "(#install)") {
		t.Errorf("ru/llms-full.txt reads the page from the disk, not from the run:\n%s", full)
	}
	if idx := res.Files["docs/ru/llms.txt"]; !strings.Contains(idx, "- [Начало]("+raw+"/docs/ru/g/start.md): Запустите.") {
		t.Errorf("ru/llms.txt under the run's raw base:\n%s", idx)
	}
}

// The links a run checks are the ones it leaves behind: a translator copies
// the English page's anchors, the same run makes them Russian, and that run
// reports nothing, though the disk still holds the links as copied. Checked
// against the disk, the first make docs after a translation failed and the
// second one passed.
func TestGenerateChecksTheLinksTheRunLeaves(t *testing.T) {
	root := translatedTree(t)
	write(t, root, ConfigRefFile, "# Config\n\n<!-- docsgen:"+MarkerConfig+":start -->\n<!-- docsgen:"+MarkerConfig+":end -->\n")
	write(t, root, AssetIndex, "# Assets\n\n<!-- docsgen:"+MarkerAssets+":start -->\n<!-- docsgen:"+MarkerAssets+":end -->\n")
	copied := strings.Replace(readText(t, root, "docs/ru/g/start.md"), "[это](#установка)", "[это](#install), [подробнее](start.md#details)", 1)
	write(t, root, "docs/ru/g/start.md", copied)
	res, err := Generate(Options{Root: root, SkipCLI: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Files["docs/ru/g/start.md"], "[это](#установка), [подробнее](start.md#подробности)") {
		t.Fatalf("the run localizes the links:\n%s", res.Files["docs/ru/g/start.md"])
	}
	for _, p := range res.Problems {
		if strings.Contains(p.Message, "anchor") {
			t.Errorf("a link the run made right is reported: %v", p)
		}
	}
	// A link the run cannot make right is still reported.
	write(t, root, "docs/ru/g/start.md", strings.Replace(copied, "(#install)", "(#nowhere)", 1))
	res, err = Generate(Options{Root: root, SkipCLI: true})
	if err != nil {
		t.Fatal(err)
	}
	wantProblem(t, res.Problems, "docs/ru/g/start.md", "#nowhere")
}

func TestRussianLLMSNoteNamesOriginalRootPages(t *testing.T) {
	root := translatedTree(t)
	nav, err := LoadNav(root)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := LoadTranslatedNav(root, "ru")
	if err != nil {
		t.Fatal(err)
	}
	idx := RenderLLMSIndexLang(nav, tr, "ru", readText(t, root, "docs/ru/README.md"), DefaultRawBase)
	if !strings.Contains(idx, "Страницы из корня репозитория даны в оригинале") {
		t.Fatalf("the note does not admit English root pages:\n%s", idx)
	}
}

// A missing translation is left to CheckTranslation; any other failure to
// read a page fails the render instead of shortening ru/llms-full.txt.
func TestLLMSFullLangFailsOnAnUnreadablePage(t *testing.T) {
	root := translatedTree(t)
	nav, err := LoadNav(root)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := LoadTranslatedNav(root, "ru")
	if err != nil {
		t.Fatal(err)
	}
	missing := func(rel string) (string, error) { return "", &fs.PathError{Op: "open", Path: rel, Err: fs.ErrNotExist} }
	if _, err := RenderLLMSFullLang(nav, tr, "ru", missing, DefaultRawBase); err != nil {
		t.Fatalf("a missing page is skipped: %v", err)
	}
	unreadable := func(rel string) (string, error) {
		return "", &fs.PathError{Op: "open", Path: rel, Err: fs.ErrPermission}
	}
	if _, err := RenderLLMSFullLang(nav, tr, "ru", unreadable, DefaultRawBase); err == nil || !strings.Contains(err.Error(), "docs/ru/g/start.md") {
		t.Fatalf("an unreadable page fails the render: %v", err)
	}
}

// A translator copies the links of the English page; make docs makes them
// right for the translation's folder.
func TestLocalizeLinksForTheTranslationFolder(t *testing.T) {
	root := translatedTree(t)
	write(t, root, "docs/assets/shot.png", "png")
	write(t, root, "docs/plans/design.md", "# Design\n")
	write(t, root, "internal/x.go", "package x\n")
	write(t, root, "README.md", "# FoxxyCode\n\n## Install\n")
	ru := "# Начало\n\nСм. [выше](#install), [это](#установка), [страницу](start.md#details), [хаб](../README.md), [корень](../../README.md#install), [план](../plans/design.md), [код](../../internal/x.go), [`x.go`](../../internal/x.go), [сайт](https://foxxycode.dev/docs/x#install), `[код](#install)`.\n\n![снимок](../assets/shot.png)\n\n```\n[x](../assets/shot.png)\n```\n\n## Установка\n\nСкачайте.\n\n### Подробности\n\nЕщё.\n"
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, rel))
		return err == nil
	}
	read := func(rel string) (string, error) {
		if rel == "docs/ru/g/start.md" {
			return ru, nil
		}
		b, err := os.ReadFile(filepath.Join(root, rel))
		return string(b), err
	}
	got := localizeLinks("docs/ru/g/start.md", ru, read, exists)
	for _, want := range []string{
		"[выше](#установка)",
		"[это](#установка)",
		"[страницу](start.md#подробности)",
		"[хаб](../README.md)",
		"[корень](../../../README.md#install)",
		"[план](../../plans/design.md)",
		"[код](../../../internal/x.go)",
		"[`x.go`](../../../internal/x.go)",
		"[сайт](https://foxxycode.dev/docs/x#install)",
		"`[код](#install)`",
		"![снимок](../../assets/shot.png)",
		"[x](../assets/shot.png)\n```",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	write(t, root, "docs/assets/my shot.png", "png")
	ruWithSpace := strings.Replace(ru, "../assets/shot.png", "../assets/my%20shot.png", 1)
	gotWithSpace := localizeLinks("docs/ru/g/start.md", ruWithSpace, read, exists)
	if !strings.Contains(gotWithSpace, "![снимок](../../assets/my%20shot.png)") {
		t.Errorf("a percent-encoded path lost its encoding:\n%s", gotWithSpace)
	}

	if again := localizeLinks("docs/ru/g/start.md", got, func(rel string) (string, error) {
		if rel == "docs/ru/g/start.md" {
			return got, nil
		}
		return read(rel)
	}, exists); again != got {
		t.Fatalf("not idempotent:\n%s", again)
	}
}

func TestLocalizeLinksPreservesValidTranslationDestination(t *testing.T) {
	exists := func(rel string) bool { return rel == "docs/nav.yaml" || rel == "nav.yaml" }
	read := func(string) (string, error) { return "", nil }
	got := localizeLinks("docs/ru/README.md", "[nav](../nav.yaml)", read, exists)
	if got != "[nav](../nav.yaml)" {
		t.Fatalf("link retargeted: %s", got)
	}
}

func TestLocalizeAndCheckAngleBracketDestination(t *testing.T) {
	const text = "[screenshot](<../assets/setup screen.png>)"
	exists := func(rel string) bool { return rel == "docs/assets/setup screen.png" }
	read := func(string) (string, error) { return "", nil }
	got := localizeLinks("docs/ru/features/setup.md", text, read, exists)
	if !strings.Contains(got, "../../assets/") {
		t.Fatalf("link was not localized: %s", got)
	}
	problems := checkLinks([]string{"docs/ru/features/setup.md"}, func(string) (string, error) { return text, nil }, func(string) bool { return false })
	if len(problems) == 0 {
		t.Fatal("broken angle-bracket destination was not checked")
	}
}

func TestTranslationIgnoresLocalScratch(t *testing.T) {
	root := translatedTree(t)
	if err := initGitRepo(root); err != nil {
		t.Fatal(err)
	}
	write(t, root, ".git/info/exclude", "docs/ru/notes.md\n")
	write(t, root, "docs/ru/notes.md", "# Local scratch\n")
	if problems := checkRussian(t, root); len(problems) != 0 {
		t.Fatalf("ignored translation scratch reported: %v", problems)
	}
}

func TestTranslationRejectsDuplicatedHeadingForDifferentSections(t *testing.T) {
	source := "# Page\n\n## Install\n\n## Upgrade\n"
	translation := "# Страница\n\n## Установка\n\n## Установка\n"
	wantProblem(t, checkHeadings("docs/ru/page.md", "docs/page.md", translation, source), "docs/ru/page.md", "translate different headings")
}

func TestCheckLinksUsesGeneratedPagesAndAnchors(t *testing.T) {
	const page = "docs/ru/g/start.md"
	files := map[string]string{
		page:                "[Следом](next.md#далее)\n\n[На странице](#установка)\n\n## Установка\n",
		"docs/ru/g/next.md": "## Далее\n",
	}
	read := func(rel string) (string, error) {
		return files[rel], nil
	}
	exists := func(rel string) bool {
		_, ok := files[rel]
		return ok
	}
	if problems := checkLinks([]string{page}, read, exists); len(problems) != 0 {
		t.Fatalf("generated links rejected: %v", problems)
	}
}

// writeConfigDescriptions writes the translated schema descriptions the check
// holds to the schema: en: as the schema says it, ru: a translation of its
// own. enOverride replaces the English text of a key: a description that moved
// and left its translation behind.
func writeConfigDescriptions(t *testing.T, root string, schemaJSON []byte, enOverride map[string]string) {
	t.Helper()
	set, err := schemaDescriptions(schemaJSON)
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]configDescription{}
	for _, k := range set.keys {
		en := set.text[k]
		if older, ok := enOverride[k]; ok {
			en = older
		}
		entries[k] = configDescription{En: en, Tr: "Перевод описания."}
	}
	data, err := yaml.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ConfigDescriptionsFile("ru"), string(data))
}

func TestStaleTranslationsWarnDefersSourceOutlineChanges(t *testing.T) {
	root := translatedTree(t)
	write(t, root, "docs/g/start.md", readText(t, root, "docs/g/start.md")+"\n## Troubleshooting\n")
	problems := checkRussian(t, root)
	if len(problems) == 0 {
		t.Fatal("the stale translation was not reported")
	}
	for _, p := range problems {
		if !IsStaleTranslation(p) {
			t.Fatalf("source outline change stayed fatal in warn mode: %v", p)
		}
	}
}

func TestStampWritesANewTranslationAbsentFromHead(t *testing.T) {
	root := translatedTree(t)
	if err := initGitRepo(root); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, root)
	write(t, root, "docs/g/new.md", "# New page\n\nEnglish text.\n")
	write(t, root, "docs/ru/g/new.md", "# Новая страница\n\nРусский текст.\n")
	report, err := Stamp(root, []string{"docs/ru/g/new.md"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(report) != 1 || report[0] != "docs/ru/g/new.md: stamped" {
		t.Fatalf("report = %v", report)
	}
	text := readText(t, root, "docs/ru/g/new.md")
	stamp, ok := ReadStamp(text)
	if !ok || stamp != SourceDigest(readText(t, root, "docs/g/new.md")) {
		t.Fatalf("stamp = %q, %v; page:\n%s", stamp, ok, text)
	}
}

func TestStampRefusesMechanicalLinkRewriteAsTranslation(t *testing.T) {
	root := translatedTree(t)
	write(t, root, "docs/plans/design.md", "# Design\n")
	write(t, root, "plans/design.md", "# Another design\n")
	ru := readText(t, root, "docs/ru/g/start.md") + "\n[план](../plans/design.md)\n"
	write(t, root, "docs/ru/g/start.md", ru)
	if err := initGitRepo(root); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, root)
	write(t, root, "docs/g/start.md", readText(t, root, "docs/g/start.md")+"\nEnglish change.\n")
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, rel))
		return err == nil
	}
	read := func(rel string) (string, error) {
		b, err := os.ReadFile(filepath.Join(root, rel))
		return string(b), err
	}
	localized := localizeLinks("docs/ru/g/start.md", ru, read, exists)
	write(t, root, "docs/ru/g/start.md", localized)
	head, err := gitCmd(root, "show", "HEAD:docs/ru/g/start.md")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("same after localization: %v\nHEAD:\n%s\nCURRENT:\n%s", normalizeSource(localizeLinks("docs/ru/g/start.md", head, read, exists)) == normalizeSource(localized), normalizeSource(localizeLinks("docs/ru/g/start.md", head, read, exists)), normalizeSource(localized))
	if _, err := Stamp(root, []string{"docs/ru/g/start.md"}, false); err == nil {
		t.Fatal("a link-only rewrite allowed stamping an untranslated English change")
	}
}

// Every class that only says a translation is behind its English page is a
// warning under -stale-translations warn: a translated title or summary still
// following older English text, a schema description still translating the old
// one. A translation that is missing is missing, not behind, and stays an
// error; without the flag every one of them is an error.
func TestStaleTranslationsWarnClassifiesEveryBehindClass(t *testing.T) {
	schema := config.ConfigSchemaJSON()
	tree := func(t *testing.T) string {
		t.Helper()
		root := translatedTree(t)
		write(t, root, ConfigRefFile, "# Config\n\n<!-- docsgen:"+MarkerConfig+":start -->\n<!-- docsgen:"+MarkerConfig+":end -->\n")
		write(t, root, AssetIndex, "# Assets\n\n<!-- docsgen:"+MarkerAssets+":start -->\n<!-- docsgen:"+MarkerAssets+":end -->\n")
		// The config reference is a page of the map like any other: its entry,
		// its translation and its stamp are part of the fixture, or the tree
		// has problems of its own.
		write(t, root, NavFile, readText(t, root, NavFile)+
			"      - path: reference/config.md\n        title: Config\n        summary: The configuration.\n")
		write(t, root, TranslatedNavFile("ru"), readText(t, root, TranslatedNavFile("ru"))+
			"  reference/config.md:\n    title: Конфигурация\n    summary: Конфигурация.\n    en:\n      title: Config\n      summary: The configuration.\n")
		write(t, root, TranslationDir("ru")+"reference/config.md",
			"# Конфигурация\n\n<!-- docsgen:"+MarkerConfig+":start -->\n<!-- docsgen:"+MarkerConfig+":end -->\n\n"+
				StampLine(SourceDigest(readText(t, root, ConfigRefFile)))+"\n")
		writeConfigDescriptions(t, root, schema, nil)
		return root
	}
	behind := func(t *testing.T) string {
		t.Helper()
		root := tree(t)
		// The English text moved on under both translations: the summary of
		// the map entry, the description of the schema key.
		write(t, root, NavFile, strings.Replace(readText(t, root, NavFile), "summary: Run it.", "summary: Run it now.", 1))
		set, err := schemaDescriptions(schema)
		if err != nil {
			t.Fatal(err)
		}
		writeConfigDescriptions(t, root, schema, map[string]string{set.keys[0]: "An older description."})
		return root
	}
	generate := func(t *testing.T, root string, warn bool) *Result {
		t.Helper()
		res, err := Generate(Options{Root: root, SkipCLI: true, StaleTranslationsWarn: warn})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	has := func(problems []Problem, fragment string) bool {
		for _, p := range problems {
			if strings.Contains(p.Message, fragment) {
				return true
			}
		}
		return false
	}

	t.Run("warn reports the drifts as warnings only", func(t *testing.T) {
		res := generate(t, behind(t), true)
		if len(res.Problems) != 0 {
			t.Fatalf("fatal problems in warn mode: %v", res.Problems)
		}
		for _, want := range []string{"the English title or summary changed", "the English description changed"} {
			if !has(res.Warnings, want) {
				t.Errorf("no warning %q in: %v", want, res.Warnings)
			}
		}
		if len(res.Warnings) != 2 {
			t.Fatalf("warnings = %v, want the two drifts only", res.Warnings)
		}
	})

	t.Run("warn keeps a missing translation an error", func(t *testing.T) {
		root := tree(t)
		if err := os.Remove(filepath.Join(root, "docs/ru/g/start.md")); err != nil {
			t.Fatal(err)
		}
		res := generate(t, root, true)
		if !has(res.Problems, "missing: the ru translation of docs/g/start.md") {
			t.Fatalf("a missing translation was downgraded: %v", res.Problems)
		}
		if len(res.Warnings) != 0 {
			t.Fatalf("a missing translation became a warning: %v", res.Warnings)
		}
	})

	t.Run("error mode keeps the drifts errors", func(t *testing.T) {
		res := generate(t, behind(t), false)
		if len(res.Warnings) != 0 {
			t.Fatalf("warnings without the flag: %v", res.Warnings)
		}
		for _, want := range []string{"the English title or summary changed", "the English description changed"} {
			if !has(res.Problems, want) {
				t.Errorf("no problem %q in: %v", want, res.Problems)
			}
		}
	})
}

// A link destination the English page escapes stays escaped for the
// translation: the lookup decodes it, but the recomputed relative path is
// written back escaped, since a raw space ends the destination in every
// Markdown parser. The fragment is left as it is written.
func TestLocalizeLinksKeepsEscapedLinkPaths(t *testing.T) {
	root := translatedTree(t)
	write(t, root, "docs/assets/setup screen.png", "png")
	ru := "# Начало\n\n![снимок](../assets/setup%20screen.png), [шот](../assets/setup%20screen.png#top).\n\n## Установка\n\nСкачайте.\n\n### Подробности\n\nЕщё.\n"
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, rel))
		return err == nil
	}
	read := func(rel string) (string, error) {
		if rel == "docs/ru/g/start.md" {
			return ru, nil
		}
		b, err := os.ReadFile(filepath.Join(root, rel))
		return string(b), err
	}
	got := localizeLinks("docs/ru/g/start.md", ru, read, exists)
	for _, want := range []string{
		"![снимок](../../assets/setup%20screen.png)",
		"[шот](../../assets/setup%20screen.png#top)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "setup screen.png") {
		t.Fatalf("the destination holds a raw space:\n%s", got)
	}
	if again := localizeLinks("docs/ru/g/start.md", got, func(rel string) (string, error) {
		if rel == "docs/ru/g/start.md" {
			return got, nil
		}
		return read(rel)
	}, exists); again != got {
		t.Fatalf("not idempotent:\n%s", again)
	}
}

func TestUnmatchedGeneratedMarkerKeepsTheTailInTheDigest(t *testing.T) {
	a := "# Page\n\n<!-- docsgen:nav:start -->\nfirst tail\n"
	b := strings.Replace(a, "first tail", "second tail", 1)
	if SourceDigest(a) == SourceDigest(b) {
		t.Fatal("the unmatched marker swallowed the changed tail")
	}
}

func TestStampRefusesAnUnclosedFence(t *testing.T) {
	text := "# Page\n\n```md\n<!-- docsgen:source sha256=0123456789abcdef -->\n"
	if _, ok := ReadStamp(text); ok {
		t.Fatal("a stamp inside an unclosed fence was accepted")
	}
	if got := SetStamp(text, "fedcba9876543210"); got != text {
		t.Fatal("stamping changed a page with an unclosed fence")
	}
}

func TestUnclosedFenceIsDiagnosedAndItsStampStaysOutOfLLMS(t *testing.T) {
	root := translatedTree(t)
	write(t, root, "docs/ru/g/start.md", "# Начало\n\n```md\n"+StampLine("0123456789abcdef")+"\n")
	foundFence := false
	for _, p := range checkRussian(t, root) {
		if strings.Contains(p.Message, "unclosed code fence") {
			foundFence = true
			if strings.Contains(p.Message, "docs-stamp") {
				t.Fatalf("an unclosed fence recommends the stamping command that refuses it: %v", p)
			}
		}
	}
	if !foundFence {
		t.Fatal("the unclosed fence was not diagnosed directly")
	}
	nav, err := LoadNav(root)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := LoadTranslatedNav(root, "ru")
	if err != nil {
		t.Fatal(err)
	}
	full, err := RenderLLMSFullLang(nav, tr, "ru", func(rel string) (string, error) {
		return readText(t, root, rel), nil
	}, DefaultRawBase)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(full, "docsgen:source") {
		t.Fatalf("an unprocessed page retained its stamp: %s", full)
	}
}

func TestLocalizeCopiedNonMarkdownLinkKeepsItsEnglishDestination(t *testing.T) {
	files := map[string]string{
		"docs/contributing/documentation.md":    "[map](../nav.yaml)",
		"docs/ru/contributing/documentation.md": "[карта](../nav.yaml)",
		"docs/nav.yaml":                         "english",
		"docs/ru/nav.yaml":                      "russian",
		"docs/README.md":                        "[map](../nav.yaml)\n\nExample: nav.yaml.bak",
		"docs/ru/README.md":                     "[карта](./nav.yaml)",
	}
	read := func(rel string) (string, error) { return files[rel], nil }
	exists := func(rel string) bool { _, ok := files[rel]; return ok }
	copied := localizeLinks("docs/ru/contributing/documentation.md", files["docs/ru/contributing/documentation.md"], read, exists)
	if !strings.Contains(copied, "../../nav.yaml") {
		t.Fatalf("copied English link was retargeted: %s", copied)
	}
	if again := localizeLinks("docs/ru/contributing/documentation.md", copied, read, exists); again != copied {
		t.Fatalf("copied link localization is not idempotent: %s", again)
	}
	if got := localizeLinks("docs/ru/README.md", files["docs/ru/README.md"], read, exists); !strings.Contains(got, "(./nav.yaml)") {
		t.Fatalf("explicit translation-owned nav link was moved: %s", got)
	}
}

func TestLocalizeCopiedLinkSyntaxVariantsIsIdempotent(t *testing.T) {
	files := map[string]string{
		"docs/contributing/documentation.md":    "[inline](../nav.yaml)\n[angle](<../nav.yaml>)\n[ref][one]\n[plain][two]\n<a href=\"../nav.yaml\">map</a>\n\n[one]: <../nav.yaml>\n[two]: ../nav.yaml\n",
		"docs/ru/contributing/documentation.md": "[inline](../nav.yaml)\n[angle](<../nav.yaml>)\n[ref][one]\n[plain][two]\n<a href=\"../nav.yaml\">map</a>\n\n[one]: <../nav.yaml>\n[two]: ../nav.yaml\n",
		"docs/nav.yaml":                         "english",
		"docs/ru/nav.yaml":                      "russian",
	}
	read := func(rel string) (string, error) { return files[rel], nil }
	exists := func(rel string) bool { _, ok := files[rel]; return ok }
	got := localizeLinks("docs/ru/contributing/documentation.md", files["docs/ru/contributing/documentation.md"], read, exists)
	for _, want := range []string{
		"[inline](../../nav.yaml)",
		"[angle](<../../nav.yaml>)",
		"href=\"../../nav.yaml\"",
		"[one]: <../../nav.yaml>",
		"[two]: ../../nav.yaml",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if again := localizeLinks("docs/ru/contributing/documentation.md", got, read, exists); again != got {
		t.Fatalf("link localization is not idempotent:\n%s", again)
	}
}

func TestRealRussianHubKeepsItsOwnNavMapDestination(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(rel string) (string, error) {
		data, err := os.ReadFile(filepath.Join(root, rel))
		return string(data), err
	}
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, rel))
		return err == nil
	}
	const rel = "docs/ru/README.md"
	text, err := read(rel)
	if err != nil {
		t.Fatal(err)
	}
	got := localizeLinks(rel, text, read, exists)
	if !strings.Contains(got, "[docs/nav.yaml](../nav.yaml)") {
		t.Fatalf("English map link moved: %s", got)
	}
	if !strings.Contains(got, "[docs/ru/nav.yaml](nav.yaml)") && !strings.Contains(got, "[docs/ru/nav.yaml](./nav.yaml)") {
		t.Fatalf("Russian map link does not name the Russian map: %s", got)
	}
	if again := localizeLinks(rel, got, read, exists); again != got {
		t.Fatalf("real hub localization is not idempotent:\n%s", again)
	}
}

func TestStaleTranslationKeepsAnH1ProblemFatal(t *testing.T) {
	root := translatedTree(t)
	oldDigest := SourceDigest(readText(t, root, "docs/g/start.md"))
	write(t, root, "docs/g/start.md", readText(t, root, "docs/g/start.md")+"\nEnglish change.\n")
	write(t, root, "docs/ru/g/start.md", "Нет заголовка\n\n"+StampLine(oldDigest)+"\n")
	foundH1 := false
	for _, p := range checkRussian(t, root) {
		if strings.Contains(p.Message, "must start with") {
			foundH1 = true
			if IsStaleTranslation(p) {
				t.Fatalf("an independent H1 defect was marked stale: %v", p)
			}
		}
	}
	if !foundH1 {
		t.Fatal("the missing H1 was not diagnosed")
	}
}

func TestClosingFenceAtEOFCanBeStamped(t *testing.T) {
	text := "# Page\n\n```go\nx\n```"
	if endsInsideFence(text) {
		t.Fatal("a closing fence at EOF was treated as unclosed")
	}
	if got := SetStamp(text, "0123456789abcdef"); !strings.Contains(got, StampLine("0123456789abcdef")) {
		t.Fatalf("stamp was not added: %s", got)
	}
}

func TestGeneratedEndMarkerInsideFenceDoesNotCloseBlock(t *testing.T) {
	text := "# Page\n\n<!-- docsgen:nav:start -->\nfirst\n\n```md\n<!-- docsgen:nav:end -->\n```\nsecond\n<!-- docsgen:nav:end -->\nafter\n"
	stripped := stripGeneratedBlocks(text)
	if strings.Contains(stripped, "second") {
		t.Fatalf("a fenced end marker closed the generated block early: %s", stripped)
	}
	if !strings.Contains(stripped, "after") {
		t.Fatalf("prose after the generated block disappeared: %s", stripped)
	}
}

func TestStampRejectsTranslationSymlink(t *testing.T) {
	root := translatedTree(t)
	rel := "docs/ru/g/start.md"
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("# Outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, rel)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, rel)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := Stamp(root, []string{rel}, true); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Stamp() error = %v, want a symlink refusal", err)
	}
	got, readErr := os.ReadFile(outside)
	if readErr != nil || string(got) != "# Outside\n" {
		t.Fatalf("external file changed: %q, %v", got, readErr)
	}
}

func TestStampDoesNotTreatGitFailureAsANewTranslation(t *testing.T) {
	root := translatedTree(t)
	rel := "docs/ru/g/start.md"
	write(t, root, "docs/g/start.md", readText(t, root, "docs/g/start.md")+"\nEnglish change.\n")
	write(t, root, rel, readText(t, root, rel)+"\nИзменение.\n")
	t.Setenv("PATH", t.TempDir())
	if _, err := Stamp(root, []string{rel}, true); err == nil {
		t.Fatal("Stamp() succeeded without a readable HEAD")
	}
}

func TestStampRejectsTranslationParentSymlink(t *testing.T) {
	root := translatedTree(t)
	rel := "docs/ru/g/start.md"
	outside := t.TempDir()
	original := readText(t, root, rel)
	write(t, outside, "start.md", original)
	if err := os.RemoveAll(filepath.Join(root, "docs/ru/g")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "docs/ru/g")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := Stamp(root, []string{rel}, true); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Stamp() error = %v, want a parent symlink refusal", err)
	}
	if got := readText(t, outside, "start.md"); got != original {
		t.Fatalf("external file changed: %q", got)
	}
}

func TestStaleHeadingSeverityUsesStructuredDefects(t *testing.T) {
	t.Run("a source level change is translation drift", func(t *testing.T) {
		root := translatedTree(t)
		gitInit(t, root)
		gitCommitAll(t, root)
		write(t, root, "docs/g/start.md", strings.Replace(readText(t, root, "docs/g/start.md"), "## Install", "### Install", 1))
		found := false
		for _, p := range checkRussian(t, root) {
			if strings.Contains(p.Message, "is level") {
				found = true
				if !IsStaleTranslation(p) {
					t.Fatalf("source-triggered level drift stayed fatal: %v", p)
				}
			}
		}
		if !found {
			t.Fatal("the source-triggered level mismatch was not diagnosed")
		}
	})

	t.Run("an independent level defect is fatal", func(t *testing.T) {
		root := translatedTree(t)
		write(t, root, "docs/g/start.md", strings.Replace(readText(t, root, "docs/g/start.md"), "## Install", "### Install", 1))
		want := false
		for _, p := range checkRussian(t, root) {
			if strings.Contains(p.Message, "is level") {
				want = !IsStaleTranslation(p)
			}
		}
		if !want {
			t.Fatal("an unproven level mismatch was downgraded to stale drift")
		}
	})

	t.Run("an independent anchor defect is fatal", func(t *testing.T) {
		root := translatedTree(t)
		write(t, root, "docs/g/start.md", readText(t, root, "docs/g/start.md")+"\nEnglish change.\n")
		write(t, root, "docs/ru/g/start.md", strings.Replace(readText(t, root, "docs/ru/g/start.md"), "### Подробности", "### Install", 1))
		want := false
		for _, p := range checkRussian(t, root) {
			if strings.Contains(p.Message, "its own anchor") {
				want = !IsStaleTranslation(p)
			}
		}
		if !want {
			t.Fatal("an anchor collision was downgraded to stale drift")
		}
	})
}
