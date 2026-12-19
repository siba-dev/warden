# sbx test data

`inspect-*` are outputs of `sbx kit inspect --format json` and its errors (recorded with `--offline`, which warden no longer uses; the JSON is the same).

`sbx-*` are for tracing sandboxes to kits (`trace.go`). The field names are the ones warden reads
(`.image`, `.kits`, `.repository`, `.tag`, `.digest`, `.sandbox.image`). The image names, tags and
digests of the sandbox, its two kit images and the source tag that built `-kit-1` come from a real
run (a sandbox created as `sbx create --name warden-try claude . --kit ./example-kit` on Linux).
The rest is made up to cover more cases, and fields warden does not read are left out:

- `example-kit-1b7d02c3e9aa` is a later source with the same built image (a file the build does not copy was added).
- `example-kit-e81f4c6d2b70` is an edit that changed the image.
- `9c3e5a7f00d1e2b4-kit-0` belongs to another sandbox.

`sbx-*-v057.json` come from sbx v0.57.0, trimmed to the fields and images that matter: a sandbox
created with only the `claude` workload. sbx v0.57.0 does not assemble such a sandbox: its
`sandbox-kit-assembled:<id>` image has the workload's digest and there are no `<id>-kit-N` images.
`fc0ab082b32b38a5` is another sandbox, with a mixin, that still has `-kit-N` images.

To record full outputs, run:

| File | Command |
|---|---|
| `sbx-inspect.json` | `sbx --no-input inspect NAME --json` |
| `sbx-template-ls.json` | `sbx --no-input template ls --json` |
| `sbx-kit-inspect-local.json` | `sbx --no-input kit inspect ./example-kit --json` |
| `sbx-kit-inspect-registry.json` | `sbx --no-input kit inspect sbx/claude --json` |
