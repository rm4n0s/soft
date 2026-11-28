package tui

import (
	"context"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/store"
)

// discover is the state of the Discover page (docs/SPEC.md §22).
type discover struct {
	// field is the search field's text; all says that it searches all Go repositories.
	field []rune
	all   bool
	// inList says that the keys move in the results; otherwise they type into the field.
	inList bool
	// loaded says that the profiles' list was asked for once; loading that a search runs, seq
	// numbers the searches so that an older answer is left out.
	loaded, loading bool
	seq             int
	// title says what the results are; total how many GitHub counts; cut that GitHub's limit
	// left some of the profiles' repositories out.
	title   string
	results []app.Result
	total   int
	cut     bool
	// tokens are what the profiles' tokens read in the last profiles' list.
	tokens []app.TokenFound
	// failure is the sentence of why the last search failed.
	failure string
	// selected is the selected result; offset the first one drawn.
	selected, offset int
}

// discoverMsg is the answer of a search.
type discoverMsg struct {
	seq     int
	title   string
	results []app.Result
	total   int
	cut     bool
	tokens  []app.TokenFound
	err     error
}

// profilesTitle is the title of the profiles' repositories.
const profilesTitle = "From your profiles"

// resultLines is how many lines a result takes.
const resultLines = 2

// openDiscover shows the Discover page; the profiles and their repositories are read the first
// time.
func (m *Model) openDiscover() tea.Cmd {
	m.mode = modeDiscover
	if m.disc.loaded {
		return nil
	}
	m.disc.loaded = true
	return tea.Batch(m.loadProfiles(), m.runSearch())
}

// runSearch returns the command that searches for what the field holds, among soft-app
// repositories or all Go ones, and reads the results' soft.toml and go.mod; an empty field among
// soft-app repositories is the profiles' list.
func (m *Model) runSearch() tea.Cmd {
	m.disc.seq++
	seq, words, all := m.disc.seq, strings.TrimSpace(string(m.disc.field)), m.disc.all
	m.disc.loading, m.disc.failure = true, ""
	featured := words == "" && !all
	title := profilesTitle
	switch {
	case featured:
	case words == "":
		title = "All Go repositories"
	default:
		title = "Results for " + strconv.Quote(sanitize.Display(words, 80))
	}
	var results []app.Result
	var total int
	var cutList bool
	var tokens []app.TokenFound
	run := errors.Async(func() error {
		var found app.Results
		var err error
		if featured {
			found, err = m.app.FromProfiles(m.ctx)
		} else {
			found, err = m.app.Search(m.ctx, words, all, 1)
		}
		if err != nil {
			return err
		}
		var inspect []app.InspectOpts
		if featured {
			inspect = append(inspect, app.InspectOpts{All: true}) // the profiles' list, all of it
		}
		results, total, cutList, tokens = m.app.Inspect(m.ctx, found.Results, inspect...), found.Total, found.Cut, found.Tokens
		return nil
	})
	return func() tea.Msg {
		err := run()
		return discoverMsg{seq: seq, title: title, results: results, total: total, cut: cutList, tokens: tokens, err: err}
	}
}

// receiveDiscover takes the answer of the last search.
func (m *Model) receiveDiscover(msg discoverMsg) {
	if msg.seq != m.disc.seq {
		return // an older search: a newer one was sent since
	}
	m.disc.loading = false
	m.disc.selected, m.disc.offset = 0, 0
	if msg.err != nil {
		m.lastErr, m.disc.failure = msg.err, app.Message(msg.err)
		m.disc.results, m.disc.total, m.disc.cut, m.disc.tokens = nil, 0, false, nil
		m.disc.inList = false
		return
	}
	m.disc.title, m.disc.results, m.disc.total, m.disc.cut, m.disc.tokens = msg.title, msg.results, msg.total, msg.cut, msg.tokens
	if len(m.disc.results) == 0 {
		m.disc.inList = false
	}
}

