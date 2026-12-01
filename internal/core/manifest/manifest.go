// Package manifest reads what a module says about its desktop applications (docs/SPEC.md §8):
// its soft.toml or, without one, the conventional packaging/ layout. Both give the same App.
// Everything in a module is hostile: every value is checked before the rest of Soft sees it.
package manifest

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/toml"
)

// The Tags of this package's errors.
const (
	TagAppsInvalid          = "ManifestAppsInvalid"
	TagStringTypeInvalid    = "ManifestStringTypeInvalid"
	TagBoolTypeInvalid      = "ManifestBoolTypeInvalid"
	TagListTypeInvalid      = "ManifestListTypeInvalid"
	TagListItemTypeInvalid  = "ManifestListItemTypeInvalid"
	TagCmdMissing           = "ManifestCmdMissing"
	TagCmdInvalid           = "ManifestCmdInvalid"
	TagNameMissing          = "ManifestNameMissing"
	TagNameInvalid          = "ManifestNameInvalid"
	TagCommentInvalid       = "ManifestCommentInvalid"
	TagTooManyKeywords      = "ManifestTooManyKeywords"
	TagKeywordInvalid       = "ManifestKeywordInvalid"
	TagTooManyCategories    = "ManifestTooManyCategories"
	TagCategoryInvalid      = "ManifestCategoryInvalid"
	TagWMClassInvalid       = "ManifestWMClassInvalid"
	TagIDInvalid            = "ManifestIDInvalid"
	TagIconPathInvalid      = "ManifestIconPathInvalid"
	TagIconMissing          = "ManifestIconMissing"
	TagIconNotFile          = "ManifestIconNotFile"
	TagIconOutside          = "ManifestIconOutside"
	TagIconStatFailed       = "ManifestIconStatFailed"
	TagIconListFailed       = "ManifestIconListFailed"
	TagTooManyIcons         = "ManifestTooManyIcons"
	TagCmdDuplicate         = "ManifestCmdDuplicate"
	TagIDDuplicate          = "ManifestIDDuplicate"
	TagModuleDirInvalid     = "ManifestModuleDirInvalid"
	TagDataTooLarge         = "ManifestDataTooLarge"
	TagModuleDirUnresolved  = "ManifestModuleDirUnresolved"
	TagIconPatternTooBroad  = "ManifestIconPatternTooBroad"
	TagIconPatternDirListed = "ManifestIconPatternDirInvalid"
	TagTooManyPlatforms     = "ManifestTooManyPlatforms"
	TagAndroidIDMissing     = "ManifestAndroidIDMissing"
	TagAndroidIDInvalid     = "ManifestAndroidIDInvalid"
	TagIOSIDMissing         = "ManifestIOSIDMissing"
	TagIOSIDInvalid         = "ManifestIOSIDInvalid"
	TagTooManyPermissions   = "ManifestTooManyPermissions"
	TagPermissionInvalid    = "ManifestPermissionInvalid"
	TagTooManyRequires      = "ManifestTooManyRequires"
	TagRequiresInvalid      = "ManifestRequiresInvalid"
	TagRequiresItself       = "ManifestRequiresItself"
)

// FileName is the manifest's name at the root of a module.
const FileName = "soft.toml"

// Limits of docs/SPEC.md §8.1 and §8.3.
const (
	MaxManifestBytes = 64 << 10
	MaxNameRunes     = 80
	MaxCommentRunes  = 200
	MaxKeywordRunes  = 40
	MaxKeywords      = 16
	MaxCategoryRunes = 40
	MaxCategories    = 8
	MaxWMClassRunes  = 100
	MaxIDRunes       = 100
	MaxIcons         = 32
	// MaxPlatforms is the most names platforms may have, known or not.
	MaxPlatforms       = 8
	MaxPermissions     = 32
	MaxPermissionRunes = 100
	// MaxRequires is the most programs an application may require.
	MaxRequires = 8
)

// The platforms an application may run on (docs/SPEC.md §8.1).
const (
	// PlatformLinux is a Linux computer: an application on it gets a menu entry there.
	PlatformLinux = "linux"
	// PlatformMacOS is a Mac: an application on it gets an app bundle there (D48).
	PlatformMacOS = "macos"
	// PlatformAndroid is a phone: the application can be built into an APK (docs/SPEC.md §21).
	PlatformAndroid = "android"
	// PlatformIOS is an iPhone, an iPad or the iOS Simulator: the application can be built into an
	// iOS app (docs/SPEC.md §23).
	PlatformIOS = "ios"
)

