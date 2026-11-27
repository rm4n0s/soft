# Security

Soft reads files and text that anybody on the internet wrote: a module's `soft.toml`, its
`.desktop` file and its icons, the versions a module proxy gives, and what the Go command prints.
`docs/SPEC.md` §17 sets the rules for that input; CLAUDE.md "Hostile input" repeats them for the
code. This file names, for each rule, the tests that prove that Soft **refuses** what breaks it,
not only that it accepts what keeps it. `internal/archtest` `TestSecurityNamesRealTests` checks
that every test linked here exists, and that every rule has one.

To report a weakness, open an issue on GitHub without the details and ask for a way to send them
privately.

## A module never chooses what is run

The menu entry starts the installed program, by its full path, with no arguments. Nothing of a
manifest or of a `.desktop` file reaches `Exec`, `TryExec`, `Path` or an action: a `.desktop` file
of the `packaging/` layout gives only its name, comment, keywords, categories, WM class and
`Terminal`, and every other key is left out with a warning.

- [`TestFallback`](../internal/core/manifest/fallback_test.go): a `.desktop` file with `Exec`, `TryExec`, `Path`, `Icon`, `Actions` and an action group gives none of them.
- [`TestInstallAPatternAndTheFallback`](../internal/app/install_test.go): a module's `Exec=evil` is left out with a warning, and the entry starts the installed program.
- [`TestRefusals`](../internal/core/desktop/desktop_test.go): an entry whose `Exec` is relative, holds `..` or a second line is not written.
- [`TestExecValue`](../internal/core/desktop/desktop_test.go): a path with spaces, quotes, `$`, `` ` ``, `\`, `%` or `;` is quoted so that it stays one path.
- [`TestScenarioInstallWithTheRealGoCommand`](../internal/app/scenario_test.go) and [`TestLifeOfADesktopApplication`](../cmd/soft/life_test.go): the entry written for a real install has `Exec=<programs folder>/<program>`.

## A module never chooses where a file goes

Every file Soft writes has a name made from the checked `id` or the program's name, in a folder
Soft chose. Every file Soft reads from a module is inside the module's folder: paths with `..`,
absolute paths and links are refused.

- [`TestReadRefuses`](../internal/core/manifest/manifest_test.go): a `cmd` that is absolute, holds `..` or a backslash; an icon path that is absolute or holds `..`; a `*` in a folder; an `id` with a slash, a leading dot or ending in `.desktop`; a program name that is no id; a module folder that is not absolute.
- [`TestValidID`](../internal/core/manifest/manifest_test.go): what an id may be.
- [`TestIconsThatLeaveTheModule`](../internal/core/manifest/manifest_test.go): a link to a file outside the module, a file in a linked folder, a pattern in a linked folder, links left out of a pattern.
- [`TestFallbackRefuses`](../internal/core/manifest/fallback_test.go): a program name that is no id, an icon that is a link.
- [`TestLoadRefuses`](../internal/core/icons/icons_test.go): an icon that is a link or a folder.
- [`TestRefusals`](../internal/core/desktop/desktop_test.go): an id with a slash, a hidden id, a program name with a slash, an icon planned outside the icon folders, a file to remove outside the menu and icon folders.
- [`TestAutostartRefuses`](../internal/core/desktop/autostart_test.go): an autostart entry for a path that is not clean, absolute and on one line.

## Soft never writes over what it did not write

A menu entry or an icon that exists and that Soft's list does not hold for the program is left as
it is, and the install stops; so is an autostart entry that Soft did not write.

- [`TestNeverOverSomebodyElsesFile`](../internal/core/desktop/desktop_test.go): somebody else's menu entry, somebody else's icon, a link where an icon goes, and an entry that became somebody else's is not removed.
- [`TestAutostartNeverOverSomebodyElsesEntry`](../internal/core/desktop/autostart_test.go): somebody else's autostart entry is neither replaced nor removed.
- [`TestInstallRefuses`](../internal/app/install_test.go): a program name taken by another package.

## Everything is bounded

The manifest, the `.desktop` file, each icon, the number of icons, each text of a manifest, the
depth of TOML arrays, the output kept of the Go command, the answer read from it, and the log.

- [`TestReadRefuses`](../internal/core/manifest/manifest_test.go): a manifest too large, too many icons, a name, comment, WM class or id too long, too many keywords or categories.
- [`TestParseRefuses`](../internal/core/toml/toml_test.go): arrays nested too deep.
- [`TestFallbackRefuses`](../internal/core/manifest/fallback_test.go): a `.desktop` file too large.
- [`TestLoadRefuses`](../internal/core/icons/icons_test.go): an icon file too large, a PNG too wide, an SVG that declares entities.
- [`TestInstallWithAFakeGo`](../internal/core/gotool/gotool_test.go): long lines of the Go command are cut, and only the tail of its output is kept.
- [`TestOutputIsBounded`](../internal/tui/operation_test.go) and [`TestOutputIsBounded`](../internal/gui/operations_test.go): the output an operation keeps on the screen.
- [`TestRotation`](../internal/core/logging/logging_test.go): the log file starts over when it is full.

## Text is checked before it is written

A text that goes into a menu entry holds no control character that could start a new line there;
a value with one is refused, not cleaned.

- [`TestReadRefuses`](../internal/core/manifest/manifest_test.go): a name with a newline, a comment with a tab, a keyword or category with `;`.
- [`TestFallbackRefuses`](../internal/core/manifest/fallback_test.go): a `.desktop` file with a control character or invalid UTF-8, a name with an escaped newline, a keyword with an escaped `;`.
- [`TestRefusals`](../internal/core/desktop/desktop_test.go): a name on two lines reaches no entry.
- [`TestHasUnsafe`](../internal/core/sanitize/sanitize_test.go): what counts as unsafe.

## Text is made safe before it is shown or logged

`sanitize.Display` replaces every control character, format character, line separator and invalid
UTF-8 byte with U+FFFD, and cuts to a length: the Go command's output, everything of a manifest,
and the arguments the user typed when they come back in an error. The log file gets every record
made safe the same way. `soft list --json` escapes such characters as `\uXXXX` instead, so that
the data a script reads stays exact.

- [`TestDisplayIsAlwaysSafe`](../internal/core/sanitize/sanitize_test.go) and [`TestDisplay`](../internal/core/sanitize/sanitize_test.go): the result has no unsafe character, whatever the input.
- [`TestWarningsAreSafe`](../internal/core/manifest/manifest_test.go): the warnings about a manifest.
- [`TestInstallWithAFakeGo`](../internal/core/gotool/gotool_test.go): hostile lines of the Go command are made safe.
- [`TestMessage`](../internal/app/messages_test.go): a hostile name in an error's sentence.
- [`TestCommandsGolden`](../cmd/soft/main_test.go): hostile names in the command line's list and its JSON.
- [`TestSafeJSON`](../cmd/soft/safejson_test.go): the JSON escapes every unsafe character and reads back as the same data.
- [`TestListGolden`](../internal/tui/tui_test.go): hostile names in the TUI's list.
- [`TestHostileTextIsShownSafe`](../internal/gui/security_test.go): every text of a hostile program in the desktop app's list and details.
- [`TestTheLogHoldsNothingUnsafe`](../internal/core/logging/logging_test.go): hostile text in a log message, an attribute and an error's metadata.

## Arguments to the Go command never start with `-`

A package argument, a version and a module path are checked before the Go command gets them, so
that none becomes a flag (`-toolexec=…`).

- [`TestParseRefuses`](../internal/core/pkgarg/pkgarg_test.go): `-toolexec=evil`, a version `-x`, local paths, spaces, control characters.
- [`TestInstallWithAFakeGo`](../internal/core/gotool/gotool_test.go), [`TestResolveWithAFakeGo`](../internal/core/gotool/gotool_test.go) and [`TestDownloadWithAFakeGo`](../internal/core/gotool/gotool_test.go): an argument Soft never gives is refused before the Go command starts, and a version that the Go command answers with is checked.

## Soft never starts an installed program

Building a module runs no code of it, but starting the program does: that is the user's decision,
as with `go install`. Soft itself starts no program but the Go command.

- [`TestNothingElseIsStarted`](../internal/archtest/security_test.go): no source file starts a program with `os.StartProcess`, `syscall.Exec` and the like.
- [`TestCheckBoundariesReportsEachRule`](../internal/archtest/archtest_test.go) and [`TestModuleKeepsTheBoundaries`](../internal/archtest/archtest_test.go): only `internal/core/gotool` imports `os/exec`.
- [`TestTheCheckersFindWhatTheyRefuse`](../internal/archtest/security_test.go): the checks above find what they look for.

## Soft adds no network access of its own

Everything that downloads goes through the Go command, with the user's proxy and checksum
settings. The only socket of Soft is the Unix socket that keeps one gsoft at a time, in a folder
of mode 0700.

- [`TestNoNetworkOfItsOwn`](../internal/archtest/security_test.go): no source file imports `net/http` or the like, only `internal/core/instance` imports `net`, and it names no network but `unix`.
- [`TestTheFirstClaimsAndTheSecondAsksIt`](../internal/core/instance/instance_test.go): the folder and the socket are only the user's.

## What Soft does not check

- What the program does once the user starts it, and what the Go command does with the module
  (a `toolchain` line, cgo flags): as with `go install`, those are the module's and the Go
  command's, under the user's own Go settings.
- What an SVG icon refers to: it is copied as it is (without entities), and the icon theme's
  renderer decides what it loads.