// discoverKey handles a key on the Discover page.
func (m *Model) discoverKey(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	switch k {
	case "esc":
		m.mode = modeList
		return nil
	case "tab":
		m.disc.all = !m.disc.all
		return m.runSearch()
	case "ctrl+p":
		return m.openProfiles()
	}
	if !m.disc.inList {
		switch k {
		case "enter":
			return m.runSearch()
		case "down":
			if len(m.disc.results) > 0 {
				m.disc.inList = true
			}
		case "backspace":
			if len(m.disc.field) > 0 {
				m.disc.field = m.disc.field[:len(m.disc.field)-1]
			}
		case "ctrl+u":
			m.disc.field = nil
		default:
			if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
				m.typeSearch(msg.Text)
			}
		}
		return nil
	}
	d := &m.disc
	last := len(d.results) - 1
	switch k {
	case "up", "k":
		if d.selected == 0 {
			d.inList = false
		}
		d.selected = max(0, d.selected-1)
	case "down", "j":
		d.selected = min(last, d.selected+1)
	case "pgup":
		d.selected = max(0, d.selected-m.resultRows())
	case "pgdown":
		d.selected = min(last, d.selected+m.resultRows())
	case "home":
		d.selected = 0
	case "end":
		d.selected = last
	case "/":
		d.inList = false
	case "P":
		return m.openProfiles()
	case "q":
		return m.quit()
	case "enter":
		return m.installResult()
	case "r":
		return m.askResult(store.ReportReview)
	case "a":
		return m.askResult(store.ReportAbout)
	}
	return nil
}

// typeSearch adds text to the search field, leaving out what is not printable on one line.
func (m *Model) typeSearch(text string) {
	for _, r := range text {
		if len(m.disc.field) >= app.MaxSearchRunes {
			return
		}
		if r == '\n' || r == '\t' {
			r = ' '
		}
		if isPrintable(r) {
			m.disc.field = append(m.disc.field, r)
		}
	}
}

// selectedResult is the selected result; ok is false when there is none.
func (m *Model) selectedResult() (app.Result, bool) {
	if m.disc.selected < len(m.disc.results) {
		return m.disc.results[m.disc.selected], true
	}
	return app.Result{}, false
}

// installResult installs the selected result's module through the picker, as an install of its
// module path at latest; the list shows the install.
func (m *Model) installResult() tea.Cmd {
	r, ok := m.selectedResult()
	if !ok {
		return nil
	}
	module, err := r.InstallModule()
	if err != nil {
		m.fail(err)
		return nil
	}
	if m.op != nil {
		m.notice = []noticeLine{{text: "Wait until " + m.op.title + " has ended: one thing at a time."}}
		return nil
	}
	m.mode = modeList
	return m.startInstall([]string{module})
}

// askResult reviews the selected result's module (kind store.ReportReview) or finds out about
// it, before it is installed; its report page goes back to Discover.
func (m *Model) askResult(kind string) tea.Cmd {
	r, ok := m.selectedResult()
	if !ok {
		return nil
	}
	module, err := r.InstallModule()
	if err != nil {
		m.fail(err)
		return nil
	}
	if m.op != nil {
		m.notice = []noticeLine{{text: "Wait until " + m.op.title + " has ended: one thing at a time."}}
		return nil
	}
	title, run := "reviewing "+module, m.app.ReviewModule
	if kind == store.ReportAbout {
		title, run = "finding out about "+module, m.app.AboutModule
	}
	var report app.Report
	cmd := m.start(title, func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		rep, err := run(ctx, module, "", ask.confirm, progress)
		if err != nil {
			return nil, err
		}
		report = rep // read on the UI thread after the operation's end came through its channel
		return nil, nil
	})
	m.op.onDone = func() { m.showReport(report) }
	m.back = modeDiscover
	return cmd
}

// resultRows is how many results the page draws at once.
func (m *Model) resultRows() int {
	return max(1, (m.height-discoverTop-len(m.cutLines())-footerLines-len(m.pageNotice()))/resultLines)
}

// cutLines are the lines under the one that says what the results are: what each profile's
// token reads, and that GitHub's limit cut the profiles' list.
func (m *Model) cutLines() []string {
	d := &m.disc
	if d.loading || d.failure != "" {
		return nil
	}
	var lines []string
	for _, f := range d.tokens {
		style := m.styles.dim
		if f.Private == 0 {
			style = m.styles.failure
		}
		for _, l := range wrapLines([]string{app.TokenFoundWords(f)}, m.width) {
			lines = append(lines, style.Render(cut(l, m.width)))
		}
	}
	if d.cut && len(d.results) > 0 {
		for _, l := range wrapLines([]string{app.CutWords}, m.width) {
			lines = append(lines, m.styles.dim.Render(cut(l, m.width)))
		}
	}
	return lines
}

// discoverTop is the number of lines above the results: the title, the field and its hint, the
// profiles, and the line that says what the results are.
const discoverTop = 7

