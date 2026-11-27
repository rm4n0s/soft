// Package binfo reads what a program built by the Go command says about itself: the package
// of its main, its module and the module's version (docs/SPEC.md §7.3). This is how Soft learns
// which module and which exact version an install produced.
package binfo

import (
	"context"
	"debug/buildinfo"

	"github.com/rm4n0s/errors"
)

// The Tags of this package's errors.
const (
	TagReadCancelled  = "BinfoReadCancelled"
	TagReadFailed     = "BinfoReadFailed"
	TagModuleMissing  = "BinfoModuleMissing"
	TagVersionMissing = "BinfoVersionMissing"
)

// Info is the build information of a program.
type Info struct {
	// Package is the import path of the program's main package.
	Package string
	// Module is the path of the module the main package is in.
	Module string
	// Version is the module's version, e.g. "v1.4.2" or a pseudo-version.
	Version string
	// GoVersion is the Go version that built it, e.g. "go1.27.4".
	GoVersion string
}

// Read reads the build information of the program at path. A file that is not a Go program,
// or one built without a module (a GOPATH build) or without a module version ("(devel)", a
// build from a folder), is refused.
func Read(ctx context.Context, path string) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, errors.NewErr(TagReadCancelled, err).SetMetadata("path", path)
	}
	bi, err := buildinfo.ReadFile(path)
	if err != nil {
		return Info{}, errors.NewErr(TagReadFailed, err).SetMetadata("path", path)
	}
	if bi.Main.Path == "" {
		return Info{}, errors.New(TagModuleMissing, "the program was not built from a module", "path", path, "package", bi.Path)
	}
	if bi.Main.Version == "" || bi.Main.Version == "(devel)" {
		return Info{}, errors.New(TagVersionMissing, "the program does not say which version of its module it was built from",
			"path", path, "module", bi.Main.Path)
	}
	return Info{Package: bi.Path, Module: bi.Main.Path, Version: bi.Main.Version, GoVersion: bi.GoVersion}, nil
}
