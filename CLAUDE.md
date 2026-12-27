# warden

A Go TUI and CLI over Docker sandboxes (`sbx`). The README is a short overview. The user docs are in `docs/` (getting started, features, reference); everything for contributors is in `CONTRIBUTING.md` and `docs/` (architecture, the reasons behind it and code layout, CI and releases, design docs, roadmap). `docs/README.md` lists all of it.

## Keep the docs current

Every change updates the docs it makes wrong, in the same commit or PR. Before you finish, read the parts of `README.md`, `CONTRIBUTING.md` and `docs/` that touch what you changed and fix them, following [Keep the docs current](CONTRIBUTING.md#keep-the-docs-current). In particular:

- New or changed commands, flags, keys, messages or `sbx` calls: the feature page in `docs/features/`, the reference in `docs/reference/`, and `docs/getting-started.md` where it names them. There is no full key list in the docs; the key help on screen is the reference.
- A feature added or removed, or changed first steps: the README and `docs/getting-started.md`.
- A package or file that gains or loses a job: the layout table in `docs/architecture/overview.md`.
- Workflow changes: `docs/contribute/ci-and-releases.md`.
- A finished roadmap item: move it to "Done" in `docs/roadmap.md`.
- A changed design choice: update "Why it works this way" in `docs/architecture/overview.md`.
- A finished design: mark its design doc implemented and note what differs from the plan.

Fill in the Docs section of the PR template.

## Commits

Commit messages and PR titles follow Conventional Commits (`feat:`, `fix:`, `docs:`, `ci:`, `chore:`, ...).

## Checks

`gofmt -l .`, `go vet ./...`, `go mod tidy -diff` and `go test ./...` must pass; CI runs the tests on Linux, macOS and Windows.
