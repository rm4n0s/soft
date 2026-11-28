package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// profilesState is the state of the profiles of Discover (docs/SPEC.md §22.4): the list Discover
// shows above its results, and the Profiles page that changes it.
type profilesState struct {
	// list is the profiles as last read; loaded says that they were read, failure why not.
	list    []app.Profile
	loaded  bool
	failure string
	// selected is the selected profile on the page.
	selected int
	// changed says that the profiles changed since Discover last listed their repositories.
	changed bool
	// form is the form of an added or edited profile, nil when none is open; removing is the
	// login the remove question is about.
	form     *profileForm
	removing string
}

// profileForm is the form of a profile: its login and a token (never drawn, overwritten when the
// form closes). A stored token is removed from the list, with t.
type profileForm struct {
	// editing is the login of the edited profile; empty when one is added.
	editing  string
	hasToken bool
	login    []rune
	token    []rune
	// focus is the field the keys type into: 0 the login, 1 the token.
	focus int
}

// profilesMsg is the profiles, read by loadProfiles.
type profilesMsg struct {
	list []app.Profile
	err  error
}

// profileDoneMsg is the end of a change of the profiles; done says what was done.
type profileDoneMsg struct {
	done string
	err  error
}

// loadProfiles returns the command that reads the profiles.
func (m *Model) loadProfiles() tea.Cmd {
	var list []app.Profile
	run := errors.Async(func() error {
		var err error
		list, err = m.app.Profiles(m.ctx)
		return err
	})
	return func() tea.Msg {
		err := run()
		return profilesMsg{list: list, err: err}
	}
}

// receiveProfiles takes the profiles.
func (m *Model) receiveProfiles(msg profilesMsg) {
	p := &m.prof
	if msg.err != nil {
		m.lastErr, p.failure = msg.err, app.Message(msg.err)
		return
	}
	p.list, p.loaded, p.failure = msg.list, true, ""
	p.selected = min(p.selected, max(0, len(p.list)-1))
}

// openProfiles shows the Profiles page.
func (m *Model) openProfiles() tea.Cmd {
	m.mode = modeProfiles
	return m.loadProfiles()
}

// profilesKey handles a key on the Profiles page.
func (m *Model) profilesKey(k string) tea.Cmd {
	p := &m.prof
	switch k {
	case "esc":
		m.mode = modeDiscover
		if p.changed {
			p.changed = false
			if strings.TrimSpace(string(m.disc.field)) == "" && !m.disc.all {
				return m.runSearch()
			}
		}
	case "q":
		return m.quit()
	case "up", "k":
		p.selected = max(0, p.selected-1)
	case "down", "j":
		p.selected = min(max(0, len(p.list)-1), p.selected+1)
	case "a":
		p.form = &profileForm{}
		m.mode = modeProfileForm
	case "e", "enter":
		if pr, ok := m.selectedProfile(); ok {
			p.form = &profileForm{editing: pr.Login, hasToken: pr.HasToken, login: []rune(pr.Login)}
			m.mode = modeProfileForm
		}
	case "d":
		if pr, ok := m.selectedProfile(); ok {
			p.removing = pr.Login
			m.mode = modeProfileRemove
		}
	case "t":
		// The selected profile's token goes at once (docs/SPEC.md D47).
		if pr, ok := m.selectedProfile(); ok && pr.HasToken {
			login := pr.Login
			return m.changeProfiles("removed the token of "+login, func() error {
				return m.app.EditProfile(m.ctx, login, app.ProfileEdit{RemoveToken: true})
			})
		}
	}
	return nil
}

// selectedProfile is the selected profile; ok is false when there is none.
func (m *Model) selectedProfile() (app.Profile, bool) {
	if m.prof.selected < len(m.prof.list) {
		return m.prof.list[m.prof.selected], true
	}
	return app.Profile{}, false
}

// profileRemoveKey answers the question whether to remove a profile.
func (m *Model) profileRemoveKey(k string) tea.Cmd {
	m.mode = modeProfiles
	login := m.prof.removing
	m.prof.removing = ""
	if k != "y" {
		return nil
	}
	return m.changeProfiles("removed the profile "+login, func() error { return m.app.RemoveProfile(m.ctx, login) })
}

