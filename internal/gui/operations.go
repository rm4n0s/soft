package gui

import (
	"context"
	"strings"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
)

// maxOutput is the most lines of the Go command's output an operation keeps; older ones go.
const maxOutput = 2000

// operation is an install, a check, an update or a remove that the window started.
type operation struct {
	// noun names the kind of operation in a sentence: "An install".
	noun string
	// title says what runs: "Installing viewer@latest".
	title string
	// silent operations say nothing at their end but in the log (a check gsoft started by
	// itself); after is called at the end of one, on the UI thread, when it is not nil.
	silent bool
	after  func(err error)
	// stage is the last stage reported.
	stage app.Stage
	// output is what the Go command printed.
	output []string
	// ctx ends when the user cancels the operation.
	ctx    context.Context
	cancel context.CancelFunc
	// declined is what the window says when a question was answered no (a review or about not
	// sent, nothing picked), in place of the error that answer ends with; onDone, when set, runs on
	// the UI thread when the operation ended without an error.
	declined string
	onDone   func()
}

// addOutput keeps lines of output, dropping the oldest beyond maxOutput.
func (op *operation) addOutput(lines ...string) {
	op.output = append(op.output, lines...)
	if over := len(op.output) - maxOutput; over > 0 {
		op.output = append(op.output[:0], op.output[over:]...)
	}
}

// work is what an operation does: it reports progress, asks a review's or about's question or
// which programs of a module to install with ask, and returns the sentences of its results.
type work func(ctx context.Context, progress app.Progress, ask asks) ([]string, error)

// start runs w as the only operation, on a goroutine that State.GoErr starts (it hands the work
// over through errors.Async). Its progress comes back through SetState; at its end the results
// are shown in a snack bar, or the failure in a dialog, and the list is read again. It returns
// the operation, or nil when another one runs.
func (s *softState) start(bc m.BuildContext, noun, title string, w work) *operation {
	if s.op != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	op := &operation{noun: noun, title: title, ctx: ctx, cancel: cancel}
	s.SetState(func() { s.op, s.outputOpen = op, false })
	ask := asks{confirm: s.confirmOn(bc, op), pick: s.pickOn(bc, op), android: s.androidConfirmOn(bc, op), ios: s.iosConfirmOn(bc, op)}
	var lines []string
	s.GoErr(func(ctx context.Context) error {
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		defer context.AfterFunc(op.ctx, stop)() // Cancel ends the work
		progress := func(e app.Event) {
			s.SetState(func() {
				switch e := e.(type) {
				case app.Stage:
					op.stage = e
				case app.Output:
					op.addOutput(e.Line)
				}
			})
		}
		var err error
		lines, err = w(ctx, progress, ask)
		return err
	}, func(err error) {
		s.finish(bc, op, lines, err)
	})
	return op
}

// finish ends the operation op.
func (s *softState) finish(bc m.BuildContext, op *operation, lines []string, err error) {
	op.cancel()
	cancelled := op.ctx.Err() != nil && errors.Is(err, context.Canceled)
	s.SetState(func() {
		s.op = nil
		s.lastOutput = append(append(op.output[:len(op.output):len(op.output)], lines...), failureLines(err)...)
		s.lastErr = err
	})
	switch {
	case s.quitAfterOp:
		s.exit() // the user quit while it ran
		return
	case op.declined != "":
		s.snack(bc, op.declined)
	case op.silent:
		if err != nil && !cancelled {
			s.Widget().opts.Logger.Warn("a check that the settings started failed", "err", err)
		}
		if op.after != nil {
			op.after(err)
		}
	case cancelled:
		s.Widget().opts.Logger.Info("an operation was cancelled", "operation", op.title)
		s.snack(bc, strings.Join(append(lines, "Cancelled: "+strings.ToLower(op.title[:1])+op.title[1:]+"."), "\n"))
	case err != nil:
		s.Widget().opts.Logger.Error("an operation failed", "operation", op.title, "err", err)
		if len(lines) > 0 {
			s.snack(bc, strings.Join(lines, "\n"))
		}
		s.showFailure(bc, op.title, err, s.lastOutput)
	case op.onDone != nil:
		op.onDone()
	case len(lines) > 0:
		s.snack(bc, strings.Join(lines, "\n"))
	}
	s.load()
	s.loadPhoneApps() // an operation on a phone changed its list
}

// failureLines are the lines of the sentence of err, nil for no error.
func failureLines(err error) []string {
	if err == nil {
		return nil
	}
	return strings.Split(app.Message(err), "\n")
}

// snack shows a short message at the bottom of the window.
func (s *softState) snack(bc m.BuildContext, text string) {
	m.ScaffoldMessengerOf(bc).ShowSnackBar(m.NewSnackBar(m.NewText(text)))
}

// resultLines are the sentences of the results of an install or an update, and their warnings.
func resultLines[R any](results []R, words func(R) string, warnings func(R) []string) []string {
	var lines []string
	for _, r := range results {
		lines = append(lines, words(r))
		for _, w := range warnings(r) {
			lines = append(lines, app.WarningWords(w))
		}
	}
	return lines
}

// install installs the packages of args.
func (s *softState) install(bc m.BuildContext, args []string, noDesktop bool) {
	a := s.Widget().app
	// What the user typed is shown made safe, as everything else is.
	s.start(bc, "An install", "Installing "+safe(strings.Join(args, " ")), func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		results, err := a.Install(ctx, args, app.InstallOptions{NoDesktop: noDesktop, Pick: ask.pick}, progress)
		return resultLines(results, app.InstallWords, func(r app.InstallResult) []string { return r.Warnings }), err
	})
}

// check looks for updates of every program.
func (s *softState) check(bc m.BuildContext) {
	a := s.Widget().app
	s.start(bc, "A check", "Looking for updates", func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		results, err := a.Check(ctx, nil, progress)
		if results == nil && err != nil {
			return nil, err
		}
		return []string{capitalized(app.CheckWords(results)) + "."}, err
	})
}

// update updates the programs named, or every program for none.
func (s *softState) update(bc m.BuildContext, names []string) {
	a := s.Widget().app
	title := "Updating every program"
	if len(names) > 0 {
		title = "Updating " + strings.Join(names, " ")
	}
	s.start(bc, "An update", title, func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		results, err := a.Update(ctx, names, progress)
		return resultLines(results, app.UpdateWords, func(r app.UpdateResult) []string { return r.Warnings }), err
	})
}

// updateSoft updates Soft's own programs (docs/SPEC.md §12.8); the Programs page shows the
// update.
func (s *softState) updateSoft(bc m.BuildContext) {
	a := s.Widget().app
	s.SetState(func() { s.page = pagePrograms })
	s.start(bc, "An update", "Updating Soft", func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		results, err := a.UpdateSoft(ctx, progress)
		lines := resultLines(results, app.UpdateWords, func(r app.UpdateResult) []string { return r.Warnings })
		if words := app.SoftUpdatedWords(results); words != "" {
			lines = append(lines, words)
		}
		return lines, err
	})
}

// remove removes the program name.
func (s *softState) remove(bc m.BuildContext, name string) {
	a := s.Widget().app
	s.start(bc, "A removal", "Removing "+name, func(ctx context.Context, progress app.Progress, _ asks) ([]string, error) {
		removed, err := a.Remove(ctx, []string{name}, progress)
		var lines []string
		for _, n := range removed {
			lines = append(lines, app.RemoveWords(n))
		}
		return lines, err
	})
}

// capitalized returns s with its first letter in upper case.
func capitalized(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
