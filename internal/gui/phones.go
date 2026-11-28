package gui

import (
	"context"
	"strings"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/ios"
)

// tagAndroidQuestionCancelled is the error of a question before a build for a phone that the end
// of its operation's context cancelled before it was answered.
const tagAndroidQuestionCancelled = "GUIAndroidQuestionCancelled"

// nothingBuilt is what the window says when the question before a build was answered no.
const nothingBuilt = "Nothing was built."

// phonesState is the state of the Phones page (docs/SPEC.md §21.6, §23.6).
type phonesState struct {
	// loaded says that adb and Xcode were asked once; loading that they are being asked, seq
	// numbers the questions so that an older answer is left out.
	loaded, loading bool
	seq             int
	// list are the phones adb sees; failure the sentence of why they could not be listed.
	list    []android.Phone
	failure string
	// iosList are the iOS devices and Simulators Xcode sees, iosFailure why they could not be
	// listed; iosAsked is false where iOS is not supported, and the page says nothing of it.
	iosList    []ios.Device
	iosFailure string
	iosAsked   bool
	// chosen is the chosen device's id (device.id).
	chosen string
	// apps are the apps Soft installed on the chosen phone, iosApps on the chosen iOS device;
	// appsFailure why they could not be read; appsSeq numbers the reads.
	apps        []app.AndroidApp
	iosApps     []app.IOSApp
	appsLoaded  bool
	appsFailure string
	appsSeq     int
}

// device is an Android phone or an iOS device or Simulator of the Phones page.
type device struct {
	phone android.Phone
	ios   ios.Device
	isIOS bool
}

// id tells the device from every other of the page, of either kind.
func (d device) id() string {
	if d.isIOS {
		return "ios:" + d.ios.UDID
	}
	return "android:" + d.phone.Serial
}

// usable says whether apps can be installed on the device now.
func (d device) usable() bool {
	if d.isIOS {
		return d.ios.Usable()
	}
	return d.phone.State == android.StateDevice
}

// words names the device in the menu, with its model and system: a Simulator is marked as one.
func (d device) words() string {
	if d.isIOS {
		return app.IOSDeviceWords(d.ios)
	}
	return app.PhoneWords(d.phone)
}

// devices are the page's devices: the Android phones, then the iOS devices and Simulators.
func (s *softState) devices() []device {
	out := make([]device, 0, len(s.ph.list)+len(s.ph.iosList))
	for _, p := range s.ph.list {
		out = append(out, device{phone: p})
	}
	for _, d := range s.ph.iosList {
		out = append(out, device{ios: d, isIOS: true})
	}
	return out
}

// chosenDevice is the chosen device; ok is false when there is none.
func (s *softState) chosenDevice() (device, bool) {
	for _, d := range s.devices() {
		if d.id() == s.ph.chosen {
			return d, true
		}
	}
	return device{}, false
}

// loadPhones asks adb and Xcode for the devices, each on a goroutine, then reads the chosen
// device's list. The page asks when it is shown and on Refresh: Soft does not watch USB.
func (s *softState) loadPhones() {
	w := s.Widget()
	s.ph.seq++
	seq := s.ph.seq
	s.SetState(func() { s.ph.loading = true })
	var list []android.Phone
	var devices []ios.Device
	var androidErr, iosErr error
	left := 2
	done := func() {
		if seq != s.ph.seq {
			return // an older answer: a newer question was asked since
		}
		if left--; left > 0 {
			return
		}
		s.SetState(func() { s.receivePhones(list, devices, androidErr, iosErr) })
		s.loadPhoneApps()
	}
	s.GoErr(func(ctx context.Context) error {
		var err error
		list, err = w.app.AndroidPhones(ctx)
		return err
	}, func(err error) { androidErr = err; done() })
	s.GoErr(func(ctx context.Context) error {
		var err error
		devices, err = w.app.IOSDevices(ctx)
		return err
	}, func(err error) { iosErr = err; done() })
}

