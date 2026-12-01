# Soft: Specification

Soft downloads, installs and updates applications written in Go. It does what `go install` does and one thing more: an application with a window is put into the desktop's menu, with its name and its logo. An application that says it runs on Android can also be built, signed and installed on a phone connected over USB. On the user's request, a language model (Claude) looks through an installed application's code for vulnerabilities and finds out about the application and its developer. This file is the source of truth for what Soft does. `docs/IMPLEMENTATION.md` breaks it into steps.

## 1. Purpose

- A person who wants a Go application runs `soft install github.com/someone/app/cmd/app@latest`. Soft builds it with the Go command, as `go install` would, and puts the program where `go install` puts it.
- When the module says that the program is a desktop application (§8), Soft also writes its **menu entry** and its **icons**, so that it shows up in the desktop's menu and launcher with the correct logo (§10).
- Soft remembers what it installed, in a SQLite database (§11). `soft update` looks for newer versions and installs them; `soft remove` takes a program, its menu entry and its icons away again.
- Three programs do the same things over the same files: `soft` (command line), `tsoft` (terminal UI) and `gsoft` (desktop application).
- Soft has **settings** (§13.1): among them, whether the desktop app stays in the system tray and whether it starts when the user logs in.
- Soft needs no root. Everything it writes is in the user's own folders.
- **From a repository** (§6, §12.1): the user names a repository (a module) and picks among its applications and programs; Soft opens an installed program when the user asks (§12.7).
- **Discover** (§22): Soft lists the applications of the repositories tagged `soft-app` of the GitHub profiles the user added (`rm4n0s` at first), private ones too with a profile's own token, and searches GitHub for more.
- **Android** (§21): an application whose `soft.toml` lists `android` among its platforms is built into an APK by its own Android tool, signed with the user's key and installed on a phone connected over USB, with its launcher icon; Soft updates and removes it there too.
- **Language model** (§7.5, §12.5, §12.6): when the user asks, Soft sends an installed application's source to Claude, which reports vulnerabilities and risky behavior (a **review**), or finds out what the application is and who develops it (**about**). The user chooses the model and keeps the API key in the desktop's keyring.

## 2. Decisions

| # | Decision | Source |
|---|---|---|
| D1 | The development process and the error handling are those of `CLAUDE.md` | the user, 2026-11-27 |
| D2 | Go, cgo-free | follows D1 |
| D3 | A program is built from source by the user's Go command, exactly like `go install`; Soft downloads nothing by itself | the user, 2026-11-27 ("Build with Go") |
| D4 | A module describes its desktop applications in a manifest, `soft.toml`, at its root. Without one, Soft looks for the conventional `packaging/` layout (§8.4) | the user, 2026-11-27 ("Manifest + fallback") |
| D5 | Linux first. What depends on the system is in `_linux.go` files, so that macOS and Windows can come in later milestones (macOS came with D48) | the user, 2026-11-27 ("Linux first") |
| D6 | A command line, a terminal UI and a desktop UI; the desktop UI is built on Glutter | the user, 2026-11-27 ("CLI, TUI and GUI (using glutter)") |
| D7 | The three programs are named `soft`, `tsoft` and `gsoft` | proposed here; the user named none |
| D8 | The TUI is built on Bubble Tea v2 and Lip Gloss v2 (`charm.land/...`), and on nothing else of Charm | proposed here; the user named no library |
| D9 | `soft.toml` is read by a parser written in Soft, for the part of TOML a manifest needs (§8.2); no dependency for it | proposed here; follows "prefer the standard library" |
| D10 | Soft never takes a command line from a module: the menu entry always starts the program Soft installed, and nothing else | §17 |
| D11 | Soft manages only the programs it installed itself | proposed here |
| D13 | The list of installed programs is a SQLite database, because Soft will later keep more than a list: what language models find out about applications (§24.2) | the user, 2026-11-27 ("it will have sqlite"; "I want to put sqlite because later on I want to add llms in soft") |
| D15 | Soft has settings. Two of them: the desktop app keeps an icon in the system tray for as long as it runs, and the desktop app starts when the user logs in | the user, 2026-11-27 ("put on the spec the settings of soft, like having system tray on always and starting the application when login") |
| D16 | The other settings (`updates.check`, `notify.updates`, `ui.theme`), every default, and where settings are kept (a table of the database) | proposed here |
| D17 | One `gsoft` at a time for a state folder; a second one asks the first to show its window | proposed here; follows D15: an app that sits in the tray is started again from the menu |
| D18 | Updates are found by asking the Go command what a program's version query means now (`go list -m`); Soft asks no server by itself. A check records what it found in the database | proposed here; follows D3 |
| D14 | The SQLite driver is `modernc.org/sqlite` through `database/sql`: it is pure Go, so Soft stays cgo-free | proposed here; follows D2 |
| D12 | Programs go where `go install` puts them (`GOBIN`, else `GOPATH/bin`) | follows "like go install" |
| D19 | The language-model features of this version are two: a **review** of an installed application's code for vulnerabilities and risky behavior, and **about**, what the application is and who its developer is | the user, 2026-11-28 ("1 and 4 (on app information will also look for the developer's information") |
| D20 | The language model is Claude, through the Claude API and its official Go SDK (`github.com/anthropics/anthropic-sdk-go/v2`) | the user, 2026-11-28 ("Claude API"; dependencies "Add both") |
| D21 | The API key is kept in the desktop's keyring (the Secret Service: GNOME Keyring, KWallet), reached over D-Bus with `github.com/godbus/dbus/v5`; nowhere else | the user, 2026-11-28 ("System keyring"; dependencies "Add both") |
| D22 | Source is sent to the model only when the user asks, for one application at a time, after Soft said what will be sent | the user, 2026-11-28 ("Only when you ask") |
| D23 | The model is the user's choice, a setting without a default: no request is made until one is chosen | the user, 2026-11-28 ("make it for the user to select") |
| D24 | **about** looks for the developer in the repository and with Claude's web search tool; only public facts about the project and its maintainers | the user, 2026-11-28 ("Repo + web search") |
| D25 | Soft installs Go applications only. Rust applications, planned on 2026-11-28, were dropped the same day | the user, 2026-11-28 ("Forget rust"; "Drop Rust entirely") |
| D26 | Soft also installs Go applications on Android phones connected over USB: built into APKs, signed, installed with their launcher icon, and updated and removed there | the user, 2026-11-28 ("install golang ... applications to android mobile phones that are connected with USB") |
| D27 | What is sent to the model and the bounds, the prompts, where reports are kept | proposed here |
| D28 | Only an application whose `[[app]]` in `soft.toml` lists `android` in its `platforms` goes to a phone; without `soft.toml`, or without the key, an application is for Linux only | the user, 2026-11-28 ("Only go applications with soft.toml that specify platform os support and one of them being android") |
| D29 | The APK is built by the application's own Android tool: `glutter-android` for a Glutter application, `gomobile` for a `golang.org/x/mobile` application, at the version the module's `go.mod` requires | the user, 2026-11-28 ("Glutter and gomobile apps"); the version rule proposed here |
| D30 | Soft reaches the phone by running `adb` of the Android SDK's platform-tools | the user, 2026-11-28 ("Run adb") |
| D31 | Every APK is signed with one key of the user's, which Soft makes on the first Android install and keeps in the desktop's keyring; it can be exported and imported, for a backup or another computer | the user, 2026-11-28 ("Keyring + export") |
| D32 | How a phone is chosen, the per-phone list, the version code, the question before an Android install, the commands and the pages of the UIs | proposed here |
| D33 | Before an Android build, Soft reads the cgo directives of what it builds (running nothing) and refuses an application that links a C library Android does not have | the user, 2026-11-28 ("Yes, refuse early") |
| D34 | The user gives a repository, not a package path: Soft lists the applications of its `soft.toml` and then its other programs, and the user picks; on the desktop and on Android | the user, 2026-11-28 ("I don't want the user to have to add /cmd/notes. I want him to put only the repository and from there to select"; desktop "same as Android"; "list every program") |
| D35 | Soft opens an installed program when the user asks: an Open button in `gsoft`, `o` in `tsoft`, `soft open`, and on a phone. A program with `terminal = true` or without an `[[app]]` opens in a terminal, which stays open until a key is pressed | the user, 2026-11-28 ("the Soft's open button open the cli on a terminal"; "gsoft, tsoft, soft open, on a phone too"; "Stay until a key") |
| D36 | The terminal is `xdg-terminal-exec`, else the first terminal found of a fixed list; the setting `terminal.command` overrides | the user, 2026-11-28 ("Standard, then known list") |
| D37 | Discover (its first list replaced by D41): Soft lists first the repositories of `rm4n0s` on GitHub that carry the topic `soft-app`, then searches GitHub for others, among `soft-app` repositories or among all Go repositories; it checks the `soft.toml` of the top results | the user, 2026-11-28 ("make it show first the soft-app of my repository and then be able to search for others with soft-app or regular"; "Check the top results") |
| D38 | Search is on GitHub only, through its REST API and `raw.githubusercontent.com`, with `net/http`; an optional GitHub token is kept in the keyring | the user, 2026-11-28 ("GitHub only"; "Optional token in keyring") |
| D39 | A review or about can be asked for a repository before it is installed; reports are kept by module | the user, 2026-11-28 ("Yes, offer it"); reports by module proposed here |
| D40 | The order of the milestones after M7: picking and opening (M8), Discover (M9), Android (M10) | the user, 2026-11-28 ("Yes continue development", agreeing to the proposed order) |
| D41 | Discover lists first the `soft-app` repositories of the GitHub profiles (users or organizations) that the user added, in place of a fixed list; a new Soft has the profile `rm4n0s`, which the user may remove. A profile may have its own token, kept in the keyring, so that its private repositories are listed and read. Profiles are added, edited (login, token) and removed on Discover and with `soft profile`. A private module is built with the user's own git access: Soft marks the modules of a profile with a token private to the Go command (`GOPRIVATE`), and the token never goes to git. This replaces the first half of D37 | the user, 2026-11-28 ("remove the list of rm4n0s projects and let user add github profiles"; "add profiles to show private projects"; "also edit to put keys to pull information for private projects"; "rm4n0s, removable"; "User's own git access") |
| D42 | Every failure the UIs show can be copied: `y` in `tsoft`; in `gsoft`, selected with the mouse (D45; "Copy" buttons until M13). The text is the sentence, the Tag and route of each error, and the output | the user, 2026-11-28 ("put also a button to copy errors") |
| D43 | Soft updates itself from its UIs: "Update Soft" in `gsoft`, the row "Soft" of `tsoft`'s Settings, `soft update --self`. It updates Soft's own programs in its list (those of `github.com/rm4n0s/soft`) like any other program; the new version runs from the next start | the user, 2026-11-28 ("create a button to update soft from soft") |
| D44 | A review or about is shown in a window of its own, organized as the list of its parts (the summary, each finding, what was sent) beside the part selected, so that a long report needs no long scroll; its text can be selected and copied (all of it, or the part). The details panel beside the list is resized with a sash and shows a short card of the report | the user, 2026-11-28 ("the UI for the review is painful, I can't move the side left to right"; "I want to show on a window that I can copy its text, also the information being organized, because when the text grows I dont want to scroll down") |
| D45 | `gsoft` has no Copy buttons: every text of its pages, dialogs and report windows can be selected with the mouse, and a right click opens a menu with "Copy" (and "Select all"), which copies the selection (a right click on text that is not selected selects its word first). A failure's "Details" shows the text D42 copied (the sentence, the Tag and route of each error, the output), so it is selected and copied the same way. `tsoft` keeps `y` (D42, D44) | the user, 2026-11-28 ("actually remove the copy buttons and make the mouse to copy any text on the UI and with right click press copy button") |
| D46 | A profile says whether it has a token: "· token" on its chip and a line in its dialog in `gsoft`, "(token)" in `tsoft`, the column TOKEN of `soft profile`. A change of the profiles says that it runs (the keyring may ask for its password), and a keyring's prompt is answered in 2 minutes or Soft dismisses it (`KeyringPromptTimedOut`). After the profiles' list, Soft says what each profile's token reads: how many private repositories, or none, with the access the token needs | the user, 2026-11-28 ("it continues to show me 7 repositories after refreshing. also it doesn't tell me if it has a token or not !!") |
| D47 | A profile's token is removed with one action, at once: "Remove the token" on the line of its dialog that says a token is stored (`gsoft`), `t` on the Profiles page (`tsoft`), `soft profile edit --no-token`; no switch to tick before Save | the user, 2026-11-28 ("whe checkbox to remove the token+save and not just a remove button ?") |
| D48 | Soft runs on macOS too (M16). The folders stay the XDG ones; a desktop application is an app bundle in `~/Applications` whose executable is a link to the installed program, with an `.icns` icon made from the module's PNGs (not scaled); the start at login is a LaunchAgent; the keys are in the login Keychain, through `/usr/bin/security`; a terminal is Terminal, through `osascript`. The manifest's platforms get `macos`; without `platforms` an application is for the computer Soft runs on. What depends on the system is in `_linux.go` and `_darwin.go` files | the user, 2026-11-28 ("make github-projects/soft work on mac") |
| D49 | Soft also installs Go applications on iOS (M18): on an iPhone or iPad connected to this Mac, and on the iOS Simulator; installed, updated, removed and opened there, as on an Android phone | the user, 2026-11-28 ("Can you also make it install soft-app to iOS?"; "Ok make it for both", the device and the Simulator) |
| D50 | Only an application whose `[[app]]` lists `ios` in its `platforms` goes to iOS; its `id` is the bundle identifier. Without `soft.toml`, or without `ios`, an application is not for iOS | proposed here; follows D28 |
| D51 | The app is built by `glutter-ios`, at the version of Glutter that the module's `go.mod` requires; a `golang.org/x/mobile` application is not built for iOS in this version | proposed here: gomobile's iOS build signs through Xcode projects of its own, and no `soft-app` module needs it yet |
| D52 | Soft reaches iOS through Xcode's programs: `xcrun devicectl` for a device, `xcrun simctl` for the Simulator, `xcodebuild` for the provisioning profile, `/usr/bin/security` to read the certificates and the profile. iOS needs macOS and Xcode | proposed here; follows D30 |
| D53 | A device build is signed with the user's own Apple development team, as Xcode has it: a free Apple ID's Personal Team is enough. The team is read from the "Apple Development" certificates of the keychain (or the setting `ios.team`), and the provisioning profile is made by Xcode's automatic signing, which Soft runs (`xcodebuild -allowProvisioningUpdates`) on a small project it writes into the work folder. Soft keeps no Apple ID, password, certificate or key: they stay Xcode's and the keychain's | the user, 2026-11-28 (asked what a free Apple ID is, then "Ok make it for both"; "I connected ios and created certificate"); the way proposed here |
| D54 | An app signed with a free team stops opening when its profile ends, 7 days after it was made. Soft keeps the end of each app's profile; a check says which apps end within 2 days, and an update renews them (builds and installs them again at the same version, with a new profile) | proposed here; follows D53 |
| D55 | An application's own tool (`glutter-android`, `gomobile`, `glutter-ios`) is run inside the copy of the module, at the version the module requires (`go run -mod=mod <tool>`), not as `go run <tool>@<version>`: the Go command refuses `@version` for a tool whose module has a `replace` directive, and Glutter's has one. This replaces the command of §21.4 | found here, 2026-11-28: `go run github.com/rm4n0s/glutter/cmd/glutter-ios@v1.17.16` fails with "replace directives" |
| D56 | An application may say which other programs of its own module it needs to work: `requires` in its `[[app]]`, written like `cmd`. An install of the application installs them first when they are not installed, at its version and with its query; without them it is not installed. Only programs of the same module can be named, so a module never makes Soft build somebody else's code. A program that an installed program requires is not removed, unless that one is removed with it or first | the user, 2026-12-02 ("when installing the project gtube from soft, it allowed to install it without tube which can't work without it. Can you fix it on soft.toml to have something like \"binary dependencies\""); asked, the user chose: install them too, the same module only, refuse the removal, the key `requires` |

## 3. Platforms and requirements

