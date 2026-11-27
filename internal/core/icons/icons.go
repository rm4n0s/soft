// Package icons reads and checks the icon files of an application and decides where each goes
// in the user's icon theme (docs/SPEC.md §9). It does not scale or convert images.
package icons

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of this package's errors.
const (
	TagStatFailed       = "IconStatFailed"
	TagNotFile          = "IconNotFile"
	TagKindUnknown      = "IconKindUnknown"
	TagPNGInvalid       = "IconPNGInvalid"
	TagPNGTooLarge      = "IconPNGTooLarge"
	TagPNGUndecodable   = "IconPNGUndecodable"
	TagSVGDoctypeSubset = "IconSVGDoctypeSubset"
	TagSecondSVG        = "IconSecondSVG"
	TagSizeTwice        = "IconSizeTwice"
)

// Limits of docs/SPEC.md §9.
const (
	// MaxFileBytes is the size an icon file may have.
	MaxFileBytes = 4 << 20
	// MaxSide is the width and height a PNG may have.
	MaxSide = 4096
)

// ThemeSizes are the sizes of the hicolor theme's folders for PNG icons.
var ThemeSizes = []int{16, 22, 24, 32, 36, 48, 64, 72, 96, 128, 192, 256, 512}

// Kind is the kind of an icon file.
type Kind int

// The kinds of icon files.
const (
	// PNG is a PNG image.
	PNG Kind = iota + 1
	// SVG is an SVG image.
	SVG
)

// File is a checked icon file.
type File struct {
	// Source is the file's path in the module.
	Source string
	// Kind is PNG or SVG, decided by the content.
	Kind Kind
	// Width and Height are a PNG's size; zero for an SVG.
	Width, Height int
	// Data is the file's content.
	Data []byte
}

// Set is the checked icon files of one application.
type Set struct {
	// Files are in the order they were given.
	Files []File
}

// pngSignature starts every PNG file.
var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// Load reads and checks the icon files of one application.
func Load(ctx context.Context, paths []string) (Set, error) {
	var set Set
	svgs := 0
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err != nil {
			return Set{}, errors.NewErr(TagStatFailed, err).SetMetadata("path", path)
		}
		if !info.Mode().IsRegular() {
			return Set{}, errors.New(TagNotFile, "an icon must be a regular file, not a link or a folder", "path", path)
		}
		data, err := storage.ReadFile(ctx, path, MaxFileBytes)
		if err != nil {
			return Set{}, err
		}
		f := File{Source: path, Data: data}
		switch {
		case bytes.HasPrefix(data, pngSignature):
			cfg, err := png.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				return Set{}, errors.NewErr(TagPNGInvalid, err).SetMetadata("path", path)
			}
			if cfg.Width > MaxSide || cfg.Height > MaxSide {
				return Set{}, errors.New(TagPNGTooLarge, "a PNG icon may be 4096 pixels wide and high at most",
					"path", path, "width", cfg.Width, "height", cfg.Height)
			}
			if _, err := png.Decode(bytes.NewReader(data)); err != nil {
				return Set{}, errors.NewErr(TagPNGUndecodable, err).SetMetadata("path", path)
			}
			f.Kind, f.Width, f.Height = PNG, cfg.Width, cfg.Height
		case isSVG(data):
			if hasDoctypeSubset(data) {
				return Set{}, errors.New(TagSVGDoctypeSubset, "an SVG icon may not declare entities in its doctype", "path", path)
			}
			svgs++
			if svgs > 1 {
				return Set{}, errors.New(TagSecondSVG, "an application may have one SVG icon", "path", path)
			}
			f.Kind = SVG
		default:
			return Set{}, errors.New(TagKindUnknown, "an icon must be a PNG or an SVG file", "path", path)
		}
		set.Files = append(set.Files, f)
	}
	return set, nil
}

