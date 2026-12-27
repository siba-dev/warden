# warden docs

## Using warden

- [Getting started](getting-started.md): install warden and start your first sandbox.

### Features

- [Projects](features/projects.md): your project folders and the sandboxes that belong to them.
- [Kits](features/kits.md): the catalog of `sbx` kits you use.
- [Profiles](features/profiles.md): an agent plus extra kits, saved under a name.
- [Running a sandbox](features/running.md): `enter` in the app, and `warden run`.
- [Keeping sandboxes up to date](features/sync.md): the sync status, updating and deleting.

### Reference

- [Commands](reference/commands.md)
- [Keys](reference/keys.md)
- [Settings file](reference/settings.md)

## Working on warden

- [Contributing](../CONTRIBUTING.md): build, test, commits, and keeping the docs current.
- [Architecture](architecture/overview.md): how warden talks to `sbx`, the code layout and the UI design rules.
- [CI and releases](contribute/ci-and-releases.md): the workflows, the release and the sbx compatibility pipeline.
- [Roadmap](roadmap.md)

### Decision records

- [0001: Go and Bubble Tea](decisions/0001-go-and-bubble-tea.md)
- [0002: Sandbox sync without a state file](decisions/0002-sandbox-sync-without-state.md)
- [0003: Warden launches sandboxes](decisions/0003-warden-launches-sandboxes.md)

### Design docs

- [Sandboxes from profiles, kept in sync](design/sandbox-sync.md) (implemented)
