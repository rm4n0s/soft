package app

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/binfo"
	"github.com/rm4n0s/soft/internal/core/desktop/desktoptest"
	"github.com/rm4n0s/soft/internal/core/gotool"
	"github.com/rm4n0s/soft/internal/core/keyring"
	"github.com/rm4n0s/soft/internal/core/launch/launchtest"
	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
)

// The Tags of the failures the fake Go command makes on demand.
const (
	tagFakeInstall  = "FakeGoInstallFailed"
	tagFakeResolve  = "FakeGoResolveFailed"
	tagFakeDownload = "FakeGoDownloadFailed"
	tagFakeNoModule = "FakeGoNoModule"
	tagFakeNoVer    = "FakeGoNoVersion"
	tagFakeAndroid  = "FakeGoAndroidNotFaked"
	tagFakeRead     = "FakeReadInfoFailed"
)

// fakeModule is a module the fake Go command knows.
type fakeModule struct {
	// versions are sorted.
	versions []string
	// packages are the main packages of each version.
	packages map[string][]string
	// files are the source files of each version.
	files map[string]map[string]string
}

// fakeGo stands for the Go command: "go install" writes a text file that fakeReadInfo reads as
// the build information, "go mod download" writes the module's files into a folder.
type fakeGo struct {
	mu      sync.Mutex
	root    string
	modules map[string]*fakeModule
	// failInstall, failResolve and failDownload make those fail for a module.
	failInstall, failResolve, failDownload map[string]bool
	// emptyInstall makes go install build nothing.
	emptyInstall bool
	// afterInstall runs after go install wrote its programs.
	afterInstall func(binDir string)
	// resolveDelay makes Resolve take this long.
	resolveDelay time.Duration
	// noBinDir makes go env say no folder.
	noBinDir bool
	calls    []string
	// dirs are the module and version of each folder Download made.
	dirs map[string][2]string
	// libraries are packages that are not programs, listed by Packages.
	libraries []string
	// inFlight and maxInFlight count the questions asked at once.
	inFlight, maxInFlight int
	// goprivate is the user's GOPRIVATE that go env says.
	goprivate string
}

func newFakeGo(t *testing.T) *fakeGo {
	t.Helper()
	return &fakeGo{root: t.TempDir(), modules: map[string]*fakeModule{},
		failInstall: map[string]bool{}, failResolve: map[string]bool{}, failDownload: map[string]bool{}}
}

// add adds a version of a module with its main packages (paths below the module, "" for the
// module itself) and files.
func (g *fakeGo) add(module, version string, packages []string, files map[string]string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	m := g.modules[module]
	if m == nil {
		m = &fakeModule{packages: map[string][]string{}, files: map[string]map[string]string{}}
		g.modules[module] = m
	}
	m.versions = append(m.versions, version)
	sort.Strings(m.versions)
	for _, p := range packages {
		full := module
		if p != "" {
			full = module + "/" + p
		}
		m.packages[version] = append(m.packages[version], full)
	}
	m.files[version] = files
}

// module finds the module of a package: the longest module path that is a prefix of it.
func (g *fakeGo) module(pkg string) (string, *fakeModule) {
	best := ""
	for path := range g.modules {
		if (pkg == path || strings.HasPrefix(pkg, path+"/")) && len(path) > len(best) {
			best = path
		}
	}
	return best, g.modules[best]
}

// resolve gives the version a query means.
func (m *fakeModule) resolve(query string) string {
	if query == "latest" || query == "upgrade" {
		return m.versions[len(m.versions)-1]
	}
	found := ""
	for _, v := range m.versions {
		if v == query || strings.HasPrefix(v, query+".") {
			found = v
		}
	}
	return found
}

func (g *fakeGo) Env(context.Context) (gotool.GoEnv, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "env")
	if g.noBinDir {
		return gotool.GoEnv{GOVERSION: "go1.27.4"}, nil
	}
	return gotool.GoEnv{GOPATH: filepath.Join(g.root, "gopath"), GOVERSION: "go1.27.4", GOPRIVATE: g.goprivate}, nil
}