// isSVG says whether data starts, after a byte order mark, white space, an XML declaration,
// comments and a doctype, with an <svg element.
func isSVG(data []byte) bool {
	s := strings.TrimPrefix(string(data), "\uFEFF")
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		switch {
		case strings.HasPrefix(s, "<?xml"):
			end := strings.Index(s, "?>")
			if end < 0 {
				return false
			}
			s = s[end+2:]
		case strings.HasPrefix(s, "<!--"):
			end := strings.Index(s, "-->")
			if end < 0 {
				return false
			}
			s = s[end+3:]
		case strings.HasPrefix(s, "<!DOCTYPE"):
			end := strings.Index(s, ">")
			if end < 0 {
				return false
			}
			if strings.Contains(s[:end], "[") {
				// An internal subset; the caller refuses it. The rest of the file still says
				// whether it is an SVG.
				close := strings.Index(s, "]>")
				if close < 0 {
					return false
				}
				end = close + 1
			}
			s = s[end+1:]
		default:
			if !strings.HasPrefix(s, "<svg") || len(s) == 4 {
				return false
			}
			next := s[4]
			return next == ' ' || next == '\t' || next == '\r' || next == '\n' || next == '>' || next == '/'
		}
	}
}

// hasDoctypeSubset says whether an SVG declares a doctype with an internal subset, where
// entities would be declared: a toolkit that draws the icon would expand them.
func hasDoctypeSubset(data []byte) bool {
	s := string(data)
	i := strings.Index(s, "<!DOCTYPE")
	if i < 0 {
		return false
	}
	end := strings.Index(s[i:], ">")
	return end >= 0 && strings.Contains(s[i:i+end], "[")
}

// Planned is a file to write for the menu.
type Planned struct {
	// Path is where it goes.
	Path string
	// Data is its content.
	Data []byte
}

// Plan says what to write for the icons of one application.
type Plan struct {
	// Files are the files to write, sorted by path.
	Files []Planned
	// Icon is the value of the menu entry's Icon key: the id when a file went into the theme,
	// a full path for an icon of the application's own, empty when there is none.
	Icon string
	// Best is the file a UI draws for the application: the largest PNG in the theme, else
	// the SVG, else the icon of the application's own; empty when there is none.
	Best string
	// Warnings say what was left out; they are safe to show.
	Warnings []string
}

// Plan decides where each icon goes for the application id, by docs/SPEC.md §9.
func (s Set) Plan(id string, dirs storage.Dirs) (Plan, error) {
	var plan Plan
	theme := dirs.IconThemeDir()
	themed := map[int]File{}
	var others []File
	var svg *File
	for i := range s.Files {
		f := s.Files[i]
		switch {
		case f.Kind == SVG:
			svg = &s.Files[i]
		case f.Width == f.Height && themeSize(f.Width):
			if prev, dup := themed[f.Width]; dup {
				return Plan{}, errors.New(TagSizeTwice, "two PNG icons have the same size",
					"size", f.Width, "path", f.Source, "other", prev.Source)
			}
			themed[f.Width] = f
		default:
			others = append(others, f)
		}
	}
	sizes := make([]int, 0, len(themed))
	for size := range themed {
		sizes = append(sizes, size)
	}
	sort.Ints(sizes)
	for _, size := range sizes {
		dir := fmt.Sprintf("%dx%d", size, size)
		plan.Files = append(plan.Files, Planned{Path: filepath.Join(theme, dir, "apps", id+".png"), Data: themed[size].Data})
	}
	if svg != nil {
		plan.Files = append(plan.Files, Planned{Path: filepath.Join(theme, "scalable", "apps", id+".svg"), Data: svg.Data})
	}
	switch {
	case len(plan.Files) > 0:
		plan.Icon = id
		for _, f := range others {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("the icon %s (%dx%d) is not of a size of the icon theme and is left out",
				sanitize.Display(filepath.Base(f.Source), 100), f.Width, f.Height))
		}
		if len(sizes) > 0 {
			plan.Best = plan.Files[len(sizes)-1].Path
		} else {
			plan.Best = plan.Files[0].Path
		}
	case len(others) > 0:
		largest := others[0]
		for _, f := range others[1:] {
			if f.Width*f.Height > largest.Width*largest.Height {
				largest = f
			}
		}
		path := filepath.Join(dirs.OwnIconsDir(), id+".png")
		plan.Files = append(plan.Files, Planned{Path: path, Data: largest.Data})
		plan.Icon, plan.Best = path, path
	default:
		plan.Warnings = append(plan.Warnings, "the application has no icon")
	}
	sort.Slice(plan.Files, func(i, j int) bool { return plan.Files[i].Path < plan.Files[j].Path })
	return plan, nil
}

// themeSize says whether a side is a size of the hicolor theme.
func themeSize(side int) bool {
	for _, s := range ThemeSizes {
		if s == side {
			return true
		}
	}
	return false
}
