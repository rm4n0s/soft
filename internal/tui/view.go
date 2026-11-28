package tui

import (
	"fmt"
	"slices"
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
// footer. Above the footer is the lower part: at least a line, and at most maxLower.
const (
	headerLines = 2
	columnLines = 1
	footerLines = 1
	maxLower    = 7
)

// listRows is the number of programs the list draws at once.
func (m *Model) listRows() int {
	return m.height - headerLines - columnLines - footerLines - len(m.lower())
}

// render draws the whole screen.
func (m *Model) render() string {
	if m.width == 0 || m.height == 0 {
		return "" // the size is not known yet
	}
	if m.width < MinWidth || m.height < MinHeight {
		return m.tooSmall()
	}
	pageKeys := [][2]string{{"↑↓", "scroll"}, {"esc", "back"}, {"q", "quit"}}
	switch m.mode {
	case modeOutput:
		return m.drawPage(m.outputPage(), m.outputOffset, pageKeys)
	case modeDetails:
		return m.drawPage(m.detailsPage(), m.detailsOffset, [][2]string{{"↑↓", "scroll"}, {"o", "open"}, {"r", "review"}, {"a", "about"}, {"esc", "back"}, {"q", "quit"}})
	case modeHelp:
		return m.drawPage(helpPage(), m.helpOffset, pageKeys)
	case modeSettings, modeKey, modeText:
		return m.settingsPage()
	case modePick:
		return m.pickPage()
	case modeDiscover:
		return m.discoverPage()
	case modeAsk:
		return m.drawPage(m.questionPage(), 0, [][2]string{{"y", "send"}, {"n", "send nothing"}})
	case modePhoneAsk:
		return m.drawPage(m.phoneQuestionPage(), 0, [][2]string{{"y", "build and install"}, {"n", "build nothing"}})
	case modePhones:
		return m.phonesPage()
	case modeProfiles, modeProfileForm, modeProfileRemove:
		return m.profilesPage()
	case modeInstall, modeRemove, modeQuit:
		if m.base == modePhones {
			return m.phonesPage()
		}
	case modeReport:
		return m.drawPage(m.reportPage(), m.reportOffset, [][2]string{{"↑↓", "scroll"}, {"y", "copy"}, {"esc", "back"}, {"q", "quit"}})
	}
	lower := m.lower()
	lines := make([]string, 0, m.height)
	lines = append(lines, m.header(), "")
	lines = append(lines, m.list()...)
	for len(lines) < m.height-footerLines-len(lower) {
		lines = append(lines, "")
	}
	lines = append(lines, lower...)
	lines = append(lines, m.footer())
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
var columnMin = []int{8, 7, 10, 6, 6}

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
		if len(m.notice) > 0 {
			return nil // the lower part says why
		}
		return []string{m.styles.dim.Render("  Reading the list…")}
	}
	if len(m.programs) == 0 {
		return []string{"", cut("  "+app.NoProgramsWords, m.width)}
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
	rows := m.listRows()
	offset := m.offset // the lower part may have grown since the list was last moved
	if m.selected >= offset+rows {
		offset = m.selected - rows + 1
	}
	end := min(len(m.programs), offset+rows)
	for i := offset; i < end; i++ {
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

// lower is the lower part of the screen, maxLower lines at most and at least one: the install
// field, a question, the running operation, or the notice.
func (m *Model) lower() []string {
	var lines []string
	switch {
	case m.mode == modeInstall:
		hint := "<package>[@<version>], several with spaces, such as github.com/someone/app/cmd/app@latest"
		if d, _ := m.chosenDevice(); m.base == modePhones && d.isIOS {
			hint = "<package>[@<version>] of a Glutter application whose soft.toml lists ios"
		} else if m.base == modePhones {
			hint = "<package>[@<version>] of an application whose soft.toml lists android"
		}
		lines = []string{m.styles.key.Render(m.installLabel()) + m.fieldText(), m.styles.dim.Render(cut(hint, m.width))}
	case m.mode == modeRemove && m.base == modePhones:
		d, _ := m.chosenDevice()
		where := "phone"
		if d.isIOS {
			where = "device"
		}
		lines = []string{m.styles.key.Render(cut("Remove "+sanitize.Display(m.removing, maxCell)+" from "+d.name()+"? Its data on the "+where+" goes with it. y/n", m.width))}
	case m.mode == modeRemove:
		lines = []string{m.styles.key.Render(cut("Remove "+sanitize.Display(m.removing, maxCell)+", its menu entry and its icons? y/n", m.width))}
	case m.mode == modeQuit:
		lines = []string{m.styles.key.Render(cut("Something is running: "+m.op.title+". Cancel it and quit? y/n", m.width))}
	case m.op != nil:
		lines = m.progressLines()
	}
	for _, n := range m.notice {
		text := cut(n.text, m.width)
		if n.failure {
			text = m.styles.failure.Render(text)
		}
		lines = append(lines, text)
	}
	if len(lines) > maxLower {
		lines = append(lines[:maxLower-1], m.styles.dim.Render(cut("… l shows everything", m.width)))
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

// progressLines are the lines of the running operation: what runs, its stage, and the last lines
// the Go command printed.
func (m *Model) progressLines() []string {
	op := m.op
	title := strings.ToUpper(op.title[:1]) + op.title[1:] + "…"
	if m.quitting {
		title = "Cancelling " + op.title + "…"
	}
	lines := []string{m.styles.title.Render(cut(sanitize.Display(title, maxCell), m.width))}
	if op.stage.Stage != "" {
		lines = append(lines, cut(sanitize.Display(op.stage.Subject, maxCell)+": "+app.StageWords(op.stage.Stage), m.width))
	}
	tail := op.output[max(0, len(op.output)-(maxLower-3)):]
	for _, l := range tail {
		lines = append(lines, m.styles.dim.Render(cut("  "+l, m.width)))
	}
	return lines
}

// fieldText is the install field's text, its end shown when it is wider than the screen.
func (m *Model) fieldText() string {
	room := m.width - lenCells(m.installLabel()) - 1
	text := []rune(string(m.field))
	for lipgloss.Width(string(text)) > room {
		text = text[1:]
	}
	return string(text)
}

// cursor is where the terminal's cursor is: at the end of the install field, when it is open.
func (m *Model) cursor() (x, y int, ok bool) {
	if m.width < MinWidth || m.height < MinHeight {
		return 0, 0, false
	}
	if m.mode == modeKey {
		return len(m.fieldLabel()) + lenCells(m.keyFieldText()), m.height - footerLines - len(m.pageNotice()) - 2, true
	}
	if m.mode == modeDiscover && !m.disc.inList {
		return len("Search: ") + lenCells(m.searchFieldText()), 2, true
	}
	if m.mode == modeText {
		label, _ := app.SettingText(m.textKey)
		return lenCells(label+": ") + lenCells(m.textFieldText()), m.height - footerLines - len(m.pageNotice()) - 2, true
	}
	if m.mode != modeInstall {
		return 0, 0, false
	}
	lower := m.lower()
	return lenCells(m.installLabel()) + lipgloss.Width(m.fieldText()), m.height - footerLines - len(lower), true
}

// footer is the last line: the keys of what the screen shows.
func (m *Model) footer() string {
	switch {
	case m.mode == modeInstall:
		return m.keys([][2]string{{"enter", "install"}, {"esc", "cancel"}})
	case m.mode == modeRemove || m.mode == modeQuit:
		return m.keys([][2]string{{"y", "yes"}, {"n", "no"}})
	case m.op != nil:
		return m.keys([][2]string{{"↑↓", "move"}, {"l", "output"}, {"q", "cancel and quit"}})
	case m.failureShown() && m.failedOutput != nil:
		return m.keys(append([][2]string{{"y", "copy the error"}, {"l", "output"}}, listKeys...))
	case m.failureShown():
		return m.keys(append([][2]string{{"y", "copy the error"}}, listKeys...))
	}
	return m.keys(listKeys)
}

// listKeys are the keys the footer names under the list, in the order it names them; "q quit"
// comes last and is always named.
var listKeys = [][2]string{
	{"?", "keys"},
	{"i", "install"},
	{"c", "check"},
	{"u", "update"},
	{"U", "update all"},
	{"d", "remove"},
	{"r", "review"},
	{"a", "about"},
	{"o", "open"},
	{"/", "discover"},
	{"p", "phones"},
	{"enter", "details"},
	{"s", "settings"},
	{"l", "output"},
	{"↑↓", "move"},
}

// keys names keys and what they do, as many as fit, with the last of them always named.
func (m *Model) keys(keys [][2]string) string {
	if len(keys) == 0 {
		return ""
	}
	if !slices.Contains(keys, [2]string{"q", "quit"}) && m.op == nil && m.mode == modeList {
		keys = append(slices.Clone(keys), [2]string{"q", "quit"})
	}
	width := func(k [2]string) int { return lipgloss.Width(k[0]) + 1 + lipgloss.Width(k[1]) }
	used := width(keys[len(keys)-1])
	var parts []string
	for _, k := range keys[:len(keys)-1] {
		if used+2+width(k) > m.width {
			break
		}
		parts = append(parts, m.styles.key.Render(k[0])+" "+m.styles.dim.Render(k[1]))
		used += 2 + width(k)
	}
	k := keys[len(keys)-1]
	parts = append(parts, m.styles.key.Render(k[0])+" "+m.styles.dim.Render(k[1]))
	return strings.Join(parts, "  ")
}

// installLabel is the label of the install field: of the list, or of the Phones page.
func (m *Model) installLabel() string {
	if d, _ := m.chosenDevice(); m.base == modePhones && d.isIOS {
		return "Install on " + d.name() + ": "
	} else if m.base == modePhones {
		return "Install on phone: "
	}
	return "Install: "
}
