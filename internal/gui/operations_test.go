package gui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// calls fails the test unless the fake was called with want, besides reading.
func calls(t *testing.T, fake *apptest.Fake, want ...string) {
	t.Helper()
	var got []string
	for _, c := range fake.Calls() {
		if c != "Programs" && c != "Settings" && c != "KeyStatus" && c != "Profiles" && !strings.HasPrefix(c, "Reports ") { // reads
			got = append(got, c)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

// finds fails the test unless the screen has text.
func finds(t *testing.T, tester *gluttertest.Tester, text string) {
	t.Helper()
	if err := gluttertest.FindsWidgets(tester, gluttertest.ByText(text)); err != nil {
		t.Errorf("%q: %v", text, err)
	}
}

// tap taps what f finds and lets the animations end.
func tap(tester *gluttertest.Tester, f gluttertest.Finder) {
	tester.Tap(f)
	tester.PumpAndSettle()
}

// enabled says whether a button whose text is label can be pressed.
func enabled(tester *gluttertest.Tester, label string) bool {
	buttons := tester.Widgets(gluttertest.Ancestor(gluttertest.ByText(label), gluttertest.ByPredicate("a button", func(w m.Widget) bool {
		_, ok := w.(interface{ OnPressed() func() })
		return ok
	})))
	for _, b := range buttons {
		if b.(interface{ OnPressed() func() }).OnPressed() != nil {
			return true
		}
	}
	return false
}

func TestInstallFromTheDialog(t *testing.T) {
	fake := fakeWithIcons(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tap(tester, gluttertest.ByText("Install…"))
	tester.MatchesGolden("install-dialog")
	if enabled(tester, "Install") {
		t.Error("Install can be pressed without a package")
	}
	tester.EnterText(gluttertest.ByType[*m.TextField](), "example.com/app/cmd/app@latest")
	tester.PumpAndSettle()
	tester.MatchesGolden("install-dialog-filled")
	tap(tester, gluttertest.Last(gluttertest.ByText("Install")))
	settle(t, tester, s)
	calls(t, fake, "Install example.com/app/cmd/app@latest")
	finds(t, tester, "installed app v1.0.0")
	finds(t, tester, "app · v1.0.0")
	tester.MatchesGolden("install-done")
}

func TestInstallWithoutAMenuEntry(t *testing.T) {
	fake := apptest.NewFake(nil)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tap(tester, gluttertest.ByText("Install…"))
	tester.EnterText(gluttertest.ByType[*m.TextField](), "a@v1  b")
	tap(tester, gluttertest.ByText("Without a menu entry"))
	tap(tester, gluttertest.Last(gluttertest.ByText("Install")))
	settle(t, tester, s)
	calls(t, fake, "Install --no-desktop a@v1 b")
}

func TestCancellingTheInstallDialog(t *testing.T) {
	fake := apptest.NewFake(nil)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tap(tester, gluttertest.ByText("Install…"))
	tester.EnterText(gluttertest.ByType[*m.TextField](), "a")
	tap(tester, gluttertest.ByText("Cancel"))
	settle(t, tester, s)
	calls(t, fake)
	if tester.Exists(gluttertest.ByType[*m.AlertDialog]()) {
		t.Error("the dialog is still open")
	}
}

func TestCheckForUpdates(t *testing.T) {
	fake := fakeWithIcons(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tap(tester, gluttertest.ByText("Check for updates"))
	settle(t, tester, s)
	calls(t, fake, "Check")
	finds(t, tester, "1 update available, 1 program missing.")
}

func TestUpdateOneAndAll(t *testing.T) {
	fake := fakeWithIcons(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tap(tester, gluttertest.At(gluttertest.ByText("Update"), 1)) // notes, then viewer
	settle(t, tester, s)
	calls(t, fake, "Update viewer")
	finds(t, tester, "updated viewer v1.0.0 -> v1.1.0 (menu entry: Viewer)")
	tap(tester, gluttertest.ByText("Update all"))
	settle(t, tester, s)
	calls(t, fake, "Update viewer", "Update")
	if tester.Exists(gluttertest.ByText("Update")) || enabled(tester, "Update all") {
		t.Error("Update buttons are left when nothing is outdated")
	}
}

func TestNothingToCheckOrUpdate(t *testing.T) {
	tester := testutil.New(t, 900, 600)
	pump(t, tester, apptest.NewFake(nil))
	if enabled(tester, "Check for updates") || enabled(tester, "Update all") || !enabled(tester, "Install…") {
		t.Error("the bar's buttons do not follow an empty list")
	}
}

func TestRemove(t *testing.T) {
	fake := fakeWithIcons(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tap(tester, gluttertest.ByTooltip("Remove Editor"))
	tester.MatchesGolden("remove-dialog")
	tap(tester, gluttertest.ByText("Cancel"))
	settle(t, tester, s)
	calls(t, fake)
	tap(tester, gluttertest.ByTooltip("Remove Editor"))
	tap(tester, gluttertest.Last(gluttertest.ByText("Remove")))
	settle(t, tester, s)
	calls(t, fake, "Remove editor")
	finds(t, tester, "removed editor")
	if tester.Exists(gluttertest.ByText("Editor")) {
		t.Error("the editor is still listed")
	}
}

func TestProgressAndCancel(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.Hold()
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tester.Tap(gluttertest.At(gluttertest.ByText("Update"), 1))
	testutil.WaitFor(t, tester, "the update's output", func() bool { return s.op != nil && len(s.op.output) == 1 })
	tester.Pump(time.Second) // the buttons' colors animate; the progress bar never ends
	tester.MatchesGolden("progress")
	for _, label := range []string{"Install…", "Check for updates", "Update all", "Update"} {
		if enabled(tester, label) {
			t.Errorf("%s can be pressed while an update runs", label)
		}
	}
	tester.Tap(gluttertest.ByText("Show output"))
	tester.Pump(time.Second)
	tester.MatchesGolden("progress-output")
	finds(t, tester, "go: downloading example.com/viewer v1.1.0")
	tester.Tap(gluttertest.ByText("Cancel"))
	settle(t, tester, s)
	finds(t, tester, "Cancelled: updating viewer.")
	if tester.Exists(gluttertest.ByType[*m.AlertDialog]()) {
		t.Error("a cancelled update shows a failure")
	}
	if !errors.Is(s.lastErr, context.Canceled) {
		t.Errorf("lastErr = %v", s.lastErr)
	}
}

func TestAFailedOperation(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.OnInstall = func(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error) {
		for i := 1; i <= 3; i++ {
			progress(app.Output{Subject: args[0], Line: fmt.Sprintf("main.go:%d:1: syntax error", i)})
		}
		return nil, errors.New("TestInstallFailed", "the build failed")
	}
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tap(tester, gluttertest.ByText("Install…"))
	tester.EnterText(gluttertest.ByType[*m.TextField](), "example.com/app/cmd/app")
	tap(tester, gluttertest.Last(gluttertest.ByText("Install")))
	settle(t, tester, s)
	tester.MatchesGolden("failure")
	errtest.Route(t, s.lastErr, "softState.start->", "->Fake.Install->", "TestInstallFailed")
	// The route of the details is the stack of the UI thread when the install started, which
	// depends on whether the dialog's answer came back during the tap or in a later frame (a
	// goroutine hands it over). The install of the details' picture is started directly, so that
	// its route is always the same.
	tap(tester, gluttertest.ByText("Close"))
	s.install(tester.Element(gluttertest.ByText("Install…")), []string{"example.com/app/cmd/app"}, false)
	settle(t, tester, s)
	tap(tester, gluttertest.ByText("Details"))
	finds(t, tester, "main.go:2:1: syntax error")
	tester.MatchesGolden("failure-details")
	// The details show what a bug report needs, and no Copy button: a line is selected with the
	// mouse and copied from the right click's menu.
	finds(t, tester, "Tag: TestInstallFailed")
	if tester.Exists(gluttertest.ByText("Copy")) {
		t.Error("the failure dialog has a Copy button")
	}
	tag := gluttertest.ByText("Tag: TestInstallFailed")
	selectText(tester, tag)
	rightClick(tester, onText(tester, tag))
	if copied := copyFromMenu(t, tester); copied != "Tag: TestInstallFailed" {
		t.Errorf("the clipboard holds %q", copied)
	}
	tap(tester, gluttertest.ByText("Close"))
	if tester.Exists(gluttertest.ByType[*m.AlertDialog]()) {
		t.Error("the failure dialog is still open")
	}
}

func TestPartlyFailedUpdate(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.OnUpdate = func(ctx context.Context, names []string, progress app.Progress) ([]app.UpdateResult, error) {
		err := errors.New("TestUpdateFailed", "the viewer cannot be built")
		return []app.UpdateResult{
			{Name: "notes", Before: "v1.2.0", After: "v1.2.0", State: app.Missing, Updated: true, Menu: "Notes"},
			{Name: "viewer", Before: "v1.0.0", After: "v1.0.0", State: app.Outdated, Err: err},
		}, err
	}
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	tap(tester, gluttertest.ByText("Update all"))
	settle(t, tester, s)
	finds(t, tester, "installed notes v1.2.0 again (menu entry: Notes)\nviewer was not updated")
	finds(t, tester, "the viewer cannot be built")
}

func TestDetails(t *testing.T) {
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fakeWithIcons(t))
	tap(tester, gluttertest.ByText("Editor"))
	if s.selected != "editor" {
		t.Fatalf("selected %q", s.selected)
	}
	testutil.Settle(t, tester, func() bool { return true })
	tester.MatchesGolden("details")
	finds(t, tester, "example.com/editor/cmd/editor")
	finds(t, tester, "2026-11-24 12:00 UTC (3 d ago)")
	tap(tester, gluttertest.ByTooltip("Close the details"))
	if s.selected != "" {
		t.Errorf("selected %q after closing", s.selected)
	}
	tap(tester, gluttertest.ByText("lint"))
	finds(t, tester, "none: installed without one")
	tap(tester, gluttertest.ByText("lint · v0.9.1")) // a second tap closes them
	if s.selected != "" {
		t.Errorf("selected %q after a second tap", s.selected)
	}
}

func TestTheDetailsSash(t *testing.T) {
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fakeWithIcons(t))
	tap(tester, gluttertest.ByText("Viewer"))
	testutil.Settle(t, tester, func() bool { return true })
	sash := gluttertest.ByKey(m.NewValueKey("sash"))
	// The window is 900 wide: the page beside the rail leaves the list at least 360.
	most := tester.Size(gluttertest.ByType[*splitView]()).Width - splitSash - listMinWidth
	tests := []struct {
		name   string
		dx     float64
		width  float64
		golden string
	}{
		{"wider", -60, detailsWidth + 60, ""},
		{"widest", -2000, most, "details-wide"},
		{"narrowest", 2000, detailsMinWidth, "details-narrow"},
	}
	for _, tt := range tests {
		tester.Drag(sash, ui.Offset{Dx: tt.dx})
		tester.PumpAndSettle()
		if s.detailsWidth != tt.width {
			t.Errorf("%s: the details are %v wide, want %v", tt.name, s.detailsWidth, tt.width)
		}
		if tt.golden != "" {
			tester.MatchesGolden(tt.golden)
		}
	}
	// The width stays while the app runs: closing and opening the details keeps it.
	tap(tester, gluttertest.ByTooltip("Close the details"))
	tap(tester, gluttertest.ByText("Viewer"))
	split := gluttertest.ByType[*splitView]()
	if got := tester.TopLeft(split).Dx + tester.Size(split).Width - tester.TopLeft(sash).Dx - splitSash; got != detailsMinWidth {
		t.Errorf("the details are %v wide when opened again", got)
	}
	// A double click gives the first width again.
	tester.Tap(sash)
	tester.Pump(50 * time.Millisecond)
	tester.Tap(sash)
	tester.PumpAndSettle()
	if s.detailsWidth != detailsWidth {
		t.Errorf("the details are %v wide after a double click", s.detailsWidth)
	}
}

func TestOutputIsBounded(t *testing.T) {
	op := &operation{}
	for i := 0; i < maxOutput+3; i++ {
		op.addOutput(fmt.Sprint(i))
	}
	if len(op.output) != maxOutput || op.output[0] != "3" {
		t.Errorf("%d lines, the first %q", len(op.output), op.output[0])
	}
}
