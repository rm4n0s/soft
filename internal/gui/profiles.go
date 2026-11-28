package gui

import (
	"context"
	"strings"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
)

// profileRequest is what the profile dialog closes with: the login and a token (empty keeps the
// stored one, or adds none) on Save, or removeToken on "Remove the token".
type profileRequest struct {
	login, token string
	removeToken  bool
}

// loadProfiles reads the profiles of Discover on a goroutine (docs/SPEC.md §22.4).
func (s *softState) loadProfiles() {
	w := s.Widget()
	var list []app.Profile
	s.GoErr(func(ctx context.Context) error {
		var err error
		list, err = w.app.Profiles(ctx)
		return err
	}, func(err error) {
		s.SetState(func() {
			if err != nil {
				w.opts.Logger.Error("the profiles cannot be read", "err", err)
				s.lastErr, s.disc.profilesFailure = err, app.Message(err)
				return
			}
			s.disc.profiles, s.disc.profilesLoaded, s.disc.profilesFailure = list, true, ""
		})
	})
}

// askProfile opens the profile dialog: an added profile for an empty p.Login, else the edit of p.
func (s *softState) askProfile(bc m.BuildContext, p app.Profile) {
	result := showDialog(bc, func(bc m.BuildContext) m.Widget {
		return &profileDialog{StatefulWidget: m.NewStatefulWidgetBase(), profile: p}
	})
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			if req, ok := v.(profileRequest); ok {
				s.post(func() { s.saveProfile(bc, p, req) })
			}
		case <-ctx.Done():
		}
	})
}

// saveProfile adds the profile of req, or changes p as req says.
func (s *softState) saveProfile(bc m.BuildContext, p app.Profile, req profileRequest) {
	w := s.Widget()
	done := "The profile " + safe(req.login) + " was added."
	change := func(ctx context.Context) error { return w.app.AddProfile(ctx, req.login, req.token) }
	title := "Saving the profile"
	switch {
	case p.Login != "" && req.removeToken:
		title, done = "Removing the token", "The token of "+safe(p.Login)+" was removed."
		change = func(ctx context.Context) error {
			return w.app.EditProfile(ctx, p.Login, app.ProfileEdit{RemoveToken: true})
		}
	case p.Login != "":
		edit := app.ProfileEdit{Token: req.token}
		if req.login != p.Login {
			edit.Login = req.login
		}
		done = "The profile " + safe(p.Login) + " was changed."
		change = func(ctx context.Context) error { return w.app.EditProfile(ctx, p.Login, edit) }
	}
	s.changeProfiles(bc, title, done, change)
}

// askRemoveProfile asks whether to remove a profile, and removes it.
func (s *softState) askRemoveProfile(bc m.BuildContext, p app.Profile) {
	words := "Discover no longer lists the repositories of " + safe(p.Login) + "."
	if p.HasToken {
		words += " Its token is removed from the keyring."
	}
	result := showDialog(bc, func(bc m.BuildContext) m.Widget {
		return m.NewAlertDialog(m.AlertDialogOpts{
			Title:   m.NewText("Remove the profile " + safe(p.Login) + "?"),
			Content: m.NewSizedBox(m.NewText(words), m.SizedBoxOpts{Width: m.Some(420.0)}),
			Actions: []m.Widget{
				m.NewTextButton(func() { m.NavigatorPop(bc, false) }, m.NewText("Keep")),
				m.NewFilledButton(func() { m.NavigatorPop(bc, true) }, m.NewText("Remove")),
			},
		})
	})
	s.Go(func(ctx context.Context) {
		select {
		case v := <-result:
			if yes, _ := v.(bool); yes {
				s.post(func() {
					s.changeProfiles(bc, "Removing the profile", "The profile "+safe(p.Login)+" was removed.", func(ctx context.Context) error {
						return s.Widget().app.RemoveProfile(ctx, p.Login)
					})
				})
			}
		case <-ctx.Done():
		}
	})
}

