# Soft: Implementation guide

This file breaks the milestones in `docs/SPEC.md` §22 into small steps. Each step is one unit of work for one coding agent session. Work goes strictly top to bottom. Every finished step is recorded in `docs/IMPLEMENTED.md`.

**Who this is for**: coding agents (and humans) implementing Soft. You don't need to read the whole file; you need the Rules below and the one step you're doing.

---

## Rules

### Before you start a step

1. **Find your step.** It's the first step in this file that has no entry in `docs/IMPLEMENTED.md`. Do only that step. Never work on two steps at once, and never skip ahead.
2. **Read, in this order:**
   1. `CLAUDE.md`, all of it.
   2. The whole step in this file.
   3. Every section of `docs/SPEC.md` listed under **Read**.
   4. `AI_GUIDE.md` of `github.com/rm4n0s/errors` (in the Go module cache), the first time you write error code in a session.
   5. For a step that uses a library (Glutter, Bubble Tea, Lip Gloss, `golang.org/x/sys`), the APIs the step names, in the library's source in the Go module cache (`go list -m -f '{{.Dir}}' <module>`); for Glutter also its `docs/GUIDE.md`. Read the source instead of trusting memory: these libraries change.
3. **Create the branch** from the local `main` (the spec and this plan were written on `feat/spec` and are on `main`):
   ```sh
   git switch main
   git switch -c feat/step-<id>-<slug>     # e.g. feat/step-1.4-manifest
   ```

### While you work

4. **Do exactly the step's Tasks.** Don't do work that belongs to a later step, even if it looks easy. If a later step will need a hook, leave only a comment: `// TODO(step 2.2): ...`.
5. **Follow CLAUDE.md.** In particular: `rm4n0s/errors` for every error, no cgo, no UI import under `internal/core` or `internal/app`, the "Hostile input" section, isolated folders and no network in every test and script.
6. **Match `go install`.** Where the Go command has the behavior (which folder a program goes to, how a program is named, what a version query means), match it unless the spec says otherwise, and test it against the real Go command when the step has **Go command tests**.
7. **Glutter gaps.** When Glutter is missing something or has a bug, work around it in Soft, mark the code with `// Glutter: <what and why>`, add an entry to `docs/GLUTTER-ISSUES.md` (create it if it doesn't exist), and mention it in the report (CLAUDE.md "Glutter").
8. **Small rounds.** One task, its tests, `go build ./... && go vet ./<package>`, the package's tests; then the next. Run `scripts/checks.sh` at the end, not after every task.
9. **Stop and ask the user** when any of these happens:
   - the step is ambiguous
   - the spec looks wrong, or a decision is needed that it does not make
   - a tool is missing (give the exact install command, e.g. `sudo dnf install sway grim`)
   - a new dependency seems necessary
   - something needs `sudo`
   - a check still fails after a real attempt to fix it
   - the step says **ask the user**

   Never weaken or delete a test, skip a check, or mark a step done just to get unblocked. **Manual checks** don't stop the work: follow CLAUDE.md "Working through the steps". When a step does not say how something small looks (a spacing, a helper's name), choose the simplest thing and go on; when it does not say something that changes behavior (what is written where, what is refused), that is this rule.

**Processes you start.** Every Go command, Soft instance, compositor or `tmux` server you start for a test, a proof or a check is stopped when you are done with it: run it under `timeout -k`, in its own process group, and stop it from `t.Cleanup` or `defer` in Go code. Before you finish a step, check with `pgrep -a` that nothing you started is still running. The user works on this desktop and sees every stray window.

**Isolation.** Nothing you run may use the user's real Soft folders, programs folder, menu or icons, or the network (SPEC §18.1). Go tests call `storagetest.Isolate(t)` (step 0.3) and `gotooltest` (step 1.1); scripts run the programs through `scripts/isolated.sh` (step 0.3).

### Finishing a step

10. **The standard checks must all pass.** `scripts/checks.sh` (step 0.1) runs them from the repo root, in this order, each heavy one through `scripts/heavy.sh`:
    ```sh
    test -z "$(gofmt -l cmd internal)"
    go vet ./...
    golangci-lint run
    GOMEMLIMIT=3GiB go test -race -p 2 -tags debug_mode ./...
    CGO_ENABLED=0 go build ./...
    CGO_ENABLED=0 go test ./...                  # the tests again, as a release build
    scripts/error-tags.sh --untested             # from step 0.2
    ```
    If the step lists **Display tests**, run them too: `scripts/heavy.sh --alone -- scripts/headless-wayland.sh -- go test -race -tags 'soft_display debug_mode' <packages>`. Golden tests have `Golden` in their name; update them one package at a time (`go test ./internal/tui -run Golden -update-goldens`), because a package that does not define the flag fails when it gets it.
11. **Proofs.** Only when the step has a **Proof** item:
    - Produce exactly the files it lists, in `docs/implemented-proof-images/`, named `<id>-<name>.<ext>` (e.g. `2.4-install.txt`, `4.2-programs.png`), with the method the step gives ("Proof methods" below).
    - **Open every proof** (the Read tool shows images and text) and check that it shows what **Proof** describes. If it doesn't, fix the code. The step isn't done.
    - Never draw, edit, crop or write a proof any other way, and never reuse an older one.
12. **Record the step.** On the step branch, add an entry to `docs/IMPLEMENTED.md`, using the format at the top of that file. Embed or link the proofs.
13. **Commit on the step branch.** Use one commit per step, with the message `Step <id>: <imperative summary>`:
    ```sh
    git add -A && git commit -m "Step 1.4: Add the manifest"
    ```
    Check `git status --short` first, so that no stray file (a built program, a temporary fixture) goes in. The last step of a milestone has a second commit after it, `Set the development version to 0.<n+2>.0-dev` (CLAUDE.md "Git and GitHub"); the step says so.
14. **Merge every finished step into `main`; publish to GitHub once per milestone.**
    - Merge a step only after rules 10–13 are complete: checks green, proof verified, `IMPLEMENTED.md` entry committed. Never collect several steps into one merge, and never leave a finished step only on its branch.
    - A step counts as finished when its commit is on the local `main` and tagged `step-<id>`; start the next step from there.
    ```sh
    git switch main
    git merge --ff-only feat/step-1.4-manifest
    git tag step-1.4
    git branch -d feat/step-1.4-manifest
    ```
    - **Publish a milestone.** When the last step of a milestone (a `## M<n>` section below) is merged, tag it with the milestone's version and push `main` and the tags, **without asking the user** (CLAUDE.md "Git and GitHub": `M<n>` is `v0.<n+1>.0`). That last step also set `devVersion` to `0.<n+2>.0-dev`. The milestone counts as published when that commit is on `origin/main`.
    ```sh
    git tag -a v0.<n+1>.0 -m "M<n>: <title>"
    git push origin main
    git push origin --tags
    ```
    If `--ff-only` fails, rebase the step branch onto `main`, run the standard checks again, and retry. If a push is rejected or fails (authentication, network), retry a few times; if it keeps failing, stop and tell the user. Don't start the next milestone's first step until the milestone's push succeeded.
15. **Report to the user.** Give the step id, a two-line summary, the check results, the proof paths, new `docs/GLUTTER-ISSUES.md` entries, new manual checks, and the commit hash now on `main` (and, at the end of a milestone, that it is on `origin/main`). Then start the next step.

### Proof methods

