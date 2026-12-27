# Keys

The bottom line of every screen shows its main keys. On the left are the actions on this screen. On the right are the keys that switch screens (`p` profiles, `k` kits) and, last, `q` to quit. This page lists every key, including a few that the bottom line leaves out to save room.

## Everywhere

| Key | Does |
|---|---|
| `q` | Quit. Doesn't work while you type in a text field of the kit and profile forms: the bottom line shows `ctrl+c` instead. |
| `ctrl+c` twice | Quit, from anywhere. Press it twice within 2 seconds; the first press shows a hint. |

## Project list

| Key | Does |
|---|---|
| `↑/↓` | Move |
| `a` | Add a project |
| `d` | Remove the project (asks first) |
| `s` | Choose the project's profile |
| `enter` | Run its sandbox, creating it first if needed |
| `u` | Update its sandbox (asks first). Only shown when the sandbox is out of date. |
| `x` | Delete its sandbox (asks first) |
| `esc` | Stop an update or delete that is running |
| `l` | Show the sbx log of the running or last update or delete |
| `r` | Refresh the sandboxes and their status. Not shown, since the list refreshes every 5 seconds on its own. |
| `p` / `k` | Profiles / kits |

## Welcome screen (no projects yet)

| Key | Does |
|---|---|
| `enter` | Add your first project |
| `p` / `k` | Profiles / kits |

## Kits

| Key | Does |
|---|---|
| `↑/↓` | Move |
| `a` | Add a kit |
| `e` | Edit its name and description |
| `f` | Fetch name and description from the kit, into the edit form |
| `d` | Remove the kit (asks first) |
| `p` | Profiles |
| `esc` | Back |

## Profiles

| Key | Does |
|---|---|
| `↑/↓` | Move |
| `a` | Add a profile |
| `e` | Edit it |
| `d` | Remove it (asks first) |
| `k` | Kits |
| `esc` | Back |

## Kit and profile forms

| Key | Does |
|---|---|
| `tab` / `shift+tab` (or `↑/↓`) | Next / previous field |
| `←/→` | Choose the kit's type, or the profile's workload |
| `space` | Tick a mixin |
| `enter` | Save |
| `esc` | Cancel |

## Directory chooser

| Key | Does |
|---|---|
| `↑/↓` (or `k/j`) | Move |
| `→` or `enter` (or `l`) | Open the folder |
| `←` or `backspace` (or `h`) | Go up |
| `space` (or `s`) | Choose the folder you are in |
| `.` | Show or hide hidden folders |
| `esc` | Cancel |

## Profile chooser

| Key | Does |
|---|---|
| `↑/↓` | Move |
| `enter` | Choose (`none` clears the profile) |
| `esc` | Cancel |

## sbx log

| Key | Does |
|---|---|
| `↑/↓` (or `k/j`) | Scroll |
| `pgup/pgdown` (or `b`, `space`/`f`) | Page up / down |
| `g` or `home` | Go to the start |
| `G` or `end` | Go to the end |
| `esc` or `l` | Back |

## Dialogs

Each dialog starts on the choice that leaves everything as it is.

| Dialog | Keys |
|---|---|
| Update before running | `←/→` (or `tab`) choose · `enter` confirm (starts on run as it is) · `y` update and run · `n` run as it is · `esc` cancel |
| Update and delete | `←/→` (or `tab`) choose · `enter` confirm (starts on cancel) · `y` yes · `n` or `esc` cancel |
| Remove a project, kit or profile | `←/→` (or `tab`) choose · `enter` confirm (starts on keep) · `y` remove · `n` or `esc` keep |