// changeProfiles runs a change of the profiles on a goroutine, saying meanwhile that it runs (the
// keyring may ask for its password); then it says done, reads the profiles again and, when
// Discover shows the profiles' repositories, those too.
func (s *softState) changeProfiles(bc m.BuildContext, title, done string, change func(ctx context.Context) error) {
	w := s.Widget()
	s.SetState(func() { s.disc.saving = title })
	s.GoErr(change, func(err error) {
		s.SetState(func() { s.disc.saving = "" })
		s.lastErr = err
		if err != nil {
			w.opts.Logger.Error("the profiles cannot be changed", "err", err)
			s.showFailure(bc, title, err, nil)
			return
		}
		s.snack(bc, done)
		s.loadProfiles()
		if strings.TrimSpace(s.disc.field.Text()) == "" && !s.disc.all {
			s.search()
		}
	})
}

// buildProfiles is the row of the profiles on Discover: a chip for each (a key and "token" for
// one with a token; tapping it edits, its × removes) and "Add profile…", or why there is none;
// under it, a change of the profiles that runs, and what the tokens read.
func (s *softState) buildProfiles(bc m.BuildContext) m.Widget {
	t := m.ThemeOf(bc)
	muted := t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	d := &s.disc
	if d.profilesFailure != "" {
		return m.NewText(d.profilesFailure, m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.Error())})})
	}
	if !d.profilesLoaded {
		return m.NewSizedBox(nil)
	}
	chips := make([]m.Widget, 0, len(d.profiles)+2)
	if len(d.profiles) == 0 {
		chips = append(chips, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 8, 0, 0),
			m.NewText("No profile yet: add a GitHub user or organization to list its apps here.", m.TextOpts{Style: muted})))
	}
	for _, p := range d.profiles {
		chip := m.InputChipOpts{
			OnSelected: func(bool) { s.askProfile(s.home, p) },
			OnDeleted:  func() { s.askRemoveProfile(s.home, p) },
			DeleteIcon: m.NewIcon(m.Icons.Close(), m.IconOpts{Size: m.Some(18.0)}),
		}
		label := safe(p.Login)
		if p.HasToken {
			chip.Avatar = m.NewIcon(m.Icons.Key(), m.IconOpts{Size: m.Some(16.0)})
			label += " · token"
		}
		chips = append(chips, m.NewInputChip(m.NewText(label), chip))
	}
	chips = append(chips, m.NewActionChip(m.NewText("Add profile…"), m.ActionChipOpts{
		Avatar:    m.NewIcon(m.Icons.Add(), m.IconOpts{Size: m.Some(16.0)}),
		OnPressed: func() { s.askProfile(s.home, app.Profile{}) },
	}))
	rows := []m.Widget{m.NewWrap(chips, m.WrapOpts{Spacing: 8, RunSpacing: 4, CrossAxisAlignment: m.WrapCrossAlignmentCenter})}
	if d.saving != "" {
		rows = append(rows, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 6, 0, 0), m.NewRow([]m.Widget{
			m.NewSizedBox(m.NewCircularProgressIndicator(m.CircularProgressIndicatorOpts{StrokeWidth: m.Some(2.0)}), m.SizedBoxOpts{Width: m.Some(14.0), Height: m.Some(14.0)}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
			m.NewFlexible(m.NewText(d.saving+"… The keyring may ask for its password in a window of its own.", m.TextOpts{Style: muted})),
		})))
	}
	for _, f := range d.tokens {
		style := muted
		if f.Private == 0 {
			style = t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.Error())})
		}
		rows = append(rows, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 4, 0, 0), m.NewText(app.TokenFoundWords(f), m.TextOpts{Style: style})))
	}
	return m.NewColumn(rows, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart, MainAxisSize: m.MainAxisSizeMin})
}

// profileDialog asks for a profile's login and token; a profile with a token has "Remove the
// token", which removes it at once.
type profileDialog struct {
	m.StatefulWidget
	// profile is the edited profile; an empty login adds one.
	profile app.Profile
}

