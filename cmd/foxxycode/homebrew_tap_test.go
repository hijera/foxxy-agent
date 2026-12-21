package main

// The Homebrew cask and the tap it is published to, driven through the two
// scripts the release job runs: scripts/build-homebrew-cask.sh renders the cask
// of a release from its macOS archives, scripts/publish-homebrew-tap.sh commits
// it to the tap. Nothing here needs Homebrew: the cask is read as text and the
// tap is a bare git repository on disk. Installing the cask with a real brew is
// scripts/check-homebrew-cask.sh, run on macOS by the "Homebrew tap" workflow.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// skipWithoutBash skips on Windows: the scripts are bash and the release job
// runs them on Linux, the check on macOS.
func skipWithoutBash(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the Homebrew scripts are bash scripts for Linux and macOS")
	}
	for _, tool := range []string{"bash", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
}

// isolatedGitEnv keeps the operator's git configuration out of the scripts, so
// a commit identity or a default branch set on this machine cannot make a test
// pass that would fail on a CI runner, which has neither. useConfigOnly stops
// git from making up an identity from the user and host names, which it does
// on some machines and not on others.
func isolatedGitEnv(t *testing.T) []string {
	t.Helper()
	home := t.TempDir()
	global := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(global, []byte("[user]\n\tuseConfigOnly = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + global}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch {
		case name == "HOME", strings.HasPrefix(name, "GIT_"), name == "HOMEBREW_TAP_DEPLOY_KEY":
			continue
		}
		env = append(env, kv)
	}
	return env
}

// runScript runs one of the repository's scripts and returns what it printed.
func runScript(t *testing.T, env []string, script string, args ...string) (string, error) {
	t.Helper()
	return runScriptIn(t, "", env, script, args...)
}

// runScriptIn runs a script from dir ("" for the test's own directory).
func runScriptIn(t *testing.T, dir string, env []string, script string, args ...string) (string, error) {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "scripts", script))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", append([]string{path}, args...)...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// writeDarwinArchives puts stand-ins for the two macOS archives of a release in
// dir and returns their SHA-256 by cask architecture. The cask script hashes
// whatever it finds there, which is how it runs inside the release job.
func writeDarwinArchives(t *testing.T, dir, version string) map[string]string {
	t.Helper()
	sums := map[string]string{}
	for caskArch, goarch := range map[string]string{"arm": "arm64", "intel": "amd64"} {
		body := []byte(fmt.Sprintf("foxxycode %s darwin %s\n", version, goarch))
		name := fmt.Sprintf("foxxycode_%s_darwin_%s.tar.gz", version, goarch)
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(body)
		sums[caskArch] = hex.EncodeToString(sum[:])
	}
	return sums
}

// renderCask renders the cask of version from the archives in dir and returns
// the file it wrote.
func renderCask(t *testing.T, env []string, dir, version string) (string, error) {
	t.Helper()
	out, err := runScript(t, env, "build-homebrew-cask.sh", "--version", version, "--out", dir)
	if err != nil {
		return "", fmt.Errorf("build-homebrew-cask.sh: %v\n%s", err, out)
	}
	return filepath.Join(dir, "foxxycode.rb"), nil
}

// caskFacts is what the tests read out of a rendered cask.
type caskFacts struct {
	token   string
	version string
	arch    map[string]string // cask arch (arm, intel) -> archive arch
	sha256  map[string]string // cask arch -> checksum
	url     string            // with #{version} and #{arch} still in it
	text    string
}

var (
	caskTokenRe   = regexp.MustCompile(`(?m)^cask "([^"]+)" do$`)
	caskVersionRe = regexp.MustCompile(`(?m)^\s*version "([^"]+)"$`)
	caskArchRe    = regexp.MustCompile(`(?m)^\s*arch arm: "([^"]+)", intel: "([^"]+)"$`)
	caskShaRe     = regexp.MustCompile(`(?m)^\s*sha256 arm:\s+"([0-9a-f]+)",\s*\n\s*intel:\s+"([0-9a-f]+)"$`)
	caskURLRe     = regexp.MustCompile(`(?m)^\s*url "([^"]+)"`)
)

