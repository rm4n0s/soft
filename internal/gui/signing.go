package gui

import (
	"context"

	"github.com/rm4n0s/glutter/desktop"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
)

// keyFileName is the name the export's file dialog starts with.
const keyFileName = "soft-android-key.pem"

// loadSigningStatus asks the keyring on a goroutine whether the Android signing key is stored.
func (s *softState) loadSigningStatus() {
	w := s.Widget()
	var stored bool
	s.GoErr(func(ctx context.Context) error {
		var err error
		stored, err = w.app.SigningKeyStatus(ctx)
		return err
	}, func(err error) {
		s.SetState(func() {
			s.signingKnown, s.signingStored, s.signingFailure = true, stored, ""
			if err != nil {
				w.opts.Logger.Warn("the keyring cannot say whether the signing key is stored", "err", err)
				s.lastErr, s.signingFailure = err, app.Message(err)
			}
		})
	})
}

// exportSigningKey asks where to write the signing key, with the desktop's file dialog, and
// writes it there. The key is never in a widget.
func (s *softState) exportSigningKey(bc m.BuildContext) {
	w := s.Widget()
	path := ""
	s.GoErr(func(ctx context.Context) error {
		res, err := desktop.SaveFile(ctx, bc, desktop.SaveFileOpts{Title: "Export the Android signing key", AcceptLabel: "Export", CurrentName: keyFileName})
		if err != nil || res.Cancelled || len(res.Paths) == 0 {
			return err
		}
		path = res.Paths[0]
		return w.app.ExportSigningKey(ctx, path)
	}, func(err error) {
		s.lastErr = err
		switch {
		case err != nil:
			w.opts.Logger.Error("the signing key cannot be exported", "err", err)
			s.showFailure(bc, "Exporting the signing key", err, nil)
		case path != "":
			s.snack(bc, "The Android signing key was written to "+safe(path)+". Keep it safe: whoever has it can sign updates of your apps.")
		}
	})
}

// importSigningKey asks for a file with the desktop's file dialog and stores the key it holds;
// a stored key is replaced only after a question that says what that costs.
func (s *softState) importSigningKey(bc m.BuildContext) {
	w := s.Widget()
	path := ""
	s.GoErr(func(ctx context.Context) error {
		res, err := desktop.OpenFiles(ctx, bc, desktop.OpenFilesOpts{Title: "Import an Android signing key", AcceptLabel: "Import",
			Filters: []desktop.FileFilter{{Name: "PEM files", Patterns: []string{"*.pem", "*.PEM"}}, {Name: "All files", Patterns: []string{"*"}}}})
		if err != nil || res.Cancelled || len(res.Paths) == 0 {
			return err
		}
		path = res.Paths[0]
		return nil
	}, func(err error) {
		s.lastErr = err
		switch {
		case err != nil:
			w.opts.Logger.Error("the file dialog failed", "err", err)
			s.showFailure(bc, "Importing a signing key", err, nil)
		case path == "":
		case s.signingStored:
			s.askReplaceKey(bc, path)
		default:
			s.storeSigningKey(bc, path, false)
		}
	})
}

// askReplaceKey asks whether to replace the stored signing key with the one of path.
func (s *softState) askReplaceKey(bc m.BuildContext, path string) {
	result := m.ShowDialog[any](bc, func(bc m.BuildContext) m.Widget {
		return m.NewAlertDialog(m.AlertDialogOpts{
			Title:   m.NewText("Replace the signing key?"),
			Content: m.NewSizedBox(m.NewText(app.ReplaceKeyWords), m.SizedBoxOpts{Width: m.Some(480.0)}),
			Actions: []m.Widget{
				m.NewTextButton(func() { m.NavigatorPop(bc, false) }, m.NewText("Keep the stored key")),
				m.NewFilledButton(func() { m.NavigatorPop(bc, true) }, m.NewText("Replace")),
			},
		})
	})
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			if yes, _ := v.(bool); yes {
				s.post(func() { s.storeSigningKey(bc, path, true) })
			}
		case <-ctx.Done():
		}
	})
}

// storeSigningKey stores the signing key of path in the keyring.
func (s *softState) storeSigningKey(bc m.BuildContext, path string, replace bool) {
	w := s.Widget()
	s.GoErr(func(ctx context.Context) error {
		return w.app.ImportSigningKey(ctx, path, replace)
	}, func(err error) {
		s.lastErr = err
		if err != nil {
			w.opts.Logger.Error("the signing key cannot be imported", "err", err)
			s.showFailure(bc, "Importing a signing key", err, nil)
		} else {
			s.snack(bc, "The Android signing key of "+safe(path)+" is stored in the keyring.")
		}
		s.loadSigningStatus()
	})
}

// buildAndroid builds the Android group of Settings: whether the signing key is stored, Export…
// and Import….
func (s *softState) buildAndroid(bc m.BuildContext) []m.Widget {
	t := m.ThemeOf(bc)
	muted := t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	status := "…"
	switch {
	case s.signingFailure != "":
		status = s.signingFailure
	case s.signingKnown && s.signingStored:
		status = "A signing key is stored in the keyring. Every app Soft installs on a phone is signed with it, and updates need the same key: export it and keep the file safe."
	case s.signingKnown:
		status = "No signing key is stored yet: Soft makes one at the first install on a phone."
	}
	var export func()
	if s.signingStored {
		export = func() { s.exportSigningKey(bc) }
	}
	return []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 4, 24, 0), m.NewColumn([]m.Widget{
			m.NewText("Android signing key", m.TextOpts{Style: t.TextTheme.BodyLarge}),
			m.NewText(status, m.TextOpts{Style: muted}),
		}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 12, 24, 8), m.NewRow([]m.Widget{
			m.NewOutlinedButtonIcon(export, m.NewText("Export…"), m.OutlinedButtonIconOpts{Icon: m.NewIcon(m.Icons.FileUpload())}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
			m.NewOutlinedButtonIcon(func() { s.importSigningKey(bc) }, m.NewText("Import…"), m.OutlinedButtonIconOpts{Icon: m.NewIcon(m.Icons.FileDownload())}),
		})),
	}
}
