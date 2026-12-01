# Soft: Implemented steps

One entry per finished step of `docs/IMPLEMENTATION.md`, newest last. Format:

```
## Step <id>: <title>
- **Date**: YYYY-MM-DD
- **Branch**: feat/step-<id>-<slug>
- **Summary**: what was built, in two or three lines
- **Decisions**: choices the step made that the spec did not (and the spec section updated), or "none"
- **Checks**: the result of each check of rule 10 (passed, or skipped and why)
- **Tests**: what the tests cover; for tests with the real Go command, what ran and what was skipped
- **Proof**: the files, embedded or linked, or "none"
- **Manual checks**: "none", or "pending, see docs/MANUAL-CHECKS.md"
- **Glutter issues**: "none", or the new entries of docs/GLUTTER-ISSUES.md
```

---

## Step 0.1: The module and the checks
- **Date**: 2026-11-27
- **Branch**: feat/step-0.1-module
- **Summary**: The module `github.com/rm4n0s/soft` with `github.com/rm4n0s/errors`; `app.Version()`; `cmd/soft`, `cmd/tsoft` and `cmd/gsoft`, which print their version for `--version` and otherwise say they are not built yet; the linter's configuration; `scripts/heavy.sh` and `scripts/checks.sh`.
- **Decisions**: a usage mistake exits with status 2 and any other error with 1. `scripts/heavy.sh` takes its two slots on the lock files that the same script of the user's other projects uses, so that the slots are the machine's and not the project's.
- **Checks**: `scripts/checks.sh` passed: gofmt, vet, golangci-lint (0 issues), race tests as a debug build, cgo-free build and tests. The error-tag check is skipped until step 0.2 adds its script.
- **Tests**: `versionFrom` on release tags, pseudo-versions and development builds; `run` and `realMain` of the three programs for `--version`, an unknown flag, an unexpected argument, a closed output stream and no flag, each error by its route, and a closed standard error.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 0.2: Architecture tests and the error-tag tool
- **Date**: 2026-11-27
- **Branch**: feat/step-0.2-archtest
- **Summary**: `internal/archtest` parses the module's Go files (without building them) and checks rules 1–6, 8 and 9 of SPEC §4.2 (`CheckBoundaries`) and rule 7 (`ScanTags`): every error Tag, where it is created, and whether a test asserts it. `internal/archtest/cmd/errortags` and `scripts/error-tags.sh` print the Tags and the untested ones. Two tests run both over Soft itself, so `go test ./...` fails on a broken boundary or an untested Tag.
- **Decisions**: rule 6 (only `internal/core/gotool` imports `os/exec`) holds for non-test files; a test may start a program. `github.com/charmbracelet/x/ansi` is an allowed direct dependency, as one of the modules that Bubble Tea and Lip Gloss bring in. A route contains the frames of library functions between Soft's own (`fs.WalkDir`), so tests of such errors assert the route's ends.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested).
- **Tests**: a fixture module that breaks each boundary rule (each violation asserted, and the allowed imports beside them not reported); a fixture module with Tags that are tested by a route, a comparison, a table key, a sentinel literal and a constant, and Tags that are untested, excepted, not literal, created at package level and created twice; the exceptions file (malformed, unreadable, missing); the source errors (no `go.mod`, no module line, a file that does not parse, a folder that cannot be listed) by route; the command's flags, outputs and exit paths.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 0.3: Storage
- **Date**: 2026-11-27
- **Branch**: feat/step-0.3-storage
- **Summary**: `internal/core/storage`: `Env` (the environment as a map, which every package is given instead of reading the process's), `Resolve` (state, data and programs folders: flag, then `SOFT_` variable, then XDG), the paths of the database, log, lock, work folder, menu and icon folders, `Ensure`, `WriteFileAtomic` with a mode, `ReadFile` with a size limit, and `Acquire`/`Release`, the lock that does not wait (`Locked`, with the holder's program and PID). `storagetest.Isolate` gives a test its folders and environment. `internal/core/errtest` has `Route` and `Cancelled` for every package's tests. `scripts/isolated.sh`.
- **Decisions**: the lock uses `syscall.Flock`, so `golang.org/x/sys` is not added yet; the first step that needs it adds it. `Resolve` leaves the programs folder empty when neither a flag nor `SOFT_BIN_DIR` gives it (the Go command decides it, step 2.1). `scripts/isolated.sh` also unsets `DBUS_SESSION_BUS_ADDRESS` and `GOBIN`, so that a program run through it reaches neither the user's tray and notifications nor the user's programs folder; it keeps Go's own `GOPATH`, `GOMODCACHE` and `GOCACHE`.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested).
- **Tests**: the resolution table (HOME, XDG, relative XDG ignored, `SOFT_` variables, flags, cleaning) and its refusals; `Env`; folder and file modes; every step of the atomic write failing through a fake file system, with the old content kept and no temporary file left; read limits and errors; the lock (a second holder refused with the first one's program and PID, release and take again, different folders, an unreadable holder, each failing step); `Isolate` puts every variable under its folder and restores the environment; `scripts/isolated.sh` (folders, unset variables, removal, `--keep`, exit status, usage).
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 0.4: Safe text and the log
- **Date**: 2026-11-27
- **Branch**: feat/step-0.4-sanitize-logging
- **Summary**: `internal/core/sanitize`: `Display` replaces every control character, format character, line separator and bad UTF-8 byte with U+FFFD and cuts to a number of characters with `…`; `HasUnsafe` says whether a text holds any of them (for the values that go into a menu entry). `internal/core/logging`: `ParseLevel` and `Open`, a `slog` JSON logger over a file that starts over past 1 MiB and keeps the full one as `.1`. `scripts/transcript.sh`.
- **Decisions**: when the full log file cannot be put aside, the record is appended to it all the same and the write reports `LogRotateFailed`.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested).
- **Tests**: `Display` on escape sequences, bidirectional overrides and isolates, zero-width and tag characters, invalid UTF-8, the cut, and a sweep of every byte and of the code points proving that nothing unsafe gets through; `HasUnsafe` on safe text of several scripts and on each kind of unsafe character, agreeing with `Display`; log levels, records at and below the level, a logged error read back with its route, rotation at and past the limit, and each write and close failure by route.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 1.1: The Go command
- **Date**: 2026-11-27
- **Branch**: feat/step-1.1-gotool
- **Summary**: `internal/core/gotool`: `Find` (the `--go` flag, `SOFT_GO`, then `PATH` of the given environment), `Tool` with `Env`, `Install`, `Resolve` and `Download`. The Go command runs in the work folder, in its own process group that a cancel kills whole; each line it prints is made safe, cut at 4096 bytes and passed on, and its last 16 KiB are the `output` of a failure. `gotool/gotooltest`: `Require`, and `Proxy` (`NewProxy`, `Add`, `Env`, `MainModule`), a module proxy on disk with a module cache of the test's own and the machine's build cache.
- **Decisions**: each of the four functions refuses a value that Soft never gives (empty, starting with `-`, with a space or a control character) with its own Tag before anything runs, as a second guard behind SPEC §6. Newer Go commands answer `go env GOBIN` with the folder they would use when it is not set, so `BinDir` gives the same folder either way. Each function's output callback is a parameter (`Output`, may be nil), because `Check` runs several at once for different programs.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested).
- **Tests**: with a fake `go` script: the arguments, folder and environment it gets; each answer, each failure, a start failure and a cancelled context by route; hostile and long lines; the tail; a cancel that kills the command and the program it started (route across `errors.Async`). With the real Go command and a proxy on disk: `Env`, an install, `Resolve` of `latest`, `v1`, `v1.0` and a version before and after a new version is added, `Download`, a module that does not exist, a package that is not `main`, a cancelled context. The proxy's files and zip.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 1.2: Arguments and build information
- **Date**: 2026-11-27
- **Branch**: feat/step-1.2-pkgarg-binfo
- **Summary**: `internal/core/pkgarg`: `Parse` checks `<package>[@<version>]` (`ArgumentEmpty`, `ArgumentLocalPath`, `ArgumentInvalid`, `ArgumentVersionInvalid`), `Arg` with `String`, `Pinned` and `IsPattern`, `IsPinned` and `ProgramName` (the last element of the path, or the one before a `/vN`). `internal/core/binfo`: `Read(ctx, path)` gives the main package, the module, its version and the Go version of a built program.
- **Decisions**: a path starting with `~` counts as a folder of this computer too. A pseudo-version is a complete semantic version and so pins the program, as SPEC §6 says of every complete version. `binfo.Read` takes a `ctx` (CLAUDE.md: anything that does I/O) and refuses a program without a module (`BinfoModuleMissing`) apart from one without a module version (`BinfoVersionMissing`).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested).
- **Tests**: the table of SPEC §6 (packages, patterns, each kind of query) and every refusal with its route; `IsPinned`; `ProgramName` with major-version suffixes. `binfo.Read` on a program installed from a proxy on disk by the real Go command, on one built from a folder, on one built without a module, on a script, a missing file and a cancelled context.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 1.3: The TOML parser
- **Date**: 2026-11-27
- **Branch**: feat/step-1.3-toml
- **Summary**: `internal/core/toml`: `Parse` reads comments, bare and quoted keys, `[tables]` and `[[arrays of tables]]`, basic strings with their escapes, literal strings, integers, booleans and arrays (over lines, with a trailing comma), into a `Table` of `string`, `int64`, `bool`, `[]any`, `Table` and `[]Table`. Everything else of TOML is refused with its own Tag and the line.
- **Decisions**: a leading byte order mark is skipped and Windows line endings are read; a control character anywhere in the file (also in a comment or a string) is refused before parsing, as TOML says; arrays nest at most 16 deep (`TomlArrayTooDeep`).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested).
- **Tests**: a manifest with two `[[app]]` and a table; each kind of value and every escape; empty documents; 58 refusals, each with its route and line (invalid UTF-8, control characters, keys, dotted keys and tables, duplicates and conflicts, unsupported strings, inline tables, floats, dates, special floats, bad integers, unterminated strings and arrays, missing commas, nesting).
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 1.4: The manifest
- **Date**: 2026-11-27
- **Branch**: feat/step-1.4-manifest
- **Summary**: `internal/core/manifest`: `App`, `Warning`, `Read(ctx, moduleDir, modulePath)` for `soft.toml` (every key of SPEC §8.1, every check of §8.3 with its own Tag, unknown keys and tables as warnings, duplicates refused), `ValidID`, and `ResolveIcons`, which turns icon paths and patterns into files inside the module.
- **Decisions**: a `*` may be only in the last name of an icon path, and a pattern that is only `*` is refused; a pattern leaves links and folders out, a plain path to one is refused; a file reached through a linked folder outside the module is refused (SPEC §8.1 updated). A keyword may not hold `;` (it separates keywords in a menu entry). When `id` is left out and the program's name is not a valid id, the `[[app]]` is refused (`ManifestIDInvalid`). Warnings are texts already made safe to show.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested).
- **Tests**: a full manifest with two applications, unknown keys and a pattern that matches nothing; no manifest; a manifest without applications; hostile text in a warning; 45 refusals by route (every rule of §8.3, the types of values, duplicates, a TOML error, a manifest too large); icons through links and linked folders; folders that cannot be read; the wildcard; `ValidID`.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 1.5: The fallback layout
- **Date**: 2026-11-27
- **Branch**: feat/step-1.5-fallback
- **Summary**: `manifest.Fallback` reads `packaging/<name>.desktop` (a reader of the Desktop Entry format: groups, keys with locales, the escapes of strings and lists) and takes `Name`, `Comment`, `Categories`, `Keywords`, `Terminal` and `StartupWMClass`, checked like a manifest; it finds the icons of the layout. `manifest.For` gives each built program its application from `soft.toml` when the module has one, else from the layout. The checks of an application's texts are one function (`checkApp`) for both ways.
- **Decisions**: every key of `[Desktop Entry]` that is left out (`Exec`, `Icon`, `Actions`, translated names and the rest) is a warning, so the user sees what was not taken; `Version` is left out without one. A `.desktop` file with a control character, a key twice, a group twice or a key outside a group is refused. Icon patterns of the layout that match nothing give no warning (the layout is a guess, not the author's word). The program's name must be a valid id (`FallbackIDInvalid`).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested).
- **Tests**: a `.desktop` file with every key taken and every key left out (no `Exec` comes through); the order of the SVG places; no file; no icons; 19 refusals by route (the format, the type, the name, `Terminal`, hostile values, a size over the limit, a linked icon, a folder that cannot be read); the escapes of values and lists; `For` choosing the manifest over the layout, the layout alone, and passing on the errors of both.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 1.6: Icons
- **Date**: 2026-11-27
- **Branch**: feat/step-1.6-icons
- **Summary**: `internal/core/icons`: `Load` reads and checks each icon file (a regular file of 4 MiB at most, a PNG that decodes and is at most 4096 pixels wide and high, or an SVG, decided by the content; one SVG at most); `Set.Plan(id, dirs)` gives the files to write in the hicolor theme or the application's own icon, the value of `Icon`, the best file for a UI, and warnings.
- **Decisions**: an SVG whose doctype declares entities is refused (SPEC §9 updated). Among PNGs of sizes the theme has no folder for, the largest by area is the application's own icon. The best file for a UI is the largest PNG in the theme, else the SVG, else the application's own icon.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested).
- **Tests**: SVGs with and without a byte order mark, declaration, comment and doctype; PNG sizes; 16 refusals by route (text, HTML, a JPEG, broken and cut PNGs, a PNG too wide, a doctype with entities, two SVGs, a file too large, a link, a folder, a missing file, a cancelled context); the plan in each case of SPEC §9 and two PNGs of one size.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 1.7: The menu entry
- **Date**: 2026-11-27
- **Branch**: feat/step-1.7-desktop
- **Summary**: `internal/core/desktop`: `Entry`, `Render` (the escapes of strings and lists, `Exec` quoted as the Desktop Entry specification says and `%` doubled), and the `Desktop` interface with `Check`, `Install` and `Remove`; `XDG` is the Linux implementation over the data folder. `desktoptest.Fake` keeps entries in memory for the tests of `internal/app`.
- **Decisions**: `Install` checks again before it writes, takes back the files it wrote when it fails, and removes the files of the old entry that the new one does not have; `Remove` refuses, before removing anything, a path outside the menu and icon folders (the list in the database is not trusted blindly). An entry is refused when its id or program could name a file elsewhere, or its `Exec` is not a clean absolute path on one line. A folder on the way that is a file counts as no file there. Soft is built for Linux only, so there is no `DesktopUnsupported` (SPEC §10 updated).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested).
- **Tests**: golden files of a full entry, a minimal one and one with every character that needs quoting or escaping, each checked with `desktop-file-validate`; `execValue`; install, an update that drops an icon size, remove and remove again; an icon of the application's own; somebody else's entry, icon and link in the way (nothing written); an entry that became somebody else's is not removed; refusals of ids, programs, `Exec` and values; paths to remove outside the folders; cancelled contexts; a folder that cannot be made (the icons written are taken back), a write, a removal, a read and a look that fail, and a theme folder whose time cannot be set; the fake.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 1.8: The database
- **Date**: 2026-11-27
- **Branch**: feat/step-1.8-store
- **Summary**: `internal/core/store` over `modernc.org/sqlite` v1.63.0 (added in this step): `Open`, `Close`, `Programs`, `Get`, `Put`, `Delete`, `SetChecked`, `Settings` and `SetSetting`, each change in one transaction; the schema of SPEC §11 with `user_version` 1. archtest rule 10: `database/sql` and the driver only under `internal/core/store`. `docs/ERROR-TAGS-UNTESTED.md` lists the failures of the store that no test can cause.
- **Decisions**: the store makes the file itself (mode `0600`, `O_EXCL`) and opens it with `mode=rw`, so SQLite never makes it with other rights; write transactions are `BEGIN IMMEDIATE`, so a busy database is met at the start and never halfway; one connection per store. An empty file is an empty database; a database with `user_version` 0 that holds tables is somebody else's (`StoreSchemaUnknown`). The path goes into a SQLite URI with every unusual byte escaped. The busy wait is a field of the store so that a test can shorten it.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested but the nine listed).
- **Tests**: no database (nothing made by reading); a round trip of programs with and without a menu entry seen by a second store; the mode of the file and no journal left; `Put` replacing a program and its files, `SetChecked`, `Delete` taking the files; settings set, replaced, kept for an unknown key; refusals of a file that is not a database, a newer schema, somebody else's database; an empty file; a state folder that cannot be looked into or written; an empty database that cannot be written; a busy database; each query and write failing (dropped tables, triggers that refuse, bad times, a closed database) with its route; a path that needs escaping.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 1.9: The settings and the autostart entry
- **Date**: 2026-11-27
- **Branch**: feat/step-1.9-settings-autostart
- **Summary**: `internal/core/settings`: `Schema` (the five settings of SPEC §13.1 with their kinds, defaults, choices and whether only the desktop app uses them), `Lookup`, `Encode` (checks a value and gives its JSON text), `Parse` (a value typed on the command line), `Format`, and `Snapshot` made by `FromSaved` from the texts the store keeps, with `updates.lastCheck`. `desktop.Autostart` writes, checks (`UpToDate`) and removes `soft-gsoft.desktop`; `storage.Dirs` has the autostart and runtime folders.
- **Decisions**: a saved value that does not fit is reported as a `Problem` for the caller to log, and the setting follows its default. `Autostart.Write` refuses a path of `gsoft` that is not a file (`AutostartProgramMissing`) wherever the caller found the path. Without HOME or `XDG_CONFIG_HOME` the autostart folder is unknown (`AutostartDirUnknown`).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested but the listed ones).
- **Tests**: every default, kind and choice; values encoded and read back with the time of the last check; wrong saved values following their defaults; each refusal of `Encode` and `Parse` by route; the autostart entry as golden files (checked with `desktop-file-validate`), written, written again with another path, up to date or not, removed and removed again; somebody else's entry in the way and not removed; refusals of the folder and the path; a folder that cannot be made, looked into or written; the new folders in the resolution table and under `Isolate`.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 2.1: The application and install
- **Date**: 2026-11-27
- **Branch**: feat/step-2.1-app-install
- **Summary**: `internal/app`: `Options`, `Open`, `Close`, `Dirs`, `Programs` (with `Missing`), the progress events (`Stage`, `Output`, `Progress`), and `Install`: every argument checked first, the lock, a staging folder in the programs folder for `go install`, the programs read back, a name of another package refused, the module downloaded, the manifest or the fallback read, the icons loaded and planned, the menu checked for every program before anything changes; then each program moved, its menu entry written (or the old one removed), and listed.
- **Decisions**: the Go command and the programs folder are found when an operation first needs them, so `Open` and a list work without Go (SPEC §13 updated). One failure is returned as it is and several are joined (SPEC §13 updated). When the menu entry of a placed program cannot be written or removed, the program is listed with the menu files that are still in place, and the error is returned. The warnings of the module go with the first program of the argument. An install records the program as checked now (SPEC §12.2).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested but the listed ones).
- **Tests**: over a fake Go command and the fake desktop: a first install (results, stages, output, the program, no staging folder left, the menu entry, the list), the same version again, `--no-desktop` removing the entry it had, a missing program; a pattern with two programs and the fallback layout; several arguments with two failing (joined, each route); a bad argument before anything, no argument, the lock held, a name taken by another package, the programs folder unknown; seven failures of steps 3 to 6 that change nothing; failures while placing (the menu entry, the old entry, the move, the folders); `Open` (cancelled, no HOME, the log file, a broken database, the Go command not in PATH). With the real Go command, a proxy on disk and the real desktop: an application with a manifest and icons installed, run, and its entry and icons where SPEC §10 says, checked with `desktop-file-validate`.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 2.2: Check, update and remove
- **Date**: 2026-11-27
- **Branch**: feat/step-2.2-check-update-remove
- **Summary**: `App.Check` asks the Go command what each program's query means now, once for programs that share a module and a query, at most four questions at a time (each handed to its goroutine through `errors.Async`), each bounded by 60 seconds, and records what it found; pinned programs are not asked about, and a program whose file is gone is `missing`. `App.Update` takes the lock, checks, and builds what is outdated or missing at the version found, keeping its query, `--no-desktop` and install time. `App.Remove` checks every name first, then removes each program's menu files, file and place in the list.
- **Decisions**: a pinned program whose file is gone is `missing` and is installed again at its own version. `Update` turns joined failures into one flat join, so that `errors.All` gives each failure once. `Remove` with no name is refused (`RemoveNoNames`). `Options.CheckTimeout` shortens the 60 seconds for tests.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested but the listed ones). The application's tests also ran three times under the race detector.
- **Tests**: over the fakes: each state of a check, what is recorded after a check and after a failed one, the route of a question's error across its goroutine, one name, a name that is not installed; one question for two programs of one module, at most four at once; a question cut short; an update that changes the menu entry and drops icons, a pinned program, `--no-desktop` kept, a failing build among four, a missing program, nothing to do, a failed check, several failures joined flat; remove with every failure and a file that is gone already. With the real Go command: install, a new version on the proxy, check, update and remove.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 2.3: Sentences, words and flags
- **Date**: 2026-11-27
- **Branch**: feat/step-2.3-messages-flags
- **Summary**: `app.Message` with a sentence for every Tag of the core and the application (placeholders filled from metadata, every value made safe; the last five lines of a failed Go command after its sentence; a sentence per error of a join); the words (`StateWords`, `ProgramState`, `ProgramStateWords`, `StageWords`, `Ago`, `SettingText`, `ChoiceWords`); the shared flags (`Flags.Register`, `NewFlagSet`, `Parse`, `Finish`, `ParseFlags`, `Options`, `FlagsUsage`, `FoldersUsage`, `IsUsageError`); `App.Settings`, `App.Set` with the effect of `login.start`, `App.SetLastCheck` and `App.EnsureAutostart`.
- **Decisions**: the Tags of the TOML and Desktop Entry readers share one sentence each, with the file, the line and the reader's own message. The shared flags are registered on any flag set, so that `soft` can take them before and after a command. `--go` is made absolute only when it is a path. The icon of the autostart entry is the id of `gsoft`'s menu entry when `gsoft` is installed with one. `Options.Executable` names the running program for tests.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested but the listed ones, `AppExecutableUnknown` added with its reason).
- **Tests**: every Tag has a sentence and no sentence is stale; every sentence is well formed and ends with a full stop; sentences with hostile values, missing keys, causes, file Tags, unknown Tags, errors of other packages, the tail of a failed Go command and joined errors; the words; the flags, each refusal and which are usage mistakes; settings set and read back, a wrong saved value logged, `login.start` from `gsoft` and from `soft` (with Soft's own icon), `gsoft` missing (nothing saved), `EnsureAutostart` writing the entry again.
- **Proof**: none
- **Manual checks**: none
- **Glutter issues**: none

## Step 2.4: The command line
- **Date**: 2026-11-27
- **Branch**: feat/step-2.4-cli
- **Summary**: `cmd/soft`: `install [--no-desktop]`, `update [--check]`, `list [--json]`, `info`, `remove`, `settings [<key> [<value>]]`, `version` and `help`, with the shared flags and `--quiet` before or after the command and flags anywhere among the arguments (`--` ends them); results on standard output, the Go command's lines and warnings on standard error, `soft: <sentence>` for an error, exit status 0, 1 or 2 (with the usage). `internal/core/gotool/gotooltest/cmd/mkproxy` makes a proxy on disk from fixture modules (`gotooltest.WriteVersion`); `scripts/isolated.sh --proxy <fixture>` uses it and points the Go command at it; `scripts/cli-proof.sh` builds `soft` and runs commands there.
- **Decisions**: `update` says a program whose check failed as "was not updated" and a missing program installed again as "installed … again". `list --json` writes `null` for an empty optional column and `[]` for no files, plus `missing`. In an isolated run the programs folder is in `PATH`, as `GOBIN` is for a user of `go install`. With `--proxy`, the run has its own `GOPATH` and module cache; `soft` is built before the run, with the user's setup.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags: none untested but the listed ones, `ProxyZipFailed`, `ProxyZipCloseFailed` and `SoftJSONFailed` added with their reasons).
- **Tests**: 22 golden transcripts of the commands over a fake application (results, warnings, the Go command's lines, `--quiet`, a failed install with the tail of the Go command, the check table, the update lines, lists with a missing program and hostile names, JSON, info, remove, settings, every usage mistake, help); flags anywhere and the options given to the application; the version and help in every form; every failure of printing, opening and closing, and the route of each usage mistake. `mkproxy` and `WriteVersion` with their failures; `scripts/isolated.sh --proxy`.
- **Proof**: [2.4-install.txt](implemented-proof-images/2.4-install.txt) (an install from a proxy on disk: the program runs, its menu entry and its three icons), [2.4-update.txt](implemented-proof-images/2.4-update.txt) (a new version on the proxy, `update --check`, `update`, the new program runs and the PNG icons that the new version dropped are gone), [2.4-list.txt](implemented-proof-images/2.4-list.txt) (`list`, `info`, `list --json`, `settings`), [2.4-remove.txt](implemented-proof-images/2.4-remove.txt) (nothing left in the data and programs folders), [2.4-settings.txt](implemented-proof-images/2.4-settings.txt) (a setting set and read, `login.start` refused while `gsoft` is not installed)
- **Manual checks**: none
- **Glutter issues**: none

## Step 2.5: The guide
- **Date**: 2026-11-27
- **Branch**: feat/step-2.5-guide
- **Summary**: `README.md` (what Soft is, how to install it, the commands, a short `soft.toml`) and `docs/GUIDE.md` (for authors: every key of `soft.toml` and its rule, the part of TOML Soft reads, icons, the `packaging/` layout, what Soft never takes from a module; for users: the commands, queries and pinning, settings, folders).
- **Decisions**: the guide states the limits as the code has them (`manifest.Max*`, `icons.ThemeSizes`, `icons.MaxFileBytes`, `icons.MaxSide`), checked against the code before the commit.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags).
- **Tests**: every `toml` block of `docs/GUIDE.md` and `README.md` is parsed and read by `manifest.Read` over a module with the icon files it names, with no warning (`internal/app/guide_test.go`).
- **Proof**: the test above; the two documents were read through after writing.
- **Manual checks**: none
- **Glutter issues**: none

## Step 3.1: The frame and the list
- **Date**: 2026-11-27
- **Branch**: feat/step-3.1-tui-list
- **Summary**: `internal/tui`: the model over the `Application` interface it declares (the list for now), the header ("Soft", how many programs and updates), the list (name, version, state, menu name; the selected row reversed, outdated and missing rows in color), the status line for a failure, the footer of keys, moving (arrows, `j`/`k`, `PgUp`/`PgDn`, `Home`/`End`), "Terminal too small" under 60×16, `NO_COLOR`; `tui.Run` (Bubble Tea v2.1.2 and Lip Gloss v2.1.1 added); `cmd/tsoft` (the shared flags, `--version`, `--help`, then the TUI over the application). `internal/app/apptest`: a fake application with fixed content for the UIs. `scripts/tui-proof.sh`: method U, with `--proxy` and `--before` to install programs first.
- **Decisions**: the list is read by a `tea.Cmd` handed over through `errors.Async`, never on the UI thread. Columns take the width of their widest cell and, when they do not fit, the widest gives up a cell first, down to a minimum; text is cut with `…` by its cell width. Colors are the terminal's 16, so they follow its theme; without colors the selection is still reversed. A failure line goes away with the next key or a list read again. The footer names only the keys that work so far; the next steps add theirs. A cancelled context (a signal) ends `Run` without an error. The cells pass through `sanitize.Display`.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags).
- **Tests**: text goldens of the list (empty, five programs in every state, at 60×16, cut columns, a hostile name with an escape, a bidi override and wide characters, moved, scrolled, at the end), too small and too low, reading, a failed read before and after a list; moving in a full and an empty list, keeping the selection over a new list and a resize, quitting with `q` and `Ctrl+C` (also when too small), colors with and without `NO_COLOR`, the route of reading the list across `errors.Async`, `Run` over a plain input (quits with `q`, ends with its context, fails with its route), and `cmd/tsoft` over a fake application and a fake runner (every flag mistake, help, version, opening, running and closing failures).
- **Proof**: [3.1-list.txt](implemented-proof-images/3.1-list.txt) (a real install from a proxy on disk, a new version, `soft update --check`, then `tsoft` shows the update available), [3.1-too-small.txt](implemented-proof-images/3.1-too-small.txt) (tsoft in a 50×12 terminal)
- **Manual checks**: none
- **Glutter issues**: none

## Step 3.2: Operations
- **Date**: 2026-11-27
- **Branch**: feat/step-3.2-tui-operations
- **Summary**: the TUI's operations: `i` (a field for `<package>[@<version>]`, several with spaces; typing, paste, backspace, `Ctrl+U`, `Enter`, `Esc`), `c` check, `u` update the selected program, `U` update all, `d` remove (asks `y/n`). The lower part shows what runs, its stage and the last lines of the Go command; afterwards the result sentences, warnings and failure stay until the next key, and the list is read again. One operation at a time (a second key says so); `q` or `Ctrl+C` while one runs asks, and quitting cancels it and ends the TUI once it has ended; `l` shows the whole output of the last operation (scrolling, following the end while it runs). The result sentences moved to `internal/app` (`InstallWords`, `UpdateWords`, `RemoveWords`, `WarningWords`, `CheckWords`, `NoProgramsWords`), shared with `soft`. `apptest.Fake` got the four operations (working on its own list, with progress), `On…` replacements and `Hold`/`Release`.
- **Decisions**: an operation is a `tea.Cmd` handed over through `errors.Async` in `Model.start`; its progress and then its end come back on one channel, so the end never overtakes progress. The TUI waits for a cancelled operation to end before it quits, so that the Go command it started is stopped and Soft's lock released. A check's sentence names missing programs apart from updates ("1 update available, 1 program missing"), like the header. A failure line already on screen is not added twice. The output of an operation keeps its last 2000 lines. The footer names the keys of what the screen shows.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags).
- **Tests**: goldens of the install field (also long, with the cursor), an install running and done, a check, an update of one and of all, the remove question and its result, one operation at a time, a failed install and its output page, a partly failed update (results, warning, two failures), the quit question and the cancelling, the output page (nothing yet, end, start, running); every key of the field; each key over the fake application with the calls it made; the route of an operation's error from `Model.Update` through `errors.Async` to the fake; quitting while an operation runs in every way, and the question going when the operation ends; events of another operation left out; the bound on output; the result sentences in `internal/app`.
- **Proof**: [3.2-install.txt](implemented-proof-images/3.2-install.txt) (a real install from a proxy on disk, typed into the field, finished), [3.2-update.txt](implemented-proof-images/3.2-update.txt) (a new version on the proxy, `c` then `u`), [3.2-output.txt](implemented-proof-images/3.2-output.txt) (`l` after the install: the Go command's line and the result)
- **Manual checks**: none
- **Glutter issues**: none

## Step 3.3: Details, settings and help
- **Date**: 2026-11-27
- **Branch**: feat/step-3.3-tui-details
- **Summary**: `Enter` shows the details of the selected program (state, version, query, package, module, Go version, file, times, menu entry, the files written for the menu), `s` the settings (each with its value, its explanation and, for those only the desktop app uses, "desktop app"; `Enter` or `Space` flips a switch or goes to the next choice, through `App.Set`; a failure is said under the page), `?` every key. Pages scroll; `Esc` or the key that opened a page goes back; `q` quits everywhere but in the field and the questions. With `updates.check` on, the TUI starts a check like `c` when it starts (`onStart`; `daily` and `weekly` when the last such check is that long ago) and when the time comes while it runs (it reads the settings again every minute), never while an operation runs; the check records its time with `SetLastCheck` first. `apptest.Fake` got the settings.
- **Decisions**: "once a day" holds across restarts: `daily` and `weekly` check at the start only when they are due, `onStart` always. A check whose time cannot be recorded does not run (else it would run every minute). A settings read that fails on a tick is not said again every minute. Times on the details are in UTC, with how long ago for the last month, so the goldens do not depend on the time zone. Two setting explanations were shortened so that the 80-column page shows them whole (`soft settings` too).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests, error tags).
- **Tests**: goldens of the details of each kind of program (with a menu entry and files, `--no-desktop`, missing, never checked, at 60×16, scrolled, gone), the help (and scrolled at 60×16), the settings (as they start, changed, at 60×16, a set that failed, settings that cannot be read), a check that the setting started; every key of the details and settings; a setting changed with `Enter` and `Space`, each kind, the first and last; the settings read again when the page opens; checks that the setting starts at the start and at their interval with a fake clock, for each choice, not while an operation runs and then on the next tick; a check whose time cannot be recorded, by its route; `checkDue`.
- **Proof**: [3.3-details.txt](implemented-proof-images/3.3-details.txt) (a real install, then `Enter`), [3.3-settings.txt](implemented-proof-images/3.3-settings.txt) (`updates.check` changed with `Enter`), [3.3-help.txt](implemented-proof-images/3.3-help.txt), [3.3-auto-check.txt](implemented-proof-images/3.3-auto-check.txt) (`updates.check onStart` set with `soft`, then `tsoft` checks when it starts)
- **Manual checks**: none
- **Glutter issues**: none

