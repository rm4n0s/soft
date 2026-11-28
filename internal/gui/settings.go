package gui

import (
	"context"
	"strings"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// loadSettings reads the settings on a goroutine and shows them; then, when they could be read,
// it calls then on the UI thread, which may be nil.
func (s *softState) loadSettings(then func()) {
	w := s.Widget()
	var snap settings.Snapshot
	s.settingsReads++
	s.GoErr(func(ctx context.Context) error {
		var err error
		snap, err = w.app.Settings(ctx)
		return err
	}, func(err error) {
		s.SetState(func() {
			s.settingsReads--
			if err != nil {
				w.opts.Logger.Error("the settings cannot be read", "err", err)
				s.settingsFailure = app.Message(err)
				return
			}
			teamChanged := s.settingsLoaded && snap.String(settings.IOSTeam) != s.settings.String(settings.IOSTeam)
			s.settings, s.settingsLoaded, s.settingsFailure = snap, true, ""
			s.syncTerminal()
			s.syncTeam()
			if teamChanged && s.teamKnown {
				s.loadIOSTeam() // the team found follows the setting
			}
		})
		if err == nil {
			if !s.settings.Bool(settings.TrayEnabled) && s.hidden {
				s.showWindow() // no tray any more: the window comes back
			}
			if then != nil {
				then()
			}
		}
	})
}

// settingsAtStart acts on the settings once they were read at the start: --background hides the
// window when gsoft keeps an icon in the tray, and updates.check may ask for a check.
func (s *softState) settingsAtStart() {
	if s.started {
		return
	}
	s.started = true
	w := s.Widget()
	if w.opts.Background && s.trayShown() {
		s.hideWindow()
	}
	if s.op == nil && app.CheckDue(s.settings, w.opts.Now(), true) {
		s.autoCheck()
	}
}

// tick reads the settings again (another program may have changed them) and starts a check when
// updates.check says one is due and nothing runs.
func (s *softState) tick() {
	s.loadSettings(func() {
		if s.op == nil && app.CheckDue(s.settings, s.Widget().opts.Now(), false) {
			s.autoCheck()
		}
	})
}

// autoCheck is a check that gsoft starts by itself: it records its time, says nothing on the
// screen but its progress, logs a failure, and shows a notification when it found updates.
func (s *softState) autoCheck() {
	w := s.Widget()
	now := w.opts.Now()
	found := 0
	op := s.start(s.home, "A check", "Looking for updates", func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		if err := w.app.SetLastCheck(ctx, now); err != nil {
			return nil, err
		}
		results, err := w.app.Check(ctx, nil, progress)
		for _, r := range results {
			if r.State == app.Outdated {
				found++
			}
		}
		return nil, err
	})
	if op == nil {
		return
	}
	op.silent = true
	op.after = func(err error) {
		if err == nil && found > 0 && s.settings.Bool(settings.NotifyUpdates) {
			s.notify(s.home, found)
		}
	}
}

// loadProgramsDir finds the programs folder on a goroutine, once: it may ask the Go command.
func (s *softState) loadProgramsDir() {
	if s.programsDir != "" {
		return
	}
	w := s.Widget()
	var dir string
	s.GoErr(func(ctx context.Context) error {
		var err error
		dir, err = w.app.ProgramsDir(ctx)
		return err
	}, func(err error) {
		s.SetState(func() {
			if err != nil {
				w.opts.Logger.Warn("the programs folder is not known", "err", err)
				s.programsDir = "not known: " + app.Message(err)
				return
			}
			s.programsDir = dir
		})
	})
}

// set changes a setting on a goroutine; a failure is said in a snack bar, and the settings are
// read again either way.
func (s *softState) set(bc m.BuildContext, key string, value any) {
	w := s.Widget()
	s.GoErr(func(ctx context.Context) error {
		return w.app.Set(ctx, key, value)
	}, func(err error) {
		s.lastErr = err
		if err != nil {
			w.opts.Logger.Error("a setting cannot be changed", "key", key, "err", err)
			s.snack(bc, app.Message(err))
		}
		s.loadSettings(nil)
	})
}

