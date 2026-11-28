package gui

import (
	"context"
	"strings"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// loadKeyStatus asks the keyring on a goroutine whether a key is stored.
func (s *softState) loadKeyStatus() {
	w := s.Widget()
	var stored bool
	s.GoErr(func(ctx context.Context) error {
		var err error
		stored, err = w.app.KeyStatus(ctx)
		return err
	}, func(err error) {
		s.SetState(func() {
			s.keyKnown, s.keyStored, s.keyFailure = true, stored, ""
			if err != nil {
				w.opts.Logger.Warn("the keyring cannot say whether a key is stored", "err", err)
				s.lastErr, s.keyFailure = err, app.Message(err)
			}
		})
	})
}

// saveKey stores the key typed into the field. The field is emptied first, so that the key is
// in no widget while it is stored, nor afterwards.
func (s *softState) saveKey(bc m.BuildContext) {
	key := strings.TrimSpace(s.keyController.Text())
	s.keyController.Clear()
	if key == "" {
		return
	}
	w := s.Widget()
	s.GoErr(func(ctx context.Context) error {
		return w.app.SetKey(ctx, key)
	}, func(err error) {
		s.lastErr = err
		if err != nil {
			w.opts.Logger.Error("the key cannot be stored", "err", err)
			s.snack(bc, app.Message(err))
		} else {
			s.snack(bc, "The key is stored in the keyring.")
		}
		s.loadKeyStatus()
	})
}

// removeKey removes the stored key.
func (s *softState) removeKey(bc m.BuildContext) {
	w := s.Widget()
	var removed bool
	s.GoErr(func(ctx context.Context) error {
		var err error
		removed, err = w.app.RemoveKey(ctx)
		return err
	}, func(err error) {
		s.lastErr = err
		switch {
		case err != nil:
			w.opts.Logger.Error("the key cannot be removed", "err", err)
			s.snack(bc, app.Message(err))
		case removed:
			s.snack(bc, "The key was removed from the keyring.")
		default:
			s.snack(bc, "No key was stored in the keyring.")
		}
		s.loadKeyStatus()
	})
}

// buildLanguageModel builds the Language model group of Settings: the model, and the key with
// whether one is stored.
func (s *softState) buildLanguageModel(bc m.BuildContext) []m.Widget {
	t := m.ThemeOf(bc)
	muted := t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	_, explanation := app.SettingText(settings.LLMModel) // the group's title is the label
	def, _ := settings.Lookup(settings.LLMModel)
	current := s.settings.String(settings.LLMModel)
	rows := []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 4, 24, 0), m.NewText(explanation, m.TextOpts{Style: muted})),
	}
	for _, c := range def.Choices {
		rows = append(rows, m.NewRadioListTile(c, m.RadioListTileOpts[string]{
			GroupValue: m.Some(current),
			OnChanged: func(v m.Opt[string]) {
				if choice, ok := v.Get(); ok && choice != current {
					s.set(bc, settings.LLMModel, choice)
				}
			},
			Title:          m.NewText(capitalized(app.ChoiceWords(c))),
			Subtitle:       m.NewText(app.ModelText(c)),
			ContentPadding: m.NewEdgeInsetsSymmetric(0, 24),
		}))
	}
	status := "…"
	switch {
	case s.keyFailure != "":
		status = s.keyFailure
	case s.keyKnown && s.keyStored:
		status = "A key is stored in the keyring."
	case s.keyKnown:
		status = "No key is stored. Paste one from console.anthropic.com and save it."
	}
	var save, remove func()
	if strings.TrimSpace(s.keyController.Text()) != "" {
		save = func() { s.saveKey(bc) }
	}
	if s.keyStored {
		remove = func() { s.removeKey(bc) }
	}
	decoration := m.NewInputDecoration(m.InputDecorationOpts{
		LabelText:  m.Some("Paste the key"),
		HelperText: m.Some("Kept in the desktop's keyring and never shown."),
	})
	rows = append(rows,
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 16, 24, 0), m.NewColumn([]m.Widget{
			m.NewText("Claude API key", m.TextOpts{Style: t.TextTheme.BodyLarge}),
			m.NewText(status, m.TextOpts{Style: muted}),
		}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 12, 24, 8), m.NewRow([]m.Widget{
			m.NewExpanded(m.NewTextField(m.TextFieldOpts{
				Controller:  s.keyController,
				ObscureText: true,
				Decoration:  &decoration,
				OnSubmitted: func(string) { s.saveKey(bc) },
			})),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewFilledButton(save, m.NewText("Save")),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
			m.NewTextButton(remove, m.NewText("Remove")),
		}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})),
	)
	return rows
}
