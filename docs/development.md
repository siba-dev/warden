# Development

Requires Go 1.27 (pinned in `mise.toml`).

```
go run .                                        # run the TUI (needs a real terminal)
go test ./...                                   # tests
GOOS=windows GOARCH=amd64 go build -o warden.exe .   # cross-compile (also darwin/arm64, linux/amd64)
```

CI (`.github/workflows/ci.yml`) runs on every pull request and on pushes to `main`. It checks `gofmt`, `go vet` and that `go.mod` is tidy, runs the tests on Linux, macOS and Windows (plus `-race` on Linux), and cross-compiles for linux, darwin and windows on amd64 and arm64. Dependabot (`.github/dependabot.yml`) opens weekly PRs for Go modules (minor and patch updates grouped into one) and for the GitHub Actions the workflows use. It does not update the Go version in `go.mod` and `mise.toml`; bump both together by hand.

Pushing a tag that starts with `v` runs the release workflow (`.github/workflows/release.yml`). It runs the tests, then GoReleaser (`.goreleaser.yaml`), which creates a GitHub release with six binaries (linux, darwin and windows on amd64 and arm64) and their checksums. The release notes list the commits since the previous tag. `warden version` shows the tag, which Go records in the binary. To try the config locally, run `goreleaser release --snapshot --clean`; it writes to `dist/`, which git ignores.

The sbx compatibility pipeline (`.github/workflows/sbx-compatibility.yml`) shows whether warden works with an sbx version. It runs only when someone starts it from the Actions tab, for one version, because it pulls from Docker Hub, which limits an account's pulls. It runs warden's commands against the real `sbx` on Linux (`TestSbxCompatibility` in `internal/kitsync`): `kit inspect` of a kit from every source (local, git and registry), the errors sbx gives for kits that do not load, and two sandboxes taken through their life, one with only a workload and one with a local, a registry and a git mixin. It fails when a command fails, an error is not cleaned to one line, or the sync check gets a sandbox wrong. It saves sbx's raw answers as an artifact, one directory per sync check with the profile and the expected result in `scenario.json`, also when it fails. All kits are pinned to exact content, so an update of a kit does not change the result. It runs on Linux only, because GitHub's macOS and Windows runners cannot start sbx's microVMs, and needs the repository secrets `DOCKER_USERNAME` and `DOCKER_PAT` (a Docker access token with Read scope). The comment on `TestSbxCompatibility` says how to run it locally: it needs a working sbx (KVM on Linux, signed in, git kits from `github.com/docker/` allowed) and an SSH agent, with or without keys.

The saved answers of every supported version are in `internal/kitsync/testdata`, and `TestScenarios` runs the sync check on them in normal CI. Run the pipeline for every new sbx version and add its answers there, and run it again when you change a command warden sends to sbx. Support only a short window of recent versions: small differences between versions are fine in the code, but when a new sbx would need a real workaround for an old one, drop the old version instead of branching the code. Updating sbx is easy for users.

Commit messages and PR titles follow [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`, `ci:`, `chore:`, ...).

Built on Bubble Tea v2, Bubbles v2 and Lip Gloss v2 (`charm.land/.../v2`). Use the v2 import paths, since the `github.com/charmbracelet/...` ones are deprecated.

## Layout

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
| `docs/` | Developer docs: this file, decision records, design docs and the roadmap (see [docs/README.md](README.md)) |
| `.goreleaser.yaml`, `.github/workflows/release.yml` | Releases: the binaries GoReleaser builds when a `v` tag is pushed |
| `LICENSE` | The MIT license warden is released under |
| `CLAUDE.md`, `.github/pull_request_template.md` | The rule that every change updates the docs it makes wrong, for Claude and for PRs (see [Keeping the docs current](README.md#keeping-the-docs-current)) |

## Design

The look is "rich and layered" in a warm earthy palette: titled rounded frames, a tinted selected row, key chips and a gradient title chip and mark. It needs true colour for the gradient; it uses only standard Unicode glyphs (no Nerd Fonts).

- All colours live in `internal/theme`; screens never contain hex values.
- Warden asks the terminal for its background colour at start and picks the light or dark variant.
- Every screen fills the terminal height, with the title on top and key help pinned to the bottom. Key help has a left group (actions on the screen) and an optional right group flush with the right edge (`theme.FooterSplit`): the keys that switch screens, then quit, which the root model adds on every screen (`q`, or `ctrl+c` while a form's text field has the keys). Key help that is too wide drops its "move" hint, then its padding, then left hints from the right; a status that does not fit between the groups goes on the row above.
- Frames pad or truncate every line to a fixed width, and a test (`internal/theme`) checks that borders cannot misalign. Avoid emoji and other double-width glyphs.
