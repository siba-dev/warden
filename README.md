# warden

A convenience layer over Docker sandboxes (`sbx`): a terminal UI and a short command that launch an agent for a project from a saved profile, without spelling out its kits each time.

- Runs on Windows, Linux and macOS.
- One self-contained binary per OS, no runtime to install.

> **Status:** early. Warden manages a list of project directories and shows which `sbx` sandboxes use each one. You keep a catalog of kits, define profiles (a workload kit, the agent, plus mixins), give each project a profile and create its sandbox from it. Warden launches it (creating it first when needed) and hands your terminal to the agent, from the TUI or with `warden run`. It shows whether that sandbox still matches its profile, and updates (recreates) or deletes it.

## Download

Download the binary for your system from the [releases page](https://github.com/siba-dev/warden/releases). `darwin` in a file name means macOS. `checksums.txt` lists the SHA-256 checksum of each binary.

On Linux and macOS, make the file executable first:

```
chmod +x warden_0.1.0_linux_amd64
```

The binaries are not signed, so macOS and Windows may warn when you open a downloaded one.

## Usage

```
warden                                           open the TUI
warden run [DIR|PROJECT] [-p PROFILE] [-- ARGS]  launch a sandbox and attach to its agent
warden reset [-y]                                delete warden's config (saved projects, kits and profiles); -y (--yes) skips the prompt
warden help                                      show help (also -h and --help, and after reset)
warden version                                   show the version (also --version)
```

### Screens and keys

| Screen | Keys |
|---|---|
| Project list | `↑/↓` move · `a` add · `d` remove the project (asks first) · `s` choose the project's profile · `enter` run its sandbox (creates it first if needed) · `u` update its sandbox when it is out of date (asks first; shown only then) · `x` delete its sandbox (asks first) · `esc` stop an update or delete · `l` show the sbx log of the running or last update or delete · `r` refresh sandboxes and their status (not shown in the key help, since the list refreshes every 5 seconds) · `p` profiles · `k` kits · `q` quit |
| Update before running | `←/→` (or `tab`) choose · `enter` confirm the focused choice (starts on run as it is) · `y` update and run · `n` run as it is · `esc` cancel |
| Update and delete dialogs | `←/→` (or `tab`) choose · `enter` confirm the focused choice (starts on cancel) · `y` yes · `n` or `esc` cancel |
| sbx log | `↑/↓` (or `k/j`) scroll · `pgup/pgdown` (or `b`, `space`/`f`) page · `g`/`home` start · `G`/`end` end · `esc` or `l` back |
| Profile chooser | `↑/↓` move · `enter` choose (`none` clears it) · `esc` cancel |
| First run (no projects) | `enter` add your first project · `p` profiles · `k` kits · `q` quit |
| Kits | `↑/↓` move · `a` add · `e` edit name and description · `f` fetch name and description from the kit, into the edit form · `d` remove (asks first) · `p` profiles · `esc` back |
| Profiles | `↑/↓` move · `a` add · `e` edit · `d` remove (asks first) · `k` kits · `esc` back |
| Kit and profile forms | `tab`/`shift+tab` (or `↑/↓`) next/previous field · `←/→` choose the kit type or the profile's workload · `space` tick a mixin · `enter` save · `esc` cancel |
| Directory chooser | `↑/↓` (or `k/j`) move · `→`/`enter` (or `l`) open · `←`/`backspace` (or `h`) up · `space` (or `s`) choose this directory · `.` toggle hidden · `esc` cancel |
| Remove dialogs (projects, kits, profiles) | `←/→` (or `tab`) choose · `enter` confirm the focused choice (starts on keep) · `y` remove · `n` or `esc` keep |
| Anywhere | `q` quits (except while typing in a form) · `ctrl+c` twice within 2 seconds to exit (the first press shows a hint) |

The key help puts the keys that switch screens (`p` profiles, `k` kits) on the right, and `q` quit last, on every screen and dialog. `q` quits from anywhere except a text field in the kit and profile forms; there the key help offers `ctrl+c` (twice) instead.

The directory chooser is built in rather than native, so it looks and behaves the same on every OS. It shows directories only and starts in your home directory.

### Sandboxes

The Details pane lists the `sbx` sandboxes whose workspace is the selected project directory: status (● running, ○ stopped, ◐ other), name and agent. The sandbox of the project's profile is not repeated there: it is shown with its status in the profile section above. Warden runs `sbx --no-input ls --json` on start, every 5 seconds, after adding a project and on `r`.

- A sandbox is listed only under the project that is its **first** workspace (its primary one). If the project is only a later workspace of a sandbox, or a parent or sub-directory of its first workspace, the sandbox is not listed. Running sandboxes come first, then by name.
- Paths are compared after resolving symlinks, so `/home/me/x` and `/var/home/me/x` match on systems where `/home` is a symlink (Fedora Atomic and similar).
- Cloud (detached) sandboxes have no workspace and never match. Only local sandboxes are listed.
- If `sbx` is missing or you are not signed in, the pane says so (for example `not signed in to Docker · try: sbx login`) and warden keeps working. Run `sbx login` once.

### Running a sandbox

`enter` on a project, or `warden run` on the command line, launches the project's sandbox and hands your terminal to its agent. Warden comes back (or `warden run` exits, with the agent's exit status) when the agent exits.

