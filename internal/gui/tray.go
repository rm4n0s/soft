package gui

import (
	"context"
	"sync"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/desktop"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/gui/icon"
)

// trayIconSize is the side of the picture the tray icons are made from.
const trayIconSize = 64

// trayIcons makes the tray's icon and the one that says updates are available.
func trayIcons() (plain, marked ui.WindowIcon, err error) {
	plain, err = desktop.TrayIconFromRGBA(trayIconSize, icon.Draw(trayIconSize).Pix)
	if err != nil {
		return ui.WindowIcon{}, ui.WindowIcon{}, err
	}
	marked, err = desktop.TrayIconFromRGBA(trayIconSize, icon.DrawMarked(trayIconSize).Pix)
	if err != nil {
		return ui.WindowIcon{}, ui.WindowIcon{}, err
	}
	return plain, marked, nil
}

// trayWatch tells the app's state that the desktop shows no tray icons. Glutter reports that
// through the app's error reporter, which Run gives.
type trayWatch struct {
	mu          sync.Mutex
	unavailable func()
}

// listen sets what is called when the tray is unavailable.
func (w *trayWatch) listen(f func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.unavailable = f
}

// report is the error reporter of the app: the tray's unavailability goes to the state, every
// other error to the log.
func (w *trayWatch) report(logger interface{ Error(string, ...any) }) func(err error) {
	return func(err error) {
		if appErr, ok := errors.FromError(err); ok && appErr.Tag == desktop.TagTrayUnavailable {
			w.mu.Lock()
			f := w.unavailable
			w.mu.Unlock()
			if f != nil {
				f()
			}
			return
		}
		logger.Error("the framework reported an error", "err", err)
	}
}

// askTray asks the desktop whether it shows tray icons, so that the tray's switch says so before
// it is turned on (docs/SPEC.md §16.2). A question that fails is logged and changes nothing: the
// tray then says it when it is placed.
func (s *softState) askTray() {
	bc, logger := s.Context(), s.Widget().opts.Logger
	var available bool
	s.GoErr(func(ctx context.Context) error {
		var err error
		available, err = desktop.TrayAvailable(ctx, bc)
		return err
	}, func(err error) {
		s.trayAsked = true
		if err != nil {
			logger.Warn("soft cannot ask whether the desktop shows tray icons", "err", err)
			return
		}
		if !available {
			s.trayUnavailable()
		}
	})
}

// trayShown says whether gsoft keeps an icon in the tray now: tray.enabled is on and the desktop
// shows tray icons.
func (s *softState) trayShown() bool {
	return s.settingsLoaded && s.settings.Bool(settings.TrayEnabled) && s.trayAvailable
}

// trayUnavailable takes the news that the desktop shows no tray icons: a hidden window comes back.
func (s *softState) trayUnavailable() {
	s.Widget().opts.Logger.Info("the desktop shows no tray icons")
	s.SetState(func() { s.trayAvailable = false })
	if s.hidden {
		s.showWindow()
	}
}

// buildTray builds the tray icon and its menu; an empty box when gsoft keeps none.
func (s *softState) buildTray(bc m.BuildContext) m.Widget {
	if !s.trayShown() || !s.trayIconsMade {
		return m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(0.0), Height: m.Some(0.0)})
	}
	outdated := 0
	for _, p := range s.programs {
		if app.ProgramState(p.Program) == app.Outdated {
			outdated++
		}
	}
	status := desktop.TrayStatusActive
	body := counts(s.programs)
	if outdated > 0 {
		status = desktop.TrayStatusNeedsAttention
	}
	menu := []desktop.TrayMenuEntry{
		desktop.NewTrayMenuItem("Show", s.showWindow),
		desktop.NewTrayMenuItem("Check for updates", func() { s.check(bc) }, desktop.TrayMenuItemOpts{Disabled: s.op != nil || len(s.programs) == 0}),
	}
	if outdated > 0 || s.missing() > 0 {
		menu = append(menu, desktop.NewTrayMenuItem("Update all", func() { s.update(bc, nil) }, desktop.TrayMenuItemOpts{Disabled: s.op != nil}))
	}
	menu = append(menu, desktop.NewTrayMenuSeparator(), desktop.NewTrayMenuItem("Quit", func() { s.quit(bc) }))
	return desktop.NewSystemTray(s.trayIcon, nil, desktop.SystemTrayOpts{
		ID: AppID, Title: "Soft", Tooltip: "Soft", TooltipBody: body,
		Status: status, AttentionIcon: s.trayMarked,
		OnActivate: s.showWindow,
		Menu:       menu,
	})
}

