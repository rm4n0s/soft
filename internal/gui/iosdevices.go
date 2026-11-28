package gui

import (
	"context"
	"strings"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// tagIOSQuestionCancelled is the error of a question before a build for an iOS device or
// Simulator that the end of its operation's context cancelled before it was answered.
const tagIOSQuestionCancelled = "GUIIOSQuestionCancelled"

// iosName names an iOS device in a sentence: "Alex’s iPhone", "the Simulator iPhone 17", or its
// UDID when it has no name.
func iosName(d ios.Device) string {
	name := safe(d.Name)
	if name == "" {
		name = safe(d.UDID)
	}
	if d.Simulator {
		return "the Simulator " + name
	}
	return name
}

// iosAppTitle is what an iOS app's row is titled with: its label, or its name.
func iosAppTitle(a app.IOSApp) string {
	if a.Label != "" {
		return safe(a.Label)
	}
	return safe(a.Name)
}

// iosArg is how an operation names an app of the chosen iOS device's list: its name, or its
// bundle identifier when another app of the list has the same name.
func (s *softState) iosArg(a app.IOSApp) string {
	for _, b := range s.ph.iosApps {
		if b.AppID != a.AppID && b.Name == a.Name {
			return a.AppID
		}
	}
	return a.Name
}

// askIOSInstall opens the install dialog of the chosen iOS device and installs what it asks for.
func (s *softState) askIOSInstall(bc m.BuildContext, d ios.Device) {
	result := showDialog(bc, func(bc m.BuildContext) m.Widget { return newInstallDialog(iosName(d), "ios") })
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			if req, ok := v.(installRequest); ok {
				s.post(func() { s.iosInstall(bc, d, req.args) })
			}
		case <-ctx.Done():
		}
	})
}

// iosResultLines are the lines of what an install or an update did on an iOS device.
func iosResultLines(results []app.IOSResult, words func(app.IOSResult) string) []string {
	return resultLines(results, words, func(r app.IOSResult) []string { return r.Warnings })
}

// iosInstall installs the arguments on the iOS device; the question before each build is a
// dialog.
func (s *softState) iosInstall(bc m.BuildContext, d ios.Device, args []string) {
	a := s.Widget().app
	s.start(bc, "An install on a device", "Installing "+safe(strings.Join(args, " "))+" on "+iosName(d), func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		results, err := a.IOSInstall(ctx, d.UDID, args, app.IOSInstallOptions{Pick: ask.pick, Confirm: ask.ios}, progress)
		return iosResultLines(results, app.IOSInstallWords), err
	})
}

// iosCheck looks for updates of every app of the iOS device.
func (s *softState) iosCheck(bc m.BuildContext, d ios.Device) {
	a := s.Widget().app
	s.start(bc, "A check", "Looking for updates of the apps on "+iosName(d), func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		results, err := a.IOSCheck(ctx, d.UDID, nil, progress)
		if results == nil && err != nil {
			return nil, err
		}
		return []string{capitalized(app.CheckWords(results)) + "."}, err
	})
}

// iosUpdate updates or renews the apps named on the iOS device, or every app for none; the
// question before each build is a dialog.
func (s *softState) iosUpdate(bc m.BuildContext, d ios.Device, names []string) {
	a := s.Widget().app
	title := "Updating every app on " + iosName(d)
	if len(names) > 0 {
		title = "Updating " + safe(strings.Join(names, " ")) + " on " + iosName(d)
	}
	s.start(bc, "An update on a device", title, func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		results, err := a.IOSUpdate(ctx, d.UDID, names, ask.ios, progress)
		lines := iosResultLines(results, app.IOSUpdateWords)
		if len(results) == 0 && err == nil {
			lines = append(lines, app.NoIOSAppsWords)
		}
		return lines, err
	})
}

// askIOSRemove asks whether to remove an app from the iOS device, and removes it.
func (s *softState) askIOSRemove(bc m.BuildContext, d ios.Device, a app.IOSApp) {
	name := s.iosArg(a)
	result := showDialog(bc, func(bc m.BuildContext) m.Widget {
		return m.NewAlertDialog(m.AlertDialogOpts{
			Title:   m.NewText("Remove " + iosAppTitle(a) + " from " + iosName(d) + "?"),
			Content: m.NewText("The app " + safe(a.AppID) + " and its data on the device are removed."),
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
				s.post(func() { s.iosRemove(bc, d, name) })
			}
		case <-ctx.Done():
		}
	})
}

// iosRemove removes the app name from the iOS device.
func (s *softState) iosRemove(bc m.BuildContext, d ios.Device, name string) {
	a := s.Widget().app
	s.start(bc, "A removal from a device", "Removing "+safe(name)+" from "+iosName(d), func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		removed, err := a.IOSRemove(ctx, d.UDID, []string{name}, progress)
		var lines []string
		for _, n := range removed {
			lines = append(lines, app.RemoveWords(n))
		}
		return lines, err
	})
}