// discoverPage draws the Discover page.
func (m *Model) discoverPage() string {
	d := &m.disc
	kind := "soft-app repositories"
	other := "all Go repositories"
	if d.all {
		kind, other = "all Go repositories", "soft-app repositories"
	}
	hint := "Enter searches; Tab: " + other
	if len(d.results) > 0 && !d.inList {
		hint += "; ↓ the results"
	}
	lines := []string{
		m.styles.title.Render("Discover") + "  " + m.styles.dim.Render(cut("GitHub, "+kind, m.width-len("Discover  "))),
		"",
		m.styles.key.Render("Search: ") + m.searchFieldText(),
		m.styles.dim.Render(cut(hint, m.width)),
		m.profilesLine(),
		"",
	}
	switch {
	case d.loading:
		lines = append(lines, m.styles.dim.Render("Asking GitHub…"))
	case d.failure != "":
		for _, l := range wrapLines(splitLines(d.failure), m.width) {
			lines = append(lines, m.styles.failure.Render(cut(l, m.width)))
		}
	case len(d.results) == 0 && d.title == profilesTitle && m.prof.loaded && len(m.prof.list) == 0:
		lines = append(lines, cut(d.title+": none yet.", m.width))
	case len(d.results) == 0 && d.title != "":
		lines = append(lines, cut(d.title+": GitHub found no repository.", m.width))
	case d.title != "":
		count := count(len(d.results), "repository", "repositories")
		if d.total > len(d.results) {
			count += " of " + strconv.Itoa(d.total)
		}
		lines = append(lines, m.styles.heading.Render(cut(d.title+" ("+count+")", m.width)))
		lines = append(lines, m.cutLines()...)
	}
	if !d.loading && d.failure == "" {
		rows := m.resultRows()
		if d.selected < d.offset {
			d.offset = d.selected
		}
		if d.selected >= d.offset+rows {
			d.offset = d.selected - rows + 1
		}
		for i := d.offset; i < min(len(d.results), d.offset+rows); i++ {
			lines = append(lines, m.resultRow(i)...)
		}
	}
	notice := m.pageNotice()
	room := m.height - footerLines - len(notice)
	for len(lines) < room {
		lines = append(lines, "")
	}
	lines = lines[:min(len(lines), room)]
	lines = append(lines, notice...)
	keys := [][2]string{{"enter", "search"}, {"tab", "all Go"}, {"↓", "results"}, {"ctrl+p", "profiles"}, {"esc", "back"}}
	if d.all {
		keys[1][1] = "soft-app"
	}
	if len(d.results) == 0 {
		keys = append(keys[:2], keys[3:]...)
	}
	if d.inList {
		keys = [][2]string{{"↑↓", "move"}, {"enter", "install"}, {"r", "review"}, {"a", "about"}, {"/", "search"}, {"tab", keys[1][1]}, {"esc", "back"}}
	}
	if m.failureShown() {
		keys = append([][2]string{{"ctrl+y", "copy the error"}}, keys...)
	}
	lines = append(lines, m.keys(keys))
	return strings.Join(lines, "\n")
}

// resultRow draws the result at i in two lines: its stars, name and description, then what its
// soft.toml gives, its module when it differs and whether it is archived.
func (m *Model) resultRow(i int) []string {
	r := m.disc.results[i]
	first := "  ★" + strconv.Itoa(r.Stars) + "  " + r.FullName()
	if r.Description != "" {
		first += "  " + sanitize.Display(r.Description, maxCell)
	}
	var more []string
	if w := app.ResultWords(r); w != "" {
		more = append(more, w)
	}
	if r.ModuleDiffers() {
		more = append(more, "module "+sanitize.Display(r.Module, maxCell))
	}
	if r.Archived {
		more = append(more, "archived")
	}
	second := m.styles.dim.Render(cut("      "+strings.Join(more, " · "), m.width))
	if i == m.disc.selected && m.disc.inList {
		text := cut("> "+first[2:], m.width)
		return []string{m.styles.selected.Render(text + strings.Repeat(" ", max(0, m.width-lenCells(text)))), second}
	}
	return []string{cut(first, m.width), second}
}

// searchFieldText is the search field's text, its end shown when it is wider than the screen.
func (m *Model) searchFieldText() string {
	room := m.width - len("Search: ") - 1
	text := m.disc.field
	for lenCells(string(text)) > room && len(text) > 0 {
		text = text[1:]
	}
	return string(text)
}
