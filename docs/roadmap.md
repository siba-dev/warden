# Roadmap

1. Shell completion for `warden run` (project folder names and profiles).
2. A default config on first run (for example the built-in agents as workload kits and a starter profile).
3. Per-profile settings: CPUs, memory, published ports, environment, network policy, kit arguments (`--kit-arg`).
4. Sandbox actions from the Details pane: stop, open a shell.
5. A log viewer for a sandbox's own logs (the sbx output of updates and deletes is shown on `l` already).
6. Show a sandbox's published ports and mounts (`sbx inspect --json`).
7. A GoReleaser config for Windows, Linux and macOS.
8. Windows: drive switching in the directory chooser (it cannot leave the current drive yet).

Done: launching a profile for a project, reusing its sandbox and offering to update it when it is out of date ([0003](decisions/0003-warden-launches-sandboxes.md)); creating, updating and removing sandboxes ([design/sandbox-sync.md](design/sandbox-sync.md)).
