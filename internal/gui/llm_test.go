package gui

import (
	"context"
	"slices"
	"strings"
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

// openDetails selects the program whose row says title and waits for its reports.
func openDetails(t *testing.T, tester *gluttertest.Tester, s *softState, title string) {
	t.Helper()
	tap(tester, gluttertest.ByText(title))
	testutil.Settle(t, tester, func() bool { _, ok := s.reports[s.selected]; return ok })
}

// askFor taps a button of the details and waits for the question's dialog.
func askFor(t *testing.T, tester *gluttertest.Tester, label string) {
	t.Helper()
	tester.Tap(gluttertest.ByText(label))
	testutil.WaitFor(t, tester, "the question", func() bool { return tester.Exists(gluttertest.ByText("Send")) })
	tester.Pump(time.Second) // the dialog's entrance; the operation's progress bar never settles
}

func TestAReviewFromTheDetails(t *testing.T) {
	for _, dark := range []bool{false, true} {
		suffix := ""
		if dark {
			suffix = "-dark"
		}
		t.Run("review"+suffix, func(t *testing.T) {
			fake := fakeWithIcons(t)
			tester := testutil.New(t, 900, 1100)
			if dark {
				testutil.Dark(tester)
			}
			s := pump(t, tester, fake)
			openDetails(t, tester, s, "Viewer")
			askFor(t, tester, "Review the code…")
			tester.MatchesGolden("review-question" + suffix)
			tester.Tap(gluttertest.ByText("Send")) // the operation runs: its progress bar never settles
			settle(t, tester, s)
			calls(t, fake, "Review viewer")
			finds(t, tester, "Concerns")
			finds(t, tester, "1 medium")
			opened(t, tester, "Review of viewer v1.0.0")
			tester.MatchesGolden("review-details" + suffix) // the main window, with the report's open
			reportGolden(t, tester, "Review of viewer v1.0.0", "review-window"+suffix)
		})
	}
}

func TestAboutFromTheDetails(t *testing.T) {
	fake := fakeWithIcons(t)
	tester := testutil.New(t, 900, 1100)
	s := pump(t, tester, fake)
	openDetails(t, tester, s, "Viewer")
	askFor(t, tester, "About…")
	finds(t, tester, "Find out about viewer?")
	finds(t, tester, "Claude may also search the web for the project and its developer.")
	tester.Tap(gluttertest.ByText("Send")) // the operation runs: its progress bar never settles
	settle(t, tester, s)
	calls(t, fake, "About viewer")
	finds(t, tester, "A small program that does one thing well.")
	opened(t, tester, "About viewer v1.0.0")
	tester.MatchesGolden("about-details")
}

func TestCancelSendsNothing(t *testing.T) {
	fake := fakeWithIcons(t)
	tester := testutil.New(t, 900, 1100)
	s := pump(t, tester, fake)
	openDetails(t, tester, s, "Viewer")
	askFor(t, tester, "Review the code…")
	tester.Tap(gluttertest.Last(gluttertest.ByText("Cancel"))) // the dialog's, not the progress line's
	settle(t, tester, s)
	finds(t, tester, "Nothing was sent.")
	if tester.Exists(gluttertest.ByType[*m.AlertDialog]()) {
		t.Error("a no shows a failure")
	}
	if reports, _ := fake.Reports(context.Background(), "viewer"); len(reports) != 0 {
		t.Errorf("a report was kept: %+v", reports)
	}
}

func TestTheButtonsWaitWhileSomethingRuns(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.Hold()
	tester := testutil.New(t, 900, 1100)
	s := pump(t, tester, fake)
	openDetails(t, tester, s, "Viewer")
	tester.Tap(gluttertest.At(gluttertest.ByText("Update"), 0))
	testutil.WaitFor(t, tester, "the update", func() bool { return s.op != nil })
	tester.Pump(time.Second)
	for _, label := range []string{"Review the code…", "About…"} {
		if enabled(tester, label) {
			t.Errorf("%s can be pressed while an update runs", label)
		}
	}
	fake.Release()
	settle(t, tester, s)
}

func TestAQuestionCancelledByItsOperation(t *testing.T) {
	fake := fakeWithIcons(t)
	tester := testutil.New(t, 900, 1100)
	s := pump(t, tester, fake)
	openDetails(t, tester, s, "Viewer")
	askFor(t, tester, "Review the code…")
	s.op.cancel()
	settle(t, tester, s)
	errtest.Route(t, s.lastErr, "confirmOn.func1.GUIQuestionCancelled")
	if !errors.Is(s.lastErr, context.Canceled) {
		t.Errorf("lastErr = %v", s.lastErr)
	}
}

func TestAReviewThatFails(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.OnReview = func(context.Context, string, app.Confirm, app.Progress) (app.Report, error) {
		return app.Report{}, errors.New(app.TagModelNotChosen, "no model")
	}
	tester := testutil.New(t, 900, 1100)
	s := pump(t, tester, fake)
	openDetails(t, tester, s, "Viewer")
	tester.Tap(gluttertest.ByText("Review the code…"))
	settle(t, tester, s)
	tester.PumpAndSettle()
	finds(t, tester, "Reviewing viewer failed")
}

func TestAHostileReviewIsMadeSafe(t *testing.T) {
	fake := fakeWithIcons(t)
	fake.OnReview = func(_ context.Context, name string, _ app.Confirm, _ app.Progress) (app.Report, error) {
		r := apptest.Review(name)
		r.Review.Summary = "Fine.\x1b[2J\u202e" + strings.Repeat("long ", 600)
		r.Review.Findings[0].Title = "click\x1b]8;;https://evil.example\x07here"
		return r, nil
	}
	tester := testutil.New(t, 900, 1100)
	s := pump(t, tester, fake)
	openDetails(t, tester, s, "Viewer")
	tester.Tap(gluttertest.ByText("Review the code…"))
	settle(t, tester, s)
	for _, w := range tester.Widgets(gluttertest.ByType[*m.Text]()) {
		text := w.(*m.Text).Data().Value()
		if strings.ContainsAny(text, "\x1b\x07\u202e") {
			t.Errorf("a text has a control or format character: %q", text)
		}
	}
}

func TestReportsThatCannotBeRead(t *testing.T) {
	tester := testutil.New(t, 900, 1100)
	s := pump(t, tester, fakeWithIcons(t))
	s.SetState(func() {
		s.selected = "viewer"
		s.reportsFailure["viewer"] = app.Message(errors.New(app.TagReportUnreadable, "broken"))
	})
	tester.PumpAndSettle()
	if !tester.Exists(gluttertest.ByText(s.reportsFailure["viewer"])) {
		t.Error("the details do not say why the reports cannot be read")
	}
}

func TestTheModel(t *testing.T) {
	fake := apptest.NewFake(nil)
	tester := testutil.New(t, 900, 1600)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	tap(tester, gluttertest.ByText("Claude Sonnet 5.5"))
	testutil.Settle(t, tester, func() bool { return s.settings.String(settings.LLMModel) == settings.ModelSonnet })
	if got := sets(fake); len(got) != 1 || got[0] != "Set llm.model claude-sonnet-5-5" {
		t.Errorf("sets = %q", got)
	}
	tap(tester, gluttertest.ByText("Claude Sonnet 5.5")) // the chosen one again sets nothing
	if got := sets(fake); len(got) != 1 {
		t.Errorf("sets = %q", got)
	}
}

func TestTheKey(t *testing.T) {
	const key = "sk-ant-api03-secret"
	fake := apptest.NewFake(nil)
	tester := testutil.New(t, 900, 2000)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	testutil.Settle(t, tester, func() bool { return s.keyKnown })
	finds(t, tester, "No key is stored. Paste one from console.anthropic.com and save it.")
	if enabled(tester, "Save") || enabled(tester, "Remove") {
		t.Error("Save or Remove can be pressed with nothing to save or remove")
	}
	tester.EnterText(gluttertest.At(gluttertest.ByType[*m.TextField](), 1), key)
	tester.PumpAndSettle()
	if !enabled(tester, "Save") {
		t.Fatal("Save cannot be pressed with a key typed")
	}
	tap(tester, gluttertest.At(gluttertest.ByText("Save"), 1)) // the key's: the terminal's, the key's, the token's
	testutil.Settle(t, tester, func() bool { return s.keyStored })
	if fake.Key() != key || s.keyController.Text() != "" {
		t.Errorf("key %q, field %q after Save", fake.Key(), s.keyController.Text())
	}
	for _, w := range tester.Widgets(gluttertest.ByType[*m.Text]()) {
		if strings.Contains(w.(*m.Text).Data().Value(), key) {
			t.Errorf("a text shows the key: %q", w.(*m.Text).Data().Value())
		}
	}
	finds(t, tester, "A key is stored in the keyring.")
	finds(t, tester, "The key is stored in the keyring.")
	tap(tester, gluttertest.At(gluttertest.ByText("Remove"), 0)) // the key's, before the token's
	testutil.Settle(t, tester, func() bool { return !s.keyStored })
	if fake.Key() != "" {
		t.Errorf("key %q after Remove", fake.Key())
	}
}

func TestAKeyringThatFails(t *testing.T) {
	fake := apptest.NewFake(nil)
	fake.OnKeyStatus = func(context.Context) (bool, error) {
		return false, errors.New(app.TagReportUnreadable, "no keyring")
	}
	fake.OnSetKey = func(context.Context, string) error {
		return errors.New(app.TagModelNotChosen, "refused")
	}
	tester := testutil.New(t, 900, 2000)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	testutil.Settle(t, tester, func() bool { return s.keyKnown })
	errtest.Route(t, s.lastErr, "TestAKeyringThatFails.func1.ReportUnreadable")
	tester.EnterText(gluttertest.At(gluttertest.ByType[*m.TextField](), 1), "sk-ant-x")
	tester.PumpAndSettle()
	tap(tester, gluttertest.At(gluttertest.ByText("Save"), 1)) // the key's: the terminal's, the key's, the token's
	testutil.Settle(t, tester, func() bool {
		return tester.Exists(gluttertest.ByText(app.Message(errors.New(app.TagModelNotChosen, ""))))
	})
}

// opened checks that the report windows open are the ones titled.
func opened(t *testing.T, tester *gluttertest.Tester, titles ...string) {
	t.Helper()
	var open []string
	for _, w := range tester.Windows() {
		if !w.Destroyed {
			open = append(open, w.Title)
		}
	}
	if !slices.Equal(open, titles) {
		t.Errorf("windows %q, want %q", open, titles)
	}
}
