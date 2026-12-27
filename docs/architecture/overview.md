# Architecture

Warden is a thin layer over the `sbx` command. It keeps its own settings (projects, kits and profiles) in one file, and asks `sbx` for everything else every time: which sandboxes exist, what they were built from and what their kits are now. It never keeps a copy of sandbox state, so changes made outside warden show up too.

It is written in Go with Bubble Tea, Bubbles and Lip Gloss (see [why](#go-and-bubble-tea)). Use the v2 import paths (`charm.land/.../v2`), since the `github.com/charmbracelet/...` ones are deprecated.

## How warden talks to sbx

- `sbx` is always called with a list of arguments, never through a shell, so Windows paths with spaces and drive letters pass unchanged.
- Every call except `sbx run` runs with `--no-input`, and the ones that read ask for JSON (`--json` or `--format json`), which warden parses. `sbx run` runs without `--no-input`, because it is interactive.
- Whether a sandbox still matches its profile is worked out from images that `sbx` builds, compared by digest. See [why](#no-state-file-for-sandbox-sync) and the [sandbox sync design](../design/sandbox-sync.md).
- Launching hands the terminal to `sbx run` (see [why](#warden-launches-sandboxes)).

## Why it works this way

### Go and Bubble Tea

Warden is written in Go so that it ships as one static binary per system (about 10 MB) with no runtime to install, and cross-compiles easily for releases. It mostly calls `sbx` and parses its output, which goroutines suit well for polling and log streaming, and Go is fast to develop in. Bubble Tea, Bubbles and Lip Gloss are a mature, well-documented TUI toolkit.

The other options were weighed and dropped:

| Option | Why not |
|---|---|
| Rust + Ratatui | Great binary and performance, but slower to develop and harder to cross-compile |
| TypeScript (Ink) with Bun or Node | The bundled runtime makes binaries 50 to 100 MB, and there are more Windows terminal quirks |
| Python + Textual | No good single-binary story, which breaks the "nothing to install" goal |
| .NET + Terminal.Gui | Works with AOT, but larger binaries and a smaller TUI community |

### No state file for sandbox sync

Warden has to notice when a profile or a kit changed since a sandbox was built, including changes made outside warden. `sbx` has no labels, `sbx inspect` shows no environment variables, and `sbx` can't change the kits of an existing sandbox (`sbx kit add` is deprecated and there is no `kit rm`).

So warden keeps no state of its own. It reads what a sandbox was built from out of `sbx inspect` and `sbx template ls`, and what its kits are now from `sbx kit inspect`. It compares kits by the digest of their built image, so a change that doesn't alter the built kit doesn't count. An update is always a recreate after a confirm, because it loses everything outside the workspace. Warden doesn't watch files; it checks when you select a project and when you refresh.

The cost: the check needs the sbx daemon (`sbx kit inspect --offline` doesn't report the image), and it relies on image names `sbx` doesn't document (`sbx-kit-src`, `sandbox-kit-assembled:<id>-kit-N`). A chain warden can't follow shows as unknown, never as out of date, and the [sbx compatibility pipeline](../contribute/ci-and-releases.md#sbx-compatibility) checks each new sbx version. A state file with warden's own kit hashes was rejected (more to keep consistent, and it misses changes made outside warden), as were environment variables as a stamp (not visible in `sbx inspect`) and file watching (complex for little gain). The details are in the [sandbox sync design](../design/sandbox-sync.md).

### Warden launches sandboxes

Without warden, starting a sandbox means repeating the workload, the project path and every `--kit` of the profile on `sbx run`. Warden exists to hide that, so it launches sandboxes itself, from `enter` and from `warden run`, both through `internal/launch`. Launching is the only way to create a project's sandbox; an earlier create key (`c`) was removed.

An existing sandbox is reused, after warden offers to update it when it is out of date. The default answer keeps it, since a recreate loses everything outside the workspace. A sandbox of the expected name that works in another folder is never attached. `sbx run` is interactive, so warden calls it without `--no-input`, passes on the agent's exit status, and leaves `ctrl+c` to the agent while it runs (warden catches the signal instead of ignoring it, because an ignored signal would stay ignored in `sbx`). The check before attaching costs a few seconds on the command line, since it runs `sbx kit inspect` on every kit.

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
| `docs/` | The docs: getting started, features, reference, architecture, design docs and the roadmap (see [docs/README.md](../README.md)) |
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

## Design docs

[Design docs](../design/) are plans for features that took more than one PR, marked implemented once built.
