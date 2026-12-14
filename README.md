# warden

A terminal UI (TUI) for managing Docker sandboxes (`sbx`).

- Runs on Windows, Linux and macOS.
- One self-contained binary per OS, no runtime to install.

> **Status:** early. Warden manages a list of project directories and shows which `sbx` sandboxes use each one. You can also keep a catalog of kits and define profiles (a workload kit, the agent, plus mixins), but warden cannot start, stop or remove sandboxes yet, so profiles are not used for anything yet.

## Usage

```
warden              open the TUI
warden reset [-y]   delete warden's config (saved projects, kits and profiles); -y skips the prompt
warden help         show help (also -h and --help, and after reset)
```

### Screens and keys

| Screen | Keys |
|---|---|
| Project list | `↑/↓` move · `a` add · `d` remove (asks first) · `r` refresh sandboxes · `p` profiles · `k` kits · `q` quit |
| First run (no projects) | `enter` add your first project · `p` profiles · `k` kits · `q` quit |
| Kits | `↑/↓` move · `a` add · `e` edit name and description · `d` remove (asks first) · `p` profiles · `esc` back |
| Profiles | `↑/↓` move · `a` add · `e` edit · `d` remove (asks first) · `k` kits · `esc` back |
| Kit and profile forms | `tab`/`shift+tab` (or `↑/↓`) next/previous field · `←/→` choose the kit type or the profile's workload · `space` tick a mixin · `enter` save · `esc` cancel |
| Directory chooser | `↑/↓` move · `→`/`enter` open · `←`/`backspace` up · `space` choose this directory · `.` toggle hidden · `esc` cancel |
| Remove dialogs (projects, kits, profiles) | `←/→` (or `tab`) choose · `enter` confirm the focused choice (starts on keep) · `y` remove · `n` or `esc` keep |
| Anywhere | `ctrl+c` twice within 2 seconds to exit (the first press shows a hint) |

The directory chooser is built in rather than native, so it looks and behaves the same on every OS. It shows directories only and starts in your home directory.

### Sandboxes

The Details pane lists the `sbx` sandboxes whose workspace is the selected project directory: status (● running, ○ stopped, ◐ other), name and agent. Warden runs `sbx --no-input ls --json` on start, every 5 seconds, after adding a project and on `r`.

- A sandbox is listed only under the project that is its **first** workspace (its primary one). If the project is only a later workspace of a sandbox, or a parent or sub-directory of its first workspace, the sandbox is not listed. Running sandboxes come first, then by name.
- Paths are compared after resolving symlinks, so `/home/me/x` and `/var/home/me/x` match on systems where `/home` is a symlink (Fedora Atomic and similar).
- Cloud (detached) sandboxes have no workspace and never match. Only local sandboxes are listed.
- If `sbx` is missing or you are not signed in, the pane says so (for example `not signed in to Docker · try: sbx login`) and warden keeps working. Run `sbx login` once.

### Kits

In `sbx`, a sandbox is made of kits: exactly one **workload** kit, which is the agent, and any number of **mixins**, which add tools, settings or network access. The built-in agents (`claude`, `codex`, ...) are workload kits too. Warden keeps a catalog of the kits you use, and profiles pick from it. Kit sets (a ready-made workload plus mixins) are not supported.

A kit has four values:

- **Kit** (the `id`): the reference warden will hand to `sbx`. One of:
  - a local directory or ZIP file. Warden stores it as an absolute path, so `./x`, `../x` and `~/x` are resolved when you add it. As in `sbx`, a relative path must start with `./` or `../`.
  - a git URL: `git+https://github.com/org/repo.git#ref=v1.0&dir=mixins/foo` or `git+ssh://...`
  - a registry (OCI) reference: `ghcr.io/org/kit:1`, `org/kit:latest`. A bare name such as `python` is a registry reference too. Add a built-in agent by its registry reference, for example `sbx/claude`.
  
  The id is the kit's key: it cannot be changed. To point at another kit, add a new one.
