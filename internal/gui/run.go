package gui

import (
	"context"
	"log/slog"
	"time"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
)

// AppID is the Wayland app_id and the X11 WM_CLASS of the window; it is the id of gsoft's menu
// entry, so that the desktop shows the entry's logo for the window.
const AppID = "gsoft"

// The window's size at first and its smallest size (docs/SPEC.md §16).
var (
	windowSize    = ui.Size{Width: 900, Height: 600}
	windowMinSize = ui.Size{Width: 640, Height: 420}
)

// RunOptions are the options of Run.
type RunOptions struct {
	// Logger gets the log of the UI and of Glutter.
	Logger *slog.Logger
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// Run runs the desktop app over an application until its window is closed or ctx ends (which is
// no error: a signal asked the program to end). The failures of the environment (no display, no
// renderer) are Glutter's errors, returned as they are.
func Run(ctx context.Context, application Application, opts RunOptions) error {
	return m.RunAppContext(ctx, NewSoft(application, Options{Now: opts.Now, Logger: opts.Logger}), m.RunAppOpts{
		AppID:  AppID,
		Window: m.WindowConfig{Title: "Soft", Size: windowSize, MinSize: windowMinSize},
		Logger: opts.Logger,
		// Soft has no use for gamepads: their service would read the input devices.
		Gamepads: "off",
	})
}
