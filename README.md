# Soft

Soft installs and updates applications written in Go. It does what `go install` does, and one thing more: an application with a window also goes into your desktop's menu, with its name and its logo.

```sh
soft install github.com/someone/viewer/cmd/viewer@latest
soft update
soft remove viewer
```

- Programs are built by your own Go command, exactly like `go install`, and go where `go install` puts them (`GOBIN`, else `~/go/bin`). Soft downloads nothing by itself: your proxy and checksum settings apply.
- An application whose module says it is a desktop application gets a menu entry in `~/.local/share/applications` and its icons in the icon theme under `~/.local/share/icons`, so it shows up in GNOME, KDE Plasma, Xfce and the launchers of Sway and Hyprland.
- Soft remembers what it installed and the version you asked for (`latest`, `v1`, a branch), and `soft update` asks the Go command what that means now. An exact version such as `@v1.4.2` pins a program.
- It needs no root: everything it writes is in your own folders.

Soft runs on Linux and needs Go 1.21 or newer in `PATH`.

## Install

```sh
go install github.com/rm4n0s/soft/cmd/soft@latest
```

## Commands

| Command | What it does |
|---|---|
| `soft install [--no-desktop] <package>[@<version>]...` | Build and install packages, with menu entries for desktop applications |
| `soft update [--check] [<name>...]` | Install what is outdated; `--check` only looks |
| `soft list [--json]` | The installed programs and what the last check found |
| `soft info <name>` | Everything Soft knows of one program, its menu files among it |
| `soft remove <name>...` | Take programs, their menu entries and their icons away |
| `soft settings [<key> [<value>]]` | Show or change the settings |
| `soft version` | Print the version |

Flags that every command takes: `--state-dir`, `--data-dir`, `--bin-dir`, `--go`, `--log-level`, `--quiet`. Run `soft --help` for all of them.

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

Without one, Soft reads `packaging/<program>.desktop` and the icons beside it. [docs/GUIDE.md](docs/GUIDE.md) has every key and rule.

## License

MIT, see [LICENSE](LICENSE).
