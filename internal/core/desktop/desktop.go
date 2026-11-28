// Package desktop puts applications into the desktop's menu and takes them out again
// (docs/SPEC.md §10): the menu entry and the icons in the user's data folder. It never writes
// over a file that Soft did not write for the same program.
package desktop

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// The Tags of this package's errors, on every system.
const (
	TagExecPathInvalid    = "DesktopExecPathInvalid"
	TagIDInvalid          = "DesktopIDInvalid"
	TagEntryExists        = "DesktopEntryExists"
	TagIconExists         = "IconExists"
	TagCheckStatFailed    = "DesktopCheckStatFailed"
	TagDirCreateFailed    = "DesktopDirCreateFailed"
	TagRemoveFailed       = "DesktopRemoveFailed"
	TagRemovePathOutside  = "DesktopRemovePathOutside"
	TagTouchFailed        = "DesktopTouchFailed"
	TagInstallCancelled   = "DesktopInstallCancelled"
	TagRemoveCancelled    = "DesktopRemoveCancelled"
	TagCheckCancelled     = "DesktopCheckCancelled"
	TagIconPlanOutside    = "DesktopIconPlanOutside"
	TagEntryValueInvalid  = "DesktopEntryValueInvalid"
	TagProgramNameInvalid = "DesktopProgramNameInvalid"
)

// Entry is what a menu entry says.
type Entry struct {
	// ID names the entry's file, <id>.desktop.
	ID string
	// Program is the name of the program's file; X-Soft-Program says it.
	Program string
	// Package is the program's package; X-Soft-Package says it.
	Package string
	// Exec is the full path of the installed program.
	Exec string
	// Name, Comment, Categories, Keywords, Terminal and WMClass come from the application.
	Name       string
	Comment    string
	Categories []string
	Keywords   []string
	Terminal   bool
	WMClass    string
	// Icon is the value of the Icon key (icons.Plan.Icon); empty for none.
	Icon string
}

// Desktop writes and removes the menu entries and icons of applications.
type Desktop interface {
	// Check fails, changing nothing, when a file that Install would write exists and is not one
	// of owned: the files Soft's list holds for this very program.
	Check(ctx context.Context, e Entry, plan icons.Plan, owned []string) error
	// Install writes the icons and the menu entry, removes the files of owned that are not
	// part of the new ones, and returns every file it wrote, sorted. When it fails, the files it
	// wrote that were not owned are removed again.
	Install(ctx context.Context, e Entry, plan icons.Plan, owned []string) ([]string, error)
	// Remove removes the files Soft wrote for a program: the menu entry only while it still names
	// the program. A file that is gone already is no error.
	Remove(ctx context.Context, program string, files []string) error
}

// maxEntryBytes bounds what is read of a menu entry (or an app bundle's Info.plist, or the
// autostart entry) before it is removed or written over.
const maxEntryBytes = 64 << 10

// within says whether path is inside dir.
func within(path, dir string) bool {
	return strings.HasPrefix(path, dir+string(filepath.Separator))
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

// MarkerKey is the key that marks a menu entry as Soft's and names its program.
const MarkerKey = "X-Soft-Program"

// Render writes a menu entry (docs/SPEC.md §10). The values must have been checked
// (manifest.checkApp); Render escapes them all the same.
func Render(e Entry) []byte {
	var b strings.Builder
	line := func(key, value string) {
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(value)
		b.WriteByte('\n')
	}
	b.WriteString("[Desktop Entry]\n")
	line("Type", "Application")
	line("Name", escapeString(e.Name))
	if e.Comment != "" {
		line("Comment", escapeString(e.Comment))
	}
	line("Exec", execValue(e.Exec))
	line("TryExec", escapeString(e.Exec))
	if e.Icon != "" {
		line("Icon", escapeString(e.Icon))
	}
	if len(e.Categories) > 0 {
		line("Categories", listValue(e.Categories))
	}
	if len(e.Keywords) > 0 {
		line("Keywords", listValue(e.Keywords))
	}
	if e.Terminal {
		line("Terminal", "true")
	} else {
		line("Terminal", "false")
	}
	if e.WMClass != "" {
		line("StartupWMClass", escapeString(e.WMClass))
	}
	line(MarkerKey, escapeString(e.Program))
	line("X-Soft-Package", escapeString(e.Package))
	return []byte(b.String())
}

// escapeString escapes a string value: a backslash, and the control characters that would end
// the line.
func escapeString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`)
	s = r.Replace(s)
	if strings.HasPrefix(s, " ") {
		s = `\s` + s[1:]
	}
	return s
}

// listValue writes a list: each item escaped, with "\;" for a ";", and ";" after each.
func listValue(items []string) string {
	var b strings.Builder
	for _, item := range items {
		b.WriteString(strings.ReplaceAll(escapeString(item), ";", `\;`))
		b.WriteByte(';')
	}
	return b.String()
}

// reservedInExec are the characters that make an argument of Exec need quotes.
const reservedInExec = " \t\n\"'\\><~|&;$*?#()`"

// execValue writes Exec for a program with no arguments: "%" doubled, the path quoted when it
// holds a reserved character (with ", `, $ and \ escaped inside the quotes), then escaped as a
// string value.
func execValue(path string) string {
	p := strings.ReplaceAll(path, "%", "%%")
	if strings.ContainsAny(p, reservedInExec) {
		inner := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(p)
		p = `"` + inner + `"`
	}
	return escapeString(p)
}