func parseCask(text string) (caskFacts, error) {
	f := caskFacts{text: text, arch: map[string]string{}, sha256: map[string]string{}}
	m := caskTokenRe.FindStringSubmatch(text)
	if m == nil {
		return f, fmt.Errorf("no `cask \"...\" do` line in:\n%s", text)
	}
	f.token = m[1]
	if m = caskVersionRe.FindStringSubmatch(text); m == nil {
		return f, fmt.Errorf("no version stanza in:\n%s", text)
	}
	f.version = m[1]
	if m = caskArchRe.FindStringSubmatch(text); m == nil {
		return f, fmt.Errorf("no `arch arm: ..., intel: ...` stanza in:\n%s", text)
	}
	f.arch["arm"], f.arch["intel"] = m[1], m[2]
	if m = caskShaRe.FindStringSubmatch(text); m == nil {
		return f, fmt.Errorf("no per-architecture sha256 stanza in:\n%s", text)
	}
	f.sha256["arm"], f.sha256["intel"] = m[1], m[2]
	if m = caskURLRe.FindStringSubmatch(text); m == nil {
		return f, fmt.Errorf("no url stanza in:\n%s", text)
	}
	f.url = m[1]
	return f, nil
}

// downloadFor is the URL Homebrew fetches on one architecture.
func (f caskFacts) downloadFor(caskArch string) string {
	return strings.NewReplacer("#{version}", f.version, "#{arch}", f.arch[caskArch]).Replace(f.url)
}

// caskArtifactRe matches the stanzas that link a file out of the archive.
var caskArtifactRe = regexp.MustCompile(`(?m)^\s*(binary|manpage|bash_completion|zsh_completion|fish_completion) "([^"]+)"(?:, target: "([^"]+)")?$`)

type caskArtifact struct{ stanza, source, target string }

func (f caskFacts) artifacts() []caskArtifact {
	var out []caskArtifact
	for _, m := range caskArtifactRe.FindAllStringSubmatch(f.text, -1) {
		out = append(out, caskArtifact{stanza: m[1], source: m[2], target: m[3]})
	}
	return out
}

// deprecatedCaskStanzas are spellings Homebrew 7 still loads from a third-party
// tap but warns about on every install and upgrade, and that its own taps
// reject. Each entry names what replaced it.
var deprecatedCaskStanzas = []struct {
	re   *regexp.Regexp
	note string
}{
	{regexp.MustCompile(`verified:`), "the `verified:` parameter of `url` is ignored and deprecated"},
	{regexp.MustCompile(`(?m)^\s*(uninstall_)?(pre|post)flight do\b`), "Ruby flight blocks are deprecated in favour of `*flight_steps`"},
	{regexp.MustCompile(`(?m)^\s*binary "[^"]*\.(bash|zsh|fish)"`), "completions are linked by `bash_completion` / `zsh_completion`, not as a binary"},
	{regexp.MustCompile(`depends_on macos: "`), "`depends_on macos:` takes a release symbol, not a comparison string"},
}

// newTap creates a bare git repository standing in for the tap, its main branch
// carrying a cask at version (none when version is empty).
func newTap(t *testing.T, env []string, version string) string {
	t.Helper()
	if version == "" {
		return newTapWithCask(t, env, "")
	}
	return newTapWithCask(t, env, fmt.Sprintf("cask \"foxxycode\" do\n  version \"%s\"\nend\n", version))
}

