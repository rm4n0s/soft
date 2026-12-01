package gui

import (
	"context"
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// notesWithIcon is the fixed question of picking, with an icon for its application.
func notesWithIcon(t *testing.T) app.PickQuestion {
	q := apptest.Notes()
	q.Choices[0].Icon = app.Icon{Data: testPNG(t, 96, color.RGBA{R: 0x43, G: 0xA0, B: 0x47, A: 0xFF})}
	return q
}

// pickFrom types a module into the install dialog and waits for the picker.
func pickFrom(t *testing.T, tester *gluttertest.Tester, module string) {
	t.Helper()
	tap(tester, gluttertest.ByText("Install…"))
	tester.EnterText(gluttertest.ByType[*m.TextField](), module)
	tester.PumpAndSettle()
	tester.Tap(gluttertest.Last(gluttertest.ByText("Install")))
	testutil.WaitFor(t, tester, "the picker", func() bool { return tester.Exists(gluttertest.ByType[*pickDialog]()) })
	tester.Pump(time.Second) // the dialog's entrance; the operation's progress bar never settles
}

func TestThePickerGolden(t *testing.T) {
	for _, dark := range []bool{false, true} {
		suffix := ""
		if dark {
			suffix = "-dark"
		}
		t.Run("pick"+suffix, func(t *testing.T) {
			fake := fakeWithIcons(t)
			fake.SetModule(notesWithIcon(t))
			tester := testutil.New(t, 900, 600)
			if dark {
				testutil.Dark(tester)
			}
			s := pump(t, tester, fake)
			pickFrom(t, tester, "example.com/notes")
			if enabled(tester, "Install") {
				t.Error("Install can be pressed with nothing ticked")
			}
			tester.Tap(gluttertest.Last(gluttertest.ByText("Notes"))) // the dialog's, not the list's
			tester.Tap(gluttertest.ByText("gen"))
			tester.Pump(time.Second) // the checks start
			tester.Pump(time.Second) // and are drawn
			tester.MatchesGolden("pick" + suffix)
			tester.Tap(gluttertest.Last(gluttertest.ByText("Install")))
			settle(t, tester, s)
			calls(t, fake, "Install example.com/notes", "Picked example.com/notes/cmd/notes@v1.3.0 example.com/notes/tools/gen@v1.3.0")
			finds(t, tester, "gen · v1.0.0")
		})
	}
}

func TestCancellingThePickerInstallsNothing(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.SetModule(apptest.Notes())
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	pickFrom(t, tester, "example.com/notes")
	tester.Tap(gluttertest.ByText("notes-sync"))
	tester.Pump(time.Second)
	tester.Tap(gluttertest.Last(gluttertest.ByText("Cancel"))) // the dialog's, not the progress line's
	settle(t, tester, s)
	calls(t, fake, "Install example.com/notes")
	finds(t, tester, nothingPicked)
	if tester.Exists(gluttertest.ByType[*m.AlertDialog]()) {
		t.Error("nothing picked shows a failure")
	}
}

func TestAPickCancelledWithItsOperation(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.SetModule(apptest.Notes())
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	pickFrom(t, tester, "example.com/notes")
	s.op.cancel()
	testutil.WaitFor(t, tester, "the end", func() bool { return s.op == nil })
	errtest.Route(t, s.lastErr, "softState.pickOn.func1.GUIPickCancelled")
	if !errors.Is(s.lastErr, context.Canceled) {
		t.Errorf("err = %v, want the cancellation", s.lastErr)
	}
	tester.Tap(gluttertest.Last(gluttertest.ByText("Cancel"))) // the dialog that stayed
	tester.Pump(time.Second)
	settle(t, tester, s)
	calls(t, fake, "Install example.com/notes")
}

func TestAHostilePickerIsMadeSafe(t *testing.T) {
	q := apptest.Notes()
	q.Choices[0].App = "Notes\x1b[2J\u202e"
	q.Choices[0].Comment = "line\nbreak\a"
	q.Module = "example.com/\u202enotes"
	fake := apptest.NewFake(apptest.Programs())
	fake.SetModule(q)
	tester := testutil.New(t, 900, 600)
	pump(t, tester, fake)
	pickFrom(t, tester, "example.com/\u202enotes")
	noUnsafeText(t, tester)
}

func TestChoiceWords(t *testing.T) {
	notes := apptest.Notes().Choices
	terminalApp := notes[0]
	terminalApp.Terminal = true
	tests := []struct {
		c               app.Choice
		title, subtitle string
	}{
		{notes[0], "Notes", "io.example.Notes · Writes notes · requires notes-sync"},
		{notes[1], "notes-sync", "A command-line program; Open runs it in a terminal."},
		{terminalApp, "Notes", "io.example.Notes · Writes notes · runs in a terminal · requires notes-sync"},
	}
	for _, tt := range tests {
		if got := choiceTitle(tt.c); got != tt.title {
			t.Errorf("choiceTitle = %q, want %q", got, tt.title)
		}
		if got := choiceSubtitle(tt.c); got != tt.subtitle {
			t.Errorf("choiceSubtitle = %q, want %q", got, tt.subtitle)
		}
	}
	if l := choiceListed(notes[1]); l.Desktop != nil || l.icon != nil {
		t.Errorf("a command-line program has a menu entry or an icon: %+v", l)
	}
}

func TestOpenFromARowGolden(t *testing.T) {
	fake := fakeWithIcons(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tester.Tap(gluttertest.ByTooltip("Open Editor"))
	testutil.Settle(t, tester, func() bool { return slices.Contains(fake.Calls(), "Open editor") })
	finds(t, tester, "Opened editor.")
	tester.MatchesGolden("open-row")
	tester.Tap(gluttertest.ByTooltip("Open lint"))
	testutil.Settle(t, tester, func() bool { return slices.Contains(fake.Calls(), "Open lint") })
	tester.Pump(10 * time.Second) // the first snack bar goes, then the second comes
	tester.PumpAndSettle()
	finds(t, tester, "Opened lint in a terminal.")
	if s.lastErr != nil {
		t.Errorf("err = %v", s.lastErr)
	}
}

func TestOpenFromTheDetails(t *testing.T) {
	fake := fakeWithIcons(t)
	tester := testutil.New(t, 900, 1100)
	s := pump(t, tester, fake)
	openDetails(t, tester, s, "Viewer")
	tap(tester, gluttertest.ByText("Open"))
	testutil.Settle(t, tester, func() bool { return slices.Contains(fake.Calls(), "Open viewer") })
	finds(t, tester, "Opened viewer.")
}

func TestOpenWhileSomethingRuns(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.Hold()
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tester.Tap(gluttertest.ByText("Check for updates"))
	testutil.WaitFor(t, tester, "the check", func() bool { return s.op != nil })
	tester.Tap(gluttertest.ByTooltip("Open Editor"))
	testutil.WaitFor(t, tester, "the open", func() bool { return slices.Contains(fake.Calls(), "Open editor") })
	fake.Release()
	settle(t, tester, s)
}

func TestOpenFails(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.OnOpen = func(context.Context, string) (app.Opened, error) {
		return app.Opened{}, errors.New(app.TagOpenMissing, "the program's file is gone", "name", "editor")
	}
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tap(tester, gluttertest.ByTooltip("Open Editor"))
	errtest.Route(t, s.lastErr, "OpenProgramMissing")
	finds(t, tester, "Opening editor failed")
}

func TestTheTerminalSetting(t *testing.T) {
	fake := apptest.NewFake(nil)
	tester := testutil.New(t, 900, 1700)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	field := gluttertest.ByType[*m.TextField]()
	terminal := gluttertest.At(field, 0)
	if enabled(tester, "Save") {
		t.Error("Save can be pressed before anything was typed")
	}
	tester.EnterText(terminal, "wezterm start --")
	tester.PumpAndSettle()
	tap(tester, gluttertest.At(gluttertest.ByText("Save"), 0))
	testutil.Settle(t, tester, func() bool { return len(sets(fake)) == 1 && s.settings.String(settings.TerminalCommand) != "" })
	if got := sets(fake); !slices.Equal(got, []string{"Set terminal.command wezterm start --"}) {
		t.Errorf("sets = %q", got)
	}
	if s.terminalController.Text() != "wezterm start --" {
		t.Errorf("the field holds %q after Save", s.terminalController.Text())
	}
	tester.EnterText(terminal, "")
	tester.PumpAndSettle()
	tap(tester, gluttertest.At(gluttertest.ByText("Save"), 0))
	testutil.Settle(t, tester, func() bool { return len(sets(fake)) == 2 && s.settings.String(settings.TerminalCommand) == "" })
	if got := sets(fake)[1]; got != "Set terminal.command " {
		t.Errorf("an empty field set %q", got)
	}
}

func TestTheTerminalFieldFollowsTheSetting(t *testing.T) {
	fake := apptest.NewFake(nil)
	tester := testutil.New(t, 900, 1700)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	if err := fake.Set(context.Background(), settings.TerminalCommand, "kitty"); err != nil {
		t.Fatal(err)
	}
	s.loadSettings(nil)
	testutil.Settle(t, tester, func() bool { return s.terminalController.Text() == "kitty" })
	tester.EnterText(gluttertest.At(gluttertest.ByType[*m.TextField](), 0), "foot")
	tester.PumpAndSettle()
	if err := fake.Set(context.Background(), settings.TerminalCommand, "xterm"); err != nil {
		t.Fatal(err)
	}
	s.loadSettings(nil)
	testutil.Settle(t, tester, func() bool { return s.settings.String(settings.TerminalCommand) == "xterm" })
	if got := s.terminalController.Text(); got != "foot" {
		t.Errorf("a new read replaced what the user typed: %q", got)
	}
}
