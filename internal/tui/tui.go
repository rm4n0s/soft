// Package tui is Soft's terminal UI (docs/SPEC.md §15), on Bubble Tea and Lip Gloss. Its model
// is touched only by Bubble Tea's Update; work that reads files or runs the Go command is a
// tea.Cmd, handed over through errors.Async, whose result comes back as a message.
package tui

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The smallest terminal the TUI draws in; a smaller one shows "Terminal too small".
const (
	MinWidth  = 60
	MinHeight = 16
)

// Application is what the TUI uses of the application; tests give a fake (internal/app/apptest).
type Application interface {
	Programs(ctx context.Context) ([]app.Program, error)
	Install(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error)
	Check(ctx context.Context, names []string, progress app.Progress) ([]app.CheckResult, error)
	Update(ctx context.Context, names []string, progress app.Progress) ([]app.UpdateResult, error)
	UpdateSoft(ctx context.Context, progress app.Progress) ([]app.UpdateResult, error)
	Remove(ctx context.Context, names []string, progress app.Progress) ([]string, error)
	Settings(ctx context.Context) (settings.Snapshot, error)
	Set(ctx context.Context, key string, value any) error
	SetLastCheck(ctx context.Context, t time.Time) error
	Review(ctx context.Context, name string, confirm app.Confirm, progress app.Progress) (app.Report, error)
	About(ctx context.Context, name string, confirm app.Confirm, progress app.Progress) (app.Report, error)
	Reports(ctx context.Context, name string) ([]app.Report, error)
	KeyStatus(ctx context.Context) (bool, error)
	SetKey(ctx context.Context, key string) error
	RemoveKey(ctx context.Context) (bool, error)
	Open(ctx context.Context, name string) (app.Opened, error)
	FromProfiles(ctx context.Context) (app.Results, error)
	Profiles(ctx context.Context) ([]app.Profile, error)
	AddProfile(ctx context.Context, login, token string) error
	EditProfile(ctx context.Context, login string, edit app.ProfileEdit) error
	RemoveProfile(ctx context.Context, login string) error
	Search(ctx context.Context, words string, all bool, page int) (app.Results, error)
	Inspect(ctx context.Context, results []app.Result, opts ...app.InspectOpts) []app.Result
	ReviewModule(ctx context.Context, module, version string, confirm app.Confirm, progress app.Progress) (app.Report, error)
	AboutModule(ctx context.Context, module, version string, confirm app.Confirm, progress app.Progress) (app.Report, error)
	GitHubTokenStatus(ctx context.Context) (bool, error)
	SetGitHubToken(ctx context.Context, token string) error
	RemoveGitHubToken(ctx context.Context) (bool, error)
	AndroidPhones(ctx context.Context) ([]android.Phone, error)
	AndroidApps(ctx context.Context, device string) ([]app.AndroidApp, error)
	AndroidInstall(ctx context.Context, device string, args []string, opts app.AndroidInstallOptions, progress app.Progress) ([]app.AndroidResult, error)
	AndroidCheck(ctx context.Context, device string, names []string, progress app.Progress) ([]app.CheckResult, error)
	AndroidUpdate(ctx context.Context, device string, names []string, confirm app.AndroidConfirm, progress app.Progress) ([]app.AndroidResult, error)
	AndroidRemove(ctx context.Context, device string, names []string, progress app.Progress) ([]string, error)
	AndroidOpen(ctx context.Context, device, name string) error
	IOSDevices(ctx context.Context) ([]ios.Device, error)
	IOSApps(ctx context.Context, device string) ([]app.IOSApp, error)
	IOSInstall(ctx context.Context, device string, args []string, opts app.IOSInstallOptions, progress app.Progress) ([]app.IOSResult, error)
	IOSCheck(ctx context.Context, device string, names []string, progress app.Progress) ([]app.CheckResult, error)
	IOSUpdate(ctx context.Context, device string, names []string, confirm app.IOSConfirm, progress app.Progress) ([]app.IOSResult, error)
	IOSRemove(ctx context.Context, device string, names []string, progress app.Progress) ([]string, error)
	IOSOpen(ctx context.Context, device, name string) error
}

