// Package pkgarg reads the argument of an install, <package>[@<version>] (docs/SPEC.md §6),
// and refuses what must not reach the Go command.
package pkgarg

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/rm4n0s/errors"
)

// The Tags of this package's errors.
const (
	TagArgumentEmpty          = "ArgumentEmpty"
	TagArgumentLocalPath      = "ArgumentLocalPath"
	TagArgumentInvalid        = "ArgumentInvalid"
	TagArgumentVersionInvalid = "ArgumentVersionInvalid"
)

// Latest is the query of an argument without a version.
const Latest = "latest"

// completeVersion matches a complete semantic version with its "v": the queries that pin a
// program.
var completeVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

// majorSuffix matches the major-version element at the end of a package path ("v2", "v10").
var majorSuffix = regexp.MustCompile(`^v[2-9][0-9]*$|^v[1-9][0-9]+$`)

// Arg is a checked argument of an install.
type Arg struct {
	// Package is the import path of a main package, or a pattern ending in "/...".
	Package string
	// Query is the version query: "latest", a version, a prefix, a branch, a tag or a commit.
	Query string
}

// Parse checks an argument and splits it into its package and its query ("latest" when it has
// no "@").
func Parse(s string) (Arg, error) {
	pkg, query, hasQuery := strings.Cut(s, "@")
	if !hasQuery {
		query = Latest
	}
	switch {
	case pkg == "":
		return Arg{}, errors.New(TagArgumentEmpty, "the argument names no package", "arg", s)
	case pkg == "." || pkg == ".." || strings.HasPrefix(pkg, "./") || strings.HasPrefix(pkg, "../") ||
		strings.HasPrefix(pkg, "/") || strings.HasPrefix(pkg, "~"):
		return Arg{}, errors.New(TagArgumentLocalPath, "the argument is a folder of this computer; Soft installs packages by their import path", "arg", s)
	case strings.HasPrefix(pkg, "-") || strings.ContainsAny(pkg, `\@`) || unsafe(pkg) || strings.Contains(query, "@"):
		return Arg{}, errors.New(TagArgumentInvalid, "the argument is not a package's import path", "arg", s)
	case query == "" || strings.HasPrefix(query, "-") || unsafe(query):
		return Arg{}, errors.New(TagArgumentVersionInvalid, "the version after @ is not one the Go command takes", "arg", s)
	}
	return Arg{Package: pkg, Query: query}, nil
}

// unsafe says whether s holds a space, a control character or invalid text.
func unsafe(s string) bool {
	for _, r := range s {
		if r <= ' ' || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == 0xfffd {
			return true
		}
	}
	return false
}

// String is the argument as the Go command takes it: <package>@<query>.
func (a Arg) String() string {
	return a.Package + "@" + a.Query
}

// Pinned says whether the query is a complete semantic version, which update leaves alone.
func (a Arg) Pinned() bool {
	return IsPinned(a.Query)
}

// IsPinned says whether a query is a complete semantic version.
func IsPinned(query string) bool {
	return completeVersion.MatchString(query)
}

// IsPattern says whether the package is a pattern ("/..."), which may build several programs.
func (a Arg) IsPattern() bool {
	return strings.HasSuffix(a.Package, "/...")
}

// repositoryHosts are the hosts whose repositories are at host/owner/name.
var repositoryHosts = []string{"github.com", "gitlab.com", "bitbucket.org", "codeberg.org"}

// IsRepository says whether pkg is the root of a repository of a known host
// ("github.com/someone/viewer", or ".../viewer/v2"): a path that is always a module's, so that a
// failure to find the module there is not a package's to explain.
func IsRepository(pkg string) bool {
	parts := strings.Split(pkg, "/")
	if len(parts) == 4 && majorSuffix.MatchString(parts[3]) {
		parts = parts[:3]
	}
	return len(parts) == 3 && slices.Contains(repositoryHosts, parts[0]) && parts[1] != "" && parts[2] != ""
}

// ProgramName is the name of the program file that go install makes for a package: its last
// element, or the one before it when the last is a major version ("v2").
func ProgramName(pkg string) string {
	base := path.Base(pkg)
	if majorSuffix.MatchString(base) {
		if dir := path.Dir(pkg); dir != "." && dir != "/" {
			return path.Base(dir)
		}
	}
	return base
}
