// Command soft is Soft's command line: it installs, updates and removes applications written
// in Go, and puts desktop applications into the desktop's menu (docs/SPEC.md §14).
package main

import (
	"context"
	"flag"

	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/store"
)

const (
	// program is the name of this program, as its messages say it.
	program = "soft"
	// tagCommandMissing is the error of a command line without a command.
	tagCommandMissing = "SoftCommandMissing"
	// tagCommandUnknown is the error of a command that soft does not have.
	tagCommandUnknown = "SoftCommandUnknown"
	// tagArgumentCount is the error of a command given too few or too many arguments.
	tagArgumentCount   = "SoftArgumentCount"
	tagUpdateSelfAlone = "SoftUpdateSelfAlone"
	// tagPrintFailed is the error of a result that could not be printed.
	tagPrintFailed = "SoftPrintFailed"
	// tagWarnFailed is the error of a warning or a line of output that could not be printed.
	tagWarnFailed = "SoftWarnFailed"
	// tagKeyActionUnknown is the error of soft key with something else than set or remove.
	tagKeyActionUnknown = "SoftKeyActionUnknown"
)

// application is what the commands use of the application; tests give a fake.
type application interface {
	Install(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error)
	Check(ctx context.Context, names []string, progress app.Progress) ([]app.CheckResult, error)
	Update(ctx context.Context, names []string, progress app.Progress) ([]app.UpdateResult, error)
	UpdateSoft(ctx context.Context, progress app.Progress) ([]app.UpdateResult, error)
	Remove(ctx context.Context, names []string, progress app.Progress) ([]string, error)
	Programs(ctx context.Context) ([]app.Program, error)
	Settings(ctx context.Context) (settings.Snapshot, error)
	Set(ctx context.Context, key string, value any) error
	KeyStatus(ctx context.Context) (bool, error)
	SetKey(ctx context.Context, key string) error
	RemoveKey(ctx context.Context) (bool, error)
	Review(ctx context.Context, name string, confirm app.Confirm, progress app.Progress) (app.Report, error)
	About(ctx context.Context, name string, confirm app.Confirm, progress app.Progress) (app.Report, error)
	Reports(ctx context.Context, name string) ([]app.Report, error)
	Open(ctx context.Context, name string) (app.Opened, error)
	ReviewModule(ctx context.Context, module, version string, confirm app.Confirm, progress app.Progress) (app.Report, error)
	AboutModule(ctx context.Context, module, version string, confirm app.Confirm, progress app.Progress) (app.Report, error)
	ModuleReports(ctx context.Context, module string) ([]app.Report, error)
	FromProfiles(ctx context.Context) (app.Results, error)
	Profiles(ctx context.Context) ([]app.Profile, error)
	AddProfile(ctx context.Context, login, token string) error
	EditProfile(ctx context.Context, login string, edit app.ProfileEdit) error
	RemoveProfile(ctx context.Context, login string) error
	Search(ctx context.Context, words string, all bool, page int) (app.Results, error)
	Inspect(ctx context.Context, results []app.Result, opts ...app.InspectOpts) []app.Result
	GitHubTokenStatus(ctx context.Context) (bool, error)
	SetGitHubToken(ctx context.Context, token string) error
	RemoveGitHubToken(ctx context.Context) (bool, error)
	AndroidPhones(ctx context.Context) ([]android.Phone, error)
	AndroidApps(ctx context.Context, device string) ([]app.AndroidApp, error)
	AndroidInstall(ctx context.Context, device string, args []string, opts app.AndroidInstallOptions, progress app.Progress) ([]app.AndroidResult, error)
	AndroidCheck(ctx context.Context, device string, names []string, progress app.Progress) ([]app.CheckResult, error)
	AndroidUpdate(ctx context.Context, device string, names []string, confirm app.AndroidConfirm, progress app.Progress) ([]app.AndroidResult, error)
	AndroidRemove(ctx context.Context, device string, names []string, progress app.Progress) ([]string, error)
	AndroidOpen(ctx context.Context, device, name string) error
	SigningKeyStatus(ctx context.Context) (bool, error)
	ExportSigningKey(ctx context.Context, path string) error
	ImportSigningKey(ctx context.Context, path string, replace bool) error
	IOSDevices(ctx context.Context) ([]ios.Device, error)
	IOSApps(ctx context.Context, device string) ([]app.IOSApp, error)
	IOSInstall(ctx context.Context, device string, args []string, opts app.IOSInstallOptions, progress app.Progress) ([]app.IOSResult, error)
	IOSCheck(ctx context.Context, device string, names []string, progress app.Progress) ([]app.CheckResult, error)
	IOSUpdate(ctx context.Context, device string, names []string, confirm app.IOSConfirm, progress app.Progress) ([]app.IOSResult, error)
	IOSRemove(ctx context.Context, device string, names []string, progress app.Progress) ([]string, error)
	IOSOpen(ctx context.Context, device, name string) error
	IOSTeam(ctx context.Context) (app.IOSTeamInfo, error)
	Close() error
}

