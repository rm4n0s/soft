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
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// Application is what the desktop UI uses of the application; tests give a fake
// (internal/app/apptest).
type Application interface {
	Programs(ctx context.Context) ([]app.Program, error)
	ProgramIcon(ctx context.Context, p app.Program) (app.Icon, bool, error)
	Install(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error)
	Check(ctx context.Context, names []string, progress app.Progress) ([]app.CheckResult, error)
	Update(ctx context.Context, names []string, progress app.Progress) ([]app.UpdateResult, error)
	Remove(ctx context.Context, names []string, progress app.Progress) ([]string, error)
	Settings(ctx context.Context) (settings.Snapshot, error)
	Set(ctx context.Context, key string, value any) error
	Dirs() storage.Dirs
	ProgramsDir(ctx context.Context) (string, error)
}

// Options are what the desktop UI is made with.
type Options struct {
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Logger gets what the UI logs; nil logs nothing.
	Logger *slog.Logger
	// Version is the version the Settings page shows; "" is app.Version().
	Version string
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
	if opts.Version == "" {
		opts.Version = app.Version()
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
	// reading says that the list is being read.
	reading bool
	// selected is the name of the program whose details are shown, "" for none.
	selected string

	// op is the running operation, nil when none runs; outputOpen says whether its output panel
	// is open.
	op         *operation
	outputOpen bool
	// lastOutput is the output of the last operation; lastErr its error, for the tests of its
	// route.
	lastOutput []string
	lastErr    error

	// settings are the settings as last read; settingsFailure is why they could not be read.
	settings        settings.Snapshot
	settingsLoaded  bool
	settingsFailure string
	// trayAvailable says that the desktop shows tray icons, as far as the app knows.
	trayAvailable bool
	// programsDir is the programs folder, or why it is not known; "" until it was asked for.
	programsDir string

	// binding is the binding of the app, to post work to the UI thread; lifecycle tells when
	// the window gets the focus again.
	binding   *m.WidgetsBinding
	lifecycle *m.AppLifecycleListener
}

// InitState reads the list and the settings; the settings are read again whenever the window
// gets the focus, since another program may have changed them.
func (s *softState) InitState() {
	s.trayAvailable = true
	s.binding = m.WidgetsBindingOf(s.Context())
	s.lifecycle = m.NewAppLifecycleListener(s.binding, m.AppLifecycleListenerOpts{OnResume: s.loadSettings})
	s.load()
	s.loadSettings()
}

// Dispose stops listening to the window.
func (s *softState) Dispose() {
	s.lifecycle.Dispose()
}

// load reads the list and the icons on a goroutine and shows them.
func (s *softState) load() {
	w := s.Widget()
	var programs []listed
	s.reading = true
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
			s.reading = false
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
		ThemeMode:                  s.themeMode(),
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       m.NewBuilder(s.buildHome),
	})
}

// buildHome builds the window: the navigation rail and the page.
func (s *softState) buildHome(bc m.BuildContext) m.Widget {
	var body m.Widget
	switch s.page {
	case pageSettings:
		body = s.buildSettings(bc)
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
				LabelType: m.NavigationRailLabelTypeAll,
				OnDestinationSelected: func(i int) {
					s.SetState(func() { s.page = page(i) })
					if page(i) == pageSettings {
						s.loadSettings()
						s.loadProgramsDir()
					}
				},
			}),
			m.NewVerticalDivider(m.VerticalDividerOpts{Width: m.Some(1.0)}),
			m.NewExpanded(body),
		}),
	})
}