// themeMode is the theme ui.theme asks for.
func (s *softState) themeMode() m.ThemeMode {
	switch s.settings.String(settings.UITheme) {
	case settings.ThemeLight:
		return m.ThemeModeLight
	case settings.ThemeDark:
		return m.ThemeModeDark
	}
	return m.ThemeModeSystem
}

// buildSettings builds the Settings page: the settings in groups, the folders and the version.
func (s *softState) buildSettings(bc m.BuildContext) m.Widget {
	t := m.ThemeOf(bc)
	section := func(title string) m.Widget {
		return m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 24, 24, 4),
			m.NewText(title, m.TextOpts{Style: t.TextTheme.TitleSmall.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.Primary())})}))
	}
	children := []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 20, 24, 0), m.NewText("Settings", m.TextOpts{Style: t.TextTheme.HeadlineSmall})),
	}
	switch {
	case s.settingsFailure != "":
		children = append(children, m.NewPadding(m.NewEdgeInsetsAll(24),
			m.NewText(s.settingsFailure, m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.Error())})})))
	case !s.settingsLoaded:
		children = append(children, m.NewPadding(m.NewEdgeInsetsAll(24), m.NewCircularProgressIndicator()))
	default:
		children = append(children,
			section("Startup and tray"),
			s.settingSwitch(bc, settings.TrayEnabled),
			s.settingSwitch(bc, settings.LoginStart),
			section("Updates"),
			s.settingChoice(bc, settings.UpdatesCheck),
			s.settingSwitch(bc, settings.NotifyUpdates),
			section("Appearance"),
			s.settingChoice(bc, settings.UITheme),
			section("Terminal"),
			s.terminalSetting(bc),
			section("Language model"),
		)
		children = append(children, s.buildLanguageModel(bc)...)
		children = append(children, section("GitHub"))
		children = append(children, s.buildGitHub(bc)...)
		children = append(children, section("Android"))
		children = append(children, s.buildAndroid(bc)...)
		if s.iosHere {
			children = append(children, section("iOS"))
			children = append(children, s.buildIOS(bc)...)
		}
	}
	dirs := s.Widget().app.Dirs()
	folder := func(label, path string) m.Widget {
		return m.NewListTile(m.ListTileOpts{
			Title:          m.NewText(label),
			Subtitle:       m.NewText(safe(path)),
			ContentPadding: m.NewEdgeInsetsSymmetric(0, 24),
		})
	}
	programsDir := s.programsDir
	if programsDir == "" {
		programsDir = "…"
	}
	children = append(children,
		section("Folders"),
		folder("Programs", programsDir),
		folder("Menu entries and icons", dirs.Data),
		folder("Soft's database, log and lock", dirs.State),
		section("Version"),
		s.buildSoftVersion(bc),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(24.0)}),
	)
	return m.NewAlign(m.NewConstrainedBox(m.NewBoxConstraints(m.BoxConstraintsOpts{MaxWidth: m.Some(760.0)}), m.NewListView(children)),
		m.AlignOpts{Alignment: m.AlignmentTopLeft})
}

// syncTerminal fills the Terminal field with terminal.command, unless the user changed what it
// was last filled with.
func (s *softState) syncTerminal() {
	value := s.settings.String(settings.TerminalCommand)
	if s.terminalController.Text() == s.terminalSynced && value != s.terminalSynced {
		s.terminalController.SetText(value)
	}
	if s.terminalController.Text() == value {
		s.terminalSynced = value
	}
}

