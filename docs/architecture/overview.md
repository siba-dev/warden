# Architecture

Warden is a thin layer over the `sbx` command. It keeps its own settings (projects, kits and profiles) in one file, and asks `sbx` for everything else every time: which sandboxes exist, what they were built from and what their kits are now. It never keeps a copy of sandbox state, so changes made outside warden show up too.

It is written in Go with Bubble Tea, Bubbles and Lip Gloss ([decision 0001](../decisions/0001-go-and-bubble-tea.md)). Use the v2 import paths (`charm.land/.../v2`), since the `github.com/charmbracelet/...` ones are deprecated.

## How warden talks to sbx

- `sbx` is always called with a list of arguments, never through a shell, so Windows paths with spaces and drive letters pass unchanged.
- Every call except `sbx run` runs with `--no-input`, and the ones that read ask for JSON (`--json` or `--format json`), which warden parses. `sbx run` runs without `--no-input`, because it is interactive.
- Whether a sandbox still matches its profile is worked out from images that `sbx` builds, compared by digest. See the [sandbox sync design](../design/sandbox-sync.md) and [decision 0002](../decisions/0002-sandbox-sync-without-state.md).
- Launching hands the terminal to `sbx run` ([decision 0003](../decisions/0003-warden-launches-sandboxes.md)).

## Code layout

| Path | What |
|---|---|
| `main.go`, `run.go` | Command handling (`warden`, `warden run`, `warden reset`, `warden version`) and styled CLI output |
| `internal/sbx/` | The `sbx` client (an interface, the real runner for `sbx ls`, `inspect`, `template ls`, `kit inspect`, `create`, `rm` and `run` (`run.go`), copying the output of `create`, `rm` and `kit inspect` to a log set on the context (`log.go`), a fake for tests), matching sandboxes to project directories, classifying and checking kit references, and tracing a sandbox to the kit images it was built from (`trace.go`) |
| `internal/launch/` | Launching: which directory, profile and sandbox name `warden run` or `enter` means, whether the sandbox exists, `sbx run` on the terminal, and what warden prints there for both (`console.go`) |
| `internal/kitsync/` | Sandbox names (`<profile>-<folder>`) and name clashes between projects, and whether a sandbox still matches its profile (in sync, out of date with a list of changes, profile removed, unknown), from what `internal/sbx` traced. `Check` is pure; `Gather` (`gather.go`) asks the `sbx` client for what `Check` needs (`inspect`, `template ls` and `kit inspect` of every kit) |
| `internal/config/` | The settings file (`config.json`): projects with their profile, the kit catalog and profiles; load, save, validate, migrate, reset |
| `internal/theme/` | Colours (light and dark) and shared drawing helpers: frames, lists and panes, selected row, key chips and footer, gradient mark |
| `internal/ui/` | The root Bubble Tea model, the home (projects) screen with profile assignment, sandbox update and delete (`sandbox.go`, `sync.go`), running with `enter`, which also creates (`launch.go`), the sbx log of updates and deletes (`log.go`), and the switch to sub-screens |
| `internal/ui/dirpicker/` | The directory chooser |
| `internal/ui/kits/` | The kit catalog screen |
| `internal/ui/profiles/` | The profiles screen |
| `internal/ui/form/` | Labelled text fields with tab focus, used by the kit and profile forms |
| `docs/` | The docs: getting started, features, reference, architecture, decision records, design docs and the roadmap (see [docs/README.md](../README.md)) |
| `README.md`, `CONTRIBUTING.md` | The project overview, and how to build, test and send a change |
| `.goreleaser.yaml`, `.github/workflows/release.yml` | Releases: the binaries GoReleaser builds when a `v` tag is pushed |
| `LICENSE` | The MIT license warden is released under |
| `CLAUDE.md`, `.github/pull_request_template.md` | The rule that every change updates the docs it makes wrong, for Claude and for PRs (see [Keep the docs current](../../CONTRIBUTING.md#keep-the-docs-current)) |

## UI design rules

The look is "rich and layered" in a warm earthy palette: titled rounded frames, a tinted selected row, key chips and a gradient title chip and mark. It needs true colour for the gradient; it uses only standard Unicode glyphs (no Nerd Fonts).

- All colours live in `internal/theme`; screens never contain hex values.
- Warden asks the terminal for its background colour at start and picks the light or dark variant.
- Every screen fills the terminal height, with the title on top and key help pinned to the bottom. Key help has a left group (actions on the screen) and an optional right group flush with the right edge (`theme.FooterSplit`): the keys that switch screens, then quit, which the root model adds on every screen (`q`, or `ctrl+c` while a form's text field has the keys). Key help that is too wide drops its "move" hint, then its padding, then left hints from the right; a status that does not fit between the groups goes on the row above.
- Frames pad or truncate every line to a fixed width, and a test (`internal/theme`) checks that borders cannot misalign. Avoid emoji and other double-width glyphs.

## Decisions and designs

- [Decision records](../decisions/): one short file per decision, with why it was made.
- [Design docs](../design/): plans for features that took more than one PR, marked implemented once built.