## Step 4.1: The window and the list
- **Date**: 2026-11-27
- **Branch**: feat/step-4.1-gui-list
- **Summary**: `internal/gui`: the Material 3 theme from a teal seed, light and dark; the window "Soft" (900×600, at least 640×420) with a navigation rail (Programs, Settings); the Programs page with its title and counts, the list (icon, menu name, program name and version, state), the empty state that says how to install the first program, and the page of a list that cannot be read. Icons are the SVG or the largest PNG that Soft wrote into the icon theme (`App.ProgramIcon`), drawn by Glutter from memory, with a placeholder (the first letter for an application, a terminal glyph for a command) when there is none or it cannot be drawn. `gui.Run`; `cmd/gsoft` (the shared flags, `--version`, `--help`, then the window over the application, logging into Soft's log file through `App.Logger`); `internal/gui/testutil`; `scripts/headless-wayland.sh` (adapted from Glutter's) and `scripts/proof.sh` (method D). Glutter v1.17.15 added.
- **Decisions**: the list and the icons are read on a goroutine through `State.GoErr`; an icon that cannot be read is logged and drawn as the placeholder. `ProgramIcon` reads only the icons inside the icon theme folder, and only files that `Files` lists. The window's app id is `gsoft`, the id of its menu entry. Glutter's gamepad service is off (`Gamepads: "off"`): Soft has no use for it, and it read the input devices.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: PNG goldens of the list with an SVG icon, a PNG icon and both placeholders, the empty list, light and dark, and a list that cannot be read; the rows' texts and the counts; the rail changing the page; `App.ProgramIcon` (SVG first, the largest PNG, no icon, files outside the theme, a file that is gone, one too large by its route); `cmd/gsoft` over a fake application and a fake runner.
- **Proof**: [4.1-programs.png](implemented-proof-images/4.1-programs.png) (the golden), [4.1-window.png](implemented-proof-images/4.1-window.png) (the real window in headless sway, after a real install from a proxy on disk: the viewer with its logo)
- **Manual checks**: none
- **Glutter issues**: none

## Step 4.2: Operations
- **Date**: 2026-11-27
- **Branch**: feat/step-4.2-gui-operations
- **Summary**: the desktop app's operations: the bar above the list (Install…, Check for updates, Update all, enabled when something is outdated or missing), the install dialog (the field, several packages with spaces, and the switch "Without a menu entry"), Update on the rows of outdated or missing programs, Remove (asks). While an operation runs: a progress bar, the title and the stage, an output panel that can be opened, Cancel; the buttons that start another are disabled. Results go to a snack bar; a failure to a dialog with the sentence of `app.Message` and the whole output behind Details; a cancelled operation says so. Selecting a row shows its details beside the list (state, version and query, package, module, Go version, file, times, menu entry, files), selectable. `app.WhenWords` (the time of the details, shared with the TUI). `scripts/headless-x11.sh` (adapted from Glutter's) and `scripts/proof.sh --x11 --during`.
- **Decisions**: an operation runs on a goroutine that `State.GoErr` starts (it calls `errors.Async`); its progress comes back through `SetState`, which keeps the order; Cancel ends a context of the operation's own, joined with the state's. A dialog's answer is waited for with `State.Go`, and the operation is started on the UI thread through the binding's `Post`. The proof that types into the install dialog runs on Glutter's X11 backend under Xvfb with `xdotool`: no tool installed here types into a Wayland window.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: PNG goldens of the install dialog (empty and filled), the list after an install with its snack bar, the remove question, the progress (and with the output open), the failure dialog (and with its details), the details beside the list; each button over the fake application with the calls it made (install, with `--no-desktop` and several packages, cancelling the dialog, check, update one and all, remove and its cancel); the buttons disabled while an operation runs and when there is nothing to do; Cancel; the route of an operation's error through `State.GoErr` to the fake; a partly failed update; the details opened, closed and toggled; the bound on output.
- **Proof**: [4.2-install.png](implemented-proof-images/4.2-install.png) (a real install from a proxy on disk, typed into the install dialog, finished: the viewer in the list with its logo, and the result in the snack bar)
- **Manual checks**: none
- **Glutter issues**: none

## Step 4.3: The settings page
- **Date**: 2026-11-27
- **Branch**: feat/step-4.3-gui-settings
- **Summary**: the Settings page: the settings in the groups Startup and tray (switches), Updates (the choices of `updates.check` as a segmented button, with when the apps last looked, and the notification switch) and Appearance (the theme), each with its explanation; then the programs, data and state folders and the version, selectable. A change goes through `App.Set` on a goroutine; a failure is said in a snack bar and the switch shows what is saved. `ui.theme` takes effect at once. The settings are read again when the page opens and when the window gets the focus (`AppLifecycleListener.OnResume`). The tray's switch cannot be turned on when the desktop shows no tray icons, and says so (step 4.4 finds that out). `App.ProgramsDir` (asked for only when the page opens: it may run `go env`). `Options.Version`.
- **Decisions**: the tests give the app a fixed version, so that the goldens do not change at every milestone.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: PNG goldens of the page, light, dark, and with the dark theme chosen; each switch and choice over the fake application; the theme taking effect at once; a setting that cannot be changed, by its route, and the switch keeping the saved value; the tray's switch without a tray; the settings read again with the focus; settings that cannot be read; the folders and the version; `App.ProgramsDir`.
- **Proof**: [4.3-settings.png](implemented-proof-images/4.3-settings.png), [4.3-settings-dark.png](implemented-proof-images/4.3-settings-dark.png) (the goldens)
- **Manual checks**: none
- **Glutter issues**: none