// Options are what a Model is made with.
type Options struct {
	// Context is the context of the work the TUI starts; nil is context.Background.
	Context context.Context
	// NoColor draws without colors (NO_COLOR); bold and reverse stay.
	NoColor bool
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Version is the version the row "Soft" of Settings shows; "" is app.Version().
	Version string
}

// mode is what the keys act on.
type mode int

const (
	// modeList: the list.
	modeList mode = iota
	// modeInstall: the field that asks what to install.
	modeInstall
	// modeRemove: the question whether to remove the selected program.
	modeRemove
	// modeQuit: the question whether to quit while an operation runs.
	modeQuit
	// modeOutput: the whole output of the last operation.
	modeOutput
	// modeDetails: the details of a program.
	modeDetails
	// modeSettings: the settings.
	modeSettings
	// modeHelp: every key.
	modeHelp
	// modeAsk: the question of a review or about, whether to send.
	modeAsk
	// modeReport: the report a review or about just made.
	modeReport
	// modeKey: the field that asks for the Claude API key, on the settings page.
	modeKey
	// modePick: the picker, which asks which programs of a module to install.
	modePick
	// modeText: the field of a text setting, on the settings page.
	modeText
	// modeDiscover: the Discover page.
	modeDiscover
	// modePhones: the Phones page.
	modePhones
	// modePhoneAsk: the question before a build for a phone.
	modePhoneAsk
	// modeProfiles: the Profiles page of Discover.
	modeProfiles
	// modeProfileForm: the form of an added or edited profile.
	modeProfileForm
	// modeProfileRemove: the question whether to remove a profile.
	modeProfileRemove
)

// Model is the TUI's state, a tea.Model.
type Model struct {
	ctx     context.Context
	app     Application
	now     func() time.Time
	styles  styles
	version string

	width, height int
	mode          mode

	// loaded says that the list was read at least once.
	loaded   bool
	programs []app.Program
	// selected is the index of the selected program; offset the first one drawn.
	selected, offset int

	// field is the text of the install field.
	field []rune
	// removing is the name of the program the remove question is about.
	removing string

	// op is the running operation, nil when none runs; last is the last one started.
	op, last *operation
	// nextID numbers the operations.
	nextID int
	// quitting says that the user quit while an operation ran: the TUI ends when it has.
	quitting bool
	// notice is what the lower part says until the next key: results, a failure, a refusal.
	notice []noticeLine
	// lastErr is the error of the last failure, which y copies; failedOutput is the output of
	// the operation that ended with it, nil for a failure of no operation.
	lastErr      error
	failedOutput []string
	// outputOffset is the first line the output page draws; -1 follows the end.
	outputOffset int
	// details is the name of the program the details page is about; detailsOffset and
	// helpOffset are the first lines those pages draw.
	details                   string
	detailsOffset, helpOffset int

	// settings are the settings as last read; settingSel is the one selected on their page.
	settings       settings.Snapshot
	settingsLoaded bool
	settingSel     int
	// settingsFailure is the sentence of why the settings page could not read them.
	settingsFailure string
	// tick returns the command that sends the next tickMsg.
	tick func() tea.Cmd

	// question is the question of a review or about that waits for its answer, nil when none.
	question *questionMsg
	// report is the report shown on its page; reportOffset the first line drawn.
	report       *app.Report
	reportOffset int
	// reports are the reports kept of the programs whose details were shown, by name;
	// reportsFailure the sentence of why a program's reports could not be read.
	reports        map[string][]app.Report
	reportsFailure map[string]string

	// keyField is what was typed into the key field; it is never drawn, and it is overwritten
	// when the field closes.
	keyField []rune
	// keyKnown says that the keyring was asked whether a key is stored; keyStored is its answer,
	// keyFailure the sentence of why it could not answer.
	keyKnown, keyStored bool
	keyFailure          string
	// secret is what the hidden field asks for; tokenKnown, tokenStored and tokenFailure are
	// the GitHub token's like the key's.
	secret                  secret
	tokenKnown, tokenStored bool
	tokenFailure            string

	// picking is the picker that waits for its answer, nil when none.
	picking *picking
	// textField is what the field of the text setting textKey holds.
	textField []rune
	textKey   string

	// disc is the Discover page; back is the page a report's page goes back to.
	disc discover
	back mode

	// ph is the Phones page; base is the page that the install field, the remove question and
	// the quit question are drawn over and go back to: the list or the Phones page.
	ph   phones
	base mode
	// phoneQuestion is the question before a build for a phone or an iOS device that waits for
	// its answer, nil when none.
	phoneQuestion *phoneQuestionMsg
	// prof is the profiles of Discover and their page.
	prof profilesState
}

