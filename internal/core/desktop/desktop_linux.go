package desktop

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// maxEntryBytes bounds what is read of a menu entry before it is removed.
const maxEntryBytes = 64 << 10

// XDG writes menu entries and icons by the freedesktop.org specifications, under the data
// folder.
type XDG struct {
	// Dirs are Soft's folders; only Data is used.
	Dirs storage.Dirs
	// Now gives the time the icon theme's folder is touched with.
	Now func() time.Time
	// chtimes sets a file's times; os.Chtimes when nil. Tests make it fail.
	chtimes func(path string, atime, mtime time.Time) error
}

// New returns the Desktop of this system.
func New(dirs storage.Dirs) Desktop {
	return &XDG{Dirs: dirs, Now: time.Now}
}

// entryPath is the file of a menu entry.
func (x *XDG) entryPath(id string) string {
	return filepath.Join(x.Dirs.ApplicationsDir(), id+".desktop")
}

// validEntry refuses an entry whose id or program could name a file elsewhere, or whose Exec
// is not a clean absolute path on one line.
func validEntry(e Entry) error {
	if e.ID == "" || strings.ContainsAny(e.ID, `/\`) || strings.HasPrefix(e.ID, ".") {
		return errors.New(TagIDInvalid, "the id cannot name a menu entry", "id", e.ID)
	}
	if e.Program == "" || strings.ContainsAny(e.Program, `/\`) || sanitize.HasUnsafe(e.Program) {
		return errors.New(TagProgramNameInvalid, "the program's name is not a file name", "program", e.Program)
	}
	if !filepath.IsAbs(e.Exec) || filepath.Clean(e.Exec) != e.Exec || sanitize.HasUnsafe(e.Exec) {
		return errors.New(TagExecPathInvalid, "the program's path must be a clean absolute path on one line", "exec", e.Exec)
	}
	for _, v := range append([]string{e.Name, e.Comment, e.WMClass, e.Icon, e.Package}, append(e.Categories, e.Keywords...)...) {
		if sanitize.HasUnsafe(v) {
			return errors.New(TagEntryValueInvalid, "a value of the menu entry holds a character that cannot be written", "id", e.ID)
		}
	}
	return nil
}

// within says whether path is inside dir.
func within(path, dir string) bool {
	return strings.HasPrefix(path, dir+string(filepath.Separator))
}

// targets returns the files Install writes: the icons, then the entry.
func (x *XDG) targets(e Entry, plan icons.Plan) ([]string, error) {
	var out []string
	for _, f := range plan.Files {
		if !within(f.Path, x.Dirs.IconThemeDir()) && !within(f.Path, x.Dirs.OwnIconsDir()) {
			return nil, errors.New(TagIconPlanOutside, "an icon would be written outside the icon folders", "path", f.Path)
		}
		out = append(out, f.Path)
	}
	return append(out, x.entryPath(e.ID)), nil
}

// Check implements Desktop.
func (x *XDG) Check(ctx context.Context, e Entry, plan icons.Plan, owned []string) error {
	if err := ctx.Err(); err != nil {
		return errors.NewErr(TagCheckCancelled, err)
	}
	if err := validEntry(e); err != nil {
		return err
	}
	targets, err := x.targets(e, plan)
	if err != nil {
		return err
	}
	isOwned := map[string]bool{}
	for _, f := range owned {
		isOwned[f] = true
	}
	entry := x.entryPath(e.ID)
	for _, path := range targets {
		if isOwned[path] {
			continue
		}
		_, err := os.Lstat(path)
		if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
			continue // a folder on the way is a file: then the file is not there either
		}
		if err != nil {
			return errors.NewErr(TagCheckStatFailed, err).SetMetadata("path", path)
		}
		if path == entry {
			return errors.New(TagEntryExists, "a menu entry of that name exists and Soft did not write it for this program", "path", path, "id", e.ID)
		}
		return errors.New(TagIconExists, "an icon of that name exists and Soft did not write it for this program", "path", path, "id", e.ID)
	}
	return nil
}

// Install implements Desktop.
func (x *XDG) Install(ctx context.Context, e Entry, plan icons.Plan, owned []string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, errors.NewErr(TagInstallCancelled, err)
	}
	if err := x.Check(ctx, e, plan, owned); err != nil {
		return nil, err
	}
	isOwned := map[string]bool{}
	for _, f := range owned {
		isOwned[f] = true
	}
	var written []string
	undo := func() {
		for _, f := range written {
			if !isOwned[f] {
				_ = os.Remove(f) // best effort: the error that matters is the one being returned
			}
		}
	}
	write := func(path string, data []byte) error {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return errors.NewErr(TagDirCreateFailed, err).SetMetadata("dir", filepath.Dir(path))
		}
		if err := storage.WriteFileAtomic(ctx, path, data, 0o644); err != nil {
			return err
		}
		written = append(written, path)
		return nil
	}
	for _, f := range plan.Files {
		if err := write(f.Path, f.Data); err != nil {
			undo()
			return nil, err
		}
	}
	if err := write(x.entryPath(e.ID), Render(e)); err != nil {
		undo()
		return nil, err
	}
	isNew := map[string]bool{}
	for _, f := range written {
		isNew[f] = true
	}
	var stale []string
	for _, f := range owned {
		if !isNew[f] {
			stale = append(stale, f)
		}
	}
	themeChanged := len(plan.Files) > 0
	if err := x.removeFiles(ctx, e.Program, stale, &themeChanged); err != nil {
		return nil, err
	}
	if themeChanged {
		if err := x.touchTheme(); err != nil {
			return nil, err
		}
	}
	sort.Strings(written)
	return written, nil
}

// Remove implements Desktop.
func (x *XDG) Remove(ctx context.Context, program string, files []string) error {
	if err := ctx.Err(); err != nil {
		return errors.NewErr(TagRemoveCancelled, err)
	}
	themeChanged := false
	if err := x.removeFiles(ctx, program, files, &themeChanged); err != nil {
		return err
	}
	if themeChanged {
		return x.touchTheme()
	}
	return nil
}

// removeFiles removes files Soft wrote for program. A menu entry is removed only while it
// names the program; a path outside the menu and icon folders is refused before anything is
// removed. themeChanged is set when an icon of the theme was removed.
func (x *XDG) removeFiles(ctx context.Context, program string, files []string, themeChanged *bool) error {
	apps, theme, own := x.Dirs.ApplicationsDir(), x.Dirs.IconThemeDir(), x.Dirs.OwnIconsDir()
	for _, f := range files {
		if filepath.Clean(f) != f || (!within(f, apps) && !within(f, theme) && !within(f, own)) {
			return errors.New(TagRemovePathOutside, "a file to remove is outside the menu and icon folders", "path", f)
		}
	}
	for _, f := range files {
		if within(f, apps) {
			data, err := storage.ReadFile(ctx, f, maxEntryBytes)
			if errors.Is(err, storage.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			if !namesProgram(data, program) {
				continue // the entry is somebody else's now
			}
		}
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return errors.NewErr(TagRemoveFailed, err).SetMetadata("path", f)
		} else if err == nil && within(f, theme) {
			*themeChanged = true
		}
	}
	return nil
}

// namesProgram says whether a menu entry has the line X-Soft-Program=<program>.
func namesProgram(data []byte, program string) bool {
	want := MarkerKey + "=" + escapeString(program)
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// touchTheme sets the modification time of the icon theme's folder to now, which is how
// toolkits learn that the theme changed. A theme folder that does not exist is left alone.
func (x *XDG) touchTheme() error {
	dir := x.Dirs.IconThemeDir()
	now := x.Now()
	chtimes := x.chtimes
	if chtimes == nil {
		chtimes = os.Chtimes
	}
	if err := chtimes(dir, now, now); err != nil && !os.IsNotExist(err) {
		return errors.NewErr(TagTouchFailed, err).SetMetadata("dir", dir)
	}
	return nil
}
