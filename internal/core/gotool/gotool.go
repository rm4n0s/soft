// Package gotool runs the Go command for Soft (docs/SPEC.md §7): it finds the command, asks for
// its environment, installs packages, resolves version queries and downloads modules. It is the
// only package that starts a program (docs/SPEC.md §4.2 rule 6).
package gotool

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of this package's errors.
const (
	TagNotFound              = "GoNotFound"
	TagNotInPath             = "GoNotInPath"
	TagEnvStartFailed        = "GoEnvStartFailed"
	TagEnvFailed             = "GoEnvFailed"
	TagEnvAnswerInvalid      = "GoEnvAnswerInvalid"
	TagEnvCancelled          = "GoEnvCancelled"
	TagEnvVersionMissing     = "GoEnvVersionMissing"
	TagResolveVersionMissing = "GoResolveVersionMissing"
	TagDownloadDirMissing    = "GoDownloadDirMissing"
	TagInstallArgInvalid     = "GoInstallArgInvalid"
	TagInstallStartFailed    = "GoInstallStartFailed"
	TagInstallFailed         = "GoInstallFailed"
	TagInstallCancelled      = "GoInstallCancelled"
	TagResolveArgInvalid     = "GoResolveArgInvalid"
	TagResolveStartFailed    = "GoResolveStartFailed"
	TagResolveFailed         = "GoResolveFailed"
	TagResolveAnswerInvalid  = "GoResolveAnswerInvalid"
	TagResolveCancelled      = "GoResolveCancelled"
	TagDownloadArgInvalid    = "GoDownloadArgInvalid"
	TagDownloadStartFailed   = "GoDownloadStartFailed"
	TagDownloadFailed        = "GoDownloadFailed"
	TagDownloadAnswerInvalid = "GoDownloadAnswerInvalid"
	TagDownloadCancelled     = "GoDownloadCancelled"
	TagPackagesDirInvalid    = "GoPackagesDirInvalid"
	TagPackagesStartFailed   = "GoPackagesStartFailed"
	TagPackagesFailed        = "GoPackagesFailed"
	TagPackagesAnswerInvalid = "GoPackagesAnswerInvalid"
	TagPackagesCancelled     = "GoPackagesCancelled"
)

// Limits of what is kept of the Go command's output (docs/SPEC.md §7.1).
const (
	// MaxLineBytes is the length a line of output is cut to.
	MaxLineBytes = 4096
	// MaxTailBytes is how much of the end of the output is kept for an error's metadata.
	MaxTailBytes = 16 << 10
	// maxAnswerBytes bounds the JSON answer read from standard output.
	maxAnswerBytes = 1 << 20
)

// Output receives the lines the Go command prints, one at a time, already made safe to show
// (sanitize.Display). It may be nil.
type Output func(line string)

// Tool is the Go command and how it is run.
type Tool struct {
	// Path is the Go command's path.
	Path string
	// WorkDir is the folder it is run in: empty, so that no go.mod or go.work has a say.
	WorkDir string
	// Environ is the environment it is run with.
	Environ storage.Env
}

// WithEnv returns the same Go command run with vars added to its environment, replacing the
// variables of the same names.
func (t Tool) WithEnv(vars storage.Env) Tool {
	t.Environ = t.Environ.With(vars)
	return t
}

// Find returns the path of the Go command: explicit (the --go flag) when given, else SOFT_GO,
// else "go" in the folders of the environment's PATH. A value with a "/" is a path and is used as
// it is; a bare name is looked up in PATH. The file must be an executable regular file.
func Find(explicit string, env storage.Env) (string, error) {
	name := explicit
	if name == "" {
		name = env[storage.EnvGo]
	}
	if name == "" {
		name = "go"
	}
	if strings.Contains(name, "/") {
		if executable(name) {
			return name, nil
		}
		return "", errors.New(TagNotFound, "the Go command was not found", "path", name)
	}
	for _, dir := range filepath.SplitList(env["PATH"]) {
		if !filepath.IsAbs(dir) {
			continue // a relative folder of PATH would depend on where Soft was started
		}
		if path := filepath.Join(dir, name); executable(path) {
			return path, nil
		}
	}
	return "", errors.New(TagNotInPath, "the Go command was not found in PATH; install Go or give its path with --go", "name", name)
}

// executable says whether path is a regular file that somebody may run.
func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// GoEnv is what the Go command says about its setup.
type GoEnv struct {
	// GOBIN is the folder go install puts programs in; empty when not set.
	GOBIN string
	// GOPATH is the list of GOPATH folders.
	GOPATH string
	// GOMODCACHE is the module cache.
	GOMODCACHE string
	// GOVERSION is the Go command's version, e.g. "go1.27.4".
	GOVERSION string
	// GOPRIVATE is the user's list of patterns of private modules; empty when not set.
	GOPRIVATE string
}

