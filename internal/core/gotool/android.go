package gotool

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of the commands an Android build asks (docs/SPEC.md §7.2, §21).
const (
	TagModFileDirInvalid    = "GoModFileDirInvalid"
	TagModFileStartFailed   = "GoModFileStartFailed"
	TagModFileFailed        = "GoModFileFailed"
	TagModFileAnswerInvalid = "GoModFileAnswerInvalid"
	TagModFileCancelled     = "GoModFileCancelled"
	TagDepsArgInvalid       = "GoDepsArgInvalid"
	TagDepsStartFailed      = "GoDepsStartFailed"
	TagDepsFailed           = "GoDepsFailed"
	TagDepsAnswerInvalid    = "GoDepsAnswerInvalid"
	TagDepsCancelled        = "GoDepsCancelled"
	TagRunToolInvalid       = "GoRunToolInvalid"
	TagRunToolArgInvalid    = "GoRunToolArgInvalid"
	TagRunToolStartFailed   = "GoRunToolStartFailed"
	TagRunToolFailed        = "GoRunToolFailed"
	TagRunToolCancelled     = "GoRunToolCancelled"
)

// The tools that RunTool runs, by the path of their command (docs/SPEC.md §21.1, §23.1): no
// other program is ever given to go run.
const (
	// ToolGlutterAndroid is Glutter's Android tool.
	ToolGlutterAndroid = "github.com/rm4n0s/glutter/cmd/glutter-android"
	// ToolGomobile is gomobile.
	ToolGomobile = "golang.org/x/mobile/cmd/gomobile"
	// ToolGlutterIOS is Glutter's iOS tool.
	ToolGlutterIOS = "github.com/rm4n0s/glutter/cmd/glutter-ios"
)

// maxDepsBytes bounds the answer of go list -deps: a package for each line of a big program.
const maxDepsBytes = 16 << 20

// ModPath is a module path and, in a requirement or a replacement, its version.
type ModPath struct {
	Path    string
	Version string
}

// Require is a requirement of a go.mod.
type Require struct {
	Path     string
	Version  string
	Indirect bool
}

// Replace is a replace directive of a go.mod.
type Replace struct {
	Old ModPath
	New ModPath
}

// ModFile is what go mod edit -json says of a go.mod.
type ModFile struct {
	Module  ModPath
	Require []Require
	Replace []Replace
}

// ModFile reads the go.mod of the module whose source is in dir: go mod edit -json in dir. It
// runs nothing of the module and downloads nothing.
func (t Tool) ModFile(ctx context.Context, dir string, out Output) (ModFile, error) {
	if !filepath.IsAbs(dir) {
		return ModFile{}, errors.New(TagModFileDirInvalid, "the module's folder is not an absolute path", "dir", dir)
	}
	in := t
	in.WorkDir = dir
	res := in.run(ctx, storage.Env{"GOWORK": "off"}, out, "mod", "edit", "-json")
	switch {
	case ctx.Err() != nil:
		return ModFile{}, errors.NewErr(TagModFileCancelled, ctx.Err()).SetMetadata("dir", dir)
	case res.startErr != nil:
		return ModFile{}, errors.NewErr(TagModFileStartFailed, res.startErr).SetMetadata("path", t.Path)
	case res.exitErr != nil:
		return ModFile{}, errors.NewErr(TagModFileFailed, res.exitErr).SetMetadata("dir", dir, "output", res.tail)
	}
	var mf ModFile
	if err := json.Unmarshal(res.stdout, &mf); err != nil {
		return ModFile{}, errors.NewErr(TagModFileAnswerInvalid, err).SetMetadata("dir", dir)
	}
	return mf, nil
}

// DepPackage is a package a build compiles, with what its cgo directives ask for.
type DepPackage struct {
	// ImportPath is the package's path; Standard says that it is of the standard library.
	ImportPath string
	Standard   bool
	// CgoLDFLAGS are the linker flags of its #cgo directives; CgoPkgConfig the packages it asks
	// pkg-config for.
	CgoLDFLAGS   []string
	CgoPkgConfig []string
	// CgoFiles are its Go files that use cgo; CFiles its C files.
	CgoFiles []string
	CFiles   []string
}

