package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// tagAndroidQuestionCancelled is the error of a question before a build for a phone that the end
// of its operation's context cancelled before it was answered.
const tagAndroidQuestionCancelled = "TUIAndroidQuestionCancelled"

// nothingBuilt is what the TUI says when the question before a build for a phone was answered no.
const nothingBuilt = "Nothing was built."

// maxPhoneLines is the most phones the Phones page draws at once; Tab brings the others.
const maxPhoneLines = 4

// phones is the state of the Phones page (docs/SPEC.md §21.6).
type phones struct {
	// loading says that adb is being asked for the phones; seq numbers the questions so that an
	// older answer is left out.
	loading bool
	seq     int
	// list are the phones adb sees; failure the sentence of why they could not be listed.
	list    []android.Phone
	failure string
	// chosen is the index of the chosen phone.
	chosen int
	// serial is the chosen phone's serial, kept when the phones are listed again.
	serial string
	// apps are the apps Soft installed on the chosen phone; appsLoading says they are being
	// read, appsFailure why they could not be; appsSeq numbers the reads.
	apps        []app.AndroidApp
	appsLoading bool
	appsFailure string
	appsSeq     int
	// selected is the selected app; offset the first one drawn.
	selected, offset int
}

// phonesMsg is the phones, listed by loadPhones.
type phonesMsg struct {
	seq    int
	phones []android.Phone
	err    error
}

// phoneAppsMsg is the list of a phone, read by loadPhoneApps.
type phoneAppsMsg struct {
	seq    int
	serial string
	apps   []app.AndroidApp
	err    error
}

// openPhones shows the Phones page and asks adb for the phones; Soft does not watch USB, so the
// page asks each time it opens (p again on the page asks again).
func (m *Model) openPhones() tea.Cmd {
	m.mode, m.base = modePhones, modePhones
	return m.loadPhones()
}

// loadPhones returns the command that asks adb for the phones away from the UI thread.
func (m *Model) loadPhones() tea.Cmd {
	m.ph.seq++
	m.ph.loading = true
	seq := m.ph.seq
	var list []android.Phone
	run := errors.Async(func() error {
		var err error
		list, err = m.app.AndroidPhones(m.ctx)
		return err
	})
	return func() tea.Msg {
		err := run()
		return phonesMsg{seq: seq, phones: list, err: err}
	}
}

// receivePhones takes the phones, keeping the chosen phone chosen, and reads its list.
func (m *Model) receivePhones(msg phonesMsg) tea.Cmd {
	p := &m.ph
	if msg.seq != p.seq {
		return nil // an older answer: a newer question was asked since
	}
	p.loading = false
	if msg.err != nil {
		m.lastErr = msg.err
		p.failure, p.list, p.apps, p.appsFailure = app.Message(msg.err), nil, nil, ""
		return nil
	}
	p.failure, p.list = "", msg.phones
	p.chosen = 0
	found := false
	for i, ph := range p.list {
		if ph.Serial == p.serial {
			p.chosen, found = i, true
		}
	}
	if !found {
		for i, ph := range p.list {
			if ph.State == android.StateDevice {
				p.chosen = i // a phone that is ready before one that is not
				break
			}
		}
	}
	if len(p.list) == 0 {
		p.serial, p.apps, p.appsFailure = "", nil, ""
		return nil
	}
	return m.choosePhone(p.chosen)
}

// choosePhone chooses the phone at i and reads its list.
func (m *Model) choosePhone(i int) tea.Cmd {
	p := &m.ph
	p.chosen = i
	serial := p.list[i].Serial
	if serial != p.serial {
		p.selected, p.offset, p.apps = 0, 0, nil
	}
	p.serial = serial
	return m.loadPhoneApps()
}

