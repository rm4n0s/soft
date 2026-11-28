package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// The errors of a question before a build for a phone or an iOS device that the end of its
// operation's context cancelled before it was answered.
const (
	tagAndroidQuestionCancelled = "TUIAndroidQuestionCancelled"
	tagIOSQuestionCancelled     = "TUIIOSQuestionCancelled"
)

// nothingBuilt is what the TUI says when the question before a build for a phone was answered no.
const nothingBuilt = "Nothing was built."

// maxPhoneLines is the most devices the Phones page draws at once; Tab brings the others.
const maxPhoneLines = 4

// device is a device of the Phones page: an Android phone, or an iOS device or Simulator.
type device struct {
	phone android.Phone
	ios   ios.Device
	isIOS bool
}

// id names the device to the application: a phone's serial, an iOS device's UDID.
func (d device) id() string {
	if d.isIOS {
		return d.ios.UDID
	}
	return d.phone.Serial
}

// usable says whether apps can be installed on the device now.
func (d device) usable() bool {
	if d.isIOS {
		return d.ios.Usable()
	}
	return d.phone.State == android.StateDevice && d.phone.Supported()
}

// words names the device and says its state, in one line.
func (d device) words() string {
	if d.isIOS {
		return app.IOSDeviceWords(d.ios) + " · " + app.IOSDeviceStateWords(d.ios)
	}
	return app.PhoneWords(d.phone) + " · " + app.PhoneStateWords(d.phone)
}

// name names the device in a title: a phone's model or serial, an iOS device's name.
func (d device) name() string {
	switch {
	case d.isIOS && d.ios.Simulator:
		return "the Simulator " + sanitize.Display(d.ios.Name, maxCell)
	case d.isIOS:
		return sanitize.Display(d.ios.Name, maxCell)
	case d.phone.Model != "":
		return sanitize.Display(d.phone.Model, maxCell)
	}
	return sanitize.Display(d.phone.Serial, maxCell)
}

// deviceApp is an app of the chosen device's list, as the page draws it.
type deviceApp struct {
	// name, appID, version and label are the app's; profile says when its profile ends (iOS).
	name, appID, version, label, profile string
	// state is its state, words what is said of it.
	state app.State
	words string
}

// phones is the state of the Phones page (docs/SPEC.md §21.6, §23.6).
type phones struct {
	// loading says that the devices are being listed; seq numbers the questions so that an
	// older answer is left out.
	loading bool
	seq     int
	// list are the phones adb sees, then the iOS devices and Simulators Xcode sees.
	list []device
	// androidFailure and iosFailure say why the phones or the iOS devices could not be listed;
	// iosAsked says that this computer has iOS devices to list (macOS).
	androidFailure, iosFailure string
	iosAsked                   bool
	// chosen is the index of the chosen device.
	chosen int
	// chosenID is the chosen device's id, kept when the devices are listed again.
	chosenID string
	// apps are the apps Soft installed on the chosen device; appsLoading says they are being
	// read, appsFailure why they could not be; appsSeq numbers the reads.
	apps        []deviceApp
	appsLoading bool
	appsFailure string
	appsSeq     int
	// selected is the selected app; offset the first one drawn.
	selected, offset int
}

// phonesMsg is the devices, listed by loadPhones.
type phonesMsg struct {
	seq               int
	phones            []android.Phone
	devices           []ios.Device
	phonesErr, iosErr error
}

// phoneAppsMsg is the list of a device, read by loadPhoneApps.
type phoneAppsMsg struct {
	seq  int
	id   string
	apps []deviceApp
	err  error
}

// openPhones shows the Phones page and lists the devices; Soft does not watch USB, so the page
// asks each time it opens (p again on the page asks again).
func (m *Model) openPhones() tea.Cmd {
	m.mode, m.base = modePhones, modePhones
	return m.loadPhones()
}

