# CLAUDE.md

Guidance for Claude Code when working in this repository (Go, hosted on GitHub).

## Project
Soft downloads, installs and updates applications written in Go. It does what `go install` does, and one thing more: an application with a window is also put into the desktop's menu, with its name and its correct logo (the user, 2026-11-27: "a software downloader and updater for golang application. like \"go install\" but it will also setup desktop applications to desktop menu with their correct logo"). It builds programs with the user's Go command, reads what a module says about its desktop applications from the module's `soft.toml` (or, without one, from its `packaging/` folder), and keeps a list of what it installed, its settings and the reports of the language model in a SQLite database. When the user asks, it sends an installed application's source to Claude for a review of its code or to find out about it and its developer; the API key lives in the desktop's keyring. The user gives a repository and picks among its applications and programs; Soft opens an installed program when the user asks (in a terminal when it needs one). A Discover page lists the GitHub repositories tagged `soft-app` (Soft's own first) and searches GitHub for more. An application whose `soft.toml` lists `android` among its platforms can also be built into an APK by its own Android tool (`glutter-android` or `gomobile`), signed with the user's key (kept in the keyring) and installed, updated and removed on a phone connected over USB, through `adb`. Three programs do the same things over the same files: `soft` (command line), `tsoft` (terminal UI, on Bubble Tea and Lip Gloss) and `gsoft` (desktop application, on [Glutter](https://github.com/rm4n0s/glutter), a cgo-free GUI toolkit for Go with Flutter's framework API). Soft runs on Linux and macOS (D48); what depends on the system is in `_linux.go` and `_darwin.go` files.

**`docs/SPEC.md` is the source of truth.** Read the sections that cover a task before starting it. If the code and the spec disagree, or a task needs a decision the spec doesn't make, ask instead of guessing. When a decision changes, update the spec on the same branch.

## Commands
- Build: `go build ./...`. Soft is cgo-free; `CGO_ENABLED=0 go build ./...` must always work
- Test all: `go test -race -tags debug_mode ./...` (the race detector needs cgo, so this one needs a C compiler). `-tags debug_mode` makes a debug build of Glutter; a build without tags is a release build. **The tests run in both modes**: the race run as a debug build, the cgo-free run as a release build. A test of a debug-only behavior skips in a release build (`if !foundation.DebugMode { t.Skip(...) }`)
- Test the cgo-free path, as a release build: `CGO_ENABLED=0 go test ./...`
- Test one package: `go test ./internal/<package> -run TestName -v`
- Tests that need a real display/GPU: `scripts/headless-wayland.sh -- go test -race -tags 'soft_display debug_mode' ./...`
- Update golden files: `go test ./... -run Golden -update-goldens`, then review every changed file (PNG for the desktop UI, text for the TUI and for the files written for the desktop)
- All the checks of "Definition of done" in one command: `scripts/checks.sh`
- Heavy commands (full test runs, lint, display tests): through `scripts/heavy.sh` (`--alone` for display tests), see "Memory (OOM)"; `scripts/checks.sh` does it itself
- Vet: `go vet ./...`
- Lint: `golangci-lint run`
- Format: `gofmt -w cmd internal`
- Run the command line: `go run ./cmd/soft <args>`; the TUI: `go run ./cmd/tsoft`; the desktop app: `go run -tags debug_mode ./cmd/gsoft`. They use your real folders and your real desktop menu
- Run any of them isolated from your folders, your menu and the network: `scripts/isolated.sh -- go run ./cmd/soft <args>`
- Make a proof: `docs/IMPLEMENTATION.md` "Proof methods"
- After changing dependencies: `go mod tidy`

## Definition of done
Before reporting a task as finished, run `gofmt` (on `cmd` and `internal`), `go vet ./...`, `golangci-lint run` and `go test -race -tags debug_mode ./...` (a debug build), and fix anything they report. Say so explicitly if any step was skipped or failed. Also:
- `CGO_ENABLED=0 go build ./...` and `CGO_ENABLED=0 go test ./...` pass (proves Soft stays cgo-free, and runs every test as a release build)
- `scripts/error-tags.sh --untested` prints nothing (every error Tag has a test that asserts its route; `docs/ERROR-TAGS-UNTESTED.md` is the only exception list)
- Every new exported identifier has a doc comment
- Every changed golden file has been looked at, not just regenerated

