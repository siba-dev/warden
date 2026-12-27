# Settings file

Warden keeps all its settings in one file, `config.json`, in a `warden` folder in your system's settings folder:

| System | Path |
|---|---|
| Linux | `~/.config/warden/config.json` (or `$XDG_CONFIG_HOME/warden/`) |
| macOS | `~/Library/Application Support/warden/config.json` |
| Windows | `%AppData%\warden\config.json` |

> [!TIP]
> Everything in it can be changed in the app, so you don't need to edit it. If you do edit it by hand and a profile names a kit that isn't in the catalog, warden shows a warning instead of failing.

## Example

```json
{
  "version": 2,
  "projects": [
    {"path": "/home/siba/IdeaProjects/siba-dev/warden", "profile": "Web dev"},
    {"path": "/home/siba/notes"}
  ],
  "kits": [
    {"id": "sbx/claude", "kind": "workload", "name": "Claude", "description": ""},
    {"id": "/home/siba/kits/python", "kind": "mixin", "name": "Python tools", "description": "uv, ruff and pytest"},
    {"id": "ghcr.io/org/kit:1", "kind": "mixin", "name": "Org defaults", "description": ""}
  ],
  "profiles": [
    {"name": "Web dev", "description": "Claude with Python tools", "workload": "sbx/claude", "mixins": ["/home/siba/kits/python"]}
  ]
}
```

- `projects` lists your project folders, each with its `profile`. A project without a profile has no `profile` field. A removed profile stays assigned, so the project shows it as removed.
- `kits` is the [kit catalog](../features/kits.md). `id` is the Kit value and `kind` is the type.
- `profiles` are your [profiles](../features/profiles.md). `workload` and `mixins` refer to kits by their `id`.

Saved paths are not checked for existence.

## Safe writes

Warden writes the file through a temporary file and a rename, so a crash can't leave a half-written file.

## Versions

`version` is the format of the file.

> [!IMPORTANT]
> A warden that is older than the file refuses to start and asks you to update it, rather than dropping settings it doesn't know.

Older files are upgraded for you:

- A version 1 file, where `projects` is a list of paths, loads as projects without a profile. It is saved as version 2 the next time warden writes it.
- `kits` and `profiles` were added to version 1 before warden's first release. A file without them loads with both empty.
- A `projects.json` from earlier builds (a plain list of paths) is moved into `config.json` on the first launch and then removed.

## Starting over

[`warden reset`](commands.md#warden-reset) deletes the whole `warden` folder, so the next launch shows the welcome screen.
