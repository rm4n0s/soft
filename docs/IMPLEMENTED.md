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