// loadPhones returns the command that asks adb and Xcode for the devices away from the UI
// thread, both at once.
func (m *Model) loadPhones() tea.Cmd {
	m.ph.seq++
	m.ph.loading = true
	seq := m.ph.seq
	var list []android.Phone
	var devices []ios.Device
	runPhones := errors.Async(func() error {
		var err error
		list, err = m.app.AndroidPhones(m.ctx)
		return err
	})
	runIOS := errors.Async(func() error {
		var err error
		devices, err = m.app.IOSDevices(m.ctx)
		return err
	})
	return func() tea.Msg {
		done := make(chan error, 1)
		go func() { done <- runIOS() }()
		phonesErr := runPhones()
		iosErr := <-done
		return phonesMsg{seq: seq, phones: list, devices: devices, phonesErr: phonesErr, iosErr: iosErr}
	}
}

// receivePhones takes the devices, keeping the chosen device chosen, and reads its list.
func (m *Model) receivePhones(msg phonesMsg) tea.Cmd {
	p := &m.ph
	if msg.seq != p.seq {
		return nil // an older answer: a newer question was asked since
	}
	p.loading = false
	p.list, p.androidFailure, p.iosFailure = nil, "", ""
	if msg.phonesErr != nil {
		m.lastErr = msg.phonesErr
		p.androidFailure = app.Message(msg.phonesErr)
	}
	for _, ph := range msg.phones {
		p.list = append(p.list, device{phone: ph})
	}
	e, _ := errors.FromError(msg.iosErr)
	p.iosAsked = e == nil || e.Tag != ios.TagNotOnThisSystem
	switch {
	case !p.iosAsked:
	case msg.iosErr != nil:
		m.lastErr = msg.iosErr
		p.iosFailure = app.Message(msg.iosErr)
	default:
		for _, d := range msg.devices {
			p.list = append(p.list, device{ios: d, isIOS: true})
		}
	}
	p.chosen = 0
	found := false
	for i, d := range p.list {
		if d.id() == p.chosenID {
			p.chosen, found = i, true
		}
	}
	if !found {
		for i, d := range p.list {
			if d.usable() {
				p.chosen = i // a device that is ready before one that is not
				break
			}
		}
	}
	if len(p.list) == 0 {
		p.chosenID, p.apps, p.appsFailure = "", nil, ""
		return nil
	}
	return m.choosePhone(p.chosen)
}

// choosePhone chooses the device at i and reads its list.
func (m *Model) choosePhone(i int) tea.Cmd {
	p := &m.ph
	p.chosen = i
	id := p.list[i].id()
	if id != p.chosenID {
		p.selected, p.offset, p.apps = 0, 0, nil
	}
	p.chosenID = id
	return m.loadPhoneApps()
}

// loadPhoneApps returns the command that reads the chosen device's list away from the UI thread.
func (m *Model) loadPhoneApps() tea.Cmd {
	p := &m.ph
	d, ok := m.chosenDevice()
	if !ok {
		return nil
	}
	p.appsSeq++
	p.appsLoading = true
	seq, id, now := p.appsSeq, d.id(), m.now()
	var apps []deviceApp
	run := errors.Async(func() error {
		if d.isIOS {
			list, err := m.app.IOSApps(m.ctx, id)
			for _, a := range list {
				apps = append(apps, deviceApp{name: a.Name, appID: a.AppID, version: a.Version, label: a.Label,
					profile: app.IOSExpiryWords(a.ExpiresAt, now), state: app.IOSAppState(a, now), words: app.IOSAppStateWords(a, now)})
			}
			return err
		}
		list, err := m.app.AndroidApps(m.ctx, id)
		for _, a := range list {
			apps = append(apps, deviceApp{name: a.Name, appID: a.AppID, version: a.Version, label: a.Label,
				state: app.AndroidAppState(a), words: app.AndroidStateWords(a)})
		}
		return err
	})
	return func() tea.Msg {
		err := run()
		return phoneAppsMsg{seq: seq, id: id, apps: apps, err: err}
	}
}