// BinDir is the folder go install puts programs in: GOBIN, else the first folder of GOPATH
// with "/bin". It is empty when neither says.
func (e GoEnv) BinDir() string {
	if e.GOBIN != "" {
		return e.GOBIN
	}
	for _, dir := range filepath.SplitList(e.GOPATH) {
		if dir != "" {
			return filepath.Join(dir, "bin")
		}
	}
	return ""
}

// Env runs go env -json for the values Soft uses.
func (t Tool) Env(ctx context.Context) (GoEnv, error) {
	res := t.run(ctx, nil, nil, "env", "-json", "GOBIN", "GOPATH", "GOMODCACHE", "GOVERSION", "GOPRIVATE")
	switch {
	case ctx.Err() != nil:
		return GoEnv{}, errors.NewErr(TagEnvCancelled, ctx.Err())
	case res.startErr != nil:
		return GoEnv{}, errors.NewErr(TagEnvStartFailed, res.startErr).SetMetadata("path", t.Path)
	case res.exitErr != nil:
		return GoEnv{}, errors.NewErr(TagEnvFailed, res.exitErr).SetMetadata("output", res.tail)
	}
	var env GoEnv
	if err := json.Unmarshal(res.stdout, &env); err != nil {
		return GoEnv{}, errors.NewErr(TagEnvAnswerInvalid, err)
	}
	if env.GOVERSION == "" {
		return GoEnv{}, errors.New(TagEnvVersionMissing, "the Go command did not say its version")
	}
	return env, nil
}

// Install runs go install <arg> with GOBIN set to binDir, so that the programs it builds go
// there. arg is a checked <package>@<version> (docs/SPEC.md §6).
func (t Tool) Install(ctx context.Context, arg, binDir string, out Output) error {
	if bad(arg) {
		return errors.New(TagInstallArgInvalid, "the argument of go install is not one Soft gives", "arg", arg)
	}
	res := t.run(ctx, storage.Env{"GOBIN": binDir}, out, "install", arg)
	switch {
	case ctx.Err() != nil:
		return errors.NewErr(TagInstallCancelled, ctx.Err()).SetMetadata("arg", arg)
	case res.startErr != nil:
		return errors.NewErr(TagInstallStartFailed, res.startErr).SetMetadata("path", t.Path)
	case res.exitErr != nil:
		return errors.NewErr(TagInstallFailed, res.exitErr).SetMetadata("arg", arg, "output", res.tail)
	}
	return nil
}

// Version is a version of a module, as the Go command names it.
type Version struct {
	// Version is e.g. "v1.4.2" or a pseudo-version.
	Version string
	// Time is when the version was made; zero when the Go command did not say.
	Time time.Time
}

// moduleAnswer is the JSON of go list -m -json and go mod download -json.
type moduleAnswer struct {
	Path    string
	Version string
	Time    time.Time
	Dir     string
	Error   any
}

// errorText is the text of the Error field of an answer, which is a string for go mod download
// and an object with an Err field for go list.
func errorText(e any) string {
	switch v := e.(type) {
	case string:
		return v
	case map[string]any:
		if s, ok := v["Err"].(string); ok {
			return s
		}
	}
	return ""
}

// Resolve asks what a version query of a module means now: go list -m -json <module>@<query>.
func (t Tool) Resolve(ctx context.Context, module, query string, out Output) (Version, error) {
	if bad(module) || bad(query) {
		return Version{}, errors.New(TagResolveArgInvalid, "the module or the query is not one Soft gives", "module", module, "query", query)
	}
	res := t.run(ctx, nil, out, "list", "-m", "-json", module+"@"+query)
	switch {
	case ctx.Err() != nil:
		return Version{}, errors.NewErr(TagResolveCancelled, ctx.Err()).SetMetadata("module", module, "query", query)
	case res.startErr != nil:
		return Version{}, errors.NewErr(TagResolveStartFailed, res.startErr).SetMetadata("path", t.Path)
	case res.exitErr != nil:
		return Version{}, errors.NewErr(TagResolveFailed, res.exitErr).SetMetadata("module", module, "query", query, "output", res.tail)
	}
	var a moduleAnswer
	if err := json.Unmarshal(res.stdout, &a); err != nil {
		return Version{}, errors.NewErr(TagResolveAnswerInvalid, err).SetMetadata("module", module, "query", query)
	}
	if a.Version == "" || bad(a.Version) {
		return Version{}, errors.New(TagResolveVersionMissing, "the Go command did not name a version",
			"module", module, "query", query, "error", errorText(a.Error))
	}
	return Version{Version: a.Version, Time: a.Time}, nil
}

