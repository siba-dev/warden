# Development

Requires Go 1.27 (pinned in `mise.toml`).

```
go run .                                        # run the TUI (needs a real terminal)
go test ./...                                   # tests
GOOS=windows GOARCH=amd64 go build -o warden.exe .   # cross-compile (also darwin/arm64, linux/amd64)
```

CI (`.github/workflows/ci.yml`) runs on every pull request and on pushes to `main`. It checks `gofmt`, `go vet` and that `go.mod` is tidy, runs the tests on Linux, macOS and Windows (plus `-race` on Linux), and cross-compiles for linux, darwin and windows on amd64 and arm64. Dependabot (`.github/dependabot.yml`) opens weekly PRs for Go modules (minor and patch updates grouped into one) and for the GitHub Actions the workflow uses. It does not update the Go version in `go.mod` and `mise.toml`; bump both together by hand.

The sbx compatibility test (`.github/workflows/sbx-compatibility.yml`) runs warden against the real `sbx` on Linux (`TestSbxCompatibility` in `internal/kitsync`). It checks only what depends on sbx: `sbx kit inspect` for every kit source, sbx's error messages, and two sandboxes. One has only a workload; the other has a local, a registry and a git mixin, and also covers `sbx ls`, `sbx run` and an update. For both, the sync check must say in sync, and report a kit whose content changed. A changed registry kit is tested by checking the sandbox against a profile that names another version of the kit, which warden treats like a moved tag. What warden makes of sbx's answers (mixins added, removed or reordered, broken kits) is covered by unit tests. Every run tests each supported sbx version listed in `.github/sbx-versions`, in parallel. The weekly run also tests the newest sbx and fails while that version is not in the list: when its test passes, add it. Support only a short window of recent versions: small differences between versions are fine in the code (such as sbx listing a local kit by path or by name), but when a new sbx would need a real workaround for an old one, drop the old version from the list instead of branching the code. Updating sbx is easy for users. A manual run can test one version. It runs on Linux only, because GitHub's macOS and Windows runners cannot start sbx's microVMs. It needs the repository secrets `DOCKER_USERNAME` and `DOCKER_PAT` (a Docker access token with Read scope) and skips the test with a warning without them. To run it locally: `WARDEN_SBX_COMPATIBILITY=1 go test -run TestSbxCompatibility -v -timeout 30m ./internal/kitsync` (it creates and removes two sandboxes, and needs a running SSH agent, which may be empty, for `sbx/github-ssh`).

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

## Design

The look is "rich and layered" in a warm earthy palette: titled rounded frames, a tinted selected row, key chips and a gradient title chip and mark. It needs true colour for the gradient; it uses only standard Unicode glyphs (no Nerd Fonts).

- All colours live in `internal/theme`; screens never contain hex values.
- Warden asks the terminal for its background colour at start and picks the light or dark variant.
- Every screen fills the terminal height, with the title on top and key help pinned to the bottom. Key help has a left group (actions on the screen) and an optional right group flush with the right edge (`theme.FooterSplit`): the keys that switch screens, then quit, which the root model adds on every screen (`q`, or `ctrl+c` while a form's text field has the keys). Key help that is too wide drops its "move" hint, then its padding, then left hints from the right; a status that does not fit between the groups goes on the row above.
- Frames pad or truncate every line to a fixed width, and a test (`internal/theme`) checks that borders cannot misalign. Avoid emoji and other double-width glyphs.