// noticeLine is a line of the notice.
type noticeLine struct {
	text    string
	failure bool
}

// New returns the model of the TUI over an application.
func New(application Application, opts Options) *Model {
	m := &Model{ctx: opts.Context, app: application, now: opts.Now, styles: newStyles(opts.NoColor), outputOffset: -1, tick: defaultTick, version: opts.Version}
	if m.version == "" {
		m.version = app.Version()
	}
	if m.ctx == nil {
		m.ctx = context.Background()
	}
	if m.now == nil {
		m.now = time.Now
	}
	return m
}

// programsMsg is the list, read by loadPrograms.
type programsMsg struct {
	programs []app.Program
	err      error
}

// Init reads the list and the settings (a check may be due), and starts the ticks after which
// the TUI looks whether one is due again.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.loadPrograms(), m.loadSettings(forStart), m.tick())
}

// loadPrograms returns the command that reads the list away from the UI thread.
func (m *Model) loadPrograms() tea.Cmd {
	var programs []app.Program
	run := errors.Async(func() error {
		var err error
		programs, err = m.app.Programs(m.ctx)
		return err
	})
	return func() tea.Msg {
		err := run()
		return programsMsg{programs: programs, err: err}
	}
}

// Update handles a message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.keepSelectionVisible()
	case programsMsg:
		m.receivePrograms(msg)
	case eventMsg:
		return m, m.receiveEvent(msg)
	case doneMsg:
		return m, m.receiveDone(msg)
	case settingsMsg:
		return m, m.receiveSettings(msg)
	case setMsg:
		return m, m.receiveSet(msg)
	case questionMsg:
		return m, m.receiveQuestion(msg)
	case pickMsg:
		return m, m.receivePick(msg)
	case phoneQuestionMsg:
		return m, m.receivePhoneQuestion(msg)
	case phonesMsg:
		return m, m.receivePhones(msg)
	case phoneAppsMsg:
		m.receivePhoneApps(msg)
	case openedMsg:
		m.receiveOpened(msg)
	case discoverMsg:
		m.receiveDiscover(msg)
	case profilesMsg:
		m.receiveProfiles(msg)
	case profileDoneMsg:
		return m, m.receiveProfileDone(msg)
	case reportsMsg:
		m.receiveReports(msg)
	case keyStatusMsg:
		m.receiveKeyStatus(msg)
	case tokenStatusMsg:
		m.receiveTokenStatus(msg)
	case keyDoneMsg:
		return m, m.receiveKeyDone(msg)
	case tickMsg:
		// The settings are read again before each check they start: another program may have
		// changed them.
		return m, tea.Batch(m.tick(), m.loadSettings(forTick))
	case tea.PasteMsg:
		switch m.mode {
		case modeInstall:
			m.typeText(msg.Content)
		case modeKey:
			m.typeKey(msg.Content)
		case modeText:
			m.typeSetting(msg.Content)
		case modeDiscover:
			if !m.disc.inList {
				m.typeSearch(msg.Content)
			}
		case modeProfileForm:
			m.typeProfile(msg.Content)
		}
	case tea.KeyPressMsg:
		return m, m.key(msg)
	}
	return m, nil
}

// receivePrograms takes a new list, keeping the selected program selected.
func (m *Model) receivePrograms(msg programsMsg) {
	if msg.err != nil {
		m.fail(msg.err)
		return
	}
	selected := ""
	if m.selected < len(m.programs) {
		selected = m.programs[m.selected].Name
	}
	m.loaded = true
	m.programs = msg.programs
	m.selected = 0
	for i, p := range m.programs {
		if p.Name == selected {
			m.selected = i
		}
	}
	m.keepSelectionVisible()
}

