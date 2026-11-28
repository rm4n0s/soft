package desktop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of the errors of the app bundles of macOS.
const (
	TagBundleIconPlanOutside   = "BundleIconPlanOutside"
	TagBundleCheckCancelled    = "BundleCheckCancelled"
	TagBundleCheckStatFailed   = "BundleCheckStatFailed"
	TagBundleExists            = "BundleExists"
	TagBundleIconExists        = "BundleIconExists"
	TagBundleInstallCancelled  = "BundleInstallCancelled"
	TagBundleDirCreateFailed   = "BundleDirCreateFailed"
	TagBundleTouchFailed       = "BundleTouchFailed"
	TagBundleLinkFailed        = "BundleLinkFailed"
	TagBundleLinkRenameFailed  = "BundleLinkRenameFailed"
	TagBundleRemoveCancelled   = "BundleRemoveCancelled"
	TagBundleRemovePathOutside = "BundleRemovePathOutside"
	TagBundleRemoveFailed      = "BundleRemoveFailed"
	TagBundleThemeTouchFailed  = "BundleThemeTouchFailed"
)

// maxBundleNameBytes bounds the name of an app bundle's folder, ".app" left out: a file name has
// 255 bytes at most.
const maxBundleNameBytes = 200

// BundleMarkerKey is the key of an app bundle's Info.plist that marks the bundle as Soft's and
// names its program.
const BundleMarkerKey = "SoftProgram"

// Bundles puts applications into macOS's Applications folder as app bundles (docs/SPEC.md §10.2,
// D48): <Name>.app, whose executable is a link to the installed program (a program that needs a
// terminal gets a script that opens it in Terminal), with its icon made from the PNG icons. The
// icons are also written into the data folder, as on Linux, for Soft's own UIs to show.
type Bundles struct {
	// Dirs are Soft's folders: the applications' folder and the icon folders of the data folder.
	Dirs storage.Dirs
	// Now gives the time a changed bundle and the icon theme's folder are touched with.
	Now func() time.Time
	// chtimes sets a file's times; os.Chtimes when nil. Tests make it fail.
	chtimes func(path string, atime, mtime time.Time) error
}

// touch sets the times of path to now.
func (b *Bundles) touch(path string) error {
	chtimes := b.chtimes
	if chtimes == nil {
		chtimes = os.Chtimes
	}
	now := b.Now()
	return chtimes(path, now, now)
}

// New returns the Desktop of this system.
func New(dirs storage.Dirs) Desktop {
	return &Bundles{Dirs: dirs, Now: time.Now}
}

// BundleName is the name of the app bundle's folder of an entry, ".app" left out: the menu name,
// with "/" and ":" (which the Finder shows as one another) made "-", without spaces around it or
// dots before it, cut to maxBundleNameBytes; the id when nothing is left.
func BundleName(e Entry) string {
	name := strings.Map(func(r rune) rune {
		if r == '/' || r == ':' {
			return '-'
		}
		return r
	}, e.Name)
	name = strings.TrimLeft(strings.TrimSpace(name), ".")
	for len(name) > maxBundleNameBytes {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	if name = strings.TrimSpace(name); name == "" {
		return e.ID
	}
	return name
}

// bundleID is the bundle identifier of an entry: its id, with every character that a bundle
// identifier may not hold (anything but A-Z a-z 0-9 . -) made "-".
func bundleID(id string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '-' {
			return r
		}
		return '-'
	}, id)
}

// bundle is where the files of an entry's app bundle go.
type bundle struct {
	dir, plist, executable, icon string
}

// bundleOf is the app bundle of an entry.
func (b *Bundles) bundleOf(e Entry) bundle {
	dir := filepath.Join(b.Dirs.ApplicationsDir(), BundleName(e)+".app")
	return bundle{
		dir:        dir,
		plist:      filepath.Join(dir, "Contents", "Info.plist"),
		executable: filepath.Join(dir, "Contents", "MacOS", e.Program),
		icon:       filepath.Join(dir, "Contents", "Resources", e.ID+".icns"),
	}
}

