// Package gui is Soft's desktop UI (docs/SPEC.md §16), on Glutter's Material widgets. Its widgets
// are touched only on Glutter's UI thread; work that reads files or runs the Go command runs on a
// goroutine that State.GoErr starts, and its result comes back through SetState.
package gui

import (
	"context"
	"log/slog"
	"time"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/ios"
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
	UpdateSoft(ctx context.Context, progress app.Progress) ([]app.UpdateResult, error)
	Remove(ctx context.Context, names []string, progress app.Progress) ([]string, error)
	Settings(ctx context.Context) (settings.Snapshot, error)
	Set(ctx context.Context, key string, value any) error
	SetLastCheck(ctx context.Context, t time.Time) error
	Dirs() storage.Dirs
	ProgramsDir(ctx context.Context) (string, error)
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
	IOSTeam(ctx context.Context) (app.IOSTeamInfo, error)
	SigningKeyStatus(ctx context.Context) (bool, error)
	ExportSigningKey(ctx context.Context, path string) error
	ImportSigningKey(ctx context.Context, path string, replace bool) error
}

// Options are what the desktop UI is made with.
type Options struct {
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Logger gets what the UI logs; nil logs nothing.
	Logger *slog.Logger
	// Version is the version the Settings page shows; "" is app.Version().
	Version string
	// Background starts the window hidden when gsoft keeps an icon in the tray (--background).
	Background bool
	// Shows receives a value when another gsoft asks this one to show its window.
	Shows <-chan struct{}
	// Ticks receives a value every minute or so: the app then looks whether a check that
	// updates.check asks for is due. Nil sends none.
	Ticks <-chan time.Time

	// watch hears from the error reporter that the desktop shows no tray icons (Run sets it).
	watch *trayWatch
	// askTray asks the desktop at the start whether it shows tray icons (Run sets it; a test
	// sets it only over a fake desktop, so that no test asks the session bus).
	askTray bool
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
	// pageDiscover is GitHub's search.
	pageDiscover
	// pagePhones is the phones and the apps Soft installed on them.
	pagePhones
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
	// reportWindows are the open report windows, reportShown the report each shows, by
	// reportKey.
	reportWindows map[string]*reportWindow
	reportShown   map[string]app.Report
	// detailsWidth is the width the sash gave the details while the app runs; 0 is the first.
	detailsWidth float64
	// closingReports says that Dispose closes the report windows, so that their delegates leave
	// the registry, which goes with the app, alone.
	closingReports bool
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
	// outputScroll keeps the output panel at its last line.
	outputScroll *m.ScrollControllerBase
	// lastOutput is the output of the last operation; lastErr its error, for the tests of its
	// route.
	lastOutput []string
	lastErr    error

	// settings are the settings as last read; settingsFailure is why they could not be read.
	settings        settings.Snapshot
	settingsLoaded  bool
	settingsFailure string
	// settingsReads counts the reads of the settings that run.
	settingsReads int
	// trayAvailable says that the desktop shows tray icons, as far as the app knows; trayAsked
	// that the desktop answered whether it does (or the question failed).
	trayAvailable, trayAsked bool
	// programsDir is the programs folder, or why it is not known; "" until it was asked for.
	programsDir string

	// binding is the binding of the app, to post work to the UI thread; lifecycle tells when
	// the window gets the focus again and when it is closed.
	binding   *m.WidgetsBinding
	lifecycle *m.AppLifecycleListener
	// home is a context below the app's navigator, for the dialogs that the tray and the close
	// button open.
	home m.BuildContext

	// started says that the settings were read once since the start.
	started bool
	// hidden says that the window is hidden in the tray.
	hidden bool
	// quitting says that gsoft is ending; askingQuit that the question to quit is open;
	// quitAfterOp that gsoft ends when the running operation has ended.
	quitting, askingQuit, quitAfterOp bool
	// trayIcon and trayMarked are the tray's icons, made once.
	trayIcon, trayMarked ui.WindowIcon
	trayIconsMade        bool

	// reports are the reports kept of the programs whose details were shown, by name;
	// reportsFailure the sentence of why a program's reports could not be read.
	reports        map[string][]app.Report
	reportsFailure map[string]string
	// keyController is the key field's text; it is cleared as soon as the key is saved.
	// keyKnown says that the keyring was asked whether a key is stored, keyStored is its
	// answer, keyFailure the sentence of why it could not answer.
	keyController       *m.TextEditingController
	keyKnown, keyStored bool
	keyFailure          string
	// terminalController is the text of the Terminal field; terminalSynced is the value of
	// terminal.command it was last filled with, so that a new read fills it again only while
	// the user has not changed it.
	terminalController *m.TextEditingController
	terminalSynced     string
	// tokenController is the GitHub token's field, cleared as soon as the token is saved;
	// tokenKnown, tokenStored and tokenFailure are the token's like the key's.
	tokenController         *m.TextEditingController
	tokenKnown, tokenStored bool
	tokenFailure            string
	// disc is the Discover page.
	disc discoverState
	// ph is the Phones page.
	ph phonesState
	// signingKnown says that the keyring was asked whether the Android signing key is stored;
	// signingStored is its answer, signingFailure why it could not answer.
	signingKnown, signingStored bool
	signingFailure              string
	// teamController is the text of the field of ios.team, teamSynced the value it was last
	// filled with, as the Terminal field's. team is the team Xcode's certificates and the
	// setting give; teamKnown says that it was asked, teamFailure why it is not known, and
	// iosHere that iOS is supported on this system (the iOS group is shown only then); teamErr
	// is the error of the last question, for the tests of its route.
	teamController     *m.TextEditingController
	teamSynced         string
	team               app.IOSTeamInfo
	teamKnown, iosHere bool
	teamFailure        string
	teamErr            error
}