`scripts/checks.sh` runs all of them in this order and stops at the first that fails.

## Layout
- `cmd/soft/` is the command line's `main` package; `cmd/tsoft/` is the TUI's; `cmd/gsoft/` is the desktop application's
- `internal/core/...` is everything that is not UI: folders and files, the Go command, the Android SDK and `adb`, the manifest, icons, the menu entry, the list of installed programs, the Claude client, the keyring. It never imports Glutter, Bubble Tea, Lip Gloss, `internal/app`, `internal/gui` or `internal/tui`, so it is tested without a UI
- `internal/app/` is the application behind the three programs: it runs the operations (install, check, update, remove) and gives the programs snapshots, progress and the sentences they show. It imports the core and no UI library
- `internal/gui/...` is the desktop UI on Glutter; `internal/tui/...` is the terminal UI on Bubble Tea. Both import `internal/app`, never each other, and nothing imports them but their `cmd`
- `internal/archtest/` checks the package boundaries and forbidden imports, and holds the error-tag tool (SPEC §4.2)
- The exact package list is defined in `docs/SPEC.md`
- `docs/SPEC.md` is the specification; `docs/IMPLEMENTATION.md` is the step-by-step plan; `docs/IMPLEMENTED.md` logs finished steps; `docs/implemented-proof-images/` holds each step's proofs
- `scripts/` holds helper scripts
- Tests live next to the code (`foo_test.go`); golden files live in `testdata/goldens/` of their package

## Go conventions
- Never ignore a returned error; handle it or return it
- Pass `context.Context` as the first parameter of anything that does I/O (files, processes, network). Name it `ctx`. Name a Glutter `BuildContext` `bc`
- Tests are table-driven
- No global mutable state and no singletons. Package-level read-only values are fine and are never reassigned
- Prefer the standard library. Allowed dependencies: `github.com/rm4n0s/errors` (v0.3.1 or newer: `Async`, `Join`, `All`), `github.com/rm4n0s/glutter` (v1.17.18 or newer, only under `internal/gui` and `cmd/gsoft`), `charm.land/bubbletea/v2` and `charm.land/lipgloss/v2` (only under `internal/tui` and `cmd/tsoft`), `modernc.org/sqlite` (the pure-Go SQLite driver, through `database/sql`; only under `internal/core/store`), `github.com/anthropics/anthropic-sdk-go/v2` (only under `internal/core/claude`), `github.com/godbus/dbus/v5` (only under `internal/core/keyring`), `golang.org/x/sys`, and what these bring in. A step that first imports one of them adds it with `go get <module>@<version>`. Ask before adding any other
- **No cgo**: never write `import "C"`. If a C library is ever needed, ask first
- Only `internal/core/gotool` starts the Go command (and the Android tools, through `go run`) only `internal/core/android` starts `adb`, `zipalign` and `apksigner`, only `internal/core/ios` starts Xcode's programs, and only `internal/core/launch` starts an installed program or a terminal; no other package imports `os/exec`
- Only `internal/core/store` knows that the list of installed programs and the settings are a SQLite database; no other package imports `database/sql` or the driver. SQL is written with placeholders (`?`), never by joining strings with values
- Only Glutter's UI thread touches widgets and render objects, and only Bubble Tea's `Update` touches the TUI's model. Other goroutines (an operation that runs, its progress) hand work over through `SetState` or the binding's `Post` (desktop) and through a `tea.Msg` (TUI)
- Long-running work (a download, a build) never blocks a UI thread, and takes a `ctx` so it can be cancelled

## Glutter
- Follow Glutter's API conventions: `NewX(required..., opts ...XOpts) *X` constructors, options structs, `foundation.Opt[T]` for nullable options. Soft's own widgets follow the same conventions
- When Glutter is missing something or has a bug, work around it in Soft without stopping, and mark the workaround with a `// Glutter:` comment that says what it works around and what Glutter should provide instead
- Keep a list of these workarounds in `docs/GLUTTER-ISSUES.md` (what is missing or broken, where the workaround is, and what the fix in Glutter would be), and mention new entries in the report at the end of the task, so they can be fixed in Glutter later. Create the file with the first entry; remove an entry when the fix is in the Glutter version Soft uses, and delete the file when no entry is left
- Read Glutter's source in the Go module cache when its behavior is unclear (`go list -m -f '{{.Dir}}' github.com/rm4n0s/glutter`); its `docs/GUIDE.md` and `docs/SPEC.md` describe its use and design

