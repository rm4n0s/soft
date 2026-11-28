package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

// ask presses the key of a review or about and waits for its question.
func (h *harness) ask(key string) {
	h.t.Helper()
	h.pressNoWait(key)
	h.until(func() bool { return h.m.mode == modeAsk })
}

func TestAReviewAndItsReport(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 24)
	h.press("end") // viewer
	h.ask("r")
	h.checkSize(80, 24)
	golden(t, "review-question", h.screen())
	h.press("y")
	if h.m.mode != modeReport {
		t.Fatalf("mode %d after y, want the report", h.m.mode)
	}
	h.checkSize(80, 24)
	golden(t, "review-report", h.screen())
	calls(t, fake, "Review viewer")
	// y copies the whole report, made safe, and says so.
	want := app.ReportCopyText(*h.m.report, h.m.when(h.m.report.CreatedAt))
	if got := copied(t, h, "y"); !strings.Contains(got, want) {
		t.Errorf("y copied %q, want %q", got, want)
	}
	if !strings.Contains(h.screen(), "The report was copied to the clipboard.") || h.m.mode != modeReport {
		t.Errorf("y does not say that the report was copied:\n%s", h.screen())
	}
	h.press("esc", "enter")
	h.send(teaSize(80, 50))
	golden(t, "details-reviewed", h.screen())
}

func TestAboutFromTheDetails(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 30)
	h.press("end", "enter")
	h.ask("a")
	golden(t, "about-question", h.screen())
	h.press("y")
	golden(t, "about-report", h.screen())
	calls(t, fake, "About viewer")
}

func TestANoSendsNothing(t *testing.T) {
	for _, key := range []string{"n", "esc", "x"} {
		t.Run(key, func(t *testing.T) {
			fake := apptest.NewFake(apptest.Programs())
			h := newHarness(t, fake, 80, 24)
			h.ask("r")
			h.press(key)
			if h.m.mode != modeList || h.m.question != nil {
				t.Errorf("mode %d, question %v after %q", h.m.mode, h.m.question, key)
			}
			if !strings.Contains(h.screen(), "Nothing was sent.") {
				t.Errorf("the screen does not say that nothing was sent:\n%s", h.screen())
			}
			if reports, _ := fake.Reports(context.Background(), "editor"); len(reports) != 0 {
				t.Errorf("a report was kept: %+v", reports)
			}
		})
	}
}

func TestQuittingWhileTheQuestionWaits(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 24)
	h.ask("r")
	h.pressNoWait("ctrl+c") // the review waits for its answer: nothing settles yet
	if h.m.mode != modeQuit {
		t.Fatalf("mode %d after Ctrl+C, want the quit question", h.m.mode)
	}
	h.pressNoWait("n")
	if h.m.mode != modeAsk {
		t.Fatalf("mode %d after keeping it running, want the question again", h.m.mode)
	}
	h.pressNoWait("ctrl+c")
	h.press("y")
	if !h.quit {
		t.Error("the TUI did not quit")
	}
	if reports, _ := fake.Reports(context.Background(), "editor"); len(reports) != 0 {
		t.Errorf("a report was kept: %+v", reports)
	}
}

func TestAQuestionCancelledByItsContext(t *testing.T) {
	op := &operation{id: 1, msgs: make(chan tea.Msg)} // nobody reads it
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := confirmOn(op)(ctx, apptest.Question("viewer", "review"))
	errtest.Route(t, err, "confirmOn.func1.TUIQuestionCancelled")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want the cancellation", err)
	}
}

func TestAQuestionOfAnOperationThatEnded(t *testing.T) {
	h := newHarness(t, apptest.NewFake(apptest.Programs()), 80, 24)
	answer := make(chan bool, 1)
	h.send(questionMsg{id: 99, answer: answer})
	if h.m.mode != modeList || <-answer {
		t.Errorf("mode %d: a question of no operation was shown or answered yes", h.m.mode)
	}
}

func TestAReviewThatFails(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.OnReview = func(context.Context, string, app.Confirm, app.Progress) (app.Report, error) {
		return app.Report{}, errors.New(app.TagModelNotChosen, "no model")
	}
	h := newHarness(t, fake, 80, 24)
	h.press("r")
	if h.m.mode != modeList || !strings.Contains(h.screen(), "No language model is chosen") {
		t.Errorf("mode %d; the screen:\n%s", h.m.mode, h.screen())
	}
}