// loadPhoneApps returns the command that reads the chosen phone's list away from the UI thread.
func (m *Model) loadPhoneApps() tea.Cmd {
	p := &m.ph
	if p.serial == "" {
		return nil
	}
	p.appsSeq++
	p.appsLoading = true
	seq, serial := p.appsSeq, p.serial
	var apps []app.AndroidApp
	run := errors.Async(func() error {
		var err error
		apps, err = m.app.AndroidApps(m.ctx, serial)
		return err
	})
	return func() tea.Msg {
		err := run()
		return phoneAppsMsg{seq: seq, serial: serial, apps: apps, err: err}
	}
}

// receivePhoneApps takes the chosen phone's list, keeping the selected app selected.
func (m *Model) receivePhoneApps(msg phoneAppsMsg) {
	p := &m.ph
	if msg.seq != p.appsSeq || msg.serial != p.serial {
		return
	}
	p.appsLoading = false
	if msg.err != nil {
		m.lastErr = msg.err
		p.appsFailure, p.apps = app.Message(msg.err), nil
		return
	}
	selected := ""
	if p.selected < len(p.apps) {
		selected = p.apps[p.selected].AppID
	}
	p.appsFailure, p.apps, p.selected = "", msg.apps, 0
	for i, a := range p.apps {
		if a.AppID == selected {
			p.selected = i
		}
	}
}

// chosenPhone is the chosen phone; ok is false when there is none.
func (m *Model) chosenPhone() (android.Phone, bool) {
	if m.ph.chosen < len(m.ph.list) && m.ph.failure == "" {
		return m.ph.list[m.ph.chosen], true
	}
	return android.Phone{}, false
}

// appArg is how an operation names the app at i of the chosen phone's list: its name, or its ID
// when another app of the list has the same name.
func (m *Model) appArg(i int) string {
	a := m.ph.apps[i]
	for j, b := range m.ph.apps {
		if j != i && b.Name == a.Name {
			return a.AppID
		}
	}
	return a.Name
}

// phonesKey handles a key on the Phones page.
func (m *Model) phonesKey(k string) tea.Cmd {
	p := &m.ph
	last := len(p.apps) - 1
	switch k {
	case "esc":
		m.mode, m.base = modeList, modeList
	case "q":
		return m.quit()
	case "p":
		return m.loadPhones()
	case "tab":
		if len(p.list) > 1 {
			return m.choosePhone((p.chosen + 1) % len(p.list))
		}
	case "shift+tab":
		if len(p.list) > 1 {
			return m.choosePhone((p.chosen + len(p.list) - 1) % len(p.list))
		}
	case "up", "k":
		p.selected = max(0, p.selected-1)
	case "down", "j":
		p.selected = max(0, min(last, p.selected+1))
	case "pgup":
		p.selected = max(0, p.selected-m.phoneAppRows())
	case "pgdown":
		p.selected = max(0, min(last, p.selected+m.phoneAppRows()))
	case "home":
		p.selected = 0
	case "end":
		p.selected = max(0, last)
	case "l":
		m.showOutput()
	case "?":
		m.mode, m.helpOffset = modeHelp, 0
	case "i", "c", "u", "U", "d", "o":
		return m.phoneOperationKey(k)
	}
	return nil
}

// phoneOperationKey handles a key that starts an operation on the chosen phone; while one runs,
// it says so instead.
// Opening is no operation: it starts the app and returns, so it may run beside one.
func (m *Model) phoneOperationKey(k string) tea.Cmd {
	phone, ok := m.chosenPhone()
	if !ok {
		m.notice = []noticeLine{{text: "No phone is chosen: connect one by USB, then press p."}}
		return nil
	}
	selected := ""
	if m.ph.selected < len(m.ph.apps) {
		selected = m.appArg(m.ph.selected)
	}
	if k == "o" {
		if selected != "" {
			return m.openOnPhone(phone, selected)
		}
		return nil
	}
	if m.op != nil {
		m.notice = []noticeLine{{text: "Wait until " + m.op.title + " has ended: one thing at a time."}}
		return nil
	}
	switch k {
	case "i":
		m.mode, m.field = modeInstall, nil
	case "c":
		if len(m.ph.apps) > 0 {
			return m.startAndroidCheck(phone)
		}
	case "u":
		if selected != "" {
			return m.startAndroidUpdate(phone, []string{selected})
		}
	case "U":
		if len(m.ph.apps) > 0 {
			return m.startAndroidUpdate(phone, nil)
		}
	case "d":
		if selected != "" {
			m.mode, m.removing = modeRemove, selected
		}
	}
	return nil
}