// Download makes sure a version of a module is in the module cache and returns the folder of
// its source: go mod download -json <module>@<version>.
func (t Tool) Download(ctx context.Context, module, version string, out Output) (string, error) {
	if bad(module) || bad(version) {
		return "", errors.New(TagDownloadArgInvalid, "the module or the version is not one Soft gives", "module", module, "version", version)
	}
	res := t.run(ctx, nil, out, "mod", "download", "-json", module+"@"+version)
	switch {
	case ctx.Err() != nil:
		return "", errors.NewErr(TagDownloadCancelled, ctx.Err()).SetMetadata("module", module, "version", version)
	case res.startErr != nil:
		return "", errors.NewErr(TagDownloadStartFailed, res.startErr).SetMetadata("path", t.Path)
	}
	var a moduleAnswer
	jsonErr := json.Unmarshal(res.stdout, &a)
	if res.exitErr != nil {
		// go mod download prints its JSON, with the reason in Error, also when it fails.
		return "", errors.NewErr(TagDownloadFailed, res.exitErr).SetMetadata("module", module, "version", version,
			"error", errorText(a.Error), "output", res.tail)
	}
	if jsonErr != nil {
		return "", errors.NewErr(TagDownloadAnswerInvalid, jsonErr).SetMetadata("module", module, "version", version)
	}
	if a.Dir == "" || !filepath.IsAbs(a.Dir) {
		return "", errors.New(TagDownloadDirMissing, "the Go command did not name the module's folder",
			"module", module, "version", version, "error", errorText(a.Error))
	}
	return a.Dir, nil
}

// Package is a package of a module, as go list names it.
type Package struct {
	// ImportPath is the package's import path.
	ImportPath string
	// Name is its name: "main" for a program.
	Name string
}

// Packages lists the packages of the module whose source is in dir: go list -e -json ./... in
// dir, with -mod=readonly and without a go.work. It runs nothing of the module; it may download
// the module's dependencies. A package that has errors is still listed when its name is known.
func (t Tool) Packages(ctx context.Context, dir string, out Output) ([]Package, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New(TagPackagesDirInvalid, "the module's folder is not an absolute path", "dir", dir)
	}
	in := t
	in.WorkDir = dir
	res := in.run(ctx, storage.Env{"GOWORK": "off"}, out, "list", "-mod=readonly", "-e", "-json=ImportPath,Name", "./...")
	switch {
	case ctx.Err() != nil:
		return nil, errors.NewErr(TagPackagesCancelled, ctx.Err()).SetMetadata("dir", dir)
	case res.startErr != nil:
		return nil, errors.NewErr(TagPackagesStartFailed, res.startErr).SetMetadata("path", t.Path)
	case res.exitErr != nil:
		return nil, errors.NewErr(TagPackagesFailed, res.exitErr).SetMetadata("dir", dir, "output", res.tail)
	}
	var packages []Package
	dec := json.NewDecoder(bytes.NewReader(res.stdout))
	for dec.More() {
		var p Package
		if err := dec.Decode(&p); err != nil {
			return nil, errors.NewErr(TagPackagesAnswerInvalid, err).SetMetadata("dir", dir)
		}
		if p.ImportPath != "" && !bad(p.ImportPath) {
			packages = append(packages, p)
		}
	}
	return packages, nil
}

// bad says whether a value must not be given to the Go command: empty, starting with "-" (it
// would be read as a flag), or holding a space or a control character (docs/SPEC.md §6, §17).
func bad(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") {
		return true
	}
	for _, r := range s {
		if r <= ' ' || r == 0x7f {
			return true
		}
	}
	return false
}

// result is what a run of the Go command gave.
type result struct {
	// stdout is its standard output, at most maxAnswerBytes.
	stdout []byte
	// tail is the end of its standard error, made safe, at most MaxTailBytes.
	tail string
	// startErr is the operating system's error when the command could not be started.
	startErr error
	// exitErr is the error of a command that ran and failed (or was killed).
	exitErr error
}

// tailBuffer keeps the last lines given to it, up to a number of bytes.
type tailBuffer struct {
	lines []string
	size  int
}

// add keeps a line, dropping the oldest ones that no longer fit.
func (b *tailBuffer) add(line string) {
	b.lines = append(b.lines, line)
	b.size += len(line) + 1
	for b.size > MaxTailBytes && len(b.lines) > 1 {
		b.size -= len(b.lines[0]) + 1
		b.lines = b.lines[1:]
	}
}

// String returns the kept lines, one per line.
func (b *tailBuffer) String() string {
	return strings.Join(b.lines, "\n")
}

// limitedBuffer is a buffer that keeps at most max bytes and drops the rest. The buffer is a
// field, not embedded: an embedded bytes.Buffer would give it ReadFrom, which io.Copy (and so
// os/exec) calls in place of Write, past the limit.
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room > 0 {
		if len(p) > room {
			b.buf.Write(p[:room])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

// Bytes returns what was kept.
func (b *limitedBuffer) Bytes() []byte { return b.buf.Bytes() }
