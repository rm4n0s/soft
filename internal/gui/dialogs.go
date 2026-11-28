package gui

import (
	"context"
	"github.com/rm4n0s/soft/internal/app"
	"strings"

	m "github.com/rm4n0s/glutter/material"
)

// installRequest is what the install dialog asks for.
type installRequest struct {
	args      []string
	noDesktop bool
}

// installDialog asks what to install: <package>[@<version>], several with spaces, and whether
// without a menu entry. For a phone it has no switch.
type installDialog struct {
	m.StatefulWidget
	// phone names the phone an install on a phone is for; empty for this computer.
	phone string
}

// newInstallDialog returns the install dialog, of the phone named, or of this computer for "".
func newInstallDialog(phone string) *installDialog {
	return &installDialog{StatefulWidget: m.NewStatefulWidgetBase(), phone: phone}
}

// CreateState makes the state of the dialog.
func (d *installDialog) CreateState() m.State { return &installDialogState{} }

// installDialogState is the state of the install dialog.
type installDialogState struct {
	m.StateOf[*installDialog]
	controller *m.TextEditingController
	noDesktop  bool
}

// InitState makes the controller of the field.
func (s *installDialogState) InitState() {
	s.controller = m.NewTextEditingController()
	s.controller.AddListener(func() { s.SetState(func() {}) }) // the Install button follows the text
}

// Dispose disposes the controller.
func (s *installDialogState) Dispose() { s.controller.Dispose() }

// submit closes the dialog with what was typed, when it is something.
func (s *installDialogState) submit(bc m.BuildContext) {
	args := strings.Fields(s.controller.Text())
	if len(args) == 0 {
		return
	}
	m.NavigatorPop(bc, installRequest{args: args, noDesktop: s.noDesktop})
}

// Build builds the dialog.
func (s *installDialogState) Build(bc m.BuildContext) m.Widget {
	var install func()
	if len(strings.Fields(s.controller.Text())) > 0 {
		install = func() { s.submit(bc) }
	}
	phone := s.Widget().phone
	title, helper := "Install", "<package>[@<version>]; several with spaces"
	if phone != "" {
		title, helper = "Install on "+phone, "An application whose soft.toml lists android; several with spaces"
	}
	decoration := m.NewInputDecoration(m.InputDecorationOpts{
		LabelText:  m.Some("Package"),
		HintText:   m.Some("github.com/someone/app/cmd/app@latest"),
		HelperText: m.Some(helper),
	})
	fields := []m.Widget{
		m.NewTextField(m.TextFieldOpts{
			Controller:  s.controller,
			Autofocus:   true,
			Decoration:  &decoration,
			OnSubmitted: func(string) { s.submit(bc) },
		}),
	}
	if phone == "" {
		fields = append(fields, m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
			m.NewSwitchListTile(s.noDesktop, func(v bool) { s.SetState(func() { s.noDesktop = v }) }, m.SwitchListTileOpts{
				Title:          m.NewText("Without a menu entry"),
				Subtitle:       m.NewText("Install the program only, as go install does"),
				ContentPadding: m.NewEdgeInsetsAll(0),
			}))
	}
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title:   m.NewText(title),
		Content: m.NewSizedBox(m.NewColumn(fields, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin}), m.SizedBoxOpts{Width: m.Some(460.0)}),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc) }, m.NewText("Cancel")),
			m.NewFilledButton(install, m.NewText("Install")),
		},
	})
}

// removeDialog asks whether to remove a program.
func removeDialog(bc m.BuildContext, title, name string) m.Widget {
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title:   m.NewText("Remove " + title + "?"),
		Content: m.NewText("The program " + name + ", its menu entry and its icons are removed."),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc, false) }, m.NewText("Cancel")),
			m.NewFilledButton(func() { m.NavigatorPop(bc, true) }, m.NewText("Remove")),
		},
	})
}

// failureDialog shows the sentence of a failure, and the whole output behind Details.
type failureDialog struct {
	m.StatefulWidget
	title, sentence string
	output          []string
	// text is what Copy puts on the clipboard; copyText does it.
	text     string
	copyText func(text string, done func(ok bool))
}