- **Type**: `workload` or `mixin`, chosen with `←/→` when you add the kit (stored as `kind`). It cannot be changed either.
- **Name** (required) and **Description**, which you can edit.

When you add a kit, and each time you open the kit screen, warden checks it:

- **✓ verified**: a local kit that `sbx --no-input kit inspect --offline --format json` loads, and whose `kind` matches the chosen type. A `spec.yaml` calls a workload `kind: sandbox` (schema v2, where `kind: agent` is accepted too) or `kind: workload` (v3). This needs neither the sbx daemon nor a login.
- **◐ not verified**: git and registry kits (`sbx` can only check those online, signed in) are only checked for shape, and their type is taken as you chose it. A local kit is also unverified when `sbx` is not installed.
- **✕ and the reason**: the path does not exist, the kit does not load, or its kind is not the chosen type (for example a workload added as a mixin). A kit that fails when you add it is not saved.

A kit that a profile uses cannot be removed; warden names the profiles to change first.

### Profiles

A profile is one workload kit plus any number of mixins from the catalog, saved under a name. Profiles are global, not tied to a project. A profile has a **name** (its key, unique ignoring case, cannot be changed), a **description**, a **workload** (required; chosen with `←/→` from the catalog's workload kits) and **mixins** (ticked with `space`; they keep the catalog's order). Until the catalog has a workload kit, the profile screen asks you to add one first.

If a profile names a kit that is not in the catalog (only possible by editing `config.json` by hand), warden shows a warning instead of failing. When you save the profile, the workload you picked replaces a missing one and missing mixins are dropped.

### Settings file

All settings live in one JSON file, `config.json`, inside a `warden` folder in your OS config directory:

| OS | Path |
|---|---|
| Linux | `~/.config/warden/config.json` (or `$XDG_CONFIG_HOME/warden/`) |
| macOS | `~/Library/Application Support/warden/config.json` |
| Windows | `%AppData%\warden\config.json` |

```json
{
  "version": 1,
  "projects": [
    "/home/siba/IdeaProjects/siba-dev/warden"
  ],
  "kits": [
    {"id": "sbx/claude", "kind": "workload", "name": "Claude", "description": ""},
    {"id": "/home/siba/kits/python", "kind": "mixin", "name": "Python tools", "description": "uv, ruff and pytest"},
    {"id": "ghcr.io/org/kit:1", "kind": "mixin", "name": "Org defaults", "description": ""}
  ],
  "profiles": [
    {"name": "Web dev", "description": "Claude with Python tools", "workload": "sbx/claude", "mixins": ["/home/siba/kits/python"]}
  ]
}
```

- `version` is the format version. A warden that is older than the file refuses to start and says to update, rather than dropping settings it doesn't know.
- `kits` and `profiles` were added to version 1 before warden's first release. A file without them loads with both empty.
- Writes go through a temp file and a rename, so a crash can't leave a half-written file.
- A `projects.json` from earlier builds (a bare list of paths) is migrated to `config.json` on first launch and then removed.
- `warden reset` deletes the whole `warden` folder, so the next launch shows the first-run screen. It never touches the project directories or the kits themselves. Saved paths are not checked for existence.

## Development

Requires Go 1.27 (pinned in `mise.toml`).

```
go run .                                        # run the TUI (needs a real terminal)
go test ./...                                   # tests
GOOS=windows GOARCH=amd64 go build -o warden.exe .   # cross-compile (also darwin/arm64, linux/amd64)
```

CI (`.github/workflows/ci.yml`) runs on every pull request and on pushes to `main`. It checks `gofmt`, `go vet` and that `go.mod` is tidy, runs the tests on Linux, macOS and Windows (plus `-race` on Linux), and cross-compiles for linux, darwin and windows on amd64 and arm64. Dependabot (`.github/dependabot.yml`) opens weekly PRs for Go modules (minor and patch updates grouped into one) and for the GitHub Actions the workflow uses. It does not update the Go version in `go.mod` and `mise.toml`; bump both together by hand.

