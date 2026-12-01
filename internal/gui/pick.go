package gui

import (
	"context"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/store"
)

// tagPickCancelled is the error of a picking question that the end of its operation's context
// cancelled before it was answered.
const tagPickCancelled = "GUIPickCancelled"

// nothingPicked is what the window says when the picker was left with nothing picked.
const nothingPicked = "Nothing was picked, so nothing was installed."

// asks are the questions an operation's work can ask on the UI thread: whether to send (a review
// or about) and which programs of a module to install.
type asks struct {
	confirm app.Confirm
	pick    app.Pick
	// android asks before a build for a phone, ios before a build for an iOS device or
	// Simulator.
	android app.AndroidConfirm
	ios     app.IOSConfirm
}

// pickOn returns the Pick of the operation op: it shows the picker in a dialog on the UI thread
// and waits for the answer or the end of ctx.
func (s *softState) pickOn(bc m.BuildContext, op *operation) app.Pick {
	return func(ctx context.Context, q app.PickQuestion) ([]string, error) {
		answer := make(chan []string, 1) // room for the answer: the UI thread never waits
		s.post(func() { s.askPick(bc, op, q, answer) })
		select {
		case packages := <-answer:
			return packages, nil
		case <-ctx.Done():
			return nil, errors.NewErr(tagPickCancelled, ctx.Err())
		}
	}
}

// askPick shows the picker; Install answers with the ticked programs, Cancel or a tap beside the
// dialog with none, which installs nothing and is said as what the user chose.
func (s *softState) askPick(bc m.BuildContext, op *operation, q app.PickQuestion, answer chan<- []string) {
	result := showDialog(bc, func(bc m.BuildContext) m.Widget {
		return &pickDialog{StatefulWidget: m.NewStatefulWidgetBase(), q: q}
	})
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			packages, _ := v.([]string)
			s.post(func() {
				if len(packages) == 0 {
					op.declined = nothingPicked
				}
				answer <- packages
			})
		case <-ctx.Done():
		}
	})
}

// pickDialog asks which programs of a module to install: a checkbox for each, with its icon,
// name, id and comment, the applications first.
type pickDialog struct {
	m.StatefulWidget
	q app.PickQuestion
}

// CreateState makes the state of the dialog.
func (d *pickDialog) CreateState() m.State { return &pickDialogState{} }

// pickDialogState is the state of the picker: which choices are ticked.
type pickDialogState struct {
	m.StateOf[*pickDialog]
	ticked []bool
}

// InitState starts with nothing ticked.
func (s *pickDialogState) InitState() {
	s.ticked = make([]bool, len(s.Widget().q.Choices))
}

// pickRowHeight is the height of a row of the picker; the list shows pickRows at most and
// scrolls for more.
const (
	pickRowHeight = 72.0
	pickRows      = 5
)

// Build builds the dialog.
func (s *pickDialogState) Build(bc m.BuildContext) m.Widget {
	q := s.Widget().q
	t := m.ThemeOf(bc)
	var packages []string
	for i, c := range q.Choices {
		if s.ticked[i] {
			packages = append(packages, c.Package)
		}
	}
	var install func()
	if len(packages) > 0 {
		install = func() { m.NavigatorPop(bc, packages) }
	}
	list := m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
		c := q.Choices[i]
		return m.NewCheckboxListTile(m.Some(s.ticked[i]), func(v m.Opt[bool]) {
			s.SetState(func() { s.ticked[i] = v.Value() })
		}, m.CheckboxListTileOpts{
			Secondary:      programIcon(bc, choiceListed(c), 40),
			Title:          m.NewText(choiceTitle(c), m.TextOpts{MaxLines: m.Some(1), Overflow: m.TextOverflowEllipsis}),
			Subtitle:       m.NewText(choiceSubtitle(c), m.TextOpts{MaxLines: m.Some(2), Overflow: m.TextOverflowEllipsis}),
			ContentPadding: m.NewEdgeInsetsSymmetric(0, 8),
		})
	}, m.ListViewOpts{ItemCount: m.Some(len(q.Choices))})
	height := pickRowHeight * float64(min(len(q.Choices), pickRows))
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title: m.NewText("Install from " + safe(q.Module) + "?"),
		Content: m.NewSizedBox(m.NewColumn([]m.Widget{
			m.NewText(app.PickHeader(q), m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
			m.NewSizedBox(list, m.SizedBoxOpts{Height: m.Some(height)}),
		}, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin, CrossAxisAlignment: m.CrossAxisAlignmentStart}), m.SizedBoxOpts{Width: m.Some(520.0)}),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc, []string(nil)) }, m.NewText("Cancel")),
			m.NewFilledButton(install, m.NewText("Install")),
		},
	})
}

// choiceListed is a choice as a program of the list, for its icon: an application has a menu
// entry, so its placeholder is its first letter; a command-line program's is a terminal.
func choiceListed(c app.Choice) listed {
	l := listed{Program: app.Program{Program: store.Program{Name: c.Program}}}
	if c.App != "" {
		l.Desktop = &store.Desktop{ID: c.ID, Name: c.App, Comment: c.Comment, Terminal: c.Terminal}
	}
	if c.Icon.Data != nil {
		icon := c.Icon
		l.icon = &icon
	}
	return l
}

// choiceTitle is the name of a choice: its application's, else its program's.
func choiceTitle(c app.Choice) string {
	if c.App != "" {
		return safe(c.App)
	}
	return safe(c.Program)
}

// choiceSubtitle says what a choice is: an application's id and comment and the programs it
// requires, or that it is a command-line program, which opens in a terminal.
func choiceSubtitle(c app.Choice) string {
	if c.App == "" {
		return "A command-line program; Open runs it in a terminal."
	}
	text := safe(c.ID)
	if c.Comment != "" {
		text += " · " + safe(c.Comment)
	}
	if c.Terminal {
		text += " · runs in a terminal"
	}
	if words := app.RequiresWords(c.Requires); words != "" {
		text += " · " + words
	}
	return text
}

// open opens the program name on a goroutine: it is no operation, so it may run beside one. A
// snack bar says that it was opened; a failure is shown in a dialog.
func (s *softState) open(bc m.BuildContext, name string) {
	w := s.Widget()
	var opened app.Opened
	s.GoErr(func(ctx context.Context) error {
		var err error
		opened, err = w.app.Open(ctx, name)
		return err
	}, func(err error) {
		s.lastErr = err
		if err != nil {
			w.opts.Logger.Error("a program cannot be opened", "program", name, "err", err)
			s.showFailure(bc, "Opening "+safe(name), err, nil)
			return
		}
		s.snack(bc, capitalized(app.OpenWords(opened))+".")
	})
}