func newTapWithCask(t *testing.T, env []string, cask string) string {
	t.Helper()
	return seedTap(t, env, func(work string) {
		if cask == "" {
			return
		}
		if err := os.MkdirAll(filepath.Join(work, "Casks"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(work, "Casks", "foxxycode.rb"), []byte(cask), 0o644); err != nil {
			t.Fatal(err)
		}
	})
}

func seedTap(t *testing.T, env []string, seed func(string)) string {
	t.Helper()
	root := t.TempDir()
	bare := filepath.Join(root, "homebrew-foxxycode-agent.git")
	work := filepath.Join(root, "work")
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Tap Seed", "-c", "user.email=seed@example.invalid"}, args...)...)
		cmd.Dir = dir
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(root, "init", "--quiet", "--bare", "--initial-branch=main", bare)
	git(root, "init", "--quiet", "--initial-branch=main", work)
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("# Homebrew tap\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	seed(work)
	git(work, "add", ".")
	git(work, "commit", "--quiet", "-m", "seed")
	git(work, "push", "--quiet", bare, "HEAD:main")
	return bare
}

// publishCask publishes the rendered cask of version to the tap.
func publishCask(t *testing.T, env []string, tap, version, cask string) (string, error) {
	t.Helper()
	return runScript(t, env, "publish-homebrew-tap.sh", "--version", version, "--cask", cask, "--tap-repo", tap)
}

// tapGit runs a read-only git command against the bare tap.
func tapGit(t *testing.T, env []string, tap string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"--git-dir", tap}, args...)...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestHomebrewCaskLinksOnlyWhatTheArchiveCarries(t *testing.T) {
	// The cask links files out of the macOS archive by name, so every file it
	// names has to be a member of the archive the release job packs.
	workflow := readRepoFile(t, "../../.github/workflows/release-binaries.yaml")
	m := regexp.MustCompile(`tar -C "\$bindir" -czf "\$DIST/\$\{stem\}\.tar\.gz" ([^\n]+)`).FindStringSubmatch(workflow)
	if m == nil {
		t.Fatal("release-binaries.yaml: no `tar -C \"$bindir\" -czf` line packing the macOS archive")
	}
	members := map[string]bool{}
	for _, name := range strings.Fields(m[1]) {
		members[name] = true
	}
	f := caskFacts{text: readRepoFile(t, "../../packaging/homebrew/foxxycode.rb.tmpl")}
	if len(f.artifacts()) == 0 {
		t.Fatal("the cask template links nothing")
	}
	for _, a := range f.artifacts() {
		if !members[a.source] {
			t.Errorf("the cask links %q (%s), which the macOS archive does not carry (members: %s)", a.source, a.stanza, m[1])
		}
	}
}

func TestHomebrewCaskRenderedWithoutTheTemplateHeader(t *testing.T) {
	skipWithoutBash(t)
	env := isolatedGitEnv(t)
	dir := t.TempDir()
	writeDarwinArchives(t, dir, "1.3.14")
	path, err := renderCask(t, env, dir, "1.3.14")
	if err != nil {
		t.Fatal(err)
	}
	text := readRepoFile(t, path)
	if !strings.HasPrefix(text, "cask \"foxxycode\" do\n") {
		t.Errorf("the rendered cask must start at its `cask` line, got:\n%s", text)
	}
	if strings.Contains(text, "__") {
		t.Errorf("the rendered cask still carries a placeholder:\n%s", text)
	}
}

func TestPublishHomebrewTapTwiceAddsNoCommit(t *testing.T) {
	skipWithoutBash(t)
	env := isolatedGitEnv(t)
	dir := t.TempDir()
	writeDarwinArchives(t, dir, "1.3.14")
	cask, err := renderCask(t, env, dir, "1.3.14")
	if err != nil {
		t.Fatal(err)
	}
	tap := newTap(t, env, "1.3.13")
	if out, err := publishCask(t, env, tap, "1.3.14", cask); err != nil {
		t.Fatalf("first publish: %v\n%s", err, out)
	}
	head := tapGit(t, env, tap, "rev-parse", "main")
	out, err := publishCask(t, env, tap, "1.3.14", cask)
	if err != nil {
		t.Fatalf("second publish of the same cask must succeed: %v\n%s", err, out)
	}
	if again := tapGit(t, env, tap, "rev-parse", "main"); again != head {
		t.Errorf("publishing the same cask again moved the tap from %s to %s", head, again)
	}
	if !strings.Contains(out, "already") {
		t.Errorf("a publish that changes nothing should say so, got:\n%s", out)
	}
}

func TestPublishHomebrewTapKeepsANewerRelease(t *testing.T) {
	// A release job re-run for an old tag must not take the tap back. 1.3.10 is
	// newer than 1.3.9: versions compare by number, not as strings.
	skipWithoutBash(t)
	env := isolatedGitEnv(t)
	dir := t.TempDir()
	writeDarwinArchives(t, dir, "1.3.9")
	cask, err := renderCask(t, env, dir, "1.3.9")
	if err != nil {
		t.Fatal(err)
	}
	tap := newTap(t, env, "1.3.10")
	head := tapGit(t, env, tap, "rev-parse", "main")
	out, err := publishCask(t, env, tap, "1.3.9", cask)
	if err != nil {
		t.Fatalf("an older release is skipped, not an error: %v\n%s", err, out)
	}
	if again := tapGit(t, env, tap, "rev-parse", "main"); again != head {
		t.Errorf("an older release replaced the tap's cask:\n%s", tapGit(t, env, tap, "show", "main:Casks/foxxycode.rb"))
	}
	if !strings.Contains(out, "1.3.10") {
		t.Errorf("the skip should name the version the tap keeps, got:\n%s", out)
	}
}

func TestPublishHomebrewTapProtectsExistingCask(t *testing.T) {
	skipWithoutBash(t)
	env := isolatedGitEnv(t)
	dir := t.TempDir()
	writeDarwinArchives(t, dir, "1.0.0")
	cask, err := renderCask(t, env, dir, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, stanza string
		wantErr      bool
	}{
		{"annotated newer release", `version "2.0.0" # manual annotation`, false},
		{"missing", "", true},
		{"unsupported", "version :latest", true},
		{"ambiguous", "version \"0.9.0\"\n  version \"2.0.0\"", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tap := newTapWithCask(t, env, "cask \"foxxycode\" do\n  "+tc.stanza+"\nend\n")
			head := tapGit(t, env, tap, "rev-parse", "main")
			out, err := publishCask(t, env, tap, "1.0.0", cask)
			if (err != nil) != tc.wantErr || tapGit(t, env, tap, "rev-parse", "main") != head {
				t.Fatalf("expected unchanged tap and error=%t, got %v\n%s", tc.wantErr, err, out)
			}
		})
	}
}

