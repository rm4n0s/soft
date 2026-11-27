# Soft: Guide

This guide has two parts: one for authors who want their Go application to get a menu entry and a logo when it is installed with Soft, and one for people who install applications with Soft.

## For authors: making a module installable with a menu entry

Soft builds your program with `go install`, exactly as a user would. Nothing changes in how you publish: tag a version, push it. What Soft adds is the menu entry and the icons, and for those it reads your module.

### `soft.toml`

Put a `soft.toml` at the root of your module, next to `go.mod`:

```toml
# The desktop applications of this module.
[[app]]
cmd        = "./cmd/viewer"                     # the package of the program, from the module's root ("." is the root)
name       = "Viewer"                           # the name in the menu
comment    = "Looks at pictures"                # optional: one line
categories = ["Graphics", "Viewer"]             # optional: categories of the menu specification
keywords   = ["picture", "image"]               # optional: more words a launcher's search finds
terminal   = false                              # optional: true for a program that needs a terminal
id         = "io.github.someone.viewer"         # optional: names the menu entry and the icons; the program's name when left out
wm-class   = "io.github.someone.viewer"         # optional: the application id or window class of its windows
icon       = "packaging/viewer.svg"             # optional: one icon file
icons      = ["packaging/icons/viewer-*.png"]   # optional: more icon files, one string or a list
```

- One `[[app]]` for each desktop application of the module. A program without an `[[app]]` is installed without a menu entry, like plain `go install`.
- `cmd` and `name` are required. Two applications may not share a `cmd` or an `id`.
- A key Soft does not know is left out with a warning, so a manifest written for a newer Soft still works.

The rules every value must keep (Soft refuses the application otherwise):

| Key | Rule |
|---|---|
| `cmd` | `.` or `./` followed by a path of plain names: no `..`, no empty name, no backslash |
| `name` | 1 to 80 characters on one line |
| `comment` | at most 200 characters on one line |
| `keywords` | 16 at most, each 1 to 40 characters on one line, without `;` |
| `categories` | 8 at most, each 1 to 40 letters, digits or `-` |
| `id` | 1 to 100 letters, digits, `.`, `_` or `-`; starts with a letter or a digit; does not end in `.desktop` |
| `wm-class` | at most 100 characters on one line |
| `icon`, `icons` | paths of plain names inside the module, with `/` between folders, 32 files at most |

"On one line" means no control character, no format character (such as a bidirectional override) and no line separator.

Set `wm-class` to the application id your windows report (Wayland) or their window class (X11), so that the desktop shows your logo on the running window too.

### The part of TOML that Soft reads

Comments, bare and quoted keys, `key = value`, `[tables]` and `[[arrays of tables]]`, strings in `"..."` (with the escapes `\b \t \n \f \r \" \\ \uXXXX \UXXXXXXXX`) and `'...'`, integers, `true` and `false`, and arrays, also over several lines and with a trailing comma. Anything else of TOML (dotted keys, inline tables, multi-line strings, floats, dates) is refused with the line, never read wrongly.

### Icons

- An icon is a PNG or an SVG file of 4 MiB at most. The kind is decided by the content, not by the name. A PNG may be 4096 pixels wide and high at most; an SVG may not declare entities in a doctype.
- Give square PNGs in the sizes of the icon theme: 16, 22, 24, 32, 36, 48, 64, 72, 96, 128, 192, 256 or 512 pixels, at most one of each size. Each goes into the theme's folder of its size.
- Give at most one SVG; it goes into the theme's `scalable` folder.
- PNGs of other sizes are left out with a warning, unless they are all you give: then the largest is used as it is.
- Soft does not scale or convert images. An SVG and a 256-pixel PNG are a good pair.
- In `icons`, a `*` stands for any characters in the last name of a path (`packaging/icons/viewer-*.png`). A pattern that matches nothing is a warning; a plain path that does not exist is an error. A pattern that is only `*` is refused. Links and folders are refused.

### Without `soft.toml`: the `packaging/` layout

When your module has no `soft.toml`, Soft looks, for each program `<name>` it built, for `packaging/<name>.desktop`. If it is there, the program gets a menu entry:

- From the `[Desktop Entry]` group Soft takes `Name`, `Comment`, `Categories`, `Keywords`, `Terminal` and `StartupWMClass`, with the rules above. `Type` must be `Application`.
- Every other key is left out with a warning, `Exec`, `TryExec`, `Path`, `Icon` and the actions among them: the menu entry always starts the program Soft installed, by its full path, and nothing else.
- The id is the program's name.
- The icons are every `packaging/icons/<name>-*.png` and `packaging/icons/<name>.png`, and the first that exists of `packaging/icons/<name>.svg`, `packaging/<name>.svg` and `packaging/logo.svg`.

### What Soft never takes from a module

Soft treats everything in a module as written by a stranger. A module never chooses what is run (the menu entry starts the installed program, with no arguments) or where a file goes (every file name comes from the checked `id`). Soft writes no file outside the user's menu and icon folders and never writes over a menu entry or an icon that it did not write itself.

## For users: installing with Soft

