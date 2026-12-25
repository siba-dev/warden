# Developer docs

The top-level [README](../README.md) is for people who use warden. Everything for people who work on it lives here.

| Where | What | Changes |
|---|---|---|
| [development.md](development.md) | Build, tests, CI, code layout, design rules | Kept current |
| [decisions/](decisions/) | Decision records (ADRs): one short file per decision | Written once; a later decision replaces an earlier one |
| [design/](design/) | Design docs for features that take more than one PR | Kept current until the feature is built, then marked implemented with what differs from the plan |
| [roadmap.md](roadmap.md) | What comes next | Kept current |

## Decision records

`decisions/NNNN-short-title.md`, numbered in order, with the sections **Status**, **Context**, **Decision** and **Consequences**. Status is `proposed`, `accepted` or `superseded by NNNN`. A record is not rewritten once accepted: to change a decision, add a new record and mark the old one superseded.

- [0001: Go and Bubble Tea](decisions/0001-go-and-bubble-tea.md)
- [0002: Sandbox sync without a state file](decisions/0002-sandbox-sync-without-state.md)
- [0003: Warden launches sandboxes](decisions/0003-warden-launches-sandboxes.md)

## Design docs

- [Sandboxes from profiles, kept in sync](design/sandbox-sync.md) (implemented)

## Rules of thumb

- A user reads the top-level README; a contributor reads `docs/`.
- A decision someone might later ask "why?" about gets a decision record.
- A feature that takes more than one PR gets a design doc, linked from the roadmap.

## Keeping the docs current

Every PR updates the docs it makes wrong, in the same PR. Before opening one, check:

- **README**: commands, flags, keys (the key table and the key help on screen agree), what warden shows and what it runs on `sbx`, the settings file.
- **development.md**: the layout table when a package or file changes its job, CI, the release workflow and the sbx compatibility pipeline when a workflow changes, the Go version.
- **Design docs**: the plan while the feature is built; once it is, mark it implemented and note what differs.
- **roadmap.md**: remove what the PR finishes and add it to "Done".
- **Decision records**: a new one when the PR changes a recorded decision; never rewrite an accepted one.
- **testdata READMEs**: when the files or how they are recorded change.

The PR template asks for this, and [CLAUDE.md](../CLAUDE.md) asks the same of Claude.