// CreateState makes the state of the dialog.
func (d *failureDialog) CreateState() m.State { return &failureDialogState{} }

// failureDialogState is the state of the failure dialog: whether the details are open.
type failureDialogState struct {
	m.StateOf[*failureDialog]
	details bool
	// copied says that Copy put the text on the clipboard.
	copied bool
}

// Build builds the dialog.
func (s *failureDialogState) Build(bc m.BuildContext) m.Widget {
	d := s.Widget()
	t := m.ThemeOf(bc)
	content := []m.Widget{m.NewText(d.sentence)}
	if s.details {
		lines := make([]m.Widget, 0, len(d.output))
		for _, l := range d.output {
			lines = append(lines, m.NewText(l, m.TextOpts{Style: t.TextTheme.BodySmall}))
		}
		content = append(content, m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(12.0)}),
			m.NewContainer(m.NewSingleChildScrollView(m.NewColumn(lines, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart}), m.SingleChildScrollViewOpts{Reverse: true}),
				m.ContainerOpts{
					Height:     m.Some(180.0),
					Padding:    m.NewEdgeInsetsAll(8),
					Decoration: m.NewBoxDecoration(m.BoxDecorationOpts{Color: m.Some(t.ColorScheme.SurfaceContainer()), BorderRadius: m.NewBorderRadiusCircular(8)}),
				}))
	}
	label := "Details"
	if s.details {
		label = "Hide details"
	}
	copyLabel, copyIcon := "Copy", m.Icons.ContentCopy()
	if s.copied {
		copyLabel, copyIcon = "Copied", m.Icons.Check()
	}
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title: m.NewText(d.title + " failed"),
		Content: m.NewSizedBox(m.NewColumn(content, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin, CrossAxisAlignment: m.CrossAxisAlignmentStretch}),
			m.SizedBoxOpts{Width: m.Some(520.0)}),
		Actions: []m.Widget{
			m.NewTextButtonIcon(func() {
				d.copyText(d.text, func(ok bool) {
					if ok && s.Mounted() {
						s.SetState(func() { s.copied = true })
					}
				})
			}, m.NewText(copyLabel), m.TextButtonIconOpts{Icon: m.NewIcon(copyIcon)}),
			m.NewTextButton(func() { s.SetState(func() { s.details = !s.details }) }, m.NewText(label)),
			m.NewFilledButton(func() { m.NavigatorPop(bc) }, m.NewText("Close")),
		},
	})
}

// showFailure shows the failure of an operation in a dialog.
func (s *softState) showFailure(bc m.BuildContext, title string, err error, output []string) {
	sentence := strings.Join(failureLines(err), "\n")
	text := app.ErrorText(err, output)
	m.ShowDialog[any](bc, func(bc m.BuildContext) m.Widget {
		return &failureDialog{StatefulWidget: m.NewStatefulWidgetBase(), title: title, sentence: sentence, output: output, text: text, copyText: s.copyText}
	})
}

// askInstall opens the install dialog and installs what it asks for.
func (s *softState) askInstall(bc m.BuildContext) {
	result := m.ShowDialog[any](bc, func(bc m.BuildContext) m.Widget { return newInstallDialog("") })
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			if req, ok := v.(installRequest); ok {
				s.post(func() { s.install(bc, req.args, req.noDesktop) })
			}
		case <-ctx.Done():
		}
	})
}

// askRemove asks whether to remove a program, and removes it.
func (s *softState) askRemove(bc m.BuildContext, p listed) {
	title := safe(p.Name)
	if p.Desktop != nil && p.Desktop.Name != "" {
		title = safe(p.Desktop.Name)
	}
	result := m.ShowDialog[any](bc, func(bc m.BuildContext) m.Widget { return removeDialog(bc, title, safe(p.Name)) })
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			if yes, _ := v.(bool); yes {
				s.post(func() { s.remove(bc, p.Name) })
			}
		case <-ctx.Done():
		}
	})
}

// post runs fn on the UI thread, from any goroutine, while the state is mounted.
func (s *softState) post(fn func()) {
	s.binding.Post(func() {
		if s.Mounted() {
			fn()
		}
	})
}