// RenderPlist writes an app bundle's Info.plist. hasIcon says whether the bundle has its icon,
// <id>.icns. The values must have been checked (manifest.checkApp); RenderPlist escapes them all
// the same.
func RenderPlist(e Entry, hasIcon bool) []byte {
	var b strings.Builder
	key := func(k, v string) {
		b.WriteString("\t<key>" + k + "</key><string>" + xmlText(v) + "</string>\n")
	}
	b.WriteString(plistHeader)
	b.WriteString("<dict>\n")
	key("CFBundleDevelopmentRegion", "en")
	key("CFBundleExecutable", e.Program)
	key("CFBundleIdentifier", bundleID(e.ID))
	key("CFBundleInfoDictionaryVersion", "6.0")
	key("CFBundleName", e.Name)
	key("CFBundleDisplayName", e.Name)
	key("CFBundlePackageType", "APPL")
	if e.Comment != "" {
		key("CFBundleGetInfoString", e.Comment)
	}
	if hasIcon {
		key("CFBundleIconFile", e.ID)
	}
	b.WriteString("\t<key>NSHighResolutionCapable</key><true/>\n")
	key("NSPrincipalClass", "NSApplication")
	b.WriteString("\t" + markerLine(e.Program) + "\n")
	key("SoftPackage", e.Package)
	b.WriteString("</dict>\n</plist>\n")
	return []byte(b.String())
}

// markerLine is the line of the Info.plist that names program as the bundle's.
func markerLine(program string) string {
	return "<key>" + BundleMarkerKey + "</key><string>" + xmlText(program) + "</string>"
}

// terminalScript is the executable of the bundle of a program that needs a terminal: it opens the
// program in Terminal. The path is a clean absolute path without control characters (validEntry),
// single-quoted for the shell.
func terminalScript(path string) []byte {
	quoted := "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	return []byte("#!/bin/sh\nexec /usr/bin/open -a Terminal " + quoted + "\n")
}

// planned is a file Install writes: its data, or, for a link, where it points.
type planned struct {
	path   string
	data   []byte
	mode   os.FileMode
	linkTo string
}

// files returns what Install writes for an entry: the icons of the data folder, then the bundle's
// icon, executable and, last, its Info.plist.
func (b *Bundles) files(e Entry, plan icons.Plan) ([]planned, bundle, error) {
	var out []planned
	var pngs [][]byte
	for _, f := range plan.Files {
		if !within(f.Path, b.Dirs.IconThemeDir()) && !within(f.Path, b.Dirs.OwnIconsDir()) {
			return nil, bundle{}, errors.New(TagBundleIconPlanOutside, "an icon would be written outside the icon folders", "path", f.Path)
		}
		out = append(out, planned{path: f.Path, data: f.Data, mode: 0o644})
		pngs = append(pngs, f.Data)
	}
	bd := b.bundleOf(e)
	icns := ICNS(pngs)
	if icns != nil {
		out = append(out, planned{path: bd.icon, data: icns, mode: 0o644})
	}
	if e.Terminal {
		out = append(out, planned{path: bd.executable, data: terminalScript(e.Exec), mode: 0o755})
	} else {
		out = append(out, planned{path: bd.executable, linkTo: e.Exec})
	}
	out = append(out, planned{path: bd.plist, data: RenderPlist(e, icns != nil), mode: 0o644})
	return out, bd, nil
}

// Check implements Desktop. An app bundle of that name that is not this program's is somebody
// else's, even when it has none of the files Soft would write.
func (b *Bundles) Check(ctx context.Context, e Entry, plan icons.Plan, owned []string) error {
	if err := ctx.Err(); err != nil {
		return errors.NewErr(TagBundleCheckCancelled, err)
	}
	if err := validEntry(e); err != nil {
		return err
	}
	files, bd, err := b.files(e, plan)
	if err != nil {
		return err
	}
	isOwned := map[string]bool{}
	for _, f := range owned {
		isOwned[f] = true
	}
	targets := []string{}
	if !isOwned[bd.plist] {
		targets = append(targets, bd.dir)
	}
	for _, f := range files {
		targets = append(targets, f.path)
	}
	for _, path := range targets {
		if isOwned[path] {
			continue
		}
		_, err := os.Lstat(path)
		if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
			continue // a folder on the way is a file: then the file is not there either
		}
		if err != nil {
			return errors.NewErr(TagBundleCheckStatFailed, err).SetMetadata("path", path)
		}
		if path == bd.dir || within(path, bd.dir) {
			return errors.New(TagBundleExists, "an app of that name exists and Soft did not write it for this program", "path", bd.dir, "id", e.ID)
		}
		return errors.New(TagBundleIconExists, "an icon of that name exists and Soft did not write it for this program", "path", path, "id", e.ID)
	}
	return nil
}