// phoneName names a phone in a title: its model, or its serial.
func phoneName(p android.Phone) string {
	if p.Model != "" {
		return sanitize.Display(p.Model, maxCell)
	}
	return sanitize.Display(p.Serial, maxCell)
}

// startAndroidInstall installs the arguments of the install field on the chosen phone; the
// question before each build is shown on its page.
func (m *Model) startAndroidInstall(args []string) tea.Cmd {
	phone, ok := m.chosenPhone()
	if !ok {
		return nil
	}
	return m.start("installing "+strings.Join(args, " ")+" on "+phoneName(phone), func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		results, err := m.app.AndroidInstall(ctx, phone.Serial, args, app.AndroidInstallOptions{Pick: ask.pick, Confirm: ask.android}, progress)
		var lines []string
		for _, r := range results {
			lines = append(lines, app.AndroidInstallWords(r))
			for _, w := range r.Warnings {
				lines = append(lines, app.WarningWords(w))
			}
		}
		return lines, err
	})
}

// startAndroidCheck looks for updates of every app of the chosen phone.
func (m *Model) startAndroidCheck(phone android.Phone) tea.Cmd {
	return m.start("looking for updates of the apps on "+phoneName(phone), func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		results, err := m.app.AndroidCheck(ctx, phone.Serial, nil, progress)
		if results == nil && err != nil {
			return nil, err
		}
		return []string{app.CheckWords(results)}, err
	})
}

// startAndroidUpdate updates the apps named on the chosen phone, or every app for none; the
// question before each build is shown on its page.
func (m *Model) startAndroidUpdate(phone android.Phone, names []string) tea.Cmd {
	title := "updating every app on " + phoneName(phone)
	if len(names) > 0 {
		title = "updating " + strings.Join(names, " ") + " on " + phoneName(phone)
	}
	return m.start(title, func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		results, err := m.app.AndroidUpdate(ctx, phone.Serial, names, ask.android, progress)
		var lines []string
		for _, r := range results {
			lines = append(lines, app.AndroidUpdateWords(r))
			for _, w := range r.Warnings {
				lines = append(lines, app.WarningWords(w))
			}
		}
		if len(results) == 0 && err == nil {
			lines = append(lines, app.NoAndroidAppsWords)
		}
		return lines, err
	})
}

// startAndroidRemove removes the app name from the chosen phone.
func (m *Model) startAndroidRemove(name string) tea.Cmd {
	phone, ok := m.chosenPhone()
	if !ok {
		return nil
	}
	return m.start("removing "+name+" from "+phoneName(phone), func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		removed, err := m.app.AndroidRemove(ctx, phone.Serial, []string{name}, progress)
		var lines []string
		for _, n := range removed {
			lines = append(lines, app.RemoveWords(n))
		}
		return lines, err
	})
}

// openOnPhone starts the app name on the chosen phone, away from the UI thread; what came of it
// comes back as an openedMsg.
func (m *Model) openOnPhone(phone android.Phone, name string) tea.Cmd {
	run := errors.Async(func() error { return m.app.AndroidOpen(m.ctx, phone.Serial, name) })
	return func() tea.Msg {
		err := run()
		return openedMsg{opened: app.Opened{Name: name}, err: err, phone: phoneName(phone)}
	}
}

// androidQuestionMsg is the question before a build for a phone of the operation id; the answer
// goes back on answer, which has room for it, so that the UI thread never waits.
type androidQuestionMsg struct {
	id     int
	q      app.AndroidQuestion
	answer chan bool
}

