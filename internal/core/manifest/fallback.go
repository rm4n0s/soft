package manifest

import (
	"context"
	"os"
	"path/filepath"
	"sort"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of the errors of the fallback layout.
const (
	TagFallbackGroupMissing    = "FallbackGroupMissing"
	TagFallbackTypeInvalid     = "FallbackTypeInvalid"
	TagFallbackNameMissing     = "FallbackNameMissing"
	TagFallbackTerminalInvalid = "FallbackTerminalInvalid"
	TagFallbackIDInvalid       = "FallbackIDInvalid"
	TagFallbackModuleDir       = "FallbackModuleDirInvalid"
	TagFallbackIconStatFailed  = "FallbackIconStatFailed"
)

// takenKeys are the keys of [Desktop Entry] that Soft takes from a module's .desktop file
// (docs/SPEC.md §8.4). Every other key is left out, Exec and the like among them (D10).
var takenKeys = map[string]bool{
	"Type": true, "Name": true, "Comment": true, "Categories": true, "Keywords": true, "Terminal": true,
	"StartupWMClass": true, "Version": true,
}

// Program is a program that an install built: the name of its file and its package.
type Program struct {
	// Name is the program's file name.
	Name string
	// Package is the import path of its main package.
	Package string
}

// Fallback reads packaging/<name>.desktop of the module in moduleDir for the program, and
// finds its icons in the conventional places. It returns nil, with no error, when the module has
// no such file: the program then gets no menu entry.
func Fallback(ctx context.Context, moduleDir string, program Program) (*App, []Warning, error) {
	if !filepath.IsAbs(moduleDir) {
		return nil, nil, errors.New(TagFallbackModuleDir, "the module's folder is not an absolute path", "dir", moduleDir)
	}
	if !ValidID(program.Name) {
		// The name is the id, and the menu entry's file name.
		return nil, nil, errors.New(TagFallbackIDInvalid, "the program's name cannot name a menu entry", "program", program.Name)
	}
	rel := "packaging/" + program.Name + ".desktop"
	data, err := storage.ReadFile(ctx, filepath.Join(moduleDir, filepath.FromSlash(rel)), MaxManifestBytes)
	if errors.Is(err, storage.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	file, err := parseDesktopFile(data)
	if err != nil {
		return nil, nil, err
	}
	entry, ok := file["Desktop Entry"]
	if !ok {
		return nil, nil, errors.New(TagFallbackGroupMissing, "the .desktop file has no [Desktop Entry] group", "file", rel)
	}
	if entry["Type"] != "Application" {
		return nil, nil, errors.New(TagFallbackTypeInvalid, "the .desktop file is not of the type Application", "file", rel, "type", entry["Type"])
	}
	name, ok := entry["Name"]
	if !ok {
		return nil, nil, errors.New(TagFallbackNameMissing, "the .desktop file has no Name", "file", rel)
	}
	app := App{
		Package:    program.Package,
		ID:         program.Name,
		Name:       desktopString(name),
		Comment:    desktopString(entry["Comment"]),
		Categories: desktopList(entry["Categories"]),
		Keywords:   desktopList(entry["Keywords"]),
		WMClass:    desktopString(entry["StartupWMClass"]),
		Platforms:  []string{PlatformLinux}, // the packaging/ layout is for the computer only (docs/SPEC.md §8.4)
	}
	switch entry["Terminal"] {
	case "", "false":
	case "true":
		app.Terminal = true
	default:
		return nil, nil, errors.New(TagFallbackTerminalInvalid, "Terminal must be true or false", "file", rel, "terminal", entry["Terminal"])
	}
	if err := checkApp(app, "file", rel); err != nil {
		return nil, nil, err
	}
	var warnings []Warning
	keys := make([]string, 0, len(entry))
	for key := range entry {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !takenKeys[key] {
			warnings = append(warnings, warnf("%s: the key %q is left out", rel, key))
		}
	}
	icons, err := fallbackIcons(moduleDir, program.Name)
	if err != nil {
		return nil, nil, err
	}
	app.Icons = icons
	return &app, warnings, nil
}

// fallbackIcons finds the icons of the packaging/ layout: packaging/icons/<name>-*.png and
// packaging/icons/<name>.png, and the first that exists of packaging/icons/<name>.svg,
// packaging/<name>.svg and packaging/logo.svg.
func fallbackIcons(moduleDir, name string) ([]string, error) {
	paths := []string{"packaging/icons/" + name + "-*.png"}
	exists := func(rel string) (bool, error) {
		_, err := os.Lstat(filepath.Join(moduleDir, filepath.FromSlash(rel)))
		if os.IsNotExist(err) {
			return false, nil
		}
		if err != nil {
			return false, errors.NewErr(TagFallbackIconStatFailed, err).SetMetadata("path", rel)
		}
		return true, nil
	}
	png := "packaging/icons/" + name + ".png"
	ok, err := exists(png)
	if err != nil {
		return nil, err
	}
	if ok {
		paths = append(paths, png)
	}
	for _, svg := range []string{"packaging/icons/" + name + ".svg", "packaging/" + name + ".svg", "packaging/logo.svg"} {
		ok, err := exists(svg)
		if err != nil {
			return nil, err
		}
		if ok {
			paths = append(paths, svg)
			break
		}
	}
	// A pattern that matches nothing is no news here: the layout is a guess, not the author's word.
	icons, _, err := ResolveIcons(moduleDir, paths, 0)
	return icons, err
}

// For gives the desktop application of each program an install built from the module in
// moduleDir: from its soft.toml when it has one, else from the packaging/ layout. A program
// without an application, or whose application does not run on linux, is not in the map.
func For(ctx context.Context, moduleDir, modulePath string, programs []Program) (map[string]App, []Warning, error) {
	apps, warnings, found, err := Read(ctx, moduleDir, modulePath)
	if err != nil {
		return nil, nil, err
	}
	out := map[string]App{}
	if found {
		byPackage := map[string]App{}
		for _, app := range apps {
			if app.RunsOn(PlatformLinux) {
				byPackage[app.Package] = app
			}
		}
		for _, p := range programs {
			if app, ok := byPackage[p.Package]; ok {
				out[p.Name] = app
			}
		}
		return out, warnings, nil
	}
	for _, p := range programs {
		app, w, err := Fallback(ctx, moduleDir, p)
		if err != nil {
			return nil, nil, err
		}
		if app != nil {
			out[p.Name] = *app
		}
		warnings = append(warnings, w...)
	}
	return out, warnings, nil
}