// profileFormKey handles a key in the profile form.
func (m *Model) profileFormKey(msg tea.KeyPressMsg) tea.Cmd {
	f := m.prof.form
	const fields = 2
	switch msg.String() {
	case "esc":
		m.closeProfileForm()
		return nil
	case "tab", "down":
		f.focus = (f.focus + 1) % fields
	case "shift+tab", "up":
		f.focus = (f.focus + fields - 1) % fields
	case "enter":
		return m.saveProfileForm()
	case "backspace":
		switch f.focus {
		case 0:
			if len(f.login) > 0 {
				f.login = f.login[:len(f.login)-1]
			}
		case 1:
			if len(f.token) > 0 {
				f.token[len(f.token)-1] = 0
				f.token = f.token[:len(f.token)-1]
			}
		}
	case "ctrl+u":
		switch f.focus {
		case 0:
			f.login = nil
		case 1:
			clear(f.token)
			f.token = nil
		}
	default:
		if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
			m.typeProfile(msg.Text)
		}
	}
	return nil
}

// typeProfile adds text to the field the form's focus is on: no space and nothing that is not
// printable.
func (m *Model) typeProfile(text string) {
	f := m.prof.form
	for _, r := range text {
		if r == ' ' || !isPrintable(r) {
			continue
		}
		switch {
		case f.focus == 0 && len(f.login) < 39:
			f.login = append(f.login, r)
		case f.focus == 1 && len(f.token) < maxKeyField:
			f.token = append(f.token, r)
		}
	}
}

// closeProfileForm closes the form, overwriting the token typed.
func (m *Model) closeProfileForm() {
	if f := m.prof.form; f != nil {
		clear(f.token)
	}
	m.prof.form = nil
	m.mode = modeProfiles
}

// saveProfileForm adds or changes the profile of the form.
func (m *Model) saveProfileForm() tea.Cmd {
	f := m.prof.form
	login, token := string(f.login), string(f.token)
	editing := f.editing
	m.closeProfileForm()
	if editing == "" {
		return m.changeProfiles("added the profile "+login, func() error { return m.app.AddProfile(m.ctx, login, token) })
	}
	edit := app.ProfileEdit{Token: token}
	if login != editing {
		edit.Login = login
	}
	return m.changeProfiles("changed the profile "+editing, func() error { return m.app.EditProfile(m.ctx, editing, edit) })
}

// changeProfiles returns the command that changes the profiles with change, away from the UI
// thread; done is what the page says when it worked.
func (m *Model) changeProfiles(done string, change func() error) tea.Cmd {
	run := errors.Async(change)
	return func() tea.Msg {
		return profileDoneMsg{done: done, err: run()}
	}
}

// receiveProfileDone takes the end of a change of the profiles.
func (m *Model) receiveProfileDone(msg profileDoneMsg) tea.Cmd {
	if msg.err != nil {
		m.fail(msg.err)
		return nil
	}
	m.prof.changed = true
	m.notice = []noticeLine{{text: strings.ToUpper(msg.done[:1]) + msg.done[1:] + "."}}
	return m.loadProfiles()
}

// profilesLine is the line of Discover that names the profiles, cut to width.
func (m *Model) profilesLine() string {
	p := &m.prof
	switch {
	case p.failure != "":
		return m.styles.failure.Render(cut(p.failure, m.width))
	case !p.loaded:
		return ""
	case len(p.list) == 0:
		return m.styles.dim.Render(cut("No profile: ctrl+p adds a GitHub user or organization to list its apps.", m.width))
	}
	names := make([]string, 0, len(p.list))
	for _, pr := range p.list {
		name := sanitize.Display(pr.Login, 40)
		if pr.HasToken {
			name += " (token)"
		}
		names = append(names, name)
	}
	return m.styles.dim.Render(cut("Profiles: "+strings.Join(names, ", ")+" · ctrl+p edits", m.width))
}

// profilesPage draws the Profiles page, its form or its remove question.
func (m *Model) profilesPage() string {
	p := &m.prof
	lines := []string{
		m.styles.title.Render("Profiles") + "  " + m.styles.dim.Render(cut("the GitHub users and organizations Discover lists", m.width-len("Profiles  "))),
		"",
	}
	var keys [][2]string
	switch m.mode {
	case modeProfileForm:
		lines, keys = append(lines, m.profileFormLines()...), [][2]string{{"tab", "next field"}, {"enter", "save"}, {"esc", "cancel"}}
	case modeProfileRemove:
		lines = append(lines, m.profileListLines()...)
		question := "Remove the profile " + sanitize.Display(p.removing, 40) + "?"
		if i := slices.IndexFunc(p.list, func(pr app.Profile) bool { return pr.Login == p.removing }); i >= 0 && p.list[i].HasToken {
			question = "Remove the profile " + sanitize.Display(p.removing, 40) + " and its token?"
		}
		lines = append(lines, "", cut(question, m.width))
		keys = [][2]string{{"y", "remove"}, {"n", "keep"}}
	default:
		lines = append(lines, m.profileListLines()...)
		keys = [][2]string{{"a", "add"}, {"e", "edit"}, {"d", "remove"}, {"esc", "back"}}
		if pr, ok := m.selectedProfile(); ok && pr.HasToken {
			keys = [][2]string{{"a", "add"}, {"e", "edit"}, {"t", "remove token"}, {"d", "remove"}, {"esc", "back"}}
		}
		if len(p.list) == 0 {
			keys = [][2]string{{"a", "add"}, {"esc", "back"}}
		}
		if m.failureShown() {
			keys = append(keys, [2]string{"y", "copy the error"})
		}
	}
	notice := m.pageNotice()
	room := m.height - footerLines - len(notice)
	for len(lines) < room {
		lines = append(lines, "")
	}
	lines = lines[:min(len(lines), room)]
	lines = append(lines, notice...)
	lines = append(lines, m.keys(keys))
	return strings.Join(lines, "\n")
}