// iosOpen starts the app name on the iOS device. Opening is no operation: it may run beside one.
func (s *softState) iosOpen(bc m.BuildContext, d ios.Device, name string) {
	w := s.Widget()
	s.GoErr(func(ctx context.Context) error {
		return w.app.IOSOpen(ctx, d.UDID, name)
	}, func(err error) {
		s.lastErr = err
		if err != nil {
			w.opts.Logger.Error("an app cannot be opened on an iOS device", "app", name, "device", d.UDID, "err", err)
			s.showFailure(bc, "Opening "+safe(name)+" on "+iosName(d), err, nil)
			return
		}
		s.snack(bc, "Started "+safe(name)+" on "+iosName(d)+".")
	})
}

// iosConfirmOn returns the IOSConfirm of the operation op: it shows the question in a dialog on
// the UI thread and waits for the answer or the end of ctx.
func (s *softState) iosConfirmOn(bc m.BuildContext, op *operation) app.IOSConfirm {
	return func(ctx context.Context, q app.IOSQuestion) (bool, error) {
		answer := make(chan bool, 1) // room for the answer: the UI thread never waits
		s.post(func() {
			s.askBuildQuestion(bc, op, func(bc m.BuildContext) m.Widget { return iosQuestionDialog(bc, q) }, answer)
		})
		select {
		case yes := <-answer:
			return yes, nil
		case <-ctx.Done():
			return false, errors.NewErr(tagIOSQuestionCancelled, ctx.Err())
		}
	}
}

// iosQuestionDialog says what Soft will build, with which tool, how it is signed and where it
// installs it.
func iosQuestionDialog(bc m.BuildContext, q app.IOSQuestion) m.Widget {
	where := safe(q.Device)
	if q.Simulator {
		where = "the Simulator " + where
	}
	title := "Build " + safe(q.App) + " for " + where + "?"
	if q.Renewal {
		title = "Renew " + safe(q.App) + " on " + where + "?"
	}
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title: m.NewText(title),
		Content: m.NewSizedBox(m.NewText(app.IOSQuestionWords(q), m.TextOpts{Style: m.ThemeOf(bc).TextTheme.BodyMedium}),
			m.SizedBoxOpts{Width: m.Some(480.0)}),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc, false) }, m.NewText("Cancel")),
			m.NewFilledButton(func() { m.NavigatorPop(bc, true) }, m.NewText("Build and install")),
		},
	})
}

// iosDeviceApps builds what the page shows of the chosen iOS device: what to do when it is not
// ready, then its apps, or what stands for them.
func (s *softState) iosDeviceApps(bc m.BuildContext, d ios.Device) m.Widget {
	t := m.ThemeOf(bc)
	p := &s.ph
	var top []m.Widget
	if words := app.IOSDeviceAdviceWords(d); words != "" {
		top = append(top, m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 8, 24, 8), m.NewRow([]m.Widget{
			m.NewIcon(m.Icons.ErrorOutline(), m.IconOpts{Color: m.Some(t.ColorScheme.Error())}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewExpanded(m.NewText(words, m.TextOpts{Style: t.TextTheme.BodyMedium})),
		})))
	}
	var list m.Widget
	switch {
	case p.appsFailure != "":
		list = s.message(bc, m.Icons.ErrorOutline(), "The list of the device cannot be read", p.appsFailure)
	case !p.appsLoaded:
		list = m.NewCenter(m.NewCircularProgressIndicator())
	case len(p.iosApps) == 0:
		list = s.message(bc, m.Icons.PhoneIphone(), "No apps yet",
			app.NoIOSAppsWords+"\nInstall on phone… builds an application whose soft.toml lists ios, and installs it.")
	default:
		list = m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
			return s.iosAppRow(bc, d, p.iosApps[i])
		}, m.ListViewOpts{ItemCount: m.Some(len(p.iosApps)), Padding: m.NewEdgeInsetsSymmetric(8, 0)})
	}
	return m.NewColumn(append(top, m.NewExpanded(list)), m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// iosAppRow is a row of an iOS device's apps: its label, name, version, bundle identifier and
// the end of its profile, its state, and Update or Renew (when outdated, missing, about to
// expire or expired), Open and Remove.
func (s *softState) iosAppRow(bc m.BuildContext, d ios.Device, a app.IOSApp) m.Widget {
	t := m.ThemeOf(bc)
	now := s.Widget().opts.Now()
	name := s.iosArg(a)
	st := app.IOSAppState(a, now)
	trailing := []m.Widget{}
	if words := app.IOSAppStateWords(a, now); words != "" {
		color := t.ColorScheme.Primary()
		if st == app.Missing || st == app.Expired {
			color = t.ColorScheme.Error()
		}
		trailing = append(trailing, m.NewText(words, m.TextOpts{Style: t.TextTheme.LabelLarge.CopyWith(m.TextStyleOpts{Color: m.Some(color)})}))
	}
	switch st {
	case app.Outdated, app.Missing, app.Expiring, app.Expired:
		label := "Update"
		if st == app.Expiring || st == app.Expired {
			label = "Renew"
		}
		trailing = append(trailing, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewFilledButtonTonal(s.idle(func() { s.iosUpdate(bc, d, []string{name}) }), m.NewText(label)))
	}
	trailing = append(trailing, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(4.0)}),
		m.NewIconButton(func() { s.iosOpen(bc, d, name) }, m.NewIcon(m.Icons.OpenInNew()), m.IconButtonOpts{Tooltip: "Open " + iosAppTitle(a)}),
		m.NewIconButton(s.idle(func() { s.askIOSRemove(bc, d, a) }), m.NewIcon(m.Icons.DeleteOutline()), m.IconButtonOpts{Tooltip: "Remove " + iosAppTitle(a)}))
	subtitle := safe(a.Name) + " · " + safe(a.Version) + " · " + safe(a.AppID)
	if expiry := app.IOSExpiryWords(a.ExpiresAt, now); expiry != "" {
		subtitle += " · " + expiry
	}
	return m.NewListTile(m.ListTileOpts{
		Leading:        m.NewIcon(m.Icons.PhoneIphone(), m.IconOpts{Size: m.Some(32.0), Color: m.Some(t.ColorScheme.OnSurfaceVariant())}),
		Title:          m.NewText(iosAppTitle(a), m.TextOpts{MaxLines: m.Some(1), Overflow: m.TextOverflowEllipsis}),
		Subtitle:       m.NewText(subtitle, m.TextOpts{MaxLines: m.Some(1), Overflow: m.TextOverflowEllipsis}),
		Trailing:       m.NewRow(trailing, m.RowOpts{MainAxisSize: m.MainAxisSizeMin}),
		ContentPadding: m.NewEdgeInsetsFromLTRB(24, 0, 12, 0),
	})
}

