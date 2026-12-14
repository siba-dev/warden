# Design: sandboxes from profiles, kept in sync

Status: proposal. The decisions behind it are in [0002](../decisions/0002-sandbox-sync-without-state.md). It relies on undocumented `sbx` behaviour, checked by hand on sbx v0.55.0 and v0.56.0 (below); re-check it after an `sbx` upgrade.

## Goal

Warden creates a sandbox for a project from a profile. When the profile or one of its kits changes, including changes made outside warden (a hand-edited `config.json`, edited files in a local kit, a new image behind a registry tag), warden shows the sandbox as out of date and can update it.

Warden keeps **no state file**. Everything it compares comes from `config.json` and from `sbx` itself.

## Flow

When a project is selected:

1. **Find** the sandboxes whose first workspace is the project: `sbx ls --json` (already polled) and `sbx.Group`.
2. **Profile**: work out which profile each sandbox was created from (see [Finding the profile](#finding-the-profile)).
3. **Desired**: for that profile, ask `sbx` what each kit resolves to now (see [Comparing kits](#comparing-kits)).
4. **Applied**: read what each kit resolved to when the sandbox was created.
5. **Compare**, kit by kit, and show a badge in the Details pane: `✓ in sync`, `⟳ out of date`, `profile removed`. The update dialog lists which kits differ.
6. **Update** (`u`), after a confirm: `sbx rm`, then `sbx create` with the same name, project and kits.

`sbx` cannot change the kits of an existing sandbox: `sbx kit add` is deprecated and there is no `kit rm`. So an update is always a recreate, which loses everything outside the workspace. That is why warden always asks first, and says so in the dialog.

Creating is `sbx --no-input create --name NAME WORKLOAD PROJECT --kit MIXIN ...`, run without a shell.

## Comparing kits

`sbx` already records an identity for every kit it assembles into a sandbox, and it can compute the same identity for a kit as it is now.

**Applied** (what the sandbox was built from), all from structured output:

1. `sbx inspect NAME --json` gives `image`, for example `sandbox-kit-assembled:137f2c08810d13b8`, and `kits`, where a registry kit is pinned by digest (`docker.io/sbx/claude@sha256:cf5c…`) and a local kit appears by its kit name (`example-kit`).
2. `sbx template ls --json` lists `sandbox-kit-assembled:137f2c08810d13b8-kit-0`, `-kit-1`, … with their digests, one per kit.
3. A local kit's `-kit-N` image has the same digest as an `sbx-kit-src:<name>-<hash>` image, for example `sbx-kit-src:example-kit-0425026fb446`. That tag is the kit's applied identity.

**Desired** (the kit now): `sbx kit inspect REF --json` reports `sandbox.image`. For the local kit above it is `sbx-kit-src:example-kit-0425026fb446`, the same tag.

So a local kit is in sync when the image built for its current source tag (`sbx-kit-src:<tag from kit inspect>` in `template ls`) has the same digest as the sandbox's `-kit-N` image. Compare digests, not tags: several source tags can share one built image when a changed file is not part of the build (adding a file the Dockerfile does not copy gave a new tag but the same image). Comparing digests means such a change does not ask for a pointless recreate. If the current tag has no built image yet, treat the kit as changed. A registry kit is in sync when its current digest equals the digest pinned in `inspect`'s `kits`.

`sbx inspect`'s `kits` lists a local kit by its absolute path on sbx v0.55.0 (Linux) and by its kit name on v0.56.0 (macOS), in the same order as the `-kit-N` images. Where the path is shown, warden can map each `-kit-N` image to its catalog kit directly.

Checked by hand with a minimal v3 mixin (a descriptor, a `FROM scratch` Dockerfile and one copied script) on sbx v0.55.0 (Linux) and v0.56.0 (macOS):

- The hash in the `sbx-kit-src` tag is a content hash: it stays the same for a copy at another path and after `touch`, and changes when a file is added or edited (including a file the kit only copies, not just the descriptor).
- `sbx kit inspect --offline` does **not** report `sandbox.image`. The check needs the sbx daemon, which `sbx ls` needs anyway. (Warden's kit check when adding a kit no longer uses `--offline` either: sbx v0.55.0 cannot load v3 source kits offline.)
- `sbx kit inspect` on a registry kit shows the digest its tag resolves to now (`sbx/claude` → `sha256:cf5c…`), the same form `sbx inspect` pins in `kits`.
- The trace from a sandbox to its kits works: `sandbox-kit-assembled:<id>-kit-1` has the digest of the kit's `sbx-kit-src` image. After editing the kit's script, `sbx kit inspect` reports a new tag and builds its image right away (`sha256:923e…`), which differs from the sandbox's `-kit-1` (`sha256:2d66…`): the out-of-date case is detected.

Caveat: `sbx-kit-src`, `sandbox-kit-assembled` and the `-kit-N` suffix are internal `sbx` names, not a documented interface. Warden should treat a chain it cannot follow as "unknown", never as "out of date".

## Finding the profile

`sbx` has no labels, and `sbx inspect` does not show environment variables, so a profile name cannot be stored on the sandbox as metadata. Options:

| Option | How | For | Against |
|---|---|---|---|
| Name | Warden names sandboxes `<profile>-<project folder>`, slugified, at most 63 characters | Needs only `sbx ls`; readable | A sandbox renamed or created by hand under that name is taken for warden's |
| Match kits | The profile whose workload and mixins equal the sandbox's `kits` | Nothing to store | Fails exactly when the profile changed |

Proposal: the name, with kit matching as a hint for sandboxes that do not follow the pattern.

## Cross-platform

- `sbx` is always called with an argument list, never through a shell, so Windows paths with spaces and drive letters pass unchanged.
- Kit paths are already stored as absolute, cleaned paths; project paths are compared with the existing `norm`.
- All parsing is of `sbx` JSON. Tests use the `Fake` client with canned `inspect`, `template ls` and `kit inspect` output (from `testdata/`), so CI needs no `sbx` on Linux, macOS or Windows.

## Implementation plan

One PR per step; each keeps CI green on Linux, macOS and Windows and updates the README.

1. **sbx client** (`internal/sbx`). New `Client` methods, each running `sbx --no-input … --json` without a shell:
    - `Inspect(ctx, name)`: `image`, `kits`, workspace.
    - `Templates(ctx)`: repository, tag, digest of every image in `template ls`.
    - `KitImage(ctx, ref)`: `sandbox.image` (and, for a registry kit, its digest) from `kit inspect` (online).
    - Pure functions: `AppliedKits(inspect, templates)` returns per `-kit-N` its digest and source tags; `CurrentDigest(kitImage, templates)` returns the built digest of a kit now.
    - `Fake` gains the same methods; testdata are real outputs of `sbx inspect`, `template ls` and `kit inspect`.
2. **Sync status** (new `internal/kitsync`, pure; not `internal/sync`, which would shadow the standard library package). Input: a profile, the catalog, the applied kits and the current digests. Output: `InSync`, `OutOfDate` (with a list: kit changed, kit added, kit removed, workload changed), `ProfileRemoved` or `Unknown` (a chain it cannot follow). Kits are matched to `-kit-N` by position, checked against `kits[i]` (a path on v0.55, a kit name on v0.56; for a name, `kit inspect` of the catalog kit gives it). Table-driven tests only.
3. **Create** (`c` on a project). Pick a profile, name the sandbox `<profile>-<project folder>`, run `sbx create` in a `tea.Cmd` with progress in the status line, no 5 s timeout, cancellable. A kit that fails `kit inspect` stops it before anything is created.
4. **Badges** in the Details pane: the profile and the status per sandbox. The status is computed when a project is selected and on `r`, not on every 5 s poll, because `kit inspect` can build an image; results are cached per sandbox `image` and profile.
5. **Update and delete.** `u` shows the list from step 2 and warns that anything outside the workspace is lost; confirming stops a running sandbox, checks every kit with `kit inspect` first, then runs `sbx rm` and `sbx create` with the same name. `d` removes a sandbox after a confirm.

## Open questions

1. Naming: is `<profile>-<project folder>` fine?
2. One sandbox per project and profile, or several?
3. Updating a running sandbox: stop it automatically once confirmed?
4. Deleting a profile that sandboxes use: block it like kits, or allow it and mark the sandboxes `profile removed`?
5. ~~Which field of `sbx kit inspect sbx/claude --json` holds the digest?~~ Answered: `sandbox.image` is the reference pinned by digest (`docker.io/sbx/claude@sha256:cf5c…`), the same form `sbx inspect` pins in `kits`. The registry kit's `-kit-N` image has that digest too.