// receivePhoneApps takes the chosen device's list, keeping the selected app selected.
func (m *Model) receivePhoneApps(msg phoneAppsMsg) {
	p := &m.ph
	if msg.seq != p.appsSeq || msg.id != p.chosenID {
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
		selected = p.apps[p.selected].appID
	}
	p.appsFailure, p.apps, p.selected = "", msg.apps, 0
	for i, a := range p.apps {
		if a.appID == selected {
			p.selected = i
		}
	}
}

// chosenDevice is the chosen device; ok is false when there is none.
func (m *Model) chosenDevice() (device, bool) {
	if m.ph.chosen < len(m.ph.list) {
		return m.ph.list[m.ph.chosen], true
	}
	return device{}, false
}

// appArg is how an operation names the app at i of the chosen device's list: its name, or its ID
// when another app of the list has the same name.
func (m *Model) appArg(i int) string {
	a := m.ph.apps[i]
	for j, b := range m.ph.apps {
		if j != i && b.name == a.name {
			return a.appID
		}
	}
	return a.name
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

// phoneOperationKey handles a key that starts an operation on the chosen device; while one runs,
// it says so instead.
// Opening is no operation: it starts the app and returns, so it may run beside one.
func (m *Model) phoneOperationKey(k string) tea.Cmd {
	d, ok := m.chosenDevice()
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
			return m.openOnPhone(d, selected)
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
			return m.startPhoneCheck(d)
		}
	case "u":
		if selected != "" {
			return m.startPhoneUpdate(d, []string{selected})
		}
	case "U":
		if len(m.ph.apps) > 0 {
			return m.startPhoneUpdate(d, nil)
		}
	case "d":
		if selected != "" {
			m.mode, m.removing = modeRemove, selected
		}
	}
	return nil
}

// warned is the lines of results' words, each followed by the warnings of its result.
func warned(words []string, warnings [][]string) []string {
	var lines []string
	for i, w := range words {
		lines = append(lines, w)
		for _, s := range warnings[i] {
			lines = append(lines, app.WarningWords(s))
		}
	}
	return lines
}

// startPhoneInstall installs the arguments of the install field on the chosen device; the
// question before each build is shown on its page.
func (m *Model) startPhoneInstall(args []string) tea.Cmd {
	d, ok := m.chosenDevice()
	if !ok {
		return nil
	}
	return m.start("installing "+strings.Join(args, " ")+" on "+d.name(), func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		var words []string
		var warnings [][]string
		if d.isIOS {
			results, err := m.app.IOSInstall(ctx, d.id(), args, app.IOSInstallOptions{Pick: ask.pick, Confirm: ask.ios}, progress)
			for _, r := range results {
				words, warnings = append(words, app.IOSInstallWords(r)), append(warnings, r.Warnings)
			}
			return warned(words, warnings), err
		}
		results, err := m.app.AndroidInstall(ctx, d.id(), args, app.AndroidInstallOptions{Pick: ask.pick, Confirm: ask.android}, progress)
		for _, r := range results {
			words, warnings = append(words, app.AndroidInstallWords(r)), append(warnings, r.Warnings)
		}
		return warned(words, warnings), err
	})
}

// startPhoneCheck looks for updates of every app of the device d.
func (m *Model) startPhoneCheck(d device) tea.Cmd {
	return m.start("looking for updates of the apps on "+d.name(), func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		check := m.app.AndroidCheck
		if d.isIOS {
			check = m.app.IOSCheck
		}
		results, err := check(ctx, d.id(), nil, progress)
		if results == nil && err != nil {
			return nil, err
		}
		return []string{app.CheckWords(results)}, err
	})
}