func (g *fakeGo) Install(_ context.Context, arg, binDir string, out gotool.Output) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "install "+arg)
	pkg, query, _ := strings.Cut(arg, "@")
	path, m := g.module(strings.TrimSuffix(pkg, "/..."))
	if m == nil {
		return errors.New(tagFakeNoModule, "no such module", "arg", arg)
	}
	if g.failInstall[path] {
		return errors.New(tagFakeInstall, "the fake was told to fail", "arg", arg)
	}
	version := m.resolve(query)
	if version == "" {
		return errors.New(tagFakeNoVer, "no such version", "arg", arg)
	}
	if out != nil {
		out("go: downloading " + path + " " + version)
	}
	if g.emptyInstall {
		return nil
	}
	for _, p := range m.packages[version] {
		inPattern := strings.HasSuffix(pkg, "/...") && strings.HasPrefix(p, strings.TrimSuffix(pkg, "/..."))
		if p != pkg && !inPattern {
			continue
		}
		content := strings.Join([]string{"FAKE", p, path, version}, "\n")
		if err := os.WriteFile(filepath.Join(binDir, pkgarg.ProgramName(p)), []byte(content), 0o755); err != nil {
			return err
		}
	}
	if g.afterInstall != nil {
		g.afterInstall(binDir)
	}
	return nil
}

// WithEnv records the variables the Go command gets, which the fake leaves out: the Go command
// is the same.
func (g *fakeGo) WithEnv(vars storage.Env) GoTool {
	g.mu.Lock()
	defer g.mu.Unlock()
	names := make([]string, 0, len(vars))
	for name, value := range vars {
		names = append(names, name+"="+value)
	}
	sort.Strings(names)
	g.calls = append(g.calls, "with "+strings.Join(names, " "))
	return g
}

func (g *fakeGo) Resolve(ctx context.Context, module, query string, _ gotool.Output) (gotool.Version, error) {
	g.mu.Lock()
	delay := g.resolveDelay
	g.calls = append(g.calls, "resolve "+module+"@"+query)
	m := g.modules[module]
	fail := g.failResolve[module]
	g.inFlight++
	if g.inFlight > g.maxInFlight {
		g.maxInFlight = g.inFlight
	}
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.inFlight--
		g.mu.Unlock()
	}()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return gotool.Version{}, errors.NewErr(gotool.TagResolveCancelled, ctx.Err())
		}
	}
	if fail || m == nil {
		return gotool.Version{}, errors.New(tagFakeResolve, "the fake was told to fail", "module", module)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	v := m.resolve(query)
	if v == "" {
		return gotool.Version{}, errors.New(tagFakeResolve, "no such version", "module", module)
	}
	return gotool.Version{Version: v}, nil
}

func (g *fakeGo) Download(_ context.Context, module, version string, _ gotool.Output) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "download "+module+"@"+version)
	if g.failDownload[module] {
		return "", errors.New(tagFakeDownload, "the fake was told to fail", "module", module)
	}
	dir := filepath.Join(g.root, "mod", strings.ReplaceAll(module, "/", "_")+"@"+version)
	for name, content := range g.modules[module].files[version] {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if g.dirs == nil {
		g.dirs = map[string][2]string{}
	}
	g.dirs[dir] = [2]string{module, version}
	return dir, nil
}

func (g *fakeGo) Packages(_ context.Context, dir string, _ gotool.Output) ([]gotool.Package, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, "packages")
	mv, ok := g.dirs[dir]
	if !ok {
		return nil, errors.New(tagFakeNoModule, "no module was downloaded there", "dir", dir)
	}
	var out []gotool.Package
	for _, p := range g.modules[mv[0]].packages[mv[1]] {
		out = append(out, gotool.Package{ImportPath: p, Name: "main"})
	}
	for _, l := range g.libraries {
		out = append(out, gotool.Package{ImportPath: mv[0] + "/" + l, Name: "lib"})
	}
	return out, nil
}

// ModFile, Deps and RunTool are not faked: the tests of an Android build run the real Go
// command (androidbuild_test.go).
func (g *fakeGo) ModFile(context.Context, string, gotool.Output) (gotool.ModFile, error) {
	return gotool.ModFile{}, &errors.Error{Tag: tagFakeAndroid}
}

func (g *fakeGo) Deps(context.Context, string, string, storage.Env, gotool.Output) ([]gotool.DepPackage, error) {
	return nil, &errors.Error{Tag: tagFakeAndroid}
}

func (g *fakeGo) RunTool(context.Context, string, string, string, storage.Env, []string, gotool.Output) error {
	return &errors.Error{Tag: tagFakeAndroid}
}

