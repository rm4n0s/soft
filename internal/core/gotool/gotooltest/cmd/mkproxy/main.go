// Command mkproxy makes a module proxy on disk from fixture modules, for scripts/isolated.sh
// --proxy (docs/SPEC.md §18.1):
//
//	mkproxy <fixture folder> <proxy folder>
//
// Every folder of the fixture folder that is named like a version (v1.2.3) and holds a go.mod is
// a version of the module its go.mod names; all its files go into the proxy. Versions get times
// one hour apart, in the order of their paths.
package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
)

// The Tags of this program's errors.
const (
	tagUsage         = "MkproxyUsage"
	tagWalkFailed    = "MkproxyWalkFailed"
	tagModuleMissing = "MkproxyModuleMissing"
	tagNothingFound  = "MkproxyNothingFound"
	tagPrintFailed   = "MkproxyPrintFailed"
	tagFilesFailed   = "MkproxyFilesFailed"
	tagReadFailed    = "MkproxyReadFailed"
)

// versionDir matches the name of a folder that is a version.
var versionDir = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)

// moduleLine matches the module line of a go.mod.
var moduleLine = regexp.MustCompile(`(?m)^module\s+(\S+)\s*$`)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mkproxy:", err)
		os.Exit(1)
	}
}

// run makes the proxy and prints a line for each version it wrote.
func run(args []string, out io.Writer) error {
	if len(args) != 2 {
		return errors.New(tagUsage, "usage: mkproxy <fixture folder> <proxy folder>")
	}
	fixture, proxy := args[0], args[1]
	var versions []string
	err := filepath.WalkDir(fixture, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.NewErr(tagWalkFailed, err).SetMetadata("path", path)
		}
		if d.IsDir() && versionDir.MatchString(d.Name()) {
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				versions = append(versions, path)
				return filepath.SkipDir
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(versions) == 0 {
		return errors.New(tagNothingFound, "the fixture folder holds no module version", "fixture", fixture)
	}
	sort.Strings(versions)
	when := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, dir := range versions {
		files, err := readFiles(dir)
		if err != nil {
			return err
		}
		m := moduleLine.FindStringSubmatch(files["go.mod"])
		if m == nil {
			return errors.New(tagModuleMissing, "the go.mod has no module line", "dir", dir)
		}
		when = when.Add(time.Hour)
		version := filepath.Base(dir)
		if err := gotooltest.WriteVersion(proxy, m[1], version, files, when); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(out, m[1]+"@"+version); err != nil {
			return errors.NewErr(tagPrintFailed, err)
		}
	}
	return nil
}

// readFiles reads every regular file under dir, by its path with slashes.
func readFiles(dir string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.NewErr(tagFilesFailed, err).SetMetadata("path", path)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return errors.NewErr(tagReadFailed, err).SetMetadata("path", path)
		}
		rel := strings.TrimPrefix(path, dir+string(filepath.Separator))
		files[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	return files, err
}