// receivePhones keeps what adb and Xcode said, and chooses a device when the chosen one is gone:
// one that is ready before one that is not.
func (s *softState) receivePhones(list []android.Phone, devices []ios.Device, androidErr, iosErr error) {
	w := s.Widget()
	p := &s.ph
	p.loading, p.loaded = false, true
	p.list, p.failure, p.iosList, p.iosFailure = list, "", devices, ""
	if androidErr != nil {
		w.opts.Logger.Warn("the phones cannot be listed", "err", androidErr)
		s.lastErr = androidErr
		p.failure, p.list = app.Message(androidErr), nil
	}
	e, _ := errors.FromError(iosErr)
	p.iosAsked = e == nil || e.Tag != ios.TagNotOnThisSystem
	switch {
	case !p.iosAsked:
		p.iosList = nil
	case iosErr != nil:
		w.opts.Logger.Warn("the iOS devices cannot be listed", "err", iosErr)
		s.lastErr = iosErr
		p.iosFailure, p.iosList = app.Message(iosErr), nil
	}
	if _, ok := s.chosenDevice(); ok {
		return
	}
	p.chosen, p.apps, p.iosApps, p.appsLoaded, p.appsFailure = "", nil, nil, false, ""
	all := s.devices()
	for _, d := range all {
		if d.usable() {
			p.chosen = d.id()
			return
		}
	}
	if len(all) > 0 {
		p.chosen = all[0].id()
	}
}

// choosePhone chooses the device id and reads its list.
func (s *softState) choosePhone(id string) {
	if id == s.ph.chosen {
		return
	}
	s.SetState(func() {
		s.ph.chosen, s.ph.apps, s.ph.iosApps, s.ph.appsLoaded, s.ph.appsFailure = id, nil, nil, false, ""
	})
	s.loadPhoneApps()
}

// loadPhoneApps reads the chosen device's list on a goroutine.
func (s *softState) loadPhoneApps() {
	w := s.Widget()
	d, ok := s.chosenDevice()
	if !ok {
		return
	}
	id := d.id()
	s.ph.appsSeq++
	seq := s.ph.appsSeq
	var apps []app.AndroidApp
	var iosApps []app.IOSApp
	s.GoErr(func(ctx context.Context) error {
		var err error
		if d.isIOS {
			iosApps, err = w.app.IOSApps(ctx, d.ios.UDID)
		} else {
			apps, err = w.app.AndroidApps(ctx, d.phone.Serial)
		}
		return err
	}, func(err error) {
		if seq != s.ph.appsSeq || id != s.ph.chosen {
			return
		}
		s.SetState(func() {
			s.ph.appsLoaded = true
			if err != nil {
				w.opts.Logger.Warn("the list of a device cannot be read", "device", id, "err", err)
				s.lastErr = err
				s.ph.appsFailure, s.ph.apps, s.ph.iosApps = app.Message(err), nil, nil
				return
			}
			s.ph.appsFailure, s.ph.apps, s.ph.iosApps = "", apps, iosApps
		})
	})
}

// appArg is how an operation names an app of the chosen phone's list: its name, or its ID when
// another app of the list has the same name.
func (s *softState) appArg(a app.AndroidApp) string {
	for _, b := range s.ph.apps {
		if b.AppID != a.AppID && b.Name == a.Name {
			return a.AppID
		}
	}
	return a.Name
}

// phoneName names a phone in a sentence: its model, or its serial.
func phoneName(p android.Phone) string {
	if p.Model != "" {
		return safe(p.Model)
	}
	return safe(p.Serial)
}

// appTitle is what an app's row is titled with: its label, or its name.
func appTitle(a app.AndroidApp) string {
	if a.Label != "" {
		return safe(a.Label)
	}
	return safe(a.Name)
}

