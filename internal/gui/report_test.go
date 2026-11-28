package gui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/services"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// longReview is a review with a finding of each severity and long texts, the kind that made a
// long scroll in the details.
func longReview() app.Report {
	r := apptest.Review("viewer")
	long := strings.Repeat("It builds the request from what the user typed and sends it on. ", 8)
	r.Review.Verdict = app.VerdictDangerous
	r.Review.Summary = "It runs a shell command built from a downloaded file, sends crash reports home and keeps a cache of what it read. " + long
	r.Review.Findings = []app.Finding{
		{Severity: "critical", Title: "Runs a command from a downloaded file", File: "update/run.go", Line: 88, What: long, Fix: "Do not run it until this is fixed."},
		{Severity: "high", Title: "Writes outside its folder", File: "store.go", Line: 12, What: "It writes to ~/.bashrc.", Fix: "Remove the line it adds."},
		{Severity: "medium", Title: "Sends crash reports", File: "report.go", Line: 41, What: "On a crash it posts the stack to crash.example.com.", Fix: "Turn it off with --no-reports."},
		{Severity: "low", Title: "Keeps a cache", File: "cache.go", What: "In ~/.cache/viewer, never cleaned."},
		{Severity: "info", Title: "Reads its configuration", What: "From ~/.config/viewer."},
	}
	r.Sent.LeftOut = nil
	return r
}

// pumpReport shows a report's page as its window shows it; what Copy copies goes to copied.
func pumpReport(t *testing.T, tester *gluttertest.Tester, r app.Report, copied *[]string) *reportViewState {
	t.Helper()
	view := &reportView{StatefulWidget: m.NewStatefulWidgetBase(), report: r, when: app.WhenWords(r.CreatedAt, apptest.Now),
		copyText: func(text string, done func(bool)) { *copied = append(*copied, text); done(true) }}
	tester.PumpWidget(m.NewMaterialApp(m.MaterialAppOpts{
		Theme: theme(m.BrightnessLight), DarkTheme: theme(m.BrightnessDark), DebugShowCheckedModeBanner: m.Some(false), Home: view,
	}))
	tester.PumpAndSettle()
	return tester.Elements(gluttertest.ByType[*reportView]())[0].(interface{ State() m.State }).State().(*reportViewState)
}

func TestReportWindowGolden(t *testing.T) {
	for _, dark := range []bool{false, true} {
		suffix := ""
		if dark {
			suffix = "-dark"
		}
		t.Run("review"+suffix, func(t *testing.T) {
			tester := testutil.New(t, reportWindowWidth, reportWindowHeight)
			if dark {
				testutil.Dark(tester)
			}
			var copied []string
			pumpReport(t, tester, longReview(), &copied)
			finds(t, tester, "Review of viewer v1.0.0")
			finds(t, tester, "Dangerous")
			finds(t, tester, "All 5")
			tester.MatchesGolden("report-review" + suffix)
			tap(tester, gluttertest.ByText("Sends crash reports"))
			finds(t, tester, "What to do")
			finds(t, tester, "report.go:41")
			tester.MatchesGolden("report-finding" + suffix)
		})
	}
	t.Run("a review without findings", func(t *testing.T) {
		tester := testutil.New(t, reportWindowWidth, reportWindowHeight)
		r := apptest.Review("viewer")
		r.Review.Verdict, r.Review.Findings = app.VerdictNoConcerns, nil
		var copied []string
		pumpReport(t, tester, r, &copied)
		if tester.Exists(gluttertest.ByText("All 0")) {
			t.Error("filter chips without findings")
		}
		tester.MatchesGolden("report-review-none")
	})
	t.Run("an about", func(t *testing.T) {
		tester := testutil.New(t, reportWindowWidth, reportWindowHeight)
		var copied []string
		pumpReport(t, tester, apptest.About("viewer"), &copied)
		tap(tester, gluttertest.ByText("Developer"))
		finds(t, tester, "Someone (a person)")
		tester.MatchesGolden("report-about")
	})
}