// opener opens the application with options.
type opener func(ctx context.Context, opts app.Options) (application, error)

// openApp opens the real application.
func openApp(ctx context.Context, opts app.Options) (application, error) {
	return app.Open(ctx, opts)
}

func main() {
	os.Exit(realMain(os.Args[1:], os.Environ(), newStdin(os.Stdin), os.Stdout, os.Stderr, openApp))
}

// realMain is main without os.Exit. It returns the exit status: 0 for success, 2 for a command
// line that cannot be used (the usage is printed), 1 for anything else.
func realMain(args, environ []string, in input, stdout, stderr io.Writer, open opener) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := run(ctx, args, storage.EnvFromList(environ), in, stdout, stderr, open)
	if err == nil {
		return 0
	}
	if appErr, ok := errors.FromError(err); ok && appErr.Tag == app.TagFlagsHelp {
		if _, werr := io.WriteString(stdout, usage()); werr != nil {
			return 1
		}
		return 0
	}
	if _, werr := fmt.Fprintln(stderr, program+": "+indent(app.Message(err))); werr != nil {
		return 1 // there is nowhere to tell: standard error is closed
	}
	if isUsageError(err) {
		if _, werr := io.WriteString(stderr, "\n"+usage()); werr != nil {
			return 1
		}
		return 2
	}
	return 1
}

// indent puts the lines after the first of a message under it.
func indent(message string) string {
	return strings.ReplaceAll(message, "\n", "\n"+strings.Repeat(" ", len(program)+2))
}

// isUsageError says whether err is a command line that cannot be used.
func isUsageError(err error) bool {
	if app.IsUsageError(err) {
		return true
	}
	appErr, ok := errors.FromError(err)
	return ok && (appErr.Tag == tagCommandMissing || appErr.Tag == tagCommandUnknown || appErr.Tag == tagArgumentCount || appErr.Tag == tagKeyActionUnknown ||
		appErr.Tag == tagGitHubActionUnknown || appErr.Tag == tagGitHubKeyUnknown || appErr.Tag == tagAndroidActionMissing ||
		appErr.Tag == tagAndroidActionUnknown || appErr.Tag == tagAndroidKeyActionUnknown || appErr.Tag == tagIOSActionMissing ||
		appErr.Tag == tagIOSActionUnknown)
}

// usage is the text of soft's help.
func usage() string {
	return `Usage: soft [flags] <command> [command flags] [arguments]

Commands:
  install [--no-desktop] [--app <name>]... [--all] <path>[@<version>]...
                                                    build and install a repository's programs (it
                                                    asks which; --app names them, --all takes all)
                                                    or packages, with menu entries
  update [--check] [--self] [<name>...]             install what is outdated; --check only looks;
                                                    --self updates Soft's own programs
  list [--json]                                     the installed programs
  info <name>                                       everything Soft knows of one program
  remove <name>...                                  take programs and their menu entries away
  open <name>                                       start an installed program; one without a window
                                                    opens in a terminal
  search [--all] [--json] [<words>...]              the soft-app repositories of your profiles, or
                                                    GitHub's search of soft-app repositories (--all:
                                                    all Go ones)
  profile [add [--token] <login> | edit [--login <new>] [--token | --no-token] <login> | remove <login>]
                                                    the GitHub users and organizations whose soft-app
                                                    repositories search lists; --token reads a token
                                                    that also lists their private repositories
  github key [set | remove]                         whether a GitHub token is in the keyring; set
                                                    reads one from standard input and stores it
  settings [<key> [<value>]]                        show or change the settings
  review [--yes] [--last] <name | module[@version]> send a program's or a module's source to Claude
                                                    for a review of its code; --last prints the kept
                                                    review
  about [--yes] [--last] <name | module[@version]>  ask Claude what the program or module is and who
                                                    develops it
  key [set | remove]                                whether a Claude API key is in the keyring;
                                                    set reads one from standard input and stores it
  android devices                                   the phones adb sees
  android install [--device <serial>] [--app <name>]... [--all] [--yes] <path>[@<version>]...
                                                    build an application for a phone with its own
                                                    Android tool, sign it with your key and install
                                                    it there (it asks first; --yes answers)
  android list [--device <serial>] [--json]         the apps Soft installed on a phone
  android update [--device <serial>] [--check] [--yes] [<name>...]
                                                    install the updates of a phone's apps; --check
                                                    only looks, and needs no phone
  android remove [--device <serial>] <name>...      remove apps from a phone
  android open [--device <serial>] <name>           start an app on a phone
  android key [export <file> | import [--replace] <file>]
                                                    whether the Android signing key is in the
                                                    keyring; export backs it up, import stores one
  ios devices                                       the iPhones, iPads and Simulators Xcode sees
  ios install [--device <udid|name>] [--app <name>]... [--all] [--yes] <path>[@<version>]...
                                                    build a Glutter application for an iPhone, an iPad
                                                    or a Simulator, sign it with your Apple
                                                    development team through Xcode and install it
                                                    there (it asks first; --yes answers)
  ios list [--device <udid|name>] [--json]          the apps Soft installed on a device, with the end
                                                    of their profiles
  ios update [--device <udid|name>] [--check] [--yes] [<name>...]
                                                    install the updates of a device's apps and renew
                                                    the apps whose profile ends; --check only looks,
                                                    and needs no device
  ios remove [--device <udid|name>] <name>...       remove apps from a device
  ios open [--device <udid|name>] <name>            start an app on a device
  ios team                                          the team Soft signs with, and from where
  version                                           print the version

Flags, before or after the command:
` + app.FlagsUsage() + `  -quiet
    	print no output of the Go command

` + app.FoldersUsage()
}

