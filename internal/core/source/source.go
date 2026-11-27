// Package source chooses what of a module's source is sent to the language model, within bounds
// (docs/SPEC.md §7.5 "What is sent"), and writes it as data for the model's question. A module's
// files are hostile: links are not followed, nothing outside the folder is read, and every limit
// holds before a file is read.
package source

import (
	"context"
	"crypto/rand"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// The Tags of this package's errors.
const (
	TagDirInvalid    = "SourceDirInvalid"
	TagCancelled     = "SourceCancelled"
	TagReadCancelled = "SourceReadCancelled"
	TagWalkFailed    = "SourceWalkFailed"
	TagReadFailed    = "SourceReadFailed"
)

// Limits bound a selection.
type Limits struct {
	// TotalBytes is the most text sent.
	TotalBytes int64
	// FileBytes is the largest file sent.
	FileBytes int64
	// Files is the most files sent.
	Files int
}

// ReviewLimits are the bounds of a review: 1 MiB of text, 256 KiB a file, 2000 files.
func ReviewLimits() Limits {
	return Limits{TotalBytes: 1 << 20, FileBytes: 256 << 10, Files: 2000}
}

// AboutLimits are the bounds of about: 256 KiB of text, 256 KiB a file, 2000 files.
func AboutLimits() Limits {
	return Limits{TotalBytes: 256 << 10, FileBytes: 256 << 10, Files: 2000}
}

// maxLeftOut is the most entries the list of what was left out keeps; the rest are counted.
const maxLeftOut = 200

// maxEntries bounds the walk: a module with more entries is read up to this many.
const maxEntries = 50000

// The reasons a file is left out.
const (
	WhyLink    = "a link"
	WhyBinary  = "not text"
	WhyLarge   = "larger than a file may be"
	WhyFolder  = "a folder that is not sent"
	WhyTotal   = "over the limit of what is sent"
	WhyCount   = "over the limit of files"
	WhySpecial = "not a regular file"
)

// File is a file that is sent.
type File struct {
	// Path is the file's path in the module, with slashes.
	Path string
	// Content is its text.
	Content string
}

// LeftOut is a file or folder that is not sent, and why.
type LeftOut struct {
	// Path is its path in the module, with slashes; a folder ends in "/".
	Path string
	// Why is one of the Why... reasons.
	Why string
}

// Selection is what is sent of a module.
type Selection struct {
	// Files are the files sent, in the order they are sent.
	Files []File
	// LeftOut are the first files and folders left out; MoreLeftOut counts the others.
	LeftOut     []LeftOut
	MoreLeftOut int
	// Bytes is the size of the files sent.
	Bytes int64
}

// Tokens is an estimate of the input tokens the files take: their size divided by 3.5.
func (s Selection) Tokens() int64 {
	return (s.Bytes*2 + 6) / 7
}

// skippedDirs are the folders whose files are not sent, wherever they are.
var skippedDirs = []string{"vendor", "testdata", "node_modules", "target", ".git"}

// firstFiles are the names, at the module's root, of the files sent first, in this order; a name
// ending in "*" is a prefix.
var firstFiles = []string{"README*", "LICENSE*", "COPYING*", "go.mod", "Cargo.toml", "soft.toml"}

// candidate is a regular file of the module that may be sent.
type candidate struct {
	rel  string
	size int64
}

// rank says where a file goes: first the files of firstFiles (by their place there), then the
// others, then tests.
func rank(rel string) (int, int) {
	if !strings.Contains(rel, "/") {
		for i, pattern := range firstFiles {
			upper, name := strings.ToUpper(pattern), strings.ToUpper(rel)
			if strings.HasSuffix(pattern, "*") && strings.HasPrefix(name, strings.TrimSuffix(upper, "*")) || name == upper {
				return 0, i
			}
		}
	}
	if strings.HasSuffix(rel, "_test.go") || strings.HasPrefix(rel, "tests/") || strings.Contains(rel, "/tests/") {
		return 2, 0
	}
	return 1, 0
}

// Choose chooses what of the module in dir is sent, within lim. dir must be an absolute path to
// a folder, not a link.
func Choose(ctx context.Context, dir string, lim Limits) (Selection, error) {
	info, err := os.Lstat(dir)
	if err != nil || !filepath.IsAbs(dir) || !info.IsDir() {
		return Selection{}, errors.New(TagDirInvalid, "the module's folder is not an absolute path to a folder", "dir", dir)
	}
	var sel Selection
	leaveOut := func(rel, why string) {
		if len(sel.LeftOut) < maxLeftOut {
			sel.LeftOut = append(sel.LeftOut, LeftOut{Path: sanitize.Display(rel, 300), Why: why})
		} else {
			sel.MoreLeftOut++
		}
	}
	var candidates []candidate
	entries := 0
	walkErr := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entries++; entries > maxEntries {
			return fs.SkipAll
		}
		if p == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			leaveOut(rel, WhyLink)
		case d.IsDir():
			for _, skipped := range skippedDirs {
				if d.Name() == skipped {
					leaveOut(rel+"/", WhyFolder)
					return fs.SkipDir
				}
			}
			if strings.HasPrefix(d.Name(), ".") {
				leaveOut(rel+"/", WhyFolder)
				return fs.SkipDir
			}
		case !d.Type().IsRegular():
			leaveOut(rel, WhySpecial)
		default:
			info, err := d.Info()
			if err != nil {
				return err
			}
			candidates = append(candidates, candidate{rel: rel, size: info.Size()})
		}
		return nil
	})
	if walkErr != nil {
		if ctx.Err() != nil {
			return Selection{}, errors.NewErr(TagCancelled, ctx.Err()).SetMetadata("dir", dir)
		}
		return Selection{}, errors.NewErr(TagWalkFailed, walkErr).SetMetadata("dir", dir)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		ri, pi := rank(candidates[i].rel)
		rj, pj := rank(candidates[j].rel)
		if ri != rj {
			return ri < rj
		}
		if pi != pj {
			return pi < pj
		}
		return candidates[i].rel < candidates[j].rel
	})
	for _, c := range candidates {
		if err := ctx.Err(); err != nil {
			return Selection{}, errors.NewErr(TagReadCancelled, err).SetMetadata("dir", dir)
		}
		switch {
		case c.size > lim.FileBytes:
			leaveOut(c.rel, WhyLarge)
			continue
		case len(sel.Files) >= lim.Files:
			leaveOut(c.rel, WhyCount)
			continue
		case sel.Bytes+c.size > lim.TotalBytes:
			leaveOut(c.rel, WhyTotal)
			continue
		}
		content, ok, err := readText(filepath.Join(dir, filepath.FromSlash(c.rel)), lim.FileBytes)
		if err != nil {
			return Selection{}, errors.NewErr(TagReadFailed, err).SetMetadata("dir", dir, "file", c.rel)
		}
		if !ok {
			leaveOut(c.rel, WhyBinary)
			continue
		}
		if sel.Bytes+int64(len(content)) > lim.TotalBytes { // the file grew since the walk
			leaveOut(c.rel, WhyTotal)
			continue
		}
		sel.Files = append(sel.Files, File{Path: c.rel, Content: content})
		sel.Bytes += int64(len(content))
	}
	return sel, nil
}

