package app

import (
	"fmt"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// maxMessageValue is the most characters of one value put into a sentence, maxMessageText the
// most of an error's own text shown when it has no sentence, and outputLines how many of the
// last lines of a failed Go command follow its sentence.
const (
	maxMessageValue = 160
	maxMessageText  = 300
	outputLines     = 5
)

// messages holds the sentence of every error Tag that an operation, the opening of the
// application or a setting can give to a program. It is never changed after the program starts.
//
// A sentence says what happened and, when there is something to do, what to do. Placeholders:
// {key} is the metadata value of that key, {cause} the text of the wrapped error (what the
// system said), {message} the error's own message. Every value is made safe before it is put
// in. TestEveryTagHasAMessage checks that every Tag has an entry.
var messages = map[string]string{
	// The application and the command line.
	"AppOpenCancelled":        "Soft was not opened: it was cancelled.",
	"AppBinDirUnknown":        "The Go command does not say where go install puts programs. Give the folder with --bin-dir.",
	"AppExecutableUnknown":    "Soft cannot find its own program file: {cause}.",
	"FlagsInvalid":            "The command line is not right: {cause}. Run with --help to see the flags.",
	"FlagsHelp":               "Run with --help to see the flags.",
	"FlagsUnexpectedArgument": "This program takes flags only, not {argument}. Run with --help to see them.",
	"FlagsDirInvalid":         "The folder {dir} cannot be made absolute: {cause}.",
	"LogLevelInvalid":         "The log level must be debug, info, warn or error, not {level}.",
	"TuiRunFailed":            "The terminal UI cannot run in this terminal: {cause}.",

	// One gsoft at a time.
	"InstanceRunning":        "Another gsoft runs; it shows its window.",
	"InstanceDirFailed":      "The folder {dir} of gsoft's socket cannot be made: {cause}.",
	"InstanceListenFailed":   "gsoft cannot listen on its socket {socket}: {cause}.",
	"InstanceChmodFailed":    "gsoft cannot keep its socket {socket} to you alone: {cause}.",
	"InstanceLeftoverFailed": "The socket {socket} of a gsoft that ended cannot be removed: {cause}.",
	"InstanceAskCancelled":   "gsoft did not ask the other gsoft at {socket}: it was cancelled.",
	"InstanceDeadlineFailed": "gsoft cannot talk to the other gsoft at {socket}: {cause}.",
	"InstanceCloseFailed":    "gsoft cannot close its socket {socket}: {cause}.",

	// Install, check, update and remove.
	"InstallNoArguments":   "Name at least one package to install, such as github.com/someone/app/cmd/app@latest.",
	"InstallBinDirFailed":  "The programs folder {dir} cannot be made: {cause}.",
	"InstallStagingFailed": "A folder to build in cannot be made in {dir}: {cause}.",
	"InstallListFailed":    "What go install built cannot be read in {dir}: {cause}.",
	"InstallNothingBuilt":  "go install built no program for {arg}. Is it a main package?",
	"ProgramNameTaken":     "A program named {program} is installed from {installed}. Remove it first, then install {package}.",
	"InstallMoveFailed":    "{program} cannot be moved into the programs folder ({path}): {cause}.",
	"ProgramNotInstalled":  "No program named {program} is installed by Soft.",
	"RemoveNoNames":        "Name at least one program to remove.",
	"RemoveProgramFailed":  "The file of {program} ({path}) cannot be removed: {cause}.",

	// Arguments.
	"ArgumentEmpty":          "{arg} names no package. Give an import path, such as github.com/someone/app/cmd/app.",
	"ArgumentLocalPath":      "{arg} is a folder of this computer. Soft installs packages by their import path, such as github.com/someone/app/cmd/app.",
	"ArgumentInvalid":        "{arg} is not an import path of a package.",
	"ArgumentVersionInvalid": "The version after @ in {arg} is not one the Go command takes. Use latest, a version such as v1.2.3, a branch or a commit.",

	// The Go command.
	"GoNotFound":              "The Go command was not found at {path}.",
	"GoNotInPath":             "The Go command was not found. Install Go, or give its path with --go or SOFT_GO.",
	"GoEnvStartFailed":        "The Go command ({path}) cannot be started: {cause}.",
	"GoEnvFailed":             "The Go command cannot tell its setup: {cause}.",
	"GoEnvAnswerInvalid":      "The Go command's setup cannot be read: {cause}.",
	"GoEnvVersionMissing":     "The Go command did not say its version.",
	"GoEnvCancelled":          "Asking the Go command for its setup was cancelled.",
	"GoInstallArgInvalid":     "{arg} cannot be given to go install.",
	"GoInstallStartFailed":    "The Go command ({path}) cannot be started: {cause}.",
	"GoInstallFailed":         "go install {arg} failed.",
	"GoInstallCancelled":      "Building {arg} was cancelled.",
	"GoResolveArgInvalid":     "{module}@{query} cannot be given to the Go command.",
	"GoResolveStartFailed":    "The Go command ({path}) cannot be started: {cause}.",
	"GoResolveFailed":         "The Go command cannot say which version {query} of {module} is: the repository may not exist or be private, or the network may be down. Its output says why.",
	"GoResolveAnswerInvalid":  "The Go command's answer about {module}@{query} cannot be read: {cause}.",
	"GoResolveVersionMissing": "The Go command named no version for {module}@{query}.",
	"GoResolveCancelled":      "Looking for updates of {module} was cancelled or took too long.",
	"GoDownloadArgInvalid":    "{module}@{version} cannot be given to the Go command.",
	"GoDownloadStartFailed":   "The Go command ({path}) cannot be started: {cause}.",
	"GoDownloadFailed":        "The source of {module}@{version} cannot be downloaded.",
	"GoDownloadAnswerInvalid": "The Go command's answer about {module}@{version} cannot be read: {cause}.",
	"GoDownloadDirMissing":    "The Go command did not say where the source of {module}@{version} is.",
	"GoDownloadCancelled":     "Downloading {module}@{version} was cancelled.",

	// Build information.
	"BinfoReadCancelled":  "Reading {path} was cancelled.",
	"BinfoReadFailed":     "{path} is not a Go program Soft can read: {cause}.",
	"BinfoModuleMissing":  "{path} was not built from a module.",
	"BinfoVersionMissing": "{path} does not say which version of {module} it was built from.",

	// The manifest and the packaging/ layout.
	"ManifestModuleDirInvalid":      "The module's folder {dir} is not an absolute path.",
	"ManifestDataTooLarge":          "The soft.toml is larger than 64 KiB.",
	"ManifestModuleDirUnresolved":   "The module's folder {dir} cannot be read: {cause}.",
	"ManifestAppsInvalid":           "The module's soft.toml must write its applications as [[app]].",
	"ManifestStringTypeInvalid":     "The module's soft.toml: {key} of application {app} must be a string.",
	"ManifestBoolTypeInvalid":       "The module's soft.toml: {key} of application {app} must be true or false.",
	"ManifestListTypeInvalid":       "The module's soft.toml: {key} of application {app} must be a list of strings.",
	"ManifestListItemTypeInvalid":   "The module's soft.toml: {key} of application {app} must be a list of strings.",
	"ManifestCmdMissing":            "The module's soft.toml: application {app} has no cmd.",
	"ManifestCmdInvalid":            "The module's soft.toml: the cmd of application {app} must be \".\" or start with \"./\", not {cmd}.",
	"ManifestNameMissing":           "The module's soft.toml: application {app} has no name.",
	"ManifestNameInvalid":           "The module says a name that cannot go into the menu: {name}. A name is 1 to 80 characters on one line.",
	"ManifestCommentInvalid":        "The module says a comment that cannot go into the menu. A comment is at most 200 characters on one line.",
	"ManifestTooManyKeywords":       "The module gives an application {count} keywords; 16 at most.",
	"ManifestKeywordInvalid":        "The module says a keyword that cannot go into the menu: {keyword}.",
	"ManifestTooManyCategories":     "The module gives an application {count} categories; 8 at most.",
	"ManifestCategoryInvalid":       "The module says a category that cannot go into the menu: {category}.",
	"ManifestWMClassInvalid":        "The module says a window class that cannot go into the menu.",
	"ManifestIDInvalid":             "The module's soft.toml: the id {id} of application {app} cannot name a menu entry.",
	"ManifestIconPathInvalid":       "The module's soft.toml: the icon path {path} of application {app} is not a path inside the module.",
	"ManifestIconMissing":           "The module's soft.toml names the icon {path}, which the module does not have.",
	"ManifestIconNotFile":           "The icon {path} of the module is a link or a folder, not a file.",
	"ManifestIconOutside":           "The icon {path} of the module is outside the module.",
	"ManifestIconStatFailed":        "The icon {path} of the module cannot be read: {cause}.",
	"ManifestIconListFailed":        "The folder of the icons {path} of the module cannot be read: {cause}.",
	"ManifestIconPatternDirInvalid": "The folder of the icon pattern {path} is outside the module.",
	"ManifestIconPatternTooBroad":   "The icon pattern {path} of the module must say more of the name than *.",
	"ManifestTooManyIcons":          "The module gives application {app} more than 32 icon files.",
	"ManifestCmdDuplicate":          "The module's soft.toml gives two applications the cmd of {package}.",
	"ManifestIDDuplicate":           "The module's soft.toml gives two applications the id {id}.",
	"ManifestTooManyPlatforms":      "The module's soft.toml names {count} platforms for application {app}; 8 at most.",
	"ManifestAndroidIDMissing":      "The module's soft.toml: application {app} is for android but has no id, its Android application ID.",
	"ManifestAndroidIDInvalid":      "The module's soft.toml: the id {id} of application {app} is not an Android application ID (two parts or more separated by dots, each starting with a letter, such as io.github.someone.app).",
	"ManifestIOSIDMissing":          "The module's soft.toml: application {app} is for ios but has no id, its bundle identifier.",
	"ManifestIOSIDInvalid":          "The module's soft.toml: the id {id} of application {app} is not a bundle identifier (two parts or more separated by dots, of letters, digits and -, such as io.github.someone.app).",
	"ManifestTooManyPermissions":    "The module's soft.toml asks for {count} Android permissions for application {app}; 32 at most.",
	"ManifestPermissionInvalid":     "The module's soft.toml: {permission} of application {app} is not the name of an Android permission.",
	"FallbackModuleDirInvalid":      "The module's folder {dir} is not an absolute path.",
	"FallbackIDInvalid":             "The program's name {program} cannot name a menu entry.",
	"FallbackGroupMissing":          "The module's {file} has no [Desktop Entry] group.",
	"FallbackTypeInvalid":           "The module's {file} is not of the type Application.",
	"FallbackNameMissing":           "The module's {file} has no Name.",
	"FallbackTerminalInvalid":       "The module's {file} says Terminal={terminal}; it must be true or false.",
	"FallbackIconStatFailed":        "The icon {path} of the module cannot be read: {cause}.",

	// Icons.
	"IconStatFailed":       "The icon {path} cannot be read: {cause}.",
	"IconNotFile":          "The icon {path} is a link or a folder, not a file.",
	"IconKindUnknown":      "The icon {path} is neither a PNG nor an SVG file.",
	"IconPNGInvalid":       "The icon {path} is not a PNG that can be read: {cause}.",
	"IconPNGUndecodable":   "The icon {path} is not a PNG that can be read: {cause}.",
	"IconPNGTooLarge":      "The icon {path} is {width}×{height} pixels; 4096 at most.",
	"IconSVGDoctypeSubset": "The icon {path} declares entities in its doctype, which Soft does not install.",
	"IconSecondSVG":        "The module gives an application more than one SVG icon ({path}).",
	"IconSizeTwice":        "The module gives an application two icons of {size}×{size} pixels: {path} and {other}.",

	// The menu and the autostart entry.
	"DesktopIDInvalid":          "{id} cannot name a menu entry.",
	"DesktopProgramNameInvalid": "{program} cannot be the program of a menu entry.",
	"DesktopExecPathInvalid":    "The program's path {exec} cannot go into a menu entry.",
	"DesktopEntryValueInvalid":  "A value of the menu entry {id} holds a character that cannot be written.",
	"DesktopIconPlanOutside":    "An icon would be written outside the icon folders ({path}).",
	"DesktopCheckCancelled":     "The menu entry was not checked: it was cancelled.",
	"DesktopCheckStatFailed":    "{path} cannot be looked at: {cause}.",
	"DesktopEntryExists":        "A menu entry {path} exists and Soft did not write it for this program. Move it away, or install with --no-desktop.",
	"IconExists":                "An icon {path} exists and Soft did not write it for this program. Move it away, or install with --no-desktop.",
	"DesktopInstallCancelled":   "The menu entry was not written: it was cancelled.",
	"DesktopDirCreateFailed":    "The folder {dir} cannot be made: {cause}.",
	"DesktopRemoveCancelled":    "The menu entry was not removed: it was cancelled.",
	"DesktopRemovePathOutside":  "Soft's list names a file outside the menu and icon folders ({path}); Soft does not remove it.",
	"DesktopRemoveFailed":       "{path} cannot be removed: {cause}.",
	"BundleIconPlanOutside":     "An icon would be written outside the icon folders ({path}).",
	"BundleCheckCancelled":      "The app was not checked: it was cancelled.",
	"BundleCheckStatFailed":     "{path} cannot be looked at: {cause}.",
	"BundleExists":              "An app {path} exists and Soft did not make it for this program. Move it away, or install with --no-desktop.",
	"BundleIconExists":          "An icon {path} exists and Soft did not write it for this program. Move it away, or install with --no-desktop.",
	"BundleInstallCancelled":    "The app was not made: it was cancelled.",
	"BundleDirCreateFailed":     "The folder {dir} cannot be made: {cause}.",
	"BundleTouchFailed":         "The app {dir} cannot be marked as changed: {cause}.",
	"BundleLinkFailed":          "The app's link to the program {path} cannot be made: {cause}.",
	"BundleLinkRenameFailed":    "The app's link to the program {path} cannot be put in place: {cause}.",
	"BundleRemoveCancelled":     "The app was not removed: it was cancelled.",
	"BundleRemovePathOutside":   "Soft's list names a file outside the applications and icon folders ({path}); Soft does not remove it.",
	"BundleRemoveFailed":        "{path} cannot be removed: {cause}.",
	"BundleThemeTouchFailed":    "The icon theme {dir} cannot be marked as changed: {cause}.",
	"DesktopTouchFailed":        "The icon theme {dir} cannot be marked as changed: {cause}.",
	"AutostartDirUnknown":       "The autostart folder is not known. Set HOME or XDG_CONFIG_HOME.",
	"AutostartPathInvalid":      "The path of gsoft {program} cannot go into the autostart entry.",
	"AutostartProgramMissing":   "gsoft is not installed at {program}. Install it first: soft install github.com/rm4n0s/soft/cmd/gsoft@latest.",
	"AutostartEntryExists":      "An autostart entry {path} exists and Soft did not write it. Move it away first.",
	"AutostartDirCreateFailed":  "The autostart folder {dir} cannot be made: {cause}.",
	"AutostartRemoveFailed":     "The autostart entry {path} cannot be removed: {cause}.",
	"AutostartStatFailed":       "The autostart entry {path} cannot be looked at: {cause}.",

	// The keyring and the API key.
	"KeyringNoBus":               "There is no session bus, so Soft cannot reach the keyring. Run Soft in your desktop session.",
	"KeyringConnectFailed":       "Soft cannot connect to the session bus to reach the keyring: {cause}.",
	"KeyringUnavailable":         "No keyring answers on the session bus. Start GNOME Keyring or KWallet (or KeePassXC with its Secret Service on), then try again.",
	"KeyringOpenSessionFailed":   "The keyring refused to talk to Soft: {cause}.",
	"KeyringSearchFailed":        "The keyring cannot be searched: {cause}.",
	"KeyringUnlockFailed":        "The keyring cannot be unlocked: {cause}.",
	"KeyringPromptWatchFailed":   "Soft cannot wait for the keyring's prompt: {cause}.",
	"KeyringPromptFailed":        "The keyring cannot show its prompt: {cause}.",
	"KeyringPromptCancelled":     "Soft stopped waiting for the keyring's prompt.",
	"KeyringPromptTimedOut":      "The keyring is locked and its prompt was not answered in 2 minutes. Unlock the keyring (or look for its password window), then try again.",
	"KeyringPromptAnswerInvalid": "The keyring's prompt answered something Soft cannot read.",
	"KeyringDismissed":           "The keyring stayed locked: its prompt was dismissed.",
	"KeyringGetSecretFailed":     "The key cannot be read from the keyring: {cause}.",
	"KeyringSecretUnreadable":    "The key in the keyring is not one Soft can use. Store it again: soft key set.",
	"KeyringReadAliasFailed":     "The keyring's default collection cannot be found: {cause}.",
	"KeyringNoCollection":        "The keyring has no default collection to keep the key in. Make one in your keyring's settings (for example the login keyring).",
	"KeyringCreateItemFailed":    "The key cannot be stored in the keyring: {cause}.",
	"KeyringDeleteFailed":        "The key cannot be removed from the keyring: {cause}.",
	"KeychainNoHome":             "HOME is not set, so Soft cannot find your login keychain.",
	"KeychainMissing":            "Your login keychain {keychain} is not there: {cause}.",
	"KeychainStatusTimedOut":     "The keychain did not answer in 2 minutes. Unlock it (or look for its password window), then try again.",
	"KeychainStatusFailed":       "The keychain cannot be searched.",
	"KeychainGetTimedOut":        "The keychain is locked and its prompt was not answered in 2 minutes. Unlock it (or look for its password window), then try again.",
	"KeychainSetTimedOut":        "The keychain is locked and its prompt was not answered in 2 minutes, so the key was not stored. Unlock it, then try again.",
	"KeychainNotKept":            "The keychain did not keep the key.",
	"KeychainRemoveTimedOut":     "The keychain is locked and its prompt was not answered in 2 minutes, so the key was not removed. Unlock it, then try again.",
	"KeyMissing":                 "No Claude API key is stored. Store one with: soft key set (or in the settings of tsoft or gsoft).",
	"KeyInvalid":                 "That is not a key Soft can store: a key is 1 to 1000 characters, without spaces.",
	"KeyringSigningKeyInvalid":   "That is not a signing key Soft can store: it is PEM text of at most 32 KiB.",

	// Reviews and about.
	"LLMModelNotChosen":                 "No language model is chosen, so nothing is sent. Choose one: soft settings llm.model claude-opus-5-5 (or in the settings of tsoft or gsoft).",
	"ClaudeNotConfirmed":                "Soft cannot ask without a terminal, so nothing was sent. Give --yes to send without asking.",
	"SettingEncodeFailed":               "The setting {key} cannot be saved.",
	"OpenProgramNotInstalled":           "No program named {program} is installed by Soft.",
	"OpenProgramMissing":                "The file of {program} is gone ({path}). Update it to install it again.",
	"OpenNoTerminal":                    "Soft found no terminal to open {program} in. Name one in the setting terminal.command, for example wezterm start --.",
	"SearchWordsInvalid":                "A search is one line of at most 256 characters.",
	"GitHubNoModule":                    "{repository} has no go.mod that Soft can read, so it cannot be installed.",
	"GitHubQueryInvalid":                "A search is one line of at most 256 characters.",
	"GitHubPageInvalid":                 "GitHub shows the first 1000 results of a search; there are no more pages.",
	"GitHubRequestInvalid":              "The address of GitHub's API is not one Soft can use.",
	"GitHubUnreachable":                 "GitHub cannot be reached. Check the network and try again.",
	"GitHubCancelled":                   "The search was cancelled.",
	"GitHubRateLimited":                 "GitHub's limit of searches is reached until {reset}. With a GitHub token GitHub allows more: soft github key set.",
	"GitHubRefused":                     "GitHub refused the search (status {status}).",
	"GitHubAnswerUnreadable":            "GitHub's answer was cut short. Try again.",
	"GitHubAnswerTooLarge":              "GitHub's answer is larger than Soft reads.",
	"GitHubAnswerInvalid":               "GitHub's answer is not one Soft can read.",
	"GitHubRawNameInvalid":              "A repository's name or branch is not one Soft reads files from.",
	"GitHubRawRequestInvalid":           "The address of GitHub's files is not one Soft can use.",
	"GitHubRawUnreachable":              "GitHub's files cannot be reached. Check the network and try again.",
	"GitHubRawCancelled":                "Reading a repository's files was cancelled.",
	"GitHubRawRefused":                  "GitHub refused the file {file} (status {status}).",
	"GitHubRawUnreadable":               "The file {file} was cut short. Try again.",
	"GitHubRawTooLarge":                 "The file {file} is larger than Soft reads.",
	"SoftNotInstalledBySoft":            "Soft's programs were not installed by Soft, so it cannot update them: install them with soft install github.com/rm4n0s/soft (it asks which), or update them with go install as you installed them.",
	"ProfileLoginInvalid":               "{login} is no GitHub login: a login is 1 to 39 letters, digits and '-', and does not start or end with '-'.",
	"ProfileExists":                     "The profile {login} is in the list already.",
	"ProfilesTooMany":                   "Discover keeps {max} profiles at most: remove one first.",
	"ProfileTokenInvalid":               "The token of {login} is not one Soft stores: it is 1 to 1000 characters, with no space or control character.",
	"ProfileMissing":                    "There is no profile {login}.",
	"ProfileEditLoginInvalid":           "{login} is no GitHub login: a login is 1 to 39 letters, digits and '-', and does not start or end with '-'.",
	"ProfileEditExists":                 "Another profile is {login} already.",
	"ProfileEditTokenInvalid":           "The token of {login} is not one Soft stores: it is 1 to 1000 characters, with no space or control character.",
	"ProfileEditTwoTokens":              "The token of {login} cannot be set and removed at once.",
	"ProfileRemoveMissing":              "There is no profile {login}.",
	"GitHubContentsNameInvalid":         "A repository's name or branch is not one Soft reads files from.",
	"GitHubContentsRequestInvalid":      "The address of GitHub's API is not one Soft can use.",
	"GitHubContentsUnreachable":         "GitHub cannot be reached. Check the network and try again.",
	"GitHubContentsCancelled":           "Reading a private repository's files was cancelled.",
	"GitHubContentsRefused":             "GitHub refused the file {file} (status {status}): the profile's token may not be allowed to read it.",
	"GitHubContentsUnreadable":          "The file {file} was cut short. Try again.",
	"GitHubContentsTooLarge":            "The file {file} is larger than Soft reads.",
	"LaunchPathInvalid":                 "Soft opens a program only by its full path.",
	"LaunchStartFailed":                 "The program {path} cannot be started.",
	"LaunchTerminalProgramInvalid":      "Soft opens a program in a terminal only by its full path.",
	"AndroidSDKDirNotAbsolute":          "The Android SDK given by --android-sdk or SOFT_ANDROID_SDK must be an absolute path, not {dir}.",
	"AndroidSDKMissing":                 "The Android SDK in {dir} lacks {missing}. Install with Android Studio's SDK Manager or sdkmanager: {packages}.",
	"AndroidPhonesStartFailed":          "adb ({path}) cannot be started: {cause}.",
	"AndroidPhonesFailed":               "adb cannot list the phones.",
	"AndroidPhonesCancelled":            "Listing the phones was cancelled.",
	"AndroidPropsStartFailed":           "adb ({path}) cannot be started: {cause}.",
	"AndroidPropsFailed":                "The phone {serial} does not say what it is.",
	"AndroidPropsCancelled":             "Asking the phone {serial} what it is was cancelled.",
	"AndroidInstalledArgInvalid":        "{serial} is not a serial Soft gives to adb.",
	"AndroidInstalledStartFailed":       "adb ({path}) cannot be started: {cause}.",
	"AndroidInstalledFailed":            "The phone {serial} does not list its apps.",
	"AndroidInstalledCancelled":         "Listing the apps of the phone {serial} was cancelled.",
	"AndroidInstallArgInvalid":          "{serial} or {apk} is not a phone or an APK Soft gives to adb.",
	"AndroidInstallStartFailed":         "adb ({path}) cannot be started: {cause}.",
	"AndroidInstallRefused":             "The phone {serial} refused the app: {why}.",
	"AndroidInstallFailed":              "The app cannot be installed on the phone {serial}.",
	"AndroidInstallCancelled":           "Installing on the phone {serial} was cancelled.",
	"AndroidUninstallArgInvalid":        "{serial} or {id} is not a phone or an app Soft gives to adb.",
	"AndroidUninstallStartFailed":       "adb ({path}) cannot be started: {cause}.",
	"AndroidUninstallRefused":           "The phone {serial} refused to remove {id}: {words}.",
	"AndroidUninstallFailed":            "{id} cannot be removed from the phone {serial}.",
	"AndroidUninstallCancelled":         "Removing {id} from the phone {serial} was cancelled.",
	"AndroidAlignArgInvalid":            "The APKs of zipalign must be absolute paths.",
	"AndroidAlignStartFailed":           "zipalign ({path}) cannot be started: {cause}.",
	"AndroidAlignFailed":                "zipalign cannot align the APK.",
	"AndroidAlignCancelled":             "Aligning the APK was cancelled.",
	"AndroidSignArgInvalid":             "The files of apksigner must be absolute paths.",
	"AndroidSignStartFailed":            "apksigner ({path}) cannot be started: {cause}. It runs on Java: is java in PATH?",
	"AndroidSignFailed":                 "apksigner cannot sign the APK.",
	"AndroidSignCancelled":              "Signing the APK was cancelled.",
	"AndroidSignerArgInvalid":           "The APK of apksigner must be an absolute path.",
	"AndroidSignerStartFailed":          "apksigner ({path}) cannot be started: {cause}. It runs on Java: is java in PATH?",
	"AndroidSignerFailed":               "apksigner cannot read the signature of the APK.",
	"AndroidSignerCancelled":            "Reading the signature of the APK was cancelled.",
	"AndroidSignerMissing":              "apksigner names no signer of the APK.",
	"AndroidLaunchArgInvalid":           "{serial} or {id} is not a phone or an app Soft gives to adb.",
	"AndroidLaunchStartFailed":          "adb ({path}) cannot be started: {cause}.",
	"AndroidLaunchFailed":               "The phone {serial} did not start {id}.",
	"AndroidLaunchCancelled":            "Starting {id} on the phone {serial} was cancelled.",
	"SigningKeyGenerateFailed":          "The Android signing key cannot be made: {cause}.",
	"SigningKeyMarshalFailed":           "The Android signing key cannot be written: {cause}.",
	"SigningCertCreateFailed":           "The certificate of the Android signing key cannot be made: {cause}.",
	"SigningKeyTextInvalid":             "That is not a signing key: it must be PEM text of at most 32 KiB.",
	"SigningKeyTextLeftOver":            "That is not a signing key: the file holds more than a key and a certificate.",
	"SigningKeyBlockUnknown":            "That is not a signing key: it holds a {block} block, and only a PRIVATE KEY and a CERTIFICATE are read.",
	"SigningKeyBlockTwice":              "That is not a signing key: it holds two {block} blocks.",
	"SigningKeyBlockMissing":            "That is not a signing key: it needs a PRIVATE KEY block (PKCS#8) and a CERTIFICATE block.",
	"SigningKeyParseFailed":             "That is not a signing key: its PRIVATE KEY block is not a PKCS#8 key.",
	"SigningKeyKindUnsupported":         "That signing key is of a kind APKs are not signed with: it must be RSA or ECDSA.",
	"SigningKeyTooWeak":                 "That RSA signing key has {bits} bits; Soft takes 2048 at least.",
	"SigningCertParseFailed":            "That is not a signing key: its CERTIFICATE block is not an X.509 certificate.",
	"SigningKeyMismatch":                "That is not a signing key: its certificate is of another key.",
	"AndroidModuleReplaces":             "The go.mod of {module} replaces {replaces}, so Soft does not build it for Android: go install refuses such a module too.",
	"AndroidToolTooOld":                 "The app requires Glutter {version}; Soft builds Android apps with Glutter {minimum} or newer.",
	"AndroidToolUnknown":                "{module} requires neither Glutter nor golang.org/x/mobile, so Soft does not know how to build it for Android.",
	"AndroidToolVersionInvalid":         "The app requires Glutter at {version}, which is not a version Soft gives to go run.",
	"AndroidMobileVersionInvalid":       "The app requires golang.org/x/mobile at {version}, which is not a version Soft gives to go run.",
	"AndroidCLibraryMissing":            "{package} links the C library {library}, which Android does not have, so the app cannot be built for a phone.",
	"AndroidPkgConfig":                  "{package} asks pkg-config for {names}, which does not know Android's libraries, so the app cannot be built for a phone.",
	"AndroidManifestNotFile":            "The AndroidManifest.xml of the app is a link or a folder, not a file.",
	"AndroidManifestInvalid":            "The AndroidManifest.xml of the app cannot be read: {cause}.",
	"AndroidManifestPermissionInvalid":  "The AndroidManifest.xml of the app asks for {permission}, which is not the name of an Android permission.",
	"AndroidManifestTooManyPermissions": "The AndroidManifest.xml of the app asks for {count} permissions; 32 at most.",
	"AndroidArchUnknown":                "Soft knows no Go architecture for the ABI {abi}.",
	"AndroidABIUnsupported":             "The phone {serial} runs {abis}; the Android tools build for 64-bit phones (arm64-v8a or x86_64) only.",
	"AndroidPackageOutsideModule":       "The app's package {package} is not in its module {module}.",
	"AndroidWorkFailed":                 "The work folder of the Android build cannot be made in {dir}: {cause}.",
	"AndroidModuleTooLarge":             "The module is too large to be built for Android: it holds more than {max} bytes.",
	"AndroidModuleLink":                 "The module holds {path}, a link or a special file, which an Android build does not copy.",
	"AndroidModuleWalkFailed":           "The module's folder cannot be read at {path}: {cause}.",
	"AndroidModuleInfoFailed":           "The module's file {path} cannot be read: {cause}.",
	"AndroidModuleDirFailed":            "The copy of the module cannot be made in {dir}: {cause}.",
	"AndroidModuleCopyCancelled":        "Copying the module for the build was cancelled.",
	"AndroidCopyOpenFailed":             "The module's file {path} cannot be read: {cause}.",
	"AndroidCopyCreateFailed":           "The copy of the module's file cannot be made at {path}: {cause}.",
	"AndroidCopyWriteFailed":            "The copy of the module's file cannot be written at {path}: {cause}.",
	"AndroidKeyDirFailed":               "The folder of the signing key's files cannot be made: {cause}.",
	"AndroidKeyWriteFailed":             "The signing key's files cannot be written: {cause}.",
	"AndroidKeyRemoveFailed":            "The signing key's files in {dir} cannot be removed: {cause}. Remove that folder.",
	"AndroidIconWriteFailed":            "The app's icon cannot be written for the build: {cause}.",
	"AndroidSignatureWrong":             "The APK is not signed with Soft's Android key, so Soft does not install it.",
	"AndroidNoPhone":                    "No phone is connected. Connect it by USB and turn on USB debugging in its developer options.",
	"AndroidPhoneAmbiguous":             "Several phones are connected ({serials}). Name one with --device.",
	"AndroidPhoneUnauthorized":          "The phone {serial} has not allowed this computer to debug it. Unlock it and accept the prompt on its screen, then try again.",
	"AndroidPhoneOffline":               "The phone {serial} is offline. Unplug it and plug it in again.",
	"AndroidPhoneNotConnected":          "The phone {serial} is not connected.",
	"AndroidNotSupported":               "The module's soft.toml has no application for android in {package}.",
	"AndroidAppExists":                  "An app with the ID {id} that Soft did not install is on the phone {serial}. Soft does not install over it.",
	"AndroidDeclined":                   "Nothing was built.",
	"AndroidNotConfirmed":               "Soft asks before it builds {app} for a phone, and nothing can ask here. Answer with --yes.",
	"AndroidNoArguments":                "Name at least one application to install on the phone.",
	"AndroidPatternRefused":             "{arg} is a pattern; name a module or an application's package to install on a phone.",
	"AndroidModuleUnknown":              "The Go command knows no module of {package} at {query}.",
	"AndroidNothingToPick":              "{module} {version} has no application for android.",
	"AndroidPickNeeded":                 "{module} has several applications for android: {choices}. Name them with --app, or take them all with --all.",
	"AndroidNothingPicked":              "No application of {module} was picked, so nothing was installed.",
	"AndroidPickInvalid":                "{package} is not an application of {module} for android.",
	"AndroidAppNotInList":               "Soft installed no app named {name} on this phone.",
	"AndroidNameAmbiguous":              "Two apps of the phone are named {name}: {ids}. Name one by its ID.",
	"AndroidRemoveNoNames":              "Name at least one app to remove from the phone.",
	"AndroidUpdateGone":                 "{version} of the module has no application for android with the package {package} and the ID {id}, so it is not installed.",

	// iOS: Xcode, the devices, the team and the profiles.
	"IOSNotOnThisSystem":          "iOS apps are built and installed on macOS only.",
	"IOSXcodeStartFailed":         "xcode-select ({path}) cannot be started: {cause}.",
	"IOSXcodeMissing":             "Xcode is not installed, or no developer folder is selected. Install Xcode from the App Store and open it once.",
	"IOSXcodeNotApp":              "Only the command-line tools are selected ({dir}); iOS apps need Xcode itself. Run: sudo xcode-select -s /Applications/Xcode.app.",
	"IOSXcodeToolMissing":         "Xcode lacks {tool}. Open Xcode once so that it installs its components.",
	"IOSXcodeCancelled":           "Looking for Xcode was cancelled.",
	"IOSAnswerFileFailed":         "devicectl's answer cannot be written in {dir}: {cause}.",
	"IOSAnswerTooLarge":           "devicectl gave no answer to {command}, or one larger than Soft reads.",
	"IOSAnswerInvalid":            "devicectl's answer to {command} cannot be read: {cause}.",
	"IOSDevicesStartFailed":       "xcrun ({path}) cannot be started: {cause}.",
	"IOSDevicesFailed":            "devicectl cannot list the iPhones and iPads: {words}.",
	"IOSDevicesCancelled":         "Listing the iPhones and iPads was cancelled.",
	"IOSDevicesInvalid":           "devicectl's list of the iPhones and iPads cannot be read: {cause}.",
	"IOSSimulatorsFailed":         "simctl cannot list the Simulators: {words}.",
	"IOSSimulatorsCancelled":      "Listing the Simulators was cancelled.",
	"IOSSimulatorsInvalid":        "simctl's list of the Simulators cannot be read.",
	"IOSBootArgInvalid":           "{udid} is not a Simulator Soft gives to simctl.",
	"IOSBootFailed":               "The Simulator {udid} does not boot: {words}.",
	"IOSBootWaitFailed":           "The Simulator {udid} did not finish booting: {words}.",
	"IOSBootCancelled":            "Booting the Simulator {udid} was cancelled.",
	"IOSBootWaitCancelled":        "Waiting for the Simulator {udid} to boot was cancelled.",
	"IOSInstalledArgInvalid":      "{udid} or {id} is not a device or an app Soft gives to Xcode.",
	"IOSInstalledFailed":          "The device {udid} does not say whether {id} is on it: {words}.",
	"IOSInstalledCancelled":       "Asking the Simulator {udid} for {id} was cancelled.",
	"IOSInstalledDeviceCancelled": "Asking the device {udid} for {id} was cancelled.",
	"IOSSimInstalledFailed":       "The Simulator {udid} does not say whether {id} is on it: {words}.",
	"IOSInstallArgInvalid":        "{udid} or {app} is not a device or an app bundle Soft gives to Xcode.",
	"IOSInstallRefused":           "The device {udid} refused the app: {words}.",
	"IOSInstallCancelled":         "Installing on the device {udid} was cancelled.",
	"IOSUninstallArgInvalid":      "{udid} or {id} is not a device or an app Soft gives to Xcode.",
	"IOSUninstallRefused":         "The device {udid} did not remove {id}: {words}.",
	"IOSUninstallCancelled":       "Removing {id} from the device {udid} was cancelled.",
	"IOSLaunchArgInvalid":         "{udid} or {id} is not a device or an app Soft gives to Xcode.",
	"IOSLaunchUntrusted":          "The iPhone has not trusted the developer of {id} yet. On it, open Settings, General, VPN & Device Management, tap the Apple Development entry and Trust; then open the app again.",
	"IOSLaunchRefused":            "The device {udid} did not open {id}: {words}.",
	"IOSLaunchCancelled":          "Opening {id} on the device {udid} was cancelled.",
	"IOSSimulatorOpenFailed":      "The Simulator app does not open on {udid}: {words}.",
	"IOSSimulatorOpenCancelled":   "Opening the Simulator app was cancelled.",
	"IOSSimLaunchRefused":         "The Simulator {udid} did not open {id}: {words}.",
	"IOSSimLaunchCancelled":       "Opening {id} on the Simulator {udid} was cancelled.",
	"IOSTeamsFailed":              "The Apple Development certificates of the keychain cannot be listed: {words}.",
	"IOSTeamsCancelled":           "Listing the Apple Development certificates was cancelled.",
	"IOSProfileArgInvalid":        "A provisioning profile is read by its full path, not {file}.",
	"IOSProfileReadFailed":        "The provisioning profile {file} cannot be read: {cause}.",
	"IOSProfileTooLarge":          "{file} is not a provisioning profile Soft reads: not a file, or larger than 256 KiB.",
	"IOSProfileDecodeFailed":      "The provisioning profile {file} cannot be decoded: {words}.",
	"IOSProfileCancelled":         "Reading the provisioning profile was cancelled.",
	"IOSProfileInvalid":           "The provisioning profile does not say its team, end and application identifier.",
	"IOSProfileWrong":             "The provisioning profile of the team {team} for {appID}, ending {expires}, does not fit the app: its {wrong}.",
	"IOSSimulatorUnsupported":     "glutter-ios builds for the Simulators of Apple silicon only, and this Mac is {arch}.",
	"IOSProvisionArgInvalid":      "A provisioning profile needs a full work path, a team, a bundle identifier and a device Soft gives to Xcode, not {dir}, {team} and {id}.",
	"IOSStubArgInvalid":           "The project that gets the provisioning profile needs a full path, a bundle identifier and a team Soft gives, not {dir}, {id} and {team}.",
	"IOSStubDirFailed":            "The project that gets the provisioning profile cannot be made at {path}: {cause}.",
	"IOSStubWriteFailed":          "The project that gets the provisioning profile cannot be written at {path}: {cause}.",
	"IOSProvisionStartFailed":     "xcrun ({path}) cannot be started to get a provisioning profile: {cause}.",
	"IOSProvisionCancelled":       "Getting the provisioning profile was cancelled.",
	"IOSProvisioningNoAccount":    "Xcode has no Apple ID of the team {team} ({words}). Open Xcode, Settings, Accounts, and add your Apple ID; then try again.",
	"IOSProvisioningNoDevice":     "Xcode cannot sign the app for the device {udid} ({words}). Connect it with its cable, unlock it, trust this Mac and turn on Developer Mode; then try again.",
	"IOSProvisioningLimit":        "The free team {team} reached a limit of 3 apps on a device or 10 bundle identifiers a week ({words}). Remove an app of the team from the device, or wait a week.",
	"IOSProvisioningIDTaken":      "The bundle identifier {id} belongs to another team, so the team {team} cannot sign it ({words}).",
	"IOSProvisioningFailed":       "Xcode could not make a provisioning profile of the team {team} for {id}: {words}.",
	"IOSProvisionProfileMissing":  "Xcode built without a provisioning profile Soft reads ({file}).",
	"IOSProvisionCopyFailed":      "The provisioning profile cannot be copied at {file}: {cause}.",
	"IOSModuleReplaces":           "The go.mod of {module} replaces {replaces}, so Soft does not build it for iOS: go install refuses such a module too.",
	"IOSToolTooOld":               "The app requires Glutter {version}; Soft builds iOS apps with Glutter {minimum} or newer.",
	"IOSToolUnknown":              "{module} does not require Glutter, and Soft builds only Glutter apps for iOS.",
	"IOSToolVersionInvalid":       "The app requires Glutter at {version}, which is not a version Soft gives to go run.",
	"IOSWorkFailed":               "The work folder of the iOS build cannot be made in {dir}: {cause}.",
	"IOSModuleTooLarge":           "The module is too large to be built for iOS: it holds more than {max} bytes.",
	"IOSModuleLink":               "The module holds {path}, a link or a special file, which an iOS build does not copy.",
	"IOSIconWriteFailed":          "The app's icon cannot be written for the build: {cause}.",
	"IOSBuildNoApp":               "glutter-ios ended without writing the app {app}.",
	"IOSBuildNoTeam":              "A build for an iPhone or iPad needs a developer team, and {team} is not one.",
	"IOSPlistTooLarge":            "A property list of {bytes} bytes is larger than Soft reads ({limit}).",
	"IOSPlistSyntax":              "A property list ends in something that is not XML: {cause}.",
	"IOSPlistSyntaxToken":         "A property list is not XML Soft reads: {cause}.",
	"IOSPlistSyntaxText":          "A text of a property list is not XML Soft reads: {cause}.",
	"IOSPlistNotPlist":            "The document is not a property list.",
	"IOSPlistTrailing":            "A property list holds more than one value.",
	"IOSPlistTrailingElement":     "A property list is followed by the element {element}.",
	"IOSPlistTextStray":           "A property list is followed by text.",
	"IOSPlistTextBetween":         "A property list has text between its elements.",
	"IOSPlistTooDeep":             "A property list nests deeper than Soft reads ({limit}).",
	"IOSPlistTooMany":             "A property list has more values than Soft reads ({limit}).",
	"IOSPlistElement":             "A property list has the element {element}, which property lists do not have.",
	"IOSPlistKeyMissing":          "A value of a dict of a property list has no key.",
	"IOSPlistDictValueMissing":    "The key {key} of a property list has no value.",
	"IOSPlistValueMissing":        "The property list holds no value.",
	"IOSPlistValueInvalid":        "A {kind} of a property list is not one: {cause}.",
	"IOSPlistBoolNotEmpty":        "A true or false of a property list holds the element {element}.",
	"IOSPlistTextNotSimple":       "A text of a property list holds the element {element}.",
	"SigningKeyExists":            "An Android signing key is stored already. Importing another one needs --replace: the apps signed with the stored key can then only be removed and installed again, which loses their data on the phone.",
	"SigningKeyFileExists":        "{path} is there already; Soft does not write over it. Name a new file.",
	"SigningKeyExportFailed":      "The signing key cannot be written to {path}: {cause}.",
	"SigningKeyWriteFailed":       "The signing key cannot be written to {path}: {cause}.",
	"SigningKeyExportPathInvalid": "The file of the key must be an absolute path, not {path}.",
	"SigningKeyImportPathInvalid": "The file of the key must be an absolute path, not {path}.",
	"GoModFileDirInvalid":         "The module's folder {dir} is not an absolute path.",
	"GoModFileStartFailed":        "The Go command ({path}) cannot be started: {cause}.",
	"GoModFileFailed":             "The Go command cannot read the go.mod in {dir}.",
	"GoModFileAnswerInvalid":      "The Go command answered something Soft cannot read about the go.mod in {dir}.",
	"GoModFileCancelled":          "Reading the go.mod was cancelled.",
	"GoDepsArgInvalid":            "The package {package} is not one Soft gives to the Go command.",
	"GoDepsStartFailed":           "The Go command ({path}) cannot be started: {cause}.",
	"GoDepsFailed":                "The Go command cannot list what {package} compiles for Android.",
	"GoDepsAnswerInvalid":         "The Go command answered something Soft cannot read about {package}.",
	"GoDepsCancelled":             "Listing what {package} compiles was cancelled.",
	"GoRunToolInvalid":            "Soft runs no program with go run but the Android and iOS tools, not {tool}.",
	"GoRunToolArgInvalid":         "The version {version} or the arguments of the tool are not ones Soft gives.",
	"GoRunToolStartFailed":        "The Go command ({path}) cannot be started: {cause}.",
	"GoRunToolFailed":             "{tool} {version} failed.",
	"GoRunToolCancelled":          "The build was cancelled.",
	"LaunchTerminalInvalid":       "The terminal of the setting terminal.command cannot start with -.",
	"LaunchTerminalStartFailed":   "The terminal {terminal} cannot be started.",
	"LaunchTerminalPathRelative":  "The terminal {terminal} of the setting terminal.command is not in PATH; give its full path.",
	"InstallNothingToPick":        "{module} {version} has no program to install.",
	"InstallPickNeeded":           "{module} has several programs: {choices}. Name the ones to install with --app, or give --all.",
	"InstallNothingPicked":        "Nothing was picked, so nothing was installed.",
	"InstallPickInvalid":          "Soft was asked for a program that {module} does not have.",
	"GoPackagesDirInvalid":        "Soft cannot list the programs of a module that is not in a folder of its own.",
	"GoPackagesStartFailed":       "The Go command cannot be started to list the programs of a module.",
	"GoPackagesFailed":            "The Go command cannot list the programs of the module.",
	"GoPackagesAnswerInvalid":     "The Go command listed the programs of the module in a way Soft cannot read.",
	"GoPackagesCancelled":         "Listing the programs of the module was cancelled.",
	"ReviewDeclined":              "Nothing was sent.",
	"TUIQuestionCancelled":        "The question was cancelled, so nothing was sent.",
	"TUIAndroidQuestionCancelled": "The question was cancelled, so nothing was built.",
	"TUIPickCancelled":            "The question which programs to install went away with its install.",
	"GUIQuestionCancelled":        "The question was cancelled, so nothing was sent.",
	"GUIAndroidQuestionCancelled": "The question was cancelled, so nothing was built.",
	"GUIPickCancelled":            "The question which programs to install went away with its install.",
	"AboutDeclined":               "Nothing was sent.",
	"ReviewNothingToSend":         "Nothing of the source of {program} can be sent: it has no text file Soft sends.",
	"AboutNothingToSend":          "Nothing of the source of {program} can be sent: it has no text file Soft sends.",
	"ReviewAnswerInvalid":         "Claude's review is not in the form Soft asked for, so it was not kept.",
	"AboutAnswerInvalid":          "Claude's answer about the program is not in the form Soft asked for, so it was not kept.",
	"ReviewSeverityInvalid":       "Claude's review is not in the form Soft asked for, so it was not kept.",
	"ReviewProgramNotInstalled":   "No program named {program} is installed by Soft.",
	"ReviewModulePattern":         "A review or about is of one module, such as github.com/someone/app, not of a pattern with /....",
	"ReviewEncodeFailed":          "The report of {program} cannot be written down: {cause}.",
	"ReportUnreadable":            "A kept report of {module} cannot be read: {cause}. Ask again to replace it.",
	"ReportKindUnknown":           "A kept report of {module} is not what it says it is. Ask again to replace it.",
	"ReportTooLarge":              "The kept report of {module} is larger than any report Soft keeps; ask for a new one.",
	"ReportInvalid":               "The kept report of {module} is not in the form Soft keeps; ask for a new one.",

	// What is sent of a module.
	"SourceDirInvalid":    "The module's source {dir} cannot be read: it is not a folder.",
	"SourceCancelled":     "Choosing what to send was cancelled.",
	"SourceReadCancelled": "Choosing what to send was cancelled.",
	"SourceWalkFailed":    "The module's source {dir} cannot be read: {cause}.",
	"SourceReadFailed":    "The file {file} of the module's source cannot be read: {cause}.",

	// The Claude API.
	"ClaudeNoKey":            "No Claude API key was given to the request.",
	"ClaudeNoModel":          "No Claude model was given to the request.",
	"ClaudeCancelled":        "The question to Claude was cancelled.",
	"ClaudeKeyRefused":       "The Claude API refused the key. Store a valid key with: soft key set.",
	"ClaudeForbidden":        "The Claude API does not allow this key to use {model}.",
	"ClaudeModelUnknown":     "The Claude API does not know the model {model}. Choose another one: soft settings llm.model.",
	"ClaudeRequestRefused":   "The Claude API refused the question ({status}). It answered: {answer}.",
	"ClaudeTooLarge":         "The question is too large for the Claude API.",
	"ClaudeRateLimited":      "The Claude API says too many questions were asked. Try again in a while.",
	"ClaudeOverloaded":       "The Claude API is overloaded right now. Try again in a while.",
	"ClaudeServerFailed":     "The Claude API failed ({status}). Try again in a while.",
	"ClaudeNetworkFailed":    "The Claude API cannot be reached: {cause}.",
	"ClaudeRefused":          "Claude declined to answer ({category}). It said: {explanation}.",
	"ClaudeAnswerCut":        "Claude's answer was cut at its length limit, so it cannot be read.",
	"ClaudeContextExceeded":  "The question is larger than {model} takes.",
	"ClaudePausedTooOften":   "Claude's answer paused more often than Soft continues it. Try again.",
	"ClaudeAnswerInvalid":    "Claude's answer is not in the form Soft asked for: {cause}.",
	"ClaudeAnswerTrailing":   "Claude's answer holds more than the one answer Soft asked for.",
	"ClaudeAnswerTooLong":    "Claude's answer is longer than any answer Soft reads.",
	"ClaudeAnswerNotJSON":    "Claude's answer is not in the form Soft asked for.",
	"ClaudeAnswerUnexpected": "Claude's answer stopped for a reason Soft does not know ({stopReason}).",
	"ClaudeStreamInvalid":    "Claude's answer arrived in a form Soft cannot read: {cause}.",

	// Settings.
	"SettingUnknown":     "There is no setting {key}.",
	"SettingInvalid":     "That value does not fit the setting {key}.",
	"SettingTextUnknown": "There is no setting {key}. Run soft settings to see them.",
	"SettingTextInvalid": "The setting {key} takes {want}, not {value}.",

	// The database.
	"StoreOpenCancelled":             "Soft's database was not opened: it was cancelled.",
	"StoreStatFailed":                "Soft's database {path} cannot be looked at: {cause}.",
	"StoreCreateFailed":              "Soft's database {path} cannot be made: {cause}.",
	"StoreDriverFailed":              "Soft's database {path} cannot be opened: {cause}.",
	"StoreOpenFailed":                "{path} is not a database Soft can read: {cause}. Soft does not replace it by itself.",
	"StoreTablesReadFailed":          "Soft's database {path} cannot be read: {cause}.",
	"StoreVersionUnsupported":        "Soft's database {path} was written by a newer Soft (schema {version}). Use that Soft.",
	"StoreSchemaUnknown":             "{path} is a database with tables that are not Soft's. Soft does not touch it.",
	"StoreSchemaFailed":              "Soft's database {path} cannot be set up: {cause}.",
	"StoreBusy":                      "Soft's database {path} is busy with another Soft. Try again in a moment.",
	"StoreBeginFailed":               "Soft's database {path} cannot be changed: {cause}.",
	"StoreCommitFailed":              "A change of Soft's database {path} cannot be saved: {cause}.",
	"StoreProgramsFailed":            "The list of programs cannot be read from {path}: {cause}.",
	"StoreProgramsReadFailed":        "The list of programs cannot be read from {path}: {cause}.",
	"StoreFilesFailed":               "The menu files of the programs cannot be read from {path}: {cause}.",
	"StoreFilesScanFailed":           "The menu files of the programs cannot be read from {path}: {cause}.",
	"StoreFilesReadFailed":           "The menu files of the programs cannot be read from {path}: {cause}.",
	"StoreRowInvalid":                "A program in Soft's database {path} cannot be read: {cause}.",
	"StoreGetFailed":                 "The program {program} cannot be read from {path}: {cause}.",
	"StoreProgramInvalid":            "The program {program} lacks what the list needs.",
	"StorePutFailed":                 "{program} cannot be put into the list in {path}: {cause}.",
	"StorePutFilesFailed":            "The menu files of {program} cannot be put into the list in {path}: {cause}.",
	"StoreDeleteFailed":              "{program} cannot be taken off the list in {path}: {cause}.",
	"StoreCheckedFailed":             "What the check found for {program} cannot be saved in {path}: {cause}.",
	"StoreSettingsFailed":            "The settings cannot be read from {path}: {cause}.",
	"StoreSettingsScanFailed":        "The settings cannot be read from {path}: {cause}.",
	"StoreSettingsReadFailed":        "The settings cannot be read from {path}: {cause}.",
	"StoreSettingKeyInvalid":         "A setting needs a key.",
	"StoreSetSettingFailed":          "The setting {key} cannot be saved in {path}: {cause}.",
	"StoreCloseFailed":               "Soft's database {path} cannot be closed: {cause}.",
	"StoreMigrateFailed":             "Soft's database {path} cannot be brought to this version of Soft: {cause}. Nothing in it was changed.",
	"StoreReportInvalid":             "A report of {program} is not whole and was not kept.",
	"StorePutReportFailed":           "The report of {program} cannot be kept in Soft's database {path}: {cause}.",
	"StoreReportsFailed":             "The reports of {program} cannot be read from Soft's database {path}: {cause}.",
	"StoreReportRowInvalid":          "A report of {program} in Soft's database {path} cannot be read: {cause}.",
	"StoreReportsReadFailed":         "The reports of {program} cannot be read from Soft's database {path}: {cause}.",
	"StoreFilesClearFailed":          "The menu files of {program} cannot be written into Soft's database {path}: {cause}.",
	"StoreAndroidAppInvalid":         "The app {appID} of the phone {device} lacks what the phone's list needs.",
	"StorePutAndroidAppFailed":       "The app {appID} cannot be put into the list of the phone {device} in {path}: {cause}.",
	"StoreRemoveAndroidAppIDInvalid": "Taking an app off a phone's list needs the phone and the app's ID.",
	"StoreRemoveAndroidAppFailed":    "The app {appID} cannot be taken off the list of the phone {device} in {path}: {cause}.",
	"StoreAndroidAppsFailed":         "The list of the phone {device} cannot be read from {path}: {cause}.",
	"StoreAndroidAppRowInvalid":      "An app of the phone {device} in Soft's database {path} cannot be read: {cause}.",
	"StoreAndroidAppsReadFailed":     "The list of the phone {device} cannot be read from {path}: {cause}.",
	"StoreProfileInvalid":            "A GitHub profile needs a login of at most 100 characters.",
	"StoreProfileDouble":             "The profile {login} is in the list already.",
	"StoreClearProfilesFailed":       "The list of profiles in Soft's database {path} cannot be changed: {cause}.",
	"StorePutProfileFailed":          "The profile {login} cannot be saved in Soft's database {path}: {cause}.",
	"StoreProfilesFailed":            "The list of profiles cannot be read from {path}: {cause}.",
	"StoreProfileRowInvalid":         "A profile in Soft's database {path} cannot be read: {cause}.",
	"StoreProfilesReadFailed":        "The list of profiles cannot be read from {path}: {cause}.",
	"StoreAndroidDevicesFailed":      "The phones Soft installed apps on cannot be read from {path}: {cause}.",
	"StoreAndroidDeviceRowInvalid":   "A phone in Soft's database {path} cannot be read: {cause}.",
	"StoreAndroidDevicesReadFailed":  "The phones Soft installed apps on cannot be read from {path}: {cause}.",
	"StoreAndroidCheckedAppInvalid":  "A check of an app of a phone needs the phone and the app's ID.",
	"StoreAndroidCheckedFailed":      "What the check found for {appID} on the phone {device} cannot be saved in {path}: {cause}.",
	"StoreIOSAppInvalid":             "The app {appID} of the iOS device {device} lacks what the device's list needs.",
	"StorePutIOSAppFailed":           "The app {appID} cannot be put into the list of the iOS device {device} in {path}: {cause}.",
	"StoreRemoveIOSAppIDInvalid":     "Taking an app off an iOS device's list needs the device and the app's ID.",
	"StoreRemoveIOSAppFailed":        "The app {appID} cannot be taken off the list of the iOS device {device} in {path}: {cause}.",
	"StoreIOSAppsFailed":             "The list of the iOS device {device} cannot be read from {path}: {cause}.",
	"StoreIOSAppRowInvalid":          "An app of the iOS device {device} in Soft's database {path} cannot be read: {cause}.",
	"StoreIOSAppsReadFailed":         "The list of the iOS device {device} cannot be read from {path}: {cause}.",
	"StoreIOSDevicesFailed":          "The iOS devices Soft installed apps on cannot be read from {path}: {cause}.",
	"StoreIOSDeviceRowInvalid":       "An iOS device in Soft's database {path} cannot be read: {cause}.",
	"StoreIOSDevicesReadFailed":      "The iOS devices Soft installed apps on cannot be read from {path}: {cause}.",
	"StoreIOSCheckedAppInvalid":      "A check of an app of an iOS device needs the device and the app's ID.",
	"StoreIOSCheckedFailed":          "What the check found for {appID} on the iOS device {device} cannot be saved in {path}: {cause}.",

	// Folders, files, the lock and the log.
	"StorageDirNotAbsolute":     "A folder given by a flag or a SOFT_ variable must be an absolute path, not {dir}.",
	"StorageHomeUnknown":        "HOME is not set, so Soft does not know where to keep its files. Use --state-dir and --data-dir.",
	"StorageEnsureCancelled":    "Soft's folders were not made: it was cancelled.",
	"StorageDirCreateFailed":    "The folder {dir} cannot be made: {cause}.",
	"StorageWriteCancelled":     "{path} was not written: it was cancelled.",
	"StorageWriteCreateFailed":  "{path} cannot be written: {cause}.",
	"StorageWriteFailed":        "{path} cannot be written: {cause}.",
	"StorageWriteChmodFailed":   "The rights of {path} cannot be set: {cause}.",
	"StorageWriteSyncFailed":    "{path} cannot be written to the disk: {cause}.",
	"StorageWriteCloseFailed":   "{path} cannot be written: {cause}.",
	"StorageWriteRenameFailed":  "{path} cannot be put in place: {cause}.",
	"StorageWriteDirSyncFailed": "{path} was written, but its folder cannot be written to the disk: {cause}.",
	"StorageReadCancelled":      "{path} was not read: it was cancelled.",
	"StorageFileNotExist":       "{path} does not exist.",
	"StorageFileOpenFailed":     "{path} cannot be opened: {cause}.",
	"StorageFileReadFailed":     "{path} cannot be read: {cause}.",
	"FileTooLarge":              "{path} is larger than Soft reads ({maxBytes} bytes).",
	"StorageLockCancelled":      "The lock was not taken: it was cancelled.",
	"StorageLockOpenFailed":     "The lock {path} cannot be opened: {cause}.",
	"StorageLockFailed":         "The lock {path} cannot be taken: {cause}.",
	"Locked":                    "Another Soft is changing the programs ({program}, process {pid}). Wait for it to finish.",
	"StorageLockWriteFailed":    "The lock {path} cannot be written: {cause}.",
	"StorageLockReleaseFailed":  "The lock {path} cannot be released: {cause}.",
	"StorageLockCloseFailed":    "The lock {path} cannot be closed: {cause}.",
	"LogOpenCancelled":          "The log was not opened: it was cancelled.",
	"LogOpenFailed":             "The log {path} cannot be opened: {cause}.",
	"LogWriteAfterClose":        "The log {path} is closed.",
	"LogReopenFailed":           "The log {path} cannot be opened again: {cause}.",
	"LogWriteFailed":            "The log {path} cannot be written: {cause}.",
	"LogRotateFailed":           "The full log {path} cannot be moved aside: {cause}.",
	"LogCloseFailed":            "The log {path} cannot be closed: {cause}.",
}

// fileTags are the Tags of the readers of a module's soft.toml and .desktop file, whose own
// message already says what is wrong; their sentence adds the file and the line.
var fileTags = map[string]string{
	"Toml":        "The module's soft.toml cannot be read, line {line}: {message}.",
	"DesktopFile": "The module's .desktop file cannot be read, line {line}: {message}.",
}

// Message turns an error into the sentence a program shows (docs/SPEC.md §13). A nil error gives
// "". An error with a sentence in the table gives that sentence with its placeholders filled in;
// any other gives its own text, made safe and cut short. A failed Go command's sentence is
// followed by the last lines it printed. Several joined errors give a sentence each, one per line.
func Message(err error) string {
	if err == nil {
		return ""
	}
	all := errors.All(err)
	if len(all) == 0 {
		return sanitize.Display(err.Error(), maxMessageText)
	}
	lines := make([]string, 0, len(all))
	for _, e := range all {
		lines = append(lines, sentence(e))
	}
	return strings.Join(lines, "\n")
}

// sentence is the sentence of one error.
func sentence(appErr *errors.Error) string {
	text, ok := messages[appErr.Tag]
	if !ok {
		for prefix, t := range fileTags {
			if strings.HasPrefix(appErr.Tag, prefix) {
				text, ok = t, true
			}
		}
	}
	if !ok {
		return sanitize.Display(appErr.Message, maxMessageText)
	}
	out := fill(text, appErr)
	if tail, ok := appErr.Metadata["output"].(string); ok && tail != "" {
		lines := strings.Split(strings.TrimRight(tail, "\n"), "\n")
		if len(lines) > outputLines {
			lines = lines[len(lines)-outputLines:]
		}
		for _, l := range lines {
			out += "\n  " + sanitize.Display(l, maxMessageText)
		}
	}
	return out
}

// fill puts the values of the error into the placeholders of a sentence. A key the error does
// not have gives "?", so that a mistake shows in a test and does not hide the rest.
func fill(sentence string, appErr *errors.Error) string {
	var out strings.Builder
	for {
		open := strings.IndexByte(sentence, '{')
		if open < 0 {
			break
		}
		end := strings.IndexByte(sentence[open:], '}')
		if end < 0 {
			break
		}
		out.WriteString(sentence[:open])
		out.WriteString(placeholder(sentence[open+1:open+end], appErr))
		sentence = sentence[open+end+1:]
	}
	out.WriteString(sentence)
	return out.String()
}

// placeholder returns the value of one placeholder, made safe.
func placeholder(key string, appErr *errors.Error) string {
	var value string
	switch key {
	case "cause":
		if appErr.OriginalErr != nil {
			value = appErr.OriginalErr.Error()
		}
	case "message":
		value = appErr.Message
	default:
		v, ok := appErr.Metadata[key]
		if !ok {
			return "?"
		}
		value = fmt.Sprint(v)
	}
	return sanitize.Display(value, maxMessageValue)
}