func TestAHostileReportIsMadeSafe(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	evil := "Fine.\x1b[2J\u202e\u0007 " + strings.Repeat("long ", 600)
	fake.OnReview = func(_ context.Context, name string, _ app.Confirm, _ app.Progress) (app.Report, error) {
		r := apptest.Review(name)
		r.Review.Summary = evil
		r.Review.Findings[0].Title = "\x1b]8;;https://evil.example\x07click\x1b]8;;\x07"
		return r, nil
	}
	h := newHarness(t, fake, 80, 24)
	h.press("r") // screen fails the test on any escape sequence that is not a style
	for _, bad := range []string{"\u202e", "\a"} {
		if strings.Contains(h.m.View().Content, bad) {
			t.Errorf("the report page has %q", bad)
		}
	}
	h.checkSize(80, 24)
	h.press("end")
	h.checkSize(80, 24)
	_ = h.screen()
}

func TestTheDetailsWithReportsThatCannotBeRead(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	h := newHarness(t, fake, 80, 30)
	h.send(reportsMsg{name: "editor", err: errors.New(app.TagReportUnreadable, "broken")})
	h.m.mode, h.m.details = modeDetails, "editor"
	if !strings.Contains(h.screen(), "cannot") && !strings.Contains(h.screen(), "read") {
		t.Errorf("the details do not say why:\n%s", h.screen())
	}
	errtest.Route(t, h.m.lastErr, "TestTheDetailsWithReportsThatCannotBeRead.ReportUnreadable")
}

// keyNever fails when the screen shows the key.
func keyNever(t *testing.T, h *harness, key string) {
	t.Helper()
	if strings.Contains(h.m.View().Content, key) {
		t.Fatalf("the screen shows the key:\n%s", h.screen())
	}
}

func TestTheKeyField(t *testing.T) {
	const key = "sk-ant-api03-secret"
	fake := apptest.NewFake(nil)
	h := newHarness(t, fake, 80, 24)
	h.press("s", "end", "up", "up")
	golden(t, "key-row", h.screen())
	h.press("enter")
	if h.m.mode != modeKey {
		t.Fatalf("mode %d after Enter on the key's row", h.m.mode)
	}
	h.typeText(key)
	keyNever(t, h, key)
	h.checkSize(80, 24)
	golden(t, "key-field", h.screen())
	if x, y, ok := h.m.cursor(); !ok || y != 21 || x != len("Key: ")+len(key) {
		t.Errorf("cursor %d,%d,%v", x, y, ok)
	}
	h.press("enter")
	keyNever(t, h, key)
	if fake.Key() != key || h.m.mode != modeSettings || len(h.m.keyField) != 0 {
		t.Fatalf("key %q, mode %d, field %d after Enter", fake.Key(), h.m.mode, len(h.m.keyField))
	}
	golden(t, "key-stored", h.screen())

	h.press("enter", "enter") // an empty field removes it
	if fake.Key() != "" || !strings.Contains(h.screen(), "The key was removed from the keyring.") {
		t.Errorf("key %q after an empty field:\n%s", fake.Key(), h.screen())
	}
	h.press("enter", "enter")
	if !strings.Contains(h.screen(), "No key was stored in the keyring.") {
		t.Errorf("the screen:\n%s", h.screen())
	}
}

func TestTheKeyFieldsKeys(t *testing.T) {
	fake := apptest.NewFake(nil)
	h := newHarness(t, fake, 80, 24)
	h.press("s", "end", "up", "enter")
	h.typeText("q s") // q types, the space is left out
	h.send(tea.PasteMsg{Content: "pasted\n"})
	if string(h.m.keyField) != "qspasted" {
		t.Errorf("field %q", string(h.m.keyField))
	}
	h.press("backspace")
	if string(h.m.keyField) != "qspaste" {
		t.Errorf("field %q after backspace", string(h.m.keyField))
	}
	h.press("ctrl+u")
	if len(h.m.keyField) != 0 {
		t.Errorf("field %q after Ctrl+U", string(h.m.keyField))
	}
	h.typeText("abc")
	h.press("esc")
	if h.m.mode != modeSettings || len(h.m.keyField) != 0 || fake.Key() != "" {
		t.Errorf("mode %d, field %q, key %q after Esc", h.m.mode, string(h.m.keyField), fake.Key())
	}
	h.press("enter")
	h.typeText(strings.Repeat("k", maxKeyField+10))
	if len(h.m.keyField) != maxKeyField {
		t.Errorf("the field took %d characters", len(h.m.keyField))
	}
	h.press("esc", "esc")
	if h.m.mode != modeList {
		t.Errorf("mode %d", h.m.mode)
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
	h := newHarness(t, fake, 80, 24)
	h.press("s", "end", "up", "up")
	if !strings.Contains(h.screen(), "cannot be read") {
		t.Errorf("the key's row does not say it cannot be read:\n%s", h.screen())
	}
	h.press("enter")
	h.typeText("sk-ant-x")
	h.press("enter")
	errtest.Route(t, h.m.lastErr, "TestAKeyringThatFails.func1.ReportUnreadable") // asked again after the failure
	if !strings.Contains(h.screen(), "No language model is chosen") {
		t.Errorf("the failure is not said:\n%s", h.screen())
	}
}
