package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/binfo"
	"github.com/rm4n0s/soft/internal/core/desktop"
	"github.com/rm4n0s/soft/internal/core/gotool"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/keyring"
	"github.com/rm4n0s/soft/internal/core/launch"
	"github.com/rm4n0s/soft/internal/core/logging"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The Tags of the errors of opening and of the folders.
const (
	TagOpenCancelled = "AppOpenCancelled"
	TagBinDirUnknown = "AppBinDirUnknown"
)

// GoTool is what the application asks of the Go command (gotool.Tool); tests give a fake.
type GoTool interface {
	// Env runs go env.
	Env(ctx context.Context) (gotool.GoEnv, error)
	// Install runs go install with GOBIN set to binDir.
	Install(ctx context.Context, arg, binDir string, out gotool.Output) error
	// Resolve asks what a version query of a module means now.
	Resolve(ctx context.Context, module, query string, out gotool.Output) (gotool.Version, error)
	// Download returns the folder of a module version's source.
	Download(ctx context.Context, module, version string, out gotool.Output) (string, error)
	// Packages lists the packages of the module whose source is in dir.
	Packages(ctx context.Context, dir string, out gotool.Output) ([]gotool.Package, error)
	// ModFile reads the go.mod of the module whose source is in dir.
	ModFile(ctx context.Context, dir string, out gotool.Output) (gotool.ModFile, error)
	// Deps lists the packages a build of pkg compiles, with the variables of env.
	Deps(ctx context.Context, dir, pkg string, env storage.Env, out gotool.Output) ([]gotool.DepPackage, error)
	// RunTool runs one of the Android tools in dir.
	RunTool(ctx context.Context, dir, tool, version string, env storage.Env, args []string, out gotool.Output) error
	// WithEnv returns the same Go command run with vars added to its environment.
	WithEnv(vars storage.Env) GoTool
}

// realGo is the Go command, run for real.
type realGo struct{ gotool.Tool }

// WithEnv returns the same Go command run with vars added to its environment.
func (r realGo) WithEnv(vars storage.Env) GoTool { return realGo{r.Tool.WithEnv(vars)} }

// Keyring is where the API key is kept (keyring.Keyring); tests give a fake.
type Keyring interface {
	// Status says whether a key is stored, without reading it.
	Status(ctx context.Context) (bool, error)
	// Get returns the stored key.
	Get(ctx context.Context) (string, error)
	// Set stores a key, replacing the one before.
	Set(ctx context.Context, key string) error
	// Remove removes the stored key and says whether there was one.
	Remove(ctx context.Context) (bool, error)
}

// Options are what Open needs.
type Options struct {
	// Program is the name of the program that opens the application: "soft", "tsoft" or
	// "gsoft". The lock and the log say it.
	Program string
	// Env is the environment; the application reads no other.
	Env storage.Env
	// Dirs are the folders given by flags; empty ones follow the variables and the rules.
	Dirs storage.Options
	// GoPath is the --go flag; empty to follow SOFT_GO and PATH.
	GoPath string
	// Now gives the time; time.Now when nil.
	Now func() time.Time
	// Logger is the log; when nil, the log file of the state folder is opened at LogLevel.
	Logger *slog.Logger
	// LogLevel is the level of the log file.
	LogLevel slog.Level
	// Go is the Go command; when nil, it is found (Find) and run for real. For tests.
	Go GoTool
	// Desktop writes menu entries; desktop.New when nil. For tests.
	Desktop desktop.Desktop
	// Keyring keeps the API key; the Secret Service of the environment's session bus when nil.
	// For tests.
	Keyring Keyring
	// ClaudeURL is the address of the Claude API; claude.DefaultBaseURL when empty. For tests,
	// which give a fake on 127.0.0.1.
	ClaudeURL string
	// ReadInfo reads a built program's build information; binfo.Read when nil. For tests.
	ReadInfo func(ctx context.Context, path string) (binfo.Info, error)
	// CheckTimeout bounds each question of a check; 60 seconds when zero (docs/SPEC.md §12.2).
	CheckTimeout time.Duration
	// Executable is the running program's path; os.Executable when empty. For tests.
	Executable string
	// Launcher starts installed programs; launch.New over Env when nil. For tests.
	Launcher Launcher
	// GitHubKeyring keeps the GitHub token; the Secret Service's item of it when nil.
	GitHubKeyring Keyring
	// GitHubAPI and GitHubRaw are the addresses of GitHub's API and raw files; GitHub's own
	// when empty. For tests, a fake server's.
	GitHubAPI, GitHubRaw string
	// AndroidSDK is the Android SDK's folder (--android-sdk); SOFT_ANDROID_SDK, ANDROID_HOME,
	// ANDROID_SDK_ROOT or Android Studio's folder when empty (docs/SPEC.md §5.1).
	AndroidSDK string
	// AndroidRunner runs the Android SDK's programs; android.Exec over Env when nil. For tests,
	// androidtest's fake.
	AndroidRunner android.Runner
	// SigningKeyring keeps the Android signing key; the Secret Service's item of it when nil.
	SigningKeyring Keyring
	// IOSRunner runs Xcode's programs; ios.Exec over Env when nil. For tests, iostest's fake.
	IOSRunner ios.Runner
	// ProfileKeyring returns where the token of a GitHub profile is kept; the Secret Service's
	// item of it when nil (docs/SPEC.md §22.4).
	ProfileKeyring func(login string) Keyring
}

