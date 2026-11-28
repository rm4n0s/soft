# Soft

Soft installs and updates applications written in Go. It does what `go install` does, and one thing more: an application with a window also goes into your desktop's menu, with its name and its logo.

```sh
soft search viewer                          # GitHub's repositories with the topic soft-app
soft install github.com/someone/viewer      # lists the repository's programs and asks which
soft open viewer
soft update
soft remove viewer
```

- Programs are built by your own Go command, exactly like `go install`, and go where `go install` puts them (`GOBIN`, else `~/go/bin`). Soft downloads nothing by itself: your proxy and checksum settings apply.
- An application whose module says it is a desktop application gets a menu entry in `~/.local/share/applications` and its icons in the icon theme under `~/.local/share/icons`, so it shows up in GNOME, KDE Plasma, Xfce and the launchers of Sway and Hyprland.
- Soft remembers what it installed and the version you asked for (`latest`, `v1`, a branch), and `soft update` asks the Go command what that means now. An exact version such as `@v1.4.2` pins a program.
- Give it a repository and pick among its programs: the desktop applications first, with their names and logos, then the command-line programs. A package path works as with `go install`.
- It opens what it installed when you ask, a command-line program in a terminal window.
- Discover lists Soft's featured applications and searches GitHub for more: the repositories with the topic `soft-app`, or all Go repositories. Each result says which desktop applications its `soft.toml` gives, and installs, or is reviewed, from there.
- It needs no root: everything it writes is in your own folders.
- When you ask, Claude reviews an installed program's code for vulnerabilities and risky behavior, or finds out about the program and its developer. You choose the model, your API key stays in the desktop's keyring, and Soft says what it will send and asks before anything leaves your computer.

Soft runs on Linux and needs Go 1.21 or newer in `PATH`.

## Three programs

They do the same things over the same list of programs and the same settings; use the one you like, or several at once.

- **`soft`**, the command line, for scripts and for a quick install.
- **`tsoft`**, a terminal UI: the list of your programs, their updates, Discover and the settings, with keys (`?` shows them all).
- **`gsoft`**, the desktop app: the same in a window, and, if you want, an icon in the system tray that says when updates are available, checks for updates by itself and a start at login.

![gsoft listing Soft's own programs](docs/implemented-proof-images/4.5-window.png)

## Install

```sh
go install github.com/rm4n0s/soft/cmd/soft@latest
soft install github.com/rm4n0s/soft/cmd/gsoft github.com/rm4n0s/soft/cmd/tsoft
```

The first line installs the command line; with it, Soft installs its own desktop app and terminal UI, with their menu entries and Soft's logo. Updates then come with `soft update`, like for any other program.

## Commands

| Command | What it does |
|---|---|
| `soft install [--no-desktop] [--app <name>]... [--all] <path>[@<version>]...` | Build and install a repository's programs (it asks which) or packages, with menu entries for desktop applications |
| `soft update [--check] [<name>...]` | Install what is outdated; `--check` only looks |
| `soft list [--json]` | The installed programs and what the last check found |
| `soft info <name>` | Everything Soft knows of one program, its menu files among it |
| `soft remove <name>...` | Take programs, their menu entries and their icons away |
| `soft open <name>` | Start an installed program; one without a window opens in a terminal |
| `soft search [--all] [--json] [<words>...]` | Soft's featured repositories, or GitHub's search of `soft-app` repositories (`--all`: all Go ones) |
| `soft github key [set \| remove]` | Store or remove a GitHub token in the keyring (optional: more searches a minute) |
| `soft settings [<key> [<value>]]` | Show or change the settings |
| `soft review [--yes] [--last] <name \| module[@version]>` | Claude reviews a program's or a module's code (asks before it sends) |
| `soft about [--yes] [--last] <name \| module[@version]>` | Claude finds out about a program or a module and its developer |
| `soft key [set \| remove]` | Store or remove your Claude API key in the keyring |
| `soft version` | Print the version |

Flags that every command takes: `--state-dir`, `--data-dir`, `--bin-dir`, `--go`, `--log-level`, `--quiet`. Run `soft --help` for all of them; `tsoft` and `gsoft` take the same folders and `--go`.

[docs/GUIDE.md](docs/GUIDE.md) says how to use each program, reviews and about, the settings and the folders.

## For authors of applications

Put a `soft.toml` at the root of your module to say which of its programs are desktop applications:

```toml
[[app]]
cmd        = "./cmd/viewer"
name       = "Viewer"
comment    = "Looks at pictures"
categories = ["Graphics", "Viewer"]
icons      = ["packaging/icons/viewer-*.png", "packaging/viewer.svg"]
```

Set `terminal = true` on an `[[app]]` that runs in a terminal, so that Soft's Open starts it in one; a program without an `[[app]]` is taken for a command-line program.

Without one, Soft reads `packaging/<program>.desktop` and the icons beside it. [docs/GUIDE.md](docs/GUIDE.md) has every key and rule.

Give your repository the topic `soft-app` on GitHub, so that Discover finds it.

## Security

Soft treats every module as written by a stranger: a module never chooses what is run or where a file goes, everything it reads is bounded, and no text of a module, or of GitHub's answers, reaches your terminal or a menu entry unchecked. Soft opens no web address. Your GitHub token stays in the keyring, as your Claude key does, and goes to `api.github.com` only. [docs/SECURITY.md](docs/SECURITY.md) has each rule and the tests that prove it.

## License

MIT, see [LICENSE](LICENSE).
