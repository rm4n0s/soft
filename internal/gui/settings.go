package gui

import (
	"context"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// loadSettings reads the settings on a goroutine and shows them.
func (s *softState) loadSettings() {
	w := s.Widget()
	var snap settings.Snapshot
	s.GoErr(func(ctx context.Context) error {
		var err error
		snap, err = w.app.Settings(ctx)
		return err
	}, func(err error) {
		s.SetState(func() {
			if err != nil {
				w.opts.Logger.Error("the settings cannot be read", "err", err)
				s.settingsFailure = app.Message(err)
				return
			}
			s.settings, s.settingsLoaded, s.settingsFailure = snap, true, ""
		})
	})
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
		s.loadSettings()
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
		)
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
		m.NewListTile(m.ListTileOpts{Title: m.NewText("Soft " + s.Widget().opts.Version), ContentPadding: m.NewEdgeInsetsSymmetric(0, 24)}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(24.0)}),
	)
	return m.NewAlign(m.NewConstrainedBox(m.NewBoxConstraints(m.BoxConstraintsOpts{MaxWidth: m.Some(760.0)}), m.NewSelectionArea(m.NewListView(children))),
		m.AlignOpts{Alignment: m.AlignmentTopLeft})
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
