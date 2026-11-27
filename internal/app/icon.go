package app

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// Icon is the picture of a program's menu entry, as the desktop app draws it.
type Icon struct {
	// Data is the content of the file.
	Data []byte
	// SVG says that Data is an SVG document; otherwise it is a PNG.
	SVG bool
}

// iconFile picks the file a UI draws for a program among the icons Soft wrote into the icon
// theme folder: the SVG, else the largest PNG. It returns "" when there is none.
func iconFile(p Program, themeDir string) (path string, svg bool) {
	best := 0
	for _, f := range p.Files {
		rel, err := filepath.Rel(themeDir, f)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue // only the icons Soft wrote into the theme
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) != 3 || parts[1] != "apps" {
			continue
		}
		switch {
		case parts[0] == "scalable" && strings.HasSuffix(f, ".svg"):
			return f, true
		case strings.HasSuffix(f, ".png"):
			size, _, _ := strings.Cut(parts[0], "x")
			if n, err := strconv.Atoi(size); err == nil && n > best {
				best, path = n, f
			}
		}
	}
	return path, false
}

// ProgramIcon reads the icon of a program's menu entry, for the desktop app to draw. A program
// without one, or whose file is gone, has none: ok is false and the error nil.
func (a *App) ProgramIcon(ctx context.Context, p Program) (icon Icon, ok bool, err error) {
	path, svg := iconFile(p, a.Dirs().IconThemeDir())
	if path == "" {
		return Icon{}, false, nil
	}
	data, err := storage.ReadFile(ctx, path, icons.MaxFileBytes)
	if errors.Is(err, storage.ErrNotExist) {
		return Icon{}, false, nil
	}
	if err != nil {
		return Icon{}, false, err
	}
	return Icon{Data: data, SVG: svg}, true, nil
}