// cli is one run of the command line.
type cli struct {
	stdout, stderr io.Writer
	// in is standard input: the key that soft key set stores, and the answers to questions.
	in    input
	quiet bool
	// err is the first failure to print, kept so that printing stops after it.
	err error
}

// printf prints to standard output, keeping the first failure.
func (c *cli) printf(format string, args ...any) {
	if c.err != nil {
		return
	}
	if _, err := fmt.Fprintf(c.stdout, format, args...); err != nil {
		c.err = errors.NewErr(tagPrintFailed, err)
	}
}

// warnf prints to standard error, keeping the first failure.
func (c *cli) warnf(format string, args ...any) {
	if c.err != nil {
		return
	}
	if _, err := fmt.Fprintf(c.stderr, format, args...); err != nil {
		c.err = errors.NewErr(tagWarnFailed, err)
	}
}

// commandFlags are the flags of the commands; each command takes only its own.
type commandFlags struct {
	noDesktop, check, json, yes, last, all, replace bool
	// self is soft update --self.
	self bool
	// token, noToken and login are soft profile's --token, --no-token and --login.
	token, noToken bool
	login          string
	// device is --device: the serial of a phone, or the UDID or name of an iOS device.
	device string
	// apps are the --app values: programs to pick from a module, by name or id.
	apps listFlag
}

// listFlag is a flag that may be given several times.
type listFlag []string

// String is the values, for the flag package.
func (l *listFlag) String() string { return strings.Join(*l, ",") }

