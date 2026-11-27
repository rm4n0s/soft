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
