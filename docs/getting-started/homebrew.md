# Homebrew

FoxxyCode installs through Homebrew today, from a tap of its own, and is not yet in one of Homebrew's
own repositories. This page separates those two things: what a user runs now, and what the
submission to Homebrew needs.

## Which repository FoxxyCode belongs in

Homebrew has two official taps and routes software between them by package type.
[Adding Software to Homebrew](https://docs.brew.sh/Adding-Software-to-Homebrew#choose-a-package-type)
sends open-source command-line software that Homebrew can build from source to **homebrew/core** as a
formula, and reserves **homebrew/cask** for native macOS applications and for proprietary or
binary-only software.

FoxxyCode is MIT-licensed, command-line only, and builds from source with Go and Node, so the submission
target is **[homebrew/core](https://github.com/Homebrew/homebrew-core) as a formula**, not
homebrew/cask. [Acceptable Casks](https://docs.brew.sh/Acceptable-Casks#appropriate-package-type)
states the same rule from the other side, and adds that being turned down by homebrew/core does not
by itself make software eligible for homebrew/cask.

Upstream reached the same conclusion after first aiming at homebrew/cask
([coddy-project/coddy-agent#160](https://github.com/coddy-project/coddy-agent/issues/160)).

Our own **cask** does not go away. It installs the prebuilt macOS archives of a release - no Go, no
Node, no build - and it is what our tap carries and the landing page installs. A cask is the right
shape for that job; it is only the wrong shape for Homebrew's own repository.

## Installing today

```bash
brew install foxxycode-project/foxxycode-agent/foxxycode
```

The tap [foxxycode-project/homebrew-foxxycode-agent](https://github.com/foxxycode-project/homebrew-foxxycode-agent) carries one
file, **`Casks/foxxycode.rb`**. Every release renders it with the checksums of its two macOS archives,
attaches it to the release as **`foxxycode.rb`** and commits it to the tap
(**`scripts/publish-homebrew-tap.sh`**), so **`brew upgrade --cask foxxycode`** sees each new release.
Given the full name, Homebrew adds the tap and trusts that one cask. Homebrew 7 loads nothing else
from a third-party tap until it is trusted; **`brew trust foxxycode-project/foxxycode-agent`** trusts the whole tap,
and the short name then works in every command.

The release asset on its own no longer installs. Outside **`HOMEBREW_DEVELOPER`** mode current
Homebrew loads a cask only out of a tap: it reads a URL as a cask name, so
**`brew install --cask <URL>`** ends at **`No Cask with this name exists`**
([#269](https://github.com/hijera/foxxy-agent/issues/269)), and it rejects a local file with
**`Homebrew requires casks to be in a tap`**. The asset stays for anyone who wants the file; the tap
is the route.

After each release the **Homebrew tap** workflow runs that command on a macOS runner with current
Homebrew and checks the result; it also runs weekly and on pull requests that change the cask
([build.md](../contributing/build.md#homebrew-tap)).

The cask is written for Homebrew 7: the completions go through **`bash_completion`** and
**`zsh_completion`**, the one install step is a **`postflight_steps`** block rather than a Ruby
**`postflight`** block, and the **`url`** carries no **`verified:`**. That step removes
**`com.apple.quarantine`**, which Homebrew sets on every cask download: the binary is ad-hoc signed
and not notarised, and with the attribute in place Gatekeeper stops its first run. Notarisation needs
an Apple Developer ID, which the project does not have. The cask asks for macOS 12 or later, because
binaries built by Go 1.25 and later do not run on older releases.

A tap would let **`brew upgrade`** track releases on its own, and is also the documented home for
anything Homebrew's official repositories decline
([Package Acceptance Policy](https://docs.brew.sh/Package-Acceptance-Policy#scope-and-third-party-taps)).
This fork deliberately has none: a tap is a second repository to keep current, and the release
asset above already installs and upgrades with one command.

## The formula

```bash
make brew-formula VERSION=0.2.63
```

**`scripts/build-homebrew-formula.sh`** fills **`packaging/homebrew/foxxycode-formula.rb.tmpl`** with the
version and the SHA-256 of that tag's source archive and writes **`dist/formula/foxxycode.rb`**. It
downloads the archive to hash it, so the version has to be a published tag.

The formula builds what the release binaries carry - **`http ui scheduler memory cli gateway swarm metrics`** - so a
`brew install` and a release archive are the same feature set. That is why **`node`** is a build
dependency beside **`go`**: the embedded SPA is generated rather than committed, and **`go:embed`**
needs those files to exist before the binary that carries them is linked. It runs **`npm ci`**, not
**`npm install`**, because [Acceptable Formulae](https://docs.brew.sh/Acceptable-Formulae#versioned-and-verifiable-sources)
forbids resolving a moving dependency set during a build.

The formula leaves **`tmux`** out. [Formula Cookbook](https://docs.brew.sh/Formula-Cookbook#specifying-other-formulae-as-dependencies)
does not allow the optional and recommended dependencies of a formula in homebrew/core, and keeps
caveats for what the Homebrew packaging itself changes, so the recommendation stays with the cask
and the pages here.

Its **`test do`** block runs **`foxxycode -v`**, **`foxxycode sessions list`** and **`foxxycode skills list`** -
three commands that need no network and no configuration, and that fail if the binary cannot reach
**`~/.foxxycode`**.

**`foxxycode update`** already refuses to overwrite a Homebrew-owned file and prints the brew command
instead, which is how FoxxyCode satisfies [Acceptable Formulae's rule on self-updating
software](https://docs.brew.sh/Acceptable-Formulae#self-updating-software). A formula install lands in
the **`Cellar`** and is upgraded with **`brew upgrade foxxycode`**; the cask lands in the **`Caskroom`**
and takes **`brew upgrade --cask foxxycode`**. FoxxyCode tells the two apart from the path of its own
executable - see [update.md](update.md#installations-owned-by-a-package-manager).

## Preflight

```bash
make brew-check VERSION=0.2.63
```

**`scripts/check-homebrew-submission.sh`** answers the parts of Homebrew's acceptance criteria that
can be read from outside: whether the **`foxxycode`** token is free in both repositories, whether the
repository clears the notability threshold, whether the release exists, and whether the rendered
formula parses, names that release, pins a checksum and carries no **`bottle`** block (BrewTestBot
adds those, submitters do not). It exits non-zero when something blocks the submission and prints the
macOS-only steps at the end.

### Notability, and why this fork is not submitting

[Package Acceptance Policy](https://docs.brew.sh/Package-Acceptance-Policy#notability) sets two
thresholds, and which one applies depends on who opens the pull request:

| Submitter | Threshold |
|---|---|
| Anyone unaffiliated with the project | 30 forks, 30 watchers **or** 75 stars |
| The repository owner, submitting their own project | 90 forks, 90 watchers **or** 225 stars |

As of 2026-09-11 this fork has 4 stars, 2 forks and no watchers, which clears neither row by
a wide margin, so
**there is no submission to make**. The section below is kept because the templates and the
preflight are ported and working - `make brew-formula` renders a formula, CI parses it, and
`make brew-check` does this arithmetic against the live numbers - and because the upstream
project this fork tracks is close enough for it to matter there. Upstream is the place that
submission belongs.

Neither threshold is a promise. Homebrew's policy is explicit that meeting the documented criteria
does not guarantee acceptance, and equally that missing one criterion does not force a rejection:
where the metrics misrepresent actual use, the exception is something to argue in the pull request
rather than a box to tick.

## Submitting

Everything past this point needs a host with Homebrew installed, and macOS is the one to use:
**`brew audit`** and **`brew style`** are what the reviewers run, and the formula has to be proven on
the platform it is primarily for. The preflight prints these commands with the paths filled in.

```bash
brew tap --force homebrew/core
cd "$(brew --repository homebrew/core)"
git checkout -b foxxycode origin/HEAD
cp /path/to/foxxy-agent/dist/formula/foxxycode.rb Formula/f/foxxycode.rb
brew install --build-from-source --verbose --debug foxxycode
brew test foxxycode
brew audit --strict --online --new foxxycode
brew style foxxycode
```

Then push the branch to a fork of **Homebrew/homebrew-core** and open the pull request against it.
The fork is of Homebrew's repository, not of ours;
[How to Open a Homebrew Pull Request](https://docs.brew.sh/How-To-Open-a-Homebrew-Pull-Request) is the
procedure Homebrew expects, and **`brew bump-formula-pr`** is for later version bumps, not for a new
formula.

[homebrew/core's CONTRIBUTING](https://github.com/Homebrew/homebrew-core/blob/master/CONTRIBUTING.md)
allows a pull request prepared with an AI or an LLM under conditions that shape how this work gets
handed over ([Responsible AI Usage](https://docs.brew.sh/Responsible-AI-Usage) has the reasoning):

- the pull request must disclose that an AI or LLM was used, and which tool or model;
- the submitter must have reviewed everything generated before asking Homebrew to review it;
- no commit may attribute the work to an AI or LLM as author, co-author, committer or signatory,
  including through an `Assisted-by` or `Co-developed-by` trailer;
- the submitter answers maintainer questions and review comments themselves, without an AI or LLM;
- a non-maintainer may have only one AI-assisted pull request open at a time.

So the formula, this page and the scripts around them are prepared here, and the submission itself is
opened and defended by a person. Make one pull request per package, and do not squash commits after
pushing an update to it.

## After acceptance

The formula's **`livecheck`** block tracks GitHub releases, so Homebrew's own automation opens the
version bumps and the submission is one-time work rather than per-release work. What changes on our
side is small: **`brew install foxxycode`** starts working by name, the docs stop pointing at the release
asset, and a formula install reports **`brew upgrade foxxycode`** from **`foxxycode update`** - which it
already does.

The cask recommends `tmux` in its caveats (`brew install tmux`) without installing it. Casks have no optional `depends_on`; the deb and rpm suggest it the same way.