// androidConfirmOn returns the AndroidConfirm of the operation op: it hands the question to the
// UI thread, in order with the operation's progress, and waits for the answer or the end of ctx.
func androidConfirmOn(op *operation) app.AndroidConfirm {
	msgs, id := op.msgs, op.id
	return func(ctx context.Context, q app.AndroidQuestion) (bool, error) {
		answer := make(chan bool, 1)
		send := msgs
		for {
			select {
			case send <- androidQuestionMsg{id: id, q: q, answer: answer}:
				send = nil // asked: now only the answer or the end
			case yes := <-answer:
				return yes, nil
			case <-ctx.Done():
				return false, errors.NewErr(tagAndroidQuestionCancelled, ctx.Err())
			}
		}
	}
}

// receiveAndroidQuestion shows the question of the running operation and waits for its next
// message.
func (m *Model) receiveAndroidQuestion(msg androidQuestionMsg) tea.Cmd {
	op := m.op
	if op == nil || op.id != msg.id {
		msg.answer <- false
		return nil
	}
	m.androidQuestion = &msg
	if m.mode != modeQuit {
		m.mode = modeAndroidAsk
	}
	return waitNext(op)
}

// answerAndroid answers the question before a build: yes builds, no builds nothing.
func (m *Model) answerAndroid(yes bool) {
	m.androidQuestion.answer <- yes
	if !yes && m.op != nil {
		m.op.declined = nothingBuilt
	}
	m.androidQuestion = nil
	m.mode = m.base
}

// androidQuestionPage is the page of the question before a build for a phone.
func (m *Model) androidQuestionPage() page {
	q := m.androidQuestion.q
	lines := []string{"  " + app.AndroidQuestionWords(q), "", "  Build and install it? y builds; n or Esc builds nothing."}
	return page{title: "Install on phone", subtitle: sanitize.Display(q.App, maxCell), lines: wrapLines(lines, m.width)}
}

// The lines of the Phones page above its apps: the title and a blank line, then, under the
// phones, a blank line and the column headings.
const (
	phonesHeadLines = 2
	phonesGapLines  = 2
)

// phoneLines is how many lines the phones (or what is said instead of them) take.
func (m *Model) phoneLines() int {
	switch {
	case m.ph.loading && len(m.ph.list) == 0:
		return 1
	case len(m.ph.list) == 0 && m.ph.failure == "":
		return len(wrapLines([]string{"  " + app.NoPhonesWords}, m.width))
	case m.ph.failure != "":
		return len(wrapLines(splitLines(m.ph.failure), m.width))
	}
	return min(len(m.ph.list), maxPhoneLines)
}

// phoneAppRows is how many apps the Phones page draws at once.
func (m *Model) phoneAppRows() int {
	return max(1, m.height-phonesHeadLines-m.phoneLines()-phonesGapLines-footerLines-len(m.lower()))
}

// The columns of a phone's apps.
var phoneColumns = []string{"NAME", "VERSION", "STATE", "LABEL"}

// phonesPage draws the Phones page.
func (m *Model) phonesPage() string {
	p := &m.ph
	head := m.styles.title.Render("Phones")
	switch {
	case p.loading:
		head += "  " + m.styles.dim.Render("asking adb…")
	case p.failure == "":
		head += "  " + m.styles.dim.Render(count(len(p.list), "phone", "phones"))
	}
	lines := []string{head, ""}
	switch {
	case p.failure != "":
		for _, l := range wrapLines(splitLines(p.failure), m.width) {
			lines = append(lines, m.styles.failure.Render(cut(l, m.width)))
		}
	case len(p.list) == 0 && p.loading:
		lines = append(lines, m.styles.dim.Render("  Asking adb for the phones…"))
	case len(p.list) == 0:
		for _, l := range wrapLines([]string{"  " + app.NoPhonesWords}, m.width) {
			lines = append(lines, cut(l, m.width))
		}
	default:
		first := max(0, min(p.chosen-maxPhoneLines+1, len(p.list)-maxPhoneLines))
		for i := first; i < min(len(p.list), first+maxPhoneLines); i++ {
			lines = append(lines, m.phoneRow(i))
		}
	}
	if phone, ok := m.chosenPhone(); ok {
		lines = append(lines, "")
		lines = append(lines, m.phoneApps(phone)...)
	}
	lower := m.lower()
	for len(lines) < m.height-footerLines-len(lower) {
		lines = append(lines, "")
	}
	lines = lines[:min(len(lines), m.height-footerLines-len(lower))]
	lines = append(lines, lower...)
	lines = append(lines, m.phonesFooter())
	return strings.Join(lines, "\n")
}

