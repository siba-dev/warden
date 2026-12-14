# Roadmap

1. Launch a profile for a project: `sbx create`/`sbx run WORKLOAD PATH --kit MIXIN ...` and hand the terminal over to the agent.
2. A default profile per project, remembered in `config.json`.
3. Decide what launching does when the project already has a sandbox (reuse it, ask, or always create a new one).
4. A default config on first run (for example the built-in agents as workload kits and a starter profile).
5. Per-profile settings: CPUs, memory, published ports, environment, network policy, kit arguments (`--kit-arg`).
6. Sandbox actions from the Details pane: start, stop, remove, open a shell.
7. A log viewer.
8. Show a sandbox's published ports and mounts (`sbx inspect --json`).
9. A GoReleaser config for Windows, Linux and macOS.
10. Windows: drive switching in the directory chooser (it cannot leave the current drive yet).

Items 1 and 3, and removing sandboxes from item 6, are planned in detail in [design/sandbox-sync.md](design/sandbox-sync.md).
