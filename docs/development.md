# Development

Requires Go 1.27 (pinned in `mise.toml`).

```
go run .                                        # run the TUI (needs a real terminal)
go test ./...                                   # tests
GOOS=windows GOARCH=amd64 go build -o warden.exe .   # cross-compile (also darwin/arm64, linux/amd64)
```

CI (`.github/workflows/ci.yml`) runs on every pull request and on pushes to `main`. It checks `gofmt`, `go vet` and that `go.mod` is tidy, runs the tests on Linux, macOS and Windows (plus `-race` on Linux), and cross-compiles for linux, darwin and windows on amd64 and arm64. Dependabot (`.github/dependabot.yml`) opens weekly PRs for Go modules (minor and patch updates grouped into one) and for the GitHub Actions the workflow uses. It does not update the Go version in `go.mod` and `mise.toml`; bump both together by hand.

Built on Bubble Tea v2, Bubbles v2 and Lip Gloss v2 (`charm.land/.../v2`). Use the v2 import paths, since the `github.com/charmbracelet/...` ones are deprecated.

## Layout

| Path | What |
|---|---|
| `main.go`, `run.go` | Command handling (`warden`, `warden run`, `warden reset`) and styled CLI output |
| `internal/sbx/` | The `sbx` client (an interface, the real runner for `sbx ls`, `inspect`, `template ls`, `kit inspect`, `create`, `rm` and `run` (`run.go`), copying the output of `create`, `rm` and `kit inspect` to a log set on the context (`log.go`), a fake for tests), matching sandboxes to project directories, classifying and checking kit references, and tracing a sandbox to the kit images it was built from (`trace.go`) |
| `internal/launch/` | Launching: which directory, profile and sandbox name `warden run` or `enter` means, whether the sandbox exists, `sbx run` on the terminal, and what warden prints there for both (`console.go`) |
| `internal/kitsync/` | Sandbox names (`<profile>-<folder>`) and name clashes between projects, and whether a sandbox still matches its profile (in sync, out of date with a list of changes, profile removed, unknown), from what `internal/sbx` traced; pure, no `sbx` calls |
| `internal/config/` | The settings file (`config.json`): projects with their profile, the kit catalog and profiles; load, save, validate, migrate, reset |
| `internal/theme/` | Colours (light and dark) and shared drawing helpers: frames, lists and panes, selected row, key chips and footer, gradient mark |
| `internal/ui/` | The root Bubble Tea model, the home (projects) screen with profile assignment, sandbox update and delete (`sandbox.go`, `sync.go`), running with `enter`, which also creates (`launch.go`), the sbx log of updates and deletes (`log.go`), and the switch to sub-screens |
| `internal/ui/dirpicker/` | The directory chooser |
| `internal/ui/kits/` | The kit catalog screen |
| `internal/ui/profiles/` | The profiles screen |
| `internal/ui/form/` | Labelled text fields with tab focus, used by the kit and profile forms |
| `docs/` | Developer docs: this file, decision records, design docs and the roadmap (see [docs/README.md](README.md)) |

## How warden talks to sbx

Warden is a layer over the `sbx` command line and nothing else ([0004](decisions/0004-sbx-cli-only.md)). It runs the `sbx` binary found on `PATH`, without a shell, and reads only what sbx prints: JSON on stdout for data, and stderr for error messages. It never reads a kit's files (such as `spec.yaml`), sbx's own state or config, or Docker directly. All calls live in `internal/sbx`; the `Client` interface there is the full list, and `sbx.Fake` stands in for it in tests.