## Error handling
Use `github.com/rm4n0s/errors` for all errors. Never use `fmt.Errorf`, and never import the standard library `errors` package: this package re-exports `errors.Is`, `errors.As`, `errors.Unwrap` and `errors.Join`, so a single import covers everything. Read `AI_GUIDE.md` of github.com/rm4n0s/errors (in the Go module cache: `go list -m -f '{{.Dir}}' github.com/rm4n0s/errors`) before writing error code.

**Creating errors**
- New failure with a fixed message: `errors.New("Tag", "message", "key", value, ...)` (all metadata in this one call, never `New(...).SetMetadata(...)`)
  - Tag: short PascalCase name of the failure, e.g. `ManifestReadFailed`
  - Trailing arguments are key/value metadata pairs, e.g. `"path", path`
- New failure with a formatted message: `errors.NewErrf("Tag", "format %s", arg)`
- Wrapping an error that is NOT already an `*errors.Error` (stdlib or any other library's errors that are not from this package): `errors.NewErr("Tag", err)`. Add metadata with one `.SetMetadata("key", value, "key2", value2)` call (a later call merges into the metadata, it does not replace it, but use one call unless the data only becomes available later)
- Every `New`, `NewErr` and `NewErrf` call captures the stack at that point
- Construct the error in the function that detects the failure, never in a helper that only builds it (`errNoModule()`, `fail(tag, msg)`): the route is the stack at the constructor, so a helper puts its own name in every route. The tag is a string literal at the call
- Every failure site has its own Tag: two places never create an error with the same Tag
- Sentinels are struct literals, `&errors.Error{Tag: "X"}`, never a package-level `errors.New`: its stack is `init`, so every route through it is wrong
- Never put a secret (a token, a password inside a URL) in a message or in metadata

**Propagating errors**
- If the error already came from this package, return it untouched: `return err`. Re-wrapping it would replace the Tag and the stack and break route tests
- Functions return the plain `error` interface, never `*errors.Error` (avoids the non-nil-interface-holding-nil-pointer bug)
- `errors.FromError(err)` is a plain type assertion. It fails if something else wrapped the error, so don't wrap these errors with anything

**Goroutines**
- A goroutine has its own stack, so an error created on it has a route without the function that started it. Work whose error comes back to another goroutine (returned, logged or shown there: a result channel, a callback through `Post`, a `tea.Cmd` and its message, a WaitGroup) is handed over through `errors.Async`, called on the side that hands the work off and run on the goroutine: `run := errors.Async(func() error { return work(ctx) }); go func() { done(run()) }()`. The route then reads as if the work had been called where `Async` was called, and no `go` statement or runtime frame appears in it. Calling `Async` inside the goroutine is wrong: the parent is lost. With a worker pool or a queue, call it where the job is submitted. Only an error the function returns gets the route; one it sends on a channel does not
- Work that a Glutter `State` starts and whose error is logged or shown uses `State.GoErr(fn func(ctx context.Context) error, done func(err error))` (Glutter v1.17.15), which calls `errors.Async` on the UI thread itself: never wrap it in `errors.Async` by hand, and its route has the two `StateOf[...].GoErr` frames after the method that called it. An error of the work that cannot reach `done` (`done` is nil, or the state was disposed first) goes to the app's error reporter once, as a new error with the Tag `GoErrUndelivered` (`OriginalErr` is the work's error, with its own Tag and route; it is no panic), unless the work ended with the cancellation of the state's context (`errors.Is(err, context.Canceled)` or the context's cause): a `fn` that gives up when its `ctx` ends returns `errors.NewErr(tag, ctx.Err())`, never the cancellation turned into a text or a tag
- A goroutine whose errors never leave it (a loop that only logs) needs nothing
- `errors.AsyncRecover` is `Async` that turns a panic of the work into an `*Error` with the Tag `errors.TagPanic`. It changes a crash into an error: use it only where the spec asks for that, never just because it exists
- Several goroutines that can each fail (updating many applications at once): collect what they return (one slot each) and combine it with `errors.Join`; the caller reads the errors back with `errors.All(err)`, which returns every `*errors.Error` in the tree, because `FromError` does not look inside a joined error. Where the spec says to keep only the first failure, keep only the first
- An `*errors.Error` is not safe for concurrent use: never call `SetMetadata`, `RemoveMetadata` or `SetMessage` on an error that another goroutine can still reach, or on a sentinel

