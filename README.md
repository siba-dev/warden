# warden

> [!WARNING]
> Warden is in an early stage.

## What is warden?

Warden is a terminal app for [Docker Sandboxes](https://docs.docker.com/ai/sandboxes/) (`sbx`). It lets you start a coding agent for a project in one step, without typing out its kits every time.

You tell warden once which kits you use and how you like to combine them. After that, you pick a project and press `enter`, or run `warden run` in its folder, and you are talking to your agent. Warden creates the sandbox the first time and reuses it after that. When you change a kit or a profile, warden notices that the sandbox is out of date and offers to rebuild it.

Warden runs on Windows, Linux and macOS. It is a single binary with nothing else to install.

> [!IMPORTANT]
> Warden needs [Docker Sandboxes](https://docs.docker.com/ai/sandboxes/install/) (`sbx`) installed, and `sbx login` once.

## What it does

- **[Projects](docs/features/projects.md)**: keep a list of your project folders and see which sandboxes belong to each one.
- **[Kits](docs/features/kits.md)**: keep a catalog of the `sbx` kits you use, from a folder, a git repository or a registry.
- **[Profiles](docs/features/profiles.md)**: save a combination of an agent and extra kits under a name, and give each project one.
- **[Running](docs/features/running.md)**: launch a project's sandbox and hand your terminal to the agent, from the app or with `warden run`.
- **[Keeping sandboxes up to date](docs/features/sync.md)**: see when a sandbox no longer matches its profile, and update or delete it.

## Getting started

To install warden and start your first sandbox, see [Getting started](docs/getting-started.md).

## Documentation

- [Getting started](docs/getting-started.md)
- [Features](docs/README.md#features)
- Reference: [commands](docs/reference/commands.md), [keys](docs/reference/keys.md), [settings file](docs/reference/settings.md)
- [Architecture](docs/architecture/overview.md) and [design docs](docs/design/)
- [Roadmap](docs/roadmap.md)

All of it is listed in [docs/](docs/README.md).

## Contributing

To build warden, run the tests or send a change, see [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT, see [LICENSE](LICENSE).