func TestPublishHomebrewTapRefusesSymlinks(t *testing.T) {
	skipWithoutBash(t)
	env := isolatedGitEnv(t)
	dir := t.TempDir()
	writeDarwinArchives(t, dir, "1.3.9")
	cask, err := renderCask(t, env, dir, "1.3.9")
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{"Casks", "foxxycode.rb"} {
		t.Run(link, func(t *testing.T) {
			outside := filepath.Join(t.TempDir(), "foxxycode.rb")
			const body = "cask \"foxxycode\" do\n  version \"1.0.0\"\nend\n"
			if err := os.WriteFile(outside, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			tap := seedTap(t, env, func(work string) {
				target, dest := filepath.Dir(outside), filepath.Join(work, "Casks")
				if link == "foxxycode.rb" {
					if err := os.Mkdir(dest, 0o755); err != nil {
						t.Fatal(err)
					}
					target, dest = outside, filepath.Join(dest, link)
				}
				if err := os.Symlink(target, dest); err != nil {
					t.Fatal(err)
				}
			})
			head := tapGit(t, env, tap, "rev-parse", "main")
			out, err := publishCask(t, env, tap, "1.3.9", cask)
			if err == nil || !strings.Contains(out, "symlink") {
				t.Errorf("expected a symlink refusal, got %v\n%s", err, out)
			}
			if tapGit(t, env, tap, "rev-parse", "main") != head {
				t.Error("refused publication moved the tap")
			}
			if readRepoFile(t, outside) != body {
				t.Error("refused publication changed the file outside the clone")
			}
		})
	}
}

func TestPublishHomebrewTapRefusesAMismatchedVersion(t *testing.T) {
	skipWithoutBash(t)
	env := isolatedGitEnv(t)
	dir := t.TempDir()
	writeDarwinArchives(t, dir, "1.3.13")
	cask, err := renderCask(t, env, dir, "1.3.13")
	if err != nil {
		t.Fatal(err)
	}
	tap := newTap(t, env, "1.3.12")
	head := tapGit(t, env, tap, "rev-parse", "main")
	out, err := publishCask(t, env, tap, "1.3.14", cask)
	if err == nil {
		t.Fatalf("a cask rendered for 1.3.13 was published as 1.3.14:\n%s", out)
	}
	if again := tapGit(t, env, tap, "rev-parse", "main"); again != head {
		t.Error("a refused publish moved the tap")
	}
}

func TestPublishHomebrewTapStartsAnEmptyTap(t *testing.T) {
	skipWithoutBash(t)
	env := isolatedGitEnv(t)
	dir := t.TempDir()
	writeDarwinArchives(t, dir, "1.3.14")
	cask, err := renderCask(t, env, dir, "1.3.14")
	if err != nil {
		t.Fatal(err)
	}
	tap := newTap(t, env, "")
	if out, err := publishCask(t, env, tap, "1.3.14", cask); err != nil {
		t.Fatalf("publish to a tap without a cask: %v\n%s", err, out)
	}
	if got, want := tapGit(t, env, tap, "show", "main:Casks/foxxycode.rb"), readRepoFile(t, cask); got != want {
		t.Errorf("the tap's cask differs from the rendered one:\n%s", got)
	}
	if readme := tapGit(t, env, tap, "show", "main:README.md"); readme != "# Homebrew tap\n" {
		t.Errorf("publishing touched the tap's README:\n%s", readme)
	}
}

func TestPublishHomebrewTapRetriesARejectedPush(t *testing.T) {
	// Two releases merged close together publish at the same time, and the
	// second push is refused. The script reads the tap again and retries.
	skipWithoutBash(t)
	env := isolatedGitEnv(t)
	dir := t.TempDir()
	writeDarwinArchives(t, dir, "1.3.14")
	cask, err := renderCask(t, env, dir, "1.3.14")
	if err != nil {
		t.Fatal(err)
	}
	tap := newTap(t, env, "1.3.13")
	hook := "#!/bin/sh\nif [ -f \"$GIT_DIR/rejected-once\" ]; then exit 0; fi\ntouch \"$GIT_DIR/rejected-once\"\necho 'busy' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(tap, "hooks", "pre-receive"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := publishCask(t, env, tap, "1.3.14", cask)
	if err != nil {
		t.Fatalf("a push refused once must be retried: %v\n%s", err, out)
	}
	if !strings.Contains(out, "rejected") {
		t.Errorf("the retry should be reported, got:\n%s", out)
	}
	if got := tapGit(t, env, tap, "show", "main:Casks/foxxycode.rb"); got != readRepoFile(t, cask) {
		t.Errorf("after the retry the tap carries:\n%s", got)
	}
}

func TestHomebrewCaskTakesChecksumsFromTheRelease(t *testing.T) {
	// Outside the release job the archives are not on disk, and the release's
	// own SHA256SUMS gives their checksums without downloading them.
	skipWithoutBash(t)
	env := isolatedGitEnv(t)
	releases := t.TempDir()
	arm := strings.Repeat("a", 64)
	intel := strings.Repeat("b", 64)
	sums := fmt.Sprintf("%s  foxxycode_1.3.14_linux_amd64.tar.gz\n%s  foxxycode_1.3.14_darwin_amd64.tar.gz\n%s *foxxycode_1.3.14_darwin_arm64.tar.gz\r\n",
		strings.Repeat("c", 64), intel, arm)
	if err := os.MkdirAll(filepath.Join(releases, "1.3.14"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(releases, "1.3.14", "SHA256SUMS"), []byte(sums), 0o644); err != nil {
		t.Fatal(err)
	}
	base := "file://" + filepath.ToSlash(releases)
	dir := t.TempDir()
	out, err := runScript(t, env, "build-homebrew-cask.sh", "--version", "1.3.14", "--out", dir, "--repo", "owner/fork", "--release-url", base)
	if err != nil {
		t.Fatalf("render from SHA256SUMS: %v\n%s", err, out)
	}
	f, err := parseCask(readRepoFile(t, filepath.Join(dir, "foxxycode.rb")))
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://github.com/owner/fork/releases/download/1.3.14/foxxycode_1.3.14_darwin_arm64.tar.gz"; f.downloadFor("arm") != want {
		t.Errorf("archive URL = %q, want %q", f.downloadFor("arm"), want)
	}
	if f.sha256["arm"] != arm || f.sha256["intel"] != intel {
		t.Errorf("checksums arm=%s intel=%s, want the SHA256SUMS entries arm=%s intel=%s", f.sha256["arm"], f.sha256["intel"], arm, intel)
	}

	// A list without the macOS archives is an error, not an empty checksum.
	if err := os.WriteFile(filepath.Join(releases, "1.3.14", "SHA256SUMS"), []byte(strings.Repeat("c", 64)+"  foxxycode_1.3.14_linux_amd64.tar.gz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runScript(t, env, "build-homebrew-cask.sh", "--version", "1.3.14", "--out", t.TempDir(), "--release-url", base); err == nil {
		t.Errorf("a SHA256SUMS without the darwin archives rendered a cask:\n%s", out)
	}
}

func fakeHomebrewEnv(t *testing.T, dir, brew string) []string {
	t.Helper()
	for name, body := range map[string]string{
		"uname":   "echo Darwin",
		"sw_vers": "echo 15",
		"brew":    "echo \"$*\" >> \"$HOME/calls\"\n" + brew,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return append(isolatedGitEnv(t), "HOME="+dir, "PATH="+dir+":"+os.Getenv("PATH"))
}

func TestHomebrewCheckUsesItsOwnTap(t *testing.T) {
	skipWithoutBash(t)
	dir := t.TempDir()
	// Fail at install to exercise cleanup without touching the actual Homebrew.
	env := fakeHomebrewEnv(t, dir, `case "$1" in
  list) exit 0 ;;
  install) exit 1 ;;
  tap) echo owner/name; exit "${TAP_STATUS:-0}" ;;
  --repository|--prefix) echo "$HOME" ;;
esac`)
	existing := filepath.Join(dir, "Library/Taps/foxxycode-check/homebrew-local/Casks")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(existing, "foxxycode.rb")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runScript(t, env, "check-homebrew-cask.sh", "--cask", "../../packaging/homebrew/foxxycode.rb.tmpl")
	if err == nil {
		t.Fatalf("expected the fake install to fail: %s", out)
	}
	calls := readRepoFile(t, filepath.Join(dir, "calls"))
	if strings.Contains(calls, "uninstall ") {
		t.Fatalf("uninstalled a cask after a failed install: %s", calls)
	}
	match := regexp.MustCompile(`(?m)^install (foxxycode-check/local-[0-9]+-[0-9]+)/foxxycode$`).FindStringSubmatch(calls)
	if match == nil || !strings.Contains(calls, "untap "+match[1]+"\n") || strings.Contains(calls, "untap foxxycode-check/local\n") {
		t.Fatalf("unexpected tap lifecycle: %s", calls)
	}
	if readRepoFile(t, sentinel) != "keep" {
		t.Fatal("overwrote an existing tap")
	}
	for _, status := range []string{"0", "1"} {
		if err := os.Remove(filepath.Join(dir, "calls")); err != nil {
			t.Fatal(err)
		}
		out, err := runScript(t, append(env, "TAP_STATUS="+status), "check-homebrew-cask.sh", "--tap", "Owner/Name")
		if err == nil {
			t.Fatalf("expected a failed check: %s", out)
		}
		calls := readRepoFile(t, filepath.Join(dir, "calls"))
		if strings.Contains(calls, "untap ") || strings.Contains(calls, "install Owner/Name/foxxycode") != (status == "0") {
			t.Fatalf("unexpected tap lifecycle for tap status %s: %s", status, calls)
		}
	}
}

func TestHomebrewCheckProtectsTapAliases(t *testing.T) {
	skipWithoutBash(t)
	for _, alias := range []string{"owner/homebrew-name", "Owner/Linuxbrew-Name"} {
		t.Run(alias, func(t *testing.T) {
			home := t.TempDir()
			env := fakeHomebrewEnv(t, home, `case "$1" in
  tap) echo owner/name ;;
  --prefix) echo "$HOME" ;;
  install) exit 1 ;;
esac`)
			out, err := runScript(t, env, "check-homebrew-cask.sh", "--tap", alias)
			calls := readRepoFile(t, filepath.Join(home, "calls"))
			if err == nil || !strings.Contains(strings.ToLower(calls), "install owner/name/foxxycode\n") || strings.Contains(calls, "untap ") {
				t.Fatalf("expected a failed check preserving owner/name: %v\n%s\n%s", err, out, calls)
			}
		})
	}
}

func TestHomebrewCheckVersions(t *testing.T) {
	skipWithoutBash(t)
	const brew = `case "$*" in
  "list --cask --versions foxxycode") echo "foxxycode $INSTALLED" ;;
  --prefix) echo "$HOME" ;;
  tap) echo owner/name ;;
esac`
	for _, tc := range []struct {
		name, minimum, installed, want string
	}{
		{"invalid minimum", "v2.0.0", "1.2.3", "expected --version X.Y.Z"},
		{"empty minimum", "", "1.2.3", "expected --version X.Y.Z"},
		{"invalid installed", "2.0.0", "1.2.3-rc1", "invalid installed version"},
		{"older cask", "1.10.0", "1.9.9", "older than 1.10.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			env := append(fakeHomebrewEnv(t, home, brew), "INSTALLED="+tc.installed)
			out, err := runScript(t, env, "check-homebrew-cask.sh", "--tap", "owner/name", "--version", tc.minimum)
			if err == nil || !strings.Contains(out, tc.want) {
				t.Fatalf("want %q, got %v\n%s", tc.want, err, out)
			}
			log := filepath.Join(home, "calls")
			if tc.want == "expected --version X.Y.Z" {
				if _, err := os.Stat(log); !os.IsNotExist(err) {
					t.Fatal("invalid minimum must stop before invoking brew")
				}
			} else if !strings.Contains(readRepoFile(t, log), "uninstall --cask foxxycode") {
				t.Fatal("failed version check left the cask installed")
			}
		})
	}
}

func TestHomebrewCheckCaskOwnership(t *testing.T) {
	skipWithoutBash(t)
	const brew = `case "$1" in
  list)
    if [ "$3" = "--versions" ]; then echo "foxxycode 1.2.3"; exit 0; fi
    echo "$CASKS"; exit "$LIST_STATUS" ;;
  --prefix) echo "$HOME" ;;
  tap) echo owner/name ;;
  install)
    target="$HOME/Caskroom/foxxycode/1.2.3/foxxycode"
    mkdir -p "$HOME/bin" "$(dirname "$target")"
    printf '#!/bin/sh\necho 1.2.30\n' > "$target"
    chmod +x "$target"
    ln -s "$target" "$HOME/bin/foxxycode" ;;
esac`
	for _, tc := range []struct {
		name, status, casks, want string
		installs                  int
	}{
		{"list failed", "2", "", "cannot list installed casks", 0},
		{"already installed", "0", "another\nfoxxycode", "already installed", 0},
		{"wrong binary version", "0", "foxxycode-preview", "does not print 1.2.3", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			env := append(fakeHomebrewEnv(t, home, brew), "LIST_STATUS="+tc.status, "CASKS="+tc.casks)
			out, err := runScript(t, env, "check-homebrew-cask.sh", "--tap", "owner/name")
			calls := readRepoFile(t, filepath.Join(home, "calls"))
			if err == nil || !strings.Contains(out, tc.want) ||
				strings.Count(calls, "install owner/name/foxxycode") != tc.installs ||
				strings.Count(calls, "uninstall --cask foxxycode") != tc.installs {
				t.Fatalf("unexpected check result: %v\n%s\n%s", err, out, calls)
			}
		})
	}
}

func TestHomebrewTapWorkflowUsesTheCurrentReleaseRepository(t *testing.T) {
	check := readRepoFile(t, "../../scripts/check-homebrew-cask.sh")
	if !strings.Contains(check, `"$bin" update --yes --version "$version" --repo "$repo"`) {
		t.Error("cask update check must use the selected release repository")
	}
	release := readRepoFile(t, "../../.github/workflows/release-binaries.yaml")
	for _, want := range []string{
		"if [ ! -f scripts/publish-homebrew-tap.sh ]; then",
		`scripts/publish-homebrew-tap.sh --version "$VERSION"`,
		"uses: ./.github/workflows/homebrew.yaml",
		`--repo "$GITHUB_REPOSITORY"`,
	} {
		if !strings.Contains(release, want) {
			t.Errorf("release-binaries.yaml does not contain %q", want)
		}
	}
	workflow := readRepoFile(t, "../../.github/workflows/homebrew.yaml")
	for _, want := range []string{
		`gh release view --repo "$GITHUB_REPOSITORY"`,
		`gh release list --repo "$GITHUB_REPOSITORY" --limit 1 --json tagName --jq length`,
		`::warning::No releases`,
		`scripts/build-homebrew-cask.sh --version "$version" --repo "$GITHUB_REPOSITORY" --out dist`,
		`vars.HOMEBREW_TAP != ''`,
		`scripts/check-homebrew-cask.sh --cask dist/foxxycode.rb --repo "$GITHUB_REPOSITORY"`,
		`scripts/check-homebrew-cask.sh --tap "$TAP" --repo "$GITHUB_REPOSITORY"`,
	} {
		if !strings.Contains(workflow, want) {
			t.Errorf("homebrew.yaml does not contain %q", want)
		}
	}
}

func TestPublishHomebrewTapCommitsWithoutTheCallersRepoIdentity(t *testing.T) {
	// `make brew-publish` runs from a checkout that may carry its own
	// user.email; the commit is made in a fresh clone of the tap, which does
	// not inherit it, so the identity has to be judged there.
	skipWithoutBash(t)
	env := isolatedGitEnv(t)
	dir := t.TempDir()
	writeDarwinArchives(t, dir, "1.3.14")
	cask, err := renderCask(t, env, dir, "1.3.14")
	if err != nil {
		t.Fatal(err)
	}
	tap := newTap(t, env, "1.3.13")
	caller := t.TempDir()
	for _, args := range [][]string{{"init", "--quiet"}, {"config", "user.email", "operator@example.invalid"}, {"config", "user.name", "Operator"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = caller
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	out, err := runScriptIn(t, caller, env, "publish-homebrew-tap.sh", "--version", "1.3.14", "--cask", cask, "--tap-repo", tap)
	if err != nil {
		t.Fatalf("publish from a checkout with a local identity: %v\n%s", err, out)
	}
	if got := tapGit(t, env, tap, "show", "main:Casks/foxxycode.rb"); got != readRepoFile(t, cask) {
		t.Errorf("the tap's cask was not published:\n%s", got)
	}
}