| Command | What warden reads | Used for | Where |
|---|---|---|---|
| `sbx --no-input ls --json` | Each sandbox's name, status, agent and workspaces | The sandbox list per project; also polled every 5 seconds | `Exec.List` |
| `sbx --no-input kit inspect REF --format json` | The kit's spec as JSON: `kind`, `name`, `displayName`, `description`, `version` | Checking a kit when it is added and when the kit screen opens (does it load, is it the chosen type); fetching name, description and type into the kit form; checking every kit of a profile before a sandbox is created | `Exec.InspectKit`, `CheckKit`, `FetchKit` |
| `sbx --no-input kit inspect REF --json` | `sandbox.image` (and the digest it is pinned to) | Sync status: what each kit of the profile builds to now | `Exec.KitImage` |
| `sbx --no-input inspect NAME --json` | `image`, `kits`, `workspaces` | Sync status: what the sandbox was built from | `Exec.Inspect` |
| `sbx --no-input template ls --json` | Each image's repository, tag and digest | Sync status: tracing the sandbox's image to the kit images it was built from | `Exec.Templates` |
| `sbx --no-input create --name NAME WORKLOAD DIR --kit MIXIN ...` | Exit status; stderr on failure | Recreating a sandbox when it is updated (`u`) | `Exec.Create` |
| `sbx --no-input rm --force NAME` | Exit status; stderr on failure | Deleting a sandbox (`x`), and the first half of an update | `Exec.Remove` |
| `sbx run --name NAME [WORKLOAD DIR --kit MIXIN ...] [-- ARGS]` | Nothing: the terminal is handed over until the agent exits; its exit status becomes warden's | Launching (`enter`, `warden run`): attaching to the sandbox, or creating it first | `Exec.Run` |

Rules for these calls:

- **`--no-input` everywhere except `sbx run`.** sbx then fails at once instead of prompting (for example when not signed in), so the TUI never hangs on a hidden prompt. `sbx run` is interactive, so it runs without it.
- **JSON, not text.** Data comes only from `--json` / `--format json` output. Text output and log lines are never parsed for data. Stderr is used only to turn a failure into a short message (`cleanErr`, `cleanKitErr`: the `error:` prefix and sbx's `try: ...` hints are dropped).
- **Logged output.** `create`, `rm` and the `kit inspect --json` of the sync check copy their output to the log the TUI shows with `l` while an update or delete runs (`runLogged`). `--json` stdout is not copied, since it is data, not progress.
- **Slow calls run in the background.** `kit inspect` goes through the sbx daemon: sbx fetches a git or registry kit and builds a local v3 kit before it answers, so it can take seconds (or fail when the daemon is not running, or sbx's policy does not allow local kits). Warden runs it in a Bubble Tea command, with a timeout, and never on the 5-second poll.
- **Missing sbx is not an error.** Without `sbx` on `PATH` every call returns `ErrNotInstalled`; the TUI says so and keeps working, and a kit is then added as "not verified".
- **What warden does itself** is limited to its own config file and to paths the user gives it: it resolves a local kit path to an absolute one and checks that it exists, before handing it to sbx.

One place depends on sbx internals rather than documented output: the sync status follows sbx's internal image names (`sbx-kit-src`, `sandbox-kit-assembled:<id>-kit-N`) from `sbx inspect` through `sbx template ls` to the kit images (`internal/sbx/trace.go`, [design/sandbox-sync.md](design/sandbox-sync.md)). Checked on sbx v0.55.0 and v0.56.0. When the shape does not match, the status is "unknown", never "out of date".

## Design

The look is "rich and layered" in a warm earthy palette: titled rounded frames, a tinted selected row, key chips and a gradient title chip and mark. It needs true colour for the gradient; it uses only standard Unicode glyphs (no Nerd Fonts).

- All colours live in `internal/theme`; screens never contain hex values.
- Warden asks the terminal for its background colour at start and picks the light or dark variant.
- Every screen fills the terminal height, with the title on top and key help pinned to the bottom. Key help has a left group (actions on the screen) and an optional right group flush with the right edge (`theme.FooterSplit`): the keys that switch screens, then quit, which the root model adds on every screen (`q`, or `ctrl+c` while a form's text field has the keys). Key help that is too wide drops its "move" hint, then its padding, then left hints from the right; a status that does not fit between the groups goes on the row above.
- Frames pad or truncate every line to a fixed width, and a test (`internal/theme`) checks that borders cannot misalign. Avoid emoji and other double-width glyphs.
