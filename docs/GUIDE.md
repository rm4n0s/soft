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

soft key set              # store your Claude API key in the desktop's keyring
soft review viewer        # Claude reviews the code of viewer (asks first)
soft about viewer         # Claude finds out about viewer and its developer (asks first)
soft review --last viewer # the kept review, without asking Claude again
```

- Soft remembers the version you asked for and asks the same question on every update: `latest` follows new releases, `v1` stays in v1, a branch follows the branch. An exact version pins the program; install it again with another version to change that.
- `soft update` asks the Go command what each query means now (`go list -m`), through your own Go setup: by default the module proxy, or the repository itself for private modules. Only the module's path and the query leave your computer.
- A program whose file was deleted is shown as `missing`; `soft update` installs it again.
- Soft manages only the programs it installed. A program of the same name that `go install` put there is replaced, as `go install` would; one that Soft installed from another package is refused until you remove it.
- If a menu entry or icon of the same name exists and Soft did not write it, the install stops before anything changes. Move the file away, or use `--no-desktop`.

### Reviews and about: asking Claude

When you ask, Soft sends the source of an installed program to Claude, Anthropic's language model, and keeps its answer:

- **A review** looks through the code for vulnerabilities and for what you should know before you run the program: what it sends over the network and where, which files and credentials it reads or writes, what it starts, telemetry, obfuscated or downloaded code. You get a verdict (no concerns, concerns, dangerous), a summary and findings by severity, each with its file and line and what to do.
- **About** finds out what the program is (what it does, its license, where it runs, what it needs) and who develops it: a person or an organization, its public profile, its other projects, how active the project is, and the sources of these facts. Claude may search the web for the project and its developer; only public, professional facts are asked for.

Before you can ask:

1. **Choose a model**: `soft settings llm.model claude-opus-5-5`, or in the settings of `tsoft` and `gsoft`. Opus gives thorough reviews; Sonnet is cheaper and faster; Haiku is much cheaper, enough for about but weak for reviews; Fable is the most capable and the most expensive. With `none`, the default, nothing is ever sent.
2. **Store your API key** from [console.anthropic.com](https://console.anthropic.com): `soft key set` reads it without showing it, or paste it into the settings of `tsoft` or `gsoft`. It is kept in the desktop's keyring (GNOME Keyring, KWallet, or KeePassXC with its Secret Service on), and nowhere else. The requests are billed to your Anthropic account.

**What is sent**: the program's module as the module cache holds it, the text files only: the README, the license, `go.mod` and `soft.toml` first, then the other files, tests last. Links, binary files, files over 256 KiB and the folders `vendor`, `testdata`, `node_modules`, `target`, `.git` and every dot folder are left out. A review sends at most 1 MiB, about at most 256 KiB. Before anything leaves your computer, Soft says how many files, how large, about how many tokens, to which model, and what was left out, and asks; `soft` takes `--yes` for scripts, and without a terminal and without `--yes` it sends nothing.

**What a review cannot promise**: it is advice from a model that read code written by others, and that code can try to mislead it. A review with no concerns is no guarantee; Soft says so under every review.

The last review and the last about of each program are kept: `soft info` shows the date and verdict of the last review, `--last` prints the kept report, and the details in `tsoft` and `gsoft` show them.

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
| `r`, `a` | Review the selected program, find out about it (asks before it sends) |
| `l` | The whole output of the last install, check, update or remove |
| `s` | The settings: `Enter` or `Space` changes the selected one; `Enter` on the key's row asks for the key, drawn as `•` |
| `?` | Every key |
| `Esc` | Back |
| `q`, `Ctrl+C` | Quit; asks while something runs, and quitting cancels it |

One install, check, update or remove runs at a time; while it runs, the lower part shows what the Go command prints. `tsoft` needs a terminal of 60×16 cells at least, and honors `NO_COLOR`.

### The desktop app: `gsoft`

`gsoft` has two pages. **Programs** lists your programs with their icons, versions and states, with Update and Remove on each row, and Install…, Check for updates and Update all above the list; a click on a row shows its details beside it, with "Review the code…" and "About…" and the reports kept. While an operation runs, a progress bar shows its stage, the Go command's output can be opened, and Cancel stops it. **Settings** has every setting below, the Claude API key (a field that hides what you type, Save and Remove), the folders and the version.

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
| `llm.model` | `none`, `claude-opus-5-5`, `claude-sonnet-5-5`, `claude-haiku-5-5`, `claude-fable-5-2` | `none` | The Claude model of reviews and about; with `none`, nothing is sent |

### Folders

| What | Where | Change it with |
|---|---|---|
| Programs | `GOBIN`, else the first folder of `GOPATH` with `/bin` (usually `~/go/bin`) | `--bin-dir`, `SOFT_BIN_DIR` |
| Menu entries | `~/.local/share/applications` | `--data-dir`, `SOFT_DATA_DIR`, `XDG_DATA_HOME` |
| Icons | `~/.local/share/icons/hicolor` | the same |
| Soft's database, log and lock | `~/.local/state/soft` | `--state-dir`, `SOFT_STATE_DIR`, `XDG_STATE_HOME` |

The Go command is `--go`, else `SOFT_GO`, else `go` in `PATH`.
