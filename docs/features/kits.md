# Kits

In `sbx`, a sandbox is built from kits. Every sandbox has exactly one **workload** kit, which is the agent, and any number of **mixins**, which add tools, settings or network access. The built-in agents, such as `claude` and `codex`, are workload kits too.

Warden keeps a catalog of the kits you use, and your [profiles](profiles.md) pick from it. Press `k` to open it. Kit sets (a ready-made workload with mixins) are not supported.

## Adding a kit

Press `a` and fill in the form:

- **Kit**: where the kit comes from. This is what warden hands to `sbx`. It can be:
  - a local folder or ZIP file, such as `./my-kit` or `~/kits/python`. As in `sbx`, a relative path must start with `./` or `../`. Warden saves it as an absolute path, so it keeps working from any folder. A ZIP (as `sbx kit pack` makes it) can only hold a v2 kit, and sbx v0.57.0 deprecates v2 kits.
  - a git URL, such as `git+https://github.com/org/repo.git#ref=v1.0&dir=mixins/foo` or `git+ssh://...`.
  - a registry reference, such as `ghcr.io/org/kit:1` or `org/kit:latest`. A bare name such as `python` is a registry reference too. Add a built-in agent by its registry reference, for example `sbx/claude`.
- **Type**: `workload` or `mixin`. Choose it with `←/→`.
- **Name** (required) and **Description**: how the kit shows up in warden.

You rarely need to type the name, description or type yourself. As soon as you leave the Kit field, warden asks `sbx` about the kit and fills in whatever is still empty. It leaves the type alone once you have chosen one, and you can change everything before you save. For a git, registry or v3 kit this can take a few seconds, and it needs the sbx daemon to be running.

> [!IMPORTANT]
> The Kit and Type values can't be changed later, because they are what identifies the kit. To point at another kit, add a new one.

## Editing a kit

Press `e` to edit a kit's name and description. Press `f` to fetch them from the kit again: warden opens the edit form with the fetched values filled in. Press `enter` to keep them, or `esc` to keep the old ones. The type is not changed this way. If the kit now reports another type, the form says so, and you have to add the kit again to change it.

## Is the kit OK?

Warden checks each kit when you add it and every time you open the kit screen:

- **✓ verified**: `sbx` loaded the kit and its type matches the one you chose.
- **◐ not verified**: `sbx` isn't installed, or it loaded the kit but didn't say what type it is. Warden takes the type you chose.
- **✕** with the reason: the path doesn't exist, the kit doesn't load, or its type is not the one you chose (for example a workload added as a mixin). A kit doesn't load when, for example, a registry reference or tag doesn't exist or the sbx daemon isn't running.

A kit that fails when you add it is not saved.

`sbx` fetches a git or registry kit, and builds a v3 source kit, before it can check it. That is why a check can take a few seconds.

> [!TIP]
> A private git or registry kit needs `sbx login`.

## Removing a kit

Press `d` to remove a kit. Warden asks first. A kit that a profile still uses can't be removed: warden names the profiles you need to change first.

## Details

<details>
<summary>What warden asks <code>sbx</code></summary>

To check a kit, warden runs `sbx --no-input kit inspect --format json`. It reads the name from the kit's `displayName` (or `name`), the `description` and the `kind`. In a kit's `spec.yaml`, a workload is `kind: workload` (v3) or `kind: sandbox` (v2, where `kind: agent` is accepted too).

</details>
