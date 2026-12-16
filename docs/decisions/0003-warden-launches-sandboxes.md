# 0003: Warden launches sandboxes

Status: accepted

## Context

Until now warden managed sandboxes (create, check, update, delete) but left starting them to `sbx run`, where the user had to repeat the workload, the project path and every `--kit` of the profile. Warden is meant to be a convenience layer over `sbx` that hides that detail: pick a project (or a directory and a profile) and get its agent.

## Decision

- Warden launches sandboxes with `sbx run`, handing the terminal to the agent until it exits: from the TUI with `enter` on a project, and from the command line with `warden run [DIR|PROJECT] [-p PROFILE] [-- AGENT_ARGS]`. Both share `internal/launch`.
- The sandbox is the same one the TUI creates: `<profile>-<folder>`. If it exists warden attaches to it (`sbx run --name NAME`); otherwise `sbx run` creates it from the profile (`sbx run --name NAME WORKLOAD DIR --kit MIXIN ...`), after warden checks every kit with `sbx kit inspect`.
- A saved project runs with its own profile unless `--profile` names another; a directory that is not a project needs `--profile`. `warden run` does not add the directory as a project.
- Launching does not check whether an existing sandbox is still in sync with its profile (that runs `sbx kit inspect` on every kit, which may build). It attaches to what is there; the TUI shows the sync status and updates with `u`.
- `sbx` is called without a shell and without `--no-input`, since `sbx run` is interactive. The agent's exit status becomes warden's.

## Consequences

- This answers roadmap item 3 (what launching does when a sandbox exists): reuse it.
- A sandbox of the expected name whose workspace is another directory is never attached: warden refuses and names it.
- Ctrl+C belongs to the agent while it runs: warden catches the signal instead of exiting (an ignored signal would stay ignored in `sbx`).
