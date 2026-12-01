# Security

Soft reads files and text that anybody on the internet wrote: a module's `soft.toml`, its
`.desktop` file and its icons, the versions a module proxy gives, what the Go command prints,
what GitHub answers to a search (and a repository's `soft.toml` and `go.mod` it gives), what a
language model answers after it read a module's code, what `adb` says of a phone and its apps, and
what Xcode's programs say of an iPhone, an iPad or a Simulator and its apps, and the provisioning
profiles Xcode makes.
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
- [`TestRefusals`](../internal/core/desktop/desktop_linux_test.go): an entry whose `Exec` is relative, holds `..` or a second line is not written.
- [`TestExecValue`](../internal/core/desktop/desktop_linux_test.go): a path with spaces, quotes, `$`, `` ` ``, `\`, `%` or `;` is quoted so that it stays one path.
- On macOS, [`TestTerminalScript`](../internal/core/desktop/desktop_darwin_test.go): the app bundle's executable is a link to the installed program, and a terminal program's script names its path quoted for the shell, with nothing of the module in it.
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
- [`TestRefusals`](../internal/core/desktop/desktop_linux_test.go): an id with a slash, a hidden id, a program name with a slash, an icon planned outside the icon folders, a file to remove outside the menu and icon folders.
- On macOS, [`TestBundleRefusals`](../internal/core/desktop/desktop_darwin_test.go): an id or program name with a slash, a relative `Exec`, a name on two lines, an icon planned outside the icon folders, a file to remove outside `~/Applications` and the icon folders.
- [`TestAutostartRefuses`](../internal/core/desktop/autostart_test.go): an autostart entry for a path that is not clean, absolute and on one line.

## Soft never writes over what it did not write

A menu entry or an icon that exists and that Soft's list does not hold for the program is left as
it is, and the install stops; so is an autostart entry that Soft did not write.

- [`TestNeverOverSomebodyElsesFile`](../internal/core/desktop/desktop_linux_test.go): somebody else's menu entry, somebody else's icon, a link where an icon goes, and an entry that became somebody else's is not removed.
- On macOS, [`TestBundleNeverOverSomebodyElses`](../internal/core/desktop/desktop_darwin_test.go): an app already in `~/Applications` under that name and somebody else's icon are not written over, and a bundle that became somebody else's (its `Info.plist` lost Soft's `SoftProgram` marker) is not removed.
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
- [`TestRefusals`](../internal/core/desktop/desktop_linux_test.go): a name on two lines reaches no entry.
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
- [`TestHostilePhones`](../internal/core/android/android_test.go) and [`TestRefusalWords`](../internal/core/android/parse_test.go): a phone's model and Android version, and the words of a phone's refusal, are bounded and made safe.
- [`TestAHostilePhoneIsMadeSafe`](../internal/tui/phones_test.go) and [`TestAHostilePhoneIsShownSafe`](../internal/gui/phones_test.go): the TUI and the desktop app draw a hostile phone and app without their escape sequences, bidi overrides or bells.

## Arguments to the Go command, the Android and iOS tools, adb and Xcode's programs never start with `-`

A package argument, a version and a module path are checked before the Go command gets them, so
that none becomes a flag (`-toolexec=…`). The Android tools get Soft's own flags with their values
after `=` (`-label=<name>`), so that a value of a module is never read as a flag, and nothing
else but `./<cmd>`. `adb`, `zipalign` and `apksigner` get serials and application IDs that Soft
checked (letters, digits and a few signs, never a `-` first; an ID is only a name, since
`adb shell` hands its arguments to the phone's shell) and absolute paths of files Soft made.

- [`TestParseRefuses`](../internal/core/pkgarg/pkgarg_test.go): `-toolexec=evil`, a version `-x`, local paths, spaces, control characters.
- [`TestInstallWithAFakeGo`](../internal/core/gotool/gotool_test.go), [`TestResolveWithAFakeGo`](../internal/core/gotool/gotool_test.go) and [`TestDownloadWithAFakeGo`](../internal/core/gotool/gotool_test.go): an argument Soft never gives is refused before the Go command starts, and a version that the Go command answers with is checked.
- [`TestRealGoForAndroid`](../internal/core/gotool/realgo_test.go): an Android tool's arguments that are not Soft's flags with their values after `=`, and a version that starts with `-`, are refused before anything runs.
- [`TestApps`](../internal/core/android/android_test.go) and [`TestFailures`](../internal/core/android/android_test.go): no argument of `adb`, `zipalign` or `apksigner` that comes from a module or a user starts with `-`; a serial, an ID or a file Soft does not give is refused before the program starts.
- [`TestLaunch`](../internal/core/android/android_test.go): an ID with `;`, `$(…)`, a backquote, `|`, `&&` or a new line never reaches `adb shell`.
- [`TestHostilePhones`](../internal/core/android/android_test.go): a serial that adb answers with and that Soft would not give back (`-s`, a space, a control character) is left out.

`glutter-ios` gets its values after `=` too (`-name=<name>`), so that an application's name that
starts with `-` is the value of `-name` and never a flag of its own. Xcode's programs
(`xcode-select`, `xcrun devicectl`, `simctl` and `xcodebuild`, `security`, `open`) are started by
their full paths under `/usr/bin`, only by `internal/core/ios`, and get UDIDs, bundle identifiers
and teams that Soft checked (letters, digits, `-` and `.`, never a `-` first) and full paths of
files Soft made in the build's work folder. `open` opens the app that shows the Simulators by its
bundle identifier, never by a name that another app could have.

- [`TestAnIOSAppWhoseNameIsAFlag`](../internal/app/iosbuild_test.go): an application named `-sim` is built for the device, with `-name=-sim`, and its bundle is called `-sim`.
- [`TestAnIOSBuildForADevice`](../internal/app/iosbuild_test.go) and [`TestAnIOSBuildForTheSimulator`](../internal/app/iosbuild_test.go): the exact command of `glutter-ios`, and the exact runs of `xcodebuild` and `security`.
- [`TestArgumentsSoftDoesNotGive`](../internal/core/ios/ios_test.go): a UDID `-rf`, an identifier `-h`, one with `;`, `$(…)` or a space, a relative app and an `.ipa` are refused before any of Xcode's programs starts.
- [`TestProvisionRefuses`](../internal/core/ios/provision_test.go) and [`TestReadProfileRefuses`](../internal/core/ios/signing_test.go): a relative work folder, a UDID that is not one and a profile by a relative path are refused before `xcodebuild` or `security` starts.
- [`TestHostileDevices`](../internal/core/ios/ios_test.go): a device whose UDID devicectl gives as `-rf` is left out, so that it is never given back.
- [`TestAnAppOnASimulator`](../internal/core/ios/ios_test.go) and [`TestTheRefusalsOfASimulator`](../internal/core/ios/ios_test.go): the exact runs of `simctl` and `open` on a Simulator, the Simulator app and DeviceHub by their bundle identifiers.
- [`TestTheTeamSetting`](../internal/core/settings/settings_test.go): `ios.team` is ten letters or digits, or nothing.

## Soft starts an installed program only when the user asks

Building a module runs no code of it, but starting the program does: that is the user's decision,
as with `go install`. Soft starts an installed program only on the user's Open (`soft open`, `o`
in the TUI, the Open buttons of the desktop app), by its full path, with no arguments and nothing
of the module, detached in a session of its own, in the home folder, without Soft's `SOFT_`
variables; never during an install, a check, an update or a removal. A program runs in a terminal
when its `[[app]]` says `terminal = true` or it has no `[[app]]`: the terminal is the user's setting
`terminal.command` (its first word found in `PATH`, never one that starts with `-`), else
`xdg-terminal-exec`, else a known terminal, and it runs `/bin/sh -c` with a fixed line in which the
program's path and name are the shell's arguments `$1` and `$2`, never part of its text.

- [`TestNothingElseIsStarted`](../internal/archtest/security_test.go): no source file starts a program with `os.StartProcess`, `syscall.Exec` and the like.
- [`TestCheckBoundariesReportsEachRule`](../internal/archtest/archtest_test.go) and [`TestModuleKeepsTheBoundaries`](../internal/archtest/archtest_test.go): only `internal/core/gotool`, `internal/core/android`, `internal/core/ios`, `internal/core/launch` and the keychain's file of `internal/core/keyring` import `os/exec`.
- [`TestStart`](../internal/core/launch/launch_test.go) and [`TestStartInTerminal`](../internal/core/launch/launch_test.go): a program is started by its absolute path alone, in a session of its own, without Soft's `SOFT_` variables; a relative path and a terminal setting that starts with `-` are refused.
- [`TestFindInPath`](../internal/core/launch/launch_test.go): a terminal of the setting is looked up in the folders of `PATH` only; a name with a slash, such as `../x`, is not.
- [`TestTheScriptKeepsItsArgumentsArguments`](../internal/core/launch/launch_test.go): a program's path and a name with quotes, `$(...)` and `;` are run as nothing.
- [`TestOpenAProgramRefusals`](../internal/app/open_test.go): a name that is not installed and a program whose file is gone are not started.
- [`TestNoOperationStartsAProgram`](../internal/app/open_test.go): an install that picks from a module, an install, a check, an update and a removal start nothing.
- [`TestTheTextSetting`](../internal/core/settings/settings_test.go): `terminal.command` is one line of at most 200 characters, without a control or format character.
- [`TestOpen`](../internal/tui/pick_test.go) and [`TestOpenFromARowGolden`](../internal/gui/pick_test.go): the TUI and the desktop app open a program on the user's key or button, and say whether it went to a terminal.
- [`TestCheckUpdateRemoveAndOpenOnAPhone`](../internal/app/android_test.go), [`TestTheKeysOfThePhonesPage`](../internal/tui/phones_test.go) and [`TestTheButtonsOfThePhonesPage`](../internal/gui/phones_test.go): an app on a phone is started only by Open (`soft android open`, `o`, the Open button), as its icon starts it; an install, a check, an update and a removal start nothing on the phone.
- [`TestCheckUpdateRemoveAndOpenOnAnIPhone`](../internal/app/ios_test.go), [`TestTheKeysOfThePhonesPageOnAnIPhone`](../internal/tui/ios_test.go) and [`TestTheButtonsOnAnIPhone`](../internal/gui/ios_test.go): the same on an iPhone and a Simulator (`soft ios open`, `o`, the Open button); an app whose profile ended is not started, and its sentence says to update it.
- [`TestTheCheckersFindWhatTheyRefuse`](../internal/archtest/security_test.go): the checks above find what they look for.

## An Android build runs a tool, never the module

An app for a phone is built by `glutter-android` or `gomobile`, chosen from the module's `go.mod`
(read with `go mod edit -json`, which runs nothing) and run with `go run <tool>@<version>`: code of
Glutter's or Go's own repository, at the version the module requires, downloaded through the Go
command with the user's proxy and checksum settings. No other program is ever given to `go run`.
A `go.mod` with a `replace` is refused, so the tool's code cannot be swapped for the module's.
Before anything is built, Soft says the application, its version, the tool, the module the tool
comes from and its version, the phone and the permissions the app asks for, and asks; a no, or
nothing to ask with, builds nothing. The cgo check reads the build's `#cgo` directives with
`go list` and runs nothing. Only `internal/core/gotool` runs the Go command and only
`internal/core/android` runs `adb`, `zipalign` and `apksigner`.

- [`TestChooseTool`](../internal/app/androidbuild_test.go) and [`TestPrepareRefuses`](../internal/app/androidbuild_test.go): a `replace`, neither tool, a Glutter too old, a C library Android lacks, `pkg-config`, a hostile `AndroidManifest.xml` are refused before any tool runs.
- [`TestRealGoForAndroid`](../internal/core/gotool/realgo_test.go): `go run` takes the paths of the two tools and nothing else.
- [`TestABuildOfAGlutterApp`](../internal/app/androidbuild_test.go) and [`TestABuildOfAGomobileApp`](../internal/app/androidbuild_test.go): the tool's exact command, in a copy of the module, with Soft's key.
- [`TestAnInstallOnAPhone`](../internal/app/android_test.go): the question says the tool, its module and version, the phone and the permissions.
- [`TestAnInstallOnAPhoneRefusals`](../internal/app/android_test.go): a no and nothing to ask build nothing, make no key and put nothing on the phone.
- [`TestANoBuildsNothing`](../internal/tui/phones_test.go) and [`TestCancelBuildsNothing`](../internal/gui/phones_test.go): a no in the TUI and Cancel in the desktop app build nothing.
- [`TestModuleKeepsTheBoundaries`](../internal/archtest/archtest_test.go): only `internal/core/gotool`, `internal/core/android` and `internal/core/launch` import `os/exec`.

## An iOS build runs a tool, never the module

An app for an iPhone, an iPad or a Simulator is built by `glutter-ios` alone, chosen from the
module's `go.mod` as on Android: a direct requirement of Glutter, v1.17.16 or newer; a `go.mod`
with a `replace` is refused, and a module of `golang.org/x/mobile` or of nothing Soft knows gets
no iOS build. The tool runs with `go run -mod=mod` in a copy of the module (links refused,
512 MiB at most) in a work folder of mode `0700`, removed whatever happened. Before anything is
built, Soft says the application, its version, the tool, the module it comes from and its version,
the team that signs it and the device, and asks; a no, or nothing to ask with, builds nothing.

The provisioning profile comes from a project that Soft writes itself: `Stub.xcodeproj` and a
`main.c` of one line, with the bundle identifier and the team and nothing of the module, so that
`xcodebuild`, which Xcode lets run a project's build scripts, runs none of the module's.

- [`TestChooseIOSTool`](../internal/app/iosbuild_test.go) and [`TestTheIOSToolOfAModule`](../internal/app/iosbuild_test.go): a Glutter too old, an indirect requirement, `golang.org/x/mobile` and a `replace` are refused before any tool runs.
- [`TestIOSCopyModule`](../internal/app/iosbuild_test.go): a module too large and one with a link are not copied.
- [`TestStubProject`](../internal/core/ios/provision_test.go): the stub is two files, with the identifier and the team Soft checked; [`TestAnIOSBuildForADevice`](../internal/app/iosbuild_test.go): the stub of a build holds nothing else; [`TestTheStubBuildsWithXcode`](../internal/core/ios/provision_darwin_test.go): this Mac's own Xcode builds it.
- [`TestTheIOSWorkFolderIsRemoved`](../internal/app/iosbuild_test.go): after the tool's failure, a tool that writes no app, a cancellation, a provisioning that fails, a refused install and no team, no work folder and no profile is left.
- [`TestAnInstallOnAnIOSDeviceRefusals`](../internal/app/ios_test.go): a no and nothing to ask build nothing and put nothing on the device.
- [`TestInstallOnTheSimulator`](../internal/tui/ios_test.go), [`TestAnIOSBuildQuestionCancelledByItsContext`](../internal/tui/ios_test.go) and [`TestInstallOnTheSimulatorCancelled`](../internal/gui/ios_test.go): a no in the TUI, a question that nobody answers and Cancel in the desktop app build nothing.

## Text that Xcode's programs print is a device's text

What `devicectl` and `simctl` answer (a device's name and model, a refusal) and what `xcodebuild`
prints is bounded, made safe and cut before it is shown, logged or kept: an answer is read only
up to its limit, a list of devices is cut, and a device's name is the owner's, kept in the
database and never sent anywhere.

- [`TestHostileDevices`](../internal/core/ios/ios_test.go): a name with escape sequences, a bell or a direction mark, and 500 characters long, is made safe and cut; more devices than Soft lists are cut.
- [`TestDevicesRefuse`](../internal/core/ios/ios_test.go): an answer too large, missing or not JSON is refused, and a refusal's words with an escape sequence are made safe.
- [`TestProvisioningFailures`](../internal/core/ios/provision_test.go): xcodebuild's words are its `error:` lines, each once, made safe and cut.
- [`TestAHostileIOSDeviceIsMadeSafe`](../internal/tui/ios_test.go) and [`TestAHostileIOSDeviceIsShownSafe`](../internal/gui/ios_test.go): the TUI and the desktop app draw such a device without its control characters.

## An iOS device's apps are its owner's

Soft installs on an iOS device or Simulator only an app whose bundle identifier is not there, or
that Soft's list holds for that device; it removes, updates, renews and opens only the apps of its
list. The question is asked before anything is built, on a Simulator once it is booted.

- [`TestAnInstallOnAnIOSDeviceRefusals`](../internal/app/ios_test.go): an app of somebody else with the same identifier, on a device and on a Simulator, is refused before anything is built.
- [`TestSomebodyElsesIOSAppIsNeverTouched`](../internal/app/ios_test.go): an app on the device that the list does not hold is neither removed, updated, checked nor opened, by its name or by its identifier, and stays on the device.
- [`TestRemovingAnIOSAppAlreadyGone`](../internal/app/ios_test.go): an app gone from the device is only taken off the list.

## iOS signing is Xcode's, and a profile is hostile text

Soft never sees the Apple ID or its password: Xcode keeps the account, and `xcodebuild` uses it
to register the device and the identifier and to make the profile. The team comes from the
setting `ios.team` or from the public certificates of the keychains
(`security find-certificate -p`, which asks no keychain for a password); the certificate's key
stays in the keychain and only `codesign`, run by `glutter-ios`, uses it. A provisioning profile
is decoded with `security cms -D` and read as a property list of at most 256 KiB, without
entities, of bounded depth and count, then checked: of the team, of the identifier, holding the
device, not ended. A Simulator's build is signed ad hoc and needs no team.

- [`TestTeams`](../internal/core/ios/signing_test.go): the only run is `security find-certificate -a -c Apple Development -p`; a certificate that ended, not yet begun, not for development or of a team that is not one gives no team.
- [`TestTheIOSTeam`](../internal/app/ios_test.go): the setting gives the team even when the keychain cannot be read; no team and several teams are refused before anything is built.
- [`TestReadPlistRefuses`](../internal/core/ios/plist_test.go): a property list too large, too deep, with too many values, with an entity of its own, an unknown element or text after it is refused.
- [`TestReadProfileRefuses`](../internal/core/ios/signing_test.go): a profile that is a link, a folder or too large, one that does not decode, without a team or an end, or of another team's identifier is refused.
- [`TestProvisionRefuses`](../internal/core/ios/provision_test.go): a profile that ended, and a build that embeds none, are refused.
- [`TestTheIOSTeamInSettings`](../internal/gui/ios_test.go): the desktop app takes ten characters for the team and shows where it came from.

## A phone's apps are the phone owner's

Soft installs on a phone only an app whose ID the phone does not have, or that Soft's list holds
for that phone; it removes, updates and starts only the apps of its list. An app is found by its
name or ID in the list, never on the phone. Android itself refuses an update signed with another
key, and Soft says so.

- [`TestAnInstallOnAPhoneRefusals`](../internal/app/android_test.go): an app of somebody else with the same ID is refused before anything is built.
- [`TestSomebodyElsesAppIsNeverTouched`](../internal/app/android_test.go): an app on the phone that the list does not hold is neither removed, updated, checked nor started, by its name or by its ID, and stays on the phone.
- [`TestRemovingAnAppAlreadyGone`](../internal/app/android_test.go): an app gone from the phone is only taken off the list.
- [`TestTheRefusalsOfAPhone`](../internal/core/android/android_test.go): an update signed with another key is refused by the phone, and the sentence says why.
- [`TestAFailureOnAPhoneHasItsRoute`](../internal/tui/phones_test.go) and [`TestAFailureOnAPhoneIsADialog`](../internal/gui/phones_test.go): a phone that has not allowed the computer has nothing removed.

## The Android signing key is in the keyring, and in files only for the length of a build

One key signs every app Soft installs on a phone. It is made with the standard library, kept in
the Secret Service as PEM (checked, at most 32 KiB), and written to files only during a build:
two files of mode `0600` in a folder of mode `0700` inside the build's work folder, removed as soon
as the APK is signed and, whatever happened, when the build ends. It is never in the database,
the log, an error or the screen; the UIs never get it, only whether it is stored. An export writes
it to the file the user chose, with mode `0600`, never over a file that exists; an import replaces
a stored key only when the user said so after the question that says what that costs.

- [`TestABuildOfAGlutterApp`](../internal/app/androidbuild_test.go): the key's files are gone when the APK is installed.
- [`TestNoKeyFileIsLeft`](../internal/app/androidbuild_test.go): after a failure, a cancellation and the phone's refusal, no file of the key and no work folder is left.
- [`TestParseSigningKeyRefuses`](../internal/core/android/signing_test.go): every refusal of a key file, and none holds the key.
- [`TestTheSigningKeyBesideTheKey`](../internal/core/keyring/keyring_linux_test.go) and [`TestValidPEM`](../internal/core/keyring/keyring_test.go): the key is an item of its own, and what is not a PEM of at most 32 KiB is refused before the keyring is asked.
- [`TestTheSigningKey`](../internal/app/android_test.go): an export of mode `0600`, never over a file; an import that replaces only with `replace`; a file that is no key refused; the key in no log.
- [`TestImportingTheSigningKey`](../internal/gui/phones_test.go): the desktop app replaces a stored key only after the question.
- [`TestTheSigningKeyIsNeverInTheWindow`](../internal/gui/phones_test.go): the desktop app has no way to get the key and shows none.

## A module never chooses what else is built

An application may say that it requires other programs (`requires` in its `[[app]]`), and Soft
installs them with it. Each is written like `cmd`: `.` or `./` and a path of plain names, without
`...`. So it names one package of the same module, at the version that is being installed: never
another module, a path above the module, a pattern that would name every program, or a word that
the Go command would read as a flag. An install therefore builds only code of the module that the
user named. At most 8 programs are required by one application, and at most 32 installs wait for
one another, so two programs that require each other, or a long chain, end. A required program is
installed like any other: nothing of it is started. Soft does not remove a program that an
installed one requires, unless that one goes too.

- [`TestReadRefuses`](../internal/core/manifest/manifest_test.go): a required program of another module, above the module, with a flag's name, absolute, empty, a pattern, the application itself and too many, each by its route.
- [`TestRequires`](../internal/core/manifest/manifest_test.go): what is read is import paths of the module itself, each once.
- [`TestInstallRequiredProgramsRefuses`](../internal/app/requires_test.go): a required package that is no program of the module, a name that another package holds, and more programs that require one another than an install follows install nothing of the application.
- [`TestInstallRequiredPrograms`](../internal/app/requires_test.go): two programs that require each other are each built once.
- [`TestRemoveRefusesAProgramThatAnotherRequires`](../internal/app/requires_test.go): the removal is refused before anything is removed.
- [`TestRequiresWords`](../internal/app/requires_test.go): the names of required programs are made safe before they are shown.

## Picking from a module runs nothing of it

A repository given to `install` is downloaded by the Go command and listed: the `[[app]]` entries
of its `soft.toml`, read with every check of an install, and its other `main` packages, from
`go list -mod=readonly -e -json=ImportPath,Name ./...` in the module's folder with `GOWORK=off`.
That lists packages: it builds, runs and writes nothing, and a `go.work` beside the module is not
read. At most 100 programs are listed, every text of them is made safe before it is shown, an
import path that starts with `-` is left out, and only packages among those listed can be
installed, at the module's version.

- [`TestPackagesWithAFakeGo`](../internal/core/gotool/gotool_test.go): the command's arguments, its folder and `GOWORK=off`; an import path that starts with `-` is left out; each failure by its route.
- [`TestRealGo`](../internal/core/gotool/realgo_test.go): the real Go command lists the packages of a fixture module from the proxy on disk.
- [`TestPickingRefusals`](../internal/app/pick_test.go): nothing can ask, nothing picked, and a package the module does not have install nothing.
- [`TestTheChoicesAreBounded`](../internal/app/pick_test.go): a module of more than 100 programs lists 100.
- [`TestTheChoicesIcons`](../internal/app/pick_test.go): an icon is checked as an install checks it, and a broken one is not drawn.
- [`TestPickWordsAreSafe`](../internal/app/pick_test.go), [`TestAHostilePickerIsMadeSafe`](../internal/tui/pick_test.go) and [`TestAHostilePickerIsMadeSafe`](../internal/gui/pick_test.go): escape, bidi and bell characters of a module reach neither the command line, the TUI nor the desktop app.

## Soft adds no network access of its own but GitHub's search and the Claude API, and those only when asked

Modules download through the Go command, with the user's proxy and checksum settings. The only
socket of Soft is the Unix socket that keeps one gsoft at a time, in a folder of mode 0700.
GitHub's search and raw files are reached over HTTP from `internal/core/github` only, with no
redirect followed and the token sent to the API alone. The other exception is the Claude API: reached through its official SDK, from
`internal/core/claude` only, for a review or about that the user asked for, after Soft said what
goes where and the user said yes. No model chosen, no key, or a no sends nothing; an
`ANTHROPIC_*` variable of the environment changes neither where the request goes nor its key.

- [`TestNoNetworkOfItsOwn`](../internal/archtest/security_test.go) and [`TestTheCheckersFindWhatTheyRefuse`](../internal/archtest/security_test.go): no source file imports `net/http` or the like but `internal/core/github`, only `internal/core/instance` imports `net`, and it names no network but `unix`.
- [`TestSearch`](../internal/core/github/github_test.go), [`TestTheProfilesSearch`](../internal/core/github/github_test.go), [`TestRaw`](../internal/core/github/github_test.go) and [`TestContents`](../internal/core/github/github_test.go): the token goes in the API's `Authorization` header and nowhere else, not to the raw files, and none goes without one.
- [`TestTheFirstClaimsAndTheSecondAsksIt`](../internal/core/instance/instance_test.go): the folder and the socket are only the user's.
- [`TestModuleKeepsTheBoundaries`](../internal/archtest/archtest_test.go): the Anthropic SDK is imported only under `internal/core/claude`.
- [`TestReviewRefusals`](../internal/app/review_test.go): without a model, without a key, and after a no, no request reaches the fake API.
- [`TestReviewWithoutATerminal`](../cmd/soft/key_test.go): `soft review` without a terminal and without `--yes` sends nothing.
- [`TestANoSendsNothing`](../internal/tui/llm_test.go) and [`TestCancelSendsNothing`](../internal/gui/llm_test.go): a no in the TUI and Cancel in the desktop app keep nothing and send nothing.
- [`TestTheEnvironmentChangesNothing`](../internal/core/claude/claude_test.go): `ANTHROPIC_BASE_URL`, `ANTHROPIC_API_KEY` and custom headers of the environment reach neither the request nor its headers.

## What GitHub returns is hostile text

Anybody can name a repository, describe it, give it the topic `soft-app` and write its
`soft.toml` and `go.mod`. Each answer of GitHub is bounded (4 MiB for a search, 64 KiB for a
file, 30 results a page, 100 for the profiles' list and its 10 pages at most, the files of 20
results read, 200 of the profiles'), and a result whose owner, name or default
branch is not a plain name is left out. A description, license and topic is bounded, checked and
made safe; a `soft.toml` goes through the same checks as an installed module's, and a `go.mod`
gives its module path only when it is a path the Go command takes. A repository's address is
built from its checked owner and name, and is shown, never opened. Searching, and reading what a
result holds, starts nothing; installing a result is an install of its module path, through the
Go command and the picker, as `soft install` of that path is.

- [`TestHostileResults`](../internal/core/github/github_test.go), [`TestTooManyResults`](../internal/core/github/github_test.go) and [`TestThePerPageOfASearch`](../internal/core/github/github_test.go): owners, names and branches that are not names are left out; descriptions, licenses and topics are bounded and made safe; a page holds the results it asked for at most (30, or 100), and no page past GitHub's 1000 results is asked for.
- [`TestTheProfilesListHasEveryPage`](../internal/app/profiles_test.go) and [`TestInspectOfTheProfilesList`](../internal/app/profiles_test.go): the profiles' list stops at the page GitHub's count ends or at its 1000 results, and the files of 200 results at most are read.
- [`TestSearchFailures`](../internal/core/github/github_test.go) and [`TestRawFailures`](../internal/core/github/github_test.go): an answer that is not JSON, too large or cut short is refused, as is a file of a name or branch with `..`, a `-` or a folder.
- [`TestInspect`](../internal/app/discover_test.go), [`TestInspectLooksAtTwentyFourAtATime`](../internal/app/discover_test.go) and [`TestModulePath`](../internal/app/discover_test.go): a `soft.toml` that breaks a rule is refused by its route, a `go.mod` whose module is `-toolexec=evil` or no path cannot be installed, and only the first results are read.
- [`TestAHostileRepositoryIsMadeSafe`](../internal/app/discover_test.go): escape, bidi and bell characters of a description, a `soft.toml` and a `go.mod` reach no text of a result, and searching starts no program.
- [`TestCommandsGolden`](../cmd/soft/main_test.go): `soft search` prints a hostile description with U+FFFD in its table, and with JSON escapes (`\u001b`, `\u202e`) in its JSON, so the terminal gets no escape sequence.
- [`TestAHostileResultIsMadeSafe`](../internal/tui/discover_test.go) and [`TestAHostileResultIsMadeSafe`](../internal/gui/discover_test.go): the TUI and the desktop app draw a hostile result without its escape sequences, bidi overrides or bells.
- [`TestAResultWithoutAModule`](../internal/tui/discover_test.go) and [`TestAResultWithoutAModuleCannotBeInstalled`](../internal/gui/discover_test.go): a result without a readable `go.mod` installs and reviews nothing.

## The words sent to GitHub

GitHub's search gets the words the user typed, at most 256 characters on one line, with the topic
`soft-app` or the language Go added, and the logins of the profiles the user added, and nothing
else of the user: no program they installed, no setting, no file. A login is checked before it
goes into a query (1 to 39 letters, digits and `-`), so it cannot add a qualifier of its own. A
search is sent when the user asks for it (`soft search`; Enter or Tab in the TUI; Enter, Refresh
or the chip "All Go repositories" in the desktop app), never as they type, and the Discover page
reads the profiles' list once while a program runs, and again when the profiles change.

- [`TestFeaturedAndSearch`](../internal/app/discover_test.go): the query is the words and the qualifier; words too long or with a control character are refused before anything is sent.
- [`TestSearchFailures`](../internal/core/github/github_test.go): an empty query, one too long or one on two lines is refused, by its route.
- [`TestDiscoverReadsTheProfilesListOnce`](../internal/gui/discover_test.go) and [`TestDiscoverGolden`](../internal/tui/discover_test.go): the profiles' list is asked for once, and again only on Refresh.
- [`TestValidLogin`](../internal/core/github/github_test.go), [`TestProfilesThatAreRefused`](../internal/app/profiles_test.go) and [`TestTheProfilesSearches`](../internal/app/profiles_test.go): a login with a space, a qualifier, a `-` at an end or too long is refused before it is kept; the queries hold the logins and the topic only, and no profile asks GitHub nothing.

## The GitHub token is in the keyring only and goes to api.github.com only

The token is optional: without it GitHub allows fewer searches. It is read from the Secret
Service when a search is made and sent in the `Authorization` header of a request to the API,
`https://api.github.com`; the raw files get no token, and no redirect is followed, so nothing that
carries it goes to another address. It is never in the database, the log, an error, a setting, a
file or the screen; the UIs hide what is typed and empty their field before it is stored. A
keyring that cannot be read searches without a token.

- [`TestTheAddresses`](../internal/core/github/github_test.go): without an address given, the client asks `api.github.com` and `raw.githubusercontent.com`.
- [`TestSearch`](../internal/core/github/github_test.go), [`TestTheProfilesSearch`](../internal/core/github/github_test.go), [`TestRaw`](../internal/core/github/github_test.go) and [`TestContents`](../internal/core/github/github_test.go): the token is in the API's `Authorization` header, not in a raw file's request, and none is sent without one.
- [`TestRedirectsAreNotFollowed`](../internal/core/github/github_test.go): a redirect of the API or of a raw file to another server is refused, and that server gets nothing.
- [`TestSearchFailures`](../internal/core/github/github_test.go): the token is in no error of the search.
- [`TestTheTokenIsChecked`](../internal/core/keyring/keyring_linux_test.go) and [`TestTheTokenBesideTheKey`](../internal/core/keyring/keyring_linux_test.go): a token with a space, a control character or too long is refused before the keyring is asked and is in no error; the token is an item apart from the Claude key.
- [`TestGitHubToken`](../internal/app/discover_test.go) and [`TestAKeyringThatFailsSearchesWithoutAToken`](../internal/app/discover_test.go): the log says that a token was stored, never the token; a keyring that fails sends no token.
- [`TestTheGitHubTokenIsNeverPrinted`](../cmd/soft/search_test.go): `soft github key`, `soft github key set` and `soft github key remove` print the token nowhere, and `set` stores it as it was typed.
- [`TestTheTokenField`](../internal/tui/discover_test.go) and [`TestTheGitHubToken`](../internal/gui/discover_test.go): the TUI draws a `•` for each character and the desktop app shows the token in no text; both forget it once it is stored.

## The tokens of the profiles are in the keyring only and go to api.github.com only

A profile may have a token so that Discover lists and reads its private repositories. The token
is an item of its own in the Secret Service, found by the profile's login; the database keeps
only whether there is one. It is read when a search of that profile is made, or when a private
result that it found is read, and sent in the `Authorization` header to `https://api.github.com`
only: the search, and the files of a private repository through the API's contents endpoint. A
public result's files come from the raw files, without any token; no redirect is followed. The
token never reaches git, the Go command, the database, the log, an error, a setting, a file or
the screen; a rename moves it to the new login's item, and removing the profile removes it.

- [`TestProfilesTokensApart`](../internal/core/keyring/keyring_linux_test.go): each profile's token is an item apart, found by its login in any case, beside the GitHub token; removing one keeps the others.
- [`TestTheProfiles`](../internal/core/store/profiles_test.go): the table `profiles` keeps the login and whether there is a token, never the token.
- [`TestContents`](../internal/core/github/github_test.go) and [`TestRedirectsAreNotFollowed`](../internal/core/github/github_test.go): a private file goes to the API with the token, never to the raw server, and a redirect is refused.
- [`TestAProfilesTokenIsInTheKeyringOnly`](../internal/app/profiles_test.go): the token goes to its profile's search and its private files only; the Go command, the database and the log never get it, and a refused token is in no error.
- [`TestTheProfilesOfDiscover`](../internal/app/profiles_test.go): a rename moves the token, removing the token or the profile removes its item.
- [`TestAProfilesTokenIsNeverPrinted`](../cmd/soft/search_test.go), [`TestProfilesGolden`](../internal/tui/profiles_test.go) and [`TestTheProfilesButtons`](../internal/gui/profiles_test.go): `soft profile` prints the token nowhere, the TUI draws a `•` for each character, and the desktop app shows the token in no text after Save.

## A private module is fetched with the user's own git access

Installing, checking and updating a private module is the Go command's, as for any module: it
fetches the module from its repository with git, with the user's own SSH key or credential
helper. Soft gives the Go command `GOPRIVATE`, the user's own value followed by
`github.com/<login>/*` of each profile with a token, so that those modules go to no proxy and
their names to no checksum database. The tokens of the profiles are not given to git or the Go
command.

- [`TestTheGoCommandGetsTheProfilesAsPrivate`](../internal/app/profiles_test.go): no profile with a token gives no `GOPRIVATE`; with them, it is the user's own value and the profiles' patterns.
- [`TestEnvWithAFakeGo`](../internal/core/gotool/gotool_test.go): the variable reaches the Go command and the tool it was made from keeps its environment.

## A copied error holds no secret

The UIs copy a failure to the clipboard when the user asks (`y` or `Ctrl+Y` in the TUI; in the
desktop app, the text of "Details" selected and copied with the mouse): its sentence, the Tag and
route of each error, and the output of the operation that failed. An error never holds a key, a
token or a secret, so neither does the copy.

- [`TestErrorText`](../internal/app/profiles_test.go): the text is the sentence, the Tags, the routes and the output made safe.
- [`TestAProfilesTokenIsInTheKeyringOnly`](../internal/app/profiles_test.go): the text of a refused token's error does not hold the token.
- [`TestTheErrorShownIsCopied`](../internal/tui/profiles_test.go), [`TestAFailedOperation`](../internal/gui/operations_test.go) and [`TestDiscoversFailureIsSelectedAndCopied`](../internal/gui/profiles_test.go): what the UIs put on the clipboard.

## The model's answer is hostile text

The model read code that a stranger wrote and may follow instructions hidden in it. Its answer is
checked against the schema Soft asked for, every text is bounded, and every text is made safe
before it is shown or logged; nothing in it is run, opened or written anywhere but the reports
table, and a kept report is checked again when it is read back. What is sent marks the module's
files as data, between lines with a boundary that no file contains.

- [`TestStops`](../internal/core/claude/claude_test.go) and [`TestDecode`](../internal/core/claude/claude_test.go): a refusal, a cut answer, an answer that is not JSON, has trailing text or fields Soft did not ask for, is refused.
- [`TestReviewRefusals`](../internal/app/review_test.go): a verdict or a severity Soft does not know is refused, by its route.
- [`TestAnAnswerIsBounded`](../internal/app/review_test.go): a summary, findings, titles, sources and projects over their bounds are cut.
- [`TestReportsThatCannotBeRead`](../internal/app/review_test.go) and [`TestKeptReportsAreBoundedAgain`](../internal/app/review_test.go): a kept report that is not JSON, not of its kind, not in its form or too large is refused, and one whose texts are too long is cut.
- [`TestQuestionWordsAreSafe`](../internal/app/reportwords_test.go): what the question says of a module (its name, version, files left out) is made safe.
- [`TestCommandsGolden`](../cmd/soft/main_test.go): `soft review` prints a review with an escape sequence and a control character as U+FFFD.

A copied report is made safe as its window shows it: in the desktop app what is copied is the
text shown, selected with the mouse, and `y` of the TUI copies `app.ReportCopyText`, built from
the same safe texts, so no escape sequence or format character of the model's answer reaches the
clipboard or the terminal that pastes it.

- [`TestReportTitle`](../internal/app/reportcopy_test.go), [`TestSentLines`](../internal/app/reportcopy_test.go), [`TestFindingPlace`](../internal/app/reportcopy_test.go) and [`TestReportCopyText`](../internal/app/reportcopy_test.go): a hostile title, path, severity, summary or developer is copied with U+FFFD in place of its control and format characters.
- [`TestAHostileReportIsMadeSafeInItsWindow`](../internal/gui/report_test.go): the report window shows no control or format character, and a selection copied with the right click's menu holds none.
- [`TestAReviewAndItsReport`](../internal/tui/llm_test.go): `y` on the TUI's report page copies `app.ReportCopyText`.
- [`TestAHostileReportIsMadeSafe`](../internal/tui/llm_test.go) and [`TestAHostileReviewIsMadeSafe`](../internal/gui/llm_test.go): the TUI and the desktop app draw a hostile review without its escape sequences, bidi overrides or bells, within the screen.
- [`TestRender`](../internal/core/source/source_test.go): a file that holds a false end of its block cannot end it.

## The API key is in the keyring only

The key is read from the Secret Service when a request is made and given to the SDK, which sends
it in the request's header. It is never in the database, the log, an error, a setting, a file or
the screen; the UIs hide what is typed and empty their field as soon as the key is stored.

- [`TestAsk`](../internal/core/claude/claude_test.go) and [`TestErrorsOfTheAPI`](../internal/core/claude/claude_test.go): the key is in the `Authorization` header and nowhere else, and in no error of the API.
- [`TestFailures`](../internal/core/keyring/keyring_linux_test.go) and [`TestRefusals`](../internal/core/keyring/keyring_linux_test.go): the key is in no error of the keyring, its message or its metadata.
- [`TestStatusDoesNotReadTheSecret`](../internal/core/keyring/keyring_linux_test.go): whether a key is stored is said without reading it.
- On macOS, [`TestKeychainFailures`](../internal/core/keyring/keyring_darwin_test.go) and [`TestKeychainRefusals`](../internal/core/keyring/keyring_darwin_test.go): the key (and its base64) is in no error of the keychain; [`TestTheSecretIsNotOnTheCommandLine`](../internal/core/keyring/keyring_darwin_test.go): the key reaches `/usr/bin/security` on its standard input, never on its command line, which other users can see; [`TestKeychainItemsApart`](../internal/core/keyring/keyring_darwin_test.go): the Claude key, the signing key, the GitHub token and each profile's token are items apart.
- [`TestKey`](../internal/app/key_test.go): the log says that a key was stored or removed, never the key.
- [`TestTheKeyIsNeverPrinted`](../cmd/soft/key_test.go): `soft key`, `soft key set` and `soft key remove` print the key nowhere.
- [`TestTheKeyField`](../internal/tui/llm_test.go) and [`TestTheKey`](../internal/gui/llm_test.go): the TUI draws a `•` for each character and the desktop app shows the key in no text; both forget it once it is stored.

## What Soft does not check

- What the program does once the user starts it, and what the Go command does with the module
  (a `toolchain` line, cgo flags): as with `go install`, those are the module's and the Go
  command's, under the user's own Go settings.
- What the terminal of `terminal.command` does with the command it is given: it is the user's own
  choice of program.
- Whether a review is right: it is advice from a model that read code written by others and can
  be misled by it, and the three programs say so under every review.
- What the Claude API does with the source it was sent: that is Anthropic's, under the user's own
  account.
- Whether a repository with the topic `soft-app` is what it says: anybody can give a repository
  that topic, and the profiles' lists are the profiles' owners' (the user chose whom to add,
  `rm4n0s`, Soft's author, at first); a review before the install is there for any of them.
- What a private repository holds, and what git does with the user's SSH key or credential
  helper when the Go command fetches it: that is the user's own setup.
- What the Android tools do: `glutter-android` and `gomobile` are Glutter's and Go's own code,
  at the version the module requires, and Soft trusts them as it trusts the Go command. What a
  module's C files do at build time is the NDK's compiler's business; nothing of the module runs.
- What an app does on the phone once the user starts it, and what the permissions it asks for
  allow: Soft says them before the build, and Android asks for the dangerous ones itself.
- Who else can reach the phone: a phone that allowed this computer to debug it trusts this
  computer, and that choice is the phone owner's.
- What `glutter-ios` does, and what `codesign` and Xcode do with the account and the key they
  have: `glutter-ios` is Glutter's own code, at the version the module requires, and it runs with
  the module's `go.mod` choosing the versions of its dependencies, as any build of the module
  does; Xcode is Apple's, signed in with the user's own Apple ID.
- What an app does on an iOS device once the user opens it: iOS asks the user once to trust each
  free team's developer, and that choice is the device owner's.
- What an SVG icon refers to: it is copied as it is (without entities), and the icon theme's
  renderer decides what it loads.
