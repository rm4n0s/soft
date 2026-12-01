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
- An application whose module says it is a desktop application gets a menu entry in `~/.local/share/applications` and its icons in the icon theme under `~/.local/share/icons`, so it shows up in GNOME, KDE Plasma, Xfce and the launchers of Sway and Hyprland. On macOS it becomes an app bundle in `~/Applications`, with its icon, so Launchpad, Spotlight and the Finder show it.
- Soft remembers what it installed and the version you asked for (`latest`, `v1`, a branch), and `soft update` asks the Go command what that means now. An exact version such as `@v1.4.2` pins a program.
- Give it a repository and pick among its programs: the desktop applications first, with their names and logos, then the command-line programs. A package path works as with `go install`.
- It opens what it installed when you ask, a command-line program in a terminal window.
- Discover lists the applications of the GitHub users and organizations you add as profiles (Soft's author at first), private ones too when a profile has a token, and searches GitHub for more: the repositories with the topic `soft-app`, or all Go repositories. Each result says which desktop applications its `soft.toml` gives, and installs, or is reviewed, from there.
- Soft updates itself like any program it installed (`soft update --self`, or "Update Soft"), and any failure can be copied to the clipboard for a bug report.
- It needs no root: everything it writes is in your own folders.
- An application whose `soft.toml` lists `android` among its platforms also goes onto an Android phone connected by USB: Soft builds it with the application's own Android tool (Glutter's `glutter-android`, or `gomobile`), signs it with your key and installs, updates, opens and removes it there through `adb`.
- On a Mac, an application whose `soft.toml` lists `ios` also goes onto an iPhone or an iPad connected by cable, or onto an iOS Simulator: Soft builds it with Glutter's `glutter-ios`, has Xcode sign it with your own Apple ID (a free one works), and installs, updates, opens and removes it there. An app of a free Apple ID stops opening after 7 days; `soft ios update` renews it.
- When you ask, Claude reviews an installed program's code for vulnerabilities and risky behavior, or finds out about the program and its developer. You choose the model, your API key stays in the desktop's keyring, and Soft says what it will send and asks before anything leaves your computer. In `gsoft` a report opens in its own window, organized by its parts, with its text ready to copy.