// askAndroidInstall opens the install dialog of the chosen phone and installs what it asks for.
func (s *softState) askAndroidInstall(bc m.BuildContext, phone android.Phone) {
	result := showDialog(bc, func(bc m.BuildContext) m.Widget { return newInstallDialog(phoneName(phone), "android") })
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			if req, ok := v.(installRequest); ok {
				s.post(func() { s.androidInstall(bc, phone, req.args) })
			}
		case <-ctx.Done():
		}
	})
}

// androidInstall installs the arguments on the phone; the question before each build is a dialog.
func (s *softState) androidInstall(bc m.BuildContext, phone android.Phone, args []string) {
	a := s.Widget().app
	s.start(bc, "An install on a phone", "Installing "+safe(strings.Join(args, " "))+" on "+phoneName(phone), func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		results, err := a.AndroidInstall(ctx, phone.Serial, args, app.AndroidInstallOptions{Pick: ask.pick, Confirm: ask.android}, progress)
		return resultLines(results, app.AndroidInstallWords, func(r app.AndroidResult) []string { return r.Warnings }), err
	})
}

// androidCheck looks for updates of every app of the phone.
func (s *softState) androidCheck(bc m.BuildContext, phone android.Phone) {
	a := s.Widget().app
	s.start(bc, "A check", "Looking for updates of the apps on "+phoneName(phone), func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		results, err := a.AndroidCheck(ctx, phone.Serial, nil, progress)
		if results == nil && err != nil {
			return nil, err
		}
		return []string{capitalized(app.CheckWords(results)) + "."}, err
	})
}

// androidUpdate updates the apps named on the phone, or every app for none; the question before
// each build is a dialog.
func (s *softState) androidUpdate(bc m.BuildContext, phone android.Phone, names []string) {
	a := s.Widget().app
	title := "Updating every app on " + phoneName(phone)
	if len(names) > 0 {
		title = "Updating " + safe(strings.Join(names, " ")) + " on " + phoneName(phone)
	}
	s.start(bc, "An update on a phone", title, func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		results, err := a.AndroidUpdate(ctx, phone.Serial, names, ask.android, progress)
		lines := resultLines(results, app.AndroidUpdateWords, func(r app.AndroidResult) []string { return r.Warnings })
		if len(results) == 0 && err == nil {
			lines = append(lines, app.NoAndroidAppsWords)
		}
		return lines, err
	})
}

// askAndroidRemove asks whether to remove an app from the phone, and removes it.
func (s *softState) askAndroidRemove(bc m.BuildContext, phone android.Phone, a app.AndroidApp) {
	name := s.appArg(a)
	result := showDialog(bc, func(bc m.BuildContext) m.Widget {
		return m.NewAlertDialog(m.AlertDialogOpts{
			Title:   m.NewText("Remove " + appTitle(a) + " from " + phoneName(phone) + "?"),
			Content: m.NewText("The app " + safe(a.AppID) + " and its data on the phone are removed."),
			Actions: []m.Widget{
				m.NewTextButton(func() { m.NavigatorPop(bc, false) }, m.NewText("Cancel")),
				m.NewFilledButton(func() { m.NavigatorPop(bc, true) }, m.NewText("Remove")),
			},
		})
	})
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			if yes, _ := v.(bool); yes {
				s.post(func() { s.androidRemove(bc, phone, name) })
			}
		case <-ctx.Done():
		}
	})
}

// androidRemove removes the app name from the phone.
func (s *softState) androidRemove(bc m.BuildContext, phone android.Phone, name string) {
	a := s.Widget().app
	s.start(bc, "A removal from a phone", "Removing "+safe(name)+" from "+phoneName(phone), func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		removed, err := a.AndroidRemove(ctx, phone.Serial, []string{name}, progress)
		var lines []string
		for _, n := range removed {
			lines = append(lines, app.RemoveWords(n))
		}
		return lines, err
	})
}

