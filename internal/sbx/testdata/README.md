# sbx test data

`inspect-*` are outputs of `sbx kit inspect --offline --format json` and its errors.

`sbx-*` are for tracing sandboxes to kits (`trace.go`). They are **reconstructed, not recorded**:
the field names are the ones the by-hand checks on sbx v0.55.0 and v0.56.0 read
(`.image`, `.kits`, `.repository`, `.tag`, `.digest`, `.sandbox.image`), and the values follow
[the design doc](../../../docs/design/sandbox-sync.md). The digests are made up but consistent with
each other. Replace them with real outputs when they are recorded:

| File | Command |
|---|---|
| `sbx-inspect.json` | `sbx --no-input inspect NAME --json` for a sandbox created as `sbx create claude PROJECT --kit ./example-kit` |
| `sbx-template-ls.json` | `sbx --no-input template ls --json` |
| `sbx-kit-inspect-local.json` | `sbx --no-input kit inspect ./example-kit --json` |
| `sbx-kit-inspect-registry.json` | `sbx --no-input kit inspect sbx/claude --json` (where its digest is, is open question 5) |

The scenario: the sandbox was built from `sbx/claude` (`-kit-0`) and a local `example-kit` (`-kit-1`, source tag
`example-kit-0425026fb446`). `example-kit-1b7d02c3e9aa` is a later source with the same built image (a file the
build does not copy was added); `example-kit-e81f4c6d2b70` is an edit that changed the image.
