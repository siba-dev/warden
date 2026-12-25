# Design: sandboxes from profiles, kept in sync

Status: implemented (December 2026). The decisions behind it are in [0002](../decisions/0002-sandbox-sync-without-state.md); launching, which replaced the create key, is in [0003](../decisions/0003-warden-launches-sandboxes.md). The user-facing behaviour is described in the [README](../../README.md#sync-status-update-and-delete). It relies on undocumented `sbx` behaviour, first checked by hand on sbx v0.55.0 and v0.56.0 (below) and on v0.57.0 for a sandbox with only a workload kit. The sbx compatibility pipeline now checks it against each new sbx version (see [development.md](../development.md)), and the saved answers in `internal/kitsync/testdata` keep it checked in normal CI.

## Goal

Warden creates a sandbox for a project from a profile. When the profile or one of its kits changes, including changes made outside warden (a hand-edited `config.json`, edited files in a local kit, a new image behind a registry tag), warden shows the sandbox as out of date and can update it.

Warden keeps **no state file**. Everything it compares comes from `config.json` and from `sbx` itself. Each project has at most one profile, assigned in warden and stored in `config.json`, and at most one sandbox made from it.

## Flow

When a project is selected:

1. **Find** the sandboxes whose first workspace is the project: `sbx ls --json` (already polled) and `sbx.Group`.
2. **Profile**: the project's profile from `config.json`, and the sandbox name it gives (see [Finding the profile](#finding-the-profile)).
3. **Desired**: for that profile, ask `sbx` what each kit resolves to now (see [Comparing kits](#comparing-kits)).
4. **Applied**: read what each kit resolved to when the sandbox was created.
5. **Compare**, kit by kit, and show a badge in the Details pane: `✓ in sync`, `⟳ out of date`, `profile removed`. The update dialog lists which kits differ.
6. **Update** (`u`), after a confirm: `sbx rm`, then `sbx create` with the expected name, project and kits. Updating from `enter` or `warden run` recreates it with `sbx run` instead ([0003](../decisions/0003-warden-launches-sandboxes.md)).

`sbx` cannot change the kits of an existing sandbox: `sbx kit add` is deprecated and there is no `kit rm`. So an update is always a recreate, which loses everything outside the workspace. That is why warden always asks first, and says so in the dialog.

Creating is `sbx --no-input create --name NAME WORKLOAD PROJECT --kit MIXIN ...` for `u`, and `sbx run --name NAME WORKLOAD PROJECT --kit MIXIN ...` when launching, both run without a shell.

## Comparing kits

`sbx` already records an identity for every kit it assembles into a sandbox, and it can compute the same identity for a kit as it is now.

**Applied** (what the sandbox was built from), all from structured output:

1. `sbx inspect NAME --json` gives `image`, for example `sandbox-kit-assembled:137f2c08810d13b8`, and `kits`, where a registry kit is pinned by digest (`docker.io/sbx/claude@sha256:cf5c…`) and a local kit appears by its kit name (`example-kit`).
2. `sbx template ls --json` lists `sandbox-kit-assembled:137f2c08810d13b8-kit-0`, `-kit-1`, … with their digests, one per kit.
3. A local kit's `-kit-N` image has the same digest as an `sbx-kit-src:<name>-<hash>` image, for example `sbx-kit-src:example-kit-0425026fb446`. That tag is the kit's applied identity.

**Desired** (the kit now): `sbx kit inspect REF --json` reports `sandbox.image`. For the local kit above it is `sbx-kit-src:example-kit-0425026fb446`, the same tag.

So a local kit is in sync when the image built for its current source tag (`sbx-kit-src:<tag from kit inspect>` in `template ls`) has the same digest as the sandbox's `-kit-N` image. Compare digests, not tags: several source tags can share one built image when a changed file is not part of the build (adding a file the Dockerfile does not copy gave a new tag but the same image). Comparing digests means such a change does not ask for a pointless recreate. If the current tag has no built image yet, treat the kit as changed. A registry kit is in sync when its current digest equals the digest pinned in `inspect`'s `kits`.

`sbx inspect`'s `kits` lists a local kit by its absolute path on sbx v0.55.0 (Linux) and by its kit name on v0.56.0 (macOS). The saved answers of v0.55.2, v0.56.0 and v0.57.0 on Linux all list it by path, so this is most likely a difference between Linux and macOS, not between versions. It lists the registry workload pinned by digest but, on v0.55.0, a registry mixin unpinned (`sbx/gitlab`). The `-kit-N` images are **not** in `kits`' order: with `sbx/claude`, `sbx/gitlab` and a local kit listed in that order, the local kit was `-kit-1` and `sbx/gitlab` `-kit-2`. So warden takes which kits a sandbox has from `kits`, and whether each one's content changed from the digests: a kit is unchanged when what it builds to now is one of the sandbox's `-kit-N` digests (a registry kit's `-kit-N` image has the digest its reference resolves to).

Checked by hand with a minimal v3 mixin (a descriptor, a `FROM scratch` Dockerfile and one copied script) on sbx v0.55.0 (Linux) and v0.56.0 (macOS):

- The hash in the `sbx-kit-src` tag is a content hash: it stays the same for a copy at another path and after `touch`, and changes when a file is added or edited (including a file the kit only copies, not just the descriptor).
- `sbx kit inspect --offline` does **not** report `sandbox.image`. The check needs the sbx daemon, which `sbx ls` needs anyway. (Warden's kit check when adding a kit no longer uses `--offline` either: sbx v0.55.0 cannot load v3 source kits offline.)
- `sbx kit inspect` on a registry kit shows the digest its tag resolves to now (`sbx/claude` → `sha256:cf5c…`), the same form `sbx inspect` pins in `kits`.
- The trace from a sandbox to its kits works: `sandbox-kit-assembled:<id>-kit-1` has the digest of the kit's `sbx-kit-src` image. After editing the kit's script, `sbx kit inspect` reports a new tag and builds its image right away (`sha256:923e…`), which differs from the sandbox's `-kit-1` (`sha256:2d66…`): the out-of-date case is detected.

sbx does not assemble a sandbox that has only its workload kit: `sbx inspect`'s `image` is still `sandbox-kit-assembled:<id>`, but that image has the workload's digest (`inspect` also reports it as `image_digest`) and there are no `<id>-kit-N` images. Warden then takes the assembled image as the one kit's image. With any mixin, sbx still builds `-kit-N` images. This was first seen on v0.57.0, but the saved answers show that v0.55.2 and v0.56.0 do the same on Linux.

Caveat: `sbx-kit-src`, `sandbox-kit-assembled` and the `-kit-N` suffix are internal `sbx` names, not a documented interface. Warden should treat a chain it cannot follow as "unknown", never as "out of date".

## Finding the profile

`sbx` has no labels, and `sbx inspect` does not show environment variables, so a profile name cannot be stored on the sandbox. Instead the user gives each project **one profile** in warden (`s`), stored in `config.json` (format version 2: `{"path": ..., "profile": ...}` per project). The sandbox is found by path (its first workspace is the project) and its expected name is `<profile>-<project folder>`, slugified, at most 63 characters (`kitsync.SandboxName`).

- **Name matches**: compare its kits with the profile (step 2's `kitsync.Check`).
- **Name does not match**: the sandbox is not warden's for the current profile and is left alone, so one project can keep a sandbox per profile. When the user switches profiles with `s` and the old profile's sandbox exists, warden asks whether to remove it (default: keep). A sandbox left behind by a renamed folder stays until the user removes it.
- **Two projects would get the same name** (same folder name, same profile): warden shows the clash on both and refuses to create until the user renames a folder or picks another profile. It does not invent a suffix.
- **Profile removed**: the assignment stays, and the project shows `profile removed`.

Rejected: inferring the profile from the sandbox name alone (a renamed or hand-made sandbox is mistaken for warden's) and matching kits against profiles (fails exactly when the profile changed).

## Cross-platform

- `sbx` is always called with an argument list, never through a shell, so Windows paths with spaces and drive letters pass unchanged.
- Kit paths are already stored as absolute, cleaned paths; project paths are compared with the existing `norm`.
- All parsing is of `sbx` JSON. Tests use the `Fake` client with canned `inspect`, `template ls` and `kit inspect` output (from `testdata/`), so CI needs no `sbx` on Linux, macOS or Windows.

## Implementation plan

As planned; what shipped differs where noted at the end of this section. One PR per step; each keeps CI green on Linux, macOS and Windows and updates the README.

1. **sbx client** (`internal/sbx`). New `Client` methods, each running `sbx --no-input … --json` without a shell:
    - `Inspect(ctx, name)`: `image`, `kits`, workspace.
    - `Templates(ctx)`: repository, tag, digest of every image in `template ls`.
    - `KitImage(ctx, ref)`: `sandbox.image` (and, for a registry kit, its digest) from `kit inspect` (online).
    - Pure functions: `AppliedKits(inspect, templates)` returns per `-kit-N` its digest and source tags; `CurrentDigest(kitImage, templates)` returns the built digest of a kit now.
    - `Fake` gains the same methods; testdata are real outputs of `sbx inspect`, `template ls` and `kit inspect`.
2. **Sync status** (new `internal/kitsync`, pure; not `internal/sync`, which would shadow the standard library package). Input: a profile, the catalog, the applied kits and the current digests. Output: `InSync`, `OutOfDate` (with a list: kit changed, kit added, kit removed, workload changed), `ProfileRemoved` or `Unknown` (a chain it cannot follow). Kits are matched to the profile by `kits` (a path on v0.55, a kit name on v0.56, for which `kit inspect` of the catalog kit gives the name; a registry reference); content is compared by digest against the set of `-kit-N` images, never by position. Table-driven tests only.
3. **Create** (`c` on a project). Assign the project's profile with `s` (stored in `config.json`, version 2), name the sandbox `<profile>-<project folder>`, refuse on a name clash between projects, run `sbx create` in a `tea.Cmd` with progress in the status line, no timeout, cancellable with `esc`. A kit that fails `kit inspect` stops it before anything is created.
4. **Badges** in the Details pane: the status of the project's sandbox (a sandbox under another name than the expected one counts as out of date). The status is computed when a project is selected and on `r`, not on every 5 s poll, because `kit inspect` can build an image; results are cached per sandbox `image` and profile.
5. **Update and delete.** `u` shows the list from step 2 and warns that anything outside the workspace is lost; confirming checks every kit with `kit inspect` first, then runs `sbx rm --force` (which stops a running sandbox) and `sbx create` with the expected name. `x` removes the sandbox after a confirm (`d` already removes the project).

Steps 3 to 5 shipped together in one PR. What shipped differs from the plan:

- The status is checked on select, on `r`, after a job and after running the sandbox, and the last result stays on screen while a new check runs. There is no cache: the check is not on the 5-second poll, so it runs rarely enough without one.
- A sandbox under another name than the expected one is not shown as out of date: it is listed in the Details pane and left alone (see [Finding the profile](#finding-the-profile)).
- The sync check also reports mixins in another order (`reordered`).
- `kitsync.Gather` asks `sbx` for what `kitsync.Check` needs; `Check` stays pure.
- The create key `c` was replaced by launching with `enter` and `warden run`, which create the sandbox with `sbx run` ([0003](../decisions/0003-warden-launches-sandboxes.md)).

## Open questions

Answered (December 2026):

1. Naming: `<profile>-<project folder>`. On a clash between projects warden asks the user to fix it; no suffix.
2. One sandbox per project, from the project's one profile (may change later).
3. Updating a running sandbox: stop it automatically once confirmed.
4. Deleting a profile that projects use: allowed; they show `profile removed`.
5. A registry kit's digest is in `sbx kit inspect`'s `sandbox.image`, pinned by digest (`docker.io/sbx/claude@sha256:cf5c…`), the same form `sbx inspect` pins in `kits`; the registry kit's `-kit-N` image has that digest too.
