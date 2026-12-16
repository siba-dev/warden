# Roadmap

1. Offer to update an out-of-date sandbox when launching it (today launching attaches to it as it is).
2. Shell completion for `warden run` (project folder names and profiles).
3. A default config on first run (for example the built-in agents as workload kits and a starter profile).
4. Per-profile settings: CPUs, memory, published ports, environment, network policy, kit arguments (`--kit-arg`).
5. Sandbox actions from the Details pane: stop, open a shell.
6. A log viewer.
7. Show a sandbox's published ports and mounts (`sbx inspect --json`).
8. A GoReleaser config for Windows, Linux and macOS.
9. Windows: drive switching in the directory chooser (it cannot leave the current drive yet).

Done: launching a profile for a project and reusing its sandbox ([0003](decisions/0003-warden-launches-sandboxes.md)); creating, updating and removing sandboxes ([design/sandbox-sync.md](design/sandbox-sync.md)).