// App is the application behind the three programs. Its methods are safe for concurrent use;
// operations that change something take the lock of the state folder (docs/SPEC.md §5.4).
type App struct {
	program string
	env     storage.Env
	goPath  string
	now     func() time.Time
	log     *slog.Logger
	logFile io.Closer
	desktop desktop.Desktop
	keyring Keyring
	// claudeURL is the address of the Claude API, empty for the real one.
	claudeURL string
	readInfo  func(ctx context.Context, path string) (binfo.Info, error)
	store     *store.Store
	timeout   time.Duration
	// executable is the running program's path, when the options gave it.
	executable string
	launcher   Launcher
	// githubKeyring keeps the GitHub token; githubAPI and githubRaw are GitHub's addresses,
	// empty for the real ones.
	githubKeyring        Keyring
	githubAPI, githubRaw string
	// androidSDK is --android-sdk; androidRunner runs the SDK's programs; signingKeyring keeps
	// the Android signing key.
	androidSDK     string
	androidRunner  android.Runner
	signingKeyring Keyring
	// iosRunner runs Xcode's programs.
	iosRunner ios.Runner
	// profileKeyring returns where the token of a GitHub profile is kept.
	profileKeyring func(login string) Keyring

	mu   sync.Mutex
	dirs storage.Dirs
	tool GoTool
}

// Open resolves the folders, makes the state folder, opens the log and the database. The Go
// command and the programs folder are found when an operation first needs them, so that a list
// works without Go.
func Open(ctx context.Context, opts Options) (*App, error) {
	if err := ctx.Err(); err != nil {
		return nil, errors.NewErr(TagOpenCancelled, err)
	}
	dirs, err := storage.Resolve(opts.Dirs, opts.Env)
	if err != nil {
		return nil, err
	}
	if err := dirs.Ensure(ctx); err != nil {
		return nil, err
	}
	a := &App{
		program: opts.Program, env: opts.Env, goPath: opts.GoPath, now: opts.Now, log: opts.Logger,
		desktop: opts.Desktop, keyring: opts.Keyring, claudeURL: opts.ClaudeURL, readInfo: opts.ReadInfo, dirs: dirs, tool: opts.Go, timeout: opts.CheckTimeout,
		executable: opts.Executable, launcher: opts.Launcher,
		githubKeyring: opts.GitHubKeyring, githubAPI: opts.GitHubAPI, githubRaw: opts.GitHubRaw,
		androidSDK: opts.AndroidSDK, androidRunner: opts.AndroidRunner, signingKeyring: opts.SigningKeyring,
		iosRunner: opts.IOSRunner, profileKeyring: opts.ProfileKeyring,
	}
	if a.profileKeyring == nil {
		env := opts.Env
		a.profileKeyring = func(login string) Keyring { return keyring.New(env).For(keyring.GitHubProfileToken(login)) }
	}
	if a.androidRunner == nil {
		a.androidRunner = android.Exec{Environ: opts.Env}
	}
	if a.iosRunner == nil {
		a.iosRunner = ios.Exec{Environ: opts.Env}
	}
	if a.signingKeyring == nil {
		a.signingKeyring = keyring.New(opts.Env).For(keyring.AndroidSigning)
	}
	if a.launcher == nil {
		a.launcher = launch.New(opts.Env)
	}
	if a.timeout == 0 {
		a.timeout = defaultCheckTimeout
	}
	if a.now == nil {
		a.now = time.Now
	}
	if a.desktop == nil {
		a.desktop = desktop.New(dirs)
	}
	if a.keyring == nil {
		a.keyring = keyring.New(opts.Env)
	}
	if a.githubKeyring == nil {
		a.githubKeyring = keyring.New(opts.Env).For(keyring.GitHubToken)
	}
	if a.readInfo == nil {
		a.readInfo = binfo.Read
	}
	if a.log == nil {
		logger, closer, err := logging.Open(ctx, dirs.LogFile(), opts.LogLevel)
		if err != nil {
			return nil, err
		}
		a.log, a.logFile = logger, closer
	}
	a.store, err = store.Open(ctx, dirs)
	if err != nil {
		a.closeLog()
		return nil, err
	}
	a.log.Debug("opened", "program", a.program, "state", dirs.State, "data", dirs.Data)
	return a, nil
}

