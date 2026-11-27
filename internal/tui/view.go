package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// styles are the looks of the TUI. Colors are the terminal's own 16, so that they follow its
// theme; without colors (NO_COLOR) only bold, faint and reverse are left.
type styles struct {
	title, dim, heading, selected, outdated, missing, failure, key lipgloss.Style
}

// newStyles returns the styles, with colors or without.
func newStyles(noColor bool) styles {
	plain := lipgloss.NewStyle()
	s := styles{
		title:    plain.Bold(true),
		dim:      plain.Faint(true),
		heading:  plain.Bold(true),
		selected: plain.Reverse(true),
		outdated: plain.Bold(true),
		missing:  plain.Bold(true),
		failure:  plain.Bold(true),
		key:      plain.Bold(true),
	}
	if noColor {
		return s
	}
	s.title = s.title.Foreground(lipgloss.Color("6"))
	s.outdated = s.outdated.Foreground(lipgloss.Color("3"))
	s.missing = s.missing.Foreground(lipgloss.Color("1"))
	s.failure = s.failure.Foreground(lipgloss.Color("1"))
	s.key = s.key.Foreground(lipgloss.Color("6"))
	return s
}

// The lines that are not the list: the header and a blank line, the column headings, and the
// status line and the footer.
const (
	headerLines = 2
	columnLines = 1
	footerLines = 2
)

// listRows is the number of programs the list draws at once.
func (m *Model) listRows() int {
	return m.height - headerLines - columnLines - footerLines
}

// render draws the whole screen.
func (m *Model) render() string {
	if m.width == 0 || m.height == 0 {
		return "" // the size is not known yet
	}
	if m.width < MinWidth || m.height < MinHeight {
		return m.tooSmall()
	}
	lines := make([]string, 0, m.height)
	lines = append(lines, m.header(), "")
	lines = append(lines, m.list()...)
	for len(lines) < m.height-footerLines {
		lines = append(lines, "")
	}
	lines = append(lines, m.status(), m.footer())
	return strings.Join(lines, "\n")
}

// tooSmall is the screen of a terminal smaller than MinWidth×MinHeight.
func (m *Model) tooSmall() string {
	text := cut("Terminal too small", m.width) + "\n" +
		m.styles.dim.Render(cut(fmt.Sprintf("needs %d×%d, has %d×%d", MinWidth, MinHeight, m.width, m.height), m.width)) + "\n" +
		m.styles.dim.Render(cut("q quits", m.width))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, text)
}

// header is the first line: the name, how many programs there are and how many can be updated.
func (m *Model) header() string {
	if !m.loaded {
		return m.styles.title.Render("Soft")
	}
	updates := 0
	for _, p := range m.programs {
		if app.ProgramState(p) == app.Outdated {
			updates++
		}
	}
	counts := count(len(m.programs), "program", "programs")
	if updates > 0 {
		counts += ", " + count(updates, "update available", "updates available")
	}
	return m.styles.title.Render("Soft") + "  " + m.styles.dim.Render(cut(counts, m.width-len("Soft  ")))
}

