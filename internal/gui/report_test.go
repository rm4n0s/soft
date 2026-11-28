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

// pumpReport shows a report's page as its window shows it.
func pumpReport(t *testing.T, tester *gluttertest.Tester, r app.Report) *reportViewState {
	t.Helper()
	view := &reportView{StatefulWidget: m.NewStatefulWidgetBase(), report: r, when: app.WhenWords(r.CreatedAt, apptest.Now)}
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
			pumpReport(t, tester, longReview())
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
		pumpReport(t, tester, r)
		if tester.Exists(gluttertest.ByText("All 0")) {
			t.Error("filter chips without findings")
		}
		tester.MatchesGolden("report-review-none")
	})
	t.Run("an about", func(t *testing.T) {
		tester := testutil.New(t, reportWindowWidth, reportWindowHeight)
		pumpReport(t, tester, apptest.About("viewer"))
		tap(tester, gluttertest.ByText("Developer"))
		finds(t, tester, "Someone (a person)")
		tester.MatchesGolden("report-about")
	})
}

func TestTheReportWindowsList(t *testing.T) {
	tester := testutil.New(t, reportWindowWidth, reportWindowHeight)
	s := pumpReport(t, tester, longReview())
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
	// No Copy button: a text is selected with the mouse and copied from the right click's menu.
	for _, label := range []string{"Copy", "Copy all"} {
		if tester.Exists(gluttertest.ByText(label)) {
			t.Errorf("the window has a button %q", label)
		}
	}
	fix := gluttertest.ByText("Turn it off with --no-reports.")
	selectText(tester, fix)
	rightClick(tester, onText(tester, fix))
	if got := copyFromMenu(t, tester); got != "Turn it off with --no-reports." {
		t.Errorf("the selection copied %q", got)
	}
	// After a click on a text, the keys still move in the list.
	tester.SendKeyEvent(services.LogicalKeyboardKeyArrowUp)
	tester.Pump(time.Millisecond)
	if s.parts[s.selected].title != "Summary" {
		t.Errorf("↑ after a selection selected %q", s.parts[s.selected].title)
	}
	tap(tester, gluttertest.ByText("All 5"))
	if len(names()) != 7 {
		t.Errorf("All shows %q", names())
	}
}

func TestTheReportWindowsSash(t *testing.T) {
	tester := testutil.New(t, reportWindowWidth, reportWindowHeight)
	s := pumpReport(t, tester, longReview())
	sash := gluttertest.ByKey(m.NewValueKey("sash"))
	tester.Drag(sash, ui.Offset{Dx: 120})
	tester.PumpAndSettle()
	if s.listWidth != reportListWidth+120 {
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
	pumpReport(t, tester, r)
	// A selection with the mouse across the hostile title and the summary, copied: the hostile
	// characters are copied as U+FFFD.
	var summary gluttertest.Finder
	for _, w := range tester.Widgets(gluttertest.ByType[*m.Text]()) {
		if text := w.(*m.Text).Data().Value(); strings.HasPrefix(text, "It runs a shell command") {
			summary = gluttertest.ByText(text)
		}
	}
	selectText(tester, summary)
	rightClick(tester, onText(tester, summary))
	copied := copyFromMenu(t, tester)
	if !strings.Contains(copied, "It runs a shell command") || !strings.Contains(copied, "file"+string(rune(0xfffd))+"[2J") {
		t.Errorf("the copied summary: %q", copied)
	}
	if strings.ContainsAny(copied, "\x1b\a"+string(rune(0x202e))) {
		t.Errorf("the copied text holds control characters: %q", copied)
	}
	noUnsafeText(t, tester)
}

func TestOpenAReportInAWindow(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.SetReports([]app.Report{apptest.Review("viewer")})
	tester := testutil.New(t, 900, 1100)
	s := pump(t, tester, fake)
	openDetails(t, tester, s, "Viewer")
	testutil.Settle(t, tester, func() bool { return len(s.reports["viewer"]) == 1 })
	tap(tester, gluttertest.ByText("Open review"))
	if tester.Exists(gluttertest.ByText("The report window cannot be opened.")) {
		t.Fatal("the window could not be opened")
	}
	tap(tester, gluttertest.ByText("Open review")) // the open window is brought back, not opened twice
	opened(t, tester, "Review of viewer v1.0.0")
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
