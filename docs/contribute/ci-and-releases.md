# CI and releases

## CI

CI (`.github/workflows/ci.yml`) runs on every pull request and on pushes to `main`. It:

- checks `gofmt`, `go vet` and that `go.mod` is tidy,
- runs the tests on Linux, macOS and Windows, plus `-race` on Linux,
- cross-compiles for linux, darwin and windows on amd64 and arm64.

## Dependency updates

Dependabot (`.github/dependabot.yml`) opens a PR every week for Go modules, with all minor and patch updates grouped into one, and for the GitHub Actions the workflows use.

> [!IMPORTANT]
> Dependabot does not update the Go version. Bump it by hand, in `go.mod` and `mise.toml` together.

## Releases

Pushing a tag that starts with `v` runs the release workflow (`.github/workflows/release.yml`). It runs the tests and then GoReleaser (`.goreleaser.yaml`), which creates a GitHub release with six binaries (linux, darwin and windows on amd64 and arm64) and their checksums. The release notes list the commits since the previous tag.

`warden version` shows the tag, which Go records in the binary.

To try the GoReleaser config locally, run `goreleaser release --snapshot --clean`. It writes to `dist/`, which git ignores.

## sbx compatibility

Warden relies on how `sbx` answers, including some names that `sbx` doesn't document. The sbx compatibility pipeline (`.github/workflows/sbx-compatibility.yml`) shows whether warden still works with a given sbx version.

### What it checks

It runs warden's commands against the real `sbx` on Linux (`TestSbxCompatibility` in `internal/kitsync`):

- `kit inspect` of a kit from every source: local, git and registry,
- the errors `sbx` gives for kits that don't load,
- two sandboxes taken through their whole life: one with only a workload, and one with a local, a registry and a git mixin.

It fails when a command fails, an error is not cleaned up to one line, or the sync check gets a sandbox wrong. All kits are pinned to exact content, so an update of a kit doesn't change the result.

It saves the raw `sbx` answers as an artifact, also when it fails. There is one directory per sync check, with the profile and the expected result in `scenario.json`.

### Running it

Start it by hand from the Actions tab, for one sbx version at a time. It doesn't run on its own, because it pulls from Docker Hub, which limits how often an account can pull.

> [!NOTE]
> It runs on Linux only, because GitHub's macOS and Windows runners can't start the microVMs `sbx` needs.

It needs the repository secrets `DOCKER_USERNAME` and `DOCKER_PAT` (a Docker access token with Read scope).

To run it on your own machine, see the comment on `TestSbxCompatibility`. You need a working `sbx` (KVM on Linux, signed in, git kits from `github.com/docker/` allowed) and an SSH agent, with or without keys.

### Supported sbx versions

The saved answers of every supported version are in `internal/kitsync/testdata`. `TestScenarios` runs the sync check on them in normal CI, without `sbx`.

- Run the pipeline for every new sbx version and add its answers there.
- Run it again when you change a command warden sends to `sbx`.
- Support only a short window of recent versions. Small differences between versions are fine in the code. But when a new sbx would need a real workaround for an old one, drop the old version instead of branching the code. Updating sbx is easy for users.