- If the sandbox `<profile>-<folder>` exists, warden attaches to it: `sbx run --name NAME`. A stopped sandbox is started.
- If not, warden checks every kit of the profile with `sbx kit inspect` and then lets `sbx run --name NAME WORKLOAD PROJECT --kit MIXIN ...` create it and attach. The first run can take minutes while sbx pulls and builds; its progress is shown in the terminal.
- Before attaching to an existing sandbox, warden checks whether it still matches its profile (as in [Sync status](#sync-status-update-and-delete)). When it is out of date, warden lists what changed and asks whether to update it first: `Update and run` recreates it (`sbx rm --force`, then `sbx run` creates it again, after checking every kit; everything outside the workspace is lost) and attaches; `Run as it is` attaches to it unchanged. In the TUI the question is a dialog when the status is already known (it starts on `Run as it is`; `y` updates, `n` runs as it is, `esc` cancels), and otherwise it is asked on the terminal after `enter`. `warden run` asks on the terminal (`[y/N]`); without a terminal it does not ask and attaches as it is. A sandbox whose status is unknown is attached as it is.

`warden run` picks the directory and profile like this:

```
warden run                      the current directory, with its project's profile
warden run ~/code/app           a directory, with its project's profile
warden run app                  the project whose folder is named app (when ./app is not a directory and only one project has that folder name)
warden run ~/scratch -p Dev     any directory, with profile Dev (required when it is not a project)
warden run app -p Other         a project with another profile: runs sandbox other-app, the assignment stays
warden run . -- --continue      everything after -- goes to the agent
```

`-p` and `--profile` take the profile's name, ignoring case (also as `-p=NAME` or `--profile=NAME`); flags may come before or after the directory. When several projects have the folder name you give, warden asks for the path instead. A directory that is not a project is not added as one. Warden refuses, before calling `sbx run`, when the profile is missing or uses kits that are not in the catalog, when another project's sandbox would get the same name, and when a sandbox of that name exists for another directory.

### Profiles and sandbox names

Each project can have one profile: press `s` and pick it (or `none`). The Details pane shows it, and the name its sandbox gets: `<profile>-<project folder>`, lower case, with anything other than letters and digits turned into `-`, at most 63 characters. For example, profile `Web dev` on `~/code/warden` gives `web-dev-warden`. Press `enter` to create it and run it (see [Running a sandbox](#running-a-sandbox)); there is no separate create key.

Warden refuses to run it when:

- the project has no profile, or its profile was removed (the Details pane shows `◐ removed`),
- the profile uses a kit that is not in the catalog,
- **two projects would get the same sandbox name** (same folder name, same profile): both show the clash; rename a folder or pick another profile.

### Sync status, update and delete

When you select a project, on `r` and after an update or delete and after running it, warden checks whether the project's sandbox still matches its profile. It does not check on the 5-second poll, because checking runs `sbx kit inspect` on every kit, which may build a local kit. So after you edit a kit or the profile, press `r`. The Details pane shows:

- `✓ in sync`: every kit builds to the image the sandbox was built from.
- `⟳ out of date · press u`, with what changed: a kit's content (a local kit's built image, or the digest a registry tag points to), a mixin added or removed, the mixins' order, or the workload.
- `? status unknown`, with the reason: a kit that sbx cannot inspect, or sbx output warden cannot follow. Warden never calls a sandbox out of date when it cannot tell.

`u` asks first, lists the changes and warns that everything outside the workspace is lost: `sbx` cannot change a sandbox's kits, so an update removes the sandbox and creates it again from the profile. Warden checks every kit before it removes anything, then runs `sbx rm --force` (which stops a running sandbox) and `sbx create`.

`x` deletes the project's sandbox (`sbx rm --force`), after a confirm. The project and its files stay. Both act only on the sandbox named `<profile>-<folder>`. Other sandboxes of the project, made by hand or from another profile, are listed but never touched.

An update or delete runs in the background. Press `l` to watch what `sbx` prints meanwhile: each command (`$ sbx rm --force ...`, `$ sbx create ...`, and `$ sbx kit inspect ...` for the kit checks, which may build a local kit) and its output, live and full screen. It follows the end until you scroll back. The log of the last job stays until the next one starts, so after a failure `l` shows sbx's whole error, not only the one-line summary. When `enter` or `warden run` updates a sandbox, the same output goes to the terminal before `sbx run` takes over.

When you switch a project's profile with `s` and the old profile's sandbox exists, warden asks whether to remove it. Keep it if you use several profiles on one project: switching back finds it again.

### Kits

In `sbx`, a sandbox is made of kits: exactly one **workload** kit, which is the agent, and any number of **mixins**, which add tools, settings or network access. The built-in agents (`claude`, `codex`, ...) are workload kits too. Warden keeps a catalog of the kits you use, and profiles pick from it. Kit sets (a ready-made workload plus mixins) are not supported.

A kit has four values:

- **Kit** (the `id`): the reference warden will hand to `sbx`. One of:
  - a local directory or ZIP file. A ZIP (as `sbx kit pack` makes it) can only hold a v2 kit, and sbx v0.57.0 deprecates v2 kits. Warden stores it as an absolute path, so `./x`, `../x` and `~/x` are resolved when you add it. As in `sbx`, a relative path must start with `./` or `../`.
  - a git URL: `git+https://github.com/org/repo.git#ref=v1.0&dir=mixins/foo` or `git+ssh://...`
  - a registry (OCI) reference: `ghcr.io/org/kit:1`, `org/kit:latest`. A bare name such as `python` is a registry reference too. Add a built-in agent by its registry reference, for example `sbx/claude`.
  
  The id is the kit's key: it cannot be changed. To point at another kit, add a new one.
- **Type**: `workload` or `mixin`, chosen with `←/→` when you add the kit (stored as `kind`). It cannot be changed either.
- **Name** (required) and **Description**, which you can edit.

When you add a kit, warden fetches these from the kit itself as soon as you leave the Kit field (`sbx --no-input kit inspect --format json`): the name (its `displayName`, else `name`), the `description` and the type. It fills only fields that are still empty, and leaves the type alone once you have chosen one; you can change everything before saving. On the kit list, `f` opens the edit form with name and description fetched from the kit, replacing what is there; press `enter` to save or `esc` to keep the old values. The type is not changed then (if the kit reports another type, the form says so; add it again to change it). Fetching needs the sbx daemon, like the check below, and can take a few seconds for a git, registry or v3 kit.

When you add a kit, and each time you open the kit screen, warden checks it:

- **✓ verified**: `sbx --no-input kit inspect --format json` loads the kit, and its `kind` matches the chosen type. A `spec.yaml` calls a workload `kind: sandbox` (schema v2, where `kind: agent` is accepted too) or `kind: workload` (v3). This works for local, git and registry kits and needs the sbx daemon to be running. sbx fetches a git or registry kit (a private one needs `sbx login`) and builds a v3 source kit first, so a check can take a few seconds.
- **◐ not verified**: `sbx` is not installed, or it loaded the kit without reporting its type. The type is taken as you chose it.
- **✕ and the reason**: the path does not exist, the kit does not load (including a registry reference or tag that does not exist, or the sbx daemon not running), or its kind is not the chosen type (for example a workload added as a mixin). A kit that fails when you add it is not saved.

A kit that a profile uses cannot be removed; warden names the profiles to change first.

### Profiles

A profile is one workload kit plus any number of mixins from the catalog, saved under a name. Profiles are global, not tied to a project. A profile has a **name** (its key, unique ignoring case, cannot be changed), a **description**, a **workload** (required; chosen with `←/→` from the catalog's workload kits) and **mixins** (ticked with `space`; they keep the catalog's order). Until the catalog has a workload kit, the profile screen asks you to add one first.

If a profile names a kit that is not in the catalog (only possible by editing `config.json` by hand), warden shows a warning instead of failing. When you save the profile, the workload you picked replaces a missing one and missing mixins are dropped.

### Settings file

All settings live in one JSON file, `config.json`, inside a `warden` folder in your OS config directory:

| OS | Path |
|---|---|
| Linux | `~/.config/warden/config.json` (or `$XDG_CONFIG_HOME/warden/`) |
| macOS | `~/Library/Application Support/warden/config.json` |
| Windows | `%AppData%\warden\config.json` |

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

- `version` is the format version. A warden that is older than the file refuses to start and says to update, rather than dropping settings it doesn't know.
- `kits` and `profiles` were added to version 1 before warden's first release. A file without them loads with both empty.
- Version 2 stores each project as an object with its `profile` (left out when it has none). A version 1 file, where `projects` is a list of paths, loads as projects without a profile and is written as version 2 on the next save. A profile that is removed stays assigned, so the project shows it as removed.
- Writes go through a temp file and a rename, so a crash can't leave a half-written file.
- A `projects.json` from earlier builds (a bare list of paths) is migrated to `config.json` on first launch and then removed.
- `warden reset` deletes the whole `warden` folder, so the next launch shows the first-run screen. It never touches the project directories or the kits themselves. Saved paths are not checked for existence.

## Development

Requires Go 1.27 (pinned in `mise.toml`): `go run .` runs the TUI, `go test ./...` the tests. Everything else for contributors (build, CI, code layout, design rules, decisions, plans and the roadmap) is in [docs/](docs/README.md).

## License

MIT, see [LICENSE](LICENSE).
