package gui

import (
	"context"
	"strings"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
)

// loadTokenStatus asks the keyring on a goroutine whether a GitHub token is stored.
func (s *softState) loadTokenStatus() {
	w := s.Widget()
	var stored bool
	s.GoErr(func(ctx context.Context) error {
		var err error
		stored, err = w.app.GitHubTokenStatus(ctx)
		return err
	}, func(err error) {
		s.SetState(func() {
			s.tokenKnown, s.tokenStored, s.tokenFailure = true, stored, ""
			if err != nil {
				w.opts.Logger.Warn("the keyring cannot say whether a GitHub token is stored", "err", err)
				s.lastErr, s.tokenFailure = err, app.Message(err)
			}
		})
	})
}

// saveToken stores the GitHub token typed into the field. The field is emptied first, so that
// the token is in no widget while it is stored, nor afterwards.
func (s *softState) saveToken(bc m.BuildContext) {
	token := strings.TrimSpace(s.tokenController.Text())
	s.tokenController.Clear()
	if token == "" {
		return
	}
	w := s.Widget()
	s.GoErr(func(ctx context.Context) error {
		return w.app.SetGitHubToken(ctx, token)
	}, func(err error) {
		s.lastErr = err
		if err != nil {
			w.opts.Logger.Error("the GitHub token cannot be stored", "err", err)
			s.snack(bc, app.Message(err))
		} else {
			s.snack(bc, "The GitHub token is stored in the keyring.")
		}
		s.loadTokenStatus()
	})
}

// removeToken removes the stored GitHub token.
func (s *softState) removeToken(bc m.BuildContext) {
	w := s.Widget()
	var removed bool
	s.GoErr(func(ctx context.Context) error {
		var err error
		removed, err = w.app.RemoveGitHubToken(ctx)
		return err
	}, func(err error) {
		s.lastErr = err
		switch {
		case err != nil:
			w.opts.Logger.Error("the GitHub token cannot be removed", "err", err)
			s.snack(bc, app.Message(err))
		case removed:
			s.snack(bc, "The GitHub token was removed from the keyring.")
		default:
			s.snack(bc, "No GitHub token was stored in the keyring.")
		}
		s.loadTokenStatus()
	})
}

// buildGitHub builds the GitHub group of Settings: whether a token is stored, a field that
// hides what is typed, Save and Remove.
func (s *softState) buildGitHub(bc m.BuildContext) []m.Widget {
	t := m.ThemeOf(bc)
	muted := t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	status := "…"
	switch {
	case s.tokenFailure != "":
		status = s.tokenFailure
	case s.tokenKnown && s.tokenStored:
		status = "A token is stored in the keyring: GitHub allows 30 searches a minute."
	case s.tokenKnown:
		status = "No token is stored: GitHub allows 10 searches a minute. A token needs no scope."
	}
	var save, remove func()
	if strings.TrimSpace(s.tokenController.Text()) != "" {
		save = func() { s.saveToken(bc) }
	}
	if s.tokenStored {
		remove = func() { s.removeToken(bc) }
	}
	decoration := m.NewInputDecoration(m.InputDecorationOpts{
		LabelText:  m.Some("Paste a GitHub token"),
		HelperText: m.Some("Optional. Kept in the desktop's keyring, sent to api.github.com only."),
	})
	return []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 4, 24, 0), m.NewColumn([]m.Widget{
			m.NewText("GitHub token", m.TextOpts{Style: t.TextTheme.BodyLarge}),
			m.NewText(status, m.TextOpts{Style: muted}),
		}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 12, 24, 8), m.NewRow([]m.Widget{
			m.NewExpanded(m.NewTextField(m.TextFieldOpts{
				Controller:  s.tokenController,
				ObscureText: true,
				Decoration:  &decoration,
				OnSubmitted: func(string) { s.saveToken(bc) },
			})),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewFilledButton(save, m.NewText("Save")),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
			m.NewTextButton(remove, m.NewText("Remove")),
		}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})),
	}
}
