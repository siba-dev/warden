# warden

A terminal UI (TUI) for managing Docker sandboxes (`sbx`).

- Runs on Windows, Linux and macOS.
- One self-contained binary per OS, no runtime to install.

> **Status:** early. Warden manages a list of project directories and shows which `sbx` sandboxes use each one. It cannot start, stop or remove sandboxes yet.

## Usage

```
warden              open the TUI
warden reset [-y]   delete warden's config (all saved projects); -y skips the prompt
warden help         show help (also -h and --help, and after reset)
```

### Screens and keys

| Screen | Keys |
|---|---|
| Project list | `↑/↓` or `j/k` move · `a` add · `d` remove (asks first) · `r` refresh sandboxes · `q` quit |
| First run (no projects) | `enter` add your first project · `q` quit |
| Directory chooser | `↑/↓` move · `→`/`enter` open · `←`/`backspace` up · `space` choose this directory · `.` toggle hidden · `esc` cancel |
| Remove dialog | `←/→` (or `tab`) choose · `enter` confirm the focused choice (starts on keep) · `y` remove · `n` or `esc` keep |
| Anywhere | `ctrl+c` twice within 2 seconds to exit (the first press shows a hint) |

The directory chooser is built in rather than native, so it looks and behaves the same on every OS. It shows directories only and starts in your home directory.

### Sandboxes

The Details pane lists the `sbx` sandboxes whose workspace is the selected project directory: status (● running, ○ stopped, ◐ other), name and agent. Warden runs `sbx --no-input ls --json` on start, every 5 seconds, after adding a project and on `r`.

- A sandbox is listed only under the project that is its **first** workspace (its primary one). If the project is only a later workspace of a sandbox, or a parent or sub-directory of its first workspace, the sandbox is not listed. Running sandboxes come first, then by name.
- Paths are compared after resolving symlinks, so `/home/me/x` and `/var/home/me/x` match on systems where `/home` is a symlink (Fedora Atomic and similar).
- Cloud (detached) sandboxes have no workspace and never match. Only local sandboxes are listed.
- If `sbx` is missing or you are not signed in, the pane says so (for example `not signed in to Docker · try: sbx login`) and warden keeps working. Run `sbx login` once.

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
  ]
}
```

- `version` is the format version. A warden that is older than the file refuses to start and says to update, rather than dropping settings it doesn't know.
- Writes go through a temp file and a rename, so a crash can't leave a half-written file.
- A `projects.json` from earlier builds (a bare list of paths) is migrated to `config.json` on first launch and then removed.
- `warden reset` deletes the whole `warden` folder, so the next launch shows the first-run screen. It never touches the project directories themselves. Saved paths are not checked for existence.

## Development

Requires Go 1.27 (pinned in `mise.toml`).

```
go run .                                        # run the TUI (needs a real terminal)
go test ./...                                   # tests
GOOS=windows GOARCH=amd64 go build -o warden.exe .   # cross-compile (also darwin/arm64, linux/amd64)
```

Built on Bubble Tea v2, Bubbles v2 and Lip Gloss v2 (`charm.land/.../v2`). Use the v2 import paths, since the `github.com/charmbracelet/...` ones are deprecated.

### Layout

| Path | What |
|---|---|
| `main.go` | Command handling (`warden`, `warden reset`) and styled CLI output |
| `internal/sbx/` | The `sbx` client (an interface, the real `sbx ls` runner, a fake for tests) and matching sandboxes to project directories |
| `internal/projects/` | The settings file (`config.json`): load, save, migrate, reset |
| `internal/theme/` | Colours (light and dark) and shared drawing helpers: frames, selected row, key chips, gradient mark |
| `internal/ui/` | The root Bubble Tea model and screens |
| `internal/ui/dirpicker/` | The directory chooser |

### Design

The look is "rich and layered" in a warm earthy palette: titled rounded frames, a tinted selected row, key chips and a gradient title chip and mark. It needs true colour for the gradient; it uses only standard Unicode glyphs (no Nerd Fonts).

- All colours live in `internal/theme`; screens never contain hex values.
- Warden asks the terminal for its background colour at start and picks the light or dark variant.
- Every screen fills the terminal height, with the title on top and key help pinned to the bottom.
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

1. Sandbox actions from the Details pane: start, stop, remove, open a shell.
2. A log viewer.
3. Show a sandbox's published ports and mounts (`sbx inspect --json`).
4. A GoReleaser config for Windows, Linux and macOS.
5. Windows: drive switching in the directory chooser (it cannot leave the current drive yet).
