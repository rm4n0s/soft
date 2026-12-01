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
terminal   = false                              # optional: true for a program that needs a terminal (Open runs it in one)
id         = "io.github.someone.viewer"         # optional: names the menu entry and the icons; the program's name when left out
wm-class   = "io.github.someone.viewer"         # optional: the application id or window class of its windows
icon       = "packaging/viewer.svg"             # optional: one icon file
icons      = ["packaging/icons/viewer-*.png"]   # optional: more icon files, one string or a list
platforms  = ["linux", "macos", "android", "ios"]  # optional: where it runs; the computer Soft runs on when left out
android-permissions = ["android.permission.INTERNET"]  # optional: what its Android app asks for
requires   = ["./cmd/viewer-cli"]               # optional: other programs of this module that it needs to work
```

- One `[[app]]` for each desktop application of the module. A program without an `[[app]]` is installed without a menu entry, like plain `go install`.
- Users may give Soft just your repository (`soft install github.com/someone/viewer`): Soft then lists your `[[app]]` entries first, in their order, with their names, ids, comments and icons, and then your other `main` packages as command-line programs, and lets the user pick.
- Soft's Open starts a program with `terminal = true`, or one without an `[[app]]`, in a terminal window, so that a command-line program shows its output. Set `terminal = true` on an `[[app]]` whose program reads or prints on a terminal; leave it out for one with a window.
- `cmd` and `name` are required. Two applications may not share a `cmd` or an `id`.
- `requires` names the other programs of your module that the application cannot work without: a window that starts your command-line program, for example. Write each like `cmd`. When a user installs the application, Soft installs those programs first, at the same version, and says why; while the application is installed, Soft does not remove them. Only programs of your own module can be named. A Soft older than 0.21 does not know the key and leaves it out with a warning.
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
| `platforms` | `linux`, `macos`, `android` and `ios`, each once, 8 names at most; another name is left out with a warning |
| `id` with `android` | required: an Android application ID, 1 to 100 characters, at least two parts separated by `.`, each starting with a letter and made of letters, digits and `_` |
| `id` with `ios` | required: a bundle identifier, 1 to 100 letters, digits, `.` or `-`, at least two parts separated by `.`, none empty, none starting with `-`. An app for both `android` and `ios` keeps both rules (`io.github.someone.viewer` does) |
| `android-permissions` | 32 at most, each 1 to 100 letters, digits, `.` or `_` |
| `requires` | 8 at most, each written like `cmd` (`.` or `./` and a path of plain names), without `...`; not the application's own `cmd` |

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
- On a Mac, the app bundle's icon (an `.icns`) is made from the square PNGs of 16, 32, 64, 128, 256, 512 or 1024 pixels; without one of these, the app has macOS's plain icon. Give a 512 or 1024-pixel PNG for a sharp icon in the Dock and Launchpad.
- In `icons`, a `*` stands for any characters in the last name of a path (`packaging/icons/viewer-*.png`). A pattern that matches nothing is a warning; a plain path that does not exist is an error. A pattern that is only `*` is refused. Links and folders are refused.

### Android: `platforms`

An `[[app]]` with `android` in `platforms` can also be installed on an Android phone (`soft android install`). Without the computer's own platform (`linux` on Linux, `macos` on a Mac), the application is installed there as a plain program without a menu entry. Only `soft.toml` makes an application one for phones; the `packaging/` layout gives the computer's own platform only.

- **The tool** comes from your `go.mod`: a direct requirement of `github.com/rm4n0s/glutter` (v1.17.16 or newer) means Glutter's `glutter-android`; else a direct requirement of `golang.org/x/mobile` means `gomobile`. Soft runs it with `go run <tool>@<version>`, at the version your `go.mod` requires. A `go.mod` with a `replace` directive is refused, as `go install <package>@<version>` refuses one.
- **With `glutter-android`** the app's ID is your `id`, the name under its icon your `name`, its icon your largest square PNG of 48 pixels or more (without one, the tool's own icon and a warning), and its permissions your `android-permissions`.
- **With `gomobile`** the label, icon and permissions are gomobile's own: your package's `AndroidManifest.xml` and `assets/icon.png`. Soft reads the manifest only for the names of its `<uses-permission>`, to say them before the build; `android-permissions` is then left out with a warning.
- **C code**: the build may use cgo, with the NDK's compiler, for your own C files and the NDK's system libraries (`c`, `m`, `dl`, `log`, `android`, `EGL`, `GLESv2`, `GLESv3`, `vulkan`, `aaudio`, `OpenSLES`, `mediandk`, `camera2ndk`, `jnigraphics`, `z`). A package that links any other library (`-l<name>`) or asks `pkg-config` is refused before the build, with the library's name: Android does not have it.
- The phone must be 64-bit (`arm64-v8a` or `x86_64`): the tools build for those.
- Both tools write version code 1; `adb install -r` takes an update of the same code, so updates work, and Soft's list keeps your real version.

### iOS: `ios` in `platforms`

An `[[app]]` with `ios` in `platforms` can also be installed on an iPhone, an iPad or an iOS
Simulator from a Mac (`soft ios install`). Only `soft.toml` makes an application one for iOS.

- **The tool** is Glutter's `glutter-ios`: your `go.mod` must require `github.com/rm4n0s/glutter`
  directly, v1.17.16 or newer. Applications of `golang.org/x/mobile`, or of no toolkit Soft knows,
  get no iOS build. Soft runs the tool with `go run -mod=mod` inside a copy of your module, at the
  version your `go.mod` requires; a `go.mod` with a `replace` directive is refused.
- **The app** gets your `id` as its bundle identifier, your `name` under its icon, your module's
  version (`v1.4.2` gives `1.4.2`), and your largest square PNG of 167 pixels or more as its icon
  (without one, Glutter's own icon and a warning).
- **Signing** is the user's: a build for a device is signed with the user's own Apple development
  team, and one for the Simulator ad hoc. Nothing in your module takes part in it.

### Without `soft.toml`: the `packaging/` layout

When your module has no `soft.toml`, Soft looks, for each program `<name>` it built, for `packaging/<name>.desktop`. If it is there, the program gets a menu entry:

- From the `[Desktop Entry]` group Soft takes `Name`, `Comment`, `Categories`, `Keywords`, `Terminal` and `StartupWMClass`, with the rules above. `Type` must be `Application`.
- Every other key is left out with a warning, `Exec`, `TryExec`, `Path`, `Icon` and the actions among them: the menu entry always starts the program Soft installed, by its full path, and nothing else.
- The id is the program's name.
- The icons are every `packaging/icons/<name>-*.png` and `packaging/icons/<name>.png`, and the first that exists of `packaging/icons/<name>.svg`, `packaging/<name>.svg` and `packaging/logo.svg`.

### Being found: the topic `soft-app`

Discover, in all three programs, searches GitHub for repositories with the topic `soft-app`. To be found, add the topic `soft-app` to your repository on GitHub (the gear beside "About" on its page), and keep `soft.toml` and `go.mod` at the root of its default branch: Discover reads both from there to show your applications and their platforms before anybody installs, and to know the module path to install. A repository whose `soft.toml` breaks a rule is listed with the reason, so check it with `soft install` of your own repository first. Only the first 20 results of a search are read this way, ordered by stars; of the profiles' list, the first 200. The topic gives no trust: users see what your `soft.toml` says and may have your code reviewed before they install it.

### What Soft never takes from a module

Soft treats everything in a module as written by a stranger. A module never chooses what is run (the menu entry starts the installed program, with no arguments) or where a file goes (every file name comes from the checked `id`). Soft writes no file outside the user's menu and icon folders and never writes over a menu entry or an icon that it did not write itself.

## For users: installing with Soft

### The commands

```sh
soft install github.com/someone/viewer                     # a repository: Soft lists its programs and asks which
soft install --app Viewer github.com/someone/viewer        # the program of the app named Viewer (or its id)
soft install --all github.com/someone/viewer               # every program of the repository
soft install github.com/someone/viewer/cmd/viewer          # one package, the latest version
soft install github.com/someone/viewer/cmd/viewer@v1       # the newest v1.x.y; update keeps to v1
soft install github.com/someone/viewer/cmd/viewer@v1.4.2   # exactly this version: pinned
soft install github.com/someone/tools/...                  # every program of a module
soft install --no-desktop github.com/someone/viewer/cmd/viewer

