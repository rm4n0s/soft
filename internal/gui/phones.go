package gui

import (
	"context"
	"strings"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
)

// tagAndroidQuestionCancelled is the error of a question before a build for a phone that the end
// of its operation's context cancelled before it was answered.
const tagAndroidQuestionCancelled = "GUIAndroidQuestionCancelled"

// nothingBuilt is what the window says when the question before a build was answered no.
const nothingBuilt = "Nothing was built."

// phonesState is the state of the Phones page (docs/SPEC.md §21.6).
type phonesState struct {
	// loaded says that adb was asked once; loading that it is being asked, seq numbers the
	// questions so that an older answer is left out.
	loaded, loading bool
	seq             int
	// list are the phones adb sees; failure the sentence of why they could not be listed.
	list    []android.Phone
	failure string
	// serial is the chosen phone's serial.
	serial string
	// apps are the apps Soft installed on the chosen phone; appsFailure why they could not be
	// read; appsSeq numbers the reads.
	apps        []app.AndroidApp
	appsLoaded  bool
	appsFailure string
	appsSeq     int
}

// loadPhones asks adb for the phones on a goroutine, then reads the chosen phone's list. The page
// asks when it is shown and on Refresh: Soft does not watch USB.
func (s *softState) loadPhones() {
	w := s.Widget()
	s.ph.seq++
	seq := s.ph.seq
	s.SetState(func() { s.ph.loading = true })
	var list []android.Phone
	s.GoErr(func(ctx context.Context) error {
		var err error
		list, err = w.app.AndroidPhones(ctx)
		return err
	}, func(err error) {
		if seq != s.ph.seq {
			return // an older answer: a newer question was asked since
		}
		s.SetState(func() {
			p := &s.ph
			p.loading, p.loaded = false, true
			if err != nil {
				w.opts.Logger.Warn("the phones cannot be listed", "err", err)
				s.lastErr = err
				p.failure, p.list, p.serial, p.apps, p.appsFailure = app.Message(err), nil, "", nil, ""
				return
			}
			p.failure, p.list = "", list
			if _, ok := s.chosenPhone(); !ok {
				p.serial, p.apps, p.appsLoaded = "", nil, false
				for _, ph := range list {
					if ph.State == android.StateDevice {
						p.serial = ph.Serial // a phone that is ready before one that is not
						break
					}
				}
				if p.serial == "" && len(list) > 0 {
					p.serial = list[0].Serial
				}
			}
		})
		s.loadPhoneApps()
	})
}

// choosePhone chooses the phone serial and reads its list.
func (s *softState) choosePhone(serial string) {
	if serial == s.ph.serial {
		return
	}
	s.SetState(func() { s.ph.serial, s.ph.apps, s.ph.appsLoaded, s.ph.appsFailure = serial, nil, false, "" })
	s.loadPhoneApps()
}

// loadPhoneApps reads the chosen phone's list on a goroutine.
func (s *softState) loadPhoneApps() {
	w := s.Widget()
	serial := s.ph.serial
	if serial == "" {
		return
	}
	s.ph.appsSeq++
	seq := s.ph.appsSeq
	var apps []app.AndroidApp
	s.GoErr(func(ctx context.Context) error {
		var err error
		apps, err = w.app.AndroidApps(ctx, serial)
		return err
	}, func(err error) {
		if seq != s.ph.appsSeq || serial != s.ph.serial {
			return
		}
		s.SetState(func() {
			s.ph.appsLoaded = true
			if err != nil {
				w.opts.Logger.Warn("the list of a phone cannot be read", "serial", serial, "err", err)
				s.lastErr = err
				s.ph.appsFailure, s.ph.apps = app.Message(err), nil
				return
			}
			s.ph.appsFailure, s.ph.apps = "", apps
		})
	})
}

// chosenPhone is the chosen phone; ok is false when there is none.
func (s *softState) chosenPhone() (android.Phone, bool) {
	for _, p := range s.ph.list {
		if p.Serial == s.ph.serial {
			return p, true
		}
	}
	return android.Phone{}, false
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
	result := m.ShowDialog[any](bc, func(bc m.BuildContext) m.Widget { return newInstallDialog(phoneName(phone)) })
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
	result := m.ShowDialog[any](bc, func(bc m.BuildContext) m.Widget {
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
		s.post(func() { s.askAndroidQuestion(bc, op, q, answer) })
		select {
		case yes := <-answer:
			return yes, nil
		case <-ctx.Done():
			return false, errors.NewErr(tagAndroidQuestionCancelled, ctx.Err())
		}
	}
}

// askAndroidQuestion shows the question before a build; "Build and install" answers yes,
// Cancel or a tap beside the dialog no.
func (s *softState) askAndroidQuestion(bc m.BuildContext, op *operation, q app.AndroidQuestion, answer chan<- bool) {
	result := m.ShowDialog[any](bc, func(bc m.BuildContext) m.Widget { return androidQuestionDialog(bc, q) })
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

// buildPhones builds the Phones page: its title and bar (the phone, Install on phone…, Check for
// updates, Refresh), the chosen phone's apps or what stands for them, and the running operation.
func (s *softState) buildPhones(bc m.BuildContext) m.Widget {
	t := m.ThemeOf(bc)
	p := &s.ph
	phone, chosen := s.chosenPhone()
	var content m.Widget
	switch {
	case p.failure != "":
		content = s.message(bc, m.Icons.ErrorOutline(), "The phones cannot be listed", p.failure)
	case !p.loaded:
		content = m.NewCenter(m.NewCircularProgressIndicator())
	case len(p.list) == 0:
		content = s.message(bc, m.Icons.PhoneAndroidOutlined(), "Connect a phone", app.NoPhonesWords+"\nThen press Refresh.")
	default:
		content = s.phoneApps(bc, phone)
	}
	header := []m.Widget{m.NewText("Phones", m.TextOpts{Style: t.TextTheme.HeadlineSmall})}
	if p.loaded && p.failure == "" {
		header = append(header, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewText(plural(len(p.list), "phone", "phones"), m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})}))
	}
	var install, check func()
	if chosen {
		install = s.idle(func() { s.askAndroidInstall(bc, phone) })
		if len(p.apps) > 0 {
			check = s.idle(func() { s.androidCheck(bc, phone) })
		}
	}
	var refresh func()
	if !p.loading {
		refresh = s.loadPhones
	}
	var menu m.Widget
	if len(p.list) > 1 {
		items := make([]*m.DropdownMenuItem[string], 0, len(p.list))
		for _, ph := range p.list {
			items = append(items, m.NewDropdownMenuItem(m.NewText(app.PhoneWords(ph)), m.DropdownMenuItemOpts[string]{Value: m.Some(ph.Serial)}))
		}
		menu = m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 8, 24, 0), m.NewAlign(m.NewDropdownButton(items, func(v m.Opt[string]) {
			if serial, ok := v.Get(); ok {
				s.choosePhone(serial)
			}
		}, m.DropdownButtonOpts[string]{Value: m.Some(p.serial)}), m.AlignOpts{Alignment: m.AlignmentCenterLeft}))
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
	children = append(children,
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 12, 24, 4), m.NewWrap(bar, m.WrapOpts{Spacing: 8, RunSpacing: 8})),
		m.NewExpanded(content),
	)
	if s.op != nil {
		children = append(children, s.buildProgress(bc))
	}
	return m.NewColumn(children, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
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