// Set adds a value.
func (l *listFlag) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// parseArgs parses flags anywhere among the arguments: it returns what is not a flag, in order.
// Everything after "--" is an argument.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	for i, a := range args {
		if a == "--" {
			rest = append(rest, args[i+1:]...)
			args = args[:i]
			break
		}
	}
	var positional []string
	for {
		if err := app.Parse(fs, args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
	return append(positional, rest...), nil
}

// run is the program with its arguments, environment and streams given, so that tests can call
// it.
func run(ctx context.Context, args []string, env storage.Env, in input, stdout, stderr io.Writer, open opener) error {
	var flags app.Flags
	c := &cli{stdout: stdout, stderr: stderr, in: in}
	global := app.NewFlagSet(program)
	flags.Register(global)
	global.BoolVar(&c.quiet, "quiet", false, "")
	if err := app.Parse(global, args); err != nil {
		return err
	}
	if flags.Version && global.NArg() == 0 {
		if err := flags.Finish(); err != nil {
			return err
		}
		c.printf("soft %s\n", app.Version())
		return c.err
	}
	if global.NArg() == 0 {
		if err := flags.Finish(); err != nil {
			return err
		}
		return errors.New(tagCommandMissing, "name a command, such as soft install or soft list")
	}
	command := global.Arg(0)
	var cf commandFlags
	fs := app.NewFlagSet(program + " " + command)
	flags.Register(fs)
	fs.BoolVar(&c.quiet, "quiet", c.quiet, "")
	min, max := 0, 0
	argsStart, action := 1, ""
	switch command {
	case "install":
		fs.BoolVar(&cf.noDesktop, "no-desktop", false, "")
		fs.Var(&cf.apps, "app", "")
		fs.BoolVar(&cf.all, "all", false, "")
		min, max = 1, -1
	case "update":
		fs.BoolVar(&cf.check, "check", false, "")
		fs.BoolVar(&cf.self, "self", false, "")
		max = -1
	case "list":
		fs.BoolVar(&cf.json, "json", false, "")
	case "info":
		min, max = 1, 1
	case "remove":
		min, max = 1, -1
	case "open":
		min, max = 1, 1
	case "settings":
		max = 2
	case "key":
		max = 1
	case "search":
		fs.BoolVar(&cf.all, "all", false, "")
		fs.BoolVar(&cf.json, "json", false, "")
		max = -1
	case "github":
		min, max = 1, 2
	case "profile":
		fs.BoolVar(&cf.token, "token", false, "")
		fs.BoolVar(&cf.noToken, "no-token", false, "")
		fs.StringVar(&cf.login, "login", "", "")
		max = 2
	case "review", "about":
		fs.BoolVar(&cf.yes, "yes", false, "")
		fs.BoolVar(&cf.last, "last", false, "")
		min, max = 1, 1
	case "android":
		if global.NArg() < 2 {
			return errors.New(tagAndroidActionMissing, "soft android takes an action, such as soft android devices")
		}
		action, argsStart = global.Arg(1), 2
		var err error
		if min, max, err = androidFlags(fs, action, &cf); err != nil {
			return err
		}
	case "ios":
		if global.NArg() < 2 {
			return errors.New(tagIOSActionMissing, "soft ios takes an action, such as soft ios devices")
		}
		action, argsStart = global.Arg(1), 2
		var err error
		if min, max, err = iosFlags(fs, action, &cf); err != nil {
			return err
		}
	case "version", "help":
	default:
		return errors.New(tagCommandUnknown, "there is no command "+command, "command", command)
	}
	rest, err := parseArgs(fs, global.Args()[argsStart:])
	if err != nil {
		return err
	}
	if err := flags.Finish(); err != nil {
		return err
	}
	if command == "help" {
		c.printf("%s", usage())
		return c.err
	}
	if command == "version" || flags.Version {
		c.printf("soft %s\n", app.Version())
		return c.err
	}
	if len(rest) < min || (max >= 0 && len(rest) > max) {
		return errors.New(tagArgumentCount, "soft "+command+" was given too few or too many arguments", "command", command, "count", len(rest))
	}
	if command == "key" && len(rest) == 1 && rest[0] != "set" && rest[0] != "remove" {
		return errors.New(tagKeyActionUnknown, "soft key takes set or remove", "action", rest[0])
	}
	if command == "github" && rest[0] != "key" {
		return errors.New(tagGitHubActionUnknown, "soft github takes key", "action", rest[0])
	}
	if command == "github" && len(rest) == 2 && rest[1] != "set" && rest[1] != "remove" {
		return errors.New(tagGitHubKeyUnknown, "soft github key takes set or remove", "action", rest[1])
	}
	a, err := open(ctx, flags.Options(program, env))
	if err != nil {
		return err
	}
	var runErr error
	switch command {
	case "android":
		runErr = c.android(ctx, a, cf, action, rest)
	case "ios":
		runErr = c.ios(ctx, a, cf, action, rest)
	default:
		runErr = c.command(ctx, a, command, cf, rest)
	}
	closeErr := a.Close()
	switch {
	case runErr != nil:
		return runErr
	case c.err != nil:
		return c.err
	}
	return closeErr
}

// command runs one command over the application.
func (c *cli) command(ctx context.Context, a application, command string, cf commandFlags, args []string) error {
	switch command {
	case "install":
		return c.install(ctx, a, cf, args)
	case "update":
		if cf.self && (cf.check || len(args) > 0) {
			return errors.New(tagUpdateSelfAlone, "soft update --self takes no name and no --check")
		}
		if cf.self {
			return c.updateSelf(ctx, a)
		}
		if cf.check {
			return c.check(ctx, a, args)
		}
		return c.update(ctx, a, args)
	case "list":
		return c.list(ctx, a, cf.json)
	case "info":
		return c.info(ctx, a, args[0])
	case "remove":
		return c.remove(ctx, a, args)
	case "open":
		opened, err := a.Open(ctx, args[0])
		if err != nil {
			return err
		}
		c.printf("%s\n", app.OpenWords(opened))
	case "settings":
		return c.settings(ctx, a, args)
	case "key":
		return c.key(ctx, a, args)
	case "search":
		return c.search(ctx, a, cf, args)
	case "github":
		return c.githubKey(ctx, a, args[1:])
	case "profile":
		return c.profile(ctx, a, cf, args)
	case "review":
		return c.ask(ctx, a, store.ReportReview, cf, args[0])
	case "about":
		return c.ask(ctx, a, store.ReportAbout, cf, args[0])
	}
	return nil
}

// progress prints the lines of the Go command to standard error, unless --quiet.
func (c *cli) progress(e app.Event) {
	if o, ok := e.(app.Output); ok && !c.quiet {
		c.warnf("%s\n", o.Line)
	}
}