// startPhoneUpdate updates the apps named on the device d, or every app for none (an iOS app
// whose profile ends is built again); the question before each build is shown on its page.
func (m *Model) startPhoneUpdate(d device, names []string) tea.Cmd {
	title := "updating every app on " + d.name()
	if len(names) > 0 {
		title = "updating " + strings.Join(names, " ") + " on " + d.name()
	}
	return m.start(title, func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		var words []string
		var warnings [][]string
		var err error
		if d.isIOS {
			var results []app.IOSResult
			results, err = m.app.IOSUpdate(ctx, d.id(), names, ask.ios, progress)
			for _, r := range results {
				words, warnings = append(words, app.IOSUpdateWords(r)), append(warnings, r.Warnings)
			}
			if len(results) == 0 && err == nil {
				words, warnings = append(words, app.NoIOSAppsWords), append(warnings, nil)
			}
		} else {
			var results []app.AndroidResult
			results, err = m.app.AndroidUpdate(ctx, d.id(), names, ask.android, progress)
			for _, r := range results {
				words, warnings = append(words, app.AndroidUpdateWords(r)), append(warnings, r.Warnings)
			}
			if len(results) == 0 && err == nil {
				words, warnings = append(words, app.NoAndroidAppsWords), append(warnings, nil)
			}
		}
		return warned(words, warnings), err
	})
}

// startPhoneRemove removes the app name from the chosen device.
func (m *Model) startPhoneRemove(name string) tea.Cmd {
	d, ok := m.chosenDevice()
	if !ok {
		return nil
	}
	return m.start("removing "+name+" from "+d.name(), func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		remove := m.app.AndroidRemove
		if d.isIOS {
			remove = m.app.IOSRemove
		}
		removed, err := remove(ctx, d.id(), []string{name}, progress)
		var lines []string
		for _, n := range removed {
			lines = append(lines, app.RemoveWords(n))
		}
		return lines, err
	})
}

// openOnPhone starts the app name on the device d, away from the UI thread; what came of it
// comes back as an openedMsg.
func (m *Model) openOnPhone(d device, name string) tea.Cmd {
	open := m.app.AndroidOpen
	if d.isIOS {
		open = m.app.IOSOpen
	}
	run := errors.Async(func() error { return open(m.ctx, d.id(), name) })
	return func() tea.Msg {
		err := run()
		return openedMsg{opened: app.Opened{Name: name}, err: err, phone: d.name()}
	}
}

// phoneQuestionMsg is the question before a build for a device of the operation id: the page's
// title, the app and the question's words. The answer goes back on answer, which has room for
// it, so that the UI thread never waits.
type phoneQuestionMsg struct {
	id                int
	title, app, words string
	answer            chan bool
}

// androidConfirmOn returns the AndroidConfirm of the operation op: it hands the question to the
// UI thread, in order with the operation's progress, and waits for the answer or the end of ctx.
func androidConfirmOn(op *operation) app.AndroidConfirm {
	msgs, id := op.msgs, op.id
	return func(ctx context.Context, q app.AndroidQuestion) (bool, error) {
		answer := make(chan bool, 1)
		send := msgs
		msg := phoneQuestionMsg{id: id, title: "Install on phone", app: q.App, words: app.AndroidQuestionWords(q), answer: answer}
		for {
			select {
			case send <- msg:
				send = nil // asked: now only the answer or the end
			case yes := <-answer:
				return yes, nil
			case <-ctx.Done():
				return false, errors.NewErr(tagAndroidQuestionCancelled, ctx.Err())
			}
		}
	}
}

// iosConfirmOn returns the IOSConfirm of the operation op, as androidConfirmOn does.
func iosConfirmOn(op *operation) app.IOSConfirm {
	msgs, id := op.msgs, op.id
	return func(ctx context.Context, q app.IOSQuestion) (bool, error) {
		answer := make(chan bool, 1)
		send := msgs
		title := "Install on iPhone or iPad"
		if q.Simulator {
			title = "Install on the Simulator"
		}
		msg := phoneQuestionMsg{id: id, title: title, app: q.App, words: app.IOSQuestionWords(q), answer: answer}
		for {
			select {
			case send <- msg:
				send = nil // asked: now only the answer or the end
			case yes := <-answer:
				return yes, nil
			case <-ctx.Done():
				return false, errors.NewErr(tagIOSQuestionCancelled, ctx.Err())
			}
		}
	}
}

