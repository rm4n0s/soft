package gui

import (
	"strconv"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// maxText is the most characters of a value from the list that a label shows.
const maxText = 200

// safe makes a value of the list safe to show.
func safe(s string) string {
	return sanitize.Display(s, maxText)
}

// buildPrograms builds the Programs page: its title and the list, or what stands for it.
func (s *softState) buildPrograms(bc m.BuildContext) m.Widget {
	t := m.ThemeOf(bc)
	var content m.Widget
	switch {
	case !s.loaded && s.failure != "":
		content = s.message(bc, m.Icons.ErrorOutline(), "The list cannot be read", s.failure)
	case !s.loaded:
		content = m.NewCenter(m.NewCircularProgressIndicator())
	case len(s.programs) == 0:
		content = s.message(bc, m.Icons.AppsOutlined(), "No programs yet",
			"Install a Go program with Install…, such as github.com/someone/app/cmd/app@latest.\n"+
				"Applications with a window get a menu entry with their logo.")
	default:
		content = m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
			return programRow(bc, s.programs[i])
		}, m.ListViewOpts{ItemCount: m.Some(len(s.programs)), Padding: m.NewEdgeInsetsSymmetric(8, 0)})
	}
	header := []m.Widget{m.NewText("Programs", m.TextOpts{Style: t.TextTheme.HeadlineSmall})}
	if s.loaded {
		header = append(header, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewText(counts(s.programs), m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})}))
	}
	return m.NewColumn([]m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 20, 24, 8), m.NewRow(header, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentBaseline, TextBaseline: m.TextBaselineAlphabetic})),
		m.NewExpanded(content),
	}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// counts says how many programs there are and how many can be updated.
func counts(programs []listed) string {
	updates := 0
	for _, p := range programs {
		if app.ProgramState(p.Program) == app.Outdated {
			updates++
		}
	}
	text := plural(len(programs), "program", "programs")
	if updates > 0 {
		text += ", " + plural(updates, "update available", "updates available")
	}
	return text
}

// plural says n things: "no programs", "1 program", "3 programs".
func plural(n int, one, many string) string {
	switch n {
	case 0:
		return "no " + many
	case 1:
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// message is a page-filling message: an icon, a title and a text.
func (s *softState) message(bc m.BuildContext, icon m.IconData, title, text string) m.Widget {
	t := m.ThemeOf(bc)
	return m.NewCenter(m.NewPadding(m.NewEdgeInsetsAll(32), m.NewColumn([]m.Widget{
		m.NewIcon(icon, m.IconOpts{Size: m.Some(48.0), Color: m.Some(t.ColorScheme.OnSurfaceVariant())}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(16.0)}),
		m.NewText(title, m.TextOpts{Style: t.TextTheme.TitleLarge, TextAlign: m.TextAlignCenter}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
		m.NewText(text, m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())}), TextAlign: m.TextAlignCenter}),
	}, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin})))
}

// programRow is a row of the list: the icon, the menu name and the program's name, the version
// and the state.
func programRow(bc m.BuildContext, p listed) m.Widget {
	t := m.ThemeOf(bc)
	title := safe(p.Name)
	if p.Desktop != nil && p.Desktop.Name != "" {
		title = safe(p.Desktop.Name)
	}
	subtitle := safe(p.Name) + " · " + safe(p.Version)
	var state m.Widget
	if words := app.ProgramStateWords(p.Program); words != "" {
		color := t.ColorScheme.OnSurfaceVariant()
		switch app.ProgramState(p.Program) {
		case app.Outdated:
			color = t.ColorScheme.Primary()
		case app.Missing:
			color = t.ColorScheme.Error()
		}
		state = m.NewText(safe(words), m.TextOpts{Style: t.TextTheme.LabelLarge.CopyWith(m.TextStyleOpts{Color: m.Some(color)})})
	}
	return m.NewListTile(m.ListTileOpts{
		Leading:        programIcon(bc, p, 40),
		Title:          m.NewText(title, m.TextOpts{MaxLines: m.Some(1), Overflow: m.TextOverflowEllipsis}),
		Subtitle:       m.NewText(subtitle, m.TextOpts{MaxLines: m.Some(1), Overflow: m.TextOverflowEllipsis}),
		Trailing:       state,
		ContentPadding: m.NewEdgeInsetsSymmetric(0, 24),
	})
}