// InitState reads the list and the settings; the settings are read again whenever the window
// gets the focus, since another program may have changed them.
func (s *softState) InitState() {
	w := s.Widget()
	s.trayAvailable = true
	s.reports, s.reportsFailure = map[string][]app.Report{}, map[string]string{}
	s.keyController = m.NewTextEditingController()
	s.keyController.AddListener(func() { s.SetState(func() {}) }) // Save follows the text
	s.terminalController = m.NewTextEditingController()
	s.terminalController.AddListener(func() { s.SetState(func() {}) })
	s.tokenController = m.NewTextEditingController()
	s.tokenController.AddListener(func() { s.SetState(func() {}) })
	s.teamController = m.NewTextEditingController()
	s.teamController.AddListener(func() { s.SetState(func() {}) })
	s.disc.field = m.NewTextEditingController()
	s.outputScroll = m.NewScrollController()
	s.binding = m.WidgetsBindingOf(s.Context())
	s.lifecycle = m.NewAppLifecycleListener(s.binding, m.AppLifecycleListenerOpts{
		OnResume:        func() { s.loadSettings(nil) },
		OnExitRequested: s.onExitRequested,
	})
	var err error
	if s.trayIcon, s.trayMarked, err = trayIcons(); err != nil {
		w.opts.Logger.Error("the tray icon cannot be made", "err", err)
	} else {
		s.trayIconsMade = true
	}
	if w.opts.watch != nil {
		w.opts.watch.listen(func() { s.post(s.trayUnavailable) })
	}
	if w.opts.askTray {
		s.askTray()
	}
	s.listen(w.opts.Shows, s.showWindow)
	s.listen(w.opts.Ticks, s.tick)
	s.load()
	s.loadSettings(s.settingsAtStart)
}

// listen calls f on the UI thread for each value of ch, until the state is disposed.
func (s *softState) listen(ch any, f func()) {
	switch ch := ch.(type) {
	case <-chan struct{}:
		listenTo(s, ch, f)
	case <-chan time.Time:
		listenTo(s, ch, f)
	}
}

// listenTo is listen for a channel of one type.
func listenTo[T any](s *softState, ch <-chan T, f func()) {
	if ch == nil {
		return
	}
	s.Go(func(ctx context.Context) {
		for {
			select {
			case <-ch:
				s.post(f)
			case <-ctx.Done():
				return
			}
		}
	})
}

// Dispose stops listening to the window.
func (s *softState) Dispose() {
	s.closeReports()
	s.lifecycle.Dispose()
	s.keyController.Dispose()
	s.outputScroll.Dispose()
	s.terminalController.Dispose()
	s.teamController.Dispose()
	s.tokenController.Dispose()
	s.disc.field.Dispose()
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

// buildHome builds the window: the navigation rail and the page, and the tray icon.
func (s *softState) buildHome(bc m.BuildContext) m.Widget {
	s.home = bc
	var body m.Widget
	switch s.page {
	case pageSettings:
		body = s.buildSettings(bc)
	case pageDiscover:
		body = s.buildDiscover(bc)
	case pagePhones:
		body = s.buildPhones(bc)
	default:
		body = s.buildPrograms(bc)
	}
	return m.NewScaffold(m.ScaffoldOpts{
		Body: m.NewRow([]m.Widget{
			m.NewNavigationRail([]m.NavigationRailDestination{
				m.NewNavigationRailDestination(m.NewIcon(m.Icons.AppsOutlined()), m.NewText("Programs"),
					m.NavigationRailDestinationOpts{SelectedIcon: m.NewIcon(m.Icons.Apps())}),
				m.NewNavigationRailDestination(m.NewIcon(m.Icons.ExploreOutlined()), m.NewText("Discover"),
					m.NavigationRailDestinationOpts{SelectedIcon: m.NewIcon(m.Icons.Explore())}),
				m.NewNavigationRailDestination(m.NewIcon(m.Icons.PhoneAndroidOutlined()), m.NewText("Phones"),
					m.NavigationRailDestinationOpts{SelectedIcon: m.NewIcon(m.Icons.PhoneAndroid())}),
				m.NewNavigationRailDestination(m.NewIcon(m.Icons.SettingsOutlined()), m.NewText("Settings"),
					m.NavigationRailDestinationOpts{SelectedIcon: m.NewIcon(m.Icons.Settings())}),
			}, m.Some(int(s.page)), m.NavigationRailOpts{
				LabelType: m.NavigationRailLabelTypeAll,
				OnDestinationSelected: func(i int) {
					s.SetState(func() { s.page = page(i) })
					switch page(i) {
					case pageSettings:
						s.loadSettings(nil)
						s.loadProgramsDir()
						s.loadKeyStatus()
						s.loadTokenStatus()
						s.loadSigningStatus()
						s.loadIOSTeam()
					case pageDiscover:
						s.openDiscover()
					case pagePhones:
						s.loadPhones()
					}
				},
			}),
			m.NewVerticalDivider(m.VerticalDividerOpts{Width: m.Some(1.0)}),
			// Every text of the page can be selected with the mouse and copied from the menu of
			// a right click (docs/SPEC.md D45).
			m.NewExpanded(m.NewSelectionArea(body)),
			s.buildTray(bc),
		}),
	})
}