// readText reads a file of at most limit bytes, without following a link; ok is false when it is
// not text (a NUL byte, invalid UTF-8) or grew past the limit.
func readText(p string, limit int64) (string, bool, error) {
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = f.Close() }() // read only
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return "", false, err
	}
	if int64(len(data)) > limit || strings.IndexByte(string(data), 0) >= 0 || !utf8.Valid(data) {
		return "", false, nil
	}
	return string(data), true, nil
}

// Render writes the files for the model's question: each between two lines that hold a random
// boundary which no file contains, with its path, so that nothing in a file can end its block
// and pass for Soft's own words. It returns the text and the boundary, for the prompt to name.
func (s Selection) Render() (text, boundary string) {
	for {
		boundary = "SOFT-FILE-" + rand.Text()
		clash := false
		for _, f := range s.Files {
			clash = clash || strings.Contains(f.Content, boundary)
		}
		if !clash {
			break
		}
	}
	var b strings.Builder
	for _, f := range s.Files {
		b.WriteString("<<<")
		b.WriteString(boundary)
		b.WriteString(" path=")
		b.WriteString(strconv.Quote(sanitize.Display(path.Clean(f.Path), 300)))
		b.WriteString("\n")
		b.WriteString(f.Content)
		if !strings.HasSuffix(f.Content, "\n") {
			b.WriteString("\n")
		}
		b.WriteString(boundary)
		b.WriteString(">>>\n")
	}
	return b.String(), boundary
}