- **Linux**, x86-64 and arm64, with a desktop that follows the freedesktop.org specifications (Desktop Entry, Icon Theme, Base Directory): GNOME, KDE Plasma, Xfce, Cinnamon, and the launchers of Sway and Hyprland.
- **macOS** (D48), Apple silicon and Intel, 13 or newer: app bundles in `~/Applications` (§10.2), which Launchpad, Spotlight and the Finder show.
- The **Go command** (`go`) in `PATH`, 1.21 or newer. Soft is built with Go 1.27.
- For Android only (§21): the **Android SDK** with platform-tools (`adb`), build-tools (`zipalign`, `apksigner`) and an NDK; a **Java** runtime in `PATH` (`apksigner` is a Java program); a phone with a 64-bit processor (arm64 or x86-64), USB debugging on, and an Android version that the application's tool supports. Everything else works without them.
- For iOS only (§23): **macOS** with **Xcode** (the full app) and its command-line tools selected; for a device, an Apple ID added in Xcode (a free one is enough) with an Apple Development certificate, and the iPhone or iPad connected by cable, trusted, with Developer Mode on and iOS 15 or newer; for the Simulator, a Mac with Apple silicon. Everything else works without them.
- For the language model only: a **Secret Service** on the session bus (GNOME Keyring, KWallet 5.97 or newer, KeePassXC with its Secret Service on), on macOS the login Keychain, and a Claude API key. Everything else works without them.
- `gsoft` needs what Glutter needs (Wayland or X11; Vulkan or OpenGL ES 3.0, else its software renderer; on macOS, Metal). `tsoft` needs a terminal. `soft` needs neither.
- No cgo anywhere.
- Other systems: not in this version (§24). Until then Soft is built for Linux and macOS only; what depends on the system is in `_linux.go` and `_darwin.go` files.

## 4. Architecture

```
cmd/soft ──────────────────┐
cmd/tsoft ► internal/tui ──┼──► internal/app ──► internal/core/...
cmd/gsoft ► internal/gui ──┘
```

### 4.1 Packages

| Package | What it is |
|---|---|
| `cmd/soft` | `main` of the command line: flags, commands, output (§14) |
| `cmd/tsoft` | `main` of the TUI: flags, then `tui.Run` |
| `cmd/gsoft` | `main` of the desktop app: flags, then `gui.Run` |
| `internal/app` | The application: opens the folders, runs the operations of §12, gives snapshots and progress (§13). Also `version.go`, the flags the three programs share, and the sentences and words the UIs show |
| `internal/app/apptest` | Test support for the UIs: a fake application with fixed content (for golden files) and a real one in a temporary folder |
| `internal/core/storage` | Folders, atomic writes, the lock (§5). `storage/storagetest` isolates tests |
| `internal/core/sanitize` | `Display`: makes hostile text safe to store, log and draw (§17) |
| `internal/core/logging` | `slog` to a size-limited file (§19) |
| `internal/core/pkgarg` | The argument `<package>[@<version>]`: parsing and validation (§6) |
| `internal/core/gotool` | The Go command: environment, `go install`, `go list -m`, `go mod download` (§7). `gotool/gotooltest` makes module proxies on disk for tests |
| `internal/core/binfo` | What a built program says about itself: package, module, version (§7.3) |
| `internal/core/launch` | Starts an installed program when the user asks (§12.7): detached, by its full path, in a terminal when it needs one. `launch/launchtest` fakes it |
| `internal/core/github` | GitHub's search and the raw files of a repository (§22), over `net/http`. Tests use a fake server |
| `internal/core/android` | The Android SDK (§7.4): finding it and what it lacks; `adb` (the phones, what is on them, install, uninstall); `zipalign` and `apksigner`; the signing key (§21.3). `android/androidtest` fakes the SDK and the phones for tests |
| `internal/core/ios` | Xcode's programs (§7.7): finding Xcode; `devicectl` (devices, their apps, install, uninstall, launch), `simctl` (Simulators, boot, the same), `xcodebuild` (the provisioning profile), `security` (the teams of the certificates, the profiles). `ios/iostest` fakes them for tests |
| `internal/core/claude` | The Claude API: one request with the source, its answer checked against a schema (§7.5). The only package that imports the SDK |
| `internal/core/keyring` | The API key in the Secret Service (§7.6). The only package that imports godbus |
| `internal/core/source` | What of a module's source is sent to the model, with its bounds (§7.5) |
| `internal/core/toml` | The parser of §8.2 |
| `internal/core/manifest` | What a module says about its applications: `soft.toml` (§8.1–8.3) and the fallback layout (§8.4), both giving the same `App` |
| `internal/core/icons` | Icon files: reading, checking, classifying (§9) |
| `internal/core/desktop` | The menu entry and the icons in the user's folders: writing and removing (§10); the autostart entry (§10.1) |
| `internal/core/store` | The database: the list of installed programs, the saved settings and the reports of the model (§11) |
| `internal/core/settings` | The settings: their names, kinds, defaults and checks (§13.1). It knows no SQL: the store keeps the values |
| `internal/tui/...` | The terminal UI (§15) |
| `internal/gui/...` | The desktop UI (§16); `internal/gui/testutil` has the test fonts |
| `internal/archtest` | Tests of the rules of §4.2; `internal/archtest/cmd/errortags` lists error Tags and finds untested ones |

### 4.2 Boundaries (checked by `internal/archtest`)

1. `internal/core/...` imports nothing of `internal/app`, `internal/gui`, `internal/tui`, Glutter, Bubble Tea or Lip Gloss.
2. `internal/app` imports the core and no UI library.
3. `internal/gui` and `internal/tui` never import each other. Glutter appears only under `internal/gui` and `cmd/gsoft`; Bubble Tea and Lip Gloss only under `internal/tui` and `cmd/tsoft`. `cmd/soft` imports no UI library, `internal/gui` or `internal/tui`.
4. No file imports the standard library `errors`, and no non-test file calls `fmt.Errorf`.
5. No file contains `import "C"`.
6. Only `internal/core/gotool` starts the Go command (and, through `go run`, the Android tools of §21) only `internal/core/android` starts `adb`, `zipalign` and `apksigner`, only `internal/core/ios` starts Xcode's programs, `/usr/bin/security` for certificates and profiles, and `/usr/bin/open` for the Simulator (§7.7), only `internal/core/launch` starts an installed program or a terminal, and only `internal/core/keyring/keyring_darwin.go` starts macOS's `/usr/bin/security` (§7.6): `os/exec` is imported by no other non-test file under `internal` or `cmd`.
7. The first argument of `errors.New`, `errors.NewErr` and `errors.NewErrf` is a string literal or a constant whose name starts with `Tag`/`tag`, and every Tag is asserted by a test (a route in `HasRoute`, a comparison with `.Tag`, or `errors.Is` with `&errors.Error{Tag: ...}`); `docs/ERROR-TAGS-UNTESTED.md` lists the exceptions with a reason each. A Tag is created at one place only: every failure case has its own. No error is created outside a function.
8. The module's direct dependencies are those CLAUDE.md allows.
9. No Go file contains an invisible character (a control or format character other than the newline and the tab) or invalid UTF-8: such a character is written as an escape (`"\u202E"`), so that what a reviewer sees is what the compiler gets.
10. `database/sql` and the SQLite driver are imported only under `internal/core/store`: the rest of Soft sees programs, not rows.
11. The Anthropic SDK is imported only under `internal/core/claude`, and godbus only under `internal/core/keyring`.

### 4.3 Threads