**Inspecting errors**
- `appErr, ok := errors.FromError(err)`, then use `appErr.Tag`, `appErr.Metadata`, `appErr.Message`
- Use `errors.Is` / `errors.As` / `errors.Unwrap` for the underlying cause stored in `OriginalErr`
- A joined error (`errors.Join`) is read with `errors.All(err)`, which returns every `*errors.Error` inside it (and inside anything wrapped with `%w`), outermost first
- Never branch on `err.Error()` or `Message`; branch on the Tag or with `errors.Is`

**Testing errors**
- Every new failure case gets its own unique Tag and a test that asserts the route, not just that an error occurred:
  ```go
  appErr, ok := errors.FromError(err)
  if !ok {
      t.Fatalf("expected *errors.Error, got %T", err)
  }
  if !appErr.HasRoute("Installer.Install->ReadManifest.ManifestParseFailed") {
      t.Errorf("unexpected failure path: %s", appErr.Route())
  }
  ```
- A route lists the call chain from outermost to innermost (`Type.Method` or `Func`, joined by `->`) and ends with the Tag. `HasRoute` matches by substring. Frames of the Go runtime (`goexit`, `main`, `gopanic`) never appear in a route (`StackFrames(true)` and `StackTrace()` still show them)
- Work handed to a goroutine through `errors.Async` gets a test that runs it on another goroutine and asserts the whole route across the boundary, from the function that called `Async` down to the Tag
- Log errors with `slog`, passing the error as an attribute (`l.Error("failed", "err", err)`): `*errors.Error` is a `slog.LogValuer`, so the log gets the Tag, Route, Metadata and stack frames, and the logged object can be replayed in a test via `errors.ErrorJson` and `errors.FromJson`. Do not call `ToJson` or `json.Marshal` on an error yourself