// count says n things: "no programs", "1 program", "3 programs".
func count(n int, one, many string) string {
	switch n {
	case 0:
		return "no " + many
	case 1:
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// The columns of the list.
var columnHeadings = []string{"NAME", "VERSION", "STATE", "MENU"}

// columnMin are the narrowest the columns are cut to.
var columnMin = []int{8, 7, 10, 6}

// maxCell is the most characters a cell keeps before it is fitted to its column.
const maxCell = 200

// The space between columns and the selection mark in front of a row.
const (
	columnGap = 2
	markWidth = 2
)

// list draws the column headings and the visible rows.
func (m *Model) list() []string {
	if !m.loaded {
		if m.failure != "" {
			return nil // the status line says why
		}
		return []string{m.styles.dim.Render("  Reading the list…")}
	}
	if len(m.programs) == 0 {
		return []string{"", cut("  No programs are installed by Soft.", m.width)}
	}
	cells := make([][]string, len(m.programs))
	for i, p := range m.programs {
		menu := ""
		if p.Desktop != nil {
			menu = p.Desktop.Name
		}
		cells[i] = []string{
			sanitize.Display(p.Name, maxCell), sanitize.Display(p.Version, maxCell),
			sanitize.Display(app.ProgramStateWords(p), maxCell), sanitize.Display(menu, maxCell),
		}
	}
	widths := columnWidths(columnHeadings, cells, m.width-markWidth)
	lines := []string{m.styles.heading.Render(row("  ", columnHeadings, widths))}
	end := min(len(m.programs), m.offset+m.listRows())
	for i := m.offset; i < end; i++ {
		lines = append(lines, m.programRow(i, cells[i], widths))
	}
	return lines
}

// programRow draws the row of the program at i.
func (m *Model) programRow(i int, cells []string, widths []int) string {
	if i == m.selected {
		line := row("> ", cells, widths)
		return m.styles.selected.Render(line + strings.Repeat(" ", max(0, m.width-lipgloss.Width(line))))
	}
	line := row("  ", cells, widths)
	switch app.ProgramState(m.programs[i]) {
	case app.Outdated:
		return m.styles.outdated.Render(line)
	case app.Missing:
		return m.styles.missing.Render(line)
	}
	return line
}

// row puts cells into columns of widths behind a mark, cutting what is too long.
func row(mark string, cells []string, widths []int) string {
	var b strings.Builder
	b.WriteString(mark)
	for i, cell := range cells {
		text := cut(cell, widths[i])
		b.WriteString(text)
		if i < len(cells)-1 {
			b.WriteString(strings.Repeat(" ", widths[i]-lipgloss.Width(text)+columnGap))
		}
	}
	return b.String()
}

// columnWidths gives each column the width of its widest cell, and, when they do not fit into
// width, takes from the widest column first, down to its minimum.
func columnWidths(headings []string, cells [][]string, width int) []int {
	widths := make([]int, len(headings))
	for i, h := range headings {
		widths[i] = lipgloss.Width(h)
	}
	for _, r := range cells {
		for i, c := range r {
			widths[i] = max(widths[i], lipgloss.Width(c))
		}
	}
	room := width - columnGap*(len(headings)-1)
	for {
		total := 0
		for _, w := range widths {
			total += w
		}
		if total <= room {
			return widths
		}
		widest := -1
		for i, w := range widths {
			if w > columnMin[i] && (widest < 0 || w > widths[widest]) {
				widest = i
			}
		}
		if widest < 0 {
			return widths // every column is at its minimum; the last ones are cut by the screen
		}
		widths[widest]--
	}
}

// cut shortens s to width cells, ending with "…" when it was cut.
func cut(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	if width <= 0 {
		return ""
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		w := lipgloss.Width(string(r))
		if used+w > width-1 {
			break
		}
		b.WriteRune(r)
		used += w
	}
	return b.String() + "…"
}

// status is the line above the footer: the last failure, else nothing.
func (m *Model) status() string {
	if m.failure == "" {
		return ""
	}
	first, _, _ := strings.Cut(m.failure, "\n")
	return m.styles.failure.Render(cut(first, m.width))
}

// The keys the footer names, in the order it names them.
var footerKeys = [][2]string{
	{"↑↓", "move"},
	{"q", "quit"},
}

// footer is the last line: the keys.
func (m *Model) footer() string {
	parts := make([]string, 0, len(footerKeys))
	used := 0
	for _, k := range footerKeys {
		w := lipgloss.Width(k[0]) + 1 + lipgloss.Width(k[1])
		if used > 0 {
			w += 2
		}
		if used+w > m.width {
			break
		}
		parts = append(parts, m.styles.key.Render(k[0])+" "+m.styles.dim.Render(k[1]))
		used += w
	}
	return strings.Join(parts, "  ")
}