soft list                 # name, version, query, menu entry, and what the last check found
soft update --check       # look for updates; changes nothing
soft update               # install every update
soft update viewer        # only this one
soft update --self        # update Soft's own programs
soft info viewer          # everything Soft knows of it, its files among it
soft remove viewer        # the program, its menu entry and its icons
soft open viewer          # start it; a command-line program opens in a terminal

soft search               # the soft-app repositories of your profiles
soft profile              # the GitHub users and organizations Discover lists
soft profile add acme     # add one; --token also reads a token for its private repositories
soft profile edit --token acme      # set or replace its token (--no-token removes it, --login renames)
soft profile remove acme  # remove it and its token
soft search image viewer  # GitHub's repositories with the topic soft-app that match the words
soft search --all viewer  # all Go repositories that match
soft github key set       # store a GitHub token in the desktop's keyring (optional)

soft key set              # store your Claude API key in the desktop's keyring
soft review viewer        # Claude reviews the code of viewer (asks first)
soft about viewer         # Claude finds out about viewer and its developer (asks first)
soft review --last viewer # the kept review, without asking Claude again
soft review github.com/someone/viewer   # review a module before you install it
```

- **A repository** is a module path without a package: Soft downloads it, reads its `soft.toml`, and lists its programs, the desktop applications first (their names, ids and comments) and then the command-line programs. One program is installed without asking; for several, `soft` asks on the terminal (`Install which?`, numbers separated by commas, or `all`), and `tsoft` and `gsoft` show a checkbox for each. Without a terminal, name them with `--app` (repeatable, by name or id) or take them all with `--all`. Listing a repository runs none of its code: it only asks the Go command for its packages.
- **Open** starts an installed program, by its full path and with no arguments, only when you ask: `soft open <name>`, `o` in `tsoft`, the Open buttons of `gsoft`. A program whose `soft.toml` says `terminal = true`, or that has no menu entry, opens in a new terminal window, which stays open until you press Enter after the program ended. The terminal is the setting `terminal.command` when you set it (such as `wezterm start --`, `kitty` or `/opt/term/term -e`: Soft adds the program's command after it), else `xdg-terminal-exec`, else the first it finds of ptyxis, kgx, gnome-terminal, konsole, xfce4-terminal, foot, kitty, alacritty and xterm. On a Mac it is Terminal (macOS may ask once whether Soft may control Terminal).
- Soft remembers the version you asked for and asks the same question on every update: `latest` follows new releases, `v1` stays in v1, a branch follows the branch. An exact version pins the program; install it again with another version to change that.
- `soft update` asks the Go command what each query means now (`go list -m`), through your own Go setup: by default the module proxy, or the repository itself for private modules. Only the module's path and the query leave your computer.
- A program whose file was deleted is shown as `missing`; `soft update` installs it again.
- Soft manages only the programs it installed. A program of the same name that `go install` put there is replaced, as `go install` would; one that Soft installed from another package is refused until you remove it.
- If a menu entry or icon of the same name exists and Soft did not write it, the install stops before anything changes. Move the file away, or use `--no-desktop`.
- **Programs that an application requires.** An application may need another program of its repository to work, and its `soft.toml` says so. The list of a repository's programs shows it (`[requires viewer-cli]`). When you install the application, Soft installs the required programs first, at the same version, and says `installed viewer-cli v1.4.2, which viewer requires`; if one of them cannot be installed, the application is not installed either. A required program that is already installed is left as it is; `soft update` keeps it up to date like any program. `soft remove viewer-cli` is refused while `viewer` is installed: remove `viewer` first, or both at once (`soft remove viewer viewer-cli`). `soft info viewer` says what it requires.

### Phones: installing on Android

An application whose `soft.toml` lists `android` among its platforms can be built for an Android phone and installed on it. The app on the phone is separate from the program on the computer: installing on a phone installs nothing on the computer, and the other way round.

**What it needs**:

1. **The Android SDK** with `platform-tools` (adb), `build-tools` (zipalign and apksigner) and the `ndk`. Install them with Android Studio's SDK Manager, or `sdkmanager "platform-tools" "build-tools;<version>" "ndk;<version>"`. Soft finds the SDK at `--android-sdk`, else `SOFT_ANDROID_SDK`, else `ANDROID_HOME`, else `ANDROID_SDK_ROOT`, else `~/Android/Sdk` (on a Mac `~/Library/Android/sdk`); when something is missing, it says which `sdkmanager` package to install.
2. **A Java JDK**, with `java` in `PATH` (the Android tools need it).
3. **The phone**: in its settings, About phone, tap "Build number" seven times to turn on the developer options; there, turn on "USB debugging". Connect it by USB and accept the prompt that asks whether this computer may debug it. `soft android devices` then says `ready`. A phone that says "not allowed yet" waits for that prompt. Only 64-bit phones are supported.

**Installing**:

```sh
soft android devices                                      # serial, model, Android version, state
soft android install github.com/someone/viewer            # asks which application, then asks before the build
soft android install --device R5CX12AB github.com/someone/viewer@v1.4.2   # with several phones, name one
soft android list                                         # what Soft installed on the phone
soft android update --check                               # look for updates of the phone's apps
soft android update                                       # build and install them (asks before each build)
soft android open viewer                                  # start it on the phone
soft android remove viewer                                # uninstall it from the phone
```

Before each build Soft says what it will build, with which tool and version (and where that tool comes from), on which phone, and which permissions the app asks for, and asks; `--yes` answers for scripts, and without a terminal and without `--yes` nothing is built. The build runs the tool, never code of the module, in a copy of the module in Soft's state folder, and the app is installed with `adb install -r`, which keeps its data on an update. Soft installs only an app whose ID the phone does not have yet or that Soft installed there itself, and removes, updates and opens only the apps of its list for that phone.

In `tsoft`, `p` opens the Phones page; in `gsoft`, the Phones page of the rail. Both list the phones (`Tab`, or the menu, chooses one) and the apps Soft installed on the chosen phone, with install, check, update, open and remove.

**The signing key**: Android installs an update of an app only when it is signed with the same key as the installed app. Soft makes one key at your first install on a phone (RSA, 3072 bits, valid for 30 years), keeps it in the desktop's keyring, and signs every app for every phone with it. **Back it up**: with a new key, the apps you installed can only be removed and installed again, which loses their data on the phone.

```sh
soft android key                          # whether a key is stored
soft android key export ~/soft-key.pem    # write it to a file (mode 0600; an existing file is not written over)
soft android key import ~/soft-key.pem    # store it on a new computer
soft android key import --replace ~/other.pem   # replace the stored key (asks: the apps signed with the old one lose their updates)
```

`gsoft` has the same in its Settings page (Android: Export… and Import…). Keep the file safe: whoever has it can sign updates of your apps. During a build the key is written to two files of mode `0600`, which are removed as soon as the app is signed.

### iOS: installing on an iPhone, an iPad or the Simulator

An application whose `soft.toml` lists `ios` among its platforms can be built on a Mac for an
iPhone, an iPad or an iOS Simulator and installed there. As on Android, the app is separate from
the program on the computer.

**What it needs**:

1. **A Mac with Xcode**, the full app from the App Store (not only the command-line tools),
   opened once so that it installs its parts; `xcode-select -p` must name a folder inside
   `Xcode.app`. The Simulator needs a Mac with Apple silicon. Add a Simulator in Xcode, Settings,
   Components, if it has none.
2. **For a device, an Apple ID in Xcode**: Xcode, Settings, Accounts, `+`, Apple ID. A free Apple
   ID is enough (its "Personal Team"). Then, on that account, Manage Certificates, `+`, Apple
   Development. Soft finds the team from that certificate; with certificates of several teams, set
   the one to use: `soft settings ios.team ABCDE12345`. `soft ios team` says the team Soft would
   sign with, and where it found it. Soft never sees your Apple ID or its password; the first build
   may make the keychain ask whether `codesign` may use your key.
3. **The device**: connect it with its cable, unlock it and answer "Trust" when it asks whether to
   trust this computer. Turn on Developer Mode: Settings, Privacy & Security, Developer Mode (the
   entry appears once Xcode has seen the device), then restart it and confirm.
   `soft ios devices` then says `ready`.

**Installing**:

```sh
soft ios devices                                  # UDID, name, model, iOS version, device or simulator, state
soft ios install github.com/someone/viewer        # asks which application, then asks before the build
soft ios install --device "iPhone 17" github.com/someone/viewer   # a Simulator, or one device of several, by name or UDID
soft ios list                                     # what Soft installed there, and when each profile ends
soft ios update --check                           # look for updates and for profiles about to end
soft ios update                                   # build and install them, and renew what is about to end (asks)
soft ios open viewer                              # start it on the device, or in the Simulator
soft ios remove viewer                            # uninstall it
```

Without `--device`, Soft takes the only device that is ready, else the only booted Simulator. A
Simulator that is shut down is booted when it is needed, and left running. Before each build Soft
says what it will build, with which tool and version, the team that signs it and where it goes, and
asks; `--yes` answers for scripts. For a device, Xcode registers the device and the bundle
identifier with your team and makes a provisioning profile; the app is then built and installed,
and keeps its data on an update. Soft installs only an app whose bundle identifier is not on the
device yet or that Soft installed there itself, and removes, updates and opens only the apps of its
list.

**The first app of a team** on a device does not open until you trust its developer: on the
device, Settings, General, VPN & Device Management, tap the Apple Development entry and choose
Trust. Soft says so after the install, and again if the device refuses to open the app.
When you remove the last app of a team from a device, iOS forgets that trust, and the next app of
the team asks for it again.

**An app that closes at once on an iPhone or iPad**: Glutter v1.17.17 and older call a macOS-only
method of the Metal layer, so a Glutter app built with them aborts as it opens on a real device
(the Simulator lets it through). Soft installs the app as it is; it opens once its module requires
Glutter v1.17.18 or newer.

**Renewing every 7 days**: the profile of a free Apple ID lasts 7 days, and an app whose profile
ended no longer opens. `soft ios list` shows when each ends; a check marks an app `expiring` 2 days
before its end and `expired` after it, and `soft ios update` renews them (the same version, built
and signed again). A free team also has limits: 3 of your apps on a device at a time, and 10 new
bundle identifiers a week; Soft says which one was reached.

**A Simulator shut down right after a remove**: an app that ran since the Simulator booted comes
back if the Simulator is shut down within a few seconds of its removal (Xcode 27.2). Soft no
longer has it in its list, so it then refuses to install over it; remove it with
`xcrun simctl uninstall <udid> <bundle identifier>`, and wait a moment before shutting the
Simulator down.

In `tsoft`, the Phones page (`p`) lists the iOS devices and Simulators after the Android phones
(`Tab` chooses one); in `gsoft`, the Phones page's menu has them, a Simulator marked as one. Both
have the same keys and buttons as for a phone (`u` renews an app whose profile is about to end;
`gsoft` shows a Renew button on it), and say what to do for a device that is not ready.

### Discover: finding applications on GitHub

Discover lists **the applications of your profiles** (the repositories with the topic `soft-app` of the GitHub users and organizations you added; a new Soft has `rm4n0s`, Soft's author, which you may remove) and **searches GitHub** for more: among the repositories with the topic `soft-app`, or among all Go repositories (`--all`, `Tab` in `tsoft`, the chip "All Go repositories" in `gsoft`). Each result shows its stars, its last update, its license, whether it is archived, its address (shown, never opened) and, for the first 20 (200 of your profiles' list, which holds all their `soft-app` repositories, up to the 1000 GitHub gives a search), what Soft read from its default branch: the desktop applications of its `soft.toml` and their platforms, "no soft.toml" (it installs as command-line programs), or why its `soft.toml` is refused, and its module path when it is not the repository's. From a result:

- **Install** installs its module, at its latest version, through the same choice of programs as `soft install` of a repository; `soft install <module>` does the same from the command line.
- **Review…** and **About…** ask Claude about the module before you install it (`soft review <module>`, `soft about <module>`), as for an installed program; the reports are kept by module.

Only the words you typed (256 characters at most) and the logins of your profiles go to GitHub, with the topic or the language added, when you search; never as you type. The topic `soft-app` is set by each repository's author, so a result is a stranger's code like any module: read what its `soft.toml` says and ask for a review when in doubt.

**A GitHub token** is optional. Without one, GitHub allows 10 searches a minute; when the limit is reached, Soft says until when. With a token, GitHub allows 30. Make a fine-grained token on GitHub (Settings, Developer settings, Personal access tokens) with the access "Public repositories" and no permission: Soft only searches public repositories. Store it with `soft github key set`, or paste it into the settings of `tsoft` or `gsoft`; it is kept in the desktop's keyring and sent to `api.github.com` only. `soft github key remove` removes it.

### Profiles: your own and private applications

A **profile** is a GitHub user or organization whose repositories with the topic `soft-app` Discover lists first. Add, edit and remove profiles with `soft profile`, with `Ctrl+P` on Discover in `tsoft`, or with the chips of Discover in `gsoft` (tap one to edit it, its × removes it, "Add profile…" adds one); 20 at most.

**Private repositories.** Give a profile a token, and Discover lists the private repositories that the token can read too, and reads their `soft.toml` and `go.mod` through GitHub's API with it. Make a fine-grained token on GitHub (Settings, Developer settings, Personal access tokens) for that user or organization, with read access to "Contents" and "Metadata" of the repositories you want listed. It is kept in the desktop's keyring, one item per profile, and sent to `api.github.com` only; the database keeps only whether a profile has one. Removing the profile removes its token.

A profile with a token says so: "· token" on its chip in `gsoft` (its dialog says whether one is stored, with "Remove the token", which removes it at once; the token itself is never shown, so the field stays empty), "(token)" in `tsoft`, `yes` in `soft profile`. While a profile is saved, `gsoft` says so: when the keyring is locked, the desktop asks for its password in a window of its own, and Soft gives up after 2 minutes without an answer. Under the profiles, Discover says what each token read: "rm4n0s: its token reads 5 private repositories", or, in red, that it reads none. Then the token cannot see them: a fine-grained token needs "Repository access" to those repositories (or "All repositories") with "Metadata: read" and "Contents: read"; a classic token needs the `repo` scope. A token that GitHub refuses fails the list with GitHub's refusal.

**Installing a private module** is the Go command's work, with your own git access, as `go install` of a private module is: Soft gives the Go command `GOPRIVATE` with your own value followed by `github.com/<login>/*` of each profile with a token, so that those modules are fetched from their repository and their names go to no proxy or checksum database. Git then needs access to the repository: an SSH key on GitHub and

```sh
git config --global url."git@github.com:".insteadOf "https://github.com/"
```

or a credential helper that knows a token (`gh auth setup-git` does it). Soft never gives a profile's token to git. When git has no access, the install fails with the Go command's output, which says why.

### Copying an error

When something fails, you can copy what failed, to paste it into a bug report: `y` in `tsoft` (`Ctrl+Y` where `y` would be typed into a field); in `gsoft`, "Details" of the failure dialog shows it, to select with the mouse and copy with a right click. The text is the sentence Soft showed, the Tag and route of each error, and the output of the operation that failed.

**Copying text in `gsoft`.** Every text of `gsoft` (its pages, its dialogs and its report windows) can be selected: drag the mouse across it, then right-click the selection and choose "Copy" (Ctrl+C copies it too). A right click elsewhere offers "Select all"; after it, copy with Ctrl+C. There are no Copy buttons. It holds no key or token: no error of Soft ever does.

### Updating Soft

`soft update --self`, the row "Soft" at the end of `tsoft`'s settings (`Enter`), and "Update Soft" in `gsoft`'s settings update Soft's own programs (`soft`, `tsoft` and `gsoft`, those that Soft installed) like any other program: to what their version query means now. When a check found a newer Soft, `gsoft` shows a banner on Programs with "Update Soft". A program that runs keeps running as it was: the new version runs from its next start. Soft programs installed with `go install` only are not Soft's to update: install them with `soft install github.com/rm4n0s/soft` (it asks which) to update them from Soft.

### Reviews and about: asking Claude

When you ask, Soft sends the source of an installed program to Claude, Anthropic's language model, and keeps its answer:

- **A review** looks through the code for vulnerabilities and for what you should know before you run the program: what it sends over the network and where, which files and credentials it reads or writes, what it starts, telemetry, obfuscated or downloaded code. You get a verdict (no concerns, concerns, dangerous), a summary and findings by severity, each with its file and line and what to do.
- **About** finds out what the program is (what it does, its license, where it runs, what it needs) and who develops it: a person or an organization, its public profile, its other projects, how active the project is, and the sources of these facts. Claude may search the web for the project and its developer; only public, professional facts are asked for.

Before you can ask:

1. **Choose a model**: `soft settings llm.model claude-opus-5-5`, or in the settings of `tsoft` and `gsoft`. Opus gives thorough reviews; Sonnet is cheaper and faster; Haiku is much cheaper, enough for about but weak for reviews; Fable is the most capable and the most expensive. With `none`, the default, nothing is ever sent.
2. **Store your API key** from [console.anthropic.com](https://console.anthropic.com): `soft key set` reads it without showing it, or paste it into the settings of `tsoft` or `gsoft`. It is kept in the desktop's keyring (GNOME Keyring, KWallet, or KeePassXC with its Secret Service on; on a Mac, the login Keychain), and nowhere else. The requests are billed to your Anthropic account.

**What is sent**: the program's module as the module cache holds it, the text files only: the README, the license, `go.mod` and `soft.toml` first, then the other files, tests last. Links, binary files, files over 256 KiB and the folders `vendor`, `testdata`, `node_modules`, `target`, `.git` and every dot folder are left out. A review sends at most 1 MiB, about at most 256 KiB. Before anything leaves your computer, Soft says how many files, how large, about how many tokens, to which model, and what was left out, and asks; `soft` takes `--yes` for scripts, and without a terminal and without `--yes` it sends nothing.

**What a review cannot promise**: it is advice from a model that read code written by others, and that code can try to mislead it. A review with no concerns is no guarantee; Soft says so under every review.

The last review and the last about of each program are kept: `soft info` shows the date and verdict of the last review, `--last` prints the kept report, and the details in `tsoft` and `gsoft` show them.

**Reading and copying a report.** In `gsoft` a report opens in a window of its own when it ends, and again with "Open review" or "Open about" on its card in the details (the card shows the verdict, the start of the summary and the findings counted by severity). The window lists the report's parts on the left, the summary, each finding with its severity and place, and what was sent (for about: the summary, the license and platforms, what it needs, the developer, the sources), and shows the part you select on the right, so a long report needs no long scroll. The chips above the list keep the findings of one severity, `↑` and `↓` move in the list, and every text can be selected with the mouse and copied with a right click's "Copy". Drag the line between the two sides to give the list more or less room, and double-click it for its first width; the line beside the details on the Programs page works the same, and keeps its width while `gsoft` runs. In `tsoft`, `y` on a report's page copies the whole report through the terminal (OSC 52), as `y` copies an error; `soft review --last <name>` prints it for a pipe.

### The terminal UI: `tsoft`

`tsoft` shows the list of your programs, with their versions, their states and their menu names, and does what the commands do with keys:

| Key | What it does |
|---|---|
| `↑` `↓` `j` `k`, `PgUp` `PgDn`, `Home` `End` | Move in the list |
| `Enter` | The details of the selected program: its package, query, times and files |
| `i` | Install: type a repository or `<package>[@<version>]`, then `Enter`; for a repository of several programs, `Space` ticks the ones to install and `Enter` installs them |
| `c` | Look for updates |
| `u`, `U` | Update the selected program, every program |
| `d` | Remove the selected program (asks) |
| `r`, `a` | Review the selected program, find out about it (asks before it sends); on the report, `y` copies it |
| `o` | Open the selected program; one that needs a terminal opens in a new terminal window |
| `l` | The whole output of the last install, check, update or remove |
| `p` | Phones: the phones, then the iOS devices and Simulators (`Tab` chooses one) and the apps Soft installed on the chosen phone, with `i`, `c`, `u`, `U`, `d` and `o` as on the list; `p` again asks `adb` again; before each build a page says what will be built and asks (`y` builds) |
| `/` | Discover: your profiles above the results; type words and `Enter` searches, `Tab` switches between `soft-app` and all Go repositories, `↓` goes into the results; there `Enter` installs the selected one, `r` and `a` review it or find out about it, and `/` goes back to the field. `Ctrl+P` opens the profiles: `a` adds, `e` edits (the login, the token drawn as `•`), `t` removes the selected profile's token at once, `d` removes the profile |
| `y`, `Ctrl+Y` | Copy the failure shown to the clipboard |
| `s` | The settings: `Enter` or `Space` changes the selected one, and opens a field for the terminal; `Enter` on the key's or the GitHub token's row asks for it, drawn as `•`; `Enter` on the last row, "Soft", updates Soft |
| `?` | Every key |
| `Esc` | Back |
| `q`, `Ctrl+C` | Quit; asks while something runs, and quitting cancels it |

One install, check, update or remove runs at a time; while it runs, the lower part shows what the Go command prints. `tsoft` needs a terminal of 60×16 cells at least, and honors `NO_COLOR`.

### The desktop app: `gsoft`

`gsoft` has four pages. **Programs** lists your programs with their icons, versions and states, with Update, Open and Remove on each row, and Install…, Check for updates and Update all above the list; a click on a row shows its details beside it (drag the line between them to make them wider or narrower), with Open, "Review the code…" and "About…", and a card of each report kept that opens it in its own window. Installing a repository of several programs asks which in a dialog with a checkbox, an icon, a name, an id and a comment for each. While an operation runs, a progress bar shows its stage, the Go command's output can be opened, and Cancel stops it. **Discover** has a search field, the chip "All Go repositories" and Refresh, a chip for each profile and "Add profile…", and a card for each result with Install, Review… and About…; it shows your profiles' applications when it is first opened. **Phones** asks `adb` for the phones, and on a Mac Xcode for the iOS devices and Simulators, when it is shown and on Refresh, has a menu to choose one when there are several, and lists the apps Soft installed on the chosen phone with Update, Open and Remove, and "Install on phone…" and "Check for updates" above them; before each build a dialog says what will be built and asks. **Settings** has every setting below, the terminal (a field and Save), the Claude API key and the GitHub token (each a field that hides what you type, Save and Remove), the Android signing key (whether it is stored, Export… and Import…), on a Mac the iOS team (the setting `ios.team` and the team Soft found), the folders, and the version with "Update Soft". A failure is shown in a dialog with Details, which shows what a bug report needs, ready to select and copy.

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
| `terminal.command` | a command line of at most 200 characters | empty | The terminal Open runs command-line programs in; Soft adds the program's command after it. Empty: Soft finds one |
| `ios.team` | ten letters or digits, or empty | empty | The Apple development team that signs builds for an iOS device. Empty: the team of your Apple Development certificate |
| `llm.model` | `none`, `claude-opus-5-5`, `claude-sonnet-5-5`, `claude-haiku-5-5`, `claude-fable-5-2` | `none` | The Claude model of reviews and about; with `none`, nothing is sent |

### Folders

| What | Where | Change it with |
|---|---|---|
| Programs | `GOBIN`, else the first folder of `GOPATH` with `/bin` (usually `~/go/bin`) | `--bin-dir`, `SOFT_BIN_DIR` |
| Menu entries | `~/.local/share/applications`; on a Mac, app bundles in `~/Applications` | `--data-dir`, `SOFT_DATA_DIR`, `XDG_DATA_HOME` (Linux) |
| Icons | `~/.local/share/icons/hicolor` | the same |
| Soft's database, log and lock | `~/.local/state/soft` | `--state-dir`, `SOFT_STATE_DIR`, `XDG_STATE_HOME` |

The Go command is `--go`, else `SOFT_GO`, else `go` in `PATH`. The Android SDK is `--android-sdk`, else `SOFT_ANDROID_SDK`, else `ANDROID_HOME`, else `ANDROID_SDK_ROOT`, else `~/Android/Sdk` (on a Mac `~/Library/Android/sdk`). The list of apps on each phone, iOS device and Simulator is in Soft's database, beside the list of programs, with the end of each iOS app's profile.
