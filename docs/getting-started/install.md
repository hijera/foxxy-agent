# Install FoxxyCode Agent

FoxxyCode Agent is based on [coddy-agent](https://github.com/coddy-project/coddy-agent). The upstream
`coddy.dev` install scripts install the original project, not this fork — use one of the methods below.

## Release archive

Download the archive for your platform from
**[GitHub Releases](https://github.com/hijera/foxxy-agent/releases)** (assets such as
`foxxycode_X.Y.Z_linux_amd64.tar.gz`), unpack it, and put the **`foxxycode`** binary on `PATH`
(Unix: `~/.local/bin`; Windows: `%LOCALAPPDATA%\Programs\foxxycode`).

The Linux and macOS archives also carry **`foxxycode.1`**, **`foxxycode.bash`** and
**`foxxycode.zsh`** beside the binary. With the binary at **`~/.local/bin`**, place them at
**`~/.local/share/man/man1/foxxycode.1`**, **`~/.local/share/bash-completion/completions/foxxycode`**
and **`~/.local/share/zsh/site-functions/_foxxycode`** respectively; **`foxxycode update`** refreshes
them along with the binary, so **`man foxxycode`** and Tab completion never fall behind the release
that is running (see [update.md](update.md#the-man-page-and-the-completions-beside-it)).

Bootstrap the config when missing:

```bash
if [ ! -f "$HOME/.foxxycode/config.yaml" ]; then
  tmp="$(mktemp)" &&
    curl -fsSL https://raw.githubusercontent.com/hijera/foxxy-agent/0.3.66/config.example.yaml -o "$tmp" &&
    mkdir -p ~/.foxxycode &&
    mv "$tmp" ~/.foxxycode/config.yaml
  status=$?
  rm -f "$tmp"
  (exit "$status")
fi
```

Replace **`0.3.66`** in that URL with the release you installed, so the example matches the binary's schema.

A manual installation installs no systemd unit. On Linux, to keep **`foxxycode serve`** running as a service of
your account, run **`foxxycode serve install`** once the configuration has a provider key: it writes
**`~/.config/systemd/user/foxxycode.service`** for the binary you installed, enables it and
starts it in **`~/FoxxyCode`**. See
[the service guide](../operate/serve.md#as-a-systemd-user-service-on-linux).

## Linux packages (deb, rpm)

Every release publishes a **`.deb`** and an **`.rpm`** for **x86_64** and **arm64** beside the
archives, so FoxxyCode can be installed the way the rest of the system is - and removed the same way.
Prefer this over manual archive installation on a machine you administer: the files are tracked by the
package database, the man page and shell completions are wired up for you, and `foxxycode update`
knows not to fight your package manager.

**Debian, Ubuntu and derivatives**

```bash
version=0.3.66
arch=amd64
curl -fsSLO "https://github.com/hijera/foxxy-agent/releases/download/${version}/foxxycode_${version}_linux_${arch}.deb" &&
  curl -fsSLO "https://github.com/hijera/foxxy-agent/releases/download/${version}/SHA256SUMS" &&
  grep -F "foxxycode_${version}_linux_${arch}.deb" SHA256SUMS | sha256sum -c - &&
  sudo apt-get install "./foxxycode_${version}_linux_${arch}.deb"
```

**Fedora, RHEL, openSUSE and derivatives**

```bash
version=0.3.66
arch=amd64
curl -fsSLO "https://github.com/hijera/foxxy-agent/releases/download/${version}/foxxycode_${version}_linux_${arch}.rpm" &&
  curl -fsSLO "https://github.com/hijera/foxxy-agent/releases/download/${version}/SHA256SUMS" &&
  grep -F "foxxycode_${version}_linux_${arch}.rpm" SHA256SUMS | sha256sum -c - &&
  sudo dnf install "./foxxycode_${version}_linux_${arch}.rpm"
```

Replace **`0.3.66`** with the release you want and **`amd64`** with **`arm64`** on 64-bit ARM. The examples download **`SHA256SUMS`** and verify the selected package before calling the installer. On openSUSE, use **`sudo zypper install ./foxxycode_${version}_linux_${arch}.rpm`** instead of the **`dnf`** command.

The packages suggest **`tmux`** and do not install it. FoxxyCode runs without it, and its console runs
well inside it: a session there outlives a closed terminal or a dropped SSH connection. **`apt`**
lists it under *Suggested packages*; add it with **`sudo apt-get install tmux`** or
**`sudo dnf install tmux`**.

### What the package installs

| Path | What |
|------|------|
| **`/usr/bin/foxxycode`** | The full binary (**`http`**, **`ui`**, **`scheduler`**, **`memory`**, **`cli`**, **`browser`**, **`gateway`**, **`swarm`**) |
| **`/usr/share/man/man1/foxxycode.1.gz`** | **`man foxxycode`** |
| **`/usr/share/bash-completion/completions/foxxycode`** | bash completion |
| **`/usr/share/zsh/site-functions/_foxxycode`** | zsh completion |
| **`/usr/lib/systemd/user/foxxycode.service`** | systemd user unit for **`foxxycode serve`**, installed and **not enabled** |
| **`/usr/share/doc/foxxycode/config.example.yaml`** | starting point for **`~/.foxxycode/config.yaml`** |
| **`/usr/share/doc/foxxycode/LICENSE`**, **`copyright`** | licence |

The package enables the unit for nobody, and there is no system service, no system account and
nothing under **`/etc`**. Configuration, sessions, skills and credentials stay in the invoking
user's **`~/.foxxycode`**, so one installed package serves every user on the machine, each with their
own state, and what to run - the console, the HTTP gateway, an editor over ACP, a service - stays
each user's decision. The message printed at installation says the unit is there and not enabled;
**`foxxycode serve install`**, run as the user the service is for, enables and starts it (see
[the service guide](../operate/serve.md#as-a-systemd-user-service-on-linux)).

### First run

```bash
mkdir -p ~/.foxxycode
cp /usr/share/doc/foxxycode/config.example.yaml ~/.foxxycode/config.yaml
# set a provider key in ~/.foxxycode/config.yaml
foxxycode
```

### Upgrading and removing

Upgrade through the package manager, or let FoxxyCode fetch the release package for you as root - both
end in the same place, and **`foxxycode update`** as an ordinary user will say so rather than silently
replacing a packaged file (see [update.md](update.md#installations-owned-by-a-package-manager)):

```bash
sudo apt-get install ./foxxycode_<newer>_linux_amd64.deb   # or dnf install ./...rpm
sudo foxxycode update -y                                   # downloads and installs the package
foxxycode serve install                                    # if you run the service: restart it on the new binary
```

A running service keeps the binary it started with until it restarts, which is what the last line
does; the upgrade prints the same reminder.

```bash
foxxycode serve uninstall        # first, as each user that enabled the service
sudo apt-get remove foxxycode    # or: sudo dnf remove foxxycode
rm -rf ~/.foxxycode ~/FoxxyCode      # only if you also want the sessions, config and workspace gone
```

The package removal cannot reach into each account's **`~/.config`**, so it leaves an enabled
service enabled and prints the commands that clear it
([Removing the service](../operate/serve.md#removing-the-service)).

There is no apt or dnf repository to subscribe to: the packages are release assets, so a new version
arrives when you install the newer file or run **`sudo foxxycode update`**, not from a background
**`apt upgrade`**.

### Building the packages yourself

```bash
make deb
make rpm
```

See [build.md](../contributing/build.md#distribution-packages).

## macOS (Homebrew)

If the publisher provides a tap, replace **`owner/name`** with its name. Otherwise download the macOS archive from [Releases](https://github.com/hijera/foxxy-agent/releases).

```bash
brew install owner/name/foxxycode
```

Every release publishes **`foxxycode.rb`** beside the archives, rendered with the checksums of the macOS
archives of that same tag. The cask installs the same **`foxxycode`** binary the macOS archive carries,
plus **`man foxxycode`** and the bash and zsh completions. It does not install **`tmux`**: its caveats,
printed after the install and by **`brew info --cask foxxycode`**, recommend **`brew install tmux`**
for a console session that outlives the terminal. Removal goes through Homebrew:

```bash
brew uninstall --cask foxxycode      # brew zap --cask foxxycode also removes ~/.foxxycode
```

Run **`brew upgrade --cask foxxycode`** to upgrade from the tap.

**`brew install --cask foxxycode`** by name needs FoxxyCode in one of Homebrew's own repositories, and that is
still open. Homebrew routes open-source command-line software to **homebrew/core** as a formula built
from source, so the cask above is our own distribution channel rather than a submission - the whole
path, including what currently blocks it, is in [homebrew.md](homebrew.md).

**`foxxycode update`** recognises a Homebrew install and points back at **`brew upgrade`** rather than
replacing a file Homebrew tracks: **`brew upgrade --cask foxxycode`** for this cask, and
**`brew upgrade foxxycode`** for a formula. Homebrew refuses to run under **`sudo`**, so there is no
privileged shortcut there.

If macOS blocks the first run because the binary is not notarised, clear the quarantine flag:
**`xattr -d com.apple.quarantine "$(which foxxycode)"`**.

## Android (Termux)

Download the **Android** archive from [GitHub Releases](https://github.com/hijera/foxxy-agent/releases), unpack it and put `foxxycode` on `PATH`. Full commands are on [Android (Termux)](android.md#install).

Choose **`foxxycode_X.Y.Z_android_arm64.tar.gz`** on a
64-bit ARM device and **`foxxycode_X.Y.Z_android_amd64.tar.gz`** on x86_64. The Linux archive does not
start there: a Termux that targets Android 10 or later runs every
program through Android's linker, which turns a static executable away with
**`has unexpected e_type: 2`**. Use **`~/.local/bin`** for the binary and **`~/.local/share`** for the man page and completions, and add the binary directory to `PATH` in **`~/.bashrc`**. What differs
on the device (the programs FoxxyCode starts, certificates, running **`foxxycode serve`** in the background)
is on its own page: [Android (Termux)](android.md).

## After install

```bash
export PATH="$HOME/.local/bin:$PATH"
foxxycode -v
# edit ~/.foxxycode/config.yaml
foxxycode serve            # every subsystem config.yaml enables, in this terminal
foxxycode serve --daemon   # in the background, restarted if it dies
foxxycode serve install    # Linux: as a systemd user service
```

On Linux with systemd, **`foxxycode serve install`** runs it as a user service of your account instead:
it enables the unit a package installed, or writes one for a manually installed binary,
and starts it working in **`~/FoxxyCode`**. **`foxxycode serve uninstall`** takes it away again. See
[the service guide](../operate/serve.md#as-a-systemd-user-service-on-linux) for the log, keeping it
running after logout and removing it. **`foxxycode serve --daemon`** is the route where there is no
systemd.

## Windows

### Desktop MSI (per user)

Download `foxxycode-desktop_<version>_windows_amd64.msi` from [GitHub Releases](https://github.com/hijera/foxxy-agent/releases). Separate CLI and desktop ZIPs are also available. Check the installer's SHA-256 against its entry in `SHA256SUMS` from the same release.

Double-click the MSI or run this command in PowerShell from the download folder. Replace `<version>` with the release number.

```powershell
msiexec /i .\foxxycode-desktop_<version>_windows_amd64.msi
```

To build the MSI from source on Windows, run `make msi` in Git Bash or MSYS2. The installer lands in `dist`.

The installer places two binaries in **`%LOCALAPPDATA%\Programs\foxxycode`**: **`foxxycode.exe`** (the full CLI, including **`-p`**, the interactive console and **`acp`**) and **`foxxycode-desktop.exe`** (the WebView2 GUI). It creates a Start menu shortcut for the desktop app and prepends that directory to the **user `Path`**. It is a per-user installation and does not require elevation. Open a new terminal after installation; **`foxxycode -p "..."`** then runs a one-shot prompt, while the Start menu shortcut opens the desktop app.

Upgrade both binaries by installing the newer MSI. **`foxxycode update`** updates only the CLI.
A forced repair with **`msiexec /fa <path-to-the-msi>`** restores both executables from the package,
even if you updated the CLI separately. Do not run **`foxxycode-desktop update`** because it would replace
the desktop app with the CLI.

The installation directory is fixed. Passing **`INSTALLFOLDER`** on the command line does not change it.
If the directory is already in your **`Path`**, the MSI leaves the entry alone. It recognizes the absolute
path and **`%LOCALAPPDATA%\Programs\foxxycode`**, including entries in quotes or with a trailing backslash.

Uninstall through Windows Settings or **`msiexec /x <path-to-the-msi>`**. Windows removes both executables,
the shortcut and any **`Path`** entry the MSI added. Configuration and sessions remain in **`%USERPROFILE%\.foxxycode`**.

When you launch from the Start menu without a saved project or an explicit working directory,
the app starts in **`FoxxyCode`** under your Windows Documents folder. Uninstall leaves your files there.

### Install locations

| What | Path |
|------|------|
| CLI binary | `%LOCALAPPDATA%\Programs\foxxycode\foxxycode.exe` |
| Desktop binary | `%LOCALAPPDATA%\Programs\foxxycode\foxxycode-desktop.exe` |
| Config | `%USERPROFILE%\.foxxycode\config.yaml` |
| Sessions / memory | `%USERPROFILE%\.foxxycode\sessions\` |

The user directory is **`$env:USERPROFILE`** (`%USERPROFILE%`), **not** `$HOME` — `$HOME` is unreliable across Windows PowerShell and Git Bash setups (Git Bash `$HOME` may differ from `%USERPROFILE%`).

### PATH in the current session

After adding the binary directory to the **user** `PATH`, new terminals pick it up automatically; the terminal you installed from does **not**. Either open a new terminal, or refresh in place:

```powershell
$env:Path = [Environment]::GetEnvironmentVariable("Path","User") + ";" + [Environment]::GetEnvironmentVariable("Path","Machine")
```

(`refreshenv` also works if you have Chocolatey.)

### Editor / agent integrations: use the absolute path

Some harnesses spawn **`foxxycode acp`** via `cmd /c` or `sh -c` and do not inherit the user `PATH`. To avoid "command not found" wiring bugs, configure clients with the absolute path:

```text
%LOCALAPPDATA%\Programs\foxxycode\foxxycode.exe
```

## Docker

```bash
docker compose pull && docker compose up -d
```

See [Docker](docker.md).

## Upgrade

```bash
foxxycode update -y
```

See [update.md](update.md).

## Build from source

See [build.md](../contributing/build.md) and the README section **Other installation methods**.
