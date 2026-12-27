# Profiles

A profile is a saved combination of kits: one workload kit (the agent) and any number of mixins, under a name you choose. Instead of listing kits every time you start a sandbox, you give each [project](projects.md) a profile.

Profiles are not tied to a project. You can use the same profile on as many projects as you like, and the sandbox name keeps them apart (see [Giving a project a profile](projects.md#giving-a-project-a-profile)).

Press `p` to open the profiles.

## Adding and editing a profile

Press `a` to add a profile, or `e` to edit the selected one. A profile has:

- a **name**. It must be unique, ignoring case, and can't be changed later. It is also the name you give to `warden run -p`.
- a **description**.
- a **workload**, which is required. Pick it with `←/→` from the workload kits in the [catalog](kits.md).
- **mixins**. Tick them with `space`. They are applied in the order of the catalog.

If the catalog has no workload kit yet, the profile screen asks you to add one first.

## Removing a profile

Press `d` to remove a profile. Warden asks first. Projects that use it keep the assignment and show the profile as removed.

## Kits that are missing

> [!NOTE]
> A profile can only name a kit that is not in the catalog if you edited the [settings file](../reference/settings.md) by hand.

Warden then shows a warning instead of failing. When you save the profile, the workload you picked replaces a missing one, and missing mixins are dropped.