## Step 4.4: Tray, start at login and checks by itself
- **Date**: 2026-11-27
- **Branch**: feat/step-4.4-gui-tray
- **Summary**: with `tray.enabled` and a tray on the desktop, gsoft keeps an icon there (Glutter's `SystemTray`): Soft's logo, with an amber dot and the status NeedsAttention while updates are available; its menu has Show, Check for updates, Update all (when something is outdated or missing), Quit; a click shows the window. The close button hides the window with the tray, and quits otherwise; quitting while an operation runs asks ("An update is running. Quit and cancel it?") and ends gsoft once the cancelled operation has ended. `--background` starts hidden when gsoft keeps an icon in the tray. One gsoft at a time: `internal/core/instance` listens on `<runtime>/gsoft.sock` (folder 0700, socket 0600), a second gsoft asks the first to show its window and exits with 0, and a socket that does not answer as a gsoft is replaced. The autostart entry is written again at the start (`EnsureAutostart`). With `updates.check`, gsoft checks at the start and every minute looks whether a check is due (the settings read again first), never while an operation runs; such a check records its time, says nothing on the screen but its progress, logs a failure, and with `notify.updates` shows one notification ("1 update is available") that shows the window when clicked. Turning the tray off while the window is hidden, or learning that the desktop shows no tray icons, shows the window. `app.CheckDue` (shared with the TUI) and `app.UpdatesAvailableWords`; `internal/gui/icon` draws the logo (the tray's icon until step 4.5 makes the files).
- **Decisions**: Glutter tells that the desktop has no tray only through the error reporter, after a tray icon was placed; gsoft's reporter matches the Tag by its text (docs/GLUTTER-ISSUES.md). The tray widget is in the tree only while the tray is on, so no test without a tray touches a desktop; every UI test has Glutter's fake desktop and an empty `DBUS_SESSION_BUS_ADDRESS`, so that nothing of a test reaches the user's session. The display test runs its own session bus, whose configuration starts no service, and a small StatusNotifierWatcher in Python (`cmd/gsoft/testdata/sni-watcher.py`).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags: `InstanceChmodFailed`, `InstanceCloseFailed` and `InstanceDeadlineFailed` added to the exceptions with their reasons); the display test passed in headless sway (`scripts/headless-wayland.sh -- go test -tags 'soft_display debug_mode' -run Display ./cmd/gsoft`), and `golangci-lint` with its tag.
- **Tests**: over Glutter's fake tray and notifications (debug builds, as on Linux): the tray's menu, title and status, and Update all and Check for updates from it; the close button with the tray, without it, and without a tray on the desktop; quitting while an operation runs from the close button (kept and quit) and from the tray's Quit, with a golden of the question; the tray's Quit; turning the tray off while hidden; the error reporter's TrayUnavailable; `--background` with and without the tray; another gsoft showing the window; checks that the setting starts at the start and at their interval with a fake clock for each choice, the notification and its click, none without `notify.updates`, none when nothing was found or the check failed, none while an operation runs (and one at the next minute), a check that cannot record its time, the timer's channel. `internal/core/instance`: the first claims and the second asks, one show waits, a leftover and a socket that answers wrongly are replaced, Close, a wrong word, every failure by its route. `cmd/gsoft`: `--background`, another gsoft (exit 0, no window), the claim's and the autostart's failures. The icons.
- **Display tests**: `soft_display`: the real gsoft, with the tray on, in headless sway with a private bus and watcher: its window is closed through sway and hides, gsoft goes on, a second gsoft ends with 0 and the window is shown again.
- **Proof**: [4.4-tray.png](implemented-proof-images/4.4-tray.png) (the window shown again by a second gsoft after it was hidden in the tray, from the display test), [4.4-quit-question.png](implemented-proof-images/4.4-quit-question.png) (the golden of the question)
- **Manual checks**: pending, see docs/MANUAL-CHECKS.md (the tray on KDE Plasma and on GNOME, the start at login)
- **Glutter issues**: new entry "The tray's availability" in docs/GLUTTER-ISSUES.md

## Step 4.5: Soft's own logo and manifest
- **Date**: 2026-11-27
- **Branch**: feat/step-4.5-logo
- **Summary**: Soft's logo as files: `packaging/logo.svg` and `packaging/icons/soft-<size>.png` (16 to 512), drawn by `internal/gui/icon` and written by `go generate ./internal/gui/icon` (`icon/cmd/makelogo`). The window's icon (sizes 32, 64 and 128, named `gsoft`) and the tray's icon come from the same drawing. `soft.toml` of Soft itself: `gsoft` ("Soft", WM class `gsoft`) and `tsoft` ("Soft (terminal)", `terminal = true`), both with the logo.
- **Decisions**: the window's app id and WM class are `gsoft`, the name of the program, so that the desktop matches the window to its menu entry.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: the packaging files are what `internal/gui/icon` draws now (fails with the command to run when not); `soft.toml` read with `manifest.Read` (two applications, the WM class, the terminal one, the plan of 9 icon files); the window's icon and app id match the menu entry.
- **Proof**: [4.5-window.png](implemented-proof-images/4.5-window.png) (Soft installed by Soft from a proxy on disk made of this tree: gsoft and tsoft listed with the logo read from Soft's own `soft.toml`)
- **Manual checks**: none
- **Glutter issues**: none

## Step 5.1: The whole path
- **Date**: 2026-11-27
- **Branch**: feat/step-5.1-whole-path
- **Summary**: `cmd/soft/life_test.go`: the real `soft` program, built by the test (without network: `GOPROXY=off`, the machine's caches), and the real Go command walk the viewer of `cmd/soft/testdata/proxy` through its life over a proxy on disk, in isolated folders: install (the program, the menu entry and the icons 48x48, 256x256 and scalable; the program runs), list, a new version added to the proxy, check (update available), update (the new version names only its SVG: the two PNG sizes are removed, the entry has the new comment), list, remove (no file is left in the programs folder, the menu entries or the icons, and the list is empty). `desktop-file-validate` checks the entry after the install and after the update.
- **Decisions**: "nothing is left" counts files: the empty folders of the icon theme (`icons/hicolor/<size>/apps`) stay, as they do after other programs' uninstalls, since the theme's folders are shared.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: the life of the desktop application, above.
- **Proof**: [5.1-life.txt](implemented-proof-images/5.1-life.txt) (the same life through `scripts/cli-proof.sh`, with the files after the install and after the update, `desktop-file-validate`, and 0 files left after the remove)
- **Manual checks**: none
- **Glutter issues**: none

## Step 5.2: The security pass and the guide
- **Date**: 2026-11-27
- **Branch**: feat/step-5.2-security
- **Summary**: `docs/SECURITY.md`: each rule of SPEC §17 (and "never writes over what it did not write" of CLAUDE.md) with the tests that prove its refusal, linked to their files, and what Soft does not check; `internal/archtest` `TestSecurityNamesRealTests` fails when a linked test does not exist or a rule names none. The second reading of every place that takes text or a path from a module found two places where text reached the user unsafe, both fixed: the log file (slog's JSON lets DEL, the C1 controls and the format characters through, and an error's metadata may hold a module's text; every record is now made safe with `sanitize.Display` as it is written) and `soft list --json` (it printed a module's U+202E; such characters are now escaped as `\uXXXX`). New tests: Soft adds no network of its own (no `net/http` and the like, `net` only in `internal/core/instance`, which names no network but `unix`) and starts no program but the Go command (no `os.StartProcess`, `syscall.Exec` and the like), with a test that these checkers find what they look for; the desktop app shows every text of a hostile program safe in its list and details. The README and the guide describe the three programs: `tsoft`'s keys, `gsoft`'s pages, tray, checks by itself, start at login and one-at-a-time, and installing `gsoft` and `tsoft` with Soft itself.
- **Decisions**: the JSON of `soft list --json` escapes unsafe characters instead of replacing them, so that the data a script reads stays exact; the log replaces them, as §17 says (SPEC §17 updated).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestSecurityNamesRealTests` (checked to fail with a wrong name); `TestNoNetworkOfItsOwn`, `TestNothingElseIsStarted`, `TestTheCheckersFindWhatTheyRefuse`; `TestTheLogHoldsNothingUnsafe`, `TestSafeRecord`; `TestSafeJSON` and the golden of `soft list --json`; `TestHostileTextIsShownSafe` (desktop app).
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 6.1: The keyring
- **Date**: 2026-11-28
- **Branch**: feat/step-6.1-keyring
- **Summary**: `internal/core/keyring`: the Claude API key in the Secret Service of the session bus that the environment names (godbus v5.2.4): `Status` (without reading the secret), `Get`, `Set` (the default collection, label "Soft: Claude API key", attributes `application=soft`, `service=claude-api`, replacing the key before) and `Remove`, with the `plain` session and the service's prompts for a locked keyring; `ValidKey`. `app.KeyStatus`, `SetKey`, `RemoveKey` (`Options.Keyring`, the real keyring of the environment's bus by default; the log says that a key was stored, never the key). `soft key [set | remove]`: `set` reads the key from standard input, without echo on a terminal. Archtest rule 11 (godbus only under `internal/core/keyring`); CLAUDE.md lists the dependency.
- **Decisions**: the fake Secret Service and its private bus live in the keyring package's own test files, because starting `dbus-daemon` needs `os/exec`, which rule 6 allows only in tests; `internal/app` is tested over a fake keyring. godbus's `Export` is not safe for concurrent use (the race detector found it in the fake), so the fake makes its exports one at a time.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags: `KeyringPromptWatchFailed`, `SoftKeyAskFailed` and `SoftKeyEchoFailed` added to the exceptions with their reasons).
- **Tests**: against a fake Secret Service on a private bus: store, read, replace and remove, every session closed; status of an unlocked and a locked keyring without reading the secret or prompting; a locked keyring unlocked by its prompt for get, set and remove; a dismissed prompt, a prompt whose answer cannot be read, a prompt that fails, a prompt that never ends until the context does; each call of the service failing; no bus, a bus that is not there, a bus without a Secret Service, no default collection, a stored key Soft cannot use, keys refused before the keyring is asked; the key in no error. `app`: the key methods over a fake, the log without the key, the default keyring of an environment without a bus. `soft key`: goldens of every form, reading from a pipe and a closed file, the key never printed.
- **Proof**: [6.1-key.txt](implemented-proof-images/6.1-key.txt) (the goldens of `soft key`, `soft key set` and `soft key remove`)
- **Manual checks**: pending, see docs/MANUAL-CHECKS.md (storing, reading and removing the key in the real GNOME Keyring or KWallet)
- **Glutter issues**: none

## Step 6.2: The model setting and the Claude client
- **Date**: 2026-11-28
- **Branch**: feat/step-6.2-claude
- **Summary**: the setting `llm.model` (`none`, the default, and the four Claude models), with the words and explanations the UIs show (`app.ModelText`). `internal/core/claude` over the official Go SDK v2.15.0: `New(Options{Key, Model, BaseURL, Timeout})` and `Ask(ctx, Request{System, User, Schema, WebSearch})`: one streamed request to the beta Messages API with adaptive thinking, the effort `high`, `max_tokens` 64000, the answer constrained to the JSON schema, the server-side fallback (`fallbacks: "default"`) for the models that have it, and the web search tool (the basic one for Haiku) when asked; a paused turn continued up to five times; the text written after a fallback block taken as the answer; the tokens and searches counted. `Answer.Decode` reads the answer strictly. Every way a request fails has its Tag: a refusal with its category, an answer cut, the context exceeded, too many pauses, an answer that is not JSON or too long, a stream Soft cannot read, and the API's errors by status (key refused, forbidden, model unknown, too large, rate limited, overloaded, server failure, other refusals) and the network. CLAUDE.md and archtest rule 11: the SDK only under `internal/core/claude`.
- **Decisions**: the client is made with `option.WithoutEnvironmentDefaults()`, so that no `ANTHROPIC_*` variable (base URL, key, custom headers) reaches the SDK, and without OpenTelemetry. The SDK sends the key as `Authorization: Bearer`. The TUI's settings page shows the new setting at once, since it lists the whole schema (its goldens changed by those two lines).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: against a fake Messages API on `127.0.0.1`, port 0: the request as sent (path, the key in its header and nowhere else, model, `max_tokens`, streaming, adaptive thinking, effort, the schema, the system prompt, the fallback and its beta, no tools without web search), the web search tool and the fallback for each model, a paused turn continued with the turn sent back, a fallback's answer taken, each stop and each status by its route, no server, a cancelled request, the environment's `ANTHROPIC_*` variables changing nothing, `New` without a key or a model, strict decoding. The setting's choices and its default.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 6.3: What is sent, and the database version 2
- **Date**: 2026-11-28
- **Branch**: feat/step-6.3-source-db
- **Summary**: `internal/core/source`: `Choose(ctx, dir, Limits)` picks the text files of a module's folder in the order of SPEC §7.5 (the root's README, LICENSE, COPYING, `go.mod`, `Cargo.toml`, `soft.toml`, then the other files by path, tests last), within `ReviewLimits` (1 MiB, 256 KiB a file, 2000 files) or `AboutLimits` (256 KiB); links, files that are not regular, binary or not UTF-8, files over the limit, and the folders `vendor`, `testdata`, `node_modules`, `target`, `.git` and every dot folder are left out, each with why (the first 200 listed, the rest counted); files are opened without following links and read within their limit; `Tokens` estimates the input tokens. `Selection.Render` writes the files between lines that hold a random boundary that no file contains. `internal/core/store` version 2: `go_version` renamed `toolchain`, the column `kind` (`go`, `rust`), the table `reports` with `PutReport` and `Reports`; a database of version 1 is brought to 2 in one transaction when it is opened; `store.Program` has `Toolchain` and `Kind` (`KindOrGo`); `soft list --json` says `toolchain` and `kind`.
- **Decisions**: `Put` is now an upsert that replaces the program's files, not `INSERT OR REPLACE`, which deletes the row and, through `ON DELETE CASCADE`, would have taken the program's reports with it at every update. The boundary of `Render` keeps a file's text from ending its block and passing for Soft's own words to the model (the spec's "marked as data").
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags: `StoreReportsReadFailed` added to the exceptions with its reason).
- **Tests**: the order of a selection; everything that is left out and why (a link to a file and to a folder, a FIFO, binary, Latin-1, a file too large, each skipped folder, a dot folder deep in the tree); the total and the count limits; a module that is all left out; the bounded list; a folder that is relative, a file, a link or missing; cancelled during the walk and during the reading; a folder and a file that cannot be read; `Render` with a file that holds a false end. The database: version 1 brought to 2 with its program, files and settings; a migration that fails changes nothing; reports kept, replaced, kept across an update whose files changed, removed with the program; a report that is not whole, of a program not in the list, a table that cannot be read, a row with a bad time; the files that cannot be replaced; kinds.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 7.1: The operations and the command line
- **Date**: 2026-11-28
- **Branch**: feat/step-7.1-review
- **Summary**: `app.Review`, `app.About` and `app.Reports`. A review or an about follows the order of SPEC §12.5: the model setting and the key first, then the program in the list, its source in the module cache, the selection of `internal/core/source`, the question (`app.Question`, answered by the program's `app.Confirm`), the request to Claude (stages `Sending` and `Waiting`), the answer checked against its schema with its texts cut to their bounds, and the report kept in the database and logged without its text. The prompts and the JSON schemas are those of §7.5; about asks with web search. `app.QuestionWords`, `ReportHeader`, `ReviewLines`, `AboutLines`, `VerdictWords` and `ReviewAdvice` give the words of the reports, every text through `sanitize.Display`. New commands: `soft review [--yes] [--last] <name>` and `soft about [--yes] [--last] <name>`. They ask on a terminal, refuse without one unless `--yes` is given, and `--last` shows the kept report without sending anything. `soft info` gains the line `last review:`. Each new failure has its Tag and a sentence.
- **Decisions**: the question is asked through a callback that the operation calls after the selection is made, so the person sees what will be sent (files, size, tokens, what is left out, the web search) before anything leaves; a no ends with `ReviewDeclined`/`AboutDeclined` and nothing sent. A Rust program waits for step 8.2 (`ReviewKindUnsupported`). A report of an older version is shown with the version installed now.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags: `ReviewEncodeFailed` added to the exceptions with its reason).
- **Tests**: over fakes of the keyring, of Claude (a fake Messages API on `127.0.0.1`) and of the Go command: a review kept and shown, about with its developer and sources and web search asked, no model chosen, no key, a no to the question (no request made), a refusal, answers that break the schema (unknown verdict, unknown severity, trailing text), hostile text cut and made safe, a program not installed, a Rust program, a report of an older version, reports that cannot be read. The CLI: goldens of `review`, `review --yes`, `--quiet`, a no, no terminal, `--last` with and without a report, `about`, and `info` with the last review.
- **Proof**: [7.1-review.txt](implemented-proof-images/7.1-review.txt), [7.1-about.txt](implemented-proof-images/7.1-about.txt) (the goldens of the commands)
- **Manual checks**: none
- **Glutter issues**: none

## Step 7.2: The TUI
- **Date**: 2026-11-28
- **Branch**: feat/step-7.2-tui
- **Summary**: `r` reviews the selected program and `a` finds out about it, from the list or from its details page. Both run as the one operation, with their stages. The question comes to the UI thread in order with the progress and is shown on a page with what will be sent (`y` sends; `n`, `Esc` or any other key sends nothing and says so). The report is shown on a page, its long lines wrapped. The details page keeps the reports of the program (read with `App.Reports` when it opens), or says that none is kept, or why they cannot be read. Settings has `llm.model` (a choice that cycles) and a last row for the Claude API key: whether one is stored, and `Enter` opens a field that draws `•` for each character, takes typed or pasted text, stores the key with `Enter`, removes the stored one when empty, and overwrites what was typed when it closes. The settings page now scrolls to keep the selected row drawn. `apptest.Fake` has review, about, reports and the key, with fixed reports.
- **Decisions**: a question that waits survives the quit question: `n` brings it back, and `y` cancels the operation, whose question then ends with `TUIQuestionCancelled`. A no is known to the TUI itself, so it says "Nothing was sent." without the error's sentence. The fake's own no has its Tag `FakeDeclined`, and the helpers of tests in `internal/app/apptest` need no sentences.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: text goldens of the questions of a review and of about, of both reports, of the details with a report, and of the key's row, field and stored key; the footer and the help with the new keys (every list and details golden changed by that line). A no by `n`, `Esc` or another key keeps nothing; quitting while the question waits, keeping it running, then quitting; a question cancelled by its context, by its route; a question of an operation that ended; a review that fails; a hostile report (escape sequences, bidi and bell characters, a summary of 3000 characters) drawn without any of them and within the screen; reports that cannot be read; the key never on the screen while typed or after it was stored, its field's keys, paste, its limit, Esc; a keyring that fails.
- **Proof**: [7.2-review.txt](implemented-proof-images/7.2-review.txt), [7.2-key.txt](implemented-proof-images/7.2-key.txt) (goldens)
- **Manual checks**: none
- **Glutter issues**: none

## Step 7.3: The desktop app
- **Date**: 2026-11-28
- **Branch**: feat/step-7.3-gui
- **Summary**: the details of a program have "Review the code…" and "About…", disabled while an operation runs. The question comes from the operation's goroutine to the UI thread as a dialog that says what will be sent (Send or Cancel; a tap beside it is a no). The review or about runs as the one operation, with its progress line and Cancel. Its report is kept and shown in the details: the verdict in a colour of its own, the summary, the findings by severity with file and line, what to do, and the advice that a review is no guarantee; about shows what it found and the developer with the sources, all selectable. The reports of a program are read when its row is selected, or the details say why they cannot be. Settings has a Language model group: the model as radio choices with what each is good at, and the Claude API key with whether one is stored, a field that hides what is typed, Save (which empties the field before the key is stored) and Remove.
- **Decisions**: a no is known to the window itself, which says "Nothing was sent." in a snack bar instead of a failure dialog. A question that waits when its operation is cancelled ends with `GUIQuestionCancelled`. The settings goldens are now 1600 pixels high, so that they show the whole page.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: PNG goldens of the question dialog, of a review in the details (light and dark), of about in the details, and of Settings with the Language model group (light and dark); Send keeps and shows the report; Cancel keeps nothing and shows no failure; the buttons disabled while an update runs; a question cancelled with its operation, by its route; a review that fails; a hostile review (escape sequences, a bidi override, a bell) shown without any of them; reports that cannot be read; the model chosen once; the key saved, the field emptied, the key in no text, removed; a keyring that fails.
- **Proof**: [7.3-review.png](implemented-proof-images/7.3-review.png), [7.3-settings.png](implemented-proof-images/7.3-settings.png) (goldens)
- **Manual checks**: none
- **Glutter issues**: none

## Step 7.4: The security pass of the language model, and the guide
- **Date**: 2026-11-28
- **Branch**: feat/step-7.4-llm-security
- **Summary**: `docs/SECURITY.md` has the rules of the language model, each with the tests that prove its refusal: the network rule now names the Claude API as its one exception (the SDK only under `internal/core/claude`, nothing sent without a model, a key and a yes, the environment's `ANTHROPIC_*` variables changing nothing); the model's answer as hostile text (schema, bounds, safe text in the three programs, the boundary of what is sent); the key in the keyring only (not in an error, the log, the screen or the request but its header). What Soft does not check now says that a review can be wrong and that the API's use of the source is Anthropic's. The guide has a section on reviews and about (choosing a model, storing the key, what is sent and its limits, the question, what a review cannot promise, the kept reports), the new commands and keys, the Language model settings; the README names the feature and its commands.
- **Decisions**: reading every place that takes the model's answer once more found that a report kept in the database was read back without its bounds; it is now checked and cut again when it is read (`ReportInvalid`, `ReportTooLarge`), since another program may have written the database.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: a kept report with an unknown verdict, one larger than any answer, and one whose summary is too long (cut); `TestSecurityNamesRealTests` over the new rules.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 8.1: A repository as the argument, and the picker
- **Date**: 2026-11-28
- **Branch**: feat/step-8.1-pick
- **Summary**: an install argument may name a module (a repository). When the Go command knows a module at the path (`go list -m`), Soft downloads it and lists its programs: the `[[app]]` entries of its `soft.toml` in their order, then its other `main` packages by path (`gotool.Packages`: `go list -mod=readonly -e -json=ImportPath,Name ./...` in the module's folder, without a go.work; at most 100). One program is taken without asking; several are asked through `InstallOptions.Pick` before the lock is taken, and the picked packages are installed at the module's version, remembering the query the user gave. A package path or a pattern is installed as before. `soft install` asks on a terminal (`Install which? (numbers separated by commas, or "all")`), and takes `--app <name|id>` (repeatable) and `--all`; without a terminal and without them, a module of several programs fails with `InstallPickNeeded`, which names them. `app.PickHeader` and `app.PickWords` give the words, made safe.
- **Decisions**: the question whether an argument is a module prints nothing; when it fails, the argument is a package and `go install` says what is wrong with it. A program without an `[[app]]` is marked as one that runs in a terminal (for Open, step 8.2). An answer with nothing picked is `InstallNothingPicked`, as a no to a review is.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `gotool.Packages` with a fake Go command (its arguments, folder and `GOWORK`; an import path that starts with `-` left out; each failure by its route) and with the real one. Over the fake Go command: a module of an application, two command-line programs and a library (the order, the words, the query remembered); a module of one program (no question); a module without `soft.toml`; a package path as before; nothing can ask, nothing picked, a package the module does not have, a question that fails, a module with no program, a module that cannot be downloaded, more than 100 programs. With the real `go` and the proxy on disk, a module of two programs of which one is picked. `soft` goldens of the question, `--all`, `--app` by name and id, an unknown `--app`, a wrong number, nothing picked and no terminal; the answers read (`chosen`).
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 8.2: Opening a program
- **Date**: 2026-11-28
- **Branch**: feat/step-8.2-open
- **Summary**: `internal/core/launch` starts an installed program when the user asks. `Start` starts it by its full path with no arguments: detached in a session of its own, in the home folder, with no standard streams and without the `SOFT_` variables, and reaped when it ends. `StartInTerminal` runs it in a terminal through `/bin/sh -c` with the line of SPEC §12.7, where the path and the name are the shell's arguments `$1` and `$2`, never part of its text; the terminal waits for Enter after the program ends. The terminal is the setting `terminal.command` (words, the first found in PATH unless it is a full path, never starting with `-`), else `xdg-terminal-exec`, else the first of a list (ptyxis, kgx, gnome-terminal, konsole, xfce4-terminal, foot, kitty, alacritty, xterm), each with the arguments it takes before a command. `launch/launchtest` records the calls. Settings have a text kind (one line of at most 200 characters, no unsafe character), and `terminal.command` is the first setting of that kind. `app.Open` opens an installed program by name: in a terminal when it has no `[[app]]` or its `[[app]]` says `terminal = true`. `soft open <name>` says what it opened. archtest rule 6 allows `os/exec` in `launch`.
- **Decisions**: the TUI's Settings page keeps the value of a text setting until step 8.3 gives it its field (a `TODO(step 8.3)` in `nextValue`). `docs/SECURITY.md`'s start rule is rewritten in this step, since the rule it replaced ("Soft never starts an installed program") stopped being true here; step 8.5 reads it again.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: the command of `Start` (path, arguments, folder, environment, session, streams) and its refusals by their routes; `StartInTerminal` with the setting (words, a full path), `xdg-terminal-exec`, the first terminal of the list, a terminal without arguments, a path and a name with spaces, quotes and `$(…)`; its refusals (a relative path, no terminal, a setting that starts with `-`, a setting not in PATH, a terminal that cannot start); the shell line run by `/bin/sh` on a fixture program that prints and fails, with the `read` answered, and nothing of the name run; a detached program that runs in the home folder without `SOFT_` variables; over `launchtest`: an app with a window, `terminal = true`, a program without `[[app]]`, the setting passed on, a missing file, a name not installed, a launcher that fails; the text setting good and refused; `soft` goldens of open, open in a terminal and an unknown name.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 8.3: The TUI
- **Date**: 2026-11-28
- **Branch**: feat/step-8.3-tui
- **Summary**: installing a module of several programs opens the picker page: the module and version, then a checkbox for each program (its application's name, `id` and comment, or that it is a command-line program), apps first. `↑↓`/`j`/`k`/`PgUp`/`PgDn`/`Home`/`End` move, `Space` (or `x`) ticks, `Enter` installs the ticked ones, `Esc` installs nothing. The question comes from the install's goroutine in order with its progress and waits for the answer or the end of its context (`TUIPickCancelled`), like a review's question. `o` opens the selected program from the list or its details; it is no operation, so it works while one runs, and the lower part says "opened X" or "opened X in a terminal", or why not. On the settings page, `Enter` on a text setting (`terminal.command`) opens a field with its value: `Enter` keeps it, an empty field goes back to the default, `Esc` changes nothing; the field takes one line of at most 200 characters, and its end is shown when it is wider than the screen. The keys page names `o` and that `i` takes a repository; the details' footer names `o`. `apptest.Fake` picks from a module that `SetModule` gives (`apptest.Notes()` is a fixed one) and opens.
- **Decisions**: nothing ticked is what the user chose, so the TUI says "Nothing was picked, so nothing was installed." as a notice, not as a failure (as with a review that was not sent). The picker starts with nothing ticked.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: text goldens of the picker, the picker with two ticks, the list after the install, the text field and the setting after it; every key of the picker; nothing ticked, Esc, and ticked then unticked install nothing; quitting while the picker waits; a pick cancelled by its context, by its route; a pick of an operation that ended; a picker of 40 programs at 60×16 that scrolls; a hostile picker made safe; `o` on an app, on a command-line program and from the details; `o` while a check runs; an Open that fails; `o` on an empty list; the text field's keys, its cursor, a paste of several lines with escape and bidi characters cut to 200, a value the application refuses; `settingWords`. The fake's picking and Open with their routes.
- **Proof**: [8.3-pick.txt](implemented-proof-images/8.3-pick.txt) (golden)
- **Manual checks**: none
- **Glutter issues**: none

## Step 8.4: The desktop app
- **Date**: 2026-11-28
- **Branch**: feat/step-8.4-gui
- **Summary**: installing a module of several programs opens the picker dialog, "Install from <module>?": the module, version and number of programs, then a checkbox tile for each program, apps first, with its icon (the application's own, or the placeholder: its first letter, or a terminal for a command-line program), its name, and its `id` and comment, or that it is a command-line program that Open runs in a terminal. Install is enabled once something is ticked; Cancel, or a tap beside the dialog, installs nothing and says "Nothing was picked, so nothing was installed." in a snack bar. The question comes from the install's goroutine and waits for the answer or the end of its context (`GUIPickCancelled`). For the icon, `app.Choice` has `Icon`: the application's SVG, else its largest PNG, read and checked from the module as an install checks them; an icon that cannot be read is logged and the placeholder drawn. Each row has an Open button (an icon with the tooltip "Open <name>") and the details an Open button before Review and About; Open is no operation, so it works while one runs, says "Opened X." or "Opened X in a terminal." in a snack bar, and shows a failure in the failure dialog. Settings has a Terminal group: the explanation, a field for `terminal.command` (at most 200 characters) and Save, which is enabled when the field differs from the setting; an empty field saves the default. A new read of the settings fills the field again only while the user has not changed it.
- **Decisions**: the install's progress line showed what the user typed as it was; the picker's hostile-text test found it, and it is now made safe like every other text.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: PNG goldens of the picker with two ticks (light and dark) and of the list with Open after an open; every changed golden looked at (each row's Open icon, the details' Open, the Terminal group on the settings pages, which are now 1800 pixels high). Install disabled with nothing ticked; Install with two ticks; Cancel after a tick installs nothing and shows no failure; a pick cancelled with its operation, by its route; a hostile picker (escape, bidi and bell characters in the module, the name and the comment) with no unsafe text on the screen; the words of a choice; Open from a row, from the details, while a check runs, and an Open that fails; the Terminal field saved and emptied; the field following the setting until the user types. In the application: the choices' icons (an SVG, the largest PNG, a broken PNG, a program without an `[[app]]`).
- **Proof**: [8.4-pick.png](implemented-proof-images/8.4-pick.png) (golden)
- **Manual checks**: none
- **Glutter issues**: none

## Step 8.5: The security pass of picking and opening, and the guide
- **Date**: 2026-11-28
- **Branch**: feat/step-8.5-security
- **Summary**: `docs/SECURITY.md`'s rule on starting programs now says all of Open: only on the user's Open in each program, by the full path, with no arguments, detached, in the home folder, without `SOFT_` variables, never during an operation; when a terminal is used and which one; the fixed shell line with the path and the name as its arguments. It names the tests of each refusal, a new one among them (no install, pick, check, update or removal starts anything). A new rule, "Picking from a module runs nothing of it", says what `go list` is run with and why it builds, runs and writes nothing, and that the choices are bounded, checked, made safe and the only packages that can be installed, with their tests. What Soft does not check names the user's own terminal. The guide has installing from a repository (the question, `--app`, `--all`), Open and the terminal, the `o` key and the picker of `tsoft`, Open, the picker and the Terminal group of `gsoft`, `terminal.command` in the table of settings, and, for authors, how the picker lists their programs and when to set `terminal = true`. The README names the picker and Open, and their commands.
- **Decisions**: reading the launcher once more found that a terminal setting such as `../x` was looked up by joining it to each folder of `PATH`, which could leave the folder; a name with a slash is now never looked up in `PATH` (a full path still works).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestNoOperationStartsAProgram`; `TestFindInPath` with `../<folder>/term` and `./term`; `TestSecurityNamesRealTests` over the new rules.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 9.1: GitHub
- **Date**: 2026-11-28
- **Branch**: feat/step-9.1-github
- **Summary**: `internal/core/github` speaks GitHub's REST API with `net/http`. `Search(ctx, query, page)` asks `/search/repositories` for 30 results a page, the most starred first, with `User-Agent: soft`, GitHub's media type and API version, and the token as `Authorization: Bearer` when there is one; `Featured(ctx)` is the search `topic:soft-app user:rm4n0s`. `Raw(ctx, owner, name, branch, file)` reads a file at the root of a branch from `raw.githubusercontent.com`, 64 KiB at most, without the token, and says when it is not there. Each request takes 20 seconds at most and follows no redirect. An answer is 1 MiB at most; a result whose owner, name or default branch is not one GitHub gives is left out and counted; descriptions and licenses are made safe and bounded, topics that are not topics are left out, and the repository's address is made from its checked names, not taken from the answer. A refusal that is GitHub's rate limit (403 with no requests left, a `Retry-After`, or 429) is `GitHubRateLimited`, with when it ends (the reset GitHub gives, or the seconds it says to wait, or a minute when neither is believable) and whether a token was sent; every other failure has its Tag. The keyring has items: `keyring.ClaudeKey` and `keyring.GitHubToken` ("Soft: GitHub token", `service=github-token`), and `Keyring.For(item)` works on another item with the same functions. `internal/archtest` allows `net/http` in `internal/core/github` only.
- **Decisions**: the base addresses, the transport and the clock are options, so that the tests use a fake server on 127.0.0.1. `docs/SECURITY.md`'s network rule was brought up to date in this step, since it said that no source file imports `net/http`; step 9.5 reads it again.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: against a fake server on 127.0.0.1: the search's request as sent (the query, sort, order, page, the headers, the token), the featured search without a token and without an `Authorization` header, a page of results, hostile results (escape, bidi and bell characters, a description of 2000 characters, an owner starting with `-`, a name `../etc`, a name with a space, a branch `../../x`, topics that are not topics, a license with escape characters, no license), more results than a page, four kinds of rate limit with their reset, a refusal, a 403 that is no limit, a redirect, an answer that is not JSON, too large or cut short, no server, a cancelled context, an address that is no address, a query empty, too long or on two lines, pages out of range; raw files found, missing, on a branch with a slash, without the token; their refusals by their routes; the checks of names and branches; the token beside the Claude key in the fake Secret Service; the network rule refusing `net/http` elsewhere, `crypto/tls`, and `net` outside the instance package.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 9.2: Discover in the application and the command line
- **Date**: 2026-11-28
- **Branch**: feat/step-9.2-discover
- **Summary**: `app.Featured` reads Soft's featured repositories; `app.Search(words, all, page)` searches GitHub for the user's words (one line of at most 256 characters, `SearchWordsInvalid` otherwise) with `topic:soft-app`, or with `language:Go` for all Go repositories; both send the GitHub token of the keyring when there is one, and search without it when the keyring cannot be asked. `app.Inspect` reads the `soft.toml` and `go.mod` of the first 20 results, four at a time (each handed to its goroutine through `errors.Async`): the `soft.toml` goes through the manifest's checks (`manifest.Parse`, which checks the text without a module folder and looks for no icon), the module path is the `module` line of `go.mod` checked like an argument, and a result that cannot be read keeps its error while the others are read. `Result.InstallModule` refuses a result without a readable `go.mod` (`GitHubNoModule`), `ModuleDiffers` says when the module is not the repository's address, and `ResultWords` says the apps and their platforms, "no soft.toml", or why the `soft.toml` is refused. The database is version 3: reports are kept by module, whether it is installed or not, brought from version 2 in one transaction (of two programs of one module, the newer report of each kind is kept). `ReviewModule` and `AboutModule` review a module at a query before it is installed, `ModuleReports` reads a module's reports, and `Reports(name)` reads those of the program's module, so a review made before an install shows after it. `GitHubTokenStatus`, `SetGitHubToken` and `RemoveGitHubToken` keep the token in its keyring item. `soft search [--all] [--json] [<words>...]` prints stars, repository (with its module when it differs, and "archived"), description and apps, or JSON; `soft github key [set | remove]`; `soft review` and `soft about` take a module with a slash, and a version, as well as a program's name.
- **Decisions**: until the manifest reads `platforms` (step 10.1), every application of a result is shown for `linux`, the default the spec gives. The question and the header of a report name the module when there is no installed program. The kept-report errors name the module, which is always known.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: over a fake GitHub on 127.0.0.1: the featured list, a search of each kind with the queries and the token as sent, words too long or with an escape, a rate limit, a keyring that fails (no token sent); results with a valid `soft.toml`, a refused one, none, a module elsewhere, no `go.mod`, a `go.mod` with a flag; the first 20 of 25 inspected; files that cannot be read, by the route across `errors.Async`; `modulePath`; the token kept apart from the Claude key and never logged. A review of a module before its install, kept and shown in the program's reports after it; a pattern, a flag, a version that is a flag, and a module the Go command does not know refused by their routes. The store: version 2 brought to 3 with two programs of one module, reports kept before an install and after a removal. `manifest.Parse` and its refusals. `soft` goldens of the featured list, a search, no results, JSON, a rate limit, the token's commands, a review of a module and the kept about of a module; the commands' calls; `soft github` with an unknown action.
- **Proof**: [9.2-search.txt](implemented-proof-images/9.2-search.txt) (golden)
- **Manual checks**: none
- **Glutter issues**: none

## Step 9.3: The TUI
- **Date**: 2026-11-28
- **Branch**: feat/step-9.3-tui
- **Summary**: `/` opens the Discover page. The first time, it reads the featured list (and the results' `soft.toml` and `go.mod`); it keeps its results while the TUI runs. The search field takes the keys: `Enter` searches (an empty field among soft-app repositories is the featured list again), `Tab` switches between soft-app repositories and all Go repositories and searches again, `↓` goes into the results. In the results, two lines each (stars, repository and description; then the apps and their platforms, "no soft.toml" or why it is refused, the module when it differs, archived), `↑↓`/`j`/`k`/`PgUp`/`PgDn`/`Home`/`End` move, `↑` at the top and `/` go back to the field, `Enter` installs the result's module through the picker, `r` reviews it and `a` finds out about it before it is installed, and their report page goes back to Discover (a no goes back there too). A result without a readable `go.mod` says so and installs nothing. A failure of GitHub, such as its rate limit, is said in the page, wrapped. An older search's answer is left out when a newer one was sent. The settings page has the GitHub token's row after the key's: `Enter` asks for it in the same hidden field (`Token:` and a `•` for each character), an empty field removes it. The keys page and the footer name `/`. `apptest.Fake` has fixed results (`apptest.Results()`), searches over them, reviews a module, and keeps a token.
- **Decisions**: the searches are no operation: they run beside one, as Open does; installing, reviewing and about from a result are operations, one at a time.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: text goldens of the featured list, the results with one selected, no results among all Go repositories, and a rate limit; the field's cursor; the featured list read once; Tab both ways; every key of the field and of the results; a paste on several lines with an escape; Esc and q; an install from a result through the picker; a result without a module (install and review refused by their route); a review and an about of a result, the way back to Discover after the report and after a no, and to the list after a review of an installed program; one operation at a time; an older search left out; the token's field (never drawn, stored, removed, nothing to remove), kept apart from the Claude key; the settings goldens with the token's row.
- **Proof**: [9.3-discover.txt](implemented-proof-images/9.3-discover.txt) (golden)
- **Manual checks**: none
- **Glutter issues**: none

## Step 9.4: The desktop app
- **Date**: 2026-11-28
- **Branch**: feat/step-9.4-gui
- **Summary**: the rail has a Discover destination between Programs and Settings. The page has a search field (256 characters at most), a filter chip "All Go repositories" and Refresh; the first time it is opened it reads the featured list (and the results' `soft.toml` and `go.mod`), and it keeps its results while the app runs. Each result is a card: its name and address (shown, never opened), description, a star icon with the stars, last update, license, archived, its apps and their platforms (or "no soft.toml", or why it is refused, in the error color), the module when it differs, and Install, Review… and About…, which are off for a result without a readable `go.mod`. Install goes to the Programs page and installs the module through the picker; Review… and About… ask the same question as for an installed program, naming the module, and show the report in a dialog that leaves the page on Discover. A failure of GitHub, such as its rate limit, is said on the page and logged. Settings has a GitHub group after the language model: whether a token is stored and how many searches GitHub allows, a field that hides what is typed (emptied before the token is stored), Save and Remove.
- **Decisions**: the operations of a card use the context below the navigator, as the tray's do, because the card is gone when the page changes; the stars are an icon, since a ★ in text depends on the font.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: goldens of the featured list and of the results, light and dark; the featured list read once and again on Refresh; the chip and a search with no result; a rate limit (route and sentence); an install from a result through the picker; a result without a module (buttons off, the install refused with its sentence); a review and an about of a result and the page after the report; the token (stored, in no text, kept apart from the Claude key, removed); every golden again with the new rail destination, and the settings goldens with the GitHub group.
- **Proof**: [9.4-discover.png](implemented-proof-images/9.4-discover.png) (golden)
- **Manual checks**: none
- **Glutter issues**: none

## Step 9.5: The security pass of Discover, and the guide
- **Date**: 2026-11-28
- **Branch**: feat/step-9.5-security
- **Summary**: `docs/SECURITY.md` names GitHub's answers among the hostile input and has three new rules, each with the tests of its refusals. "What GitHub returns is hostile text" covers the bounds of an answer and of a file, the names left out, descriptions, licenses and topics made safe, a `soft.toml` checked as an installed module's, a `go.mod` whose module is no path, an address shown and never opened, and the install of a result as an install of its module path. "The words sent to GitHub" covers what a search sends (the words, 256 characters on one line, and the qualifier), and when (only when asked; the featured list once). "The GitHub token is in the keyring only and goes to api.github.com only" covers the addresses, the header, redirects, the keyring's check of the token, the log, the command line and the two UIs. What Soft does not check names the topic `soft-app`, which anybody can set. The guide has Discover in the three programs, `soft search`, reviewing a module before an install, the GitHub token and how to make one with no permission, the `/` key of `tsoft`, the Discover page of `gsoft` and, for authors, the topic `soft-app` and what Discover reads from their default branch. The README names Discover, `soft search`, `soft github key`, reviewing a module, and the topic for authors.
- **Decisions**: none.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestRedirectsAreNotFollowed` (a redirect of the API or of a raw file to another server on 127.0.0.1 is refused, and that server gets nothing); `TestTheAddresses`; `TestTheTokenIsChecked` (keyring); `TestAHostileRepositoryIsMadeSafe` (application: a hostile description, `soft.toml` and `go.mod` reach no text of a result, and Discover starts nothing); `TestAHostileResultIsMadeSafe` in the TUI and the desktop app (a mutation that drops the desktop app's `safe` of a description makes it fail); `TestTheGitHubTokenIsNeverPrinted`; `TestSecurityNamesRealTests` over the new rules.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 10.1: The manifest's platforms and the database version 4
- **Date**: 2026-11-28
- **Branch**: feat/step-10.1-platforms
- **Summary**: an `[[app]]` of `soft.toml` takes `platforms` (`linux` and `android`, in the manifest's order, each once; another name is left out with a warning, made safe; `["linux"]` when the key is left out; 8 names at most) and `android-permissions`. With `android`, the `id` is required and must be an Android application ID, and each of at most 32 permissions is checked; each rule has its Tag (`ManifestTooManyPlatforms`, `ManifestAndroidIDMissing`, `ManifestAndroidIDInvalid`, `ManifestTooManyPermissions`, `ManifestPermissionInvalid`) and its sentence. `manifest.App` has `Platforms`, `AndroidPermissions` and `RunsOn`; the `packaging/` layout gives `linux`. An application without `linux` gets no menu entry on the computer (`manifest.For` leaves it out) and is not among the picker's applications: its package is listed with the module's other programs. Discover's results show each application's platforms from its `soft.toml`. The store is at version 4: the table `android_apps`, made from version 3 in one transaction; `PutAndroidApp`, `RemoveAndroidApp`, `AndroidApps(device)`, `AndroidDevices()` (each phone with the model of its most recently changed app) and `SetAndroidChecked` (the check's record per phone).
- **Decisions**: `android-permissions` on an application that is not for `android` is left out with a warning, as an unknown key is (the spec says what it is for, not what an application for the computer does with it); a list of platforms that names none Soft knows (`[]`, or only a newer Soft's) is an application for no platform this Soft knows: installed on the computer as a command-line program, and Discover says "no platform this Soft knows". `AndroidDeviceRowInvalid`, `AndroidAppsReadFailed` and `AndroidDevicesReadFailed` are in docs/ERROR-TAGS-UNTESTED.md for the same reasons as their counterparts of the programs.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestPlatforms` (none said, linux and android with permissions, android only, a platform of a newer Soft and twice the same, only a newer Soft's, an empty list, permissions without android, a hostile platform's warning made safe); `TestReadRefuses` with every new refusal by its route (platforms not a list or not strings, too many, android without an id, Android IDs of one part, a digit first, a `-`, an empty part, a trailing `.`, permissions not a list, too many, empty, with a space, with a `/`, too long); `TestFor` with an application for android only (no menu entry) beside one for both; `TestAnApplicationForAPhoneOnly` (the picker and the install); `TestInspect` with platforms; `TestVersion3IsBroughtTo4` (the program, its files, the report and the setting kept); `TestAPhonesApps` (kept, listed by phone in order, replaced, the phones and their models, the check per phone, removed from one phone, removed twice); `TestAndroidFailures` (an app that is not whole, a table gone, a row with a time that is not one).
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 10.2: The Android SDK, the phones and the signing key
- **Date**: 2026-11-28
- **Branch**: feat/step-10.2-android
- **Summary**: `internal/core/android` runs the SDK's programs. `SDKDir` decides the SDK's folder by SPEC §5.1 (`--android-sdk`, `SOFT_ANDROID_SDK`, both absolute, `ANDROID_HOME`, `ANDROID_SDK_ROOT`, `~/Android/Sdk`); `Find` looks for `platform-tools/adb`, `zipalign` and `apksigner` of the highest build-tools that has both, the NDK (`ANDROID_NDK_HOME`, else the highest under `ndk/` with its `source.properties`) and `java` in the absolute folders of `PATH`; `SDK.Check(parts...)` gives `AndroidSDKMissing`, naming what is missing and the `sdkmanager` package of each. `Tool` runs them through a `Runner`: `Exec` starts each in its own process group with the environment it is given, kills the group when the `ctx` ends, passes standard error on line by line, cut and made safe, keeps its tail, and bounds standard output. `Phones` (`adb devices -l`, then `getprop` of each phone in state `device`: model, Android version, API level, ABIs; 32 phones at most; a state that is not `device` or `unauthorized` is `offline`; serials Soft would not give back to adb are left out), `Installed` (`pm list packages`), `Install` (`install -r`; the phone's refusal is `AndroidInstallRefused` with its reason, its words made safe, and a sentence for the reasons of SPEC §21.4 step 6), `Uninstall`, `Align` (`zipalign -p -f 4`), `Sign` (`apksigner sign --key --cert`, in place) and `Signer` (the SHA-256 digest of the first signer's certificate, from `apksigner verify --print-certs`); each checks its arguments (no serial, ID or file that starts with `-`; files are absolute paths) and has a Tag for a program that cannot start, that fails and that is cancelled. The signing key: `NewSigningKey` (RSA 3072, a self-signed certificate valid for 30 years), `PEM` (PKCS#8 and the certificate), `ParseSigningKey` (one key block and one certificate block, RSA of 2048 bits at least or ECDSA, the certificate of that key, nothing else; no error holds the key), `KeyDER`, `CertPEM`, `Digest`. The keyring has the item `AndroidSigning` beside the Claude key and the GitHub token, with its own check (PEM text of at most 32 KiB, `KeyringSigningKeyInvalid`). Archtest rule 6 lets `internal/core/android` import `os/exec`. `android/androidtest` fakes `adb` (phones in every state, their `getprop`, their apps and who signed them, refusals, a whole `devices` answer), `zipalign` and `apksigner` over fake APKs, can break any command, and makes a fake SDK under `t.TempDir()`.
- **Decisions**: the commands' arguments follow the SDK's documented usage (`adb devices -l`, `adb -s <serial> shell getprop`, `adb -s <serial> shell pm list packages`, `adb -s <serial> install -r`, `adb -s <serial> uninstall`, `zipalign -p -f 4 <in> <out>`, `apksigner sign --key <pk8> --cert <cert> <apk>`, `apksigner verify --print-certs <apk>`), since this machine has no SDK to ask; the real commands are part of the manual check of step 10.7. `Find` returns what it found and `Check` takes the parts an operation needs, so that listing the phones needs only adb. The sdkmanager packages of build-tools and the NDK are named with `<version>`, since Soft does not know which versions the user's SDK offers. Fixed on the way: the bound on standard output of the Go command (and of the SDK's programs) was not enforced, because the buffer embedded `bytes.Buffer`, whose `ReadFrom` `os/exec` calls in place of `Write`; `TestTheAnswerIsBounded` fails without the fix.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags). `SigningKeyGenerateFailed`, `SigningKeyMarshalFailed` and `SigningCertCreateFailed` are in docs/ERROR-TAGS-UNTESTED.md.
- **Tests**: `TestSDKDir`, `TestFind` (the highest build-tools that has both programs, the NDK with its properties, `ANDROID_NDK_HOME`, a relative folder of `PATH`, what is missing and its packages); `TestPhones` (phones in every state, the commands as sent, no phone); `TestApps` (align, sign, the signer's digest equal to the key's, install, the apps listed, uninstall, every command as sent, no argument from a module or a user that starts with `-`); `TestTheRefusalsOfAPhone` (unsigned, an Android too old, no room, signed with another key before, an app that is not there, an unauthorized phone); `TestHostilePhones` (hostile serials never reach adb, a hostile model and Android version made safe and bounded, a bad API level and ABIs left out); `TestFailures` (each command that cannot start, fails or is cancelled, by its route; no signer; arguments Soft does not give, refused before anything runs); `TestParseDevices`, `TestReadProps`, `TestFailureReason`, `TestRefusalWords`, `TestCompareVersions`; `TestExec` (over the test binary itself: standard output bounded, lines made safe and cut, the tail, a failure, a cancellation that kills the program, a program that is not there) and `TestTailBuffer`; `TestNewSigningKey`, `TestAnECDSAKeyIsTaken`, `TestParseSigningKeyRefuses` (every refusal, none holding the key); `TestTheSigningKeyBesideTheKey` and `TestValidPEM` in the fake Secret Service; `TestTheAnswerIsBounded` (gotool).
- **Proof**: none (the step has no proof item)
- **Manual checks**: none (the real SDK and phone are step 10.7's)
- **Glutter issues**: none

## Step 10.3: The Android tools and the build
- **Date**: 2026-11-28
- **Branch**: feat/step-10.3-build
- **Summary**: `gotool` has `ModFile` (`go mod edit -json` in the module's folder: its requirements, direct or not, and its replace directives), `Deps` (`go list -mod=readonly -deps -json=ImportPath,Standard,CgoLDFLAGS,CgoPkgConfig,CgoFiles,CFiles` with the phone's `GOOS`, `GOARCH` and `CGO_ENABLED`, bounded at 16 MiB) and `RunTool` (`go run <tool>@<version>`, for the paths of `glutter-android` and `gomobile` only, Soft's constants, with the arguments checked: no control character, and every argument that starts with `-` one of Soft's flags with its value after `=`, so that a value of a module is never read as a flag). The application has the steps of SPEC §21.4 that come before an install: `prepareAndroid` chooses the tool from `go.mod` (a direct requirement of Glutter, `v1.17.16` or newer, means `glutter-android`; else one of `golang.org/x/mobile` `gomobile`; a `replace` is refused), reads the `<uses-permission>` names of a gomobile application's `AndroidManifest.xml` (64 KiB at most, strict `encoding/xml`, 32 names at most, each checked; a link refused) and makes the cgo check of D33 over `Deps` (a `-l` of a library that is not one of the NDK's, or `pkg-config`, refused; the standard library's and C files are no reason). `buildAPK` makes a work folder of mode 0700 in the state folder, copies the module into it (folders and regular files only, 512 MiB at most, writable), writes the key (PKCS#8 DER) and its certificate (PEM) into a folder of mode 0700 inside it with mode 0600, runs the tool with `ANDROID_HOME` and `ANDROID_NDK_HOME` set: `glutter-android build -o= -abi= -app-id= -label= [-icon=] -key= -cert= [-permission=]... ./<cmd>` with the largest square PNG of 48 pixels or more written into the work folder as the icon (else a warning), or `gomobile build -target=android/<arch> -o= ./<cmd>` followed by `Align` and `Sign`; removes the key's files as soon as the APK is signed, checks that `Signer` names Soft's certificate (`AndroidSignatureWrong`), gives the APK to its caller to install, and removes the work folder whatever happened. `gotooltest` has fake `github.com/rm4n0s/glutter` (`v1.17.16` and `v1.17.0`) and `golang.org/x/mobile` modules whose commands write a fake APK in the format of `androidtest` and record their folder, the Android variables and their arguments (and fail or wait when asked), `GoSum` (the `h1:` hashes of a fixture, as the Go command computes them), and fixture applications of each kind.
- **Decisions**: the flags of the tools are given as `-flag=value`, which their Go flag parsing reads as SPEC §21.4 writes them, so that a name such as `-Notes` stays a value; the arguments follow `glutter-android`'s `build` in the module cache (`-abi` takes `arm64` and `amd64`, `-key` PKCS#8, `-cert` X.509) and gomobile's documented `build`. The work folder is in the state folder. The icon given to `glutter-android` is the checked PNG's data written into the work folder, never a path of the module. `prepareAndroid` and `buildAPK` are the pieces the operations of step 10.4 put in the order of SPEC §21.4 (the question comes between them). The app's fake Go command does not fake the three new commands: these tests run the real Go command.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags). `AndroidModuleInfoFailed`, `AndroidCopyWriteFailed`, `AndroidKeyWriteFailed`, `AndroidKeyRemoveFailed` and `AndroidIconWriteFailed` are in docs/ERROR-TAGS-UNTESTED.md.
- **Tests**: with the real Go command and the proxy on disk: `TestRealGoForAndroid` (`ModFile`, `Deps` with the cgo flags, pkg-config and C files of a package, `RunTool` of the fake glutter-android: its APK, its folder, its variables and its arguments; a failing tool; a program that is not one of the two; arguments refused); `TestABuildOfAGlutterApp` (the APK signed with Soft's key, the tool's exact command in the work folder, the key's files gone when the APK is installed, no work folder left); `TestABuildOfAGomobileApp` (the permissions of its AndroidManifest.xml, the warning of `android-permissions`, align, sign, verify, installed on the fake phone); `TestNoKeyFileIsLeft` (after a failure, a cancellation and a refusal of the phone); `TestTheSignatureIsChecked`; `TestAnAppWithItsOwnCFiles` (built); `TestPrepareRefuses` (a replace, neither tool, a Glutter too old, a C library Android lacks, pkg-config, an AndroidManifest.xml that is not XML, with an entity, with a hostile permission, with 33, too large; no tool runs); `TestChooseTool`, `TestBuildPieces`, `TestCopyModule` (modes, too large, cancelled, a folder that is gone, a file that is there, a folder that cannot be made, a link, a file that cannot be read), `TestAnAndroidManifestThatIsALink`, `TestTheWorkFolderCannotBeMade`; `TestTheAndroidCommandsFail` and `TestModFileAndDepsRead` over a fake Go command.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none (a real build is step 10.7's manual check)
- **Glutter issues**: none

## Step 10.4: The operations and the command line
- **Date**: 2026-11-28
- **Branch**: feat/step-10.4-operations
- **Summary**: the application has the operations of SPEC §21.5. `AndroidPhones`; `AndroidApps(device)` (the phone's list from the database; with the phone connected, an app that is no longer on it is `Missing`; with a serial given no phone is needed); `AndroidInstall(device, args, {Pick, Confirm}, progress)` in the order of §21.4: the arguments checked, the SDK (adb, build-tools, NDK, java) and the phone found (`AndroidNoPhone`, `AndroidPhoneAmbiguous`, `AndroidPhoneUnauthorized`, `AndroidPhoneOffline`, `AndroidPhoneNotConnected`, `AndroidABIUnsupported`), a module's applications for android picked from (a package must be one of them, a pattern is refused, a package's module is the longest of its paths that the Go command knows), the version resolved and the module downloaded, the tool chosen, the permissions read and the cgo check made, an app of that ID that the list does not hold refused (`AndroidAppExists`) before the question, the question (`AndroidDeclined` for a no, `AndroidNotConfirmed` with nothing to ask), the lock, the signing key read or made (with a warning that says to export it), the build for the phone's ABI, the install, and the phone's list; its stages are `Resolving`, `Reading`, `Building`, `Signing` (new), `Installing`, `Done`. `AndroidCheck` (the same questions as Check, recorded per phone, no phone needed), `AndroidUpdate` (what the check found, installed again with its query and first install time kept, the question asked again; `AndroidUpdateGone` when the new version has no such app for android), `AndroidRemove` (uninstalled when it is on the phone, then off the list), `AndroidOpen` (`adb shell monkey -p <id> -c android.intent.category.LAUNCHER 1`, `Tool.Launch`), apps named by name or by ID when two share a name (`AndroidNameAmbiguous`); `SigningKeyStatus`, `ExportSigningKey` (mode 0600, an existing file kept) and `ImportSigningKey` (checked, a stored key replaced only with `replace`). `--android-sdk` is a shared flag, with `SOFT_ANDROID_SDK`; the options take the SDK runner and the signing key's keyring for tests. Words for the results, the phone's states, the question and the key. `soft android devices|install|list|update|remove|open|key`: tables of the phones and of a phone's list (and its JSON with §11's names), the question on a terminal (`--yes` answers; without both, `AndroidNotConfirmed`), the picker with `--app` and `--all`, `update --check`, `key export <file>` and `key import [--replace] <file>`, whose question says what replacing the key costs; an unknown action is a usage error.
- **Decisions**: an install with `--replace` and no terminal fails unless `--yes` answers (SPEC §21.3 says that `--replace` asks; `--yes` is the flag the other questions take). The phone's list shows the phone's model and serial above its table. A remove needs the phone connected; check and list do not when `--device` names the phone. A failed `go env` leaves the toolchain of the phone's list empty rather than failing an install that is already on the phone.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags). `SigningKeyWriteFailed`, `SoftAndroidJSONFailed` and `SoftAndroidPathInvalid` are in docs/ERROR-TAGS-UNTESTED.md.
- **Tests**: with the real Go command, the fake tools and the fake phones: `TestAnInstallOnAPhone` (the question's words, the stages, the app on the phone, the key made and kept, the phone's list, a second install that asks again and keeps the key, nothing on the computer); `TestAnInstallOnAPhoneRefusals` (a no, nothing to ask, an app of somebody else, no phone, two phones, a phone that is not there, unauthorized, offline, 32-bit, the phone's refusal: nothing built, no key made, nothing in the list; a second phone named by `--device`); `TestPickingForAPhone`, `TestAPickOfAnotherPackage`; `TestCheckUpdateRemoveAndOpenOnAPhone` (open, the check without the phone and its record, an update that keeps the first install time, an update of nothing, a missing app installed again, a remove); `TestRemovingAnAppAlreadyGone`, `TestAnUpdateWhoseAppIsGone`, `TestChoosePhoneAndFindApps`, `TestTheSigningKey` (export, import, a refused replacement, `--replace`, an existing file, relative paths, a file that is no key, the key in no log), `TestTheAndroidSDKIsChecked`; `TestLaunch` (android); `TestAndroidWords`; the `soft android` goldens, `TestAndroidCallsTheApplication`, `TestAndroidUsageErrors`; the help goldens with the new flag and commands.
- **Proof**: [10.4-android.txt](implemented-proof-images/10.4-android.txt) (the goldens of `soft android`)
- **Manual checks**: none (a real phone is step 10.7's manual check)
- **Glutter issues**: none

## Step 10.5: The TUI
- **Date**: 2026-11-28
- **Branch**: feat/step-10.5-tui
- **Summary**: `p` opens the Phones page of `tsoft`: it asks adb for the phones each time it opens (`p` on the page asks again; Soft does not watch USB), lists them with their state (the chosen one marked, a ready phone chosen first, `Tab` and `Shift+Tab` choose another; four at most at once), and the apps Soft installed on the chosen phone (name, version, state, label) from its list, which is read again after every operation. `i` opens the install field ("Install on phone:"), `c` checks, `u` updates the selected app, `U` every app, `d` asks whether to remove it from the phone, `o` starts it on the phone (no operation, so it may run beside one); `l`, `?`, `Esc` and `q` as elsewhere. The question before a build (SPEC §21.4 step 4) is a page, as a review's is: `y` builds, any other key builds nothing and says "Nothing was built." (the no is no failure). With no phone, a phone that cannot be listed (the SDK is missing) or no app, the page says so. The install field, the remove question and the quit question are drawn over the page they were opened from and go back to it (`Model.base`). `apptest.Fake` has the Android operations over fixed phones (`Phones`: two ready, one unauthorized) and fixed apps (`PhoneApps`: missing, up to date, outdated), with the question asked before each build.
- **Decisions**: an app is named to the operations by its name, or by its ID when another app of the phone has the same name. The footer of the page names `Esc` last, so that it is always named; `U` is "all" there for room.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestThePhonesPage` (goldens with no phone, one, several, the second chosen, an unauthorized one; `Esc` back to the list), `TestThePhonesPageIsSmall`, `TestPhonesCannotBeListed`, `TestTheKeysOfThePhonesPage` (check, remove, a remove declined, open, update, on the second phone, on a phone not allowed, asking again: each call over the fake), `TestRemoveIsGoneFromTheList`, `TestInstallOnAPhone` (goldens of the field, the question and the result), `TestANoBuildsNothing` (`n`, `Esc`, another key: nothing built, nothing in the list), `TestUpdateOnAPhoneAsks` (a question for each build), `TestQuittingWhileTheBuildQuestionWaits`, `TestOnePhoneOperationAtATime`, `TestAFailureOnAPhoneHasItsRoute`, `TestABuildQuestionCancelledByItsContext`, `TestABuildQuestionOfAnOperationThatEnded`; `TestTheFakesPhones` (apptest); the help goldens with `p`.
- **Proof**: [10.5-phones.txt](implemented-proof-images/10.5-phones.txt) (the goldens of the Phones page)
- **Manual checks**: none
- **Glutter issues**: none

## Step 10.6: The desktop app
- **Date**: 2026-11-28
- **Branch**: feat/step-10.6-gui
- **Summary**: `gsoft` has a fourth page in the rail, Phones (between Discover and Settings). It asks adb for the phones when it is shown and on Refresh (Soft does not watch USB), chooses a ready phone first, and offers a menu of the phones when there are several. It says why when the phones cannot be listed (the SDK is missing), when none is connected, and when the chosen phone is unauthorized, offline or 32-bit (its list is still shown, from the database). The chosen phone's apps are rows with the label, name, version and application ID, their state, Update (when outdated or missing), Open and Remove (asks, saying that the app's data goes with it); above them "Install on phone…" (the install dialog without its switch), "Check for updates" and "Refresh". The operations run as the others do, one at a time with their progress and Cancel, and the phone's list is read again after each. The question before a build (SPEC §21.4 step 4) is a dialog: "Build and install" or Cancel; a no says "Nothing was built." and is no failure. Settings has an Android group: whether the signing key is stored, Export… (the desktop's save dialog, `desktop.SaveFile`, starting with `soft-android-key.pem`; enabled with a stored key) and Import… (`desktop.OpenFiles`, PEM files first; a stored key is replaced only after the question of SPEC §21.3). The window never holds the key: the application gives the UI no key, only paths. `apptest.Fake` has the signing key's methods.
- **Decisions**: the phone menu is a row of its own under the title, so that the three buttons stay on one line at 900 pixels. Opening an app on a phone is no operation (as opening a program is), so Open stays enabled while one runs. The save dialog may let the user pick an existing file; Soft then refuses to write over it (`SigningKeyFileExists`) and says so, as `soft android key export` does.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestPhonesGolden` (no phone, light and dark; three phones, light and dark; one phone; an unauthorized one), `TestThePhonesPageSaysWhatItShows`, `TestPhonesCannotBeListedInTheWindow`, `TestRefreshAsksAgain`, `TestChoosingAPhone` (the menu), `TestTheButtonsOfThePhonesPage` (check, open, remove, a remove cancelled), `TestRemoveFromAPhoneGolden`, `TestInstallOnAPhoneInTheWindow` (the dialog without its switch and the question, goldens; built and listed), `TestCancelBuildsNothing`, `TestABuildQuestionCancelledInTheWindow`, `TestAFailureOnAPhoneIsADialog`, `TestAHostilePhoneIsShownSafe`; `TestTheSigningKeyInSettings`, `TestExportingTheSigningKey` (the save dialog and a cancelled one, over Glutter's fake desktop), `TestImportingTheSigningKey` (the replace question, golden; kept, then replaced), `TestAFileDialogThatFails`, `TestTheSigningKeyIsNeverInTheWindow`; `TestTheFakesSigningKey` (apptest). Every golden with the rail was regenerated and looked at (the rail has Phones; Settings has the Android group).
- **Proof**: [10.6-phones.png](implemented-proof-images/10.6-phones.png) (the golden of the page with three phones)
- **Manual checks**: none
- **Glutter issues**: none

## Step 10.7: The security pass of Android, and the guide
- **Date**: 2026-11-28
- **Branch**: feat/step-10.7-security
- **Summary**: `docs/SECURITY.md` has the rules of SPEC §17 about Android, each with the tests of its refusal: "Arguments to the Go command, the Android tools and adb never start with `-`" (now with the tools' `-flag=value` arguments, adb's checked serials and IDs, and an ID that cannot carry a command into `adb shell`), "An Android build runs a tool, never the module", "A phone's apps are the phone owner's" and "The Android signing key is in the keyring, and in files only for the length of a build"; opening on a phone joins "Soft starts an installed program only when the user asks", hostile phones join "Text is made safe", and "What Soft does not check" says what the tools, an app on the phone and a phone that trusts this computer are. Every place that runs a tool or `adb` or touches the key was read again: the tools get only Soft's flags and `./<cmd>`; `adb`, `zipalign` and `apksigner` get checked serials, IDs and Soft's own absolute paths; the key's files are removed by a deferred removal whatever happens, and the log names paths, IDs and serials only. New refusal tests: an ID with `;`, `$(…)`, a backquote, `|`, `&&` or a new line never reaches `adb shell`; an app on the phone that Soft's list does not hold is neither removed, updated, checked nor started, by its name or ID, and stays on the phone; a hostile phone and app in the TUI. The README and the guide say what a phone needs (the SDK, a JDK, USB debugging, a 64-bit phone), `soft.toml`'s `platforms`, `id` and `android-permissions` and how the tool is chosen, how to install, update, open and remove on a phone in the three programs, and how to back up the signing key. A manual check of a real phone and SDK is in docs/MANUAL-CHECKS.md.
- **Decisions**: none beyond the spec.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestLaunch` (android: IDs that would be shell commands), `TestSomebodyElsesAppIsNeverTouched` (app), `TestAHostilePhoneIsMadeSafe` (tui); `TestSecurityNamesRealTests` over the new sections.
- **Proof**: none (the step has no proof item)
- **Manual checks**: pending, see docs/MANUAL-CHECKS.md (a real phone, a real SDK, a Glutter application installed, updated and removed)
- **Glutter issues**: none

## Step 11.1: Profiles in the core
- **Date**: 2026-11-28
- **Branch**: feat/step-11.1-profiles-core
- **Summary**: The spec has D41 (Discover's profiles, their tokens, private repositories, `GOPRIVATE`), D42 (copying a failure) and D43 (updating Soft), §12.8, §22.4 and the database version 5; the plan has M11. `store` version 5: the table `profiles` (login without regard to case, position, whether the keyring holds a token), with `rm4n0s` in a new database and in one brought from version 4, and `rm4n0s` without a database; `Profiles` and `PutProfiles` (the whole list in one transaction). `keyring.GitHubProfileToken(login)`: one item per profile, found by its login in lower case; the fake Secret Service now replaces an item only when all its attributes match, as the real one does. `github`: `ValidLogin`, `ProfilesQuery`, `Repo.Private`, `Contents` (a root file of a branch through the API with the client's token and `application/vnd.github.raw+json`, 64 KiB at most), queries up to 1024 characters, `Featured` removed (the app searches `ProfilesQuery` of `rm4n0s` until step 11.2). `gotool`: `GoEnv.GOPRIVATE` and `Tool.WithEnv`.
- **Decisions**: D41, D42, D43 (the user's words in the spec). A fix outside the steps came first (commit f319e35): a repository (`github.com/owner/repo`) that the Go command cannot find stops with the Go command's reason instead of being installed as a package.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestTheProfiles`, `TestProfilesThatAreRefused`, `TestProfilesThatTheDatabaseRefuses`, `TestVersion4IsBroughtTo5` (store); `TestProfilesTokensApart` (keyring); `TestTheProfilesSearch`, `TestValidLogin`, `TestContents` (github); `TestEnvWithAFakeGo` (gotool).
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 11.2: Profiles in the application and the command line
- **Date**: 2026-11-28
- **Branch**: feat/step-11.2-profiles-app
- **Summary**: `app.Profiles`, `AddProfile` (the token to the keyring first, removed again when the list cannot be saved), `EditProfile` (a new login takes the token along, unless only its case changed; a token set, replaced or removed; the old item removed once the list no longer names it), `RemoveProfile` (its token too), each refusal with its Tag and sentence; 20 profiles at most. `app.FromProfiles` replaces `Featured`: one search of the profiles without a token, with the GitHub token, and one of each profile with a token, with its token; merged without doubles (a profile's token is kept for a result it found), the most starred first; no profile asks GitHub nothing. `Result.FoundBy`; `Inspect` reads a private result's `soft.toml` and `go.mod` through the API with the token that found it (the keyring asked once per token), a public one's from the raw files without a token. The Go command gets `GOPRIVATE` (the user's own value from `go env`, then `github.com/<login>/*` of each profile with a token) whenever a profile has a token: `GoTool.WithEnv`, `realGo`. `app.ErrorText` (the sentence, each Tag and route, the output made safe). `soft profile [add [--token] | edit [--login] [--token|--no-token] | remove]`, the token read without echo and never printed; `soft search` without words lists the profiles' repositories, or says how to add one. `apptest.Fake` has the profiles.
- **Decisions**: none beyond the spec.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestTheProfilesOfDiscover`, `TestProfilesThatAreRefused`, `TestTheProfilesSearches`, `TestTheGoCommandGetsTheProfilesAsPrivate`, `TestErrorText` (app); `TestTheFakesProfiles` (apptest); `TestSearchCallsTheApplication`, `TestProfileRefusals`, `TestAProfilesTokenIsNeverPrinted` and the goldens `profile*`, `search-no-profile` (soft).
- **Proof**: `docs/implemented-proof-images/11.2-profiles.txt` (the goldens of `soft profile` and `soft search`)
- **Manual checks**: none
- **Glutter issues**: none

## Step 11.3: The TUI
- **Date**: 2026-11-28
- **Branch**: feat/step-11.3-tui
- **Summary**: Discover reads the profiles with its first list and names them above the results ("Profiles: rm4n0s, acme (token) · ctrl+p edits", or how to add one); its first list is "From your profiles" ("none yet" without a profile). `Ctrl+P` (and `P` in the results) opens the Profiles page: the list with the profiles that have a token marked, `a` adds, `e`/`Enter` edits, `d` removes after a question that names the token only when there is one, `Esc` goes back and lists the profiles' repositories again when they changed. The form has the login, the token drawn as dots (overwritten when the form closes, never recorded) and, for a profile with a token, a switch that removes it; `Tab`/`Shift+Tab` move, `Enter` saves, `Esc` cancels. `y` copies the failure shown (the list's notice, Discover's or the Profiles page's failure, the settings' sentences) with `app.ErrorText` and the output of the operation that failed, through `tea.SetClipboard` (OSC 52), and says so; `Ctrl+Y` does it where `y` would be typed. The footers name `y copy the error` (and `l output` after a failed operation) while a failure is shown; the help page has `Ctrl+P` and `y`.
- **Decisions**: `Ctrl+P` rather than `P` alone, because `P` types into Discover's search field; the spec says so.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestProfilesGolden`, `TestProfilesKeys`, `TestDiscoverWithoutProfiles`, `TestAProfileRefused`, `TestTheErrorShownIsCopied` and the goldens `discover-profiles`, `discover-no-profile`, `discover-failure-copy`, `failure-copy`, `profiles*`; the Discover, help and failure goldens changed by the new line and keys were looked at.
- **Proof**: `docs/implemented-proof-images/11.3-profiles.txt` (goldens)
- **Manual checks**: none
- **Glutter issues**: none

## Step 11.4: The desktop app
- **Date**: 2026-11-28
- **Branch**: feat/step-11.4-gui
- **Summary**: Discover reads the profiles with its first list and shows a chip for each under the search bar: a key on a profile with a token, a tap edits it, its × removes it after a question ("Keep" / "Remove", naming the token only when there is one), and "Add profile…"; without a profile, a sentence says how to add one and the first list is "From your profiles: none yet.". The profile dialog has the login (39 characters at most), the token in a field that hides it (emptied before the dialog closes and when it is disposed, so that no widget holds it after Save) and, for a profile with a token, "Remove the stored token"; Add or Save is enabled once there is a login. A change says what it did in a snack bar, reads the profiles again and, when Discover shows the profiles' repositories, those too; a refusal opens the failure dialog. Every failure dialog has "Copy" (it turns into "Copied") and Discover's failure has "Copy": both put `app.ErrorText` on the clipboard through the binding's `Clipboard().SetData`.
- **Decisions**: none beyond the spec.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestDiscoverProfilesGolden` (light and dark), `TestTheProfilesButtons`, `TestDiscoverWithoutProfiles`, `TestAProfileRefusedShowsWhy`, `TestDiscoversFailureIsCopied`, `TestAFailedOperation` (Copy and the clipboard). New goldens `discover-profiles`, `profile-add`, `profile-edit` (light and dark), `discover-no-profile`, `discover-failure-copy`, `failure-copied`; the changed `discover-featured`, `discover-results` (the chips) and `failure`, `failure-details` (Copy) were looked at.
- **Proof**: `docs/implemented-proof-images/11.4-profiles.png` (golden)
- **Manual checks**: none
- **Glutter issues**: none

## Step 11.5: Updating Soft from Soft
- **Date**: 2026-11-28
- **Branch**: feat/step-11.5-update-soft
- **Summary**: `app.SoftModule`, `app.SoftNewer` (the newer version the last check found of Soft's own programs), `app.UpdateSoft` (Update of the programs of `github.com/rm4n0s/soft` in the list; none is `SoftNotInstalledBySoft`, whose sentence says how to install Soft with Soft or to update it as it was installed) and `app.SoftUpdatedWords` (the new version runs from the next start). `soft update --self` (refused with names or `--check`: `SoftUpdateSelfAlone`). `tsoft`: the row "Soft" at the end of Settings, with the version (`Options.Version`) and the newer one found; `Enter` updates Soft and shows the update on the list. `gsoft`: the Version row of Settings has "Update Soft" and what was found; Programs shows a banner "A new Soft is available: v…" with "Update Soft" when the last check found one. `apptest.SoftPrograms` and `Fake.UpdateSoft`.
- **Decisions**: none beyond the spec.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestUpdateSoft` (app: Soft's programs updated, a pinned one kept, another module's untouched, none installed by Soft), `TestTheFakesUpdateOfSoft` (apptest), `TestUpdateSelfTakesNothingElse` and the goldens `update-self*` (soft), `TestUpdateSoftFromSettings` and the goldens `settings-soft`, `update-soft` (tui; the settings goldens with the new row were looked at), `TestUpdateSoft` (gui: the banner, Settings, not installed by Soft) and the golden `programs-soft-banner` (the settings goldens with the button were looked at).
- **Proof**: `docs/implemented-proof-images/11.5-update-soft.png` (golden)
- **Manual checks**: none
- **Glutter issues**: none

## Step 11.6: The security pass of profiles, and the guide
- **Date**: 2026-11-28
- **Branch**: feat/step-11.6-security
- **Summary**: `docs/SECURITY.md` has three new rules with the tests of their refusal: "The tokens of the profiles are in the keyring only and go to api.github.com only", "A private module is fetched with the user's own git access" and "A copied error holds no secret"; "The words sent to GitHub" names the logins and their check, and "What Soft does not check" says what the profiles' lists and a private repository's git access are. New tests: `TestAProfilesTokenIsInTheKeyringOnly` (the token goes to its profile's search and private files only; the Go command, the database and the log never get it; a refused token is in no error) and a redirect of the contents endpoint refused (`TestRedirectsAreNotFollowed`). Every place that reads or sends a profile's token was read again: `profileClient` (the keyring, then a client of the API), `Inspect` (a private result's files through `Contents` only), `goTool` (`GOPRIVATE` from the profiles' logins, never a token). The README and the guide describe profiles, private repositories and what git needs for them, copying a failure and updating Soft; the commands, the keys of `tsoft` and the pages of `gsoft` say what is new. A manual check of a real private repository and of Update Soft is in docs/MANUAL-CHECKS.md.
- **Decisions**: none beyond the spec.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestAProfilesTokenIsInTheKeyringOnly` (app), `TestRedirectsAreNotFollowed` (github); `TestSecurityNamesRealTests` over the new sections.
- **Proof**: none (the step has no proof item)
- **Manual checks**: pending, see docs/MANUAL-CHECKS.md (a private repository of a real profile listed, read and installed; Update Soft)
- **Glutter issues**: none

## Step 12.1: The split view and the report window
- **Date**: 2026-11-28
- **Branch**: feat/step-12.1-report-window
- **Summary**: `app.ReportTitle`, `app.SentLines`, `app.FindingPlace`, `app.FindingCopyText` and `app.ReportCopyText` (a report as plain text, made safe: the header, the verdict and summary or the about, each finding, what was sent, the advice). `gui`: `splitView` (a pane of a width the sash changes within bounds, the other taking the rest; a double click resets it; the whole sash takes the pointer and shows the resize cursor); the report window: `gsoft` runs under a `WindowManager` (`RunWidgetContext` with the root `RunApp` would make), "Open in a window" beside each report of the details opens one window per report (brought back when open, made anew for a newer report, closed with the app), titled "Review of viewer v1.0.0". Its page: a header with the verdict as a coloured chip, the model, the date and what was sent, and "Copy all"; filter chips by severity with their counts; the list of the report's parts (Summary, each finding with its severity badge, title and place, What was sent; for an about: Summary, License and platforms, Needs, Developer, Sources, What was sent) beside the selected part, each scrolling on its own; ↑/↓ move in the list; "Copy" of the part; every text selectable.
- **Decisions**: none beyond the spec (D44).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestReportTitle`, `TestSentLines`, `TestFindingCopyText`, `TestReportCopyText` (app, with hostile texts); `TestReportWindowGolden` (goldens `report-review`, `report-review-dark`, `report-finding`, `report-finding-dark`, `report-review-none`, `report-about`, all looked at), `TestTheReportWindowsList` (chips filter, keys move, Copy and Copy all), `TestTheReportWindowsSash` (drag within bounds), `TestAHostileReportIsMadeSafeInItsWindow`, `TestOpenAReportInAWindow` (one window with its title, brought back, gone with the app). The goldens `review-details`, `review-details-dark` and `about-details` gained "Open in a window" (looked at).
- **Proof**: `docs/implemented-proof-images/12.1-report-window.png` (golden)
- **Manual checks**: none
- **Glutter issues**: none

## Step 12.2: The details panel
- **Date**: 2026-11-28
- **Branch**: feat/step-12.2-details
- **Summary**: the details beside the list are a `splitView`: 340 wide at first, at least 280, and at least 360 left to the list; the width the sash gives stays while the app runs, and a double click gives the first again. The sash now follows the pointer from where it was pressed (`DragStartBehaviorDown`) and adds each move to the last, so moves that come before the next build are not lost (in the report window too). A kept report is a card: the kind and the verdict chip, the header, the summary cut to three lines, the counts by severity as coloured badges ("No findings." for none), "Open review" or "Open about", and "Review again…" or "Ask again…", which stand for the buttons above for a kind with a report. A review or about that ends opens its window; Discover's report of a module opens the window instead of a dialog. The rows of the list keep the whole menu name (two lines at most), the state a coloured badge beside the name and version. Tests put a `WindowManager` above the app, as `Run` does.
- **Decisions**: the spec's §16.1 says how the rows show the state and that the card's "again" buttons stand for those above.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestTheDetailsSash` (wider, the widest and narrowest bounds, kept when the details are opened again, a double click) with the goldens `details-wide` and `details-narrow`; `TestAReviewFromTheDetails` and `TestAboutFromTheDetails` (the card's counts, the window opened at the end) with the goldens `review-details`, `review-details-dark` and `about-details`; `TestAReviewFromDiscover` (the window opened); `TestOpenAReportInAWindow` ("Open review"); `TestTheReportWindowsSash` (the exact width). The list's goldens with the badges were looked at: `programs`, `programs-dark`, `programs-soft-banner`, `details`, `open-row`, `install-done`, `install-dialog`, `install-dialog-filled`, `pick`, `pick-dark`, `remove-dialog`, `progress`, `progress-output`, `failure`, `failure-details`, `failure-copied`, `quit-question`, `review-question`, `review-question-dark`.
- **Proof**: `docs/implemented-proof-images/12.2-details.png` (golden)
- **Manual checks**: none
- **Glutter issues**: new entry "A golden of one window while others are open" in docs/GLUTTER-ISSUES.md (`MatchesGolden` renders the last scene of any view; the tests close the report windows before a golden of the main window)

## Step 12.3: All the profiles' repositories
- **Date**: 2026-11-28
- **Branch**: feat/step-12.3-profiles-all
- **Summary**: `github.Search` takes `SearchOpts{PerPage}` (1 to 100; the default 30) and serves any page within GitHub's first 1000 results (`MaxResults`; `MaxPage` rounds up, so the page of results 991 to 1000 is asked for too); an answer is 4 MiB at most, room for 100 results. `app.FromProfiles` reads every page of each search of the profiles, 100 a page, until GitHub's count, a short page or its 1000 results, merged in order without doubles; `Results.Cut` says that a search had more than GitHub serves, and `app.CutWords` says so. `app.Inspect(ctx, rs, InspectOpts{All: true})` reads the files of the profiles' first 200 results (`MaxInspectedAll`), four at a time; a search's still its first 20. `soft search` without words, `tsoft` and `gsoft` read the profiles' list this way and say when it was cut (`soft search --json` says it on standard error). In `tsoft`, the lines of that sentence are counted in the room of the results, so the last result can be reached.
- **Decisions**: none beyond the spec (§22.1).
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestThePerPageOfASearch` (github: the page size sent and returned, the last page of 100, a page past 1000 refused by its route); `TestTheProfilesListHasEveryPage` (app, over the fake GitHub, which now serves pages: one, three and two full pages asked for, doubles on a later page, the cut at ten pages) and `TestInspectOfTheProfilesList` (20 of a search, all 30 and the first 200 of the profiles'); `TestSearchSaysWhenTheProfilesListIsCut` and the calls of `soft search` ("inspect all"); `TestTheProfilesListIsAllOfIt` (gui, golden `discover-cut`) and `TestTheProfilesListIsAllOfItInTheTUI` (tui, golden `discover-cut`, the last of 45 reached); the UIs' calls now expect `Inspect all` after `FromProfiles`. docs/SECURITY.md names the new bounds and tests.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 12.4: The TUI, and the guide
- **Date**: 2026-11-28
- **Branch**: feat/step-12.4-tui-guide
- **Summary**: `tsoft`'s report page: `y` copies the whole report (`app.ReportCopyText`) through the terminal (OSC 52) and says "The report was copied to the clipboard."; the page's keys show `y copy`, and the help has a row for it (Ctrl+Y still copies the last error everywhere). The guide: "Reading and copying a report" (the window, its list and parts, the chips, the keys, Copy and Copy all, the sash and its double click, the details' sash, `y` in `tsoft`), the details' card and sash in the page of `gsoft`, `y` in the keys of `tsoft`; the README says that a report opens in its own window. `docs/SECURITY.md`: a copied report is made safe like the window's text, with its tests.
- **Decisions**: none beyond the spec.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestAReviewAndItsReport` (tui: `y` copies `ReportCopyText` and says so); the goldens `review-report`, `about-report` and `help` were looked at; `TestSecurityNamesRealTests` over the new paragraph.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 13.1: Select with the mouse, copy with a right click
- **Date**: 2026-11-28
- **Branch**: feat/step-13.1-select-copy
- **Summary**: `gsoft` has no Copy buttons (D45): one `SelectionArea` covers the page of the main window, each dialog (`showDialog`, which every dialog now goes through) and the report window's page, so every text is selected with the mouse and copied from a right click's menu ("Copy", "Select all") or Ctrl+C; the nested selection areas of the details, Discover's results, Settings and the report's part are gone. The report window lost "Copy" and "Copy all" (its keys sit above the selection area, so ↑ and ↓ still move after a click on a text); the failure dialog lost "Copy", and its "Details" show `app.ErrorText` (the sentence, the Tag and route of each error, the output); Discover's failure lost "Copy". `app.FindingCopyText` and the gui's `copyText` are gone; `app.ReportCopyText` stays for `tsoft`'s `y`. A selection in a reversed scroll view takes the wrong texts in Glutter, so the failure's details and the output panel scroll forward, the panel moved to its last line after each frame. The guide says how to copy in `gsoft`; `docs/SECURITY.md` and D42 say what is copied now.
- **Decisions**: D45 (the user, 2026-11-28); D42 changed for `gsoft`.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestTheReportWindowsList` (no Copy button; a text selected with the mouse and copied from the right click's menu; ↑ after it), `TestAHostileReportIsMadeSafeInItsWindow` (a selection across hostile texts copied with U+FFFD), `TestAFailedOperation` (no Copy; the details show the Tag and route; a line selected and copied), `TestDiscoversFailureIsSelectedAndCopied` (a page's text), `TestFindingPlace` (app); the goldens `failure`, `failure-details`, `progress-output`, `discover-failure` (renamed from `discover-failure-copy`) and the six `report-*` were looked at; `failure-copied` is gone.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: new entries in docs/GLUTTER-ISSUES.md: "A selection in a reversed scroll view" (worked around), "A right click after Select all" and "The text copied from several texts" (no workaround)

## Step 14.1: Say whether a profile has a token, and what it reads
- **Date**: 2026-11-28
- **Branch**: feat/step-14.1-token-visible
- **Summary**: the user's profile rm4n0s listed 7 of its 12 `soft-app` repositories, the public ones, and showed no token after a restart. Against a private `oo7-daemon` (the user's keyring), Soft sets, reads, replaces and keeps a profile's token across a restart of the keyring; with the keyring locked, Soft waited for its prompt with no end and nothing on screen, so the save never finished. Now: `keyring` dismisses a prompt that is not answered within `PromptTimeout` (2 minutes), `KeyringPromptTimedOut`, with its sentence. `app.FromProfiles` returns `Results.Tokens` (`TokenFound`: what each profile's token read, its private results counted), and `app.TokenFoundWords` says it, with the access a token needs when it read no private repository. `gsoft`: a profile's chip says "· token", its dialog says whether a token is stored (and that the field stays empty), a line with a spinner says that a change of the profiles runs and that the keyring may ask for its password, and what each token read is under the chips (in red when none). `tsoft` and `soft search` (standard error with `--json`) say what each token read. `apptest.Fake.FromProfiles` gives the tokens. The guide says how a token shows and what it needs.
- **Decisions**: D46.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestPrompts` ("a prompt that is not answered in time is dismissed", by its route, with Dismiss called); `TestTheProfilesSearches` (the token's results and private one), `TestTokenFoundWords`; `TestSearchSaysWhatTheTokensRead` (soft); `TestDiscoverSaysWhatTheTokensRead` (tui, golden `discover-token-reads-none`); `TestSavingAProfileSaysSo` (gui); the goldens `discover-profiles`, `profile-add` and `profile-edit` (light and dark) and `tsoft`'s `discover-profiles` were looked at.
- **Proof**: none (the step has no proof item)
- **Manual checks**: pending, see docs/MANUAL-CHECKS.md (the token of rm4n0s on the real keyring)
- **Glutter issues**: none

## Step 15.1: Remove a token at once
- **Date**: 2026-11-28
- **Branch**: feat/step-15.1-remove-token
- **Summary**: `gsoft`: the profile dialog has no switch "Remove the stored token"; the line that says a token is stored has "Remove the token", which closes the dialog and removes the token at once ("Removing the token…" while the keyring works, then "The token of someone was removed."); a profile without a token has no such button; Save sets or replaces a token, or renames. `tsoft`: the form has no tick box; `t` on the Profiles page removes the selected profile's token at once (the keys show `t remove token` for a profile with one; without one, `t` does nothing); the form's hint says so. The guide says how.
- **Decisions**: D47.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestTheProfilesButtons` (gui: Remove the token at once, its snack, the dialog closed, no button without a token, then a rename with Save), `TestProfilesGolden` and `TestProfilesKeys` (tui: `t` removes and says so, does nothing without a token, its key shown); the goldens `profile-edit` (light and dark) and `profiles-edit` were looked at.
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 16.1: Soft on macOS
- **Date**: 2026-11-28
- **Branch**: feat/step-16.1-macos
- **Summary**: Soft (`soft`, `tsoft`, `gsoft`) runs on macOS 13 and later (D48); what depends on the system is in `_linux.go` and `_darwin.go` files. The state, data and runtime folders stay the XDG ones. A desktop program gets an app bundle `~/Applications/<Name>.app` (Info.plist, its executable a link to the installed program, an `.icns` made from the module's PNGs, not scaled), never over a bundle that is not Soft's; autostart is a LaunchAgent in `~/Library/LaunchAgents`. Tokens are in the login Keychain through `/usr/bin/security`, never with a prompt in the tests. A terminal program opens in Terminal through `osascript`, every word quoted. The Android SDK defaults to `~/Library/Android/sdk`. `manifest` picks the computer's own platform (`linux` or `macos`) when an app sets none. Both build without cgo; the menus, the goldens and the help say macOS where they differ. The spec (D48, §3, §5, §7.6, §8, §10.2, §12.7), the README, the guide and `docs/SECURITY.md` say how.
- **Decisions**: D48.
- **Checks**: `scripts/checks.sh` passed on macOS (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags). For Linux: `GOOS=linux` vet, cgo-free build and golangci-lint passed; the Linux tests were not run (no Linux computer in this session).
- **Tests**: the macOS files' tests (`desktop_darwin_test.go`: bundles, their refusals, never over somebody else's, the LaunchAgent; `icns_test.go`; `keyring_darwin_test.go` with a fake `security`; `terminal_darwin_test.go` with `TestTerminalScriptQuotesEveryWord`; `storage_darwin_test.go`; `sdk_darwin_test.go`); `cmd/soft`'s life test with the bundle checked by `plutil -lint`; `TestAFailedOperation` starts the details' install itself (its route was racy on macOS); the goldens of `cmd/soft` and `failure-details` were looked at.
- **Proof**: `gsoft` run on this Mac in an isolated home: the Programs page and Discover (the profile rm4n0s and its macOS apps) render; mardp has a `soft.toml` (platforms `macos`) and the topic `soft-app`.
- **Manual checks**: pending, see docs/MANUAL-CHECKS.md (an app bundle, the Keychain, Terminal)
- **Glutter issues**: none

## Step 17.1: Update Glutter to 1.17.17
- **Date**: 2026-11-28
- **Branch**: feat/step-17.1-glutter-1.17.17
- **Summary**: Soft uses Glutter v1.17.17, whose `MatchesGolden` renders the main window's last scene while other windows are open, and whose `MatchesViewGolden` compares one window. The workaround `mainGolden` (the report windows destroyed before the main window's golden) is gone: the main window's goldens are taken with the report window open, and `reportGolden` compares the open report window, by its title, at its own size (960×660). The entry "A golden of one window while others are open" is removed from docs/GLUTTER-ISSUES.md; CLAUDE.md names 1.17.17 as the oldest Glutter.
- **Decisions**: none.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestAReviewFromTheDetails` (the goldens `review-details` and `review-details-dark` unchanged with the report window open; the new `review-window` and `review-window-dark`, looked at), `TestAboutFromTheDetails` (`about-details` unchanged).
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: one fixed (a golden of one window while others are open); none new

## Step 18.1: The tools run inside the module, the manifest's `ios` and the database version 6
- **Date**: 2026-11-28
- **Branch**: feat/step-18.1-ios-manifest-store
- **Summary**: `gotool.RunTool` runs `go run -mod=mod <tool> <args>` in the copy of the module (D55) for `glutter-android`, `gomobile` and the new `glutter-ios` (`ToolGlutterIOS`): `go run tool@version` refuses a module with a `replace` directive, which Glutter v1.17.16 has, so the Android build failed with Glutter's own tool. `manifest`: the platform `ios`; an `[[app]]` for it needs an `id` (`ManifestIOSIDMissing`) that is a bundle identifier (`ManifestIOSIDInvalid`). `store` version 6: the table `ios_apps`, brought from version 5 in one transaction, with `PutIOSApp`, `RemoveIOSApp`, `IOSApps`, `IOSDevices` and `SetIOSChecked` (a Simulator's app has no team and no end, a device's has both). The setting `ios.team` (ten characters of `A-Z 0-9`, or empty), which `soft settings` and `tsoft` show as "Apple team". The spec gained `IOSLaunchUntrusted` (§23.5), from the real iPhone's first launch of an app of a free team.
- **Decisions**: D53, D55.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestRealGoForAndroid` (the fixture Glutter has a `replace`; `go run tool@version` is refused with "replace directives", `RunTool` builds); the `ios` cases of `TestRefusals` and `TestPlatforms`; `TestVersion5IsBroughtTo6`, `TestAnIOSDevicesApps`, `TestIOSFailures`; `TestTheTeamSetting`; the goldens `Golden-settings` (soft) and the settings pages of `tsoft` (`settings*`, `key-*`, `text-*`) were looked at: the new row "Apple team".
- **Proof**: none (the step has no proof item)
- **Manual checks**: none
- **Glutter issues**: none

## Step 18.2: Xcode, the devices and the team
- **Date**: 2026-11-28
- **Branch**: feat/step-18.2-xcode-devices
- **Summary**: The new package `internal/core/ios` is the only one that starts Xcode's programs, `/usr/bin/security` for certificates and profiles, and `/usr/bin/open` for the Simulator app (archtest rule 6). It provides:
  - `Find`;
  - `Devices`: devicectl's JSON, read from its `properties` and falling back to the deprecated fields, giving the states of §23.2; the iPhone and iPad Simulators of the newest iOS runtime, and those kept;
  - `Boot`, `AppInstalled`, `Install`, `Uninstall` and `Launch`. `Launch` detects an app whose developer is not trusted yet (`IOSLaunchUntrusted`) from the error chain of devicectl's answer;
  - `Teams`: the public Apple Development certificates, read with `crypto/x509`, so the keychain never asks for a password;
  - `ReadProfile` and `Profile.Check`;
  - a property-list reader of Soft's own, with limits.

  Every devicectl command writes its answer to a file of the work folder, and the file is removed after it is read. `Exec` runs each program in its own process group. `ios/iostest` is a fake Xcode:
  - devices and Simulators in every state, with their apps and refusals;
  - certificates and profiles made by the test;
  - the developer not trusted yet.

  The spec §7.7 now names `--json-output`, the words of a refusal, the `IOSPlist…` Tags, and the fact that `simctl uninstall` of an app that is not there never ends.
- **Decisions**: none new.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**:
  - `TestDevicesAsXcodeListsThem`: the recordings of this Mac's devicectl and simctl in `testdata`, with the names, UDIDs and paths made up, including Developer Mode off;
  - `TestDeviceStates`, `TestOnlyTheNewestSimulatorsAndThoseKept`, `TestHostileDevices`, `TestDevicesRefuse`, `TestBoot`;
  - `TestAnAppOnADevice` and `TestAnAppOnASimulator` (each command as sent), `TestAppsAsXcodeAnswers` (the recorded refusal of an untrusted launch), `TestTheRefusalsOfADevice`, `TestTheRefusalsOfASimulator`, `TestCancelled`, `TestArgumentsSoftDoesNotGive`;
  - `TestTeams`, `TestReadProfile`, `TestReadProfileRefuses`, `TestReadPlist`, `TestReadPlistRefuses`;
  - `TestExec`, `TestSupported`, `TestSimulatorSupported`.
- **Proof**: none (the step has no proof item). Outside the tests, on the real iPhone 12 (iOS 18.7.3) with a free team, a probe app was built, installed and, once the user had trusted the developer, launched by devicectl. Before the trust, the launch was refused with exactly the error that `IOSLaunchUntrusted` detects.
- **Manual checks**: none
- **Glutter issues**: none


## Step 18.3: The provisioning profile and the build
- **Date**: 2026-11-28
- **Branch**: feat/step-18.3-provision-build
- **Summary**:
  - `ios.StubProject` and `ios.WriteStub` write the stub project into the work folder: one app target of a one-line `main.c`, with the bundle identifier, the team, iOS 15 and automatic signing. Nothing of the module goes into it.
  - `Tool.Provision` builds the stub project with `xcrun xcodebuild … -allowProvisioningUpdates -allowProvisioningDeviceRegistration`. It copies the profile the stub app embeds to `<work>/profile.mobileprovision`, then reads it and checks it against the team, the identifier, the device and the time.
  - When xcodebuild fails, its output gives the cause, and each cause has its own Tag and sentence: no account (`IOSProvisioningNoAccount`), no device (`IOSProvisioningNoDevice`), the free team's limit (`IOSProvisioningLimit`), an identifier of another team (`IOSProvisioningIDTaken`), or xcodebuild's own words (`IOSProvisioningFailed`). xcodebuild's words are its `error:` lines, each given once, without the target they name.
  - In `internal/app`, `chooseIOSTool` picks the tool from `go.mod`. It refuses a module with a replace (`IOSModuleReplaces`), one without Glutter (`IOSToolUnknown`) and one with a Glutter that is too old (`IOSToolTooOld`).
  - `buildIOS` makes a work folder of mode 0700 and copies the module into it. The copy refuses links (`IOSModuleLink`) and anything over 512 MiB (`IOSModuleTooLarge`). For a device, the build gets the profile at the `Signing` stage. Then glutter-ios runs at the `Building` stage, with:
    - the version as major.minor.patch;
    - the largest square PNG icon of at least 167 px, or a warning;
    - `-sim`, or `-team` and `-profile`.

    The work folder is removed whatever happens. `launcherIcon` now takes its minimum size.
  - `gotooltest`'s fake Glutter has a `glutter-ios` that writes a small bundle and records its arguments. `GlutterIOSApp` is a fixture application for iOS. The fake Xcode answers `xcodebuild` with a profile where Xcode embeds it.
  - The spec's §7.7 and §23.3–23.4 name the causes and Tags, xcodebuild's words and the bundle's file name.
- **Decisions**: none new.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**:
  - `TestStubProject`: the stub project's text, kept as a golden file;
  - `TestTheStubBuildsWithXcode`: the real xcodebuild builds the stub for the Simulator, without signing, with HOME in a temporary folder;
  - `TestProvision`: each command as sent;
  - `TestProvisioningFailures`: xcodebuild's outputs, with the names made up, each with its Tag and words;
  - `TestProvisionRefuses`;
  - `TestAnIOSBuildForTheSimulator` and `TestAnIOSBuildForADevice`: the real Go command and the proxy on disk, the fake glutter-ios's arguments, the bundle, the profile and the stages;
  - `TestAnIOSAppWithoutABigIcon`;
  - `TestTheIOSWorkFolderIsRemoved`: the tool fails, writes no app, is cancelled; the provisioning fails; the install fails;
  - `TestTheIOSToolOfAModule` (a Glutter too old, no Glutter, a replace), `TestChooseIOSTool`, `TestIOSBuildPieces`, `TestIOSCopyModule` (too large, a link).
- **Proof**: none (the step has no proof item).
- **Manual checks**: none
- **Glutter issues**: none


## Step 18.4: The operations and the command line
- **Date**: 2026-11-28
- **Branch**: feat/step-18.4-operations-cli
- **Summary**:
  - `internal/app/ios.go` runs the iOS operations over `ios.Tool`:
    - `IOSDevices`;
    - `IOSInstall`, in the order of §23.4: the tool from `go.mod`, an app already on the device that Soft's list does not hold refused before the question, the question (`IOSQuestion`, answered by `Confirm` or `--yes`; no terminal gives `IOSNotConfirmed`), the lock, a shut-down Simulator booted after the question, the build and the install, the list, and the trust warning on the first app of a team on a device;
    - `IOSCheck` (versions and the ends of the profiles: an app whose profile ends within 48 hours is about to expire, one past its end has expired), `IOSUpdate` (updates, missing apps and renewals; a renewal builds the version installed again), `IOSRemove` (an app already gone is only taken off the list), `IOSOpen` (an expired app refused), `IOSTeam` (the setting `ios.team`, else the only team of the certificates).
  - The device is chosen by UDID or name; without `--device`, the one available device, else the booted Simulator, else the only physical device. Two of them, none, an unpaired device, Developer Mode off and a device not connected each have their Tag and sentence.
  - `soft ios devices|install|list|update [--check]|remove|open|team`, with the picker of a module's `[[app]]` entries that list `ios`, a table of the devices, a table of a device's apps with the end of each profile, and `--json` with the names of §11.
  - The states about to expire and expired join the check's states; `checkListed` is shared with Android.
  - The spec's §23.2 and §23.4 name a device name given twice, a device not found, the single-device fallback and `IOSSimulatorAppExists`.
- **Decisions**: none new.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**:
  - `TestAnInstallOnAnIPhone`, `TestAnInstallOnTheSimulator` (a shut-down Simulator booted after the question);
  - `TestAnInstallOnAnIOSDeviceRefusals`: no device, two, an unpaired one, Developer Mode off, an app of somebody else on the device and on the Simulator refused before the build, a no, no terminal, no team;
  - `TestPickingForAnIOSDevice`, `TestFindIOSApps`, `TestFindIOSDevice`, `TestTheIOSTeam`;
  - `TestCheckUpdateRemoveAndOpenOnAnIPhone`: Open refused while the developer is not trusted (`IOSLaunchUntrusted`, from devicectl's recorded answer), a check without the device, an app expiring and one expired, Open of an expired app refused, an update that renews, a missing app installed again, a remove;
  - `TestRemovingAnIOSAppAlreadyGone`, `TestAnIOSUpdateWhoseAppIsGone`, `TestSomebodyElsesIOSAppIsNeverTouched`, `TestIOSWords`;
  - `TestIOSGolden` (27 goldens of `soft ios`), `TestIOSCallsTheApplication`, `TestIOSUsageErrors`.
- **Proof**: [18.4-ios.txt](implemented-proof-images/18.4-ios.txt) (the goldens of `soft ios`)
- **Manual checks**: none
- **Glutter issues**: none


## Step 18.5: The TUI
- **Date**: 2026-11-28
- **Branch**: feat/step-18.5-tui
- **Summary**:
  - The Phones page lists the Android phones, then the iOS devices and Simulators, asked of adb and Xcode at once. `Tab` chooses one; `i`, `c`, `u`, `U`, `d` and `o` act on the chosen device, phone or iOS, through the same keys and question page.
  - The apps of an iOS device have a PROFILE column (`expires in 5 days`, `expired`); a Simulator's have none. An app about to expire is drawn as an outdated one, an expired one as a missing one.
  - Under the devices, the page says what to do with a chosen iOS device that is not ready (`app.IOSDeviceAdviceWords`: Developer Mode off, not trusted, not connected). When adb or Xcode cannot be asked, the other's devices are still shown, with the failure dimmed under them; with no device at all it is a failure. Where iOS is not supported (`IOSNotSupported`, Linux) nothing of iOS is said.
  - The question page of an iOS build is titled "Install on iPhone or iPad" or "Install on the Simulator"; the install field names the device and says that the application's `soft.toml` must list `ios`; the remove question names the device.
  - The fake application (`apptest`) has the iOS operations, with fixed devices (an iPhone, an iPad with Developer Mode off, a booted and a shut-down Simulator) and fixed apps (expired, about to expire, up to date, outdated).
- **Decisions**: none new.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**:
  - `TestThePhonesPageWithIOSDevices`: goldens of an iPhone, Developer Mode off and a Simulator; `TestTheSimulatorHasNoProfiles`;
  - `TestTheKeysOfThePhonesPageOnAnIPhone`: check, remove, open, open of an expired app refused, update, open on the Simulator, a remove refused by Developer Mode off;
  - `TestInstallOnAnIPhone` (the golden of the question), `TestInstallOnTheSimulator` (a no builds nothing), `TestUpdateOnAnIPhoneRenews`, `TestTheRemoveQuestionOfAnIPhone`;
  - `TestOnLinuxThereIsNoIOS`, `TestOneListingFails` (no Android SDK, golden; no Xcode; neither), `TestAnIOSBuildQuestionCancelledByItsContext`, `TestAHostileIOSDeviceIsMadeSafe`;
  - `TestTheFakesIOSDevices` in `apptest`; `TestIOSWords` gained the advice sentences.
- **Proof**: [18.5-phones.txt](implemented-proof-images/18.5-phones.txt) (the goldens of the Phones page with iOS devices)
- **Manual checks**: none
- **Glutter issues**: none


## Step 18.6: The desktop app
- **Date**: 2026-11-29
- **Branch**: feat/step-18.6-gui
- **Summary**:
  - The Phones page asks adb and Xcode at once, and lists the Android phones, then the iOS devices and Simulators, in its menu (`Simulator iPhone 17, iOS 27.2` marks a Simulator); the header counts devices when an iOS device is listed. "Install on phone…", "Check for updates", Update, Open and Remove act on the chosen device, whichever its kind; the install dialog says that the application's `soft.toml` must list `ios`, and the question before a build is a dialog ("Build maps for Alex’s iPhone?", "Renew clock on Alex’s iPhone?") with `app.IOSQuestionWords`.
  - An iOS app's row shows the end of its profile (`expires in 5 days`, `expired`), and Renew for an app about to expire or expired; a Simulator's apps have no profile. A device that is not ready gets the sentence of `app.IOSDeviceAdviceWords`. When adb or Xcode cannot be asked, the other's devices are shown with the failure dimmed under the bar; with no device at all the page says both.
  - Settings has an iOS group: the field of `ios.team` with Save, and the team a build for a device is signed with now (`app.IOSTeamWords`), the teams of the keychain when there are several, or why there is none. Where iOS is not supported, neither page says anything of iOS.
  - Fixes found on the way: the TUI told "iOS not supported" by the wrong tag (`IOSNotSupported`, which is a module without an iOS app); both UIs now use `ios.TagNotOnThisSystem`, which moved to a file built on both systems. `app.CheckWords` counts apps about to expire and expired ones.
- **Decisions**: none new.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**:
  - `TestPhonesWithIOSDevicesGolden`: an iPhone with apps, a Simulator, Developer Mode off, light and dark; `TestTheIOSDevicesSayWhatTheyShow`;
  - `TestChoosingAnIOSDeviceInTheMenu`, `TestTheButtonsOnAnIPhone` (check, open, open of an expired app refused, remove, remove cancelled, renew, update), `TestInstallOnAnIPhoneInTheWindow` (golden of the question), `TestInstallOnTheSimulatorCancelled`, `TestAnIOSBuildQuestionCancelledInTheWindow`;
  - `TestWhereIOSIsNotSupported`, `TestOneListingOfDevicesFails`, `TestAHostileIOSDeviceIsShownSafe`, `TestTheIOSTeamInSettings`;
  - the goldens of no phone and of Settings were updated and looked at (the sentence of Xcode under adb's, the iOS group).
- **Proof**: [18.6-phones.png](implemented-proof-images/18.6-phones.png) (golden of an iPhone's apps)
- **Manual checks**: none
- **Glutter issues**: none

## Step 18.7: The security pass of iOS, the guide, and a real Simulator
- **Date**: 2026-11-29
- **Branch**: feat/step-18.7-security-guide
- **Summary**:
  - Security pass: every value Soft gives `glutter-ios` now comes after `=` (`-o=…`, `-id=…`, `-name=…`, `-version=…`, `-icon=…`, `-team=…`, `-profile=…`), so that an app whose name is `-sim` is never read as a flag (`TestAnIOSAppWhoseNameIsAFlag`). docs/SPEC.md §17 covers the iOS tools and Xcode's programs (arguments, the build and its stub, the device's apps, a new "iOS signing" rule, the network), and §23.4 has the `=` form.
  - Found on the real Simulator: Xcode 27.2 has no Simulator app, so `open -a Simulator` failed. `Launch` now opens the Simulator app by its bundle identifier (`open -b com.apple.iphonesimulator …`), and when it is missing, Xcode 27's DeviceHub (`open -b com.apple.dt.Devices`), never an app by a name another app could have (§23.5 and the Launch table changed; `TestTheRefusalsOfASimulator` "Xcode 27, without the Simulator app, opens DeviceHub"). Whether an app is on a Simulator is asked quietly: simctl's usual "No such file or directory" is no longer printed during an install.
  - Also found: an app that ran since a Simulator booted comes back if the Simulator is shut down within a few seconds of its removal. The guide says so and how to remove it; the proof waits before shutting down.
  - docs/SECURITY.md: the arguments section covers the iOS tools and Xcode's programs, and four new sections (an iOS build runs a tool, never the module; Xcode's text is a device's text; an iOS device's apps are its owner's; iOS signing is Xcode's and a profile is hostile text), each with its tests. docs/GUIDE.md and README.md have the iOS section and the `soft ios` commands.
  - The proof: the fixture module `example.com/hello` (cmd/soft/testdata/proxy/ios, a Glutter app whose `soft.toml` lists `ios`) and `scripts/ios-sim-proof.sh`, which installs, lists, opens, takes the picture, removes and lists again with the real `soft` in `scripts/isolated.sh` on the iPhone 17 Simulator, and puts the Simulator and DeviceHub back as they were. It passed twice in a row.
- **Decisions**: the `=` flags and opening by bundle identifier with DeviceHub as fallback, both written into docs/SPEC.md (§17, §23.4, §23.5).
- **Renumbered**: while these steps were made as M17, another session published M17 "Glutter 1.17.17" as `v0.18.0`. iOS became M18: its commits were put on top of that `main`, the steps 17.1–17.7 became 18.1–18.7 (the entries, the proofs' file names, the plan, the spec's table and D49), and iOS is published as `v0.19.0`.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: `TestAnIOSAppWhoseNameIsAFlag`; `TestAnIOSBuildForADevice` and `TestAnIOSBuildForTheSimulator` with the `=` form; `TestAnAppOnASimulator` (the bundle identifier) and `TestTheRefusalsOfASimulator` (DeviceHub when the Simulator app is missing; neither opens); `TestSecurityNamesRealTests` over the new sections.
- **Proof**: [18.7-simulator.png](implemented-proof-images/18.7-simulator.png) (`xcrun simctl io screenshot` of Hello, installed and opened by `soft` on the iPhone 17 Simulator)
- **Manual checks**: done on 2026-11-29 on an iPhone 12 (iOS 18.7.3) with a free Apple ID, with the fixture `example.com/hello` (Glutter v1.17.16) in a list of its own. `soft ios devices` first called the plugged-in iPhone "disconnected": devicectl reports the tunnel of a device on its cable as closed until a command needs it. Fixed on `fix/ios-wired-device-ready` (a device devicectl names a way to reach is `available`; `TestDeviceStates`, `TestDevicesAsXcodeListsThem`). Then `ios team`, `ios install` (the question named glutter-ios, the team and the device), `ios list`, `ios open` (refused until the developer was trusted on the device, then opened), `ios install @v1.0.1` ("updated … -> …"), `ios update --check` and `ios remove` did what they say, and the Home Screen showed the app's name. Removing the last app of a developer makes iOS forget the trust, so the next install asks for it again. The app itself aborted at launch on the iPhone (the Simulator tolerates it): Glutter's Metal swap chain calls `setAutoresizingMask:`, which a `CAMetalLayer` has only on macOS (docs/GLUTTER-ISSUES.md). With that call skipped in a scratch copy of Glutter, the iPhone showed Hello.
- **Glutter issues**: a `CAMetalLayer` has no `setAutoresizingMask:` on iOS (found by the manual check)

## Step 19.1: Update Glutter to 1.17.18
- **Date**: 2026-11-29
- **Branch**: feat/step-19.1-glutter-1.17.18
- **Summary**: Soft uses Glutter v1.17.18, whose Metal layer no longer gets the macOS-only autoresizing mask on iOS, so a Glutter app built with it opens on a real iPhone or iPad. The iOS fixture `example.com/hello` now requires 1.17.18, so the manual check on a device opens it. The entry "An app on a real iPhone or iPad" is removed from docs/GLUTTER-ISSUES.md; the guide says an app opens on a device once its module requires Glutter v1.17.18 or newer; CLAUDE.md names 1.17.18 as the oldest Glutter.
- **Decisions**: none.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags).
- **Tests**: no test changed; the Simulator proof (`scripts/ios-sim-proof.sh`) built the fixture with Glutter v1.17.18 from the Go proxy, installed, opened and removed it on the iPhone 17 Simulator.
- **Proof**: [19.1-simulator.png](implemented-proof-images/19.1-simulator.png) (`xcrun simctl io screenshot` of Hello on Glutter 1.17.18, installed and opened by `soft` on the iPhone 17 Simulator: its bar "Hello" and its sentence)
- **Manual checks**: on 2026-11-29, Hello built by `soft ios install` on the commit of Glutter v1.17.18 (the same checksum, `h1:2jxzid…`, as the published version) opened on the owner's iPhone 12 (iOS 18.7.3) and filled the screen when the phone turned.
- **Glutter issues**: one fixed (an app on a real iPhone or iPad); none new

## Step 20.1: `requires` in an `[[app]]`
- **Date**: 2026-12-02
- **Branch**: feat/step-20.1-requires
- **Summary**: An `[[app]]` of `soft.toml` may list, in `requires`, the other programs of its module that it needs (D56). An install of the application installs those that the list does not hold first, at the version that was built and with the query and `--no-desktop` of the application, and installs nothing of the application when one of them fails. An update does the same for what a new version requires. A program that a program of the list requires is not removed unless that one is removed too. The list keeps what each program requires (the column `requires`, database version 7). The picker of the three programs says what an application requires, the result lines say why a program was installed (`installed duo v1.0.0, which gduo requires`), and the details, `soft info` and `soft list --json` say what a program requires.
- **Decisions**: the user's four (D56): install the required programs too, the same module only, refuse the removal, the key `requires`. Made here and written into the spec: a required program that the list already holds is left as it is, whatever its version, since an update keeps it up to date like any program (§12.1 step 7); `requires` is read whatever the application's platforms, and not used on a phone or an iOS device (§8.1); with `--no-desktop` a module that cannot be downloaded or read is a warning and the program keeps what it required, so that `--no-desktop` still installs like `go install` (§12.1 step 6); at most 8 programs are required by one application and at most 32 installs wait for one another (§8.3, §12.1); an item with `...` is refused, since `./...` passes the rule of `cmd` and would name every program (§8.3; `cmd` itself is not changed); an argument that names a program which an earlier argument installed as required is not built again (§12.1). The steps of §12.1 are now nine: the required programs are step 7.
- **Checks**: `scripts/checks.sh` passed (gofmt, vet, golangci-lint 0 issues, race tests as a debug build, cgo-free build and tests as a release build, error tags). The step has no display tests.
- **Tests**: `manifest`: `requires` read (one program, the module's own, each once in the manifest's order, with an application for a phone) and refused by its routes (not a list, another module, above the module, a flag's name, a pattern, empty, absolute, the application itself, too many). `store`: version 6 brought to 7 with its programs kept, the round trip of the column, a required package on two lines refused. `app`: the application picked alone installs the required program first, with the stages in that order and the list holding what it requires; a package argument and its query; one that is installed left as it is and not built; one that is picked too built once; a pattern; a chain; two that require each other; `--no-desktop`; a module without a manifest; the refusals by their routes with nothing of the application installed (no program of the module, a name another package holds, the second of two, too deep, a manifest that cannot be read); `--no-desktop` with a manifest or a module that cannot be read; an update that installs what the new version requires and one that forgets it; the removal refused before anything is removed, and allowed with or after the program that requires; the words. The goldens of `soft` (the picker, the results, `info`, `list --json`, `update`), of `tsoft` (the picker, the details) and of `gsoft` (the picker and the details, light and dark), each looked at. With the real Go command: `TestScenarioRequiredProgramWithTheRealGoCommand` builds a module of two programs by picking the application only, runs both, has the removal of the required one refused and removes both; nothing was skipped. One route of an existing test changed with the code: a module that cannot be downloaded now fails in `App.readModule`, which downloads it for the menu entries and for `requires`.
- **Proof**: [20.1-requires.txt](implemented-proof-images/20.1-requires.txt) (the real `soft`, isolated, with the fixture module `example.com/duo`: `soft install --app gduo` installs `duo` first and says why; `soft list` and `soft info gduo` show both and what gduo requires; both programs run; `soft remove duo` is refused with status 1 and changes nothing; `soft remove gduo duo` removes both)
- **Manual checks**: none
- **Glutter issues**: none