// missing counts the programs whose file is gone.
func (s *softState) missing() int {
	n := 0
	for _, p := range s.programs {
		if p.Missing {
			n++
		}
	}
	return n
}

// window is the controller of the app's window; nil before it exists.
func (s *softState) window() *m.RegularWindowController {
	c, _ := s.binding.WindowingOwner().ImplicitWindowController()
	return c
}

// hideWindow takes the window off the screen and the task bar; gsoft goes on in the tray.
func (s *softState) hideWindow() {
	if c := s.window(); c != nil {
		c.SetHidden(true)
		s.hidden = true
	}
}

// showWindow brings the window back and asks for the focus.
func (s *softState) showWindow() {
	if c := s.window(); c != nil {
		c.SetHidden(false)
		c.Activate()
		s.hidden = false
	}
}

// onExitRequested is the close button of the window: with an icon in the tray the window hides;
// otherwise gsoft quits, after asking while an operation runs.
func (s *softState) onExitRequested() ui.AppExitResponse {
	if s.quitting {
		return ui.AppExitResponseExit
	}
	if s.trayShown() {
		s.hideWindow()
		return ui.AppExitResponseCancel
	}
	if s.op != nil {
		s.askQuit(s.home)
		return ui.AppExitResponseCancel
	}
	s.quitting = true
	return ui.AppExitResponseExit
}

// quit ends gsoft, after asking while an operation runs.
func (s *softState) quit(bc m.BuildContext) {
	if s.op != nil {
		s.askQuit(bc)
		return
	}
	s.exit()
}

// exit ends gsoft without asking.
func (s *softState) exit() {
	s.quitting = true
	s.binding.ExitApplication(ui.AppExitTypeRequired)
}

// askQuit asks whether to cancel the running operation and quit; gsoft quits when it has ended.
func (s *softState) askQuit(bc m.BuildContext) {
	if s.askingQuit {
		return
	}
	s.askingQuit = true
	s.showWindow()
	op := s.op
	result := m.ShowDialog[any](bc, func(bc m.BuildContext) m.Widget {
		return m.NewAlertDialog(m.AlertDialogOpts{
			Title:   m.NewText(op.noun + " is running. Quit and cancel it?"),
			Content: m.NewText(op.title + "…"),
			Actions: []m.Widget{
				m.NewTextButton(func() { m.NavigatorPop(bc, false) }, m.NewText("Keep it running")),
				m.NewFilledButton(func() { m.NavigatorPop(bc, true) }, m.NewText("Quit")),
			},
		})
	})
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			yes, _ := v.(bool)
			s.post(func() {
				s.askingQuit = false
				if !yes {
					return
				}
				if s.op == nil {
					s.exit() // it ended while the question was open
					return
				}
				s.quitAfterOp = true
				s.op.cancel()
				s.SetState(func() {})
			})
		case <-ctx.Done():
		}
	})
}

// notify shows the notification of a check that gsoft started by itself and that found
// updates; a click on it shows the window.
func (s *softState) notify(bc m.BuildContext, n int) {
	logger := s.Widget().opts.Logger
	s.Go(func(ctx context.Context) {
		_, err := desktop.ShowNotification(ctx, bc, "Soft", desktop.NotificationOpts{
			Body:    app.UpdatesAvailableWords(n),
			Actions: []desktop.NotificationAction{{ID: "default", Label: "Show"}},
			OnAction: func(string) {
				s.showWindow()
			},
		})
		if err != nil {
			logger.Warn("the notification cannot be shown", "err", err)
		}
	})
}