// androidOpen starts the app name on the phone. Opening is no operation: it may run beside one.
func (s *softState) androidOpen(bc m.BuildContext, phone android.Phone, name string) {
	w := s.Widget()
	s.GoErr(func(ctx context.Context) error {
		return w.app.AndroidOpen(ctx, phone.Serial, name)
	}, func(err error) {
		s.lastErr = err
		if err != nil {
			w.opts.Logger.Error("an app cannot be opened on a phone", "app", name, "serial", phone.Serial, "err", err)
			s.showFailure(bc, "Opening "+safe(name)+" on "+phoneName(phone), err, nil)
			return
		}
		s.snack(bc, "Started "+safe(name)+" on "+phoneName(phone)+".")
	})
}

// androidConfirmOn returns the AndroidConfirm of the operation op: it shows the question in a
// dialog on the UI thread and waits for the answer or the end of ctx.
func (s *softState) androidConfirmOn(bc m.BuildContext, op *operation) app.AndroidConfirm {
	return func(ctx context.Context, q app.AndroidQuestion) (bool, error) {
		answer := make(chan bool, 1) // room for the answer: the UI thread never waits
		s.post(func() {
			s.askBuildQuestion(bc, op, func(bc m.BuildContext) m.Widget { return androidQuestionDialog(bc, q) }, answer)
		})
		select {
		case yes := <-answer:
			return yes, nil
		case <-ctx.Done():
			return false, errors.NewErr(tagAndroidQuestionCancelled, ctx.Err())
		}
	}
}

// askBuildQuestion shows the question before a build for a phone or an iOS device, which dialog
// builds; "Build and install" answers yes, Cancel or a tap beside the dialog no.
func (s *softState) askBuildQuestion(bc m.BuildContext, op *operation, dialog func(bc m.BuildContext) m.Widget, answer chan<- bool) {
	result := showDialog(bc, dialog)
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			yes, _ := v.(bool)
			s.post(func() {
				if !yes {
					op.declined = nothingBuilt
				}
				answer <- yes
			})
		case <-ctx.Done():
		}
	})
}

// androidQuestionDialog says what Soft will build, with which tool, and where it installs it.
func androidQuestionDialog(bc m.BuildContext, q app.AndroidQuestion) m.Widget {
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title: m.NewText("Build " + safe(q.App) + " for " + safe(q.Phone) + "?"),
		Content: m.NewSizedBox(m.NewText(app.AndroidQuestionWords(q), m.TextOpts{Style: m.ThemeOf(bc).TextTheme.BodyMedium}),
			m.SizedBoxOpts{Width: m.Some(480.0)}),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc, false) }, m.NewText("Cancel")),
			m.NewFilledButton(func() { m.NavigatorPop(bc, true) }, m.NewText("Build and install")),
		},
	})
}