// Deps lists the packages a build of pkg compiles, pkg among them: go list -e -deps in dir, with
// the variables of env (GOOS, GOARCH, CGO_ENABLED), -mod=readonly and without a go.work. It reads
// the cgo directives of the source and runs nothing; it may download the module's dependencies.
func (t Tool) Deps(ctx context.Context, dir, pkg string, env storage.Env, out Output) ([]DepPackage, error) {
	if !filepath.IsAbs(dir) || bad(pkg) {
		return nil, errors.New(TagDepsArgInvalid, "the folder or the package of go list is not one Soft gives", "dir", dir, "package", pkg)
	}
	in := t
	in.WorkDir = dir
	res := in.runMax(ctx, env.With(storage.Env{"GOWORK": "off"}), out, maxDepsBytes,
		"list", "-mod=readonly", "-deps", "-json=ImportPath,Standard,CgoLDFLAGS,CgoPkgConfig,CgoFiles,CFiles", pkg)
	switch {
	case ctx.Err() != nil:
		return nil, errors.NewErr(TagDepsCancelled, ctx.Err()).SetMetadata("package", pkg)
	case res.startErr != nil:
		return nil, errors.NewErr(TagDepsStartFailed, res.startErr).SetMetadata("path", t.Path)
	case res.exitErr != nil:
		return nil, errors.NewErr(TagDepsFailed, res.exitErr).SetMetadata("package", pkg, "output", res.tail)
	}
	var deps []DepPackage
	dec := json.NewDecoder(bytes.NewReader(res.stdout))
	for dec.More() {
		var p DepPackage
		if err := dec.Decode(&p); err != nil {
			return nil, errors.NewErr(TagDepsAnswerInvalid, err).SetMetadata("package", pkg)
		}
		deps = append(deps, p)
	}
	return deps, nil
}

// RunTool runs one of the tools of an application inside dir, the copy of its module, at the
// version the module requires (docs/SPEC.md D55): go run -mod=mod <tool> <args>, with the
// variables of env. go run <tool>@<version> is not used: the Go command refuses it for a tool
// whose module has a replace directive, and Glutter's has one. version is the version the module
// requires, which errors name. tool is ToolGlutterAndroid, ToolGomobile or ToolGlutterIOS; no
// argument starts with "-" but Soft's own flags, which carry their values after "=" so that a
// value is never read as a flag.
func (t Tool) RunTool(ctx context.Context, dir, tool, version string, env storage.Env, args []string, out Output) error {
	if tool != ToolGlutterAndroid && tool != ToolGomobile && tool != ToolGlutterIOS {
		return errors.New(TagRunToolInvalid, "go run is given no program but the Android and iOS tools", "tool", tool)
	}
	if !filepath.IsAbs(dir) || bad(version) || !toolArgsValid(args) {
		return errors.New(TagRunToolArgInvalid, "the folder, version or arguments of a tool are not ones Soft gives", "dir", dir, "version", version)
	}
	in := t
	in.WorkDir = dir
	res := in.run(ctx, env.With(storage.Env{"GOWORK": "off"}), out, append([]string{"run", "-mod=mod", tool}, args...)...)
	switch {
	case ctx.Err() != nil:
		return errors.NewErr(TagRunToolCancelled, ctx.Err()).SetMetadata("tool", tool)
	case res.startErr != nil:
		return errors.NewErr(TagRunToolStartFailed, res.startErr).SetMetadata("path", t.Path)
	case res.exitErr != nil:
		return errors.NewErr(TagRunToolFailed, res.exitErr).SetMetadata("tool", tool, "version", version, "output", res.tail)
	}
	return nil
}

// toolArgsValid says whether the arguments of a tool are ones Soft gives: each a word
// without a control character, and each that starts with "-" a flag with its value after "=" (or
// none).
func toolArgsValid(args []string) bool {
	for _, a := range args {
		if a == "" || strings.ContainsFunc(a, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			return false
		}
		if strings.HasPrefix(a, "-") {
			name, _, _ := strings.Cut(a[1:], "=")
			if name == "" || strings.ContainsFunc(name, func(r rune) bool { return (r < 'a' || r > 'z') && r != '-' }) {
				return false
			}
		}
	}
	return true
}
