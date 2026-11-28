package gui

import (
	"context"
	"log/slog"
	"time"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/soft/internal/gui/icon"
)

// AppID is the Wayland app_id and the X11 WM_CLASS of the window; it is the id of gsoft's menu
// entry, so that the desktop shows the entry's logo for the window.
const AppID = "gsoft"

// The window's size at first and its smallest size (docs/SPEC.md §16).
var (
	windowSize    = ui.Size{Width: 900, Height: 600}
	windowMinSize = ui.Size{Width: 640, Height: 420}
)

// windowIcon is the window's icon: the name of gsoft's icon in the theme, which its menu entry
// installed, and the logo's pictures for a desktop that takes them from the window.
func windowIcon() ui.WindowIcon {
	wi := ui.WindowIcon{Name: AppID}
	for _, size := range []int{32, 64, 128} {
		wi.Images = append(wi.Images, ui.WindowIconImage{Size: size, RGBA: icon.Draw(size).Pix})
	}
	return wi
}

// RunOptions are the options of Run.
type RunOptions struct {
	// Logger gets the log of the UI and of Glutter.
	Logger *slog.Logger
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Background starts the window hidden when gsoft keeps an icon in the tray (--background).
	Background bool
	// Shows receives a value when another gsoft asks this one to show its window.
	Shows <-chan struct{}
}

// tickEvery is how often the app looks whether a check that updates.check asks for is due.
const tickEvery = time.Minute

// Run runs the desktop app over an application until its window is closed or ctx ends (which is
// no error: a signal asked the program to end). The failures of the environment (no display, no
// renderer) are Glutter's errors, returned as they are.
func Run(ctx context.Context, application Application, opts RunOptions) error {
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	ticker := time.NewTicker(tickEvery)
	defer ticker.Stop()
	watch := &trayWatch{}
	soft := NewSoft(application, Options{
		Now: opts.Now, Logger: logger, Background: opts.Background, Shows: opts.Shows, Ticks: ticker.C, watch: watch, askTray: true,
	})
	// RunWidget with the root that RunApp would make, under a WindowManager, so that the app can
	// open the windows of its reports (docs/SPEC.md §16.1, D44).
	return m.RunWidgetContext(ctx, &windowsRoot{child: soft}, m.RunAppOpts{
		AppID:         AppID,
		Window:        m.WindowConfig{Title: "Soft", Size: windowSize, MinSize: windowMinSize, Icon: windowIcon()},
		Logger:        logger,
		ErrorReporter: watch.report(logger),
		// Soft has no use for gamepads: their service would read the input devices.
		Gamepads: "off",
	})
}

// windowsRoot is the root of the desktop app: the WindowManager that holds the report windows,
// around the first window's view, its window scope and its title bar, as RunApp would make them.
type windowsRoot struct {
	m.StatelessWidget
	child m.Widget
}

// Build builds the root.
func (r *windowsRoot) Build(bc m.BuildContext) m.Widget {
	b := m.WidgetsBindingOf(bc)
	return m.NewWindowManager(b.WrapWithDefaultView(b.WrapWithWindowScope(m.NewWindowDecoration(r.child))))
}