// loadIOSTeam asks on a goroutine which team a build for a device is signed with. Where iOS is
// not supported the Settings page has no iOS group.
func (s *softState) loadIOSTeam() {
	w := s.Widget()
	var team app.IOSTeamInfo
	s.GoErr(func(ctx context.Context) error {
		var err error
		team, err = w.app.IOSTeam(ctx)
		return err
	}, func(err error) {
		s.SetState(func() {
			s.teamKnown, s.team, s.teamFailure, s.teamErr = true, team, "", err
			e, _ := errors.FromError(err)
			s.iosHere = e == nil || e.Tag != ios.TagNotOnThisSystem
			if err != nil && s.iosHere {
				w.opts.Logger.Warn("the iOS team is not known", "err", err)
				s.teamFailure = app.Message(err)
			}
		})
	})
}

// syncTeam fills the field of ios.team with the setting, unless the user changed what it was
// last filled with.
func (s *softState) syncTeam() {
	value := s.settings.String(settings.IOSTeam)
	if s.teamController.Text() == s.teamSynced && value != s.teamSynced {
		s.teamController.SetText(value)
	}
	if s.teamController.Text() == value {
		s.teamSynced = value
	}
}

// buildIOS builds the iOS group of Settings: the field of ios.team with Save, and the team a
// build for a device is signed with now, or why there is none.
func (s *softState) buildIOS(bc m.BuildContext) []m.Widget {
	t := m.ThemeOf(bc)
	muted := t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	_, explanation := app.SettingText(settings.IOSTeam)
	text := strings.ToUpper(strings.TrimSpace(s.teamController.Text()))
	var save func()
	if text != s.settings.String(settings.IOSTeam) {
		save = func() { s.set(bc, settings.IOSTeam, text) } // the settings read again ask for the team again
	}
	status := "…"
	switch {
	case s.teamFailure != "":
		status = s.teamFailure
	case s.teamKnown && s.team.Team != "":
		status = "Builds for a device are signed with the team " + app.IOSTeamWords(s.team) + "."
	}
	if found := s.team.Found; s.teamKnown && len(found) > 1 {
		status += " The keychain has certificates of the teams " + safe(strings.Join(found, ", ")) + "."
	}
	decoration := m.NewInputDecoration(m.InputDecorationOpts{
		LabelText:  m.Some("Apple development team"),
		HintText:   m.Some("Empty: the team of the keychain's certificate"),
		HelperText: m.Some("Ten characters of A-Z and 0-9, as Xcode shows it in Signing & Capabilities."),
	})
	return []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 4, 24, 8), m.NewColumn([]m.Widget{
			m.NewText(explanation, m.TextOpts{Style: muted}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(12.0)}),
			m.NewRow([]m.Widget{
				m.NewExpanded(m.NewTextField(m.TextFieldOpts{
					Controller: s.teamController,
					Decoration: &decoration,
					MaxLength:  m.Some(10),
					OnSubmitted: func(string) {
						if save != nil {
							save()
						}
					},
				})),
				m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
				m.NewFilledButton(save, m.NewText("Save")),
			}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
			m.NewText(status, m.TextOpts{Style: muted}),
		}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})),
	}
}