Soft runs on Linux and macOS and needs Go 1.21 or newer in `PATH`. Installing on a phone also needs the Android SDK (platform-tools, build-tools, the NDK) and a Java JDK: [docs/GUIDE.md](docs/GUIDE.md#phones-installing-on-android) says what a phone needs. Installing on an iPhone, an iPad or the Simulator needs a Mac with Xcode, an Apple ID added in Xcode, and Developer Mode on the device: [docs/GUIDE.md](docs/GUIDE.md#ios-installing-on-an-iphone-an-ipad-or-the-simulator) says how.

## Three programs

They do the same things over the same list of programs and the same settings; use the one you like, or several at once.

- **`soft`**, the command line, for scripts and for a quick install.
- **`tsoft`**, a terminal UI: the list of your programs, their updates, Discover, your phones and the settings, with keys (`?` shows them all).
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
| `soft update [--check] [--self] [<name>...]` | Install what is outdated; `--check` only looks; `--self` updates Soft's own programs |
| `soft list [--json]` | The installed programs and what the last check found |
| `soft info <name>` | Everything Soft knows of one program, its menu files among it |
| `soft remove <name>...` | Take programs, their menu entries and their icons away |
| `soft open <name>` | Start an installed program; one without a window opens in a terminal |
| `soft search [--all] [--json] [<words>...]` | The `soft-app` repositories of your profiles, or GitHub's search of `soft-app` repositories (`--all`: all Go ones) |
| `soft profile [add [--token] <login> \| edit [--login <new>] [--token \| --no-token] <login> \| remove <login>]` | The GitHub users and organizations Discover lists; a token also lists their private repositories |
| `soft github key [set \| remove]` | Store or remove a GitHub token in the keyring (optional: more searches a minute) |
| `soft android devices` | The phones `adb` sees, and whether each is ready |
| `soft android install [--device <serial>] [--app <name>]... [--all] [--yes] <path>[@<version>]...` | Build an application for the phone, sign it with your key and install it there (asks first) |
| `soft android list [--device <serial>] [--json]` | The apps Soft installed on the phone |
| `soft android update [--device <serial>] [--check] [--yes] [<name>...]` | Install what is outdated on the phone; `--check` only looks |
| `soft android remove [--device <serial>] <name>...` / `soft android open [--device <serial>] <name>` | Take apps off the phone / start one on it |
| `soft android key [export <file> \| import [--replace] <file>]` | Whether your Android signing key is stored; back it up or restore it |
| `soft ios devices` / `soft ios team` | The iPhones, iPads and Simulators Xcode knows, and whether each is ready / the Apple team Soft signs with |
| `soft ios install [--device <name \| udid>] [--app <name>]... [--all] [--yes] <path>[@<version>]...` | Build an application for the device or Simulator, have Xcode sign it and install it there (asks first) |
| `soft ios list [--device <name \| udid>] [--json]` | The apps Soft installed there, and when each one's profile ends |
| `soft ios update [--device <name \| udid>] [--check] [--yes] [<name>...]` | Install what is outdated, and renew what is about to stop opening; `--check` only looks |
| `soft ios remove [--device <name \| udid>] <name>...` / `soft ios open [--device <name \| udid>] <name>` | Take apps off the device / start one on it |
| `soft settings [<key> [<value>]]` | Show or change the settings |
| `soft review [--yes] [--last] <name \| module[@version]>` | Claude reviews a program's or a module's code (asks before it sends) |
| `soft about [--yes] [--last] <name \| module[@version]>` | Claude finds out about a program or a module and its developer |
| `soft key [set \| remove]` | Store or remove your Claude API key in the keyring |
| `soft version` | Print the version |

Flags that every command takes: `--state-dir`, `--data-dir`, `--bin-dir`, `--go`, `--android-sdk`, `--log-level`, `--quiet`. Run `soft --help` for all of them; `tsoft` and `gsoft` take the same folders and `--go`.

[docs/GUIDE.md](docs/GUIDE.md) says how to use each program, phones, reviews and about, the settings and the folders.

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

When an application cannot work without another program of your module, say so with `requires = ["./cmd/viewer-cli"]`: Soft installs that program with the application, and does not remove it while the application is installed.

For an application that also runs on Android phones, add `platforms = ["linux", "macos", "android"]` and an `id` that is its Android application ID (`io.github.someone.viewer`); Soft builds it with `glutter-android` when your `go.mod` requires Glutter, or with `gomobile` when it requires `golang.org/x/mobile`. Add `ios` too, and the same `id` is its bundle identifier: Soft builds a Glutter application with `glutter-ios`.

Without one, Soft reads `packaging/<program>.desktop` and the icons beside it. [docs/GUIDE.md](docs/GUIDE.md) has every key and rule.

Give your repository the topic `soft-app` on GitHub, so that Discover finds it.

## Security

Soft treats every module as written by a stranger: a module never chooses what is run or where a file goes, everything it reads is bounded, and no text of a module, or of GitHub's answers, reaches your terminal or a menu entry unchecked. Soft opens no web address. Your GitHub tokens stay in the keyring, as your Claude key and your Android signing key do, and go to `api.github.com` only; a private module is fetched by git with your own access, never with them. An app for a phone is built by Glutter's or Go's own tool, never by code of the module, and Soft never touches an app on a phone that it did not install there; the same holds on an iPhone, where Soft never sees your Apple ID and Xcode keeps the signing. [docs/SECURITY.md](docs/SECURITY.md) has each rule and the tests that prove it.

## License

MIT, see [LICENSE](LICENSE).
