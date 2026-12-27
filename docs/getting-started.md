# Getting started

This guide takes you from nothing to a running agent in a few minutes. You will install warden, add a kit, make a profile, add a project and start its sandbox.

## Before you start

Warden drives Docker Sandboxes, so you need `sbx` first. Follow Docker's [install guide](https://docs.docker.com/ai/sandboxes/install/), then sign in once:

```sh
sbx login
```

> [!NOTE]
> Warden still opens without `sbx` or without signing in, but it can't show or start any sandboxes. It tells you so in the Details pane, for example `not signed in to Docker · try: sbx login`.

## Install warden

Download the binary for your system from the [releases page](https://github.com/siba-dev/warden/releases). In the file names, `darwin` means macOS. `checksums.txt` lists the SHA-256 checksum of each binary.

On Linux and macOS, make the file executable, for example:

```sh
chmod +x warden_<version>_linux_amd64
```

> [!WARNING]
> The binaries are not signed, so macOS and Windows may warn you when you open one.

> [!TIP]
> If you have Go 1.27 or newer, you can also build and install it in one step:
>
> ```sh
> go install github.com/siba-dev/warden@latest
> ```

Check that it works with `warden version`.

## Add your first kit

Start warden with no arguments:

```sh
warden
```

The first time, warden has no projects yet and shows a welcome screen. Before you add a project, warden needs to know which agent to run. In `sbx`, the agent comes from a **workload kit**, and the built-in agents are kits too.

1. Press `k` to open the kit catalog, then `a` to add a kit.
2. In the Kit field, type `sbx/claude` (or another agent's registry reference).
3. Press `tab`. Warden asks `sbx` about the kit and fills in its name, description and type for you.
4. Press `enter` to save.

The kit shows `✓ verified` once `sbx` has loaded it. You can add more kits the same way, such as mixins that add tools or settings. See [Kits](features/kits.md) for what kinds of kits there are.

## Make a profile

A profile says which agent to run and which extra kits to add.

1. Press `p` to open the profiles, then `a` to add one.
2. Give it a name, for example `Dev`.
3. In the Workload field, pick your agent with `←/→`. Tick any mixins with `space`.
4. Press `enter` to save, then press `esc` until you are back on the welcome screen.

## Add a project and run it

1. Press `enter` on the welcome screen to add your first project. Warden opens a directory chooser in your home directory.
2. Open your project folder with `↑/↓` and `→` (or `enter`). Once you are inside it, press `space` to choose it.
3. Press `s` and pick the profile you just made.
4. Press `enter`.

> [!NOTE]
> The first run can take a few minutes, because `sbx` pulls and builds the sandbox. You see its progress in the terminal.

Then your terminal belongs to the agent. When you quit the agent, you come back to warden.

> [!TIP]
> The sandbox is named after the profile and the folder, for example `dev-myproject`. The next time you press `enter`, warden attaches to the same sandbox instead of creating a new one.

## From the command line

Once a project has a profile, you don't need the app to start it. In the project folder, run:

```sh
warden run
```

See [Running a sandbox](features/running.md) for everything `warden run` can do.

## Next steps

- [Keeping sandboxes up to date](features/sync.md): what happens when you change a kit or a profile.
- [Keys](reference/keys.md): every key on every screen.
- [Settings file](reference/settings.md): where warden keeps your projects, kits and profiles.
