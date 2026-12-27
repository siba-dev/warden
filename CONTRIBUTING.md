# Contributing to warden

Thanks for helping out. This page covers what you need to build warden, test a change and send it in.

## Build and run

You need Go 1.27 (the version is pinned in `mise.toml`).

```
go run .                                             # run the app (needs a real terminal)
go test ./...                                        # run the tests
GOOS=windows GOARCH=amd64 go build -o warden.exe .   # cross-compile (also darwin/arm64, linux/amd64, ...)
```

The tests don't need `sbx`: they use a fake client with saved `sbx` output. To try warden itself against real sandboxes, you need a working `sbx` (see [Getting started](docs/getting-started.md#before-you-start)).

## Before you send a change

These checks must pass, and CI runs them on every pull request:

```
gofmt -l .
go vet ./...
go mod tidy -diff
go test ./...
```

CI runs the tests on Linux, macOS and Windows, so keep paths and terminal behaviour portable. See [CI and releases](docs/contribute/ci-and-releases.md) for what else runs.

## Commits and pull requests

Commit messages and PR titles follow [Conventional Commits](https://www.conventionalcommits.org/): `feat:`, `fix:`, `docs:`, `ci:`, `chore:` and so on.

The PR template asks you to confirm that the docs match your change.

## Keep the docs current

Every change updates the docs it makes wrong, in the same PR. Before you open one, check:

- **User docs** ([docs/getting-started.md](docs/getting-started.md), [docs/features/](docs/features/), [docs/reference/](docs/reference/)): commands, flags, keys, what warden shows and what it runs on `sbx`, and the settings file. The [key reference](docs/reference/keys.md) must match the key help on screen.
- **The README**: when a feature is added or removed, or the getting-started steps change.
- **[Architecture](docs/architecture/overview.md)**: the code layout table when a package or file gains or loses a job, and the design rules.
- **[CI and releases](docs/contribute/ci-and-releases.md)**: when a workflow, the release or the sbx compatibility pipeline changes, or the Go version.
- **Design docs** ([docs/design/](docs/design/)): the plan while the feature is built. Once it is, mark it implemented and note what differs from the plan.
- **[Roadmap](docs/roadmap.md)**: remove what the PR finishes and add it to "Done".
- **Decision records** ([docs/decisions/](docs/decisions/)): a new one when the PR changes a recorded decision. Never rewrite an accepted one.
- **testdata READMEs**: when the files or how they are recorded change.

[CLAUDE.md](CLAUDE.md) asks the same of Claude.

### Decision records and design docs

A decision someone might later ask "why?" about gets a decision record: `docs/decisions/NNNN-short-title.md`, numbered in order, with the sections **Status**, **Context**, **Decision** and **Consequences**. Status is `proposed`, `accepted` or `superseded by NNNN`. A record is not rewritten once accepted: to change a decision, add a new record and mark the old one superseded.

A feature that takes more than one PR gets a design doc in `docs/design/`, linked from the roadmap. It is kept current until the feature is built, then marked implemented, with what differs from the plan.

## Where to go next

- [Architecture](docs/architecture/overview.md): how the code is laid out and the rules for the UI.
- [CI and releases](docs/contribute/ci-and-releases.md): the workflows, the release and the sbx compatibility pipeline.
- [All docs](docs/README.md)