Built on Bubble Tea v2, Bubbles v2 and Lip Gloss v2 (`charm.land/.../v2`). Use the v2 import paths, since the `github.com/charmbracelet/...` ones are deprecated.

### Layout

| Path | What |
|---|---|
| `main.go` | Command handling (`warden`, `warden reset`) and styled CLI output |
| `internal/sbx/` | The `sbx` client (an interface, the real runner for `sbx ls` and `sbx kit inspect`, a fake for tests), matching sandboxes to project directories, and classifying and checking kit references |
| `internal/config/` | The settings file (`config.json`): projects, the kit catalog and profiles; load, save, validate, migrate, reset |
| `internal/theme/` | Colours (light and dark) and shared drawing helpers: frames, lists and panes, selected row, key chips and footer, gradient mark |
| `internal/ui/` | The root Bubble Tea model, the home (projects) screen and the switch to sub-screens |
| `internal/ui/dirpicker/` | The directory chooser |
| `internal/ui/kits/` | The kit catalog screen |
| `internal/ui/profiles/` | The profiles screen |
| `internal/ui/form/` | Labelled text fields with tab focus, used by the kit and profile forms |
| `docs/sandbox-sync.md` | Design: creating sandboxes from profiles and keeping them in sync (proposal) |
| `scripts/sbx-probe.sh` | Checks the `sbx` behaviour that design relies on; run it by hand with a local kit |

### Design

The look is "rich and layered" in a warm earthy palette: titled rounded frames, a tinted selected row, key chips and a gradient title chip and mark. It needs true colour for the gradient; it uses only standard Unicode glyphs (no Nerd Fonts).

- All colours live in `internal/theme`; screens never contain hex values.
- Warden asks the terminal for its background colour at start and picks the light or dark variant.
- Every screen fills the terminal height, with the title on top and key help pinned to the bottom. Key help that is too wide drops its "move" hint, and a status that does not fit beside it goes on the row above.
- Frames pad or truncate every line to a fixed width, and a test (`internal/theme`) checks that borders cannot misalign. Avoid emoji and other double-width glyphs.

## Decision: implementation language

**Go, with [Bubble Tea](https://github.com/charmbracelet/bubbletea)** (plus Bubbles and Lip Gloss).

### Why

- Single static binary (about 10 MB) with no runtime to install.
- Trivial cross-compilation; releases are easy with GoReleaser and GitHub Actions.
- Mature, well-documented TUI ecosystem.
- Warden mostly shells out to `sbx` and parses the output. Goroutines suit polling and log streaming.
- Fast to develop in; the performance of Rust isn't needed for an orchestration UI.

### Alternatives considered

| Option | Verdict |
|---|---|
| Rust + Ratatui | Great binary and performance, but slower to develop and harder to cross-compile. |
| TypeScript (Ink) via Bun/Node SEA | Bundled runtime makes binaries 50-100 MB; more Windows terminal quirks. |
| Python + Textual | Poor single-binary story; breaks the "no installs" goal. |
| .NET + Terminal.Gui | Works with AOT, but larger binaries and a smaller TUI community. |

## Roadmap

1. Launch a profile for a project: `sbx create`/`sbx run WORKLOAD PATH --kit MIXIN ...` and hand the terminal over to the agent.
2. A default profile per project, remembered in `config.json`.
3. Decide what launching does when the project already has a sandbox (reuse it, ask, or always create a new one).
4. A default config on first run (for example the built-in agents as workload kits and a starter profile).
5. Per-profile settings: CPUs, memory, published ports, environment, network policy, kit arguments (`--kit-arg`).
6. Sandbox actions from the Details pane: start, stop, remove, open a shell.
7. A log viewer.
8. Show a sandbox's published ports and mounts (`sbx inspect --json`).
9. A GoReleaser config for Windows, Linux and macOS.
10. Windows: drive switching in the directory chooser (it cannot leave the current drive yet).