// Install implements Desktop.
func (b *Bundles) Install(ctx context.Context, e Entry, plan icons.Plan, owned []string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, errors.NewErr(TagBundleInstallCancelled, err)
	}
	if err := b.Check(ctx, e, plan, owned); err != nil {
		return nil, err
	}
	files, bd, err := b.files(e, plan)
	if err != nil {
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
		removeEmptyBundle(b.Dirs.ApplicationsDir(), bd.dir)
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			undo()
			return nil, errors.NewErr(TagBundleDirCreateFailed, err).SetMetadata("dir", filepath.Dir(f.path))
		}
		if f.linkTo != "" {
			err = linkAtomic(f.linkTo, f.path)
		} else {
			err = storage.WriteFileAtomic(ctx, f.path, f.data, f.mode)
		}
		if err != nil {
			undo()
			return nil, err
		}
		written = append(written, f.path)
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
	if err := b.removeFiles(ctx, e.Program, stale); err != nil {
		return nil, err
	}
	// The Finder and the Dock learn that a bundle changed by its folder's time.
	if err := b.touch(bd.dir); err != nil {
		return nil, errors.NewErr(TagBundleTouchFailed, err).SetMetadata("dir", bd.dir)
	}
	sort.Strings(written)
	return written, nil
}

// linkAtomic makes path a symbolic link to target, replacing what was there in one rename.
func linkAtomic(target, path string) error {
	var random [8]byte
	_, _ = rand.Read(random[:]) // crypto/rand.Read never fails
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp-"+hex.EncodeToString(random[:]))
	if err := os.Symlink(target, tmp); err != nil {
		return errors.NewErr(TagBundleLinkFailed, err).SetMetadata("path", path)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp) // best effort: the rename's error is the one that matters
		return errors.NewErr(TagBundleLinkRenameFailed, err).SetMetadata("path", path)
	}
	return nil
}

// Remove implements Desktop.
func (b *Bundles) Remove(ctx context.Context, program string, files []string) error {
	if err := ctx.Err(); err != nil {
		return errors.NewErr(TagBundleRemoveCancelled, err)
	}
	return b.removeFiles(ctx, program, files)
}

// bundleRoot is the app bundle's folder that holds path, a file inside the applications' folder.
func bundleRoot(apps, path string) string {
	rest := strings.TrimPrefix(path, apps+string(filepath.Separator))
	first, _, _ := strings.Cut(rest, string(filepath.Separator))
	return filepath.Join(apps, first)
}

// removeFiles removes files Soft wrote for program. The files of an app bundle are removed only
// while its Info.plist names the program (or is gone already), and the bundle's folders go when
// they are left empty; a path outside the applications' and icon folders is refused before
// anything is removed.
func (b *Bundles) removeFiles(ctx context.Context, program string, files []string) error {
	apps, theme, own := b.Dirs.ApplicationsDir(), b.Dirs.IconThemeDir(), b.Dirs.OwnIconsDir()
	for _, f := range files {
		if filepath.Clean(f) != f || (!within(f, apps) && !within(f, theme) && !within(f, own)) {
			return errors.New(TagBundleRemovePathOutside, "a file to remove is outside the applications' and icon folders", "path", f)
		}
	}
	ours := map[string]bool{}
	for _, f := range files {
		if !within(f, apps) {
			continue
		}
		root := bundleRoot(apps, f)
		if _, done := ours[root]; done {
			continue
		}
		data, err := storage.ReadFile(ctx, filepath.Join(root, "Contents", "Info.plist"), maxEntryBytes)
		switch {
		case errors.Is(err, storage.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
			ours[root] = true // the bundle's Info.plist is gone: what is left of it is ours
		case err != nil:
			return err
		default:
			ours[root] = namesBundleProgram(data, program)
		}
	}
	themeChanged := false
	for _, f := range files {
		if within(f, apps) && !ours[bundleRoot(apps, f)] {
			continue // the bundle is somebody else's now
		}
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return errors.NewErr(TagBundleRemoveFailed, err).SetMetadata("path", f)
		} else if err == nil && within(f, theme) {
			themeChanged = true
		}
	}
	for root, mine := range ours {
		if mine {
			removeEmptyBundle(apps, root)
		}
	}
	if themeChanged {
		if err := b.touch(theme); err != nil && !os.IsNotExist(err) {
			return errors.NewErr(TagBundleThemeTouchFailed, err).SetMetadata("dir", theme)
		}
	}
	return nil
}

// namesBundleProgram says whether an Info.plist has the line that names program as the bundle's.
func namesBundleProgram(data []byte, program string) bool {
	want := markerLine(program)
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// removeEmptyBundle removes the folders of an app bundle that are left empty, deepest first; a
// folder that still holds something stays.
func removeEmptyBundle(apps, dir string) {
	if !within(dir, apps) {
		return
	}
	for _, d := range []string{
		filepath.Join(dir, "Contents", "MacOS"), filepath.Join(dir, "Contents", "Resources"),
		filepath.Join(dir, "Contents"), dir,
	} {
		_ = os.Remove(d) // only an empty folder is removed; one that is not stays, as it should
	}
}