// validAndroidID matches an Android application ID: two parts or more separated by ".", each
// starting with a letter and made of letters, digits and "_".
var validAndroidID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)

// validBundleID matches a bundle identifier: two parts or more separated by ".", none empty,
// made of letters, digits and "-", none starting with "-" (docs/SPEC.md §8.3).
var validBundleID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*(\.[A-Za-z0-9][A-Za-z0-9-]*)+$`)

// validPermission matches an Android permission's name.
var validPermission = regexp.MustCompile(`^[A-Za-z0-9._]+$`)

// validID matches an id: a letter or a digit, then letters, digits, ".", "_" and "-".
var validID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// validCategory matches a category of the menu specification.
var validCategory = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// App is a desktop application of a module.
type App struct {
	// Package is the import path of the application's program.
	Package string
	// ID names the menu entry and the icons.
	ID string
	// Name is the name in the menu.
	Name string
	// Comment says what it does, in one line; may be empty.
	Comment string
	// Categories are categories of the menu specification.
	Categories []string
	// Keywords are more words a launcher's search finds.
	Keywords []string
	// Terminal says that the program needs a terminal.
	Terminal bool
	// WMClass is the application id or window class of its windows; may be empty.
	WMClass string
	// Icons are the icon files, absolute paths inside the module's folder, sorted.
	Icons []string
	// Platforms are where it runs, among PlatformLinux, PlatformMacOS, PlatformAndroid and PlatformIOS, in the
	// manifest's order; [Computer] when the manifest does not say.
	Platforms []string
	// AndroidPermissions are the permissions its APK asks for; only with PlatformAndroid.
	AndroidPermissions []string
	// Requires are the import paths of the other programs of the module that the application
	// needs on a computer, in the manifest's order, each once (D56).
	Requires []string
}

// RunsOn says whether the application runs on platform.
func (a App) RunsOn(platform string) bool {
	return slices.Contains(a.Platforms, platform)
}

// Warning is something of a module that Soft left out. Its text is safe to show.
type Warning struct {
	// Text says what was left out.
	Text string
}

// warnf makes a warning; every value in it is made safe to show.
func warnf(format string, values ...string) Warning {
	args := make([]any, len(values))
	for i, v := range values {
		args[i] = sanitize.Display(v, 100)
	}
	return Warning{Text: fmt.Sprintf(format, args...)}
}

// appKeys are the keys an [[app]] may have.
var appKeys = map[string]bool{
	"cmd": true, "name": true, "comment": true, "categories": true, "keywords": true, "terminal": true,
	"id": true, "wm-class": true, "icon": true, "icons": true, "platforms": true, "android-permissions": true,
	"requires": true,
}

// Read reads soft.toml at the root of the module in moduleDir, whose path is modulePath.
// found is false, with no error, when the module has no soft.toml.
func Read(ctx context.Context, moduleDir, modulePath string) (apps []App, warnings []Warning, found bool, err error) {
	if !filepath.IsAbs(moduleDir) {
		return nil, nil, false, errors.New(TagModuleDirInvalid, "the module's folder is not an absolute path", "dir", moduleDir)
	}
	data, err := storage.ReadFile(ctx, filepath.Join(moduleDir, FileName), MaxManifestBytes)
	if errors.Is(err, storage.ErrNotExist) {
		return nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, false, err
	}
	apps, warnings, err = parse(data, moduleDir, modulePath)
	return apps, warnings, true, err
}

// Parse checks the text of a soft.toml that is not in a module's folder (a repository's, read
// from GitHub): everything Read checks but the icon files, which it does not look for, so that
// the applications it returns have no Icons.
func Parse(data []byte, modulePath string) ([]App, []Warning, error) {
	if len(data) > MaxManifestBytes {
		return nil, nil, errors.New(TagDataTooLarge, "soft.toml is larger than 64 KiB", "bytes", len(data))
	}
	return parse(data, "", modulePath)
}

// parse reads the text of a soft.toml; the icons are looked for in moduleDir, and not at all
// without one.
func parse(data []byte, moduleDir, modulePath string) (apps []App, warnings []Warning, err error) {
	doc, err := toml.Parse(data)
	if err != nil {
		return nil, nil, err
	}
	keys := make([]string, 0, len(doc))
	for key := range doc {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if key != "app" {
			warnings = append(warnings, warnf("soft.toml: %q is not known to this Soft and is left out", key))
		}
	}
	raw, ok := doc["app"]
	if !ok {
		return nil, warnings, nil
	}
	tables, ok := raw.([]toml.Table)
	if !ok {
		return nil, nil, errors.New(TagAppsInvalid, "app in soft.toml must be written as [[app]]")
	}
	seenCmd := map[string]bool{}
	seenID := map[string]bool{}
	for i, t := range tables {
		app, w, err := readApp(moduleDir, modulePath, i, t)
		if err != nil {
			return nil, nil, err
		}
		if seenCmd[app.Package] {
			return nil, nil, errors.New(TagCmdDuplicate, "two [[app]] in soft.toml have the same cmd", "app", i+1, "package", app.Package)
		}
		if seenID[app.ID] {
			return nil, nil, errors.New(TagIDDuplicate, "two [[app]] in soft.toml have the same id", "app", i+1, "id", app.ID)
		}
		seenCmd[app.Package], seenID[app.ID] = true, true
		apps = append(apps, app)
		warnings = append(warnings, w...)
	}
	return apps, warnings, nil
}

// readApp reads the i-th [[app]].
func readApp(moduleDir, modulePath string, i int, t toml.Table) (App, []Warning, error) {
	var warnings []Warning
	keys := make([]string, 0, len(t))
	for key := range t {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !appKeys[key] {
			warnings = append(warnings, warnf("soft.toml: the key %q of an [[app]] is not known to this Soft and is left out", key))
		}
	}
	n := i + 1
	cmd, hasCmd, err := stringField(t, n, "cmd")
	if err != nil {
		return App{}, nil, err
	}
	if !hasCmd {
		return App{}, nil, errors.New(TagCmdMissing, "an [[app]] in soft.toml has no cmd", "app", n)
	}
	pkg, ok := packageOf(modulePath, cmd)
	if !ok {
		return App{}, nil, errors.New(TagCmdInvalid, `the cmd of an [[app]] must be "." or a path that starts with "./"`, "app", n, "cmd", cmd)
	}
	app := App{Package: pkg}

	name, hasName, err := stringField(t, n, "name")
	if err != nil {
		return App{}, nil, err
	}
	if !hasName {
		return App{}, nil, errors.New(TagNameMissing, "an [[app]] in soft.toml has no name", "app", n)
	}
	app.Name = name
	if app.Comment, _, err = stringField(t, n, "comment"); err != nil {
		return App{}, nil, err
	}
	if app.Keywords, err = listField(t, n, "keywords"); err != nil {
		return App{}, nil, err
	}
	if app.Categories, err = listField(t, n, "categories"); err != nil {
		return App{}, nil, err
	}
	if app.Terminal, err = boolField(t, n, "terminal"); err != nil {
		return App{}, nil, err
	}
	if app.WMClass, _, err = stringField(t, n, "wm-class"); err != nil {
		return App{}, nil, err
	}
	if err := checkApp(app, "app", n); err != nil {
		return App{}, nil, err
	}

	id, hasID, err := stringField(t, n, "id")
	if err != nil {
		return App{}, nil, err
	}
	if !hasID {
		id = pkgarg.ProgramName(pkg)
	}
	if !ValidID(id) {
		return App{}, nil, errors.New(TagIDInvalid, "the id of an [[app]] must be 1 to 100 letters, digits, ., _ or -, start with a letter or a digit, and not end in .desktop",
			"app", n, "id", id)
	}
	app.ID = id
	w, err := readPlatforms(&app, t, n, hasID)
	if err != nil {
		return App{}, nil, err
	}
	warnings = append(warnings, w...)
	if app.Requires, err = readRequires(modulePath, pkg, t, n); err != nil {
		return App{}, nil, err
	}

	if moduleDir == "" {
		return app, warnings, nil // Parse: no folder to look for icons in
	}
	icons, w, err := iconsOf(moduleDir, t, n)
	if err != nil {
		return App{}, nil, err
	}
	app.Icons = icons
	warnings = append(warnings, w...)
	return app, warnings, nil
}

// readPlatforms reads platforms and android-permissions of the n-th [[app]] into app, whose id
// was given (hasID) or is the program's name: an unknown platform is left out with a warning, and
// an application for Android needs an Android application ID and checked permissions, and one for
// iOS a bundle identifier.
func readPlatforms(app *App, t toml.Table, n int, hasID bool) ([]Warning, error) {
	var warnings []Warning
	names, err := listField(t, n, "platforms")
	if err != nil {
		return nil, err
	}
	if _, given := t["platforms"]; !given {
		names = []string{Computer}
	}
	if len(names) > MaxPlatforms {
		return nil, errors.New(TagTooManyPlatforms, "an application may name 8 platforms at most", "app", n, "count", len(names))
	}
	app.Platforms = []string{}
	for _, p := range names {
		switch {
		case p != PlatformLinux && p != PlatformMacOS && p != PlatformAndroid && p != PlatformIOS:
			warnings = append(warnings, warnf("soft.toml: the platform %q of an [[app]] is not known to this Soft and is left out", p))
		case !slices.Contains(app.Platforms, p):
			app.Platforms = append(app.Platforms, p)
		}
	}
	if app.RunsOn(PlatformIOS) {
		if !hasID {
			return nil, errors.New(TagIOSIDMissing, "an [[app]] for ios needs an id, its bundle identifier", "app", n)
		}
		if len(app.ID) > MaxIDRunes || !validBundleID.MatchString(app.ID) {
			return nil, errors.New(TagIOSIDInvalid, "the id of an [[app]] for ios must be a bundle identifier: two parts or more separated by ., each made of letters, digits and - and not starting with -",
				"app", n, "id", app.ID)
		}
	}
	permissions, err := listField(t, n, "android-permissions")
	if err != nil {
		return nil, err
	}
	if !app.RunsOn(PlatformAndroid) {
		if len(permissions) > 0 {
			warnings = append(warnings, warnf("soft.toml: %s is left out, since the [[app]] %s is not for android", "android-permissions", app.Name))
		}
		return warnings, nil
	}
	if !hasID {
		return nil, errors.New(TagAndroidIDMissing, "an [[app]] for android needs an id, its Android application ID", "app", n)
	}
	if len(app.ID) > MaxIDRunes || !validAndroidID.MatchString(app.ID) {
		return nil, errors.New(TagAndroidIDInvalid, "the id of an [[app]] for android must be an Android application ID: two parts or more separated by ., each starting with a letter and made of letters, digits and _",
			"app", n, "id", app.ID)
	}
	if len(permissions) > MaxPermissions {
		return nil, errors.New(TagTooManyPermissions, "an application may ask for 32 Android permissions at most", "app", n, "count", len(permissions))
	}
	for _, p := range permissions {
		if len(p) > MaxPermissionRunes || !validPermission.MatchString(p) {
			return nil, errors.New(TagPermissionInvalid, "an Android permission must be 1 to 100 letters, digits, . or _", "app", n, "permission", p)
		}
	}
	app.AndroidPermissions = permissions
	return warnings, nil
}

// readRequires reads requires of the n-th [[app]], whose program is pkg: the other programs of
// the same module that the application needs (docs/SPEC.md §8.1, D56). Each is written like cmd,
// so that a module can only name a program of its own, and names one package, never a pattern;
// one given twice counts once.
func readRequires(modulePath, pkg string, t toml.Table, n int) ([]string, error) {
	items, err := listField(t, n, "requires")
	if err != nil {
		return nil, err
	}
	if len(items) > MaxRequires {
		return nil, errors.New(TagTooManyRequires, "an application may require 8 programs at most", "app", n, "count", len(items))
	}
	var out []string
	for _, item := range items {
		required, ok := packageOf(modulePath, item)
		// "..." anywhere makes a pattern of the Go command, which would name every program below it.
		if !ok || strings.Contains(item, "...") {
			return nil, errors.New(TagRequiresInvalid, `a program that an [[app]] requires must be "." or a path that starts with "./", as cmd is`, "app", n, "requires", item)
		}
		if required == pkg {
			return nil, errors.New(TagRequiresItself, "an [[app]] requires its own program", "app", n, "requires", item)
		}
		if !slices.Contains(out, required) {
			out = append(out, required)
		}
	}
	return out, nil
}

// checkApp checks the texts of an application by docs/SPEC.md §8.3, wherever they came from.
// where is the metadata that says which application ("app", n or "file", path).
func checkApp(app App, where ...any) error {
	meta := func(kv ...any) []any { return append(append([]any{}, where...), kv...) }
	if !text(app.Name, 1, MaxNameRunes) {
		return errors.New(TagNameInvalid, "the name of an application must be 1 to 80 characters on one line", meta("name", app.Name)...)
	}
	if !text(app.Comment, 0, MaxCommentRunes) {
		return errors.New(TagCommentInvalid, "the comment of an application must be at most 200 characters on one line", meta("comment", app.Comment)...)
	}
	if len(app.Keywords) > MaxKeywords {
		return errors.New(TagTooManyKeywords, "an application may have 16 keywords at most", meta("count", len(app.Keywords))...)
	}
	for _, k := range app.Keywords {
		if !text(k, 1, MaxKeywordRunes) || strings.Contains(k, ";") {
			return errors.New(TagKeywordInvalid, "a keyword must be 1 to 40 characters on one line, without ;", meta("keyword", k)...)
		}
	}
	if len(app.Categories) > MaxCategories {
		return errors.New(TagTooManyCategories, "an application may have 8 categories at most", meta("count", len(app.Categories))...)
	}
	for _, c := range app.Categories {
		if len(c) > MaxCategoryRunes || !validCategory.MatchString(c) {
			return errors.New(TagCategoryInvalid, "a category must be 1 to 40 letters, digits or -", meta("category", c)...)
		}
	}
	if !text(app.WMClass, 0, MaxWMClassRunes) {
		return errors.New(TagWMClassInvalid, "the window class of an application must be at most 100 characters on one line", meta("wmClass", app.WMClass)...)
	}
	return nil
}

// ValidID says whether s may be the id of an application (docs/SPEC.md §8.3).
func ValidID(s string) bool {
	return len(s) <= MaxIDRunes && validID.MatchString(s) && !strings.HasSuffix(s, ".desktop")
}

// text says whether s is minRunes to maxRunes characters without an unsafe character.
func text(s string, minRunes, maxRunes int) bool {
	n := utf8.RuneCountInString(s)
	return n >= minRunes && n <= maxRunes && !sanitize.HasUnsafe(s)
}

// packageOf turns the cmd of an [[app]] into an import path: "." is the module itself, and
// "./a/b" is the module's path with "/a/b". ok is false for anything else.
func packageOf(modulePath, cmd string) (string, bool) {
	if cmd == "." || cmd == "./" {
		return modulePath, true
	}
	rest, ok := strings.CutPrefix(cmd, "./")
	if !ok || !plainPath(rest) || strings.Contains(rest, "*") {
		return "", false
	}
	return modulePath + "/" + rest, true
}

// plainPath says whether p is a relative path of plain names joined by "/": no empty name, no
// "." or "..", no backslash, no space or control character.
func plainPath(p string) bool {
	if p == "" || strings.ContainsAny(p, `\`) || sanitize.HasUnsafe(p) || strings.ContainsAny(p, " ") {
		return false
	}
	for _, elem := range strings.Split(p, "/") {
		if elem == "" || elem == "." || elem == ".." {
			return false
		}
	}
	return true
}

// stringField reads an optional string of an [[app]].
func stringField(t toml.Table, n int, key string) (string, bool, error) {
	v, ok := t[key]
	if !ok {
		return "", false, nil
	}
	s, ok := v.(string)
	if !ok {
		return "", false, errors.New(TagStringTypeInvalid, "a value of an [[app]] in soft.toml must be a string", "app", n, "key", key)
	}
	return s, true, nil
}

// boolField reads an optional boolean of an [[app]].
func boolField(t toml.Table, n int, key string) (bool, error) {
	v, ok := t[key]
	if !ok {
		return false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, errors.New(TagBoolTypeInvalid, "a value of an [[app]] in soft.toml must be true or false", "app", n, "key", key)
	}
	return b, nil
}

// listField reads an optional list of strings of an [[app]].
func listField(t toml.Table, n int, key string) ([]string, error) {
	v, ok := t[key]
	if !ok {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, errors.New(TagListTypeInvalid, "a value of an [[app]] in soft.toml must be a list of strings", "app", n, "key", key)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, errors.New(TagListItemTypeInvalid, "a value of an [[app]] in soft.toml must be a list of strings", "app", n, "key", key)
		}
		out = append(out, s)
	}
	return out, nil
}

// iconsOf reads icon and icons of an [[app]] and returns the files they name.
func iconsOf(moduleDir string, t toml.Table, n int) ([]string, []Warning, error) {
	var paths []string
	icon, hasIcon, err := stringField(t, n, "icon")
	if err != nil {
		return nil, nil, err
	}
	if hasIcon {
		paths = append(paths, icon)
	}
	switch v := t["icons"].(type) {
	case nil:
	case string:
		paths = append(paths, v)
	default:
		list, err := listField(t, n, "icons")
		if err != nil {
			return nil, nil, err
		}
		paths = append(paths, list...)
	}
	return ResolveIcons(moduleDir, paths, n)
}

// ResolveIcons turns icon paths of a module (with "/" between folders, and "*" in the last
// name of a pattern) into the files they name, absolute and sorted, each once. A pattern that
// matches nothing is a warning; a plain path that does not exist is an error; a link, a folder
// or a file outside the module is refused. n is the [[app]] the paths belong to, for the errors.
func ResolveIcons(moduleDir string, paths []string, n int) ([]string, []Warning, error) {
	root, err := filepath.EvalSymlinks(moduleDir)
	if err != nil {
		return nil, nil, errors.NewErr(TagModuleDirUnresolved, err).SetMetadata("dir", moduleDir)
	}
	var warnings []Warning
	seen := map[string]bool{}
	var files []string
	add := func(file string) error {
		if seen[file] {
			return nil
		}
		seen[file] = true
		files = append(files, file)
		if len(files) > MaxIcons {
			return errors.New(TagTooManyIcons, "an application may have 32 icon files at most", "app", n)
		}
		return nil
	}
	for _, p := range paths {
		if !plainPath(p) || strings.Count(path.Dir(p), "*") > 0 {
			return nil, nil, errors.New(TagIconPathInvalid, "an icon path must be a path of plain names inside the module", "app", n, "path", p)
		}
		if !strings.Contains(p, "*") {
			file := filepath.Join(root, filepath.FromSlash(p))
			if err := checkIconFile(root, file, n, p); err != nil {
				return nil, nil, err
			}
			if err := add(file); err != nil {
				return nil, nil, err
			}
			continue
		}
		matches, err := matchPattern(root, p, n)
		if err != nil {
			return nil, nil, err
		}
		if len(matches) == 0 {
			warnings = append(warnings, warnf("the icon pattern %q matches no file", p))
		}
		for _, file := range matches {
			if err := add(file); err != nil {
				return nil, nil, err
			}
		}
	}
	sort.Strings(files)
	return files, warnings, nil
}

// checkIconFile refuses an icon file that does not exist, is not a regular file (a link or a
// folder), or is outside the module through a linked folder.
func checkIconFile(root, file string, n int, p string) error {
	info, err := os.Lstat(file)
	if os.IsNotExist(err) {
		return errors.New(TagIconMissing, "an icon file named in the manifest does not exist", "app", n, "path", p)
	}
	if err != nil {
		return errors.NewErr(TagIconStatFailed, err).SetMetadata("app", n, "path", p)
	}
	if !info.Mode().IsRegular() {
		return errors.New(TagIconNotFile, "an icon must be a regular file, not a link or a folder", "app", n, "path", p)
	}
	real, err := filepath.EvalSymlinks(file)
	if err != nil || !strings.HasPrefix(real, root+string(filepath.Separator)) {
		return errors.New(TagIconOutside, "an icon file is outside the module", "app", n, "path", p)
	}
	return nil
}

// matchPattern lists the regular files of the module that a pattern names: the folder is plain,
// and "*" in the last name stands for any characters. Entries that are not regular files are
// left out.
func matchPattern(root, p string, n int) ([]string, error) {
	if path.Base(p) == "*" {
		return nil, errors.New(TagIconPatternTooBroad, "an icon pattern must say more of the name than *", "app", n, "path", p)
	}
	dir := filepath.Join(root, filepath.FromSlash(path.Dir(p)))
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.NewErr(TagIconListFailed, err).SetMetadata("app", n, "path", p)
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil || (realDir != root && !strings.HasPrefix(realDir, root+string(filepath.Separator))) {
		return nil, errors.New(TagIconPatternDirListed, "the folder of an icon pattern is outside the module", "app", n, "path", p)
	}
	var out []string
	for _, e := range entries {
		if e.Type().IsRegular() && wildcard(path.Base(p), e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out, nil
}

// wildcard says whether name matches pattern, in which "*" stands for any characters and every
// other character for itself.
func wildcard(pattern, name string) bool {
	parts := strings.Split(pattern, "*")
	if !strings.HasPrefix(name, parts[0]) {
		return false
	}
	name = name[len(parts[0]):]
	last := parts[len(parts)-1]
	for _, part := range parts[1 : len(parts)-1] {
		i := strings.Index(name, part)
		if i < 0 {
			return false
		}
		name = name[i+len(part):]
	}
	return len(parts) == 1 && name == "" || len(parts) > 1 && strings.HasSuffix(name, last)
}