// terminalSetting is the field of terminal.command with its explanation and Save; an empty field
// saves the default, with which Soft finds a terminal itself.
func (s *softState) terminalSetting(bc m.BuildContext) m.Widget {
	t := m.ThemeOf(bc)
	_, explanation := app.SettingText(settings.TerminalCommand)
	text := strings.TrimSpace(s.terminalController.Text())
	var save func()
	if text != s.settings.String(settings.TerminalCommand) {
		save = func() { s.set(bc, settings.TerminalCommand, text) }
	}
	decoration := m.NewInputDecoration(m.InputDecorationOpts{
		LabelText:  m.Some("Terminal command"),
		HintText:   m.Some("Empty: found by Soft"),
		HelperText: m.Some("Command-line programs open in it; Soft adds the program's command."),
	})
	return m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 4, 24, 8), m.NewColumn([]m.Widget{
		m.NewText(explanation, m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(12.0)}),
		m.NewRow([]m.Widget{
			m.NewExpanded(m.NewTextField(m.TextFieldOpts{
				Controller: s.terminalController,
				Decoration: &decoration,
				MaxLength:  m.Some(settings.MaxTextRunes),
				OnSubmitted: func(string) {
					if save != nil {
						save()
					}
				},
			})),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewFilledButton(save, m.NewText("Save")),
		}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart}),
	}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart}))
}

// settingSwitch is the switch of a boolean setting, with its explanation. The tray's switch
// cannot be turned on without a tray on the desktop, and says so.
func (s *softState) settingSwitch(bc m.BuildContext, key string) m.Widget {
	label, explanation := app.SettingText(key)
	value := s.settings.Bool(key)
	onChanged := func(v bool) { s.set(bc, key, v) }
	if key == settings.TrayEnabled && !s.trayAvailable && !value {
		onChanged = nil
		explanation = "This desktop shows no tray icons, so the desktop app cannot stay in one."
	}
	return m.NewSwitchListTile(value, onChanged, m.SwitchListTileOpts{
		Title:          m.NewText(label),
		Subtitle:       m.NewText(explanation),
		ContentPadding: m.NewEdgeInsetsSymmetric(0, 24),
	})
}

// settingChoice is the choices of a setting, with its explanation.
func (s *softState) settingChoice(bc m.BuildContext, key string) m.Widget {
	t := m.ThemeOf(bc)
	label, explanation := app.SettingText(key)
	def, _ := settings.Lookup(key)
	segments := make([]m.ButtonSegment[string], 0, len(def.Choices))
	for _, c := range def.Choices {
		segments = append(segments, m.ButtonSegment[string]{Value: c, Label: m.NewText(capitalized(app.ChoiceWords(c)))})
	}
	lines := []m.Widget{
		m.NewText(label, m.TextOpts{Style: t.TextTheme.BodyLarge}),
		m.NewText(explanation, m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})}),
	}
	if last := s.settings.LastCheck(); key == settings.UpdatesCheck && !last.IsZero() {
		lines = append(lines, m.NewText("The apps last looked "+app.Ago(last, s.Widget().opts.Now())+".",
			m.TextOpts{Style: t.TextTheme.BodySmall.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})}))
	}
	lines = append(lines, m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
		m.NewSegmentedButton(segments, []string{s.settings.String(key)}, func(selected []string) {
			if len(selected) == 1 {
				s.set(bc, key, selected[0])
			}
		}, m.SegmentedButtonOpts{NoShowSelectedIcon: true}))
	return m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 8, 24, 8), m.NewColumn(lines, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart}))
}

// buildSoftVersion is the row of Soft's version: what the last check found of Soft's own
// programs, and "Update Soft" (docs/SPEC.md §12.8).
func (s *softState) buildSoftVersion(bc m.BuildContext) m.Widget {
	subtitle := "Updates Soft's own programs; they run the new version from their next start."
	if newer := s.softNewer(); newer != "" {
		subtitle = safe(newer) + " is available. " + subtitle
	}
	return m.NewListTile(m.ListTileOpts{
		Title:          m.NewText("Soft " + s.Widget().opts.Version),
		Subtitle:       m.NewText(subtitle),
		Trailing:       m.NewOutlinedButton(s.idle(func() { s.updateSoft(s.home) }), m.NewText("Update Soft")),
		ContentPadding: m.NewEdgeInsetsSymmetric(0, 24),
	})
}

// softNewer is the newer version of Soft that the last check found of its own programs; "" for
// none.
func (s *softState) softNewer() string {
	programs := make([]app.Program, 0, len(s.programs))
	for _, p := range s.programs {
		programs = append(programs, p.Program)
	}
	return app.SoftNewer(programs)
}