func TestTheReportWindowsList(t *testing.T) {
	tester := testutil.New(t, reportWindowWidth, reportWindowHeight)
	var copied []string
	s := pumpReport(t, tester, longReview(), &copied)
	names := func() []string {
		var out []string
		for _, i := range s.visible() {
			out = append(out, s.parts[i].title)
		}
		return out
	}
	if got := names(); len(got) != 7 || got[0] != "Summary" || got[6] != "What was sent" {
		t.Fatalf("parts %q", got)
	}
	tap(tester, gluttertest.ByText("Medium 1"))
	if got := names(); !slices.Equal(got, []string{"Summary", "Sends crash reports", "What was sent"}) {
		t.Errorf("the medium findings: %q", got)
	}
	if s.parts[s.selected].title != "Summary" {
		t.Errorf("selected %q", s.parts[s.selected].title)
	}
	tester.SendKeyEvent(services.LogicalKeyboardKeyArrowDown)
	tester.Pump(time.Millisecond)
	if s.parts[s.selected].title != "Sends crash reports" {
		t.Errorf("↓ selected %q", s.parts[s.selected].title)
	}
	tester.SendKeyEvent(services.LogicalKeyboardKeyArrowDown)
	tester.SendKeyEvent(services.LogicalKeyboardKeyArrowDown) // the last stays selected
	tester.SendKeyEvent(services.LogicalKeyboardKeyArrowUp)
	tester.Pump(time.Millisecond)
	if s.parts[s.selected].title != "Sends crash reports" {
		t.Errorf("↓↓↑ selected %q", s.parts[s.selected].title)
	}
	tap(tester, gluttertest.ByText("Copy"))
	tap(tester, gluttertest.ByText("Copy all"))
	r := longReview()
	want := []string{app.FindingCopyText(r.Review.Findings[2]), app.ReportCopyText(r, app.WhenWords(r.CreatedAt, apptest.Now))}
	if !slices.Equal(copied, want) {
		t.Errorf("copied %q, want %q", copied, want)
	}
	finds(t, tester, "Copied")
	tap(tester, gluttertest.ByText("All 5"))
	if len(names()) != 7 {
		t.Errorf("All shows %q", names())
	}
}

func TestTheReportWindowsSash(t *testing.T) {
	tester := testutil.New(t, reportWindowWidth, reportWindowHeight)
	var copied []string
	s := pumpReport(t, tester, longReview(), &copied)
	sash := gluttertest.ByKey(m.NewValueKey("sash"))
	tester.Drag(sash, ui.Offset{Dx: 120})
	tester.PumpAndSettle()
	if s.listWidth < reportListWidth+100 {
		t.Errorf("the list is %v wide after the drag", s.listWidth)
	}
	tester.Drag(sash, ui.Offset{Dx: -2000})
	tester.PumpAndSettle()
	if s.listWidth != 220 {
		t.Errorf("the list is %v wide, past its bound", s.listWidth)
	}
	// A double click gives the first width again.
	tester.Tap(sash)
	tester.Pump(50 * time.Millisecond)
	tester.Tap(sash)
	tester.PumpAndSettle()
	if s.listWidth != reportListWidth {
		t.Errorf("the list is %v wide after a double click", s.listWidth)
	}
}

func TestAHostileReportIsMadeSafeInItsWindow(t *testing.T) {
	tester := testutil.New(t, reportWindowWidth, reportWindowHeight)
	r := longReview()
	evil := "\x1b[2J" + string(rune(0x202e)) + "\a"
	r.Review.Summary += evil
	r.Review.Findings[0].Title += evil
	r.Review.Findings[0].File += evil
	var copied []string
	pumpReport(t, tester, r, &copied)
	tap(tester, gluttertest.ByText("Copy all"))
	if strings.ContainsAny(copied[0], "\x1b\a"+string(rune(0x202e))) {
		t.Errorf("the copied text holds control characters: %q", copied[0])
	}
	noUnsafeText(t, tester)
}

func TestOpenAReportInAWindow(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.SetReports([]app.Report{apptest.Review("viewer")})
	tester := testutil.New(t, 900, 1100)
	// The window manager that Run puts above the app.
	tester.PumpWidget(m.NewWindowManager(NewSoft(fake, Options{Now: func() time.Time { return apptest.Now }, Version: testVersion})))
	s := state(tester)
	testutil.Settle(t, tester, func() bool { return !s.reading && s.loaded })
	openDetails(t, tester, s, "Viewer")
	testutil.Settle(t, tester, func() bool { return len(s.reports["viewer"]) == 1 })
	tap(tester, gluttertest.ByText("Open in a window"))
	if tester.Exists(gluttertest.ByText("The report window cannot be opened.")) {
		t.Fatal("the window could not be opened")
	}
	tap(tester, gluttertest.ByText("Open in a window")) // the open window is brought back, not opened twice
	var open []string
	for _, w := range tester.Windows() {
		if !w.Destroyed {
			open = append(open, w.Title)
		}
	}
	if !slices.Equal(open, []string{"Review of viewer v1.0.0"}) {
		t.Errorf("windows %q", open)
	}
	if len(s.reportWindows) != 1 {
		t.Errorf("%d report windows are kept", len(s.reportWindows))
	}
	// The window goes with the app.
	tester.PumpWidget(m.NewWindowManager(m.NewSizedBox(nil)))
	for _, w := range tester.Windows() {
		if !w.Destroyed {
			t.Errorf("the window %q stays after the app", w.Title)
		}
	}
}