// CreateState makes the state of the dialog.
func (d *profileDialog) CreateState() m.State { return &profileDialogState{} }

// profileDialogState is the state of the profile dialog.
type profileDialogState struct {
	m.StateOf[*profileDialog]
	login, token *m.TextEditingController
}

// InitState makes the controllers of the fields, the login's with the edited profile's.
func (s *profileDialogState) InitState() {
	s.login = m.NewTextEditingController()
	s.login.SetText(s.Widget().profile.Login)
	s.login.AddListener(func() { s.SetState(func() {}) }) // the Save button follows the login
	s.token = m.NewTextEditingController()
}

// Dispose overwrites the token and disposes the controllers.
func (s *profileDialogState) Dispose() {
	s.token.SetText("")
	s.login.Dispose()
	s.token.Dispose()
}

// submit closes the dialog with the profile, when it has a login; the token's field is emptied
// first, so that no widget holds the token after Save.
func (s *profileDialogState) submit(bc m.BuildContext) {
	login := strings.TrimSpace(s.login.Text())
	if login == "" {
		return
	}
	token := strings.TrimSpace(s.token.Text())
	s.token.SetText("")
	m.NavigatorPop(bc, profileRequest{login: login, token: token})
}

// Build builds the dialog.
func (s *profileDialogState) Build(bc m.BuildContext) m.Widget {
	p := s.Widget().profile
	var save func()
	if strings.TrimSpace(s.login.Text()) != "" {
		save = func() { s.submit(bc) }
	}
	title, action, tokenHelper := "Add a profile", "Add", "Optional: Discover then lists the private repositories it can read too. It is kept in the keyring."
	if p.Login != "" {
		title, action = "Edit the profile "+safe(p.Login), "Save"
	}
	if p.HasToken {
		tokenHelper = "Empty keeps the stored token; a new one replaces it."
	}
	loginDecoration := m.NewInputDecoration(m.InputDecorationOpts{
		LabelText:  m.Some("GitHub user or organization"),
		HintText:   m.Some("someone"),
		HelperText: m.Some("Discover lists its repositories with the topic soft-app"),
	})
	tokenDecoration := m.NewInputDecoration(m.InputDecorationOpts{
		LabelText:      m.Some("Token"),
		HelperText:     m.Some(tokenHelper),
		HelperMaxLines: m.Some(2),
	})
	stored := "No token is stored: Discover lists its public repositories."
	if p.HasToken {
		stored = "A token is stored in the keyring (it is never shown)."
	}
	var fields []m.Widget
	if p.Login != "" {
		row := []m.Widget{
			m.NewIcon(m.Icons.Key(), m.IconOpts{Size: m.Some(18.0)}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
			m.NewExpanded(m.NewText(stored)),
		}
		if p.HasToken {
			row = append(row, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
				m.NewOutlinedButtonIcon(func() {
					s.token.SetText("")
					m.NavigatorPop(bc, profileRequest{login: p.Login, removeToken: true})
				}, m.NewText("Remove the token"), m.OutlinedButtonIconOpts{Icon: m.NewIcon(m.Icons.DeleteOutline())}))
		}
		fields = append(fields, m.NewRow(row), m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(12.0)}))
	}
	fields = append(fields,
		m.NewTextField(m.TextFieldOpts{Controller: s.login, Autofocus: true, Decoration: &loginDecoration, MaxLength: m.Some(39), OnSubmitted: func(string) { s.submit(bc) }}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
		m.NewTextField(m.TextFieldOpts{Controller: s.token, ObscureText: true, Decoration: &tokenDecoration, OnSubmitted: func(string) { s.submit(bc) }}),
	)
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title:   m.NewText(title),
		Content: m.NewSizedBox(m.NewColumn(fields, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin}), m.SizedBoxOpts{Width: m.Some(460.0)}),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc) }, m.NewText("Cancel")),
			m.NewFilledButton(save, m.NewText(action)),
		},
	})
}
