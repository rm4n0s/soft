// Package gui is Soft's desktop UI (docs/SPEC.md §16), on Glutter's Material widgets. Its widgets
// are touched only on Glutter's UI thread; work that reads files or runs the Go command runs on a
// goroutine that State.GoErr starts, and its result comes back through SetState.
package gui

import (
	"context"
	"log/slog"
	"time"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
)

// Application is what the desktop UI uses of the application; tests give a fake
// (internal/app/apptest).
type Application interface {
	Programs(ctx context.Context) ([]app.Program, error)
	ProgramIcon(ctx context.Context, p app.Program) (app.Icon, bool, error)
}

// Options are what the desktop UI is made with.
type Options struct {
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Logger gets what the UI logs; nil logs nothing.
	Logger *slog.Logger
}

// Soft is the root widget of the desktop app: the theme, the window's pages, and the state of the
// application they show.
type Soft struct {
	m.StatefulWidget
	app  Application
	opts Options
}

// NewSoft returns the root widget of the desktop app over an application.
func NewSoft(application Application, opts Options) *Soft {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return &Soft{StatefulWidget: m.NewStatefulWidgetBase(), app: application, opts: opts}
}

// CreateState makes the state of the app.
func (w *Soft) CreateState() m.State { return &softState{} }

// page is a page of the window.
type page int

const (
	// pagePrograms is the list of installed programs.
	pagePrograms page = iota
	// pageSettings is the settings.
	pageSettings
)

// listed is a program of the list, with its icon when it has one.
type listed struct {
	app.Program
	icon *app.Icon
}

// softState is the state of the desktop app.
type softState struct {
	m.StateOf[*Soft]
	page page
	// loaded says that the list was read at least once; failure is the sentence of the last
	// failure to read it.
	loaded   bool
	programs []listed
	failure  string
}

// InitState reads the list.
func (s *softState) InitState() {
	s.load()
}

// load reads the list and the icons on a goroutine and shows them.
func (s *softState) load() {
	w := s.Widget()
	var programs []listed
	s.GoErr(func(ctx context.Context) error {
		list, err := w.app.Programs(ctx)
		if err != nil {
			return err
		}
		for _, p := range list {
			l := listed{Program: p}
			icon, ok, err := w.app.ProgramIcon(ctx, p)
			if err != nil {
				w.opts.Logger.Warn("the icon of a program cannot be read", "program", p.Name, "err", err)
			}
			if ok {
				l.icon = &icon
			}
			programs = append(programs, l)
		}
		return nil
	}, func(err error) {
		s.SetState(func() {
			if err != nil {
				w.opts.Logger.Error("the list cannot be read", "err", err)
				s.failure = app.Message(err)
				return
			}
			s.loaded, s.programs, s.failure = true, programs, ""
		})
	})
}

// Build builds the app: the theme and the window's pages.
func (s *softState) Build(bc m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "Soft",
		Theme:                      theme(m.BrightnessLight),
		DarkTheme:                  theme(m.BrightnessDark),
		ThemeMode:                  m.ThemeModeSystem,
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       m.NewBuilder(s.buildHome),
	})
}

// buildHome builds the window: the navigation rail and the page.
func (s *softState) buildHome(bc m.BuildContext) m.Widget {
	var body m.Widget
	switch s.page {
	case pageSettings:
		body = m.NewCenter(m.NewText("Settings"))
	default:
		body = s.buildPrograms(bc)
	}
	return m.NewScaffold(m.ScaffoldOpts{
		Body: m.NewRow([]m.Widget{
			m.NewNavigationRail([]m.NavigationRailDestination{
				m.NewNavigationRailDestination(m.NewIcon(m.Icons.AppsOutlined()), m.NewText("Programs"),
					m.NavigationRailDestinationOpts{SelectedIcon: m.NewIcon(m.Icons.Apps())}),
				m.NewNavigationRailDestination(m.NewIcon(m.Icons.SettingsOutlined()), m.NewText("Settings"),
					m.NavigationRailDestinationOpts{SelectedIcon: m.NewIcon(m.Icons.Settings())}),
			}, m.Some(int(s.page)), m.NavigationRailOpts{
				LabelType:             m.NavigationRailLabelTypeAll,
				OnDestinationSelected: func(i int) { s.SetState(func() { s.page = page(i) }) },
			}),
			m.NewVerticalDivider(m.VerticalDividerOpts{Width: m.Some(1.0)}),
			m.NewExpanded(body),
		}),
	})
}