| | Method | How |
|---|---|---|
| T | Transcript | The output of a command, saved as text: `scripts/transcript.sh <out.txt> -- <command>` (step 0.4). It removes temporary paths and timings, so the file is stable. For Soft's own commands it is `scripts/cli-proof.sh <fixture folder> -- '<command>'...` (step 2.4), which builds `soft` and runs the commands in `scripts/isolated.sh --proxy <fixture folder>`; the fixture modules of the command line are in `cmd/soft/testdata/proxy` |
| U | TUI capture | `scripts/tui-proof.sh <out.txt> [--size 100x30] [--proxy <fixture folder>] [--before '<command>']... [--keys '<tmux keys>' \| --text '<text>' \| --wait '<regex>']... -- [tsoft args]` (step 3.1): `soft` and `tsoft` are built, the `--before` commands set the run up (`soft install …` from the proxy of `--proxy`), the TUI runs isolated in a private `tmux` server, gets the keys, and the screen is saved as text |
| G | Golden | A golden file made by a `Golden` test (PNG through Glutter's software renderer, text for the TUI and the menu entries), copied to the proofs folder by the step's command |
| D | Desktop screenshot | `scripts/proof.sh <out.png> [--size 900x600] [--after <seconds>] [--x11] [--proxy <fixture folder>] [--before '<command>']... [--during '<command>']... -- [gsoft args]` (step 4.1): the desktop app runs isolated in a headless compositor and `grim` saves the screen. `--before` sets the run up (`soft install …`), `--during` acts while the window is shown; with `--x11` the app runs on Glutter's X11 backend under Xvfb, so that `--during` can click and type with `xdotool` (step 4.2: no tool here types into a Wayland window) |
| S | Simulator screenshot | On macOS with Xcode: the step's script installs into a Simulator of this Mac through `scripts/isolated.sh` and saves its screen with `xcrun simctl io <udid> screenshot <out.png>`; the app is removed and the Simulator shut down afterwards, whatever happened |

### Traps

- Every failure site has its **own** Tag, written as a string literal at the call of `errors.New`, `errors.NewErr` or `errors.NewErrf`. Two sites with one Tag fail the checks. No helper function that builds errors.
- An error that already came from `rm4n0s/errors` is returned as it is. Wrap only errors of the standard library and of other libraries.
- Every new Tag needs a test that asserts its **route**, or `scripts/error-tags.sh --untested` fails.
- A route starts at the function the test called.
- The module cache is read-only on disk: a test that lets the Go command fill one under `t.TempDir()` needs `GOFLAGS=-modcacherw` (`gotooltest` sets it), or the cleanup of the folder fails.
- No Go file may hold an invisible character (archtest rule 9). Write such text with escapes: `"\uFFFD"`, `"\x1b[31m"`, `"\u202E"`.
- A `cd` in one shell command stays for the next ones. Use absolute paths, or start every command with `cd /home/dev/ai-projects/github-projects/soft &&`.
- `git` state: work only on the step's branch; never commit on `main`.

---

## M0: Foundations

### Step 0.1: The module and the checks
- **Read**: SPEC §4.1, §20; CLAUDE.md.
- **Tasks**: `go.mod` (`github.com/rm4n0s/soft`, Go 1.27) with `github.com/rm4n0s/errors`; `internal/app/version.go` (`devVersion`, `Version()`); `cmd/soft`, `cmd/tsoft`, `cmd/gsoft`, each printing its version for `--version` and otherwise saying that it is not built yet (a usage mistake exits with 2, any other error with 1); `.golangci.yml`; `.gitignore`; `scripts/heavy.sh` (the machine-wide slots) and `scripts/checks.sh` (rule 10; a check whose script does not exist yet is skipped with a line that says so).
- **Tests**: `versionFrom` on release tags, pseudo-versions and development builds; `run` of each program for `--version`, an unknown flag, an unexpected argument, a closed output stream and no flag, each error by its route.

### Step 0.2: Architecture tests and the error-tag tool
- **Read**: SPEC §4.2.
- **Tasks**: `internal/archtest`: `CheckBoundaries` (rules 1–6, 8, 9) and `ScanTags` (rule 7) over the module's Go files, parsed without building them; `internal/archtest/cmd/errortags`; `scripts/error-tags.sh [--untested] [--all]`; `docs/ERROR-TAGS-UNTESTED.md` is read when it exists. Two tests run both over Soft itself.
- **Tests**: a fixture module that breaks each boundary rule; a fixture module with tested, untested, excepted, non-literal, package-level and twice-created Tags; the source errors by route; the command's flags, outputs and exit paths.

### Step 0.3: Storage
- **Read**: SPEC §5, §18.1.
- **Tasks**: `internal/core/storage`: `Resolve(Flags, env) (Dirs, error)` (state and data; the programs folder is resolved later with the Go command, step 2.1, but its flag and variable are read here); `Ensure`; `WriteFileAtomic`; `ReadFile` with a size limit; `Acquire`/`Release`, the lock of §5.4; the path of the database (`Dirs.DatabaseFile()`). `storage/storagetest.Isolate(t)`: folders and an environment under `t.TempDir()`. `scripts/isolated.sh [--keep] -- <command>`. Adds `golang.org/x/sys`.
- **Tests**: the resolution table; folder and file modes; every step of the atomic write failing, with the old content kept and no temporary file left; read limits; the lock (a second holder is refused with the first one's program and PID, release and take again); `Isolate` leaves no variable pointing into the real home.

### Step 0.4: Safe text and the log
- **Read**: SPEC §17, §19.
- **Tasks**: `internal/core/sanitize`: `Display(s, max)`; `Clean(s) bool`-style check used by §8.3 (`HasUnsafe`). `internal/core/logging`: `ParseLevel` and `Open`, a `slog` JSON logger over a file that starts over past 1 MiB and keeps the full one as `.1`. `scripts/transcript.sh`.
- **Tests**: `Display` on escape sequences, bidirectional overrides, zero-width characters, invalid UTF-8, the cut, and a sweep proving that nothing unsafe gets through; levels, a logged error read back with its route, rotation, each write failure by route.
- **Finish**: this is the last step of M0: after it, set `devVersion` to `0.2.0-dev` in its own commit, then publish `v0.1.0` (rule 14).

## M1: Core

### Step 1.1: The Go command
- **Read**: SPEC §7.1, §7.2, §18.1.
- **Tasks**: `internal/core/gotool`: `Tool` (the path of `go`, the working folder, the environment), `Find`, `Env`, `Install`, `Resolve`, `Download`; output passed on by lines and its tail kept; the process group killed when the `ctx` ends. `gotool/gotooltest`: `Require(t)`, `NewProxy(t)` with `Add(module, version, files)` (writes `list`, `.info`, `.mod`, `.zip`) and `Env()`.
- **Go command tests**: install a tiny fixture module from the proxy and run nothing of it; resolve `latest` before and after a second version is added; download gives the folder with the files; a module that does not exist, a package that is not `main`, an unreadable answer and a cancelled `ctx`, each by its route.

### Step 1.2: Arguments and build information
- **Read**: SPEC §6, §7.3.
- **Tasks**: `internal/core/pkgarg`: `Parse(arg) (Arg, error)` with `Package`, `Query`, `Pinned()`, `String()`. `internal/core/binfo`: `Read(path) (Info, error)`.
- **Tests**: the table of §6, each refusal by route; `Pinned` on versions, prefixes and names; `binfo.Read` on a program built from the proxy, on a text file, and on a program without a module version.

### Step 1.3: The TOML parser
- **Read**: SPEC §8.2.
- **Tasks**: `internal/core/toml`: `Parse(data []byte) (Table, error)`, where a value is a `string`, `int64`, `bool`, `[]any`, `Table` or `[]Table`, and every error has the line.
- **Tests**: each kind of value; comments; arrays over lines; each escape; each unsupported thing of TOML refused with its Tag and line; duplicate keys and tables; invalid UTF-8.

### Step 1.4: The manifest
- **Read**: SPEC §8.1, §8.3.
- **Tasks**: `internal/core/manifest`: `App` and `Read(ctx, moduleDir, modulePath) ([]App, []Warning, found bool, error)` for `soft.toml`: the keys, the checks of §8.3 with a Tag each, unknown keys as warnings, icon paths and patterns resolved to files inside the module.
- **Tests**: a full manifest; each rule of §8.3 broken, by route; unknown keys; patterns that match some, none; a path with `..`, an absolute one, a link.

### Step 1.5: The fallback layout
- **Read**: SPEC §8.4.
- **Tasks**: `manifest.Fallback(ctx, moduleDir, pkg, name) (*App, []Warning, error)`: reads `packaging/<name>.desktop` (a small reader of the Desktop Entry format: groups, keys, the escapes of values and lists) and finds the icons of the layout. `manifest.For(ctx, moduleDir, modulePath, programs)` chooses between the manifest and the fallback and gives the `App` of each program.
- **Tests**: a `.desktop` file with every key taken and every key left out (an `Exec` never comes through); `Type` other than `Application`; no file; each icon place; the choice between both ways.

### Step 1.6: Icons
- **Read**: SPEC §9.
- **Tasks**: `internal/core/icons`: `Load(ctx, files) (Set, []Warning, error)` reads and checks each file and classifies it (`Themed` by size, `Scalable`, `Other`); `Set.Plan(id, dataDir)` gives the files to write (target path, content) and the value of `Icon`, and the best file for a UI.
- **Tests**: PNGs of theme sizes, of other sizes, not square, too big, not a PNG; an SVG with a declaration, a doctype, comments; a second SVG; two PNGs of one size; a link and a folder; the plan in each case of §9.

### Step 1.7: The menu entry
- **Read**: SPEC §10, §17.
- **Tasks**: `internal/core/desktop`: `Entry`, `Render(Entry) []byte` (the escapes, the quoting of `Exec`), `Desktop` (an interface) with `Check(entry, plan, owned)`, `Install(ctx, entry, plan, owned) (files, error)` and `Remove(ctx, program, files)`; the Linux implementation in `_linux.go`, `DesktopUnsupported` elsewhere; a fake for the tests of `internal/app`.
- **Tests**: golden files of entries (every line, optional lines left out, a path with a space and with a `%`), checked with `desktop-file-validate` when installed; somebody else's entry or icon in the way; an update that drops an icon size removes the old file; removing leaves an entry that is no longer Soft's; the modification time of the theme folder.

### Step 1.8: The database
- **Read**: SPEC §11.
- **Tasks**: `internal/core/store`: `Program`, and `Store` over the SQLite database (`modernc.org/sqlite`, added with `go get` in this step): `Open(ctx, dirs)`, `Close`, `Programs(ctx)`, `Get(ctx, name)`, `Put(ctx, program)`, `Delete(ctx, name)` and `SetChecked(ctx, name, available, at)`, each change in one transaction; `Setting(ctx, key)`, `Settings(ctx)` and `SetSetting(ctx, key, json)`; the schema and `user_version`; archtest rule 10 and the driver in the allowed dependencies.
- **Tests**: no database (no programs, and no file made by reading); a round trip with and without a menu entry; the order; `Put` replacing a program and its files; `Delete` taking the files with it; settings set, replaced and read, an unknown key kept; a higher `user_version`; a file that is not a database; a database held by another connection (`StoreBusy`); the mode of the file; each failure by route.

### Step 1.9: The settings and the autostart entry
- **Read**: SPEC §13.1, §10.1.
- **Tasks**: `internal/core/settings`: `Schema()`, `Snapshot` (`Bool`, `String`), `Parse(key, text)` for the command line, the checks, reading a snapshot from the values the store gives (a wrong saved value follows its default). `internal/core/desktop`: `Autostart` with `Write(ctx, program path, icon)` and `Remove(ctx)`, the entry as a golden file; the autostart and runtime folders in `storage` and in `storagetest.Isolate`.
- **Tests**: every setting's default, kinds and choices; each refusal by route; wrong saved values; the autostart entry written, written again with another path, removed, somebody else's file in the way, checked with `desktop-file-validate` when installed.
- **Finish**: the last step of M1: set `devVersion` to `0.3.0-dev`, publish `v0.2.0`.

## M2: Application and command line

### Step 2.1: The application and install
- **Read**: SPEC §12.1, §13, §4.3.
- **Tasks**: `internal/app`: `Options`, `Open`, `Close`, `Programs`, the progress events, `Install`. The staging folder; the order of §12.1; nothing changed by a failure before step 7.
- **Tests**: over the fake Go command and the fake desktop: a first install, an install again, a pattern with two programs, `--no-desktop`, a name taken by another package, each failure of steps 3 to 7 by route with what is on disk afterwards, the lock held by another.
- **Go command tests**: one scenario with the real `go`, the proxy and the real `desktop` in a temporary data folder: a module with a manifest and icons is installed and its menu entry and icons are where §10 says.

### Step 2.2: Check, update and remove
- **Read**: SPEC §12.2–12.4.
- **Tasks**: `Check` (four at a time, `errors.Async`; one question for programs that share a module and a query; 60 seconds for each; what it found recorded in the database), `Update`, `Remove`.
- **Tests**: each state of `Check`; what is recorded after a check, after a failed one and after an install; a question that takes too long; an update that changes the icons; a pinned program; a failure of one program among three (`errors.All`); removing; a name that is not installed; the route of a check's error across its goroutine.
- **Go command tests**: install v1.0.0 as `latest`, add v1.1.0 to the proxy, check, update, remove.

### Step 2.3: Sentences, words and flags
- **Read**: SPEC §13.
- **Tasks**: `app.Message(err)` with a sentence for every Tag a command can return (`TestEveryTagHasAMessage`), the words, `app.ParseFlags`, `Flags.Options`, `Usage`. `app.Settings()` and `app.Set` with the effect of `login.start` (§13.1), and each setting's label and one-line explanation.
- **Tests**: every sentence filled in from metadata with hostile values; the words; the flags; each setting set and read back; `login.start` writing and removing the entry, a failure leaving the setting as it was, `gsoft` missing from the programs folder.

### Step 2.4: The command line
- **Read**: SPEC §14.
- **Tasks**: `cmd/soft`: the commands and their output, text goldens. `scripts/isolated.sh --proxy <fixture dir>`: makes a proxy from fixture modules (a small Go program under `internal/core/gotool/gotooltest/cmd/mkproxy`) and sets the Go environment for it.
- **Tests**: each command's output as a golden over the fake application; exit statuses; `--json`.
- **Proof** (T): `2.4-install.txt`, `2.4-update.txt`, `2.4-list.txt`, `2.4-remove.txt`, `2.4-settings.txt`: the real `soft` installing, checking, updating, listing and removing a fixture application with a logo from a proxy on disk; the transcript of the install also lists the menu entry and prints it.

### Step 2.5: The guide
- **Tasks**: `README.md` (what Soft is, how to install it, the commands) and `docs/GUIDE.md` (for the author of an application: `soft.toml`, the `packaging/` layout, icons; for the user: the commands, the folders). A test keeps the guide's `soft.toml` example parsing.
- **Finish**: the last step of M2: set `devVersion` to `0.4.0-dev`, publish `v0.3.0`.

## M3: TUI

### Step 3.1: The frame and the list
- **Read**: SPEC §15; Bubble Tea v2 and Lip Gloss v2 in the module cache.
- **Tasks**: `internal/tui`: the model over the small interface it declares for the application, the header, the list, the footer, moving, "Terminal too small", `NO_COLOR`; `tui.Run`; `cmd/tsoft`; the test harness (keys, sizes, text goldens); `scripts/tui-proof.sh`.
- **Tests**: goldens of the list (empty, some programs, an update available, cut columns), moving, sizes.
- **Proof** (U): `3.1-list.txt`.

### Step 3.2: Operations
- **Tasks**: install (the field), check, update, update all, remove (the question), the progress area, one operation at a time, cancelling, the failure sentence, the whole output with `l`. Operations run as `tea.Cmd`s handed over through `errors.Async`.
- **Tests**: each key over the fake application; the route of an operation's error from `Model.Update`; progress messages; quitting while an operation runs.
- **Proof** (U): `3.2-install.txt` (a real install from a proxy, finished), `3.2-update.txt`.

### Step 3.3: Details, settings and help
- **Read**: SPEC §13.1, §15.
- **Tasks**: the details of a program, the settings page, the checks that `updates.check` starts (with a fake clock in tests), the help with every key, the last polish.
- **Tests**: goldens of each; a setting changed with `Enter`; a check started at the start and at its interval, not while an operation runs.
- **Proof** (U): `3.3-details.txt`, `3.3-settings.txt`, `3.3-help.txt`.
- **Finish**: the last step of M3: set `devVersion` to `0.5.0-dev`, publish `v0.4.0`.

## M4: Desktop

### Step 4.1: The window and the list
- **Read**: SPEC §16; Glutter's `docs/GUIDE.md` and the widgets the step uses.
- **Tasks**: `internal/gui`: the theme, the window, the list with icons (PNG and SVG as Glutter draws them; a placeholder otherwise), the empty state; `gui.Run`; `cmd/gsoft`; `internal/gui/testutil`; `scripts/headless-wayland.sh` and `scripts/proof.sh`.
- **Tests**: widget tests and PNG goldens of the list (empty, some programs with icons, light and dark).
- **Proof** (G, D): `4.1-programs.png` (golden), `4.1-window.png` (the real window in the headless compositor).

### Step 4.2: Operations
- **Tasks**: the install dialog, check, update, update all, remove (the question), progress with the output panel, Cancel, the failure dialog, details. The runner of operations hands them over through `errors.Async`.
- **Tests**: each button over the fake application; the route of an operation's error; goldens of the dialogs and of the progress.
- **Proof** (D): `4.2-install.png` (a real install from a proxy, finished, the new program in the list with its logo).

### Step 4.3: The settings page
- **Read**: SPEC §13.1, §16.2.
- **Tasks**: the Settings page (the groups, the explanations, the folders and the version), `ui.theme` taking effect at once, settings read again when the window gets the focus.
- **Tests**: widget tests of each switch and choice over the fake application; goldens, light and dark.
- **Proof** (G): `4.3-settings.png`.

### Step 4.4: Tray, start at login and checks by itself
- **Read**: SPEC §16.2, §16.3, §10.1; Glutter's tray, notifications and window APIs.
- **Tasks**: the tray icon and its menu; the close button with and without `tray.enabled`; the question before quitting during an operation; `--background`; one `gsoft` at a time over the socket of the runtime folder (in `internal/app` or its own core package, without Glutter, so that it is tested without a window); the autostart entry written again at the start; checks that `updates.check` starts, the mark on the tray icon and the notification.
- **Tests**: over `gluttertest`'s fake tray and notifications and a fake clock: each case of the close button, the tray's menu, a check at the start and at the interval, one notification for a check that found updates and none for one that did not or failed; a second instance showing the first one's window, a leftover socket.
- **Display tests**: `soft_display`: the real window hidden to the tray of the headless compositor and shown again by a second `gsoft`.
- **Proof** (D): `4.4-tray.png`. What only a real desktop shows (the tray of GNOME and of KDE, the start at login) goes to `docs/MANUAL-CHECKS.md`.

### Step 4.5: Soft's own logo and manifest
- **Tasks**: `packaging/logo.svg` and `packaging/icons/soft-<size>.png` (drawn by `internal/gui/icon` with `go generate`; a test fails when they are not current), the window's and the tray's icon, `soft.toml` of Soft itself (`gsoft`, and `tsoft` with `terminal = true`), a test that reads it with `manifest.Read`.
- **Proof** (D): `4.5-window.png`.
- **Finish**: the last step of M4: set `devVersion` to `0.6.0-dev`, publish `v0.5.0`.

## M5: Release

### Step 5.1: The whole path
- **Tasks**: one test with the real `go` that walks a fixture desktop application through its life with the real `soft` program: install, list, a new version, check, update (an icon size dropped), remove; nothing is left in the folders afterwards. `desktop-file-validate` on what was written.
- **Proof** (T): `5.1-life.txt`.

### Step 5.2: The security pass and the guide
- **Tasks**: `docs/SECURITY.md`: each rule of SPEC §17 with the test that proves its refusal (a test checks that every named test exists); read every place that takes text or a path from a module once more; the README and the guide brought up to date with the three programs.
- **Finish**: the last step of M5: set `devVersion` to `0.7.0-dev`, publish `v0.6.0`.

## M6: Claude and the key

### Step 6.1: The keyring
- **Read**: SPEC §7.6, §13 "Key", §14 `soft key`, §18.1; the Secret Service API (its D-Bus interfaces, in godbus's terms) and godbus's `Conn`, `Object`, `Signal`, `Export`.
- **Tasks**: `go get github.com/godbus/dbus/v5@v5.2.4`; `internal/core/keyring`: `Keyring` over a session bus (its address from the environment given, never the process's), `Status`, `Get`, `Set`, `Remove`, with the default collection, the attributes of §7.6, the `plain` session and prompts; `keyring/keyringtest`: a fake Secret Service exported on a private bus the test starts (`dbus-daemon` with a configuration that starts no service), with a locked collection and a prompt that can be dismissed. `app`: `KeyStatus`, `SetKey`, `RemoveKey` (the keyring an option, a fake in tests); `soft key [set | remove]` (reading the key without echo on a terminal, through `golang.org/x/sys/unix`). CLAUDE.md and archtest: the new dependency, only under `internal/core/keyring` (rule 11).
- **Tests**: against the fake service: store, read, replace and remove the key; status without reading the secret; a locked collection unlocked by the prompt, a dismissed prompt, no service on the bus, no key, a key with a space; each failure by its route. The key never appears in an error, in the log or in what `soft` prints. `soft key` goldens over the fake application.
- **Proof** (G): `6.1-key.txt` (the goldens of `soft key`, `soft key set` and `soft key remove`).

### Step 6.2: The model setting and the Claude client
- **Read**: SPEC §7.5, §13.1; the Go SDK's README and the parts it names (streaming, structured outputs, server tools, refusals and fallbacks, errors), in the module cache.
- **Tasks**: `go get github.com/anthropics/anthropic-sdk-go/v2`; the setting `llm.model` (with `none`); `internal/core/claude`: `Client` (key, model, base URL, timeout), `Ask(ctx, Request) (Answer, error)` streaming one request with adaptive thinking, effort `high`, `max_tokens` 64000, the fallback where the model has it, a JSON schema for the answer and, when asked, the web search tool; `pause_turn` continued; the answer checked against the schema and bounded; `ClaudeRefused`, `ClaudeAnswerCut`, `ClaudeAnswerInvalid` and the SDK's errors by kind (key refused, rate limit, overloaded, network) with their own Tags. No `ANTHROPIC_*` variable reaches the SDK. CLAUDE.md and archtest: the SDK only under `internal/core/claude` (rule 11).
- **Tests**: against a fake Messages API on `127.0.0.1`, port 0: the request as sent (model, thinking, effort, schema, tools, fallback, no key in the URL, the key in its header), a streamed answer read and checked, a `pause_turn` continued, a refusal with its category, an answer cut, an answer that breaks the schema, a key refused, a cancelled `ctx`, an `ANTHROPIC_BASE_URL` in the environment that changes nothing; each by its route. The setting's choices and its default.

### Step 6.3: What is sent, and the database version 2
- **Read**: SPEC §7.5 "What is sent", §11.
- **Tasks**: `internal/core/source`: `Choose(ctx, dir, Limits) (Selection, error)`: the files in the order of §7.5, what is left out and why, the size and the estimate of tokens, links and files outside the folder refused. `internal/core/store`: version 2 (the migration from 1 in one transaction: `toolchain`, `kind`, `reports`), `PutReport`, `Reports(program)`; `store.Program` gets `Kind` and `Toolchain`; the rest of Soft follows the rename.
- **Tests**: the order and the limits of a selection (a file over 256 KiB, binary, invalid UTF-8, the folders left out, the total limit and the count limit, a link, a folder that is a link), a module that is all left out; a database of version 1 brought to 2 with its programs and settings kept, a database of version 3 refused, a report replaced and removed with its program; each failure by its route.
- **Finish**: the last step of M6: set `devVersion` to `0.8.0-dev`, publish `v0.7.0`.

## M7: Reviews and about

### Step 7.1: The operations and the command line
- **Read**: SPEC §12.5, §12.6, §13, §14.
- **Tasks**: `app.Review`, `app.About`, `app.Reports`: the order of §12.5 (model and key first, the source, the question, the request, the report kept), progress stages `Sending` and `Waiting`, the prompts and the schemas of §7.5, the words and sentences of the reports and the new Tags. `soft review`, `soft about` (`--yes`, `--last`), `soft info` with the last review.
- **Tests**: over fakes of the keyring, of Claude and of the Go command: a review kept and shown, about with its developer and sources, no model chosen, no key, a no to the question (nothing sent), a refusal, an answer with hostile text (made safe when shown), a program not installed, a report of an older version; the goldens of both commands, `--last` and `--yes`, and `soft` without a terminal and without `--yes`.
- **Proof** (G): `7.1-review.txt`, `7.1-about.txt` (the goldens of the commands).

### Step 7.2: The TUI
- **Read**: SPEC §15.
- **Tasks**: `r` and `a` with their question, the report page, the last review on the details page, the model in the settings and the key field (`•` for each character).
- **Tests**: text goldens of the question, of a review and of about, of the details with a report and of the key field; the keys over the fake application; a no sends nothing; the key never drawn.
- **Proof** (G): `7.2-review.txt`, `7.2-key.txt` (goldens).

### Step 7.3: The desktop app
- **Read**: SPEC §16.1, §16.2.
- **Tasks**: "Review the code…" and "About…" in the details, the question dialog, the report in the details, the Language model group of Settings (the model, the key field that hides what is typed, Save, Remove, whether a key is stored).
- **Tests**: PNG goldens of the dialog, of a review and of about in the details, of the Language model group (light and dark); the buttons over the fake application; Cancel; the key never in a widget's text after Save.
- **Proof** (G): `7.3-review.png`, `7.3-settings.png` (goldens).

### Step 7.4: The security pass of the language model, and the guide
- **Tasks**: `docs/SECURITY.md`: the rules of SPEC §17 about the Claude API, the model's answer and the key, with the tests that prove their refusal; read every place that takes the model's answer or the key once more; the README and the guide: choosing a model, storing the key, a review and about, what is sent, what a review cannot promise.
- **Finish**: the last step of M7: set `devVersion` to `0.9.0-dev`, publish `v0.8.0`.

## M8: Pick and open

### Step 8.1: A repository as the argument, and the picker
- **Read**: SPEC §6, §7.2, §12.1, §13, §14.
- **Tasks**: `gotool.Packages`; an argument that is a module (`go list -m` knows it) is picked from: the `[[app]]` entries for Linux, then the other `main` packages (at most 100); one is taken, several are asked through `InstallOptions.Pick`; the picked packages installed at the module's version. `soft install --app <name|id>... --all`, the question on a terminal, `InstallPickNeeded` without one; their sentences.
- **Tests**: over fakes of the Go command: a module of one app (no question), of an app and two command-line programs, without `soft.toml` (its `main` packages), with an app for Android only (not listed on the desktop), with nothing to install; a package path as before; `--app` by name and by `id`, an unknown `--app`, `--all`; with the real `go` and the proxy on disk, a fixture module of two programs; `soft` goldens of the question and of `InstallPickNeeded`.

### Step 8.2: Opening a program
- **Read**: SPEC §12.7, §13.1, §17.
- **Tasks**: `internal/core/launch`: `Start(path, env)` (detached, a new session, the home folder, no standard streams, no `SOFT_` variables) and `StartInTerminal(path, name, terminal)` (the shell line of §12.7 with the path and the name as arguments; `terminal.command`, else `xdg-terminal-exec`, else the list, each with its way to take a command); `launch/launchtest`. The setting `terminal.command` (the text kind of settings, checked). `app.Open`; `soft open`; archtest rule 6.
- **Tests**: over `launchtest`: an app with a window, `terminal = true`, a program without `[[app]]`, a missing file, a name not installed, no terminal found, `terminal.command` with words, a path and a name with spaces, quotes and `$` that stay arguments; the shell line itself run with `/bin/sh` on a fixture program that prints, with the `read` answered; the text setting good and refused.

### Step 8.3: The TUI
- **Read**: SPEC §15.
- **Tasks**: the picker page (a checkbox for each program, `Space`, `Enter`); `o`; the text field of `terminal.command` in Settings.
- **Tests**: text goldens of the picker and of the settings with the field; the keys over the fake application; a picker answered with nothing ticked installs nothing.
- **Proof** (G): `8.3-pick.txt` (goldens).

### Step 8.4: The desktop app
- **Read**: SPEC §16.
- **Tasks**: the picker dialog (icons, names, ids, comments, checkboxes, apps first); Open on each row and in the details; the Terminal group of Settings.
- **Tests**: PNG goldens of the picker (light and dark) and of a row with Open; the buttons over the fake application; Cancel.
- **Proof** (G): `8.4-pick.png` (golden).

### Step 8.5: The security pass of picking and opening, and the guide
- **Tasks**: `docs/SECURITY.md`: Open (only on the user's request, the full path, no arguments, the shell line's arguments), `go list` running nothing, with their tests; the README and the guide: installing from a repository, Open, the terminal, `soft.toml`'s `terminal`.
- **Finish**: the last step of M8: set `devVersion` to `0.10.0-dev`, publish `v0.9.0`.

## M9: Discover

### Step 9.1: GitHub
- **Read**: SPEC §7.6, §22, §17; GitHub's REST documentation of repository search and of rate limits.
- **Tasks**: `internal/core/github`: `Search(ctx, query, page)`, `Featured(ctx)`, `Raw(ctx, repo, branch, file)`; bounded answers, made safe; the rate limit and its reset; the token in `Authorization` to the API only; base URLs that tests give. The GitHub token's item in `keyring`.
- **Tests**: against a fake server on `127.0.0.1`: the requests as sent (the query, the topic, the user agent, the token only to the API), a page of results, hostile names and descriptions, an answer too large or not JSON, a rate limit, a refusal, no server, a cancelled `ctx`, a raw file too large; the token item beside the others in the fake Secret Service.

### Step 9.2: Discover in the application and the command line
- **Read**: SPEC §11, §12.6, §13, §14, §22.
- **Tasks**: `app.Featured`, `app.Search` (`soft-app` or all Go), `app.Inspect` (the first 20, four at a time: `soft.toml` through the manifest's checks, the module from `go.mod`); `store` version 3: reports by module, from version 2; `ReviewModule`, `AboutModule`, `ModuleReports`; the GitHub token's methods. `soft search [--all] [--json] [<words>]`, `soft github key [set|remove]`, `soft review|about <module[@version]>`.
- **Tests**: over a fake GitHub and fakes of Claude and the Go command: the featured list, a search of each kind, results with a valid, a refused and no `soft.toml`, a module path that differs, no `go.mod`; version 2 brought to 3 (two programs of one module); a review before an install shown after it; `soft` goldens.
- **Proof** (G): `9.2-search.txt` (goldens).

### Step 9.3: The TUI
- **Read**: SPEC §15, §22.
- **Tasks**: the Discover page (`/`): the featured list, the search field, `Tab`, `Enter` (the picker), `r`, `a`; the GitHub token's row in Settings.
- **Tests**: text goldens of the page (featured, results, a rate limit, no results); the keys over the fake application; the token never drawn.
- **Proof** (G): `9.3-discover.txt` (goldens).

### Step 9.4: The desktop app
- **Read**: SPEC §16, §22.
- **Tasks**: the Discover page in the rail: the featured list, the search field and its switch, result cards (stars, update, license, apps and platforms, archived), Install, Review…, About…, Refresh; the GitHub group of Settings.
- **Tests**: PNG goldens of the page (featured, results; light and dark); the buttons over the fake application; the token never in a widget's text after Save.
- **Proof** (G): `9.4-discover.png` (golden).

### Step 9.5: The security pass of Discover, and the guide
- **Tasks**: `docs/SECURITY.md`: GitHub's answers as hostile text, the token, the words sent, with their tests; the README and the guide: Discover, the topic `soft-app` for developers, the token.
- **Finish**: the last step of M9: set `devVersion` to `0.11.0-dev`, publish `v0.10.0`.

## M10: Android

### Step 10.1: The manifest's platforms and the database version 4
- **Read**: SPEC §8.1, §8.3, §11, §21.1.
- **Tasks**: `manifest`: `platforms` (`linux`, `android`, others left out with a warning; `["linux"]` by default and for the `packaging/` layout), `android-permissions`, the Android application ID and permission rules with their Tags; an application without `linux` gets no menu entry on the computer. `store` version 4: the table `android_apps`, brought from version 3 in one transaction; `PutAndroidApp`, `RemoveAndroidApp`, `AndroidApps(device)`, `AndroidDevices()`, and the check's record per phone.
- **Tests**: the new keys, good and refused, each by its route; a manifest written for a newer Soft (an unknown platform); an application for Android only; version 3 brought to 4 with its programs, reports and settings; a phone's apps kept, replaced, removed, listed by phone; a row Soft cannot read.

### Step 10.2: The Android SDK, the phones and the signing key
- **Read**: SPEC §5.1, §7.4, §7.6, §21.2, §21.3; `adb help`, `apksigner help` and `zipalign` as the SDK documents them.
- **Tasks**: `internal/core/android`: `Find` (the folders of §5.1, the newest build-tools and NDK, `java` in `PATH`, what is missing named with its `sdkmanager` package), `Phones` (`adb devices -l` and `getprop`, read within bounds), `Installed`, `Install` (the phone's refusal and its reason), `Uninstall`, `Align`, `Sign`, `Signer`; output by lines and its tail; the process group killed when the `ctx` ends. The signing key: made with the standard library (RSA 3072, a certificate for 30 years), as PEM, and back. `keyring`: the functions take their item (the Claude key, the signing key). Archtest rule 6 (`os/exec` in `gotool` and `android`). `android/androidtest`: a fake runner with phones, their apps, states and refusals.
- **Tests**: over the fake runner: each command as sent (no argument starting with `-` from a module or a user), phones in every state, getprop answers that are too long or hostile, each refusal of `install` by its route, a missing SDK piece, a cancelled `ctx`; the key made, written as PEM and read back, a PEM that is not a key; both keyring items side by side in the fake Secret Service.

### Step 10.3: The Android tools and the build
- **Read**: SPEC §7.2, §21.1, §21.4; `glutter-android` in the module cache (its `build` flags), and gomobile's documentation for `gomobile build`.
- **Tasks**: `gotool`: `ModFile` (`go mod edit -json`) and `RunTool` (`go run <tool>@<version>`, for the two module paths only). The choice of the tool and its version, `replace` refused; the cgo check of D33 (`gotool.Deps`). The build of §21.4 step 5: the work folder (`0700`), the copy of the module (links refused, bounded), the key's files and their removal whatever happens, the two tools' commands, `Align`/`Sign` for gomobile, `Signer` checked; the `AndroidManifest.xml` permissions of a gomobile application. `gotooltest`: fixture modules `github.com/rm4n0s/glutter` and `golang.org/x/mobile` whose commands write a small APK and record their arguments, and fixture applications of each kind.
- **Tests**: with the real `go` and the proxy on disk: a Glutter and a gomobile fixture built through the fake tools (the arguments they got, the APK signed), no key file left after a success, a failure and a cancellation; a module with `replace`, with neither tool, with a Glutter too old, too large, with a link; a hostile `AndroidManifest.xml`; a fixture that links a C library Android lacks, one that asks `pkg-config`, one with its own C files (built).

### Step 10.4: The operations and the command line
- **Read**: SPEC §12, §13, §14, §21.4–21.6.
- **Tasks**: `AndroidPhones`, `AndroidApps`, `AndroidInstall` (the order of §21.4, the question, the stage `Signing`), `AndroidCheck`, `AndroidUpdate`, `AndroidRemove`, `AndroidOpen`, `SigningKeyStatus`, `ExportSigningKey`, `ImportSigningKey`; `--android-sdk` and `SOFT_ANDROID_SDK`; their sentences. `soft android devices|install|list|update|remove|open|key`; the picker for a module (its `[[app]]` entries with `android`).
- **Tests**: over fakes of the phones and the tools: an install with its question (yes, no, `--yes`, no terminal), an app of somebody else refused before the build, a second phone, no phone, an unauthorized phone, a 32-bit phone, the phone's refusals; check without the phone; an update; a remove of an app already gone; key export (an existing file kept), import, `--replace`; the `soft` goldens.
- **Proof** (G): `10.4-android.txt` (the goldens of `soft android`).

### Step 10.5: The TUI
- **Read**: SPEC §15, §21.6.
- **Tasks**: the Phones page (`p`): the phones and `Tab`, the apps of the chosen phone, `i`, `c`, `u`, `U`, `d`, `o`, the question page.
- **Tests**: text goldens of the page with no phone, one, several, an unauthorized one, and of the question; the keys over the fake application; a no builds nothing.
- **Proof** (G): `10.5-phones.txt` (goldens).

### Step 10.6: The desktop app
- **Read**: SPEC §16, §21.6.
- **Tasks**: the Phones page in the rail; "Install on phone…", Open, Update, Remove, "Check for updates", "Refresh"; the question dialog; the signing key in Settings with Export… and Import… (file dialogs).
- **Tests**: PNG goldens of the page (no phone, a phone with apps; light and dark) and of the question; the buttons over the fake application; Cancel; the key never in a widget's text.
- **Proof** (G): `10.6-phones.png` (golden).

### Step 10.7: The security pass of Android, and the guide
- **Tasks**: `docs/SECURITY.md`: the rules of SPEC §17 about the Android tools, `adb`, a phone's apps and the signing key, with the tests that prove their refusal; read every place that runs a tool or `adb` or touches the key once more; the README and the guide: what a phone needs, `soft.toml`'s `platforms`, installing on a phone, backing up the key. A manual check in docs/MANUAL-CHECKS.md: a real phone, a real SDK, a Glutter application installed, updated and removed.
- **Finish**: the last step of M10: set `devVersion` to `0.12.0-dev`, publish `v0.11.0`.

## M11: Profiles, copied errors and updating Soft

The user, 2026-11-28: "remove the list of rm4n0s projects and let user add github profiles that will show the list of projects with soft-app topic"; "I want them to be able to add profiles to show private projects. Also don't put only add/remove but also edit to put keys to pull information for private projects"; "put also a button to copy errors"; "create a button to update soft from soft". Decisions: a new Soft starts with the profile `rm4n0s`, which the user may remove; profiles are added, edited and removed on Discover and with `soft profile`; a private module is installed with the user's own git access, Soft marking the profile's modules private to the Go command (D41, D42, SPEC §22.4).

### Step 11.1: Profiles in the core
- **Read**: SPEC §7.6, §11, §17, §22.
- **Tasks**: `store` version 5: the table `profiles` (login, position, whether it has a token), `rm4n0s` in a new database and in one brought from version 4; `Profiles`, `PutProfiles` (the whole list in one transaction). `keyring`: the item of a profile's token (`GitHubProfileToken(login)`). `github`: `ValidLogin`, `ProfilesQuery`, `Repo.Private`, `Contents` (a file of a repository through the API, with the token, for private repositories). `gotool`: `GoEnv.GOPRIVATE` and `Tool.WithEnv`.
- **Tests**: version 4 brought to 5 with its programs, reports, settings and phones; a list kept, reordered, emptied; the default without a file; logins good and refused; the query of several logins; `Contents` as sent (the token to the API only, the media type, the branch), not found, too large, refused; a profile's token beside the other items in the fake Secret Service, two profiles' tokens apart.

### Step 11.2: Profiles in the application and the command line
- **Read**: SPEC §12, §13, §14, §22.
- **Tasks**: `app.Profiles`, `AddProfile`, `EditProfile` (login, token set or removed), `RemoveProfile` (its token too); `app.FromProfiles` in place of `Featured`: one search for the profiles without a token (with the GitHub token, when there is one), one for each profile with its own token, merged by stars; `Inspect` reads a private result's files through the API with the token that found it. The Go command gets `GOPRIVATE` with `github.com/<login>/*` of each profile with a token, after the user's own. `app.ErrorText` (the sentence, each Tag and route, the output) for the UIs' copy. `soft profile [add [--token] <login> | edit [--login <new>] [--token | --no-token] <login> | remove <login>]`, `soft search` without words lists the profiles' applications.
- **Tests**: over a fake GitHub, the keyring's fake and the fake Go command: each operation and its refusals by route (a login refused, a duplicate, too many, a missing profile, a token refused), a rename that moves the token, a remove that takes the token; the searches as sent (which token to which query); a private result inspected through the API; `GOPRIVATE` merged with the user's; `ErrorText` of a single and a joined error; the `soft` goldens.
- **Proof** (G): `11.2-profiles.txt` (goldens).

### Step 11.3: The TUI
- **Read**: SPEC §15, §22.
- **Tasks**: Discover shows the profiles above the results; `Ctrl+P` (or `P` in the results) opens the Profiles page: the list, `a` adds, `e` edits (login and token, the token typed hidden), `d` removes (asks), `esc` back. `y` copies the error shown (a failure page, a notice, Discover's failure) to the clipboard (OSC 52), and says so.
- **Tests**: text goldens of Discover with profiles and with none, of the Profiles page and its forms; the keys over the fake application; the token never drawn; `y` copies `ErrorText`.
- **Proof** (G): `11.3-profiles.txt` (goldens).

### Step 11.4: The desktop app
- **Read**: SPEC §16, §22.
- **Tasks**: Discover shows a chip for each profile (a key icon when it has a token; tapping it edits, its × removes after a question) and "Add profile…"; the profile dialog (login, token hidden, "Remove the token"); with no profile, a sentence that says how to add one. Every failure dialog and Discover's failure get "Copy", which puts `ErrorText` on the clipboard and says so.
- **Tests**: PNG goldens of Discover with profiles and with none, of the profile dialog, of a failure dialog with Copy (light and dark); the buttons over the fake application; the token never in a widget's text after Save; Copy puts the text on the fake clipboard.
- **Proof** (G): `11.4-profiles.png` (golden).

### Step 11.5: Updating Soft from Soft
- **Read**: SPEC §12.2, §12.3, §12.8, §14, §15, §16.
- **Tasks**: `app.SoftPrograms` (Soft's own programs in the list: those of the module `github.com/rm4n0s/soft`) and `app.UpdateSoft` (checks them and updates the outdated, as one operation; none in the list is `SoftNotInstalledBySoft`, whose sentence says how to install Soft with Soft). `soft update --self`; `tsoft`: the row "Soft" in Settings (its version and what the last check found; `Enter` updates); `gsoft`: "Update Soft" in Settings beside the version, and a banner on Programs when the last check found a newer Soft; after an update, the sentence that the new version runs from the next start.
- **Tests**: over the fake Go command: an update of Soft's programs (one outdated, one up to date, the others' programs untouched), none installed by Soft, a failure; the `soft` goldens; text and PNG goldens of the row, the button and the banner; the keys and buttons over the fake application.
- **Proof** (G): `11.5-update-soft.png` (golden).

### Step 11.6: The security pass of profiles, and the guide
- **Tasks**: `docs/SECURITY.md`: profiles' tokens (keyring only, `api.github.com` only, never to git or `raw.githubusercontent.com`), a private repository read through the API, `GOPRIVATE`, a copied error holds no secret; with their tests. The README and the guide: profiles, private repositories and what git needs for them, copying an error, updating Soft. A manual check in docs/MANUAL-CHECKS.md: a private repository of a real profile listed, inspected and installed.
- **Finish**: the last step of M11: set `devVersion` to `0.13.0-dev`, publish `v0.12.0`.

## M12: Reports in their own window

The user, 2026-11-28: "the UI for the review is painful, I can't move the side left to right"; "I want to show on a window that I can copy its text, also the information being organized, because when the text grows I dont want to scroll down". Decisions (D44): a review or about opens in a window of its own, organized as a list of its parts beside the part selected, with text that can be selected and copied; the details panel is resized with a sash and shows a short card of the report.

### Step 12.1: The split view and the report window
- **Read**: SPEC §12.5, §12.6, §16.1; Glutter's `examples/multiwindow` and `examples/dev/sash`.
- **Tasks**: `app.ReportCopyText` (a report as plain text, made safe: the header, the verdict and summary, each finding, what was sent) and `app.FindingCopyText`. `gui`: `splitView` (a left pane of a width the sash changes, within bounds; a double click resets it); the report window (`WindowRegistry`, one window per report, brought back when it is open, closed with the app): a header with the verdict as a coloured chip, the model, the date and what was sent, and "Copy all"; filter chips by severity with their counts; the list of the report's parts (Summary, each finding with its severity badge, title and place, What was sent; for about: Summary, License and platforms, Needs, Developer, Sources, What was sent) beside the selected part, each scrolling on its own; ↑/↓ move in the list; "Copy" of the part; every text selectable.
- **Tests**: PNG goldens of the window's page (a review with findings, light and dark; a review without findings; an about); the window registered with its title, one per report; the chips filter the list; the keys move; Copy all and Copy put `ReportCopyText`/`FindingCopyText` on the clipboard; hostile texts made safe.
- **Proof** (G): `12.1-report-window.png` (golden).

### Step 12.2: The details panel
- **Read**: SPEC §16.1.
- **Tasks**: the details panel beside the list is a `splitView` (its width kept while the app runs); the report in the details is a card (the verdict chip, the summary cut to three lines, the counts by severity, "Open review" or "Open about", "Review again"); a review or about that ends opens its window; Discover's report of a module opens the window too; the rows of the list keep the whole name (the state as a coloured badge).
- **Tests**: PNG goldens of the details with the card (light and dark) and of a narrow and a wide panel; dragging the sash changes the width within its bounds and a double click resets it; Open review opens the window; the end of a review opens it.
- **Proof** (G): `12.2-details.png` (golden).

### Step 12.3: All the profiles' repositories
- **Read**: SPEC §22.1, §22.3, §22.4.
- **Tasks**: the user, 2026-11-28: "on discovery make it show all the repositories that have soft-app from the list of profiles that have been added". `app.FromProfiles` reads every page of each search of the profiles (100 results a page, up to GitHub's 1000 a search), not only the first; `Inspect` of the profiles' list reads the files of all its results (four at a time, 200 at most), a search's still its first 20. The UIs and `soft search` list them all, and say when GitHub's limit cut a list.
- **Tests**: over the fake GitHub: profiles with more than one page (the pages asked for, merged in order, no doubles), a search cut at GitHub's limit, the inspection of more than 20 results of the profiles; the UIs list them all.

### Step 12.4: The TUI, and the guide
- **Tasks**: `tsoft`'s report page: `y` copies the whole report (`app.ReportCopyText`) through the terminal, and says so. The guide and the README: the report window, the sash, copying a report. `docs/SECURITY.md`: a copied report is made safe like the window's text.
- **Tests**: `y` on the report page copies `ReportCopyText`; the help and report goldens.
- **Finish**: the last step of M12: set `devVersion` to `0.14.0-dev`, publish `v0.13.0`.

## M13: Selecting text

The user, 2026-11-28: "actually remove the copy buttons and make the mouse to copy any text on the UI and with right click press copy button". Decision D45.

### Step 13.1: Select with the mouse, copy with a right click
- **Read**: SPEC D42, D44, D45, §16.1.
- **Tasks**: `gsoft`: one `SelectionArea` over the page of the main window, over each dialog (`showDialog`) and over the report window's page, so that every text can be selected with the mouse and copied from the context menu of a right click ("Copy", "Select all"); the nested selection areas go. The Copy buttons go: the report window's "Copy" and "Copy all", the failure dialog's "Copy", Discover's failure "Copy"; the failure dialog's "Details" shows `app.ErrorText`. `app.FindingCopyText` goes with the part's Copy; `app.ReportCopyText` stays for `tsoft`'s `y`. The guide, the README and `docs/SECURITY.md` say how to copy.
- **Tests**: a right click on a text of a page, of a dialog and of the report window shows "Copy", which puts the selected text on the clipboard; a selection dragged across texts is copied; no Copy button is left; the failure's Details show the Tags and routes; the goldens of the failure dialog and the report window; the sashes still drag.
- **Finish**: the last step of M13: set `devVersion` to `0.15.0-dev`, publish `v0.14.0`.

## M14: Tokens that show

The user, 2026-11-28: "I have put a github token for rm4n0s profile and it doesn't have saved when I restarted Soft. Also it shows me only 7 repos from rm4n0s"; "it continues to show me 7 repositories after refreshing. also it doesn't tell me if it has a token or not !!". GitHub has 12 `soft-app` repositories of rm4n0s, 7 public: the profile was searched without its token. The desktop's keyring is `oo7-daemon`: against a private one, Soft keeps a profile's token across a restart, but while the keyring is locked Soft waits for its prompt with no end and says nothing. Decision D46.

### Step 14.1: Say whether a profile has a token, and what it reads
- **Read**: SPEC §7.6, §22.4, D46.
- **Tasks**: `keyring`: a prompt is answered within `PromptTimeout` (2 minutes) or dismissed, `KeyringPromptTimedOut`. `app`: `Results.Tokens` (`TokenFound`: each token's results and private ones) and `TokenFoundWords`. `gsoft`: "· token" on a profile's chip, a line in its dialog that says whether a token is stored, a line while a change of the profiles runs, and what each token reads under the chips (a warning when none). `tsoft` and `soft search`: what each token reads. The guide says what a token needs.
- **Tests**: the prompt's time limit (dismissed, by its route); `TokenFound` of the profiles' searches and its words; the goldens of the chips, the dialog and `tsoft`'s Discover; the line while a change runs; `soft search` with tokens.
- **Finish**: the last step of M14: set `devVersion` to `0.16.0-dev`, publish `v0.15.0`.

## M15: Removing a token

The user, 2026-11-28: "whe checkbox to remove the token+save and not just a remove button ?". Decision D47.

### Step 15.1: Remove a token at once
- **Read**: SPEC §22.4, D47.
- **Tasks**: `gsoft`: the profile dialog's switch "Remove the stored token" goes; "Remove the token" on the line that says a token is stored closes the dialog and removes it, saying so. `tsoft`: the form's tick box goes; `t` on the Profiles page removes the selected profile's token (shown in its keys when it has one). The guide.
- **Tests**: Remove the token removes it at once and says so; a profile without a token has no such button; `t` removes, and does nothing without a token; the goldens of the dialog and the form.
- **Finish**: the last step of M15: set `devVersion` to `0.17.0-dev`, publish `v0.16.0`.

## M16: macOS

The user, 2026-11-28: "make github-projects/soft work on mac". Decision D48.

### Step 16.1: Soft on macOS
- **Read**: SPEC §3, §5.1, §5.2, §7.6, §8.1, §10.1, §10.2, §12.7, D48.
- **Tasks**: what depends on the system goes into `_linux.go` and `_darwin.go` files: the folders (the LaunchAgents folder, `~/Applications`), the terminal's settings, the menu entry (an app bundle with its `Info.plist`, a link to the program, an `.icns` made from the PNGs), the autostart entry (a LaunchAgent), the keyring (the Keychain through `/usr/bin/security`, the secret on standard input), the terminal of Open (Terminal through `osascript`), the Android SDK's folder; the manifest's `macos` platform and the computer's own platform when `platforms` is left out. The guide and the README.
- **Tests**: every test of the module passes on both systems; the new goldens (`Info.plist`, LaunchAgent) pass `plutil -lint`; the bundle's install, update, removal and refusals by their routes; the Keychain on a keychain of the test's own; the secret never on `security`'s command line; the AppleScript's quoting run without Terminal; the life of a desktop application with the real Go command on macOS.
- **Finish**: the last step of M16: set `devVersion` to `0.18.0-dev`, publish `v0.17.0`.

## M17: Glutter 1.17.17

The user, 2026-11-28: "new glutter version, update". Glutter 1.17.17 fixes "A golden of one window while others are open" of docs/GLUTTER-ISSUES.md.

### Step 17.1: Update Glutter to 1.17.17
- **Read**: docs/GLUTTER-ISSUES.md; Glutter's `gluttertest/tester.go` (`Screenshot`, `ScreenshotView`, `MatchesViewGolden`).
- **Tasks**: `go get github.com/rm4n0s/glutter@v1.17.17`. The workaround of the golden of the main window (`mainGolden`, which destroyed the report windows first) goes: the main window's golden is taken with the report window open, and the open report window gets a golden of its own (`MatchesViewGolden`). The issue's entry goes from docs/GLUTTER-ISSUES.md; CLAUDE.md names 1.17.17 as the oldest Glutter.
- **Tests**: the goldens of the main window are unchanged with a report window open; the goldens `review-window` (light and dark) of the open report window.
- **Finish**: the last step of M17: set `devVersion` to `0.19.0-dev`, publish `v0.18.0`.

## M18: iOS

The user, 2026-11-28: "Can you also make it install soft-app to iOS?", then "Ok make it for both" (a device and the Simulator). Decisions D49–D55.

### Step 18.1: The tools run inside the module, the manifest's `ios` and the database version 6
- **Read**: SPEC §7.2, §8.1, §8.3, §11, §21.4, §23.1, D55.
- **Tasks**: `gotool.RunTool` runs `go run -mod=mod <tool> <args>` in the copy of the module (D55), for `glutter-android`, `gomobile` and `glutter-ios`; the Android build uses it. `manifest`: the platform `ios`, with `id` required and checked as a bundle identifier (`ManifestIOSIDInvalid`). `store` version 6: the table `ios_apps`, brought from version 5 in one transaction; `PutIOSApp`, `RemoveIOSApp`, `IOSApps(device)`, `IOSDevices()`, the check's record per device. The setting `ios.team`.
- **Tests**: `RunTool`'s command as sent; with the real `go` and the proxy on disk, a fixture tool whose module has a `replace` directive runs (the case `@version` refused); the `ios` platform good and refused by its route; version 5 brought to 6 with its programs, apps, reports, settings and profiles; a device's apps kept, replaced, removed, listed; `ios.team` good and refused.

### Step 18.2: Xcode, the devices and the team
- **Read**: SPEC §4.2, §7.7, §23.2, §23.3; `xcrun devicectl help`, `xcrun simctl help` on this Mac.
- **Tasks**: `internal/core/ios`: `Find`, `Devices` (devicectl's JSON for devices, simctl's for Simulators, the states of §23.2, read within bounds), `Boot`, `AppInstalled`, `Install`, `Uninstall`, `Launch`, `Teams` (certificates read with `crypto/x509`), `ReadProfile` and the property-list reader; output by lines and its tail; the process group killed when the `ctx` ends. Archtest rule 6 (`os/exec` in `ios`). `ios/iostest`: a fake runner with devices and Simulators in every state, their apps, certificates, profiles and refusals. `_darwin.go` and `_linux.go` (`IOSNotOnThisSystem`).
- **Tests**: over the fake runner: each command as sent (no argument from a module or a user starting with `-`), devices in every state (from the real JSON of this Mac's devicectl and simctl, with names made up), answers too long or hostile, a team from one, none, several and expired certificates, a profile good, of another team, identifier or device, ended, hostile or too deep; a cancelled `ctx`.

### Step 18.3: The provisioning profile and the build
- **Read**: SPEC §23.3, §23.4 step 5; `glutter-ios` in the module cache (its `build` flags).
- **Tasks**: the stub project written into the work folder (nothing of the module in it) and `Provision`, with the sentences of its failures; the choice of the tool from `go.mod` (`IOSToolUnknown`, `IOSToolTooOld`, `IOSModuleReplaces`); the build of §23.4 step 5 (the copy, the version, the icon, `-sim` or `-team`/`-profile`). `gotooltest`: a fixture module `github.com/rm4n0s/glutter` whose `glutter-ios` writes a small `.app` and records its arguments.
- **Tests**: the stub project's text (golden; `plutil -lint` has no say on it, so it is built by the real `xcodebuild` for the Simulator without signing when Xcode is there); xcodebuild's failures from recorded outputs, each with its sentence; with the real `go` and the proxy on disk, a fixture built for the Simulator and for a device through the fake tool (the arguments it got), the work folder removed after a success, a failure and a cancellation; a module with `replace`, without Glutter, with a Glutter too old, too large, with a link.

### Step 18.4: The operations and the command line
- **Read**: SPEC §12, §13, §14, §23.4–23.6.
- **Tasks**: `IOSDevices`, `IOSApps`, `IOSInstall` (the order of §23.4, the question), `IOSCheck` (versions and profile ends), `IOSUpdate` (renewals), `IOSRemove`, `IOSOpen`, `IOSTeam`; their sentences. `soft ios devices|install|list|update|remove|open|team`; the picker for a module (its `[[app]]` entries with `ios`).
- **Tests**: over fakes of the devices and the tools: an install on a device and on a Simulator with its question (yes, no, `--yes`, no terminal), an app of somebody else refused before the build, a shut-down Simulator booted after the question, no device, two, an unpaired one, Developer Mode off; check without the device, an app expiring and one expired; an update that renews; a remove of an app already gone; Open of an expired app refused; Open refused because the developer is not trusted yet (`IOSLaunchUntrusted`, from devicectl's recorded answer); the `soft` goldens.
- **Proof** (G): `18.4-ios.txt` (the goldens of `soft ios`).

### Step 18.5: The TUI
- **Read**: SPEC §15, §21.6, §23.6.
- **Tasks**: the Phones page lists the iOS devices and Simulators after the Android phones, with the same keys and question page; the states of an iOS device that is not available.
- **Tests**: text goldens of the page with an iPhone, a Simulator, Developer Mode off, and of the question; the keys over the fake application.
- **Proof** (G): `18.5-phones.txt` (goldens).

### Step 18.6: The desktop app
- **Read**: SPEC §16, §21.6, §23.6.
- **Tasks**: the Phones page with iOS devices and Simulators in its menu, the same buttons and question dialog; the iOS group of Settings (`ios.team`, the team found).
- **Tests**: PNG goldens of the page (an iPhone with apps, a Simulator, Developer Mode off; light and dark) and of the question; the buttons over the fake application.
- **Proof** (G): `18.6-phones.png` (golden).

### Step 18.7: The security pass of iOS, the guide, and a real Simulator
- **Tasks**: `docs/SECURITY.md`: the rules of SPEC §17 about Xcode's programs, the stub project, a device's apps and signing, with the tests that prove their refusal; read every place that runs one once more. The README and the guide: what iOS needs (Xcode, an Apple ID in Xcode, Developer Mode), `soft.toml`'s `ios`, installing on a device and on the Simulator, renewing every 7 days. A proof on this Mac's real Simulator: `soft ios install` of a Glutter fixture on a Simulator, through `scripts/isolated.sh` with the network only for the Go proxy, the Simulator's picture taken, the app removed and the Simulator shut down. A manual check in docs/MANUAL-CHECKS.md: the user's iPhone, a Glutter application installed, opened, updated and removed.
- **Proof** (S): `18.7-simulator.png` (`simctl io screenshot` of the installed app).
- **Finish**: the last step of M18: set `devVersion` to `0.20.0-dev`, publish `v0.19.0`.

## M19: Glutter 1.17.18

The user, 2026-11-29: "Yes, update Soft" (after "Yes, fix Glutter"). Glutter 1.17.18 fixes "An app on a real iPhone or iPad" of docs/GLUTTER-ISSUES.md: its Metal layer no longer gets the macOS-only autoresizing mask on iOS, so a Glutter app built with it opens on a real device.

### Step 19.1: Update Glutter to 1.17.18
- **Read**: docs/GLUTTER-ISSUES.md; docs/GUIDE.md ("An app that closes at once on an iPhone or iPad"); Glutter's `internal/gpu/metal/swapchain_ios.go`.
- **Tasks**: `go get github.com/rm4n0s/glutter@v1.17.18`, and the iOS fixture `example.com/hello` (`cmd/soft/testdata/proxy/ios`) built with 1.17.18, so that the manual check on a real device opens it. The issue's entry goes from docs/GLUTTER-ISSUES.md; the guide says which Glutter versions an app needs to open on a device; CLAUDE.md names 1.17.18 as the oldest Glutter.
- **Tests**: the standard checks; the Simulator proof with the fixture on 1.17.18 (`scripts/ios-sim-proof.sh`).
- **Finish**: the last step of M19: set `devVersion` to `0.21.0-dev`, publish `v0.20.0`.

## M20: Programs that require others

The user, 2026-12-02: "when installing the project gtube from soft, it allowed to install it without tube which can't work without it. Can you fix it on soft.toml to have something like \"binary dependencies\"". Asked what Soft should do, the user chose: install the required programs too; only programs of the same module; refuse to remove a program that an installed one requires; the key `requires`. Decision D56.

### Step 20.1: `requires` in an `[[app]]`
- **Read**: SPEC §8.1, §8.3, §11, §12.1, §12.3, §12.4, §14, §17, D56.
- **Tasks**: `manifest`: the key `requires` of an `[[app]]`, each written like `cmd`, 8 at most, never a pattern, another module or the application's own program; `App.Requires`. `store`: the column `requires` of `programs`, the database version 7 and its migration. `app`: an install reads what the built programs require and installs what the list does not hold first (the same version, query and `--no-desktop`), at most 32 installs waiting for one another; with `--no-desktop` a module that cannot be read is a warning; an update installs what the new version requires; a removal of a program that a program of the list requires is refused (`RemoveProgramRequired`) unless that one is removed too; `InstallResult.RequiredBy`, `UpdateResult.RequiredBy`, `Choice.Requires`, `RequiresWords`, `RequiredPrograms`. The three programs: the picker says what an application requires, the result lines say why a program was installed, the details and `soft info` say what a program requires, `soft list --json` has `requires`. The fixture module `example.com/duo` (`cmd/soft/testdata/proxy/requires`). The guide, the README, docs/SECURITY.md and CLAUDE.md.
- **Tests**: `requires` read and refused by its routes (a pattern, another module, a path above the module, a flag's name, the application itself, too many); the migration from version 6 and the round trip of the column; a required program installed first, with the query of the one that requires it, also by a package argument, with `--no-desktop` and through a chain; one that is installed left as it is; one that is picked too built once; two that require each other; the refusals by their routes (no program of the module, a taken name, too deep), with nothing of the application changed; `--no-desktop` with a module that cannot be read; an update that installs what the new version requires; the removal refused and allowed; the words; the goldens of the picker, the details and the command line.
- **Go command tests**: a module of two programs whose application requires the other, installed by picking the application only, both run, the removal refused and then done (`TestScenarioRequiredProgramWithTheRealGoCommand`).
- **Proof** (T): `20.1-requires.txt`: the real `soft` installs the application of `example.com/duo` alone and gets both programs, shows them, refuses to remove the required one, and removes both.
- **Finish**: the last step of M20: set `devVersion` to `0.22.0-dev`, publish `v0.21.0`.