// fail shows the sentence of err until the next key; a line already shown is not shown twice.
func (m *Model) fail(err error) {
	m.lastErr, m.failedOutput = err, nil
	for _, l := range failureLines(err) {
		if !slices.Contains(m.notice, l) {
			m.notice = append(m.notice, l)
		}
	}
}

// failureLines are the lines of the sentence of err.
func failureLines(err error) []noticeLine {
	var lines []noticeLine
	for _, l := range splitLines(app.Message(err)) {
		lines = append(lines, noticeLine{text: l, failure: true})
	}
	return lines
}

// key handles a key press.
func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	if k == "ctrl+c" && m.mode != modeQuit {
		return m.quit()
	}
	if k == "ctrl+y" && m.lastErr != nil && m.mode != modeQuit {
		return m.copyError()
	}
	switch m.mode {
	case modeProfileForm:
		return m.profileFormKey(msg)
	case modeProfileRemove:
		return m.profileRemoveKey(k)
	case modeInstall:
		return m.installKey(msg)
	case modeKey:
		return m.keyKey(msg)
	case modeText:
		return m.textKeyPress(msg)
	case modePick:
		return m.pickKey(k)
	case modeAsk:
		m.answer(k == "y")
		return nil
	case modePhoneAsk:
		m.answerPhone(k == "y")
		return nil
	case modeRemove:
		m.mode = m.base
		switch {
		case k != "y":
		case m.base == modePhones:
			return m.startPhoneRemove(m.removing)
		default:
			return m.startRemove(m.removing)
		}
		return nil
	case modeQuit:
		m.mode = m.base
		if k == "y" || k == "ctrl+c" {
			return m.cancelAndQuit()
		}
		switch {
		case m.question != nil:
			m.mode = modeAsk // the question still waits for its answer
		case m.phoneQuestion != nil:
			m.mode = modePhoneAsk
		case m.picking != nil:
			m.mode = modePick
		}
		return nil
	}
	if k == "y" && m.failureShown() && (m.mode != modeDiscover || m.disc.inList || m.disc.failure != "" && len(m.disc.field) == 0) {
		return m.copyError()
	}
	m.notice = nil // a notice goes away with the next key
	switch m.mode {
	case modeProfiles:
		return m.profilesKey(k)
	case modeOutput:
		return m.pageKey(k, &m.outputOffset, len(m.last.output), true)
	case modeDetails:
		if k == "r" || k == "a" {
			return m.operationKey(k)
		}
		if k == "o" {
			return m.open(m.details)
		}
		return m.pageKey(k, &m.detailsOffset, len(m.detailsPage().lines), false)
	case modeReport:
		if k == "y" {
			return m.copyReport()
		}
		return m.pageKey(k, &m.reportOffset, len(m.reportPage().lines), false)
	case modeHelp:
		return m.pageKey(k, &m.helpOffset, len(helpPage().lines), false)
	case modeSettings:
		if k == "q" {
			return m.quit()
		}
		return m.settingsKey(k)
	case modeDiscover:
		return m.discoverKey(msg)
	case modePhones:
		return m.phonesKey(k)
	}
	switch k {
	case "q":
		return m.quit()
	case "up", "k":
		m.moveTo(m.selected - 1)
	case "down", "j":
		m.moveTo(m.selected + 1)
	case "pgup":
		m.moveTo(m.selected - m.listRows())
	case "pgdown":
		m.moveTo(m.selected + m.listRows())
	case "home":
		m.moveTo(0)
	case "end":
		m.moveTo(len(m.programs) - 1)
	case "l":
		m.showOutput()
	case "enter":
		if m.selected < len(m.programs) {
			m.mode, m.details, m.detailsOffset = modeDetails, m.programs[m.selected].Name, 0
			return m.loadReports(m.details)
		}
	case "s":
		return m.openSettings()
	case "o":
		if m.selected < len(m.programs) {
			return m.open(m.programs[m.selected].Name)
		}
	case "/":
		return m.openDiscover()
	case "p":
		return m.openPhones()
	case "?":
		m.mode, m.helpOffset = modeHelp, 0
	case "i", "c", "u", "U", "d", "r", "a":
		return m.operationKey(k)
	}
	return nil
}