// closeLog closes the log file, when the application opened one. Its error is lost: it is
// called on the way out of a failure that matters more.
func (a *App) closeLog() {
	if a.logFile != nil {
		_ = a.logFile.Close()
	}
}

// Close closes the database and the log.
func (a *App) Close() error {
	storeErr := a.store.Close()
	var logErr error
	if a.logFile != nil {
		logErr = a.logFile.Close()
	}
	if storeErr != nil {
		return storeErr
	}
	return logErr
}

// Logger returns the application's log, for the UIs to log into the same file.
func (a *App) Logger() *slog.Logger {
	return a.log
}

// Dirs returns the folders. The programs folder is empty until an operation found it.
func (a *App) Dirs() storage.Dirs {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dirs
}

// goTool returns the Go command, finding it the first time. When a GitHub profile has a token,
// the command gets GOPRIVATE: the user's own patterns, then github.com/<login>/* of each such
// profile, so that their modules are fetched from their repositories with the user's own git
// access and their names go to no proxy or checksum database (docs/SPEC.md §22.4).
func (a *App) goTool(ctx context.Context) (GoTool, error) {
	tool, err := a.baseTool()
	if err != nil {
		return nil, err
	}
	profiles, err := a.store.Profiles(ctx)
	if err != nil {
		return nil, err
	}
	var patterns []string
	for _, p := range profiles {
		if p.Token {
			patterns = append(patterns, "github.com/"+strings.ToLower(p.Login)+"/*")
		}
	}
	if len(patterns) == 0 {
		return tool, nil
	}
	env, err := tool.Env(ctx)
	if err != nil {
		return nil, err
	}
	if own := strings.Trim(env.GOPRIVATE, ","); own != "" {
		patterns = append([]string{own}, patterns...)
	}
	return tool.WithEnv(storage.Env{"GOPRIVATE": strings.Join(patterns, ",")}), nil
}

// baseTool returns the Go command as the user's environment runs it, finding it the first time.
func (a *App) baseTool() (GoTool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tool != nil {
		return a.tool, nil
	}
	path, err := gotool.Find(a.goPath, a.env)
	if err != nil {
		return nil, err
	}
	a.tool = realGo{gotool.Tool{Path: path, WorkDir: a.dirs.WorkDir(), Environ: a.env}}
	return a.tool, nil
}

// ProgramsDir returns the folder programs are installed into: the flag or variable that names
// it, else what the Go command says (docs/SPEC.md §5).
func (a *App) ProgramsDir(ctx context.Context) (string, error) {
	return a.binDir(ctx)
}

// binDir returns the programs folder, asking the Go command the first time when no flag or
// variable gave it.
func (a *App) binDir(ctx context.Context) (string, error) {
	a.mu.Lock()
	dir := a.dirs.Bin
	a.mu.Unlock()
	if dir != "" {
		return dir, nil
	}
	tool, err := a.baseTool()
	if err != nil {
		return "", err
	}
	env, err := tool.Env(ctx)
	if err != nil {
		return "", err
	}
	dir = env.BinDir()
	if !filepath.IsAbs(dir) {
		return "", errors.New(TagBinDirUnknown, "the Go command does not say where go install puts programs; use --bin-dir", "dir", dir)
	}
	dir = filepath.Clean(dir)
	a.mu.Lock()
	a.dirs.Bin = dir
	a.mu.Unlock()
	return dir, nil
}

// Program is an installed program as the UIs show it.
type Program struct {
	store.Program
	// Missing says that the program's file is gone.
	Missing bool
}

// Programs reads the list of installed programs from the database: another Soft may have
// changed it.
func (a *App) Programs(ctx context.Context) ([]Program, error) {
	list, err := a.store.Programs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Program, 0, len(list))
	for _, p := range list {
		_, statErr := os.Stat(p.Path)
		out = append(out, Program{Program: p, Missing: os.IsNotExist(statErr)})
	}
	return out, nil
}

// lock takes the lock of the state folder for an operation that changes something.
func (a *App) lock(ctx context.Context) (*storage.Lock, error) {
	return storage.Acquire(ctx, a.Dirs(), a.program)
}

// unlock releases the lock; its failure is logged, because the operation's own result matters
// more and the lock is dropped by the operating system at the latest when the process ends.
func (a *App) unlock(l *storage.Lock) {
	if err := l.Release(); err != nil {
		a.log.Warn("the lock could not be released", "err", err)
	}
}