// phoneRow draws the phone at i: a mark on the chosen one, its name and its state.
func (m *Model) phoneRow(i int) string {
	ph := m.ph.list[i]
	text := app.PhoneWords(ph) + " · " + app.PhoneStateWords(ph)
	if i == m.ph.chosen {
		return m.styles.heading.Render(cut("● "+text, m.width))
	}
	if ph.State != android.StateDevice || !ph.Supported() {
		return m.styles.dim.Render(cut("○ "+text, m.width))
	}
	return cut("○ "+text, m.width)
}

// phoneApps draws the column headings and the visible apps of the chosen phone, or what is said
// instead of them.
func (m *Model) phoneApps(phone android.Phone) []string {
	p := &m.ph
	switch {
	case p.appsFailure != "":
		var lines []string
		for _, l := range wrapLines(splitLines(p.appsFailure), m.width) {
			lines = append(lines, m.styles.failure.Render(cut(l, m.width)))
		}
		return lines
	case len(p.apps) == 0 && p.appsLoading:
		return []string{m.styles.dim.Render("  Reading the list…")}
	case len(p.apps) == 0:
		return []string{cut("  "+app.NoAndroidAppsWords+" i installs one.", m.width)}
	}
	cells := make([][]string, len(p.apps))
	for i, a := range p.apps {
		cells[i] = []string{
			sanitize.Display(a.Name, maxCell), sanitize.Display(a.Version, maxCell),
			sanitize.Display(app.AndroidStateWords(a), maxCell), sanitize.Display(a.Label, maxCell),
		}
	}
	widths := columnWidths(phoneColumns, cells, m.width-markWidth)
	lines := []string{m.styles.heading.Render(row("  ", phoneColumns, widths))}
	rows := m.phoneAppRows()
	p.selected = max(0, min(p.selected, len(p.apps)-1))
	if p.selected < p.offset {
		p.offset = p.selected
	}
	if p.selected >= p.offset+rows {
		p.offset = p.selected - rows + 1
	}
	p.offset = max(0, min(p.offset, len(p.apps)-rows))
	for i := p.offset; i < min(len(p.apps), p.offset+rows); i++ {
		line := row("  ", cells[i], widths)
		switch {
		case i == p.selected:
			line = row("> ", cells[i], widths)
			line = m.styles.selected.Render(line + strings.Repeat(" ", max(0, m.width-lenCells(line))))
		case app.AndroidAppState(p.apps[i]) == app.Outdated:
			line = m.styles.outdated.Render(line)
		case app.AndroidAppState(p.apps[i]) == app.Missing:
			line = m.styles.missing.Render(line)
		}
		lines = append(lines, line)
	}
	return lines
}

// phonesFooter is the last line of the Phones page: the keys of what it shows.
func (m *Model) phonesFooter() string {
	if m.mode != modePhones || m.op != nil {
		return m.footer()
	}
	if _, ok := m.chosenPhone(); !ok {
		return m.keys([][2]string{{"p", "ask again"}, {"?", "keys"}, {"esc", "back"}})
	}
	// Esc comes last, so that it is always named; q quits as on the list.
	keys := [][2]string{{"i", "install"}, {"c", "check"}, {"u", "update"}, {"U", "all"}, {"d", "remove"}, {"o", "open"}, {"p", "ask again"}, {"l", "output"}, {"↑↓", "move"}, {"esc", "back"}}
	if len(m.ph.list) > 1 {
		keys = append([][2]string{{"tab", "phone"}}, keys...)
	}
	return m.keys(keys)
}