// pageKey handles a key on a page that scrolls: Esc, or the key that opened the page, goes
// back; q quits.
func (m *Model) pageKey(k string, offset *int, lines int, follow bool) tea.Cmd {
	opener := map[mode]string{modeOutput: "l", modeHelp: "?", modeDetails: "enter"}
	if k == "esc" || k == opener[m.mode] {
		from := m.mode
		m.mode = m.base
		if from == modeReport && m.back == modeDiscover {
			m.mode = modeDiscover // a report of a search's result goes back to the results
		}
		return nil
	}
	if k == "q" {
		return m.quit()
	}
	m.scroll(offset, k, lines, follow)
	return nil
}

// operationKey handles a key that starts an operation; while one runs, it says so instead.
func (m *Model) operationKey(k string) tea.Cmd {
	if m.op != nil {
		m.notice = []noticeLine{{text: "Wait until " + m.op.title + " has ended: one thing at a time."}}
		return nil
	}
	selected := ""
	if m.selected < len(m.programs) {
		selected = m.programs[m.selected].Name
	}
	if m.mode == modeDetails {
		selected = m.details
	}
	switch k {
	case "i":
		m.mode, m.field = modeInstall, nil
	case "c":
		return m.startCheck()
	case "S":
		return m.startUpdateSoft()
	case "u":
		if selected != "" {
			return m.startUpdate([]string{selected})
		}
	case "U":
		if len(m.programs) > 0 {
			return m.startUpdate(nil)
		}
	case "d":
		if selected != "" {
			m.mode, m.removing = modeRemove, selected
		}
	case "r":
		if selected != "" {
			return m.startAsk(selected, store.ReportReview)
		}
	case "a":
		if selected != "" {
			return m.startAsk(selected, store.ReportAbout)
		}
	}
	return nil
}

// quit ends the TUI, or asks first while an operation runs.
func (m *Model) quit() tea.Cmd {
	if m.op == nil {
		return tea.Quit
	}
	if !m.quitting {
		m.mode = modeQuit
	}
	return nil
}

// cancelAndQuit cancels the running operation; the TUI ends when it has ended.
func (m *Model) cancelAndQuit() tea.Cmd {
	if m.op == nil {
		return tea.Quit
	}
	m.quitting = true
	m.op.cancel()
	return nil
}

// installKey handles a key in the install field.
func (m *Model) installKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.mode = m.base
	case "enter":
		args := fields(string(m.field))
		if len(args) == 0 {
			return nil
		}
		m.mode = m.base
		if m.base == modePhones {
			return m.startPhoneInstall(args)
		}
		return m.startInstall(args)
	case "backspace":
		if len(m.field) > 0 {
			m.field = m.field[:len(m.field)-1]
		}
	case "ctrl+u":
		m.field = nil
	default:
		if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
			m.typeText(msg.Text)
		}
	}
	return nil
}

// maxField is the most characters the install field takes.
const maxField = 1000

// typeText adds text to the install field, leaving out what is not printable on one line.
func (m *Model) typeText(text string) {
	for _, r := range text {
		if len(m.field) >= maxField {
			return
		}
		if r == '\n' || r == '\t' {
			r = ' '
		}
		if isPrintable(r) {
			m.field = append(m.field, r)
		}
	}
}

// moveTo selects the program at i, kept inside the list.
func (m *Model) moveTo(i int) {
	m.selected = max(0, min(i, len(m.programs)-1))
	m.keepSelectionVisible()
}

// keepSelectionVisible scrolls the list so that the selected program is drawn.
func (m *Model) keepSelectionVisible() {
	rows := m.listRows()
	if rows <= 0 {
		return
	}
	if m.selected < m.offset {
		m.offset = m.selected
	}
	if m.selected >= m.offset+rows {
		m.offset = m.selected - rows + 1
	}
	m.offset = max(0, min(m.offset, len(m.programs)-rows))
}

// View draws the model.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeNone
	if x, y, ok := m.cursor(); ok {
		v.Cursor = tea.NewCursor(x, y)
	}
	return v
}
