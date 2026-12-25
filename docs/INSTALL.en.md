# Installing QG

Pick whichever method already fits your workflow. None of them is "the official"
one.

| Method | Command | Self-update |
| --- | --- | --- |
| Install script (Linux, macOS) | `curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh \| bash` | `qg upgrade` |
| Install script (Windows) | `irm https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.ps1 \| iex` | `qg upgrade` |
| npm | `npm install -g @quebragalho/cli` | `qg upgrade` (runs npm) |
| Release archive | download from [Releases](https://github.com/quebragalho-dev/quebragalho-cli/releases) | `qg upgrade` |
| mise | `mise use -g ubi:quebragalho-dev/quebragalho-cli` | `mise upgrade` |
| `go install` | `go install github.com/quebragalho-dev/quebragalho-cli/cmd/qg@latest` | run again |
| Source | `make build` | rebuild |

`qg upgrade` follows whoever owns the binary: it delegates to npm for npm
installs and replaces the binary in place for everything else—including
mise-managed installs (the exception: use `mise upgrade`). If the binary lives
inside a Homebrew keg (defensive detection; there is no published formula),
`qg upgrade` refuses to overwrite it so it does not fight brew's records—the
error message tells you to run `brew upgrade qg`.

Release archives underpin most of the methods above: the install script
downloads the archive for your platform from GitHub Releases and verifies its
checksum before installing.

## Quick install (curl | sh) — Linux and macOS

```bash
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | bash
```

What the script does:

1. detects your platform (`macos`/`linux`) and architecture (`x64`/`arm64`);
2. downloads `qg-v<version>-<platform>-<arch>.tar.gz` and its matching `.sha256`
   file from the GitHub release;
3. verifies the SHA-256 checksum before extracting;
4. installs the binary to **`/usr/local/bin/qg`** (mode 755)—or the directory
   you specify—along with the optional sandbox helpers;
5. creates the real alias **`/usr/local/bin/quebragalho`** (a relative symlink to
   `qg`);
6. runs `qg --version` to confirm the installed binary executes on your
   platform.

Then simply run:

```bash
qg --version
quebragalho --version   # alias — same binary
```

### Permissions and custom directory

`/usr/local/bin` usually requires administrator write permissions. If the script
fails with a permission error, pick one of these options:

```bash
# option 1: with sudo
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | sudo bash

# option 2: user directory (no sudo)
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | QG_INSTALL_DIR="$HOME/.local/bin" bash
```

Useful flags: `--version <version>` pins a release (default: `latest`),
`--repo <owner/repo>` changes the repository, and `--install-dir <path>` is the
same as `QG_INSTALL_DIR`. The same options exist as environment variables:
`QG_VERSION` (default: `latest`), `QG_REPO` (default:
`quebragalho-dev/quebragalho-cli`), and `QG_INSTALL_DIR` (default:
`/usr/local/bin`).

Without `--install-dir`/`QG_INSTALL_DIR`, the default `/usr/local/bin` requires
admin write access. If it is not writable, the script automatically falls back
to a writable user directory, preferring one already on your `PATH`, in this
order: `$HOME/.local/bin`, `/opt/homebrew/bin`, `$HOME/.bin`. The script tells
you which directory it chose and warns if it is not on your `PATH`.

## PATH

`qg` only works from any directory if the install directory is on your `PATH`.
`/usr/local/bin` usually is; if it isn't:

```bash
export PATH="/usr/local/bin:$PATH"
# if you installed to ~/.local/bin:
export PATH="$HOME/.local/bin:$PATH"
```

To make it permanent, add the matching line to your `~/.bashrc`, `~/.zshrc`, or
equivalent.

The install script itself warns you when the chosen directory is not on `PATH`.

## Linux / Ubuntu 24.04+: sandbox

`qg` commands (bash, MCP servers, hooks) run inside bubblewrap (`bwrap`) when it
works. On Ubuntu 24.04 and later, AppArmor blocks unprivileged user namespaces
by default (`kernel.apparmor_restrict_unprivileged_userns=1`): `bwrap` is
installed, but fails with
`bwrap: loopback: Failed RTM_NEWADDR: Operation not permitted`. Without a fix,
`qg` warns once per session ("Sandbox unavailable…") and commands run without
native isolation. `qg doctor` shows the diagnosis.

The recommended fix is an AppArmor profile just for `bwrap` (it allows only
`bwrap`, without weakening protection for the rest of the system):

```bash
sudo tee /etc/apparmor.d/bwrap > /dev/null <<'EOF'
abi <abi/4.0>,
include <tunables/global>
profile bwrap /usr/bin/bwrap flags=(unconfined) {
  userns,
  include if exists <local/bwrap>
}
EOF
sudo apparmor_parser -r /etc/apparmor.d/bwrap
```

Verify with `qg doctor`: the `sandbox.backend` check should return to `pass` and
`qg sandbox policy` should show `backend: linux-bwrap`.

The alternative is to allow unprivileged user namespaces system-wide:

```bash
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
```

This works, but it **reduces protection for the entire system**, not just
`bwrap`—prefer the AppArmor profile above. To persist it across reboots, write
`kernel.apparmor_restrict_unprivileged_userns=0` under `/etc/sysctl.d/`.

## Uninstalling

If you saved API keys, remove them before deleting `qg`: on macOS they are
stored in the system keyring by default, which deleting the config folder does
not clear. `qg logout` deletes the Quebra-Galho key (the default login);
`qg providers remove <name>` deletes the key for each saved provider—both
remove the key from the keyring or credentials file.

On Linux and macOS, remove what the install script copied: the binary, the
alias, the `helpers` folder, and the sandbox helpers (Linux only). If you
chose a different folder, adjust the path:

```bash
sudo rm -rf /usr/local/bin/{qg,quebragalho,helpers,qg-linux-sandbox,qg-seccomp}
# user-directory install:
rm -rf "$HOME"/.local/bin/{qg,quebragalho,helpers,qg-linux-sandbox,qg-seccomp}
```

All that remains are local files, if you have run `qg`:

```bash
rm -rf "${XDG_CONFIG_HOME:-$HOME/.config}/qg"    # config, theme, and plugins
rm -rf "${XDG_DATA_HOME:-$HOME/.local/share}/qg" # sessions, skills, cron, and tasks
rm -rf "${XDG_STATE_HOME:-$HOME/.local/state}/qg" # local worktrees
rm -rf ~/Library/Caches/qg                       # cache (macOS)
rm -rf "${XDG_CACHE_HOME:-$HOME/.cache}/qg"      # cache (Linux)
```

On Windows, close `qg` and delete these folders:

```powershell
Remove-Item -Recurse -Force "$env:LOCALAPPDATA\qg"             # program, cache, and local worktrees
Remove-Item -Recurse -Force "$env:APPDATA\qg"                  # config, theme, and plugins
Remove-Item -Recurse -Force "$env:USERPROFILE\.local\share\qg" # sessions, skills, cron, and tasks
```

Then remove `%LOCALAPPDATA%\qg\bin` from your user `PATH` under "Edit
environment variables for your account". If you installed into another folder
with `QG_INSTALL_DIR`, delete `qg.exe`, `qg-windows-command-runner.exe`,
`qg-windows-sandbox-setup.exe`, and `helpers` from it.

If you used the pet feature, you can manually delete what it left behind:
`pets/` inside the qg config folder and `images/frame-cache` in the same config
folder.

Installs via npm, mise, or `go install` should be removed through their own
manager (`npm uninstall -g @quebragalho/cli`, `mise uninstall …`).

## npm

```bash
npm install -g @quebragalho/cli
qg
```

The package installs **both command names**: `qg` and the `quebragalho` alias.
It supports Linux and macOS on x64 and arm64 (and Windows on x64 and arm64).
There are no install scripts and no downloads outside the npm registry. If
optional dependencies are skipped (`--omit=optional`), the wrapper downloads the
matching release binary for your platform with checksum verification.

Requirements: Node.js 18+ and network access to npm.

### If you installed under the old package name

Up through version 0.0.15 the package was named `@quebragalho-dev/cli`. That
name no longer receives releases, except for 0.0.16, which was also published
there solely to handle the migration:

- **Updating from inside qg** (the startup notice or `qg upgrade`): qg installs
  0.0.16 under the old name, then automatically switches to `@quebragalho/cli`
  and relaunches. You don't need to do anything.
- **Manually:** remove the old package before installing the new one. Both
  provide the `qg` command, and npm refuses to overwrite it.

  ```bash
  npm uninstall -g @quebragalho-dev/cli
  npm install -g @quebragalho/cli
  ```

Your saved key and settings stay where they are; you don't need to sign in
again.

## go install

The module is public; no special access is needed.

```bash
go install github.com/quebragalho-dev/quebragalho-cli/cmd/qg@latest
```

Installs as `qg` in your Go bin directory (`$GOBIN` or `~/go/bin`). The
`quebragalho` alias is not created by this method—create it if you want:

```bash
mkdir -p ~/.local/bin
ln -s "$(command -v qg)" ~/.local/bin/quebragalho
```

Requires Go 1.26.12+.

## From source

The repository is public; cloning requires no special access.

Requires Go 1.26.12+.

```bash
git clone https://github.com/quebragalho-dev/quebragalho-cli.git
cd quebragalho-cli
make build     # builds ./qg and ./quebragalho (real alias, identical bytes)
./qg
```

`make build` is the shortcut; the manual equivalent is
`go build -o qg ./cmd/qg && cp qg quebragalho`. Place either binary in a
directory on your `PATH` (`~/.local/bin` is a good choice) to run it from
anywhere.

On Linux, for native sandboxing, also build the helpers:

```bash
go build -o qg-linux-sandbox ./cmd/qg-linux-sandbox
go build -o qg-seccomp ./cmd/qg-seccomp   # optional compatibility wrapper
```

Put `qg` and `qg-linux-sandbox` in the same directory on your `PATH`. On macOS
no extra binary is needed. On Windows, `qg.exe` itself acts as the helper.

## Windows PowerShell script

```powershell
irm https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.ps1 | iex
```

By default this installs to `%LOCALAPPDATA%\qg\bin` (or `$env:QG_INSTALL_DIR`
if set) and adds that directory to your user `PATH`; reopen your terminal to use
`qg` from anywhere. To install without modifying the permanent `PATH` (for
example in CI), set `$env:QG_NO_MODIFY_PATH = "1"` beforehand.

If PowerShell blocks `qg.ps1` ("cannot be loaded because running scripts is
disabled on this system"), use `qg.cmd` (or run it from `cmd`), or allow local
scripts with:

```powershell
Set-ExecutionPolicy -Scope CurrentUser RemoteSigned
```

## mise

The repository is public; this method requires no special access.

```bash
mise use -g ubi:quebragalho-dev/quebragalho-cli
```

## Release archive format

Archives are named:

- `qg-v<version>-macos-<arch>.tar.gz`
- `qg-v<version>-linux-<arch>.tar.gz`
- `qg-v<version>-windows-<arch>.zip`

Supported targets: `macos-x64`, `macos-arm64`, `linux-x64`, `linux-arm64`,
`windows-x64`, `windows-arm64`.

Each archive has a matching `.sha256` file—the install scripts download both,
verify the checksum, and only then copy the binary. Since 0.0.22, each archive
also ships with a Sigstore bundle (`<package>.sigstore.json`), signed in CI.
Archives are built locally with:

```bash
make release   # cross-build all 6 targets + checksums + verify
```

## Verifying the signature (Sigstore)

With [cosign](https://github.com/sigstore/cosign) installed:

```bash
cosign verify-blob --bundle qg-v0.0.22-linux-x64.tar.gz.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/quebragalho-dev/quebragalho-cli/\.github/workflows/release-artifacts\.yml@refs/tags/v0.0.22$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  qg-v0.0.22-linux-x64.tar.gz
```

`scripts/install.sh` and `install.ps1` run this check automatically when
`cosign` is on `PATH`; `qg update` continues to verify SHA-256 only.

Inside the tarball are the `qg` binary, the `quebragalho` symlink (real alias),
the optional helpers, the npm wrapper, `README.md`, `package.json`, and
`VERSION`.

## Updating

Check for a new release, download, verify, and replace in place:

```bash
qg update --check
qg upgrade
```

See the [update guide](UPDATE.md) for modes, flags, and per-platform details.

`qg upgrade` behaves differently depending on who owns the binary:

- **npm**: runs `npm install -g @quebragalho/cli@latest` for you.
- **Homebrew keg (no published formula; defensive detection only)**: refuses and
  tells you to run `brew upgrade qg` (overwriting a keg binary would be reverted
  on the next `brew upgrade`).
- **everything else** (including `/usr/local/bin` from the curl script):
  downloads the verified release archive and replaces the binary in place.