// profileListLines are the profiles, the selected one marked.
func (m *Model) profileListLines() []string {
	p := &m.prof
	switch {
	case p.failure != "":
		var lines []string
		for _, l := range wrapLines(splitLines(p.failure), m.width) {
			lines = append(lines, m.styles.failure.Render(cut(l, m.width)))
		}
		return lines
	case !p.loaded:
		return []string{m.styles.dim.Render("Reading the profiles…")}
	case len(p.list) == 0:
		return wrapLines([]string{"No profile. a adds a GitHub user or organization: Discover then lists its repositories with the topic soft-app, and with a token its private ones too."}, m.width)
	}
	lines := make([]string, 0, len(p.list))
	for i, pr := range p.list {
		row := "  " + sanitize.Display(pr.Login, 40)
		if pr.HasToken {
			row += strings.Repeat(" ", max(1, 42-lenCells(row))) + m.styles.dim.Render("token: private repositories too")
		}
		if i == p.selected {
			text := cut("> "+sanitize.Display(pr.Login, 40), m.width)
			if pr.HasToken {
				text += strings.Repeat(" ", max(1, 42-lenCells(text))) + "token: private repositories too"
			}
			text = cut(text, m.width)
			row = m.styles.selected.Render(text + strings.Repeat(" ", max(0, m.width-lenCells(text))))
		}
		lines = append(lines, cut(row, m.width+40))
	}
	return lines
}

// profileFormLines draw the form: the login, the token as a dot for each character, and the
// switch that removes a stored token.
func (m *Model) profileFormLines() []string {
	f := m.prof.form
	heading := "Add a profile"
	if f.editing != "" {
		heading = "Edit the profile " + sanitize.Display(f.editing, 40)
	}
	mark := func(i int) string {
		if f.focus == i {
			return "> "
		}
		return "  "
	}
	cursor := func(i int) string {
		if f.focus == i {
			return "█"
		}
		return ""
	}
	tokenHint := "optional: lists the private repositories too; kept in the keyring"
	if f.hasToken {
		tokenHint = "empty keeps it; a new one replaces it; t on the list removes it"
	}
	lines := []string{
		m.styles.heading.Render(cut(heading, m.width)),
		"",
		cut(mark(0)+m.styles.key.Render("Login: ")+string(f.login)+cursor(0), m.width),
		m.styles.dim.Render(cut("    a GitHub user's or organization's login, such as rm4n0s", m.width)),
		cut(mark(1)+m.styles.key.Render("Token: ")+strings.Repeat("•", len(f.token))+cursor(1), m.width),
		m.styles.dim.Render(cut("    "+tokenHint, m.width)),
	}
	return lines
}

// failureShown says whether the page shows a failure that y copies.
func (m *Model) failureShown() bool {
	if m.lastErr == nil {
		return false
	}
	if slices.ContainsFunc(m.notice, func(n noticeLine) bool { return n.failure }) {
		return true
	}
	switch m.mode {
	case modeDiscover:
		return m.disc.failure != ""
	case modeProfiles:
		return m.prof.failure != ""
	case modeSettings:
		return m.settingsFailure != "" || m.keyFailure != "" || m.tokenFailure != ""
	}
	return false
}

// copyError puts the last failure on the clipboard, through the terminal (OSC 52), and says so
// (docs/SPEC.md D42). The failure stays on screen.
func (m *Model) copyError() tea.Cmd {
	text := app.ErrorText(m.lastErr, m.failedOutput)
	kept := slices.DeleteFunc(slices.Clone(m.notice), func(n noticeLine) bool { return !n.failure })
	m.notice = append(kept, noticeLine{text: "The error was copied to the clipboard."})
	return tea.SetClipboard(text)
}
