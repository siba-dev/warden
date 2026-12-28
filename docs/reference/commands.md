# Commands

```
warden                                           open the app
warden run [DIR|PROJECT] [-p PROFILE] [-- ARGS]  launch a sandbox and attach to its agent
warden reset [-y]                                delete warden's settings
warden help                                      show help (also -h and --help)
warden version                                   show the version (also --version)
```

## `warden`

Opens the app. The bottom line of every screen shows its keys.

## `warden run`

Starts a project's sandbox, or any folder's with a profile, and hands your terminal to the agent. See [Running a sandbox](../features/running.md) for the options and examples.

## `warden reset`

> [!CAUTION]
> Deletes warden's settings: your saved projects, kits and profiles.

Warden asks first; `-y` (or `--yes`) skips the question. The next launch shows the welcome screen again.

It deletes the whole `warden` settings folder (see [Settings file](settings.md)). It never touches your project folders, your kits, your sandboxes or the [log file](settings.md#log-file).

`warden reset --help` shows the help instead of resetting.

## `warden version`

Shows the version. For a released binary this is the release tag.
