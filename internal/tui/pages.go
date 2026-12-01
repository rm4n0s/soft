package tui

import (
	"strings"
	"time"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// page is a screen of lines that scrolls: the details of a program, the keys, the output.
type page struct {
	// title and subtitle make the first line.
	title, subtitle string
	lines           []string
	// empty is said when there are no lines.
	empty string
}

// pageRows is the number of lines a page draws at once.
func (m *Model) pageRows() int {
	return m.height - headerLines - footerLines - len(m.pageNotice())
}

// scroll moves an offset by a key over a page of n lines; -1 is "at the end, following it" and
// follow says whether the page follows its end at all.
func (m *Model) scroll(offset *int, k string, n int, follow bool) {
	rows := m.pageRows()
	last := max(0, n-rows)
	o := *offset
	if o < 0 {
		o = last
	}
	switch k {
	case "up", "k":
		o--
	case "down", "j":
		o++
	case "pgup":
		o -= rows
	case "pgdown":
		o += rows
	case "home":
		o = 0
	case "end":
		o = last
	}
	o = max(0, min(o, last))
	if follow && o == last {
		o = -1
	}
	*offset = o
}

// drawPage draws a page from offset (-1: its end) with the keys of its footer.
func (m *Model) drawPage(p page, offset int, keys [][2]string) string {
	head := m.styles.title.Render(p.title)
	if p.subtitle != "" {
		head += "  " + m.styles.dim.Render(cut(p.subtitle, m.width-lenCells(p.title)-2))
	}
	lines := []string{head, ""}
	rows := m.pageRows()
	if offset < 0 {
		offset = max(0, len(p.lines)-rows)
	}
	end := min(len(p.lines), offset+rows)
	for _, l := range p.lines[min(offset, end):end] {
		lines = append(lines, cut(l, m.width))
	}
	if len(p.lines) == 0 && p.empty != "" {
		lines = append(lines, m.styles.dim.Render(cut("  "+p.empty, m.width)))
	}
	notice := m.pageNotice()
	for len(lines) < m.height-footerLines-len(notice) {
		lines = append(lines, "")
	}
	lines = append(lines, notice...)
	lines = append(lines, m.keys(keys))
	return strings.Join(lines, "\n")
}

// pageNotice is the notice under a page: a failure, or a refusal.
func (m *Model) pageNotice() []string {
	var lines []string
	for _, n := range m.notice {
		text := cut(n.text, m.width)
		if n.failure {
			text = m.styles.failure.Render(text)
		}
		lines = append(lines, text)
	}
	if len(lines) > maxLower {
		lines = lines[len(lines)-maxLower:]
	}
	return lines
}

// lenCells is the width of a text without styles.
func lenCells(s string) int {
	return len([]rune(s))
}

// outputPage is the page of the last operation's output.
func (m *Model) outputPage() page {
	op := m.last
	state := "ended"
	if !op.ended {
		state = "running"
	}
	return page{title: "Output", subtitle: sanitize.Display(op.title, maxCell) + " (" + state + ")", lines: op.output, empty: "Nothing was printed."}
}

// detailsPage is the page of everything the list holds about the program named.
func (m *Model) detailsPage() page {
	var p *app.Program
	for i := range m.programs {
		if m.programs[i].Name == m.details {
			p = &m.programs[i]
		}
	}
	if p == nil {
		return page{title: "Details", empty: "The program is no longer installed by Soft."}
	}
	safe := func(s string) string { return sanitize.Display(s, maxCell) }
	field := func(label, value string) string {
		return "  " + label + strings.Repeat(" ", max(1, 14-len(label))) + value
	}
	state := app.ProgramStateWords(*p)
	if state == "" {
		state = "not checked yet"
	}
	lines := []string{
		field("name", safe(p.Name)),
		field("state", safe(state)),
		field("version", safe(p.Version)),
		field("query", safe(p.Query)),
		field("package", safe(p.Package)),
		field("module", safe(p.Module)),
		field("built with", safe(p.Toolchain)),
		field("file", safe(p.Path)+missingNote(p.Missing)),
		field("installed", m.when(p.InstalledAt)),
		field("updated", m.when(p.UpdatedAt)),
		field("checked", m.when(p.CheckedAt)),
	}
	if names := app.RequiredPrograms(p.Requires); len(names) > 0 {
		lines = append(lines, field("requires", safe(strings.Join(names, ", "))))
	}
	switch {
	case p.Desktop != nil:
		lines = append(lines, field("menu entry", safe(p.Desktop.Name)+" ("+safe(p.Desktop.ID)+")"))
		if p.Desktop.Comment != "" {
			lines = append(lines, field("comment", safe(p.Desktop.Comment)))
		}
	case p.NoDesktop:
		lines = append(lines, field("menu entry", "none: installed with --no-desktop"))
	default:
		lines = append(lines, field("menu entry", "none: the module names no desktop application"))
	}
	if len(p.Files) > 0 {
		lines = append(lines, "", "  Files Soft wrote for the menu:")
		for _, f := range p.Files {
			lines = append(lines, "    "+safe(f))
		}
	}
	lines = append(lines, m.detailsReports(p.Name)...)
	return page{title: "Details", subtitle: safe(p.Name), lines: lines}
}

// missingNote says that a program's file is gone.
func missingNote(missing bool) string {
	if missing {
		return " (missing: u installs it again)"
	}
	return ""
}

// when writes a time for the details.
func (m *Model) when(t time.Time) string {
	return app.WhenWords(t, m.now())
}

// helpPage is the page of every key.
func helpPage() page {
	keys := [][2]string{
		{"↑ ↓  k j", "move in the list"},
		{"PgUp PgDn", "move a page"},
		{"Home End", "go to the first or the last program"},
		{"Enter", "details of the selected program"},
		{"i", "install: type <package>[@<version>] or a repository, then Enter"},
		{"c", "look for updates"},
		{"u", "update the selected program"},
		{"U", "update every program"},
		{"d", "remove the selected program, its menu entry and icons (asks)"},
		{"r", "review the selected program's code with Claude (asks)"},
		{"a", "find out about the selected program and its developer (asks)"},
		{"o", "open the selected program (in a new terminal when it needs one)"},
		{"/", "discover: your profiles' apps, and a search of GitHub"},
		{"Ctrl+P", "on Discover: the profiles, with tokens for private repositories"},
		{"p", "phones, iPhones, iPads and Simulators: the apps Soft installed"},
		{"l", "the whole output of the last install, check, update or remove"},
		{"y  Ctrl+Y", "copy the error shown (Ctrl+Y also while typing in a field)"},
		{"y", "on a report: copy the whole report"},
		{"s", "settings"},
		{"?", "these keys"},
		{"Esc", "back"},
		{"q  Ctrl+C", "quit (asks while something runs; quitting cancels it)"},
	}
	lines := make([]string, 0, len(keys)+3)
	for _, k := range keys {
		lines = append(lines, "  "+k[0]+strings.Repeat(" ", max(1, 12-lenCells(k[0])))+k[1])
	}
	lines = append(lines, "", "  One install, check, update or remove runs at a time.",
		"  Soft never installs an update by itself; see s for when it looks for them.")
	return page{title: "Keys", lines: lines}
}