## Hostile input
Soft reads files and text that anybody on the internet wrote (a module's `soft.toml`, its `.desktop` file, its icons, what the Go command prints). These rules come before convenience (SPEC §17):
- A module never chooses what is run: the menu entry's `Exec` is the full path of the program Soft installed, and nothing of a module reaches `Exec`, `TryExec`, `Path` or an action
- A module never chooses what else is built: what an application requires (`requires` in `soft.toml`) is a package of the same module, written like `cmd`, never another module, a pattern or a word that starts with `-`
- A module never chooses where a file goes: names of written files come from a checked `id`, and files read from a module are inside the module's folder (no `..`, no absolute path, no link)
- Everything read is bounded in size and count, and every text is checked before it is written into a menu entry (no control character) and passed through `sanitize.Display` before it is shown or logged
- An argument given to the Go command, an Android tool or `adb` never starts with `-`
- Soft never installs over, nor uninstalls, an app on a phone that its list does not hold for that phone
- The Android signing key is in the keyring, and in files only for the length of a build (mode `0600`, in a `0700` folder, removed whatever happened); never in the database, the log, an error or the screen
- The model's answer is hostile text too: checked against its schema, bounded, made safe; nothing in it is run, opened or written outside the reports table
- The API key is in the keyring only: never in the database, the log, an error, a setting, a file or the screen
- Soft never writes over a menu entry or an icon that it did not write itself, and starts a program it installed only when the user asks (Open): by its full path, with no arguments, never during an install, a check or an update; in a terminal, the path and name are arguments of the shell, never part of its text
- What GitHub returns (names, descriptions, a repository's `soft.toml` and `go.mod`) is hostile text: bounded, checked, made safe; a URL is shown, never opened. The GitHub token is in the keyring only and goes to `api.github.com` only
- A change to any of these gets a test of the refusal, not only of the success

## Git and GitHub
- Never commit or push directly to `main`; work on a branch named `feat/...` or `fix/...`
- **Exception:** if `docs/IMPLEMENTATION.md` exists, follow its Rules section for the steps it lists. Each step is done on its own branch, one at a time. A finished step (all Definition-of-done checks passing, its entry added to `docs/IMPLEMENTED.md` on that branch) is fast-forward merged into the local `main`, without a PR, and tagged `step-<id>` locally. **GitHub gets milestones, not steps:** `main` and the tags are pushed once, when the last step of a milestone (a `## M<n>` section of `docs/IMPLEMENTATION.md`) is merged (rule 14). Never commit work for a step directly on `main`. Everything not covered by that file (other changes, fixes outside the listed steps) still follows the rule above
- **A finished milestone is merged, tagged and published without asking**: when the last step of a milestone is on the local `main`, tag that commit with the milestone's version and push `main` and the tags to GitHub, then go on with the next milestone. Do not ask for confirmation or for the version number
- **The version of a milestone** is `v0.<n+1>.0` for milestone `M<n>` (M0 is `v0.1.0`, M1 is `v0.2.0`, …), tagged with `git tag -a v0.<n+1>.0 -m "M<n>: <title>"`. A publish of `main` between two milestones (a fix outside the steps that the user asked to publish) takes the next patch number of the last version (`v0.2.1` after `v0.2.0`). `v1.0.0` and anything else outside this scheme is the user's decision: ask
- The last step of milestone `M<n>` sets the development version (`devVersion`, in the file the spec names) to `0.<n+2>.0-dev`, the version the next milestone develops, in its own commit
- Commit messages: imperative mood, e.g. "Add retry to client"
- PRs: short description, link the issue (`Closes #123`), keep them small
- No `.github/` directory and no GitHub Actions workflows: never add them. The Definition-of-done checks are run locally

## Working through the steps
- **Never stop until every step in `docs/IMPLEMENTATION.md` is implemented** (through the last one in the file; as the plan grows, the last step moves). A finished step is never the end of a turn: the turn's last action is a tool call that works on the next step, not a summary. Do not write "starting the next step now" and then end the turn; start it. Report a finished step (and a published milestone) in one or two lines in the middle of the work, and keep working
- **One agent only**: the session works on the steps itself, one at a time; it does not hand work to subagents
- Don't stop to ask for confirmation, and don't end a turn with a question such as "Should I start the next step?", until every step in `docs/IMPLEMENTATION.md` is finished (through the last one). After a step is merged (or a milestone published), report it briefly and start the next step in the same turn
- The only reasons to stop are the ones `docs/IMPLEMENTATION.md` names: its rule 9 (an ambiguous step, a wrong spec, a missing tool, a new dependency, `sudo`, a check that keeps failing), a push of a milestone that keeps failing (rule 14; the push itself needs no question), and a step that says **ask the user**. Then stop, ask, and continue with the same step after the answer
- **Manual checks** don't stop the work: add them to `docs/MANUAL-CHECKS.md` (create it if needed) with the step id and the exact command for the user, write "pending, see docs/MANUAL-CHECKS.md" in the step's `IMPLEMENTED.md` entry, and go on. When the user answers, record the answer in that entry and remove the item from the list (delete the file when it is empty)
- A request such as "publish to main" that is already satisfied gets a one-line answer, then work continues with the next step

## Don't
- Don't edit generated files (`*_gen.go`); regenerate them with `go generate ./...`
- Don't commit secrets or `.env` files
- Don't let a Glutter, Bubble Tea or Lip Gloss type appear in `internal/core` or `internal/app`
- Don't leave processes running: every Soft instance, `go` command, compositor, terminal multiplexer or other program started for a test, a proof or a check is stopped when it is no longer needed (run it under `timeout -k`, in its own process group), and `pgrep -a` shows nothing left before a task is reported done
- Never look for, list, open or read files outside this project folder (no home-directory keys, configs, logs or other projects). If something outside it is needed, ask the user to provide it. Exceptions: dependency source in the Go module cache, and temporary folders your own tests and scripts create
- Never let a test, proof or check use the user's real Soft configuration or state, the user's real folder of installed programs (`GOBIN`, `~/go/bin`), or the user's real desktop menu, icons and autostart folder (`~/.local/share/applications`, `~/.local/share/icons`, `~/.config/autostart` and the like), the user's tray or the user's notifications: Go tests put every one of these folders under `t.TempDir()`, and scripts run the program through `scripts/isolated.sh`. An application that a test installed never shows up in the user's menu
- Never let a test, proof or check reach GitHub, start an installed program or open a terminal: GitHub is a fake server on `127.0.0.1` (port 0), and starting programs goes through `launch/launchtest`
- Never let a test, proof or check reach a phone, an emulator or the user's Android SDK: `adb`, `zipalign` and `apksigner` are fakes (`android/androidtest`), and the Android tools are fake modules in the module proxy on disk. Installing on a real phone is a manual check
- Never let a test, proof or check reach the Claude API or use a real API key: Claude is a fake server on `127.0.0.1` (port 0), and the keyring is a fake Secret Service on a private bus the test starts, never the user's session bus or keyring
- Never let a test, proof or check download from the network: the modules a test installs come from a module proxy on disk under `testdata` or `t.TempDir()` (`GOPROXY=file://…`, `GOSUMDB=off`, `GOFLAGS=-modcacherw`, `GOTOOLCHAIN=local`), with its own `GOPATH` and `GOMODCACHE` under `t.TempDir()`; only the build cache (`GOCACHE`) is the machine's own. A test that listens does so on `127.0.0.1` or `::1` only, on port 0, and reads the port back

## Memory (OOM)
A run that uses too much memory is killed by the OS (exit 137) and takes the session with it. Be careful:
- Run the race tests with `GOMEMLIMIT=3GiB go test -race -p 2 -tags debug_mode ./...`. At most two heavy test or build commands run at the same time on this machine, counting those of every agent and of the other projects; display tests go alone. `scripts/heavy.sh -- <command>` enforces it: it waits for one of two machine-wide slots, and `scripts/heavy.sh --alone -- <command>` takes both. Run every full test run (`./...`), `golangci-lint run` and display run through it
- Never run Go fuzzing (`-fuzz`) without `-parallel=1`, a short `-fuzztime` (30s at most) and a memory limit (`GOMEMLIMIT=2GiB`, `ulimit -v`); each fuzz worker grows its own memory. Prefer the seed corpus and seeded random tests
- Run the tests of one package (`go test ./internal/<package>`) while working; run `./...` only for the final checks
- Tests, proofs and scripts that start other programs (the `go` command, an installed application) run them under a timeout, and a test that builds big inputs keeps them bounded. A test that builds a module with the real `go` command builds a tiny one
- If a command is killed (137), find out why before running it again: it may be a real memory bug (unbounded growth) that needs a fix and a regression test

## Testing notes
- The core and `internal/app` are tested with plain Go tests, with every folder under `t.TempDir()` (`storagetest.Isolate`); no UI needed. `internal/app` is tested over fakes of the Go command and of the desktop, so most tests build nothing
- Tests that need the real `go` command go through `internal/core/gotool/gotooltest`, which makes a module proxy on disk from fixture modules and gives the environment for it; they call `gotooltest.Require(t)`, which skips them only when `go` is missing, and never use the network
- Desktop widget tests use `gluttertest` (`PumpWidget`, `Pump`, `Tap`, finders) with a fake clock and the fake platform; no display needed. Golden tests use `gluttertest`'s `MatchesGolden`, which renders through Glutter's software renderer, so they are deterministic and need no GPU. UI tests use the test fonts through `internal/gui/testutil`, never system fonts
- TUI tests drive the Bubble Tea model directly (`Update` with key and window-size messages, then compare `View`) with a fixed color profile; golden files are text. No terminal needed
- Tests that open real windows carry the `soft_display` build tag and are skipped by the default test run; proofs and display tests run in a headless compositor with a software renderer (`scripts/headless-wayland.sh`, `WLR_RENDERER=pixman`), never on the user's desktop
- Files that Soft writes for the desktop (the menu entry, the icons) are compared with golden files, and checked with `desktop-file-validate` when it is installed
- Every error Tag has a route test
