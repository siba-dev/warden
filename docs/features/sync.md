# Keeping sandboxes up to date

A sandbox is built once from its profile's kits. When you later change the profile, or one of its kits changes, the sandbox doesn't change with it. Warden notices this and offers to rebuild the sandbox.

This works for changes made outside warden too: a hand-edited settings file, edited files in a local kit, or a new image behind a registry tag.

## The sync status

When you select a project, the Details pane shows whether its sandbox still matches its profile:

- `✓ in sync`: every kit is still the same as when the sandbox was built.
- `⟳ out of date · press u`, with what changed: a kit's content, a mixin added or removed, the mixins' order, or the workload.
- `? status unknown`, with the reason: a kit that `sbx` can't inspect, or `sbx` output that warden can't follow. Warden never calls a sandbox out of date when it can't tell. The [log file](../reference/settings.md#log-file) has the reason and what `sbx` answered.

Warden checks when you select a project, when you press `r`, after an update or delete, and after you ran the sandbox. It doesn't check on the 5-second refresh, because a check can build a local kit, which is slow.

> [!TIP]
> After you edit a kit or a profile, press `r` to check again.

## Updating a sandbox

Press `u` on a project whose sandbox is out of date. The key only shows up then. Warden lists the changes and asks first.

`sbx` can't change the kits of an existing sandbox, so an update removes the sandbox and creates it again from the profile. Warden checks every kit before it removes anything, and it stops a running sandbox first.

> [!CAUTION]
> An update loses everything in the sandbox outside the workspace folder.

You can also update a sandbox when you run it: see [Running a sandbox](running.md#what-happens-when-you-run).

## Deleting a sandbox

Press `x` to delete the project's sandbox. Warden asks first. The project and its files stay.

> [!NOTE]
> Updating and deleting only ever touch the sandbox of the project's profile, `<profile>-<folder>`. Other sandboxes of the project, made by hand or from another profile, are never touched.

## Watching what sbx does

An update or delete runs in the background, and you can keep using warden. Press `esc` to stop it.

Press `l` to watch what `sbx` prints, live and full screen. You see each command warden runs and its output. The log follows the end until you scroll back. The log of the last job stays until the next one starts, so after a failure `l` shows the whole error from `sbx`, not just the one-line summary.

## Details

<details>
<summary>What warden runs on <code>sbx</code>, and how it compares</summary>

An update runs `sbx kit inspect` on every kit (which may build a local kit), then `sbx rm --force` and `sbx create`. A delete runs `sbx rm --force`.

To compare, warden doesn't keep any state of its own. It asks `sbx` what each kit was when the sandbox was built (`sbx inspect` and `sbx template ls`) and what it is now (`sbx kit inspect`), and compares the built images by digest. For a local kit that is its built image; for a registry kit it is the digest its tag points to. The full story is in [How the sync check works](../architecture/overview.md#how-the-sync-check-works).

</details>
