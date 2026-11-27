package desktop

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of the errors of the autostart entry.
const (
	TagAutostartDirUnknown      = "AutostartDirUnknown"
	TagAutostartPathInvalid     = "AutostartPathInvalid"
	TagAutostartProgramMissing  = "AutostartProgramMissing"
	TagAutostartEntryExists     = "AutostartEntryExists"
	TagAutostartDirCreateFailed = "AutostartDirCreateFailed"
	TagAutostartRemoveFailed    = "AutostartRemoveFailed"
	TagAutostartStatFailed      = "AutostartStatFailed"
)

// AutostartFile is the name of Soft's autostart entry.
const AutostartFile = "soft-gsoft.desktop"

// AutostartMarker is the key that marks the autostart entry as Soft's.
const AutostartMarker = "X-Soft-Autostart"

// Autostart writes and removes the entry that starts gsoft at login (docs/SPEC.md §10.1).
type Autostart struct {
	// Dir is the autostart folder.
	Dir string
}

// RenderAutostart writes the autostart entry for gsoft at program; icon is Soft's own icon's
// name, or empty when it is not installed.
func RenderAutostart(program, icon string) []byte {
	var b strings.Builder
	b.WriteString("[Desktop Entry]\nType=Application\nName=Soft\nComment=Install and update Go applications\n")
	b.WriteString("Exec=" + execValue(program) + " --background\n")
	if icon != "" {
		b.WriteString("Icon=" + escapeString(icon) + "\n")
	}
	b.WriteString("Terminal=false\nX-GNOME-Autostart-enabled=true\n" + AutostartMarker + "=gsoft\n")
	return []byte(b.String())
}

// path is the entry's file.
func (a Autostart) path() (string, error) {
	if !filepath.IsAbs(a.Dir) {
		return "", errors.New(TagAutostartDirUnknown, "the autostart folder is not known; set HOME or XDG_CONFIG_HOME", "dir", a.Dir)
	}
	return filepath.Join(a.Dir, AutostartFile), nil
}

// ours reads the entry: exists says whether there is a file, ours whether it has Soft's
// marker, and content is what it holds.
func (a Autostart) ours(ctx context.Context, path string) (exists, ours bool, content []byte, err error) {
	data, err := storage.ReadFile(ctx, path, maxEntryBytes)
	if errors.Is(err, storage.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return false, false, nil, nil // a folder on the way that is a file: no entry either
	}
	if err != nil {
		return false, false, nil, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == AutostartMarker+"=gsoft" {
			return true, true, data, nil
		}
	}
	return true, false, data, nil
}

// Write writes the entry for gsoft at program, which must be a clean absolute path of a file
// that exists. A file of that name that is not Soft's is not written over.
func (a Autostart) Write(ctx context.Context, program, icon string) error {
	path, err := a.path()
	if err != nil {
		return err
	}
	if !filepath.IsAbs(program) || filepath.Clean(program) != program || sanitize.HasUnsafe(program) || sanitize.HasUnsafe(icon) {
		return errors.New(TagAutostartPathInvalid, "the path of gsoft must be a clean absolute path on one line", "program", program)
	}
	info, err := os.Stat(program)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New(TagAutostartProgramMissing, "gsoft is not installed where the autostart entry would start it; install gsoft first",
			"program", program)
	}
	exists, ours, _, err := a.ours(ctx, path)
	if err != nil {
		return err
	}
	if exists && !ours {
		return errors.New(TagAutostartEntryExists, "an autostart entry of that name exists and Soft did not write it", "path", path)
	}
	if err := os.MkdirAll(a.Dir, 0o755); err != nil {
		return errors.NewErr(TagAutostartDirCreateFailed, err).SetMetadata("dir", a.Dir)
	}
	return storage.WriteFileAtomic(ctx, path, RenderAutostart(program, icon), 0o644)
}

// UpToDate says whether the entry exists, is Soft's, and starts gsoft at program with icon.
func (a Autostart) UpToDate(ctx context.Context, program, icon string) (bool, error) {
	path, err := a.path()
	if err != nil {
		return false, err
	}
	_, ours, content, err := a.ours(ctx, path)
	if err != nil {
		return false, err
	}
	return ours && string(content) == string(RenderAutostart(program, icon)), nil
}

// Remove removes the entry when it is Soft's. An entry that is gone, or somebody else's, is
// left as it is.
func (a Autostart) Remove(ctx context.Context) error {
	path, err := a.path()
	if err != nil {
		return err
	}
	if _, err := os.Lstat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return errors.NewErr(TagAutostartStatFailed, err).SetMetadata("path", path)
	}
	_, ours, _, err := a.ours(ctx, path)
	if err != nil || !ours {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return errors.NewErr(TagAutostartRemoveFailed, err).SetMetadata("path", path)
	}
	return nil
}
