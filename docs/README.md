# Developer docs

The top-level [README](../README.md) is for people who use warden. Everything for people who work on it lives here.

| Where | What | Changes |
|---|---|---|
| [development.md](development.md) | Build, tests, CI, code layout, design rules | Kept current |
| [decisions/](decisions/) | Decision records (ADRs): one short file per decision | Written once; a later decision replaces an earlier one |
| [design/](design/) | Design docs for features that take more than one PR | Kept current until the feature is built |
| [roadmap.md](roadmap.md) | What comes next | Kept current |

## Decision records

`decisions/NNNN-short-title.md`, numbered in order, with the sections **Status**, **Context**, **Decision** and **Consequences**. Status is `proposed`, `accepted` or `superseded by NNNN`. A record is not rewritten once accepted: to change a decision, add a new record and mark the old one superseded.

- [0001: Go and Bubble Tea](decisions/0001-go-and-bubble-tea.md)
- [0002: Sandbox sync without a state file](decisions/0002-sandbox-sync-without-state.md)
- [0003: Warden launches sandboxes](decisions/0003-warden-launches-sandboxes.md)
- [0004: Warden talks to sbx only through its command line](decisions/0004-sbx-cli-only.md)

## Design docs

- [Sandboxes from profiles, kept in sync](design/sandbox-sync.md) (proposal)

## Rules of thumb

- A user reads the top-level README; a contributor reads `docs/`.
- A decision someone might later ask "why?" about gets a decision record.
- A feature that takes more than one PR gets a design doc, linked from the roadmap.