### The commands

```sh
soft install github.com/someone/viewer/cmd/viewer          # the latest version
soft install github.com/someone/viewer/cmd/viewer@v1       # the newest v1.x.y; update keeps to v1
soft install github.com/someone/viewer/cmd/viewer@v1.4.2   # exactly this version: pinned
soft install github.com/someone/tools/...                  # every program of a module
soft install --no-desktop github.com/someone/viewer/cmd/viewer

soft list                 # name, version, query, menu entry, and what the last check found
soft update --check       # look for updates; changes nothing
soft update               # install every update
soft update viewer        # only this one
soft info viewer          # everything Soft knows of it, its files among it
soft remove viewer        # the program, its menu entry and its icons
```

- Soft remembers the version you asked for and asks the same question on every update: `latest` follows new releases, `v1` stays in v1, a branch follows the branch. An exact version pins the program; install it again with another version to change that.
- `soft update` asks the Go command what each query means now (`go list -m`), through your own Go setup: by default the module proxy, or the repository itself for private modules. Only the module's path and the query leave your computer.
- A program whose file was deleted is shown as `missing`; `soft update` installs it again.
- Soft manages only the programs it installed. A program of the same name that `go install` put there is replaced, as `go install` would; one that Soft installed from another package is refused until you remove it.
- If a menu entry or icon of the same name exists and Soft did not write it, the install stops before anything changes. Move the file away, or use `--no-desktop`.

### The terminal UI: `tsoft`

`tsoft` shows the list of your programs, with their versions, their states and their menu names, and does what the commands do with keys:

| Key | What it does |
|---|---|
| `↑` `↓` `j` `k`, `PgUp` `PgDn`, `Home` `End` | Move in the list |
| `Enter` | The details of the selected program: its package, query, times and files |
| `i` | Install: type `<package>[@<version>]`, then `Enter` |
| `c` | Look for updates |
| `u`, `U` | Update the selected program, every program |
| `d` | Remove the selected program (asks) |
| `l` | The whole output of the last install, check, update or remove |
| `s` | The settings: `Enter` or `Space` changes the selected one |
| `?` | Every key |
| `Esc` | Back |
| `q`, `Ctrl+C` | Quit; asks while something runs, and quitting cancels it |

One install, check, update or remove runs at a time; while it runs, the lower part shows what the Go command prints. `tsoft` needs a terminal of 60×16 cells at least, and honors `NO_COLOR`.

### The desktop app: `gsoft`

`gsoft` has two pages. **Programs** lists your programs with their icons, versions and states, with Update and Remove on each row, and Install…, Check for updates and Update all above the list; a click on a row shows its details beside it. While an operation runs, a progress bar shows its stage, the Go command's output can be opened, and Cancel stops it. **Settings** has every setting below, the folders and the version.

- **The tray.** With the setting `tray.enabled` and a desktop that shows tray icons (KDE Plasma, Xfce, and GNOME with the AppIndicator extension), `gsoft` keeps an icon in the tray. It gets a dot when updates are available; its menu has Show, Check for updates, Update all and Quit. The window's close button then hides the window, and Quit of the menu ends `gsoft`.
- **Checks by itself.** With `updates.check`, `gsoft` looks for updates when it starts and at the interval you chose, also while it is hidden, and with `notify.updates` shows a notification when it found some. It never installs an update without you.
- **The start at login.** With `login.start`, `gsoft --background` starts when you log in: in the tray when the tray is on, else with its window.
- **One at a time.** Starting `gsoft` again shows the window of the one that runs.

`soft` and `tsoft` can run beside `gsoft`: they share the list, and one operation that changes something runs at a time across all of them.

### Settings

```sh
soft settings                       # every setting, its value, default and meaning
soft settings updates.check daily   # change one
```

`tsoft` (`s`) and `gsoft` (the Settings page) change the same settings.

| Key | Values | Default | Meaning |
|---|---|---|---|
| `tray.enabled` | `true`, `false` | `false` | The desktop app stays in the system tray while it runs |
| `login.start` | `true`, `false` | `false` | The desktop app starts when you log in |
| `updates.check` | `never`, `onStart`, `daily`, `weekly` | `never` | When the apps look for updates by themselves; they never install one without you |
| `notify.updates` | `true`, `false` | `true` | The desktop app shows a notification when it found updates by itself |
| `ui.theme` | `system`, `light`, `dark` | `system` | The desktop app's theme |

### Folders

| What | Where | Change it with |
|---|---|---|
| Programs | `GOBIN`, else the first folder of `GOPATH` with `/bin` (usually `~/go/bin`) | `--bin-dir`, `SOFT_BIN_DIR` |
| Menu entries | `~/.local/share/applications` | `--data-dir`, `SOFT_DATA_DIR`, `XDG_DATA_HOME` |
| Icons | `~/.local/share/icons/hicolor` | the same |
| Soft's database, log and lock | `~/.local/state/soft` | `--state-dir`, `SOFT_STATE_DIR`, `XDG_STATE_HOME` |

The Go command is `--go`, else `SOFT_GO`, else `go` in `PATH`.
