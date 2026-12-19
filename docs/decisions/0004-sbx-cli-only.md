# 0004: Warden talks to sbx only through its command line

Status: accepted

## Context

Warden needs facts about kits and sandboxes: a kit's type, name and description, which sandboxes exist, what a sandbox was built from. Some of these could be had faster another way, for example by reading a local kit's `spec.yaml` from disk instead of asking `sbx kit inspect`, which goes through the sbx daemon and may build the kit first. A second path like that would make warden its own interpreter of the kit format and of sbx's rules (spec versions, `extends:`, kit arguments, sbx's policy on local kits), and it could disagree with what sbx itself does.

## Decision

- Warden gets every fact about kits and sandboxes from the `sbx` command line, and acts on sandboxes only through it. It does not read kit files, sbx's state or config, or Docker.
- Data comes from sbx's JSON output (`--json`, `--format json`) only. Stderr is read only to show why a call failed. Text output and logs are never parsed for data.
- Every call goes through `internal/sbx` (the `Client` interface). [development.md](../development.md#how-warden-talks-to-sbx) lists the calls and what each is used for.

## Consequences

- What warden shows is what sbx will do: a kit that sbx cannot load is not shown as fine.
- Some calls are slow or need the sbx daemon (`kit inspect` builds a local v3 kit first). Warden runs them in the background and reports their errors; it does not work around them.
- When sbx cannot give a fact as JSON, warden goes without it or asks for it upstream. The one exception today, tracing a sandbox through sbx's internal image names for the sync status, is documented in [design/sandbox-sync.md](../design/sandbox-sync.md) and degrades to "unknown".