// callsOf returns the calls made so far.
func (g *fakeGo) callsOf() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.calls...)
}

// fakeReadInfo reads what fakeGo.Install wrote.
func fakeReadInfo(_ context.Context, path string) (binfo.Info, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return binfo.Info{}, err
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) != 4 || lines[0] != "FAKE" {
		return binfo.Info{}, errors.New(tagFakeRead, "not a fake program", "path", path)
	}
	return binfo.Info{Package: lines[1], Module: lines[2], Version: lines[3], GoVersion: "go1.27.4"}, nil
}

// pngData makes a PNG of a size.
func pngData(t *testing.T, side int) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, side, side))); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// fixture is an application over isolated folders, the fake Go command and the fake desktop.
type fixture struct {
	iso  storagetest.Isolated
	go_  *fakeGo
	desk *desktoptest.Fake
	keys *fakeKeyring
	// launch records the programs Open starts; nothing is started.
	launch *launchtest.Fake
	now    time.Time
	mu     sync.Mutex
	// profileKeys are the profiles' tokens, by login in lower case.
	profileKeys map[string]*fakeKeyring
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return &fixture{iso: storagetest.Isolate(t), go_: newFakeGo(t), desk: desktoptest.New(), keys: &fakeKeyring{}, launch: &launchtest.Fake{},
		now: time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)}
}

// profileKey is the fake keyring item of a profile's token: the same for a login in any case.
func (f *fixture) profileKey(login string) Keyring {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.profileKeys == nil {
		f.profileKeys = map[string]*fakeKeyring{}
	}
	k, ok := f.profileKeys[strings.ToLower(login)]
	if !ok {
		k = &fakeKeyring{}
		f.profileKeys[strings.ToLower(login)] = k
	}
	return k
}

// clock returns the fixture's time.
func (f *fixture) clock() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// advance moves the fixture's time.
func (f *fixture) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

// open opens an application over the fixture; change may change the options first.
func (f *fixture) open(t *testing.T, change func(*Options)) *App {
	t.Helper()
	opts := Options{Program: "soft", Env: f.iso.Env, Now: f.clock, Go: f.go_, Desktop: f.desk, Keyring: f.keys, ReadInfo: fakeReadInfo, Launcher: f.launch,
		ProfileKeyring: f.profileKey}
	if change != nil {
		change(&opts)
	}
	a, err := Open(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	return a
}

// events collects progress events.
type events struct {
	mu  sync.Mutex
	got []Event
}

func (e *events) progress(ev Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.got = append(e.got, ev)
}

// stages returns the stages reported, as "subject stage".
func (e *events) stages() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []string
	for _, ev := range e.got {
		if s, ok := ev.(Stage); ok {
			out = append(out, s.Subject+" "+string(s.Stage))
		}
	}
	return out
}

// appModule adds a module with one application, cmd/app, and a manifest with icons.
func (f *fixture) appModule(t *testing.T, version string) {
	t.Helper()
	f.go_.add("github.com/someone/app", version, []string{"cmd/app"}, map[string]string{
		"go.mod":                "module github.com/someone/app",
		"soft.toml":             "[[app]]\ncmd = \"./cmd/app\"\nname = \"App\"\nid = \"io.github.someone.app\"\nicons = [\"packaging/app-*.png\", \"packaging/logo.svg\"]\nunknown = 1\n",
		"packaging/app-48.png":  pngData(t, 48),
		"packaging/app-256.png": pngData(t, 256),
		"packaging/logo.svg":    "<svg/>",
	})
}

// fakeKeyring is a keyring in memory; err, when set, is what every call returns.
type fakeKeyring struct {
	mu  sync.Mutex
	key string
	err error
}

func (k *fakeKeyring) Status(context.Context) (bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.key != "", k.err
}

func (k *fakeKeyring) Get(context.Context) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return "", k.err
	}
	if k.key == "" {
		return "", &errors.Error{Tag: keyring.TagKeyMissing}
	}
	return k.key, nil
}

func (k *fakeKeyring) Set(_ context.Context, key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return k.err
	}
	k.key = key
	return nil
}

func (k *fakeKeyring) Remove(context.Context) (bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return false, k.err
	}
	had := k.key != ""
	k.key = ""
	return had, nil
}
