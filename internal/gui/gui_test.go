package gui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gestures"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// testPNG returns a PNG of a filled disc on a transparent square of side.
func testPNG(t *testing.T, side int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	r := float64(side) / 2
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			dx, dy := float64(x)+0.5-r, float64(y)+0.5-r
			if dx*dx+dy*dy <= r*r {
				img.Set(x, y, c)
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// testSVG is an SVG logo: a rounded square with a triangle.
const testSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48">` +
	`<rect x="4" y="4" width="40" height="40" rx="10" fill="#3949AB"/>` +
	`<path d="M18 14 L34 24 L18 34 Z" fill="#FFFFFF"/></svg>`

// fakeWithIcons is the fake application with the fixed programs, the editor with an SVG icon and
// the viewer with a PNG.
func fakeWithIcons(t *testing.T) *apptest.Fake {
	fake := apptest.NewFake(apptest.Programs())
	fake.SetIcon("editor", app.Icon{Data: []byte(testSVG), SVG: true})
	fake.SetIcon("viewer", app.Icon{Data: testPNG(t, 256, color.RGBA{R: 0xE5, G: 0x39, B: 0x35, A: 0xFF})})
	return fake
}

// pump shows the app over fake and waits until it has read the list.
func pump(t *testing.T, tester *gluttertest.Tester, fake *apptest.Fake) *softState {
	t.Helper()
	// The window manager that Run puts above the app, for the report windows.
	tester.PumpWidget(m.NewWindowManager(NewSoft(fake, Options{Now: func() time.Time { return apptest.Now }, Version: testVersion})))
	var s *softState
	testutil.Settle(t, tester, func() bool {
		s = state(tester)
		return !s.reading && (s.loaded || s.failure != "")
	})
	return s
}

// settle waits until no operation runs and the list was read again.
func settle(t *testing.T, tester *gluttertest.Tester, s *softState) {
	t.Helper()
	testutil.Settle(t, tester, func() bool { return s.op == nil && !s.reading })
}

// state returns the state of the app on the screen.
func state(tester *gluttertest.Tester) *softState {
	return tester.Elements(gluttertest.ByType[*Soft]())[0].(interface{ State() m.State }).State().(*softState)
}

func TestProgramsGolden(t *testing.T) {
	tests := []struct {
		name string
		fake func(t *testing.T) *apptest.Fake
		dark bool
	}{
		{name: "programs-empty", fake: func(*testing.T) *apptest.Fake { return apptest.NewFake(nil) }},
		{name: "programs", fake: fakeWithIcons},
		{name: "programs-dark", fake: fakeWithIcons, dark: true},
		{name: "programs-empty-dark", fake: func(*testing.T) *apptest.Fake { return apptest.NewFake(nil) }, dark: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tester := testutil.New(t, 900, 600)
			if tt.dark {
				testutil.Dark(tester)
			}
			pump(t, tester, tt.fake(t))
			tester.MatchesGolden(tt.name)
		})
	}
}

func TestTheListCannotBeRead(t *testing.T) {
	fake := apptest.NewFake(nil)
	fake.FailPrograms(func() error { return errors.New("TestListFailed", "the database is broken") })
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	if s.failure != "the database is broken" {
		t.Errorf("failure = %q", s.failure)
	}
	if err := gluttertest.FindsOneWidget(tester, gluttertest.ByText("the database is broken")); err != nil {
		t.Error(err)
	}
	tester.MatchesGolden("programs-unreadable")
}

func TestTheRowsSayTheProgramsAndTheirStates(t *testing.T) {
	tester := testutil.New(t, 900, 600)
	pump(t, tester, fakeWithIcons(t))
	for _, text := range []string{"Editor", "editor · v2.3.0", "up to date", "lint", "pinned", "Notes", "missing", "Viewer", "update available (v1.1.0)", "5 programs, 1 update available"} {
		if err := gluttertest.FindsOneWidget(tester, gluttertest.ByText(text)); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestTheRailChangesThePage(t *testing.T) {
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, apptest.NewFake(nil))
	tester.Tap(gluttertest.ByText("Settings"))
	tester.PumpAndSettle()
	if s.page != pageSettings {
		t.Errorf("page %d after a tap on Settings", s.page)
	}
	tester.Tap(gluttertest.ByText("Programs"))
	tester.PumpAndSettle()
	if s.page != pagePrograms {
		t.Errorf("page %d after a tap on Programs", s.page)
	}
}

func TestPlural(t *testing.T) {
	for n, want := range map[int]string{0: "no programs", 1: "1 program", 4: "4 programs"} {
		if got := plural(n, "program", "programs"); got != want {
			t.Errorf("plural(%d) = %q", n, got)
		}
	}
}

func TestTheWindowIsTheMenuEntrysWindow(t *testing.T) {
	// The desktop finds gsoft's menu entry, and its logo, from the window's app id.
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	apps, _, _, err := manifest.Read(context.Background(), root, "github.com/rm4n0s/soft")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range apps {
		if a.Package == "github.com/rm4n0s/soft/cmd/gsoft" && (a.ID != AppID || a.WMClass != AppID) {
			t.Errorf("gsoft's menu entry is %q with the window class %q; the window's app id is %q", a.ID, a.WMClass, AppID)
		}
	}
	wi := windowIcon()
	if wi.Name != AppID || len(wi.Images) != 3 || wi.Validate() != nil {
		t.Errorf("window icon %q with %d pictures: %v", wi.Name, len(wi.Images), wi.Validate())
	}
}

// mainGolden closes the report windows, as their user would, and compares the main window with
// a golden. Glutter: MatchesGolden renders the last scene drawn, and each frame draws every view,
// the report windows after the main one; it should render the implicit view's last scene, or
// take the view (docs/GLUTTER-ISSUES.md).
func mainGolden(t *testing.T, tester *gluttertest.Tester, s *softState, name string) {
	t.Helper()
	for _, w := range s.reportWindows {
		w.controller.Destroy()
	}
	tester.PumpAndSettle()
	all, main := tester.Scenes(), tester.ViewScenes(ui.ImplicitViewID)
	if len(main) == 0 || all[len(all)-1] != main[len(main)-1] {
		t.Fatal("the main window did not draw last")
	}
	tester.MatchesGolden(name)
}

// rightClick clicks the right button of the mouse at a position.
func rightClick(tester *gluttertest.Tester, at ui.Offset) {
	tester.TapAt(at, gluttertest.GestureOpts{Kind: ui.PointerDeviceKindMouse, Buttons: m.Some(gestures.SecondaryMouseButton)})
	tester.PumpAndSettle()
}

// onText is a point on the first characters of the text that the finder finds: the center of
// its box may be past the end of a short line, or between two lines.
func onText(tester *gluttertest.Tester, f gluttertest.Finder) ui.Offset {
	return tester.TopLeft(f).Add(ui.Offset{Dx: 8, Dy: 8})
}

// copyFromMenu presses Copy in the menu of a right click and returns what the clipboard holds.
func copyFromMenu(t *testing.T, tester *gluttertest.Tester) string {
	t.Helper()
	menuCopy := gluttertest.ByText("Copy")
	if !tester.Exists(menuCopy) {
		t.Fatal("the right click shows no Copy")
	}
	tester.Tap(menuCopy)
	tester.PumpAndSettle()
	text, ok := tester.ClipboardText()
	if !ok {
		t.Fatal("Copy put nothing on the clipboard")
	}
	return text
}

// selectText drags the mouse across the whole text that the finder finds, from the start of its
// first line to the end of its last.
func selectText(tester *gluttertest.Tester, f gluttertest.Finder) {
	at, size := tester.TopLeft(f), tester.Size(f)
	g := tester.StartGesture(ui.Offset{Dx: at.Dx + 1, Dy: at.Dy + 3}, gluttertest.GestureOpts{Kind: ui.PointerDeviceKindMouse})
	tester.Pump(10 * time.Millisecond)
	g.MoveBy(ui.Offset{Dx: size.Width + 4, Dy: size.Height - 6})
	tester.Pump(10 * time.Millisecond)
	g.Up()
	tester.PumpAndSettle()
}
