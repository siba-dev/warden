# 0002: Sandbox sync without a state file

Status: accepted

Plan: [design/sandbox-sync.md](../design/sandbox-sync.md)

## Context

Warden creates sandboxes from profiles and must notice when a profile or one of its kits changed since a sandbox was created, including changes made outside warden: a hand-edited `config.json`, edited files in a local kit, a new image behind a registry tag. `sbx` has no labels, `sbx inspect` shows no environment variables, and it cannot change the kits of an existing sandbox (`sbx kit add` is deprecated, there is no `kit rm`).

## Decision

- Warden keeps **no state file**. What a sandbox was built from is read from `sbx` (`sbx inspect` and `sbx template ls`); what its kits are now comes from `sbx kit inspect`.
- Kits are compared by the **digest of their built image**, not by source tag or by a hash warden computes, so a change that does not alter the built kit does not count.
- An update is a **recreate** (`sbx rm`, then `sbx create` with the same name), always after a confirm, because it loses everything outside the workspace.
- Warden does not watch files; it checks when a project is selected and on refresh.

## Consequences

- The check needs the `sbx` daemon: `sbx kit inspect --offline` does not report the image.
- It relies on undocumented `sbx` image names (`sbx-kit-src`, `sandbox-kit-assembled:<id>-kit-N`). A chain warden cannot follow shows as "unknown", never as "out of date", and the behaviour is re-checked after an `sbx` upgrade.
- Rejected: a state file with warden's own kit hashes (more to keep consistent, misses changes made outside warden), environment variables as a stamp (not visible in `sbx inspect`), file watching (complex for little gain).
