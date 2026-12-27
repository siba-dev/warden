# Projects

A project is a folder you work in. Warden keeps a list of them on its main screen, and shows the sandboxes that belong to the selected one in the Details pane.

## Adding and removing projects

Press `a` to add a project. Warden opens its own directory chooser, which looks and works the same on every system. It shows folders only and starts in your home directory. Open a folder with `→` or `enter`, go up with `←`, and press `space` to choose the folder you are in. Press `.` to show hidden folders.

Press `d` to remove the selected project. Warden asks first.

> [!NOTE]
> Removing a project only takes it off the list. Its files are not touched.

## Giving a project a profile

Each project can have one [profile](profiles.md). Press `s` and pick one, or pick `none` to clear it. The Details pane shows the profile and the name its sandbox gets.

That name is the profile name and the folder name joined with a dash, in lower case. Anything other than letters and digits becomes `-`, and the name is cut off at 63 characters. For example, profile `Web dev` on `~/code/warden` gives the sandbox `web-dev-warden`.

If you switch a project to another profile while the old profile's sandbox still exists, warden asks whether to remove it.

> [!TIP]
> Keep it if you use more than one profile on the same project. When you switch back, warden finds it again.

### When warden won't run a project

Warden refuses to start a project's sandbox when:

- the project has no profile, or its profile was removed. The Details pane then shows `◐ removed`.
- the profile uses a kit that is not in the catalog.
- two projects would get the same sandbox name, because they have the same folder name and the same profile. Both projects show the clash. Rename one of the folders or pick another profile.

## Sandboxes in the Details pane

The Details pane lists the `sbx` sandboxes that work in the selected project folder, with their status (● running, ○ stopped, ◐ other), name and agent. The sandbox of the project's own profile is shown with its status in the profile section instead, so it is not listed twice. Running sandboxes come first, then the rest by name.

Warden refreshes this list (with `sbx --no-input ls --json`) when it starts, every 5 seconds, after you add a project and when you press `r`.

A few rules decide which sandboxes show up:

- A sandbox can have several workspace folders. Warden lists it only under the project that is its **first** workspace. It doesn't list it under a project that is only a later workspace, or under a parent or sub-folder of its first workspace.
- Paths are compared after resolving symlinks. So `/home/me/x` and `/var/home/me/x` match on systems where `/home` is a symlink, such as Fedora Atomic.
- Only local sandboxes are listed. Cloud (detached) sandboxes have no workspace, so they never match a project.

If `sbx` is missing or you are not signed in, the Details pane says so and the rest of warden keeps working.

> [!NOTE]
> Warden only ever changes the sandbox of the project's profile. Other sandboxes of the project, made by hand or from another profile, are listed but never touched.
