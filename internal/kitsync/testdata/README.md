# Saved sbx answers

`sbx-<version>/<scenario>/` holds what a real sbx printed for one sync check, unchanged. The sbx
compatibility pipeline (`.github/workflows/sbx-compatibility.yml`) saved it; `TestScenarios` runs
the sync check on it, without sbx.

| File | Content |
|---|---|
| `scenario.json` | the profile the sandbox was checked against, and the expected result |
| `inspect.json` | `sbx --no-input inspect NAME --json` |
| `template-ls.json` | `sbx --no-input template ls --json` |
| `kit-inspect-<kit>.json` | `sbx --no-input kit inspect KIT --json`, for every kit of the profile |

To add an sbx version, run the pipeline for it and add its artifact as `sbx-<version>` (the job log
shows the same files). To stop supporting one, delete its directory. The paths are Linux paths, so
the test is skipped on Windows. The tests in `kitsync_test.go` build their paths with
`filepath.Abs`, so they also run on Windows.