// receivePhoneQuestion shows the question of the running operation and waits for its next
// message.
func (m *Model) receivePhoneQuestion(msg phoneQuestionMsg) tea.Cmd {
	op := m.op
	if op == nil || op.id != msg.id {
		msg.answer <- false
		return nil
	}
	m.phoneQuestion = &msg
	if m.mode != modeQuit {
		m.mode = modePhoneAsk
	}
	return waitNext(op)
}

// answerPhone answers the question before a build: yes builds, no builds nothing.
func (m *Model) answerPhone(yes bool) {
	m.phoneQuestion.answer <- yes
	if !yes && m.op != nil {
		m.op.declined = nothingBuilt
	}
	m.phoneQuestion = nil
	m.mode = m.base
}

// phoneQuestionPage is the page of the question before a build for a device.
func (m *Model) phoneQuestionPage() page {
	q := m.phoneQuestion
	lines := []string{"  " + q.words, "", "  Build and install it? y builds; n or Esc builds nothing."}
	return page{title: q.title, subtitle: sanitize.Display(q.app, maxCell), lines: wrapLines(lines, m.width)}
}

// The lines of the Phones page above its apps: the title and a blank line, then, under the
// devices, a blank line and the column headings.
const (
	phonesHeadLines = 2
	phonesGapLines  = 2
)

// phoneNote is a line said under the devices, and whether it is drawn as a failure.
type phoneNote struct {
	text    string
	failure bool
}

// phoneNotes are what is said under the devices: why the phones or the iOS devices could not
// be listed (a failure when no device is listed), that none is connected, and what to do with
// the chosen device when it is not ready.
func (m *Model) phoneNotes() []phoneNote {
	p := &m.ph
	if p.loading && len(p.list) == 0 {
		return nil
	}
	var notes []phoneNote
	none := len(p.list) == 0
	add := func(text string, failure bool) {
		for _, l := range wrapLines(splitLines(text), m.width) {
			notes = append(notes, phoneNote{text: l, failure: failure})
		}
	}
	if p.androidFailure != "" {
		add("  "+p.androidFailure, none)
	}
	if p.iosFailure != "" {
		add("  "+p.iosFailure, none)
	}
	if none && p.androidFailure == "" {
		add("  "+app.NoPhonesWords, false)
	}
	if none && p.iosAsked && p.iosFailure == "" {
		add("  "+app.NoIOSDevicesWords, false)
	}
	if d, ok := m.chosenDevice(); ok && d.isIOS {
		if advice := app.IOSDeviceAdviceWords(d.ios); advice != "" {
			add("  "+advice, false)
		}
	}
	return notes
}

// phoneLines is how many lines the devices and what is said under them take.
func (m *Model) phoneLines() int {
	if m.ph.loading && len(m.ph.list) == 0 {
		return 1
	}
	return min(len(m.ph.list), maxPhoneLines) + len(m.phoneNotes())
}

// phoneAppRows is how many apps the Phones page draws at once.
func (m *Model) phoneAppRows() int {
	return max(1, m.height-phonesHeadLines-m.phoneLines()-phonesGapLines-footerLines-len(m.lower()))
}

// The columns of a device's apps: a phone's, and an iOS device's with the end of the profiles.
var (
	phoneColumns     = []string{"NAME", "VERSION", "STATE", "LABEL"}
	iosDeviceColumns = []string{"NAME", "VERSION", "STATE", "PROFILE", "LABEL"}
)

