package gui

import (
	"strings"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
)

// The widths of the details pane beside the list (docs/SPEC.md §16.1): its first, its least, and
// the least that the sash leaves to the list.
const (
	detailsWidth    = 340.0
	detailsMinWidth = 280.0
	listMinWidth    = 360.0
)

// buildDetails builds the details of the selected program beside the list; nil when none is
// selected or it is no longer in the list.
func (s *softState) buildDetails(bc m.BuildContext) m.Widget {
	var p *listed
	for i := range s.programs {
		if s.programs[i].Name == s.selected {
			p = &s.programs[i]
		}
	}
	if p == nil {
		return nil
	}
	t := m.ThemeOf(bc)
	now := s.Widget().opts.Now()
	label := func(text string) m.Widget {
		return m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 12, 0, 0),
			m.NewText(text, m.TextOpts{Style: t.TextTheme.LabelMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})}))
	}
	value := func(text string) m.Widget {
		return m.NewText(text, m.TextOpts{Style: t.TextTheme.BodyMedium})
	}
	state := app.ProgramStateWords(p.Program)
	if state == "" {
		state = "not checked yet"
	}
	file := safe(p.Path)
	if p.Missing {
		file += " (missing: Update installs it again)"
	}
	rows := []m.Widget{
		m.NewRow([]m.Widget{
			programIcon(bc, *p, 48),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewExpanded(m.NewText(title(*p), m.TextOpts{Style: t.TextTheme.TitleLarge, MaxLines: m.Some(2), Overflow: m.TextOverflowEllipsis})),
			m.NewIconButton(func() { s.SetState(func() { s.selected = "" }) }, m.NewIcon(m.Icons.Close()), m.IconButtonOpts{Tooltip: "Close the details"}),
		}),
		label("State"), value(safe(state)),
		label("Version"), value(safe(p.Version) + " (asked for: " + safe(p.Query) + ")"),
		label("Package"), value(safe(p.Package)),
		label("Module"), value(safe(p.Module)),
		label("Built with"), value(safe(p.Toolchain)),
		label("File"), value(file),
		label("Installed"), value(app.WhenWords(p.InstalledAt, now)),
		label("Updated"), value(app.WhenWords(p.UpdatedAt, now)),
		label("Checked"), value(app.WhenWords(p.CheckedAt, now)),
	}
	if names := app.RequiredPrograms(p.Requires); len(names) > 0 {
		rows = append(rows, label("Requires"), value(safe(strings.Join(names, ", "))))
	}
	switch {
	case p.Desktop != nil:
		rows = append(rows, label("Menu entry"), value(safe(p.Desktop.Name)+" ("+safe(p.Desktop.ID)+")"))
		if p.Desktop.Comment != "" {
			rows = append(rows, value(safe(p.Desktop.Comment)))
		}
	case p.NoDesktop:
		rows = append(rows, label("Menu entry"), value("none: installed without one"))
	default:
		rows = append(rows, label("Menu entry"), value("none: the module names no desktop application"))
	}
	if len(p.Files) > 0 {
		rows = append(rows, label("Files Soft wrote for the menu"))
		for _, f := range p.Files {
			rows = append(rows, m.NewText(safe(f), m.TextOpts{Style: t.TextTheme.BodySmall}))
		}
	}
	rows = append(rows, s.buildReports(bc, *p)...)
	return m.NewSingleChildScrollView(m.NewPadding(m.NewEdgeInsetsAll(16),
		m.NewColumn(rows, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})))
}

// title is how a program is called in the window: its menu name, else its name.
func title(p listed) string {
	if p.Desktop != nil && p.Desktop.Name != "" {
		return safe(p.Desktop.Name)
	}
	return safe(p.Name)
}