// buildPhones builds the Phones page: its title and bar (the device, Install on phone…, Check
// for updates, Refresh), the chosen device's apps or what stands for them, and the running
// operation.
func (s *softState) buildPhones(bc m.BuildContext) m.Widget {
	t := m.ThemeOf(bc)
	p := &s.ph
	all := s.devices()
	d, chosen := s.chosenDevice()
	muted := t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	var content m.Widget
	switch {
	case !p.loaded:
		content = m.NewCenter(m.NewCircularProgressIndicator())
	case len(all) == 0 && (p.failure != "" || p.iosFailure != ""):
		content = s.message(bc, m.Icons.ErrorOutline(), "The phones cannot be listed", strings.Join(s.noDeviceLines(), "\n"))
	case len(all) == 0:
		content = s.message(bc, m.Icons.PhoneAndroidOutlined(), "Connect a phone", strings.Join(s.noDeviceLines(), "\n")+"\nThen press Refresh.")
	case d.isIOS:
		content = s.iosDeviceApps(bc, d.ios)
	default:
		content = s.phoneApps(bc, d.phone)
	}
	header := []m.Widget{m.NewText("Phones", m.TextOpts{Style: t.TextTheme.HeadlineSmall})}
	if p.loaded && (len(all) > 0 || p.failure == "" && p.iosFailure == "") {
		count := plural(len(all), "phone", "phones")
		if len(p.iosList) > 0 {
			count = plural(len(all), "device", "devices")
		}
		header = append(header, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}), m.NewText(count, m.TextOpts{Style: muted}))
	}
	var install, check func()
	switch {
	case chosen && d.isIOS:
		install = s.idle(func() { s.askIOSInstall(bc, d.ios) })
		if len(p.iosApps) > 0 {
			check = s.idle(func() { s.iosCheck(bc, d.ios) })
		}
	case chosen:
		install = s.idle(func() { s.askAndroidInstall(bc, d.phone) })
		if len(p.apps) > 0 {
			check = s.idle(func() { s.androidCheck(bc, d.phone) })
		}
	}
	var refresh func()
	if !p.loading {
		refresh = s.loadPhones
	}
	var menu m.Widget
	if len(all) > 1 {
		items := make([]*m.DropdownMenuItem[string], 0, len(all))
		for _, d := range all {
			items = append(items, m.NewDropdownMenuItem(m.NewText(d.words()), m.DropdownMenuItemOpts[string]{Value: m.Some(d.id())}))
		}
		menu = m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 8, 24, 0), m.NewAlign(m.NewDropdownButton(items, func(v m.Opt[string]) {
			if id, ok := v.Get(); ok {
				s.choosePhone(id)
			}
		}, m.DropdownButtonOpts[string]{Value: m.Some(p.chosen)}), m.AlignOpts{Alignment: m.AlignmentCenterLeft}))
	}
	bar := []m.Widget{
		m.NewFilledButtonIcon(install, m.NewText("Install on phone…"), m.FilledButtonIconOpts{Icon: m.NewIcon(m.Icons.Add())}),
		m.NewOutlinedButtonIcon(check, m.NewText("Check for updates"), m.OutlinedButtonIconOpts{Icon: m.NewIcon(m.Icons.SystemUpdateAlt())}),
		m.NewOutlinedButtonIcon(refresh, m.NewText("Refresh"), m.OutlinedButtonIconOpts{Icon: m.NewIcon(m.Icons.Refresh())}),
	}
	children := []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 20, 24, 0), m.NewRow(header, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentBaseline, TextBaseline: m.TextBaselineAlphabetic})),
	}
	if menu != nil {
		children = append(children, menu)
	}
	children = append(children, m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 12, 24, 4), m.NewWrap(bar, m.WrapOpts{Spacing: 8, RunSpacing: 8})))
	if len(all) > 0 {
		// A listing that failed while the other listed devices: said under the bar, dimmed.
		for _, failure := range []string{p.failure, p.iosFailure} {
			if failure != "" {
				children = append(children, m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 4, 24, 4), m.NewRow([]m.Widget{
					m.NewIcon(m.Icons.InfoOutline(), m.IconOpts{Size: m.Some(18.0), Color: m.Some(t.ColorScheme.OnSurfaceVariant())}),
					m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
					m.NewExpanded(m.NewText(failure, m.TextOpts{Style: muted})),
				})))
			}
		}
	}
	children = append(children, m.NewExpanded(content))
	if s.op != nil {
		children = append(children, s.buildProgress(bc))
	}
	return m.NewColumn(children, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// noDeviceLines say why the page lists no device: of adb, then of Xcode where iOS is supported.
func (s *softState) noDeviceLines() []string {
	p := &s.ph
	lines := []string{app.NoPhonesWords}
	if p.failure != "" {
		lines[0] = p.failure
	}
	switch {
	case !p.iosAsked:
	case p.iosFailure != "":
		lines = append(lines, p.iosFailure)
	default:
		lines = append(lines, app.NoIOSDevicesWords)
	}
	return lines
}

// phoneApps builds what the page shows of the chosen phone: a sentence when it is not ready, then
// its apps, or what stands for them.
func (s *softState) phoneApps(bc m.BuildContext, phone android.Phone) m.Widget {
	t := m.ThemeOf(bc)
	p := &s.ph
	var top []m.Widget
	if words := app.PhoneStateWords(phone); phone.State != android.StateDevice || !phone.Supported() {
		top = append(top, m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 8, 24, 8), m.NewRow([]m.Widget{
			m.NewIcon(m.Icons.ErrorOutline(), m.IconOpts{Color: m.Some(t.ColorScheme.Error())}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewExpanded(m.NewText(phoneName(phone)+": "+words+".", m.TextOpts{Style: t.TextTheme.BodyMedium})),
		})))
	}
	var list m.Widget
	switch {
	case p.appsFailure != "":
		list = s.message(bc, m.Icons.ErrorOutline(), "The list of the phone cannot be read", p.appsFailure)
	case !p.appsLoaded:
		list = m.NewCenter(m.NewCircularProgressIndicator())
	case len(p.apps) == 0:
		list = s.message(bc, m.Icons.PhoneAndroidOutlined(), "No apps yet",
			app.NoAndroidAppsWords+"\nInstall on phone… builds an application whose soft.toml lists android, and installs it.")
	default:
		list = m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
			return s.phoneAppRow(bc, phone, p.apps[i])
		}, m.ListViewOpts{ItemCount: m.Some(len(p.apps)), Padding: m.NewEdgeInsetsSymmetric(8, 0)})
	}
	return m.NewColumn(append(top, m.NewExpanded(list)), m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// phoneAppRow is a row of the phone's apps: its label, name and version, its state, and Update
// (when outdated or missing), Open and Remove.
func (s *softState) phoneAppRow(bc m.BuildContext, phone android.Phone, a app.AndroidApp) m.Widget {
	t := m.ThemeOf(bc)
	name := s.appArg(a)
	st := app.AndroidAppState(a)
	trailing := []m.Widget{}
	if words := app.AndroidStateWords(a); words != "" {
		color := t.ColorScheme.Primary()
		if st == app.Missing {
			color = t.ColorScheme.Error()
		}
		trailing = append(trailing, m.NewText(words, m.TextOpts{Style: t.TextTheme.LabelLarge.CopyWith(m.TextStyleOpts{Color: m.Some(color)})}))
	}
	if st == app.Outdated || st == app.Missing {
		trailing = append(trailing, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewFilledButtonTonal(s.idle(func() { s.androidUpdate(bc, phone, []string{name}) }), m.NewText("Update")))
	}
	trailing = append(trailing, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(4.0)}),
		m.NewIconButton(func() { s.androidOpen(bc, phone, name) }, m.NewIcon(m.Icons.OpenInNew()), m.IconButtonOpts{Tooltip: "Open " + appTitle(a)}),
		m.NewIconButton(s.idle(func() { s.askAndroidRemove(bc, phone, a) }), m.NewIcon(m.Icons.DeleteOutline()), m.IconButtonOpts{Tooltip: "Remove " + appTitle(a)}))
	return m.NewListTile(m.ListTileOpts{
		Leading: m.NewIcon(m.Icons.PhoneAndroidOutlined(), m.IconOpts{Size: m.Some(32.0), Color: m.Some(t.ColorScheme.OnSurfaceVariant())}),
		Title:   m.NewText(appTitle(a), m.TextOpts{MaxLines: m.Some(1), Overflow: m.TextOverflowEllipsis}),
		Subtitle: m.NewText(safe(a.Name)+" · "+safe(a.Version)+" · "+safe(a.AppID),
			m.TextOpts{MaxLines: m.Some(1), Overflow: m.TextOverflowEllipsis}),
		Trailing:       m.NewRow(trailing, m.RowOpts{MainAxisSize: m.MainAxisSizeMin}),
		ContentPadding: m.NewEdgeInsetsFromLTRB(24, 0, 12, 0),
	})
}
