# Running a sandbox

Running a project gives you its agent. Press `enter` on a project in the app, or run `warden run` on the command line. Warden hands your terminal to the agent, and you come back to warden when the agent exits. `warden run` exits with the agent's exit status.

## What happens when you run

The sandbox warden runs is the one of the project's profile, named `<profile>-<folder>` (see [Giving a project a profile](projects.md#giving-a-project-a-profile)).

- **If the sandbox doesn't exist yet**, warden checks every kit of the profile and then has `sbx` create the sandbox and attach to it. The first run can take minutes while `sbx` pulls and builds. You see its progress in the terminal.
- **If it exists**, warden attaches to it. A stopped sandbox is started first.

Before attaching to an existing sandbox, warden checks whether it still matches its profile (see [Keeping sandboxes up to date](sync.md)). If it is out of date, warden shows what changed and asks what to do:

- **Update and run** rebuilds the sandbox from the profile and then attaches.
- **Run as it is** attaches to the sandbox unchanged. This is the default.

> [!WARNING]
> Updating rebuilds the sandbox. Everything outside the workspace folder is lost.

In the app, this question is a dialog when warden already knows the status, and otherwise it is asked on the terminal after `enter`. `warden run` asks on the terminal (`[y/N]`). Without a terminal it doesn't ask and attaches as it is. If warden can't tell whether the sandbox is up to date, it also attaches as it is.

## `warden run`

```
warden run                      the current folder, with its project's profile
warden run ~/code/app           a folder, with its project's profile
warden run app                  the project whose folder is named app
warden run ~/scratch -p Dev     any folder, with profile Dev
warden run app -p Other         a project with another profile (runs sandbox other-app)
warden run . -- --continue      everything after -- goes to the agent
```

A few details:

- **A project by name.** `warden run app` looks for a project whose folder is named `app`, but only when `./app` is not a folder. If more than one project has that folder name, warden asks you for the path instead.
- **Profiles.** `-p` (or `--profile`) takes a profile name, ignoring case. You can also write `-p=NAME` or `--profile=NAME`. Flags can come before or after the folder.
- **Folders that aren't projects.** You can run any folder, but you have to name a profile with `-p`. Warden doesn't add the folder as a project.
- **Another profile for a project.** `-p` on a project runs the sandbox of that profile. The project keeps its own profile.

Warden refuses to start, before it calls `sbx`, when:

- the profile is missing, or uses kits that are not in the catalog,
- another project's sandbox would get the same name,
- a sandbox of that name already exists for another folder.

## Details

<details>
<summary>What warden runs on <code>sbx</code></summary>

Warden calls `sbx` without a shell, so paths with spaces and Windows drive letters pass through unchanged.

- Attaching: `sbx run --name NAME`.
- Creating: warden checks every kit with `sbx kit inspect`, then runs `sbx run --name NAME WORKLOAD PROJECT --kit MIXIN ...`.
- Updating before running: `sbx rm --force`, then `sbx run` creates it again, after checking every kit. The output of these steps goes to the terminal before `sbx run` takes over.

</details>

> [!NOTE]
> While the agent runs, `ctrl+c` belongs to the agent, not to warden.