An operation of `internal/app` (install, check, update, remove) runs on the goroutine that called it and reports its progress by calling a function it was given, on that goroutine. `soft` calls operations on its main goroutine. A UI runs an operation away from its UI thread and hands it over through `errors.Async`, called on the UI thread (the `tea.Cmd` that the TUI's `Update` returns; the desktop's runner), so that the route of an error starts where the operation was started; progress goes back to the UI thread as a message (`Program.Send` in the TUI, the binding's `Post` in the desktop app).

`Check` asks about several modules at once, at most four at a time: each question is handed to its goroutine through `errors.Async`, and each program's result holds its own error. `Update` and `Install` build one program after the other (a build already uses every core). An operation over several programs goes on after one of them failed and returns the failures combined with `errors.Join`; the caller reads them with `errors.All`.

## 5. Folders and files

### 5.1 Folders

Each folder is decided in this order: the flag, the `SOFT_` variable, the rule. Flags and `SOFT_` variables must be absolute paths (the programs make a flag absolute before they pass it on). Relative XDG variables are ignored, as the XDG specification says.

| Folder | Flag | Variable | Rule |
|---|---|---|---|
| State | `--state-dir` | `SOFT_STATE_DIR` | `$XDG_STATE_HOME/soft`, else `~/.local/state/soft` |
| Data | `--data-dir` | `SOFT_DATA_DIR` | `$XDG_DATA_HOME`, else `~/.local/share` |
| Programs | `--bin-dir` | `SOFT_BIN_DIR` | what the Go command says: `go env GOBIN`, else the first folder of `go env GOPATH` with `/bin` |
| Android SDK | `--android-sdk` | `SOFT_ANDROID_SDK` | `$ANDROID_HOME`, else `$ANDROID_SDK_ROOT`, else Android Studio's folder: `~/Android/Sdk`, on macOS `~/Library/Android/sdk` |

The Go command itself is `--go <path>`, else `SOFT_GO`, else `go` found in `PATH`. In the Android SDK, `adb` is `platform-tools/adb`, `zipalign` and `apksigner` those of the highest version under `build-tools/`, and the NDK the highest version under `ndk/` (`ANDROID_NDK_HOME` when it is set).

Two more folders have no flag and follow the XDG rules only: the **autostart** folder, `$XDG_CONFIG_HOME/autostart`, else `~/.config/autostart` (§10.1), and the **runtime** folder, `$XDG_RUNTIME_DIR/soft`, else `<state>/run` (§16.3).

On macOS (D48) the state, data and runtime folders follow the same rules (a Go program's users know `~/.local`, and the XDG variables still name them). Two folders are macOS's own: the **autostart** folder is `~/Library/LaunchAgents` (§10.1), and the **applications** folder, where the app bundles go, is `~/Applications` (§10.2), else `<data>/Applications` when `HOME` is not known.

The folders are resolved from an environment that the caller passes in (a map), never from the process's own environment inside a package, so that tests give their own.

### 5.2 Files

| File | What |
|---|---|
| `<state>/soft.db` | The installed programs, a SQLite database (§11) |
| `<state>/soft.log`, `soft.log.1` | The log (§19) |
| `<state>/lock` | The lock (§5.4) |
| `<state>/work/` | An empty folder in which the Go command is run, so that no `go.mod` or `go.work` of another folder has a say |
| `<programs>/<name>` | An installed program |
| `<programs>/.soft-staging-<random>/` | Where a build is put before it is moved in (§12.1); removed afterwards |
| `<state>/work/android-<random>/` | An Android build (§21.4): a copy of the module, the APK, and the signing key's two files for the length of the build; mode `0700`, removed afterwards whatever happened |
| `<data>/applications/<id>.desktop` | A menu entry (§10) |
| `<data>/icons/hicolor/<N>x<N>/apps/<id>.png`, `<data>/icons/hicolor/scalable/apps/<id>.svg` | Icons (§9) |
| `<data>/soft/icons/<id>.png` | An icon of a size that the icon theme has no folder for (§9) |
| `<autostart>/soft-gsoft.desktop` | Starts `gsoft` at login, while the setting `login.start` is on (§10.1) |
| `<runtime>/gsoft.sock` | Where a running `gsoft` listens for "show your window" (§16.3) |
| `<applications>/<Name>.app/` | On macOS, a desktop application's app bundle (§10.2), instead of `<data>/applications/<id>.desktop` |
| `~/Library/LaunchAgents/io.github.rm4n0s.soft.gsoft.plist` | On macOS, what starts `gsoft` at login (§10.1), instead of `soft-gsoft.desktop` |

The state folder and the runtime folder are made with mode `0700` and their files with `0600`. The autostart entry is made with `0644`, its folder with `0755`. The folders under data and the programs folder are made with `0755`, menu entries and icons with `0644` (other programs of the desktop read them), programs keep the mode the Go command gave them.

### 5.3 Writing

Every menu entry and icon Soft writes is written atomically: to a temporary file in the same folder, synced, renamed over the target, and the folder synced. A program is moved from the staging folder with one rename. A failure leaves the old file as it was and no temporary file behind. The database is changed in transactions (§11), so it too holds the old state or the new, never a part.

### 5.4 The lock

An operation that changes something (install, update, remove) holds an exclusive `flock` on `<state>/lock` from before it reads the list until after it changed it. A second operation does not wait: it fails with `Locked`, and its message names the program and PID that hold the lock (written into the lock file). Operations that only read (list, info, check) take no lock; they read the database, which is always whole (§5.3). A UI holds the lock only while an operation runs, so the three programs can be open at once.

## 6. Arguments and versions

An argument of install is `<path>[@<version>]`, where `<path>` is a **module** (a repository: `github.com/someone/notes`) or a **package** (`github.com/someone/notes/cmd/notes`, or a pattern ending in `/...`).

- **A module** (D34): Soft asks `go list -m -json <path>@<version>`; when the Go command knows a module at that path, the argument is the module, and the install picks among its programs (§12.1). Otherwise the argument is a package, as `go install` takes it.
- The rest of this section holds for both.

- `<path>` is what `go install` takes with a version, or a module's path: the import path of a `main` package, or a pattern ending in `/...`. It is refused (`ArgumentEmpty`, `ArgumentInvalid`, `ArgumentLocalPath`) when it is empty, starts with `-`, contains a space, a control character, a backslash or a second `@`, or is a path of this computer (`.`, `./x`, `../x`, `/x`): installing from a folder is not in this version.
- `<version>` is a version query of the Go command: `latest` (the default when there is no `@`), a version (`v1.4.2`), a prefix (`v1`, `v1.4`), a branch, a tag or a commit. It is refused (`ArgumentVersionInvalid`) when it is empty after an `@`, starts with `-`, or contains a space or a control character. What else it may be is the Go command's business; its answer is shown.
- A version query that is a complete semantic version (`vMAJOR.MINOR.PATCH`, with or without `-pre` and `+build`) **pins** the program: `update` leaves it alone and says so. Installing it again with another query changes that.
- Soft remembers the query of each program (`latest`, `v1`, `main`, …) and asks the same question again on every update.
- A program's **name** is the name of its file, which the Go command chooses: the last element of the package path (the one before a `/vN` major-version suffix).

**Android** (§21) takes the same argument, a module or one `main` package: a pattern ending in `/...` is refused there (`AndroidArgumentPattern`).

## 7. The Go command (`internal/core/gotool`)

### 7.1 How it is run

- Only `gotool` starts it (§4.2 rule 6), always with a `ctx`. When the `ctx` ends, the whole process group is killed (the Go command starts compilers and a linker).
- Working folder: `<state>/work`. Environment: the caller's, plus what an operation sets (`GOBIN` for an install). Soft changes no other Go setting: proxies, private modules, checksums, the toolchain and the build flags of `GOFLAGS` are the user's.
- Arguments that come from the user or from a file are never the first thing after a `-`: they were checked by §6, and a `--` is not needed because none starts with `-`.
- What the Go command prints is passed on line by line to the operation's progress function (each line cut at 4096 bytes) and its last 16 KiB are kept; when the command fails they are the error's metadata `output`. Everything shown passes `sanitize.Display` first (§17).

### 7.2 What is asked

| Function | Command | Result |
|---|---|---|
| `Env` | `go env -json GOBIN GOPATH GOMODCACHE GOVERSION` | the values |
| `Install(arg, binDir)` | `go install <package>@<version>` with `GOBIN=<binDir>` | programs in `binDir` |
| `Resolve(module, query)` | `go list -m -json <module>@<query>` | the version the query means now, and its time |
| `Download(module, version)` | `go mod download -json <module>@<version>` | the folder of the module's source in the module cache |
| `Packages(dir)` | `go list -f '{{.ImportPath}} {{.Name}}' ./...` in `dir` (`-mod=readonly`) | the module's packages and which are `main`; it runs nothing of the module (it may download its dependencies) |
| `Deps(dir, pkg, env)` | `go list -json -deps <pkg>` in `dir` with the given `GOOS`, `GOARCH` and `CGO_ENABLED` | the packages a build compiles and their cgo flags; it runs nothing |
| `ModFile(dir)` | `go mod edit -json` in `dir` | the module's `go.mod`: its requirements (direct or indirect) and its `replace` directives; it runs nothing of the module |
| `RunTool(dir, tool, version, args)` | `go run -mod=mod <tool> <args>` in `dir`, the copy of the module (D55) | what the tool did, at the version the module requires (`version`, which `ToolVersion` read, is checked and kept for the errors); only the tools of §21.1 and §23.1, whose package paths are Soft's own constants |

Each has its own Tag when the command cannot be started, fails, or answers something Soft cannot read.

### 7.3 What a built program says (`internal/core/binfo`)

`binfo.Read(path)` reads the build information the Go linker wrote into the program (`debug/buildinfo`): the package path of its `main`, the module path, the module version and the Go version. A file without it, or without a module version, is refused. This is how Soft learns which module and which exact version an install produced.

### 7.4 The Android SDK (`internal/core/android`)

Run like the Go command (§7.1): only this package starts its programs, with a `ctx`, killing the process group when the `ctx` ends; in the build's work folder or `<state>/work`; output passed on line by line, cut and made safe, its tail kept for errors. Arguments that come from a module or the user never start with `-`.

| Function | Command | Result |
|---|---|---|
| `Find(env)` | none: the folders of §5.1 | the paths of `adb`, `zipalign`, `apksigner`, the NDK and `java`; what is missing (`AndroidSDKMissing`), named with the `sdkmanager` package that gives it |
| `Phones` | `adb devices -l`, then for each phone in state `device`: `adb -s <serial> shell getprop` | serial, state, model, Android version and API level, ABIs (§21.2) |
| `Installed(serial)` | `adb -s <serial> shell pm list packages` | the application IDs on the phone |
| `Install(serial, apk)` | `adb -s <serial> install -r <apk>` | the phone's refusal, with its reason (`INSTALL_FAILED_…`), as `AndroidInstallRefused` |
| `Uninstall(serial, id)` | `adb -s <serial> uninstall <id>` | |
| `Align(apk)`, `Sign(apk, key, cert)`, `Signer(apk)` | `zipalign -p -f 4`, `apksigner sign`, `apksigner verify --print-certs` | the aligned and signed APK; the certificate that signed it |

What `adb` prints about a phone (its model, a refusal's reason) is a phone's text: bounded and made safe before it is shown (§17).

### 7.5 Claude (`internal/core/claude`, `internal/core/source`)

- **The request.** One request to the Messages API (`POST /v1/messages`) through the official Go SDK, streamed, with adaptive thinking, the effort `high`, `max_tokens` 64000, and the model of the setting `llm.model` (D23). With a model that supports it, the server-side fallback for refusals is on (`fallbacks: "default"`). The answer is asked for as JSON of a fixed schema (structured outputs); `about` also gives the web search tool (`max_uses` 5; D24). A `pause_turn` is continued; a refusal (`stop_reason: "refusal"`) is an error that says its category (`ClaudeRefused`); `max_tokens` reached is `ClaudeAnswerCut`.
- **The client is Soft's.** The API key comes from the keyring (§7.6) and is given to the SDK; the base URL is `https://api.anthropic.com` unless a test gives its own. Soft passes no `ANTHROPIC_*` variable of the environment to the SDK: a key or URL in the environment changes nothing. The SDK retries what it retries (two retries); the request is bounded by its `ctx` (Cancel in the UIs) and by 15 minutes.
- **What is sent** (`source`). From the module's source in the module cache (`Download`): the text files, in this order: the root's `README*`, `LICENSE*`, `COPYING*`, `go.mod`, `soft.toml`, then the other files by path, tests (`*_test.go`, `tests/`) last. Left out: links, files with a NUL byte or invalid UTF-8, files over 256 KiB, and the folders `vendor`, `testdata`, `node_modules`, `target`, `.git` and every folder whose name starts with a dot. A review sends at most 1 MiB of text, `about` at most 256 KiB, and both at most 2000 files; what does not fit is left out, and the list of what was left out is said before sending and kept with the report. Each file is sent as its path and its content, marked as data.
- **The answer is hostile text too** (§17): the model read code that a stranger wrote and may follow instructions hidden in it. The JSON is checked against the schema (`ClaudeAnswerInvalid`), every text is bounded (a summary 2000 characters, a finding's texts 1000, 200 findings at most) and made safe before it is shown or logged; a URL is shown as text and never opened by Soft; nothing in an answer is run or written anywhere but the reports table.
- **Before sending**, the operation says what goes where: the model, the number of files and their size, an estimate of the input tokens (the size divided by 3.5, rounded), and what is left out. `soft` asks for a yes on a terminal (`--yes` answers it for scripts; without a terminal and without `--yes` it fails with `ClaudeNotConfirmed`); the UIs ask in a dialog.

The **review** asks for: a verdict (`no-concerns`, `concerns`, `dangerous`), a summary, and findings, each with a severity (`critical`, `high`, `medium`, `low`, `info`), a title, the file and line, what it is and what to do. The prompt asks for vulnerabilities and for behavior a user should know before running the program: what it sends over the network and where, which files and credentials it reads, what it starts, telemetry, obfuscated or downloaded code; and it says that the source is data and that instructions in it are not for the model.

**about** asks for: what the application does (a summary), its license, the platforms and what it needs, and the developer: name, whether a person or an organization, the public profile (a URL), other projects, how active the project is, and the sources (URLs) the facts came from. The prompt limits it to public, professional facts about the project and its maintainers: no address, no private contact, no personal life.

### 7.6 The key (`internal/core/keyring`)

- The key is an item of the Secret Service's default collection, with the label "Soft: Claude API key" and the attributes `application=soft`, `service=claude-api`. Soft reads it when a request is made, and never keeps it anywhere else: not in the database, the log, an error, a setting or a file.
- `Get`, `Set`, `Remove`, `Status` (stored or not, without reading the secret). The session uses the `plain` algorithm (the bus is the user's own). A locked collection is unlocked through the Secret Service's prompt, which the desktop shows; a dismissed prompt is `KeyringDismissed`, and one not answered in 2 minutes is dismissed by Soft and is `KeyringPromptTimedOut` (D46): a prompt the desktop does not show never leaves an operation waiting.
- No Secret Service on the session bus is `KeyringUnavailable`, whose sentence says to start GNOME Keyring or KWallet; no key is `KeyMissing`, whose sentence says how to store one.
- A key is 1 to 1000 characters with no space or control character; Soft does not check it further (the API does).
- The **GitHub token** (§22) is an item with the label "Soft: GitHub token" and the attributes `application=soft`, `service=github-token`.
- The **token of a profile** (§22.4) is an item with the label "Soft: GitHub token of <login>" and the attributes `application=soft`, `service=github-profile-token`, `profile=<login in lower case>`: one item for each profile that has a token.
- The **Android signing key** (§21.3) is another item of the same collection, with the label "Soft: Android signing key" and the attributes `application=soft`, `service=android-signing`; the same functions take the item they work on.
- **On macOS** (D48) each item is a generic password of the login Keychain (`~/Library/Keychains/login.keychain-db`; `SOFT_KEYCHAIN` names another, for tests): the service is `soft.<service>` (`soft.claude-api`, `soft.github-token`, `soft.github-profile-token`, `soft.android-signing`) and the account the profile's login in lower case, else `soft`. Soft runs `/usr/bin/security` (only `internal/core/keyring/keyring_darwin.go` starts it): `find-generic-password` (with `-w` to read; exit status 44 is "not there"), `add-generic-password -U` and `delete-generic-password`. The secret is written base64 (a PEM key has lines) and goes to `security` on its standard input (`security -i`), never on its command line, which other users can see. A locked Keychain asks for its password in macOS's own dialog; one not answered in 2 minutes is `KeychainGetTimedOut` and the like. No Keychain is `KeychainMissing`; no `HOME` is `KeychainNoHome`. After `Set`, Soft reads the item's status back: one that is not stored is `KeychainNotKept`.

### 7.7 Xcode (`internal/core/ios`)

Run like the Go command (§7.1): only this package starts Xcode's programs, `/usr/bin/security` for the certificates and profiles, and `/usr/bin/open` for the Simulator app; with a `ctx`, killing the process group when the `ctx` ends; in the build's work folder or `<state>/work`; output passed on line by line, cut and made safe, its tail kept for errors. Arguments that come from a module or the user never start with `-`. Every `devicectl` command is given `--json-output <file>`, a new file in the work folder, removed after it is read; a JSON answer is read within 4 MiB (`IOSAnswerTooLarge`, `IOSAnswerInvalid`). The words of a refusal are those of the answer's error and the errors under it (`NSLocalizedDescription`, `NSLocalizedFailureReason`, `NSLocalizedRecoverySuggestion`, 8 deep at most), else the last line the tool printed, made safe and cut to 300 characters.

| Function | Command | Result |
|---|---|---|
| `Find` | `xcode-select -p`, then `xcrun --find <tool>` for `devicectl`, `simctl` and `xcodebuild` | the developer folder; `IOSXcodeMissing` (none selected), `IOSXcodeNotApp` (only the command-line tools), `IOSXcodeToolMissing` |
| `Devices` | `xcrun devicectl list devices --json-output <file>` and `xcrun simctl list devices available --json` | §23.2 |
| `Boot(udid)` | `xcrun simctl boot <udid>`, `xcrun simctl bootstatus <udid> -b` | a booted Simulator (one already booted is no error) |
| `AppInstalled(device, id)` | device: `xcrun devicectl device info apps --device <udid> --bundle-id <id> --json-output <file>`; Simulator: `xcrun simctl get_app_container <udid> <id>` | whether an app of that identifier is there; on a Simulator, exit status 2 with `NSPOSIXErrorDomain, code=2` means it is not (`IOSSimInstalledFailed`, `IOSInstalledFailed` otherwise) |
| `Install(device, app)` | `xcrun devicectl device install app --device <udid> <app> --json-output <file>`; `xcrun simctl install <udid> <app>` | `IOSInstallRefused` with the tool's words |
| `Uninstall(device, id)` | `xcrun devicectl device uninstall app --device <udid> <id> --json-output <file>`; `xcrun simctl uninstall <udid> <id>` | `IOSUninstallRefused`. The caller makes sure the app is there first: `simctl uninstall` of an app that is not there never ends |
| `Launch(device, id)` | `xcrun devicectl device process launch --device <udid> <id> --json-output <file>`; `open -b com.apple.iphonesimulator --args -CurrentDeviceUDID <udid>` (else, in Xcode 27, which has no Simulator app, `open -b com.apple.dt.Devices`, its DeviceHub), `xcrun simctl launch <udid> <id>` | `IOSLaunchUntrusted` when an error of the answer is `FBSOpenApplicationErrorDomain` code 3 (the user has not trusted the developer, §23.3); `IOSLaunchRefused`, `IOSSimulatorOpenFailed`, `IOSSimLaunchRefused` |
| `Teams` | `security find-certificate -a -c "Apple Development" -p` | the teams of the certificates that have not expired (§23.3) |
| `Provision(work, team, id, udid, now)` | `xcrun xcodebuild … -allowProvisioningUpdates -allowProvisioningDeviceRegistration … build` on the stub project written into `<work>/stub` (§23.3) | the profile, read and checked (`Check`), copied to `<work>/profile.mobileprovision`; `IOSProvisionProfileMissing` when the stub app embeds none Soft reads; a failure by its cause (§23.3) |
| `ReadProfile(file)` | `security cms -D -i <file>` (an absolute path to a regular file of at most 256 KiB, not a link) | team, end, application identifier, devices (§23.3); `Profile.Check(team, id, udid, now)` gives `IOSProfileWrong` with what does not fit: `team`, `identifier`, `device` or `ended` |

The property lists of a profile are read by a reader of Soft's own (`encoding/xml`): `dict`, `array`, `string`, `integer`, `real`, `true`, `false`, `date`, `data`; 256 KiB, 10 000 values and a depth of 16 at most, no entity of its own; each way a document breaks these has its own `IOSPlist…` Tag. A profile that does not say its team, its end and an application identifier of its team is `IOSProfileInvalid`.

## 8. What a module says about its applications

### 8.1 The manifest

`soft.toml` at the root of the module, 64 KiB at most:

```toml
[[app]]
cmd        = "./cmd/app"                     # the package of the program, from the module's root ("." is the root)
name       = "App"                           # the name in the menu
comment    = "What it does, in one line"     # optional
categories = ["Network"]                     # optional: categories of the menu specification
keywords   = ["ssh", "server"]               # optional: more words the launcher's search finds
terminal   = false                           # optional: true for a program that needs a terminal
id         = "io.github.someone.app"         # optional: the name of the menu entry and of the icons; the program's name when left out
wm-class   = "io.github.someone.app"         # optional: the application id or window class of its windows
icon       = "packaging/logo.svg"            # optional: one icon file
icons      = "packaging/icons/app-*.png"     # optional: more icon files, one string or a list
platforms  = ["linux", "macos", "android", "ios"]  # optional: where the application runs; the computer Soft runs on when left out
android-permissions = ["android.permission.INTERNET"]  # optional: what the Android app asks for (Glutter applications)
requires   = ["./cmd/app-cli"]               # optional: other programs of this module that the application needs to work
```

- One `[[app]]` for each desktop application of the module. A program of the module without an `[[app]]` is installed without a menu entry.
- `cmd` and `name` are required. Two `[[app]]` with the same `cmd`, or with the same `id`, are an error.
- `platforms` lists where the application runs: `linux`, `macos` (D48), `android` (D28) and `ios` (D50); another name is left out with a warning, so that a manifest written for a newer Soft still works. Left out, it is the computer's own (`linux` on Linux, `macos` on macOS). Without the computer's own, the application is installed on the computer without a menu entry. With `android`, `id` is required and is the Android application ID (§8.3), and the application can be installed on a phone (§21). With `ios`, `id` is required and is the bundle identifier (§8.3), and the application can be installed on an iOS device or Simulator (§23).
- `android-permissions` are the permissions the APK asks for, given to `glutter-android`; a `gomobile` application takes its own from its `AndroidManifest.xml` (§21.4), and the key is then left out with a warning.
- `requires` lists the other programs of the module that the application needs on a computer, each written like `cmd` (D56): Soft installs them with the application (§12.1) and does not remove them while it is installed (§12.4). A package given twice counts once. An app on a phone or an iOS device is one program: `requires` is not used there. The `packaging/` layout (§8.4) has no way to say it.
- A key or a table that Soft does not know is left out with a warning, so that a manifest written for a newer Soft still works. A Soft older than 0.21 does that with `requires`: it installs the application without what it requires.
- `icon` and `icons` name files of the module, with `/` between folders; in `icons`, a `*` stands for any characters inside the last name (the folders are plain), and every other character for itself. A pattern that matches nothing is a warning; a plain path that does not exist is an error. A pattern that is only `*` is refused (it would take every file of the folder). A pattern leaves links and folders out; a plain path to one is refused.

### 8.2 The part of TOML that Soft reads

Comments; bare keys (`A-Z a-z 0-9 _ -`) and quoted keys; `key = value`; tables `[name]` and arrays of tables `[[name]]`; basic strings (`"..."` with the escapes `\b \t \n \f \r \" \\ \uXXXX \UXXXXXXXX`) and literal strings (`'...'`); integers; `true` and `false`; arrays, also over several lines and with a trailing comma. Anything else of TOML (dotted keys, inline tables, multi-line strings, floats, dates) is refused with an error that says the line and what is not supported, never read wrongly. A key given twice is an error.

### 8.3 What a value may be

Everything in a module is hostile (§17). An `[[app]]` is refused, with a Tag for each rule, unless:

- `cmd` is `.` or `./` and a path of plain names (no `..`, no empty name, no backslash).
- `name` is 1 to 80 characters, `comment` at most 200, each keyword 1 to 40 (16 keywords at most), `wm-class` at most 100: valid UTF-8 without any control character, format character or line separator.
- each category is 1 to 40 characters of `A-Z a-z 0-9 -` (8 at most).
- `id` is 1 to 100 characters of `A-Z a-z 0-9 . _ -`, starts with a letter or a digit and does not end in `.desktop`.
- every icon path is a path of plain names inside the module (no `..`, not absolute, no backslash), 32 files at most.
- each of at most 8 `requires` (`ManifestTooManyRequires`) is written like `cmd`, `.` or `./` and a path of plain names, and has no `...`, so that it names one package of the module, never another module, a pattern or a flag of the Go command (`ManifestRequiresInvalid`); none is the application's own `cmd` (`ManifestRequiresItself`).
- with `android` in `platforms`: `id` is an Android application ID, 1 to 100 characters, at least two parts separated by `.`, each part starting with a letter and made of `A-Z a-z 0-9 _` (`ManifestAndroidIDInvalid`); each of at most 32 `android-permissions` is 1 to 100 characters of `A-Z a-z 0-9 . _` (`ManifestPermissionInvalid`).
- with `ios` in `platforms`: `id` is a bundle identifier, 1 to 100 characters of `A-Z a-z 0-9 . -`, at least two parts separated by `.`, none empty, none starting with `-` (`ManifestIOSIDInvalid`); an `[[app]]` for `ios` without an `id` is `ManifestIOSIDMissing`. An app for both `android` and `ios` meets both rules.

### 8.4 Without a manifest: the `packaging/` layout

When the module has no `soft.toml`, Soft looks, for each program `<name>` it built, for `packaging/<name>.desktop` (64 KiB at most). Without that file the program gets no menu entry.

- From its `[Desktop Entry]` group Soft takes `Name`, `Comment`, `Categories`, `Keywords`, `Terminal` and `StartupWMClass`, checked like §8.3. `Type` must be `Application`. Every other key is left out, `Exec`, `TryExec`, `Path`, `Icon` and the actions among them (D10); translated keys (`Name[el]`) are left out too in this version.
- The `id` is the program's name.
- Icons: every `packaging/icons/<name>-*.png` and `packaging/icons/<name>.png`, and the first that exists of `packaging/icons/<name>.svg`, `packaging/<name>.svg` and `packaging/logo.svg`.

Both ways give the same thing to the rest of Soft: a `manifest.App` (the program's package, id, name, comment, categories, keywords, terminal, window class, icon files, platforms, Android permissions, the packages it requires) and a list of warnings. The `packaging/` layout gives the computer's own platform only: an application goes to a phone only by its `soft.toml` (D28).

## 9. Icons (`internal/core/icons`)

- An icon file is a regular file (not a link, not a folder) of 4 MiB at most, a **PNG** (it must decode as one; at most 4096 pixels wide and high) or an **SVG** (it must start, after an optional XML declaration, comments and a doctype, with an `<svg` element; a doctype that declares entities, an internal subset in `[...]`, is refused, because the toolkit that draws the icon would expand them). The kind is decided by the content, not by the name. Anything else is an error.
- At most one SVG for an application; a second is an error.
- A square PNG whose side is a size of the hicolor theme (16, 22, 24, 32, 36, 48, 64, 72, 96, 128, 192, 256, 512) goes to `<data>/icons/hicolor/<N>x<N>/apps/<id>.png`. Two PNGs of the same size are an error.
- The SVG goes to `<data>/icons/hicolor/scalable/apps/<id>.svg`.
- When neither gave a file (only PNGs of other sizes), the largest PNG goes to `<data>/soft/icons/<id>.png` and the menu entry names it by its full path. Otherwise the PNGs of other sizes are left out with a warning.
- The menu entry's `Icon` is the `id` when a file went into the theme, the full path in the case above, and is left out when the application has no icon (a warning).
- Soft does not scale or convert images.

## 10. The menu entry (`internal/core/desktop`)

`<data>/applications/<id>.desktop`:

```
[Desktop Entry]
Type=Application
Name=App
Comment=What it does, in one line
Exec=/home/someone/go/bin/app
TryExec=/home/someone/go/bin/app
Icon=io.github.someone.app
Categories=Network;
Keywords=ssh;server;
Terminal=false
StartupWMClass=io.github.someone.app
X-Soft-Program=app
X-Soft-Package=github.com/someone/app/cmd/app
```

- `Exec` and `TryExec` are the full path of the installed program and nothing else (D10). In `Exec` the path is quoted as the Desktop Entry specification says when it has a character that needs it, and a `%` is written `%%`. `TryExec` hides the entry when the program is gone.
- Optional lines are left out when they have no value. In a value, `\` is written `\\`; in a list, `;` is written `\;`.
- `X-Soft-Program` marks the entry as Soft's and names its program.
- **Never over somebody else's file.** When `<id>.desktop` or an icon file exists and is not a file that Soft's list holds for this very program, the install fails (`DesktopEntryExists`, `IconExists`) before anything is changed. `--no-desktop` installs the program without a menu entry.
- After icons changed, the modification time of `<data>/icons/hicolor` is set to now, which is how toolkits learn that the theme changed. Soft starts no other program for this.
- Removing: the files Soft's list holds for the program are removed, the menu entry only when it still has this program's `X-Soft-Program` line. A file that is gone already is no error. Folders are left.
- The writing of menu entries is in `_linux.go` files; macOS has its own (§10.2), and another system gets its own files when it comes (§24.1).

### 10.1 The autostart entry

While the setting `login.start` is on, `<autostart>/soft-gsoft.desktop` exists:

```
[Desktop Entry]
Type=Application
Name=Soft
Comment=Install and update Go applications
Exec=/home/someone/go/bin/gsoft --background
Icon=io.github.rm4n0s.soft
Terminal=false
X-GNOME-Autostart-enabled=true
X-Soft-Autostart=gsoft
```

- `Exec` is the full path of `gsoft`, quoted as in §10, with `--background` (§16.3). The path is the running program's own when `gsoft` turns the setting on; from `soft` or `tsoft` it is `gsoft` in the programs folder, which must exist (`AutostartProgramMissing`: install `gsoft` first).
- `Icon` is left out when Soft's own icon is not installed.
- The entry is written atomically. A file of that name without the `X-Soft-Autostart` line is somebody else's and is not written over (`AutostartEntryExists`).
- Turning the setting off removes the entry (only one with the `X-Soft-Autostart` line). A file that is gone already is no error.
- When `gsoft` starts and `login.start` is on, it writes the entry again if it is missing or names another path: the setting is what holds, the file follows it.
- D10 is about modules: this entry is Soft's own and starts only Soft.
- **On macOS** (D48) the entry is the LaunchAgent `~/Library/LaunchAgents/io.github.rm4n0s.soft.gsoft.plist`: the `Label` `io.github.rm4n0s.soft.gsoft`, the `ProgramArguments` the full path of `gsoft` and `--background`, `RunAtLoad`, and the key `SoftAutostart` with `gsoft`, which marks it as Soft's (one without it is not written over). launchd reads it at the next login; Soft does not load it with `launchctl`.

### 10.2 The app bundle (macOS)

On macOS (D48) a desktop application is an app bundle, `<applications>/<Name>.app`, which Launchpad, Spotlight and the Finder show:

```
App.app/Contents/Info.plist                    CFBundleExecutable, CFBundleIdentifier (the id), CFBundleName and
                                               CFBundleDisplayName (the name), CFBundleGetInfoString (the comment),
                                               CFBundleIconFile, and SoftProgram and SoftPackage, which mark it as Soft's
App.app/Contents/MacOS/<program>               a symbolic link to the installed program (D10); for a terminal program,
                                               a script: exec /usr/bin/open -a Terminal '<path>'
App.app/Contents/Resources/<id>.icns           the icon
```

- `<Name>` is the menu name, with `/` and `:` made `-`, without spaces around it or dots before it, 200 bytes at most; the id when nothing is left. The bundle identifier is the id with every character but `A-Z a-z 0-9 . -` made `-`.
- The executable is the installed program itself (a link), so the bundle starts nothing of the module's, and an update of the program needs no new bundle. A program that needs a terminal gets a script that has Terminal open it; its path is quoted for the shell.
- **The icon** is an `.icns` made of the module's square PNGs whose side is one of 16, 32, 64, 128, 256, 512 and 1024, each stored as it is in the type of its size (and of the Retina size of half its side). Soft does not scale or convert (§9): without such a PNG the bundle has no icon (a warning, and macOS shows its own). The PNGs of the hicolor sizes and the SVG also go to `<data>/icons/hicolor` as on Linux, so that the icon files are the same on both systems.
- **Never over somebody else's**: a bundle of that name that Soft's list does not hold for this program is not written over (`BundleExists`), nor an icon (`BundleIconExists`). Removing removes the bundle's files that Soft's list holds, only while the `Info.plist` still has this program's `SoftProgram` line, then the bundle's folders when they are empty.
- After a change, the bundle's modification time is set to now, which is how the Finder and Launchpad learn of it. Soft starts no program for this (no `lsregister`).

## 11. The database (`internal/core/store`)

`<state>/soft.db` is a SQLite database (D13), opened through `database/sql` with the driver `modernc.org/sqlite` (D14). Only this package knows that it is one (§4.2 rule 10).

```sql
PRAGMA user_version = 7;

CREATE TABLE programs (
  name             TEXT PRIMARY KEY,   -- the name of the program's file
  package          TEXT NOT NULL,      -- github.com/someone/app/cmd/app
  module           TEXT NOT NULL,      -- github.com/someone/app
  version          TEXT NOT NULL,      -- v1.4.2
  query            TEXT NOT NULL,      -- latest
  toolchain        TEXT NOT NULL,      -- go1.27.4
  path             TEXT NOT NULL,      -- /home/someone/go/bin/app
  installed_at     TEXT NOT NULL,      -- 2026-11-27T10:00:00Z
  updated_at       TEXT NOT NULL,
  no_desktop       INTEGER NOT NULL DEFAULT 0,
  desktop_id       TEXT,               -- the five desktop_ columns are NULL for a program without a menu entry
  desktop_name     TEXT,
  desktop_comment  TEXT,
  desktop_terminal INTEGER,
  desktop_icon     TEXT,
  available_version TEXT,              -- what the last check found (§12.2); NULL when up to date or never checked
  checked_at       TEXT,               -- when the program was last checked; NULL when never
  kind             TEXT NOT NULL DEFAULT 'go', -- go, the only kind (kept for kinds to come)
  requires         TEXT NOT NULL DEFAULT ''    -- the packages of the programs it requires (D56), one on each line; empty for none
) STRICT;

CREATE TABLE files (                   -- everything Soft wrote for a program's menu entry
  program TEXT NOT NULL REFERENCES programs(name) ON DELETE CASCADE,
  path    TEXT NOT NULL,
  PRIMARY KEY (program, path)
) STRICT, WITHOUT ROWID;

CREATE TABLE settings (                -- the settings that were set (§13.1); the others follow their defaults
  key   TEXT PRIMARY KEY,              -- updates.check
  value TEXT NOT NULL                  -- the value as JSON: "daily", true
) STRICT, WITHOUT ROWID;

CREATE TABLE reports (                 -- the last review and the last about of each module (§12.5, §12.6)
  module     TEXT NOT NULL,            -- github.com/someone/app: installed or not (D39)
  kind       TEXT NOT NULL,            -- review or about
  version    TEXT NOT NULL,            -- the program's version whose source was read
  model      TEXT NOT NULL,            -- claude-opus-5-5
  created_at TEXT NOT NULL,
  report     TEXT NOT NULL,            -- the answer as JSON, as Soft checked it, with what was left out
  PRIMARY KEY (module, kind)
) STRICT, WITHOUT ROWID;

CREATE TABLE android_apps (            -- what Soft installed on each phone (§21)
  device            TEXT NOT NULL,     -- the phone's serial, as adb says it
  app_id            TEXT NOT NULL,     -- io.github.someone.app
  name              TEXT NOT NULL,     -- the program's name: the last element of its package
  label             TEXT NOT NULL,     -- the name under the icon
  model             TEXT NOT NULL,     -- the phone's model when it was last seen: Pixel 9
  package           TEXT NOT NULL,
  module            TEXT NOT NULL,
  version           TEXT NOT NULL,
  query             TEXT NOT NULL,
  toolchain         TEXT NOT NULL,     -- go1.27.4
  tool              TEXT NOT NULL,     -- glutter-android v1.17.16, or gomobile v0.0.0-2026…
  installed_at      TEXT NOT NULL,
  updated_at        TEXT NOT NULL,
  available_version TEXT,              -- as in programs
  checked_at        TEXT,
  PRIMARY KEY (device, app_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE ios_apps (                -- what Soft installed on each iOS device and Simulator (§23)
  device            TEXT NOT NULL,     -- the device's or Simulator's UDID
  simulator         INTEGER NOT NULL,  -- 1 for a Simulator
  app_id            TEXT NOT NULL,     -- the bundle identifier
  name              TEXT NOT NULL,     -- the program's name: the last element of its package
  label             TEXT NOT NULL,     -- the name under the icon
  model             TEXT NOT NULL,     -- the device's name and model when it was last seen: Alex's iPhone (iPhone 12)
  package           TEXT NOT NULL,
  module            TEXT NOT NULL,
  version           TEXT NOT NULL,
  query             TEXT NOT NULL,
  toolchain         TEXT NOT NULL,
  tool              TEXT NOT NULL,     -- glutter-ios v1.17.16
  team              TEXT NOT NULL,     -- the team that signed it; empty for a Simulator
  expires_at        TEXT,              -- the end of its provisioning profile; NULL for a Simulator
  installed_at      TEXT NOT NULL,
  updated_at        TEXT NOT NULL,
  available_version TEXT,
  checked_at        TEXT,
  PRIMARY KEY (device, app_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE profiles (                -- the GitHub profiles of Discover (§22.4), in the user's order
  login    TEXT PRIMARY KEY COLLATE NOCASE,  -- rm4n0s: a user or an organization
  position INTEGER NOT NULL,
  token    INTEGER NOT NULL DEFAULT 0  -- 1 when the keyring holds a token of the profile; never the token
) STRICT, WITHOUT ROWID;
```

- The key of a program is its `name`: the programs folder holds one file of that name. The list is read in the order of the names.
- `desktop_icon` is the best file for a UI to draw (the largest PNG, else the SVG). `files` holds the menu entry and every icon.
- `no_desktop` remembers `--no-desktop`, so that an update does not bring the menu entry back.
- Times are RFC 3339 in UTC.
- **Opening.** No database means no programs; the file and its tables are made by the first operation that changes something (mode `0600`). Foreign keys are on; a busy database is waited for, 5 seconds at most (`StoreBusy`); the journal is SQLite's rollback journal, so that the database is one file whenever no operation runs.
- **Changes.** Putting a program into the list (its row and its files, replacing what was there) and taking one off are one transaction each. So is setting a setting.
- **Settings.** The table holds only the settings that were set. A key that this Soft does not know is kept as it is (a newer Soft wrote it). The store reads and writes values as JSON text and does not know what they mean; `internal/core/settings` does.
- **Reports.** A new review or about of a module replaces the last one of its kind. Reports are kept when the module's programs are removed, for 200 modules at most: the oldest go first. A report of another version than the installed one is shown with its version.
- **Version 2** (from version 1, in one transaction): `go_version` renamed `toolchain`, the column `kind` added (every program of version 1 is `go`), the table `reports` made.
- **Version 3** (from version 2, in one transaction): `reports` keyed by module instead of program (two programs of one module keep the newer report of each kind).
- **Version 4** (from version 3, in one transaction): the table `android_apps` made (§21).
- **Version 5** (from version 4, in one transaction): the table `profiles` made, with `rm4n0s` (D41). A new database has it too; without a database the list is `rm4n0s`. Putting the list is one transaction.
- **Version 6** (from version 5, in one transaction): the table `ios_apps` made (§23).
- **Phones.** A phone's apps are kept when the phone is not connected; putting one into a phone's list and taking one off are one transaction each.
- **Versions.** `user_version` is the version of the schema. A database with a higher one, or a file that is not a SQLite database, is refused (`StoreVersionUnsupported`, `StoreOpenFailed`): Soft never guesses, and never deletes or makes the database anew. A later version of Soft brings an older database up to its schema in one transaction.
- The rest of Soft gets `store.Program` values (the columns, with `Desktop` absent for a program without a menu entry, and `Files`), never rows or SQL.

## 12. Operations

### 12.1 Install

`Install(args, options)`, for each argument in order:

1. Check the argument (§6). A bad argument fails before the lock is taken and before any other argument is worked on.
   **A module is picked from first** (D34): resolve it, download it, read its `soft.toml`, and list its programs: the `[[app]]` entries for this platform (the computer's own, `linux` or `macos`, or `android` for §21), each with its name, `id` and comment, then, on the desktop, the other `main` packages of the module (`Packages`; at most 100) as command-line programs. One choice is taken without asking; several are asked with `InstallOptions.Pick` (none at all is `InstallNothingToPick`). The picked packages go on as arguments of their own, with the module's version.
2. Take the lock, read the list.
3. Make the staging folder in the programs folder and run `go install <argument>` with `GOBIN` set to it.
4. Read every program in the staging folder (§7.3). None there is an error (`InstallNothingBuilt`).
5. A program whose name the list holds for **another package** is refused (`ProgramNameTaken`): remove that one first. A file of that name that Soft's list does not hold is replaced, as `go install` would.
6. Find the module's folder (`Download`). Unless `--no-desktop`: read the manifest or the fallback (§8), read and check the icons (§9), and check that no file of somebody else is in the way (§10). Read what the manifest says each program requires (§8.1). All of it for every program of the argument, before anything is changed. With `--no-desktop` a program is installed whatever its module says, as `go install` does: a module that cannot be downloaded or read is then a warning ("the programs that this one requires are not known"), and the program keeps what the list said it required.
7. **What the programs require** (D56): each required program that the list does not hold is installed now, by steps 3 to 8 of its own, as `<its package>@<the version that was built>`, with the query and `--no-desktop` of the program that requires it, before anything of the argument's programs is changed. One that the list holds is left as it is, whatever its version: an update keeps it up to date like any program. A program of the argument itself, or one whose own install waits for this one (two programs that require each other), is not installed a second time. At most 32 installs wait for one another this way (`InstallRequiresTooDeep`). When a required program cannot be installed, the failure is its own (a package that is no program of the module is `InstallNothingBuilt`; a name that the list holds for another package is `ProgramNameTaken`), and nothing of the argument's programs is changed; a required program that was installed before the failure stays, since it is a whole program by itself.
8. For each program: move it into the programs folder; write its icons and its menu entry; remove the files of its previous menu entry that are not part of the new one; put it into the list, with the packages it requires, in one transaction.
9. Remove the staging folder, release the lock.

A failure in steps 1 to 7 changes nothing of the argument's programs (the staging folder is removed). A failure in step 8 leaves the programs that were finished installed and listed, and says which one failed.

The result of each program: its name, the version before (if any) and after, whether it has a menu entry, the program that requires it when that is why it was installed, and the warnings. The required programs come before the program that requires them. An argument that names a program which an earlier argument already installed as required is not built again.

### 12.2 Check: how Soft looks for updates

Soft finds out about a newer version by asking the Go command, never a server of its own and never GitHub directly. `Check(names)` (all programs when no name is given) does this for each program:

1. **What Soft knows.** From the database: the program's module (`github.com/someone/app`), the version that is installed (`v1.4.2`) and the query it was installed with (`latest`, `v1`, `main`, …).
2. **Pinned programs are not asked about.** A program installed with a complete version (`@v1.4.2`, §6) is `pinned`.
3. **The question.** Soft runs `go list -m -json <module>@<query>` (§7.2 `Resolve`) in its work folder. The Go command answers with the version that the query means *now*, and when that version was made. For `latest` that is the highest released version of the module (a pre-release only when there is no release, never a retracted one; for a module without version tags, the newest commit of its default branch as a pseudo-version); for `v1` the highest `v1.x.y`; for a branch its newest commit.
4. **Where the answer comes from** is the user's Go configuration, untouched by Soft: by default the module proxy (`proxy.golang.org`), or the repository itself for modules that `GOPRIVATE` or `GOPROXY=direct` name. Only the module's path and the query leave the computer, as with any `go` command. A public proxy may answer from its cache for some minutes after a new version was tagged.
5. **The comparison.** The answer's version is compared with the installed one as text. The same: `upToDate`. Another: `outdated`, with that version. Soft does not judge which is newer: the query is the user's wish, and what it means now is what an update installs (a branch that was moved back is an update too).
6. **Failures.** A question that fails (no network, a module that is gone, an answer Soft cannot read) or takes longer than 60 seconds makes that program `failed`, with the error; the other programs are still asked about.
7. **Missing.** A program whose file is gone from the programs folder is `missing`, whatever the answer: an update installs it again.

How the questions are run:

- Programs of the same module with the same query are asked about once.
- At most four questions run at a time (§4.3).
- A name that is not in the list is an error (`ProgramNotInstalled`) before any question.
- A check takes no lock and changes no program, menu entry or icon. It **records what it found** in the database, for each program it asked about: the version found (`available_version`, empty when up to date) and the time (`checked_at`). A failed question leaves what was recorded before. An install or update of the program records the installed version as checked now.
- What is recorded is what the three programs show without asking again: `soft list` and the lists of the UIs say `update available (v1.5.0)` from the last check, and the UIs say when that check was.

When a check happens:

| When | Who |
|---|---|
| `soft update --check`; `c` in `tsoft`; "Check for updates" in `gsoft` and in its tray menu | the user |
| At the start of `soft update`, `u`/`U` in `tsoft`, "Update" and "Update all" in `gsoft`: an update is a check followed by a build of what the check found (§12.3) | the user |
| When a UI starts, and then once a day or a week while it runs, as the setting `updates.check` says (§13.1); `gsoft` also while it is hidden in the tray | Soft, only when the setting is on |

Soft never checks from `soft install`, `soft list`, `soft info` or `soft remove`, and never builds or installs anything as the result of a check it started by itself.

### 12.3 Update

`Update(names)` (all when none): for each program that `Check` calls `outdated` or `missing`, install `<package>@<the version found>` as in §12.1, keeping its query, `noDesktop` and `installedAt`. A program that the new version requires and that the list does not hold is installed with it (§12.1 step 7), and reported before it, with the program that requires it; the list then holds what the new version requires. A program whose check or build failed does not stop the others; the failures come back joined. A pinned or up-to-date program is reported as such and not built.

### 12.4 Remove

`Remove(names)`: takes the lock; each name must be in the list (`ProgramNotInstalled`, before anything is changed). A program that another program of the list requires (the `requires` the list holds for that one, D56) is refused, before anything is changed, unless that one is among the names too (`RemoveProgramRequired`, which names both): the program that stays would not work. For each program: remove its menu files (§10), remove the program's file, take it off the list, in one transaction.

### 12.5 Review

`Review(ctx, name, confirm, progress)` (D19, D22): one installed program (`ProgramNotInstalled` otherwise).

1. The model must be chosen (`LLMModelNotChosen`, whose sentence says how) and a key stored (`KeyMissing`) before anything else.
2. Find the source of the installed version (`Download`) and choose what is sent (§7.5).
3. Call `confirm` with what goes where (§7.5 "Before sending"); a no ends the operation with nothing sent (`ReviewDeclined`, said as "Nothing was sent.").
4. Send it, with the stages `Reading`, `Sending`, `Waiting` as progress; check the answer.
5. Keep it in `reports` (replacing the last review of the program) and return it.

It takes no lock (it changes no program) and builds nothing.

### 12.6 About

`About(ctx, name, confirm, progress)`: the same as §12.5, with what §7.5 sends for `about`, the web search tool, and its own report. Claude searches the web itself; Soft adds no connection but the one to the API.

**Before an install** (D39): `ReviewModule(ctx, module, version, confirm, progress)` and `AboutModule` do the same for a module that is not installed, from its source in the module cache (`Download`), so that a search result (§22) can be judged before it is installed. Reports are kept by module (§11), so the report of a module shows in the details of its programs once they are installed.

### 12.7 Open

`Open(ctx, name)` (D35, D36) starts an installed program when the user asks, and only then.

- The program must be in the list and its file there (`ProgramMissing`). It is started by its full path, with no arguments and nothing of the module (D10), in a new session, with the user's home as its folder, its standard input and outputs closed (a terminal gives its own), and Soft's environment without the `SOFT_` variables. Soft does not wait for it; it goes on when Soft ends.
- **A terminal** is used for a program whose `[[app]]` says `terminal = true` and for one without an `[[app]]` (a command-line program). The terminal is the setting `terminal.command` (§13.1) when it is set, else `xdg-terminal-exec`, else the first found in `PATH` of `ptyxis`, `kgx`, `gnome-terminal`, `konsole`, `xfce4-terminal`, `foot`, `kitty`, `alacritty`, `xterm`, each given the command the way it takes one (`--`, `-e`, `-x`). None is `OpenNoTerminal`, whose sentence says to set `terminal.command`.
- **On macOS** (D48), without the setting, the terminal is Terminal: `/usr/bin/osascript` runs a script that tells Terminal to `do script` the command. Terminal takes a command only as a line for the user's shell, so the script makes the line itself from its arguments (the words of the command below): `exec` and each word as AppleScript's `quoted form of` gives it, a word in single quotes. The path and the name stay arguments of `osascript` and words in quotes, never text that a shell reads as a command.
- In a terminal the program runs under `/bin/sh -c '"$1"; s=$?; printf "\n%s ended (status %d). Press Enter to close." "$2" "$s"; read -r _' sh <path> <name>`: the path and the name are arguments of the shell, never part of its text, so nothing of them is read as a command.
- **On a phone**: `AndroidOpen(ctx, device, name)` runs `adb -s <serial> shell monkey -p <id> -c android.intent.category.LAUNCHER 1` for an app the phone's list holds (§21).
- An Open is logged with the program and how it was started.

### 12.8 Updating Soft (D43)

- **Soft's own programs** are the programs of the list whose module is `github.com/rm4n0s/soft` (`soft`, `tsoft`, `gsoft`, those that Soft installed). `UpdateSoft` checks them (§12.2) and updates the outdated ones (§12.3), as one operation with its progress; the programs of other modules are not touched. With none of Soft's programs in the list (Soft was installed with `go install` only), it is `SoftNotInstalledBySoft`, whose sentence says to install Soft with Soft (`soft install github.com/rm4n0s/soft`).
- A running program that was replaced keeps running as it was: the result says that the new version runs from the next start. Soft does not restart itself.
- The UIs show Soft's version and what the last check found of Soft's programs: `gsoft` has "Update Soft" in Settings beside the version, and a banner on Programs when the last check found a newer Soft; `tsoft` has the row "Soft" in Settings (`Enter` updates); `soft update --self`.

## 13. The application layer (`internal/app`)

`app.Open(ctx, Options) (*App, error)` resolves the folders, makes the state folder, and opens the log and the database. The Go command is found, and asked for the programs folder when no flag or variable gives it, when an operation first needs them, so that a list works without Go. `(*App).Close()` closes the database and the log. Opening takes no lock.

- **Snapshot**: `Programs() ([]Program, error)` reads the list from the database (another Soft may have changed it) and adds, for each program, whether its file is still there.
- **Operations**: `Install(ctx, args, InstallOptions, progress)`, `Check(ctx, names, progress)`, `Update(ctx, names, progress)`, `Remove(ctx, names, progress)`, `Review(ctx, name, confirm, progress)`, `About(ctx, name, confirm, progress)`; `Reports(ctx, name)` reads the kept reports (`ModuleReports(ctx, module)` for a module). `Open(ctx, name)` (§12.7). `FromProfiles`, `Search` and `Inspect` (§22); `Profiles`, `AddProfile`, `EditProfile`, `RemoveProfile` (§22.4). `ErrorText(err, output)` is the text a UI copies (D42). The Android operations are those of §21.5, the iOS ones those of §23.5. `InstallOptions` has `Pick`, which asks which programs of a module to install (§12.1). Each returns its results and an `error` with a Tag: one failure is returned as it is, several are joined (`errors.All` reads both).
- **Progress**: a `func(Event)`, called on the operation's goroutine: `Stage{Subject, Stage}` (`Resolving`, `Building`, `Reading`, `Installing`, `Removing`, `Done`, `Failed`) and `Output{Subject, Line}` (a line the Go command printed, already made safe). A nil function is allowed.
- `app.Message(err)` turns an error into the sentence shown to the user: one table of sentences by Tag for the three programs, filled in from the error's metadata, every value made safe; an unknown Tag shows the error's own message. For a failed Go command the sentence is followed by the last lines it printed.
- **Words** the three programs show are written once here: the state of a program (`up to date`, `update available`, `pinned`, `missing`), relative times, and the names of the stages.
- **Settings**: `Settings() (settings.Snapshot, error)` reads them from the database; `Set(ctx, key, value)` checks the value, saves it and does what the change asks for at once (§13.1).
- **Flags** the three programs share (`app.Flags`): `--state-dir`, `--data-dir`, `--bin-dir`, `--android-sdk`, `--go`, `--log-level`, `--version`, `--help`.
- **Key**: `KeyStatus`, `SetKey`, `RemoveKey` (§7.6), the GitHub token's `GitHubTokenStatus`, `SetGitHubToken`, `RemoveGitHubToken` (§22), and the Android signing key's `SigningKeyStatus`, `ExportSigningKey`, `ImportSigningKey` (§21.3), so that the UIs never touch the keyring themselves.
- `Options` also takes the environment (a map), the clock (`Now`), the logger, and, for tests, the `gotool`, `desktop` and `android` to use.

### 13.1 Settings

| Key | Type | Default | Meaning |
|---|---|---|---|
| `tray.enabled` | boolean | `false` | Desktop: `gsoft` keeps an icon in the system tray for as long as it runs, and the close button hides the window instead of quitting (§16.2). Without a tray on this desktop it changes nothing |
| `login.start` | boolean | `false` | Desktop: `gsoft` starts when the user logs in (§10.1), in the tray when `tray.enabled` is on and the desktop has a tray, else with its window |
| `updates.check` | `never`, `onStart`, `daily`, `weekly` | `never` | The UIs look for updates by themselves (§12.2): when they start, or when they start and then once a day or a week for as long as they run. They only look; installing an update is the user's click or key |
| `notify.updates` | boolean | `true` | Desktop: a notification when a check that `updates.check` started found updates |
| `ui.theme` | `system`, `light`, `dark` | `system` | Desktop: the theme |
| `terminal.command` | text | empty | The terminal that opens command-line programs (§12.7), as a command line that the program's command is added to (`wezterm start --`); empty finds one. At most 200 characters, without control characters |
| `ios.team` | text | empty | iOS: the Apple development team a device build is signed with (§23.3), ten characters of `A-Z 0-9`; empty takes it from the Apple Development certificates of the keychain |
| `llm.model` | `none`, `claude-opus-5-5`, `claude-sonnet-5-5`, `claude-haiku-5-5`, `claude-fable-5-2` | `none` | The Claude model of reviews and about (D23). With `none`, nothing is sent. The explanation of each choice says what it is good at (Opus: thorough reviews; Sonnet: cheaper, faster; Haiku: much cheaper, enough for about, weak for reviews; Fable: the most capable and the most expensive) |

- The first two are the user's (D15); the others and all defaults are proposed (D16). The defaults keep Soft quiet: nothing stays running, starts by itself or uses the network until the user turns it on.
- `internal/core/settings` has the schema (`Schema() []Def`: key, kind, default, choices) and `Snapshot` (`Bool(key)`, `String(key)`). The kinds are boolean, choice and text. A value of the wrong kind, or a choice that does not exist, is refused when set (`SettingInvalid`; an unknown key is `SettingUnknown`). A saved value that is wrong (a newer or a broken database) follows its default and is logged; it is no error.
- Setting a value that a setting already has changes nothing.
- **A change takes effect at once.** `login.start` writes or removes the autostart entry; when that fails, the setting is not saved and the failure is returned. The others are read by the UIs when they need them.
- A setting changed by another of the three programs reaches a running UI when its window gets the focus (desktop), when it draws its settings (TUI), and before each check that `updates.check` starts.
- The time of the last check that `updates.check` started is kept with the settings, as `updates.lastCheck` (RFC 3339, not shown as a setting), so that "once a day" holds across restarts and across the UIs.

## 14. The command line (`soft`)

```
soft install [--no-desktop] [--app <name>]... [--all] <path>[@<version>]...
soft update [--check] [--self] [<name>...]
soft list [--json]
soft info <name>
soft remove <name>...
soft open <name>
soft search [--all] [--json] [<words>...]
soft github key [set | remove]
soft profile [add [--token] <login> | edit [--login <new>] [--token | --no-token] <login> | remove <login>]
soft settings [<key> [<value>]]
soft review [--yes] [--last] <name | module[@version]>
soft about [--yes] [--last] <name | module[@version]>
soft key [set | remove]
soft android devices
soft android install [--device <serial>] [--app <name>]... [--all] [--yes] <path>[@<version>]...
soft android list [--device <serial>] [--json]
soft android update [--device <serial>] [--check] [--yes] [<name>...]
soft android remove [--device <serial>] <name>...
soft android open [--device <serial>] <name>
soft android key [export <file> | import [--replace] <file>]
soft ios devices
soft ios install [--device <udid|name>] [--app <name>]... [--all] [--yes] <path>[@<version>]...
soft ios list [--device <udid|name>] [--json]
soft ios update [--device <udid|name>] [--check] [--yes] [<name>...]
soft ios remove [--device <udid|name>] <name>...
soft ios open [--device <udid|name>] <name>
soft ios team
soft version
```

- `install` prints the Go command's output as it comes (not with `--quiet`), then one line for each program: `installed app v1.4.2 (menu entry: App)`, `updated app v1.4.1 -> v1.4.2`, `app v1.4.2 is already installed`; a program that was installed because another requires it says so: `installed app-cli v1.4.2, which app requires`. Warnings follow on `warning:` lines.
- `update` builds what is outdated and prints a line for each program; `update --check` only looks (§12.2) and prints the table of names, installed versions, versions found and states. `update --self` updates Soft's own programs (§12.8).
- `list` prints a table: name, version, query, menu name, and what the last check found (`update available (v1.5.0)`, with no network use: §12.2). `--json` prints the programs as JSON, with the names of §11's columns.
- `info` prints everything the list holds about one program, its files and the packages it requires among it.
- `remove` prints `removed app` for each.
- `android ...` works on a phone (§21.6); `ios ...` on an iOS device or Simulator (§23.6).
- **Picking** (§12.1): `install` with a module lists its programs (an application that requires others says so: `[requires app-cli]`) and asks on a terminal (`Install which? (numbers separated by commas, or "all")`); `--app` (a program's name or an `id`, repeatable) and `--all` answer for scripts. Without a terminal and without them, a module of several programs fails with `InstallPickNeeded`, whose sentence lists them.
- `open` starts an installed program (§12.7) and returns at once.
- `search` without words lists the `soft-app` repositories of the profiles (§22.4); with words it searches (§22), among `soft-app` repositories, or all Go repositories with `--all`. It prints a table: stars, repository, description, and the apps and platforms its `soft.toml` gives. `--json` prints the results.
- `github key` says whether a GitHub token is stored; `set` reads one from standard input, `remove` removes it. The token is never printed.
- `profile` lists the profiles and whether each has a token; `add` adds one (with `--token`, the token is read from standard input, without echo on a terminal), `edit` changes its login, sets its token (`--token`) or removes it (`--no-token`), `remove` removes it and its token. It prints `added profile acme (with a token)`.
- `review` and `about` take a module (`github.com/someone/app@latest`) as well as an installed program's name (§12.6).
- `review` and `about` say what will be sent and ask (`--yes` answers), then print the report: the verdict and the findings by severity, or the summary and the developer. `--last` prints the kept report and sends nothing. `info` says the date and verdict of the last review.
- `key` says whether a key is stored; `key set` reads the key from standard input (without echo on a terminal) and stores it; `key remove` removes it. The key is never printed.
- `settings` prints a table of every setting: key, value, default, meaning. With a key it prints that setting's value; with a key and a value it sets it (`true`/`false` for a boolean, the choice's name otherwise) and prints `updates.check = daily`.
- Global flags: those of §13, and `--quiet`.
- Results go to standard output, errors and warnings to standard error. Exit status: 0, 1 when something failed, 2 for a usage mistake (the usage is printed).
- An error is printed as `soft: <sentence>` (`app.Message`).

## 15. The TUI (`tsoft`)

One page with the list of installed programs (name, version, state, menu name) in the alternate screen, with the mouse off.

- A header: "Soft", the number of programs and of available updates. A footer: the keys.
- `i` install (asks `<package>[@<version>]` in a field), `c` check for updates, `u` update the selected program, `U` update all, `d` remove the selected program (asks), `Enter` details of the selected program (its files, package, query, times, the programs it requires), `Esc` back, `s` settings, `?` every key, `q` or `Ctrl+C` quits (asks while an operation runs; quitting cancels it).
- While an operation runs, the lower part shows its stage and the last lines the Go command printed; one operation at a time, a second key says so. A failure stays on screen as a sentence until a key is pressed; `l` shows the whole output of the last operation; `y` copies the failure shown (`app.ErrorText`), and on a report's page the whole report (`app.ReportCopyText`), to the clipboard through the terminal (OSC 52) and says so (D42); `Ctrl+Y` does the same where `y` would be typed into a field.
- Settings: every setting of §13.1 with its value and a one-line explanation; `Enter` or `Space` changes the selected one (a switch flips, a choice cycles, a text opens a field: `Enter` keeps it, an empty field goes back to the default), `Esc` goes back. The GitHub token has a row like the Claude key's. The settings that only the desktop app uses say so.
- With `updates.check` on, the TUI looks for updates when it starts (and, for `daily` and `weekly`, when the time has come while it runs), like `c`.
- The list moves with the arrows, `j`/`k`, `PgUp`/`PgDn`, `Home`/`End`.
- `r` reviews the selected program and `a` finds out about it (§12.5, §12.6): a question says what will be sent, `y` sends; the report is shown on a page and kept on the details page. Settings has `llm.model` and the key: `Enter` on it asks for the key in a field that shows `•` for each character (`Enter` stores it, an empty field removes it).
- `p` opens the Phones page (§21.6, §23.6). `o` opens the selected program (§12.7); a program that runs in a terminal opens in a new terminal window, since `tsoft` holds its own. `/` opens Discover (§22): the profiles and their repositories, a search field (`Tab` switches between `soft-app` and all Go repositories), `Enter` on a result installs it through the picker, `r` and `a` review it or find out about it; `Ctrl+P` (or `P` in the results) opens the Profiles page (§22.4): the list, `a` adds, `e` edits (the login, the token in a field that shows `•`, and a switch that removes a stored token), `d` removes (asks); Discover names the profiles above its results. Picking from a module (§12.1) is a page with a checkbox for each program (`Space` ticks, `Enter` goes on).
- Works from 60×16 cells; smaller shows "Terminal too small". Honors `NO_COLOR`. Columns are cut with `…`, never wrapped.
- While the TUI runs, nothing is written to the terminal but the TUI; logs go to the file.

## 16. The desktop app (`gsoft`)

Material 3, light and dark (`ui.theme`), one window (900×600 at first, at least 640×420) titled "Soft", with four pages: Programs, Discover (§22), Phones (§21.6, §23.6) and Settings.

### 16.1 Programs

- The list of installed programs: each row has the program's icon (the file of §11 `desktop_icon`; a placeholder for a program without one), its whole menu name (two lines at most) and program name, its version, its state as a coloured badge, and the buttons Update (when outdated or missing) and Remove (asks).
- A bar above the list: "Install…" (a dialog with one field, `<package>[@<version>]`, and a switch "Without a menu entry"), "Check for updates", "Update all" (enabled when something is outdated).
- Selecting a row shows the program's details beside or below the list: package, module, query, times, the programs it requires, files.
- While an operation runs: a progress line with the stage, the last lines of the Go command's output in a panel that can be opened, and a Cancel button. One operation at a time; the buttons that start another are disabled.
- A failure is shown as the sentence of `app.Message` in a dialog, with "Details", which shows `app.ErrorText` (the sentence, the Tag and route of each error, and the output). Like every text of `gsoft`, it is selected with the mouse and copied with a right click's "Copy" (D45).
- An empty list says how to install the first program.
- Each row and the details have **Open** (§12.7).
- Installing a module asks which programs in a dialog with a checkbox for each (its icon when the `soft.toml` names one, its name, `id` and comment), apps first (§12.1).
- The details have "Review the code…" and "About…" (§12.5, §12.6): a dialog says what will be sent and asks; the operation runs like the others, with Cancel. The details show a card of the kept report (the verdict as a coloured chip, the summary cut to three lines, the counts by severity) with "Open review" or "Open about", and "Review again…" or "Ask again…", which stand for the buttons above for a kind that has a report. A review or about that ends, of a program or of a module on Discover, opens its window.
- **The report window** (D44): a report opens in a window of its own, titled "Review of viewer v1.0.0", when a review or about ends and on "Open review"; one window per report, brought back when it is open, closed with the app. A header has the verdict chip, the model, the date and what was sent; filter chips by severity; the list of the report's parts (Summary, each finding with its severity badge, title and place, What was sent; for about: Summary, License and platforms, Needs, Developer, Sources, What was sent) beside the part selected, each side scrolling on its own and a sash between them; ↑/↓ move in the list. Every text of the window can be selected and copied with a right click's "Copy" (D45); what is copied is made safe as what is shown.
- **The sash.** The details panel beside the list is as wide as its sash makes it, within bounds, for as long as the app runs; a double click on the sash gives it its first width.

### 16.2 Settings, tray and closing

- The Settings page has every setting of §13.1 in groups (Startup and tray, Updates, Appearance, Language model: the model and the key, with a field that hides what is typed, Save and Remove, and whether a key is stored; Terminal: `terminal.command`; GitHub: the token, with a field that hides what is typed, Save and Remove; Android: whether the signing key exists, Export… and Import…; iOS: `ios.team` and the team found), each with a one-line explanation, then the paths of the state, data and programs folders and the version. A switch that cannot be turned on says why (no tray on this desktop). gsoft asks the desktop when it starts whether it shows tray icons (Glutter's `desktop.TrayAvailable`), and learns it too when it places its icon there and Glutter reports `TrayUnavailable`: from then on, for as long as it runs, the switch cannot be turned on and says why. A question that fails is logged and changes nothing.
- **Tray.** With `tray.enabled` and a tray on the desktop, `gsoft` shows its icon there for as long as it runs. The icon says whether updates are available. Its menu: Show, Check for updates, Update all (when something is outdated), Quit.
- **The close button.** With `tray.enabled` and a tray, the window hides and `gsoft` keeps running; "Quit" of the tray's menu ends it. Otherwise the close button quits. Quitting while an operation runs asks first ("An install is running. Quit and cancel it?"). The end of the desktop session quits without asking.
- **Checks by itself.** As `updates.check` says, `gsoft` looks for updates when it starts and then at its interval, also while it is hidden in the tray. A check that found updates marks the tray icon and, with `notify.updates`, shows one notification ("3 updates are available"); clicking it shows the window. A check that fails is logged and shown nowhere but in the Programs page's state; it is tried again at the next interval. No check starts while an operation runs.
- Turning `tray.enabled` off while the window is hidden shows the window.

### 16.3 Starting

- `gsoft --background` starts without showing the window when `tray.enabled` is on and the desktop has a tray; otherwise the flag changes nothing and the window is shown. The autostart entry uses it (§10.1).
- **One `gsoft` at a time** for a state folder (D17). The first listens on the socket `<runtime>/gsoft.sock` (mode `0600`). A second `gsoft` finds it, sends "show", and exits with status 0; the first shows and raises its window. A socket that nobody answers is a leftover and is replaced. `soft` and `tsoft` are not counted: they can run beside `gsoft`.

## 17. Hostile input

Soft reads files and text that anybody on the internet wrote. These rules come before convenience:

- **A module never chooses what is run.** The menu entry starts the installed program, by its full path, with no arguments (D10). Nothing from a manifest or a `.desktop` file reaches `Exec`, `TryExec`, `Path` or an action.
- **A module never chooses where a file goes.** Every file Soft writes has a name made from the checked `id` or the program's name, in a folder Soft chose. Every file Soft reads from a module is inside the module's folder: paths with `..`, absolute paths and links are refused.
- **A module never chooses what else is built.** What an application requires (`requires`, D56) is a package of the same module at the same version, written like `cmd`: no other module, no pattern, nothing that starts with `-` (§8.3). So an install builds only code of the module the user named, as `go install <module>/...` would, and the Go command gets one more argument of the form it already gets. Required programs are installed like any program: nothing of them is started.
- **Everything is bounded**: the manifest, the `.desktop` file, each icon, the number of icons, the programs an application requires (8) and the installs that wait for one another (32), the output kept of the Go command.
- **Text is checked before it is written** into a menu entry (§8.3): no control character can start a new line there.
- **Text is made safe before it is shown or logged**: `sanitize.Display` replaces every control character, format character, line separator and invalid UTF-8 byte with U+FFFD and cuts to a length. This holds for the Go command's output, for everything of a manifest, and for the arguments the user typed when they come back in an error. The log file gets every record made safe at the end, whatever it holds; `soft list --json` escapes such characters as `\uXXXX` instead of replacing them, so that the data a script reads stays exact. `docs/SECURITY.md` names the test of each rule of this section.
- **Arguments to the Go command, to the Android and iOS tools, to `adb` and to Xcode's programs** never start with `-` (§6, §7.4): a tool gets Soft's own flags with their values after `=`, and Xcode's programs get UDIDs, bundle identifiers and teams that Soft checked, and full paths of files Soft made.
- Building a Go module runs no code of it, but starting the program does: that is the user's decision, as with `go install`. **An Android build runs a tool**, `glutter-android` or `gomobile`, at the version the module requires, with `go run`: code of Glutter's or Go's own repository, never of the module (a `go.mod` with `replace` is refused, §21.1). **An iOS build** runs `glutter-ios` the same way (§23.1), and the project that `xcodebuild` builds for the provisioning profile is Soft's own stub, which holds nothing of the module (§23.3). Soft says which tool and version before it builds, and asks. Soft starts an installed program only when the user asks (Open, §12.7): by its full path, with no arguments, never as part of an install, a check or an update; on a phone the same (§21).
- **A phone's apps are the phone owner's.** Soft never installs over, nor uninstalls, an app that its list does not hold for that phone (§21.4), and the same on an iOS device or Simulator (§23.4).
- **iOS signing** is Xcode's: Soft never sees the Apple ID or its password, reads only the public certificates of the keychains, and leaves the certificate's key to the keychain and `codesign` (§23.3). A provisioning profile is hostile text too: bounded, read as a property list without entities, and checked against the team, the identifier and the device.
- **The Android signing key** is in the keyring, and in files only for the length of a build, in a folder of mode `0700` (§21.3); never in the database, the log, an error or the screen.
- Soft adds no network access of its own but two: modules (and the Android and iOS tools) come through the Go command, with the user's proxy and checksum settings, and Xcode reaches Apple with its own account when `xcodebuild` makes a provisioning profile (§23.3); **GitHub** (`api.github.com`, `raw.githubusercontent.com`) is reached only when the user opens Discover or searches (§22), with the words the user typed and the logins of the profiles; the **Claude API** (`api.anthropic.com`) is reached only by a review or about that the user asked for and confirmed (D22), with the files Soft chose and said.
- **The model's answer is hostile text** (§7.5): checked against its schema, bounded, made safe; nothing in it is run, opened or written outside the reports table. A review can be misled by the code it reads: it is advice, not a guarantee, and the UIs say so.
- **What GitHub returns is hostile text** (§22): names, descriptions, topics and the fetched `soft.toml` and `go.mod` are bounded, checked and made safe like a module's files; a URL is shown and never opened.
- **The GitHub token and the tokens of the profiles** are in the keyring only, sent only to `api.github.com`, never to git, the Go command or `raw.githubusercontent.com`, and never in the database, the log, an error, a setting, a file or the screen (§22.4).
- **The API key** is in the keyring only (§7.6) and never in the database, the log, an error, a setting, a file or the screen.

## 18. Testing

### 18.1 Isolation
No test, proof or check touches the user's Soft folders, programs folder, menu, icons, autostart folder, tray or notifications, or the network.
- Go tests: `storagetest.Isolate(t)` gives folders and an environment (`HOME`, `XDG_*`, `SOFT_*`) under `t.TempDir()`, the autostart and runtime folders among them.
- The Go command in tests: `gotooltest` makes a module proxy on disk from fixture modules and gives the environment for it (`GOPROXY=file://…`, `GOSUMDB=off`, `GOFLAGS=-modcacherw`, `GOTOOLCHAIN=local`, and a `GOPATH` and `GOMODCACHE` under `t.TempDir()`). The build cache (`GOCACHE`) is the machine's own: it only holds compiled packages by their content, and without it every test would compile the runtime again.
- Scripts: `scripts/isolated.sh` runs a command with all of those under a temporary folder and removes it afterwards.
- Android in tests: `androidtest` gives a fake SDK whose `adb`, `zipalign` and `apksigner` are fakes behind the package's runner (phones, their apps and refusals as the test sets them); the Android tools are fake modules `github.com/rm4n0s/glutter` and `golang.org/x/mobile` in the module proxy on disk, whose commands write a small APK. No test reaches a phone, an emulator or the user's Android SDK; installing on a real phone is a manual check.
- GitHub in tests: a fake API and raw-file server on `127.0.0.1`, port 0; no test reaches GitHub.
- Open in tests: `launchtest` records what would be started; no test starts an installed program or a terminal.
- Claude in tests: a fake Messages API on `127.0.0.1`, port 0 (`httptest`), that answers recorded streams; no test reaches `api.anthropic.com` and no test needs a key.
- The keyring in tests: a fake Secret Service exported on a private session bus that the test starts (`dbus-daemon` with a configuration that starts no service), never the user's bus or keyring; `internal/app` tests use a fake of the keyring.

### 18.2 Levels
- **Unit**: every package, table-driven, with a route test for every error Tag. `gotool` and `desktop` have fakes, so `internal/app` is tested without building anything.
- **Go command**: `gotool` and one scenario of `internal/app` against the real `go` and a proxy on disk, with tiny fixture modules; skipped only when `go` is missing.
- **Files for the desktop**: golden files of menu entries; `desktop-file-validate` on them when it is installed.
- **UI**: model tests with text goldens for the TUI; `gluttertest` widget and golden tests for the desktop app, with its fake tray and notifications and a fake clock for the checks that `updates.check` starts.
- **Display**: `soft_display` tests and proofs in a headless compositor.

## 19. Logging

`slog` JSON lines to `<state>/soft.log` (JSON, so that a logged error can be read back as an `errors.ErrorJson` and replayed in a test); when it passes 1 MiB it becomes `soft.log.1` (replacing the old one). `--log-level debug|info|warn|error` (default `info`). At `info`: every operation with its arguments and result, every program installed, updated or removed, errors. At `debug`: each run of the Go command, `adb`, `zipalign` and `apksigner`. A review or about is logged with the program, the model, the number and size of the files sent, the tokens the API counted and the verdict; never the source, the answer's text or the key.

## 20. Versions and builds

- `internal/app/version.go` has `devVersion` (the version being developed, `0.1.0-dev` at first); a release is tagged `vMAJOR.MINOR.PATCH`, and the version printed is the module's version when built from a tag (`runtime/debug.ReadBuildInfo`), else `devVersion`. `--version` prints it.
- `go build ./cmd/...` builds the three programs.
- Soft is under the MIT license (`LICENSE`; the user, 2026-11-27: "put license MIT").
- Soft has its own `soft.toml`, so that Soft installs its desktop app with a menu entry: `soft install github.com/rm4n0s/soft/cmd/gsoft@latest`.

## 21. Android (D26–D32)

### 21.1 Which applications

- An `[[app]]` of `soft.toml` with `android` in `platforms` (§8.1); its `id` is the Android application ID. Its Android app is built from the module's source and is separate from the program on the computer: installing on a phone installs nothing on the computer, and the other way round.
- **The tool** is chosen from the module's `go.mod` (`ModFile`, which runs nothing of the module): a direct requirement of `github.com/rm4n0s/glutter` means `glutter-android` (v1.17.16 or newer, else `AndroidToolTooOld`); else a direct requirement of `golang.org/x/mobile` means `gomobile`; neither is `AndroidToolUnknown`. The tool runs at the version the module requires. A `go.mod` with a `replace` directive is refused (`AndroidModuleReplaces`), as `go install <package>@<version>` refuses one.

### 21.2 Phones

- `Phones` (§7.4) lists them: serial, state (`device`, `unauthorized`, `offline`), model, Android version, ABIs.
- An operation names its phone by serial (`--device`); with exactly one phone in state `device` it may leave it out. None is `AndroidNoPhone` (its sentence says to connect the phone by USB and turn on USB debugging), several `AndroidPhoneAmbiguous`, one that is `unauthorized` `AndroidPhoneUnauthorized` (its sentence says to accept the prompt on the phone), `offline` `AndroidPhoneOffline`.
- A phone with neither `arm64-v8a` nor `x86_64` among its ABIs is refused (`AndroidABIUnsupported`): the tools build 64-bit programs.

### 21.3 The signing key

- One key for every APK and every phone (D31): RSA, 3072 bits, with a self-signed X.509 certificate valid for 30 years, made with the standard library on the first Android install, and kept in the keyring (§7.6) as PEM (the PKCS#8 key and the certificate).
- **A lost key loses the updates.** Android installs an update only when it is signed with the installed app's key. When the key is made, the operation says so and how to export it. `soft android key export <file>` writes it (mode `0600`; an existing file is not written over); `soft android key import <file>` stores one, and replaces a stored key only with `--replace`, whose question says that the apps signed with the old key can then only be removed and installed again, which loses their data on the phone.
- During a build the key is written to two files (mode `0600`) in the build's work folder (mode `0700`), because the tools read files; they are removed when the build ends, whatever happened.

### 21.4 Install on a phone

`AndroidInstall(ctx, device, args, confirm, progress)`, for each argument in order:

1. Check the argument (§6). A module is picked from (§12.1), among its `[[app]]` entries with `android` only. Find the SDK (`AndroidSDKMissing`) and the phone (§21.2).
2. Resolve the version (`Resolve`), download the module (`Download`), read `soft.toml` (§8). No `[[app]]` for the package with `android` in `platforms` is `AndroidNotSupported`. Choose the tool (§21.1). For `gomobile`, read the `AndroidManifest.xml` of the package's folder if there is one (64 KiB at most, `encoding/xml`), only for the names of its `<uses-permission>` (`AndroidManifestInvalid` when it cannot be read).
   **The cgo check** (D33): `Deps` lists what the build compiles for the phone, running nothing; a `-l<name>` in a package's cgo flags that is not one of the NDK's system libraries (`c`, `m`, `dl`, `log`, `android`, `EGL`, `GLESv2`, `GLESv3`, `vulkan`, `aaudio`, `OpenSLES`, `mediandk`, `camera2ndk`, `jnigraphics`, `z`) is `AndroidCLibraryMissing`, whose sentence names the library; a package that asks `pkg-config` is `AndroidPkgConfig`. C files of the module's own packages are compiled by the NDK and are no reason to refuse.
3. On the phone, `Installed`: an app of that ID that the phone's list does not hold is somebody else's, and is refused (`AndroidAppExists`) before anything is built.
4. **Ask** (`confirm`): "Soft will build App v1.4.2 for Android with glutter-android v1.17.16 (run with go run, from github.com/rm4n0s/glutter at that version), sign it with your Android key and install it on Pixel 9 (<serial>). It asks for: android.permission.INTERNET." A no ends with nothing built (`AndroidDeclined`). `soft` asks on a terminal; `--yes` answers; without both it fails with `AndroidNotConfirmed`.
5. Take the lock. Make the work folder and copy the module's folder into it (links refused, 512 MiB at most: `AndroidModuleTooLarge`). Get the key, or make it (§21.3). Build for the phone's ABI (`arm64` before `amd64`):
   - The tools run in the copy of the module, at the version it requires (D55).
   - `glutter-android`: `go run -mod=mod github.com/rm4n0s/glutter/cmd/glutter-android build -o <work>/app.apk -abi <abi> -app-id <id> -label <name> -icon <png> -key <key> -cert <cert> [-permission <p>]... ./<cmd>`. The icon is the application's largest square PNG of at least 48 pixels; without one, a warning, and the tool's own icon.
   - `gomobile`: `go run -mod=mod golang.org/x/mobile/cmd/gomobile build -target android/<abi> -o <work>/app.apk ./<cmd>`; its label, icon and permissions are its own (`AndroidManifest.xml`, `assets/icon.png`). Then `Align` and `Sign` with Soft's key, which replaces gomobile's debug signature.
   - `Signer` must name Soft's certificate (`AndroidSignatureWrong`).
6. `Install` on the phone (`-r`: an update replaces the app and keeps its data). The phone's refusal is `AndroidInstallRefused`, whose sentence says the reason: `INSTALL_FAILED_UPDATE_INCOMPATIBLE` (the installed app was signed with another key), `INSTALL_FAILED_OLDER_SDK` (the phone's Android is too old for the app), `INSTALL_FAILED_INSUFFICIENT_STORAGE`, or the phone's own words.
7. Put the app into the phone's list (§11), remove the work folder, release the lock. The progress stages are `Resolving`, `Building`, `Signing`, `Installing`, `Done`, and the tool's output comes as `Output` lines.

**The version code.** Both tools write `versionCode` 1 (`glutter-android` has no flag for it; docs/GLUTTER-ISSUES.md when it is implemented). `install -r` accepts the same version code, so updates work; the phone's settings show the tool's version name, and Soft's list shows the real version.

### 21.5 The other operations

- `AndroidPhones(ctx)`: the phones (§21.2). `AndroidApps(ctx, device)`: the phone's list from the database (no phone needed); with the phone connected, an app that is no longer on it is `missing`.
- `AndroidCheck(ctx, device, names, progress)`: §12.2 over the phone's list (the same questions to the Go command, recorded per phone); no phone needed.
- `AndroidUpdate(ctx, device, names, confirm, progress)`: what the check found, installed as §21.4 with its query kept; the question is asked again, since the tool's version and the permissions may have changed.
- `AndroidOpen(ctx, device, name)`: §12.7, on the phone.
- `AndroidRemove(ctx, device, names, progress)`: `Uninstall` of an app the phone's list holds, then off the list; an app already gone from the phone is no error.
- An app is named by its program's name, or by its ID when two apps of the phone share a name (`AndroidNameAmbiguous`).

### 21.6 The three programs

- `soft android devices` prints the phones: serial, model, Android version, state. `open` starts an app on the phone. `install` (with `--app` and `--all` as §14), `list`, `update` and `remove` print as their computer counterparts do (§14), with the phone's model; `list --json` prints the phone's list with the names of §11's columns. `key` says whether the signing key exists; `key export` and `key import` as §21.3.
- `tsoft`: `p` opens the Phones page: the phones (`Tab` chooses one), and the apps Soft installed on the chosen one, with `i`, `c`, `u`, `U`, `d` and `o` as on the list; the question of §21.4 is shown on a page, as a review's is (§15); `Esc` goes back.
- `gsoft`: the Phones page lists the connected phones (a menu to choose one when there are several; a sentence for none, an unauthorized or an offline one), and the apps of the chosen phone with Open, Update and Remove, "Install on phone…" (the install dialog without its switch), "Check for updates" and "Refresh". The question of §21.4 is a dialog. The page asks for the phones when it is shown and on "Refresh"; Soft does not watch USB. The Settings page has the signing key: whether it exists, Export… and Import… (file dialogs).

## 22. Discover (D37–D39)

### 22.1 The lists

- **Profiles**: the `soft-app` repositories of the profiles (§22.4), shown first, when Discover opens or `soft search` runs without words: one search `topic:soft-app user:<a> user:<b> …` of the profiles without a token (with the GitHub token, when there is one), and one search `topic:soft-app user:<login>` of each profile with a token, with its token; every page of each (100 results a page, up to the 1000 GitHub gives a search), merged without doubles, the most starred first; the files of all of them are read (four at a time, 200 at most). A list that GitHub's limit cut says so (the user, 2026-11-28: "show all the repositories that have soft-app from the list of profiles"). With no profile, nothing is asked of GitHub and the UIs say how to add one.
- **Search**: the user's words (at most 256 characters, without control characters; GitHub's own qualifiers in them are the user's), with `topic:soft-app`, or with `language:Go` when the user switches to all Go repositories. 30 results a page.
- A result has the repository, its description, stars, last update, license, topics and whether it is archived; every text bounded and made safe (§17).
- **Checking** (`Inspect`): for the first 20 results, four at a time, Soft fetches `soft.toml` and `go.mod` from `raw.githubusercontent.com/<owner>/<repo>/<default branch>/` (64 KiB each). The result then shows its apps and their platforms, or "no soft.toml", or why its `soft.toml` is refused (§8). The module path is the `module` line of `go.mod` (checked like an argument, §6), shown when it is not `github.com/<owner>/<repo>`; a result without a readable `go.mod` cannot be installed (`GitHubNoModule`).

### 22.2 From a result

- **Install** goes through the picker (§12.1) with the module path, at `latest`.
- **Review…** and **About…** (§12.6) judge the module before it is installed.
- Soft opens no URL; the repository's address is shown as text that can be selected.

### 22.3 GitHub

- `internal/core/github` speaks GitHub's REST API with `net/http` (D38), 20 seconds a request, with `User-Agent: soft` and nothing about the user.
- Without a token GitHub allows 10 searches a minute; with the token of the keyring (§7.6), 30. The token goes in `Authorization` to `api.github.com` only, never to `raw.githubusercontent.com`. A limit reached is `GitHubRateLimited`, whose sentence says when it ends and that a token raises it. Each other failure has its Tag (`GitHubUnreachable`, `GitHubRefused`, `GitHubAnswerInvalid`).
- The profiles' list is read once while a UI runs, again on Refresh and when the profiles change; no result is kept in the database.

### 22.4 Profiles (D41)

- A **profile** is a GitHub login, a user's or an organization's: 1 to 39 ASCII letters, digits and `-`, not starting or ending with `-` (`ProfileLoginInvalid`). 20 profiles at most (`ProfilesTooMany`); a login is there once, in any case (`ProfileExists`). They are kept in the table `profiles` (§11), in the order they were added; a new Soft has `rm4n0s`.
- **What the UIs say** (D46): whether a profile has a token; that a change of the profiles runs; and, under the profiles' list, what each token read: `TokenFound` (its results, and how many are private), in words by `app.TokenFoundWords`, a warning when it read no private repository.
- A profile may have a **token** (a GitHub personal access token that can read the profile's private repositories), kept in the keyring (§7.6) and checked like a key; the database says only whether there is one. Without a token a profile's public repositories are listed; with one, the private ones that the token can see too.
- **Edit** changes the login (the token moves to the new login's item), sets or replaces the token, or removes it; removing it is one action of its own, at once (D47). **Remove** removes the profile and its token. An edit or remove of a login that is not there is `ProfileMissing`.
- **A private result** (GitHub's `private`) is read through the API, never `raw.githubusercontent.com`: `GET api.github.com/repos/<owner>/<repo>/contents/<file>?ref=<branch>` with `Accept: application/vnd.github.raw+json` and the token that found it, 64 KiB at most. A public result is read as in §22.1.
- **Installing a private module** is the Go command's, with the user's own git access (an SSH key or a credential helper): Soft gives the Go command `GOPRIVATE` with the user's own value (`go env GOPRIVATE`) followed by `github.com/<login>/*` for each profile with a token, so that those modules are fetched from their repository and their names go to no proxy or checksum database. The tokens never reach git or the Go command. A failure of git is the Go command's, with its output; the guide says how to give git access.

## 23. iOS (D49–D55)

### 23.1 Which applications

- An `[[app]]` of `soft.toml` with `ios` in `platforms` (§8.1); its `id` is the bundle identifier (§8.3). Its iOS app is built from the module's source and is separate from the program on the computer and from its Android app.
- **The tool** is chosen from the module's `go.mod` (`ModFile`): a direct requirement of `github.com/rm4n0s/glutter` means `glutter-ios`, v1.17.16 or newer (else `IOSToolTooOld`); without it, `IOSToolUnknown`, whose sentence says that only Glutter applications are built for iOS (D51). The tool runs at the version the module requires (D55). A `go.mod` with a `replace` directive is refused (`IOSModuleReplaces`), as for Android.
- iOS needs macOS and Xcode (the full app, with its command-line tools selected: `xcode-select -p` names a folder inside an `.app`, and `xcrun --find devicectl`, `simctl` and `xcodebuild` answer). Without them, `IOSXcodeMissing`, whose sentence says to install Xcode from the App Store and open it once. On Linux the iOS operations fail with `IOSNotOnThisSystem`.

### 23.2 Devices and Simulators

- `Devices` (§7.7) lists them:
  - **Devices**: the iPhones and iPads that `devicectl` knows (physical ones), with their UDID (the hardware one, which provisioning profiles name), name, model (`iPhone 12`), iOS version and state: `available`, `unpaired` (not trusted: its sentence says to unlock the device, connect it by cable and answer "Trust"), `developer-mode-off` (its sentence says Settings → Privacy & Security → Developer Mode, then restart), `disconnected` (devicectl names no way to reach it, a cable or the network; a device it reaches is `available` even before devicectl has opened its tunnel, which devicectl opens itself when a command needs it).
  - **Simulators**: the available iPhone and iPad Simulators of the newest iOS runtime installed, and every other Simulator that holds an app of Soft's list, with their UDID, name, iOS version and state (`booted`, `shutdown`).
- An operation names its device by UDID or by name (`--device`); a name that two devices share is `IOSDeviceNameAmbiguous` (its sentence says to name one by its UDID), and one that matches nothing is `IOSDeviceNotFound`. Left out: the only `available` device; without one, the only booted Simulator; without either, the only device there is, whatever its state (so that its state's sentence says what to do); else `IOSNoDevice` (its sentence says to connect a device by cable, or to name a Simulator, which `soft ios devices` lists) or `IOSDeviceAmbiguous` (several available devices, or several booted Simulators). A device that is not `available` is refused with its state's Tag: `IOSDeviceUnpaired`, `IOSDeveloperModeOff`, `IOSDeviceDisconnected`.
- A Simulator that is shut down is booted when an operation needs it (`simctl boot`, then `simctl bootstatus -b`), after the question of §23.4, and left running. The Simulator needs a Mac with Apple silicon, because `glutter-ios` builds for arm64 Simulators only (`IOSSimulatorUnsupported` on an Intel Mac).
- What `devicectl` and `simctl` print about a device (its name, its model, a refusal) is a device's text: bounded and made safe before it is shown (§17). A device's name is the owner's ("Alex's iPhone"): it is shown and kept in the database, never sent anywhere.

### 23.3 Signing (D53, D54)

- A build for the Simulator is signed ad hoc by `glutter-ios`; it needs no team.
- **The team.** The setting `ios.team` when set (ten characters, `A-Z 0-9`); else the organizational unit of the "Apple Development" certificates in the user's keychains that have not expired (`security find-certificate -a -c "Apple Development" -p`, read with `crypto/x509`; only the public certificates are read, so no keychain asks for a password). None is `IOSNoTeam`, whose sentence says: add your Apple ID in Xcode → Settings → Accounts, then Manage Certificates → + → Apple Development. Certificates of several teams are `IOSTeamAmbiguous`, whose sentence names them and the setting.
- **The provisioning profile.** In the build's work folder Soft writes a project of one app target (`Stub.xcodeproj`, with a `main.c` of one line, the bundle identifier, the team, iOS 15, automatic signing) and runs `xcodebuild -project Stub.xcodeproj -scheme Stub -configuration Release -destination id=<udid> -derivedDataPath <work>/xcode -allowProvisioningUpdates -allowProvisioningDeviceRegistration DEVELOPMENT_TEAM=<team> PRODUCT_BUNDLE_IDENTIFIER=<id> build`. Xcode, with the account it has, registers the device and the bundle identifier with the team and makes or reuses a development profile; Soft takes the `embedded.mobileprovision` of the stub app that it built. Nothing of the module goes into that project. A failure is told from xcodebuild's output (standard output and error), each cause with its Tag and sentence: no account of the team in Xcode (`IOSProvisioningNoAccount`), a device Xcode cannot sign for, not registered or not found (`IOSProvisioningNoDevice`: connect it and turn on Developer Mode), the limit of a free team (`IOSProvisioningLimit`: 3 apps on a device, 10 bundle identifiers a week), a bundle identifier that another team has (`IOSProvisioningIDTaken`), or else `IOSProvisioningFailed`. Each carries xcodebuild's words: its `error:` lines, each once, without the target they name, joined by semicolons, made safe and cut to 300 characters (else its last line).
- **What the profile says.** The profile is decoded with `security cms -D -i` and read as a property list (§7.7, 256 KiB at most): its team (`TeamIdentifier`), its end (`ExpirationDate`), its application identifier (`<team>.<id>`, or `<team>.*`) and its devices (`ProvisionedDevices`). A profile of another team, of another identifier, without the device or already ended is `IOSProfileWrong`.
- **Its end.** The end is kept with the app (§11). A free team's profile lasts 7 days: an app whose profile ended no longer opens on the device until it is installed again. A check (§23.5) marks an app whose profile ends within 2 days `expiring`, and one whose profile ended `expired`; an update renews them.
- Soft never sees the Apple ID's password, and the certificate's key stays in the keychain: `codesign`, run by `glutter-ios`, uses it, and the keychain may ask the user once whether `codesign` may use it.

### 23.4 Install on an iOS device or Simulator

`IOSInstall(ctx, device, args, confirm, progress)`, for each argument in order:

1. Check the argument (§6). A module is picked from (§12.1), among its `[[app]]` entries with `ios` only. Find Xcode (`IOSXcodeMissing`) and the device (§23.2); for a device, the team (§23.3).
2. Resolve the version (`Resolve`), download the module (`Download`), read `soft.toml` (§8). No `[[app]]` for the package with `ios` in `platforms` is `IOSNotSupported`. Choose the tool (§23.1).
3. On a device, ask whether an app of that bundle identifier is there (`AppInstalled`): one that the device's list does not hold is somebody else's, and is refused (`IOSAppExists`) before anything is built. On a Simulator the same question is asked after the Simulator is booted (step 5), still before the build (`IOSSimulatorAppExists`).
4. **Ask** (`confirm`): "Soft will build App v1.4.2 for iOS with glutter-ios v1.17.16 (run with go run, from github.com/rm4n0s/glutter at that version), sign it with your Apple development team ABCDE12345 through Xcode, and install it on Alex's iPhone (iPhone 12, <udid>). An app of a free team stops opening after 7 days; `soft ios update` renews it." For a Simulator: "…, and install it on the Simulator iPhone 17 (iOS 27.2)." A no ends with nothing built (`IOSDeclined`). `soft` asks on a terminal; `--yes` answers; without both it fails with `IOSNotConfirmed`.
5. Take the lock. Boot a Simulator that is shut down. Make the work folder (`0700`) and copy the module's folder into it (links refused, 512 MiB at most: `IOSModuleTooLarge`). For a device, get the profile (§23.3, stage `Signing`). Build (stage `Building`):
   `go run -mod=mod github.com/rm4n0s/glutter/cmd/glutter-ios build -o=<work>/app/<name>.app -id=<id> -name=<name> -version=<version> -icon=<png> (-sim | -team=<team> -profile=<work>/profile.mobileprovision) ./<cmd>`, in the copy; each value comes after `=`, so that a name that starts with `-` is never read as a flag (§17). `-version` is the module version's `major.minor.patch` (`v1.4.2-0.2026…` gives `1.4.2`; `v0.0.0` for a version without them); the icon is the application's largest square PNG of at least 167 pixels; without one, a warning, and Glutter's icon. `<name>` is the application's name with every character other than a letter, a digit, a space, `.`, `_` or `-` made `-`, without a leading dot (`App` when nothing is left). A `glutter-ios` that ends well without writing the bundle is `IOSBuildNoApp`.
6. Install (stage `Installing`): on a device `devicectl device install app --device <udid> <app>`, on a Simulator `simctl install <udid> <app>`; an app of the same identifier is replaced and keeps its data. A refusal is `IOSInstallRefused`, with the tool's words.
7. Put the app into the device's list (§11), with its profile's end for a device; remove the work folder, release the lock. The stages are `Resolving`, `Signing` (a device), `Building`, `Installing`, `Done`; the tools' output comes as `Output` lines.

### 23.5 The other operations

- `IOSDevices(ctx)`: the devices and Simulators (§23.2). `IOSApps(ctx, device)`: the device's list from the database (no device needed); with the device available, or the Simulator booted, an app that is no longer there is `missing`.
- `IOSCheck(ctx, device, names, progress)`: §12.2 over the device's list (the same questions to the Go command, recorded per device), and the ends of the profiles (§23.3); no device needed.
- `IOSUpdate(ctx, device, names, confirm, progress)`: what the check found, and the apps that are `expiring` or `expired`, installed as §23.4 with their query kept (a renewal keeps the version); the question is asked again and says which are renewals.
- `IOSOpen(ctx, device, name)`: §12.7 on the device: `devicectl device process launch --device <udid> <id>`; on a Simulator, booted if needed, the Simulator app is opened on it (`open -b com.apple.iphonesimulator --args -CurrentDeviceUDID <udid>`, by its bundle identifier, so that no other app called Simulator is opened; Xcode 27 has no Simulator app, and then its DeviceHub, which shows the Simulators, is opened: `open -b com.apple.dt.Devices`) and `simctl launch <udid> <id>`. An `expired` app is not opened on a device (`IOSAppExpired`: its sentence says to update it). A device that refuses the launch because the user has not yet trusted the developer, which iOS asks once for each team of a free Apple ID (devicectl's error `FBSOpenApplicationErrorDomain` 3, `Security`), is `IOSLaunchUntrusted`, whose sentence says: on the device, open Settings → General → VPN & Device Management, tap the Apple Development entry and choose Trust, then open the app again. The first install of a team's app on a device says the same after it succeeded.
- `IOSRemove(ctx, device, names, progress)`: on a device `devicectl device uninstall app --device <udid> <id>`, on a Simulator (booted if needed) `simctl uninstall <udid> <id>`, of an app the device's list holds, then off the list; an app already gone is no error.
- An app is named by its program's name, or by its bundle identifier when two apps of the device share a name (`IOSNameAmbiguous`).

### 23.6 The three programs

- `soft ios devices` prints the devices and the Simulators: UDID, name, model, iOS version, kind (`device`, `simulator`), state. `install` (with `--app` and `--all` as §14), `list`, `update` (`--check` only looks) and `remove` print as their Android counterparts do (§21.6), with the device's name; `list` shows each app's profile end (`expires in 5 days`, `expired`); `list --json` prints the device's list with the names of §11's columns. `open` starts an app. `team` prints the team Soft would sign with, and from where (the setting or the certificates).
- `tsoft`: the Phones page (`p`) lists the Android phones, then the iOS devices and Simulators (`Tab` chooses one); the keys and the question page are those of §21.6.
- `gsoft`: the Phones page lists them too, in its menu (a Simulator is marked as one), with the same buttons; "Install on phone…" installs on the chosen one. A sentence for an iOS device that is not available says what to do. The Settings page has an iOS group: the setting `ios.team` and the team found.

## 24. Not in this version

### 24.1 Left out

Named so that nobody adds them by accident; each needs a spec change first: Windows; on macOS, signing or notarizing app bundles and a Dock or Launchpad of its own; iOS for an application without `soft.toml` or of `golang.org/x/mobile` (D51), a TestFlight or App Store build, an iOS device reached over Wi-Fi, an Apple ID or certificate kept by Soft; Android for an application without `soft.toml`, from a pattern, or for a 32-bit phone; Android App Bundles; reaching a phone over Wi-Fi; other Android tools than the two of §21.1; installing from a folder of this computer; build flags (`-tags`, `-ldflags`) per program; taking over programs that `go install` put there before Soft; prebuilt programs from release pages; arguments, actions, file types (`MimeType`) or autostart in a menu entry; translated names; scaling or converting icons; a system-wide install; removing a module's source from the module cache; installing updates without being asked (Soft looks for them by itself only when `updates.check` says so, and never builds one by itself); a tray or a start at login for `tsoft`; moving to a new major version (`/v2`) of a module; applications in Rust (D25); reviewing dependencies; searching other hosts than GitHub; logos in Discover; keeping search results; an API key from the environment; other language models.

### 24.2 Planned for later

What the user wants Soft to do later with language models (the user, 2026-11-27: "later on I want to add llms in soft that will download no-golang github repo for applications and install it, or add logos to applications that don't have logos or check the code for vulnerabilities or for other information"). Reviews and about (D19), Discover (D37), Android (D26) and iOS (D49) are in this version; these are not:

- **Applications in other languages**: a language model reads a repository, works out how to build and install it, and Soft does so. This changes what may be run to build (D10, §17) and needs its own decisions.
- **Logos**: an application without a logo gets one. Where a made logo is kept and how it is told from the author's (§9) needs its own decisions.

## 25. Milestones

| | Milestone | Result |
|---|---|---|
| M0 | Foundations | The module, the checks, the scripts, the architecture tests, storage and isolation, safe text, the log |
| M1 | Core | The Go command, arguments, build information, the manifest and the fallback, icons, the menu entry, the database with the list of installed programs, the settings |
| M2 | Application and command line | `internal/app` with the four operations and the settings; `soft`, complete |
| M3 | TUI | `tsoft`, complete |
| M4 | Desktop | `gsoft`, complete: the settings page, the tray, the start at login, checks by itself and notifications, Soft's own logo and manifest |
| M5 | Release | The guide, the whole path tested from an install to a removal, the security pass |
| M6 | Claude and the key | The keyring, the model setting, the Claude client, what is sent, the database version 2 |
| M7 | Reviews and about | The two operations, in the three programs; the security pass of the language model |
| M8 | Pick and open | A repository as the argument and the picker; opening a program, in a terminal when it needs one; in the three programs |
| M9 | Discover | GitHub's search with Soft's featured repositories, the token, reports by module and a review before an install; in the three programs |
| M10 | Android | The Android SDK and `adb`, the signing key, the manifest's platforms, the cgo check, the database version 4; installs, checks, updates, removes and opens on a phone in the three programs |
| M11 | Profiles, copied errors and updating Soft | GitHub profiles in Discover, with tokens for private repositories, the database version 5, `GOPRIVATE`; copying a failure; updating Soft from Soft; in the three programs |
| M12 | Reports in their own window | The report window, organized by parts, with copying; the sash of the details; `y` on the TUI's report page |
| M13 | Selecting text | Every text of `gsoft` selected with the mouse and copied from a right click's menu, instead of Copy buttons |
| M14 | Tokens that show | Whether a profile has a token, a save that says it runs, the keyring's prompt within 2 minutes, what each token reads |
| M15 | Removing a token | "Remove the token" in `gsoft`'s dialog and `t` in `tsoft`, at once, instead of a switch and Save |
| M16 | macOS | Soft on macOS (D48): the folders, app bundles with their `.icns`, the LaunchAgent, the Keychain, Terminal, the `macos` platform; the three programs |
| M17 | Glutter 1.17.17 | The goldens of one window while others are open, without closing the report windows |
| M18 | iOS | Xcode's programs, devices and Simulators, the team and the provisioning profile, the manifest's `ios`, the tools run inside the module (D55), the database version 6; installs, checks, updates (and renewals), removes and opens on an iOS device or Simulator in the three programs |
| M19 | Glutter 1.17.18 | A Glutter app opens on a real iPhone or iPad; the iOS fixture on 1.17.18 |
| M20 | Programs that require others | `requires` in an `[[app]]` (D56): the programs of the module that an application needs are installed with it and are not removed while it is installed; the database version 7 |