// phonesPage draws the Phones page.
func (m *Model) phonesPage() string {
	p := &m.ph
	head := m.styles.title.Render("Phones")
	anyIOS := false
	for _, d := range p.list {
		anyIOS = anyIOS || d.isIOS
	}
	switch {
	case p.loading && p.iosAsked:
		head += "  " + m.styles.dim.Render("asking adb and Xcode…")
	case p.loading:
		head += "  " + m.styles.dim.Render("asking adb…")
	case anyIOS:
		head += "  " + m.styles.dim.Render(count(len(p.list), "device", "devices"))
	case len(p.list) > 0 || p.androidFailure == "":
		head += "  " + m.styles.dim.Render(count(len(p.list), "phone", "phones"))
	}
	lines := []string{head, ""}
	switch {
	case len(p.list) > 0 || !p.loading:
	case p.iosAsked:
		lines = append(lines, m.styles.dim.Render("  Asking adb and Xcode for the devices…"))
	default:
		lines = append(lines, m.styles.dim.Render("  Asking adb for the phones…"))
	}
	first := max(0, min(p.chosen-maxPhoneLines+1, len(p.list)-maxPhoneLines))
	for i := first; i < min(len(p.list), first+maxPhoneLines); i++ {
		lines = append(lines, m.phoneRow(i))
	}
	for _, n := range m.phoneNotes() {
		switch {
		case n.failure:
			lines = append(lines, m.styles.failure.Render(cut(n.text, m.width)))
		case len(p.list) > 0:
			lines = append(lines, m.styles.dim.Render(cut(n.text, m.width)))
		default:
			lines = append(lines, cut(n.text, m.width))
		}
	}
	if _, ok := m.chosenDevice(); ok {
		lines = append(lines, "")
		lines = append(lines, m.phoneApps()...)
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

// phoneRow draws the device at i: a mark on the chosen one, its name and its state.
func (m *Model) phoneRow(i int) string {
	d := m.ph.list[i]
	text := d.words()
	if i == m.ph.chosen {
		return m.styles.heading.Render(cut("● "+text, m.width))
	}
	if !d.usable() {
		return m.styles.dim.Render(cut("○ "+text, m.width))
	}
	return cut("○ "+text, m.width)
}

// phoneApps draws the column headings and the visible apps of the chosen device, or what is said
// instead of them.
func (m *Model) phoneApps() []string {
	p := &m.ph
	d, _ := m.chosenDevice()
	switch {
	case p.appsFailure != "":
		var lines []string
		for _, l := range wrapLines(splitLines(p.appsFailure), m.width) {
			lines = append(lines, m.styles.failure.Render(cut(l, m.width)))
		}
		return lines
	case len(p.apps) == 0 && p.appsLoading:
		return []string{m.styles.dim.Render("  Reading the list…")}
	case len(p.apps) == 0 && d.isIOS:
		return []string{cut("  "+app.NoIOSAppsWords+" i installs one.", m.width)}
	case len(p.apps) == 0:
		return []string{cut("  "+app.NoAndroidAppsWords+" i installs one.", m.width)}
	}
	columns := phoneColumns
	if d.isIOS && !d.ios.Simulator {
		columns = iosDeviceColumns
	}
	cells := make([][]string, len(p.apps))
	for i, a := range p.apps {
		cells[i] = []string{sanitize.Display(a.name, maxCell), sanitize.Display(a.version, maxCell), sanitize.Display(a.words, maxCell)}
		if len(columns) == len(iosDeviceColumns) {
			cells[i] = append(cells[i], sanitize.Display(a.profile, maxCell))
		}
		cells[i] = append(cells[i], sanitize.Display(a.label, maxCell))
	}
	widths := columnWidths(columns, cells, m.width-markWidth)
	lines := []string{m.styles.heading.Render(row("  ", columns, widths))}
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
		case p.apps[i].state == app.Outdated || p.apps[i].state == app.Expiring:
			line = m.styles.outdated.Render(line)
		case p.apps[i].state == app.Missing || p.apps[i].state == app.Expired:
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
	if _, ok := m.chosenDevice(); !ok {
		return m.keys([][2]string{{"p", "ask again"}, {"?", "keys"}, {"esc", "back"}})
	}
	// Esc comes last, so that it is always named; q quits as on the list.
	keys := [][2]string{{"i", "install"}, {"c", "check"}, {"u", "update"}, {"U", "all"}, {"d", "remove"}, {"o", "open"}, {"p", "ask again"}, {"l", "output"}, {"↑↓", "move"}, {"esc", "back"}}
	if len(m.ph.list) > 1 {
		keys = append([][2]string{{"tab", "phone"}}, keys...)
	}
	return m.keys(keys)
}
