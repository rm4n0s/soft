package gui

import (
	"strconv"
	"time"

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

// buildPrograms builds the Programs page: its title and bar, the list (or what stands for it)
// with the details of the selected program beside it, and the running operation.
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
			return s.programRow(bc, s.programs[i])
		}, m.ListViewOpts{ItemCount: m.Some(len(s.programs)), Padding: m.NewEdgeInsetsSymmetric(8, 0)})
		if details := s.buildDetails(bc); details != nil {
			width := s.detailsWidth
			if width == 0 {
				width = detailsWidth
			}
			content = &splitView{
				left: content, right: details, fixedRight: true,
				width: width, initial: detailsWidth, minFixed: detailsMinWidth, minOther: listMinWidth,
				onWidth: func(w float64) { s.SetState(func() { s.detailsWidth = w }) },
			}
		}
	}
	header := []m.Widget{m.NewText("Programs", m.TextOpts{Style: t.TextTheme.HeadlineSmall})}
	if s.loaded {
		header = append(header, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewText(counts(s.programs), m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})}))
	}
	children := []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 20, 24, 0), m.NewRow(header, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentBaseline, TextBaseline: m.TextBaselineAlphabetic})),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 12, 24, 4), s.buildBar(bc)),
	}
	if newer := s.softNewer(); newer != "" {
		children = append(children, m.NewPadding(m.NewEdgeInsetsFromLTRB(16, 8, 16, 0), m.NewMaterialBanner(
			m.NewText("A new Soft is available: "+safe(newer)+". Soft's programs run it from their next start."),
			[]m.Widget{m.NewFilledButtonTonal(s.idle(func() { s.updateSoft(bc) }), m.NewText("Update Soft"))},
			m.MaterialBannerOpts{Leading: m.NewIcon(m.Icons.SystemUpdate())},
		)))
	}
	children = append(children, m.NewExpanded(content))
	if s.op != nil {
		children = append(children, s.buildProgress(bc))
	}
	return m.NewColumn(children, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// idle returns f while no operation runs, and nil (a disabled button) while one does.
func (s *softState) idle(f func()) func() {
	if s.op != nil {
		return nil
	}
	return f
}

// buildBar builds the bar above the list: Install…, Check for updates and Update all.
func (s *softState) buildBar(bc m.BuildContext) m.Widget {
	outdated := false
	for _, p := range s.programs {
		st := app.ProgramState(p.Program)
		outdated = outdated || st == app.Outdated || st == app.Missing
	}
	var checkFn, updateAllFn func()
	if len(s.programs) > 0 {
		checkFn = s.idle(func() { s.check(bc) })
	}
	if outdated {
		updateAllFn = s.idle(func() { s.update(bc, nil) })
	}
	return m.NewWrap([]m.Widget{
		m.NewFilledButtonIcon(s.idle(func() { s.askInstall(bc) }), m.NewText("Install…"), m.FilledButtonIconOpts{Icon: m.NewIcon(m.Icons.Add())}),
		m.NewOutlinedButtonIcon(checkFn, m.NewText("Check for updates"), m.OutlinedButtonIconOpts{Icon: m.NewIcon(m.Icons.Refresh())}),
		m.NewOutlinedButtonIcon(updateAllFn, m.NewText("Update all"), m.OutlinedButtonIconOpts{Icon: m.NewIcon(m.Icons.SystemUpdateAlt())}),
	}, m.WrapOpts{Spacing: 8, RunSpacing: 8})
}

// buildProgress builds the running operation: what runs and its stage, the output panel that
// can be opened, and Cancel.
func (s *softState) buildProgress(bc m.BuildContext) m.Widget {
	t := m.ThemeOf(bc)
	op := s.op
	text := op.title + "…"
	if op.stage.Stage != "" {
		text += "  " + safe(op.stage.Subject) + ": " + app.StageWords(op.stage.Stage)
	}
	outputLabel := "Show output"
	if s.outputOpen {
		outputLabel = "Hide output"
	}
	var cancel func()
	if op.ctx.Err() == nil {
		cancel = func() { op.cancel(); s.SetState(func() {}) }
	} else {
		text = "Cancelling: " + text
	}
	children := []m.Widget{
		m.NewLinearProgressIndicator(),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 8, 16, 8), m.NewRow([]m.Widget{
			m.NewExpanded(m.NewText(text, m.TextOpts{MaxLines: m.Some(1), Overflow: m.TextOverflowEllipsis})),
			m.NewTextButton(func() { s.SetState(func() { s.outputOpen = !s.outputOpen }) }, m.NewText(outputLabel)),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
			m.NewOutlinedButton(cancel, m.NewText("Cancel")),
		})),
	}
	if s.outputOpen {
		lines := op.output
		if len(lines) == 0 {
			lines = []string{"Nothing was printed yet."}
		}
		// Glutter: a selection in a reversed scroll view takes the wrong texts; the panel scrolls
		// forward and is moved to its last line after each frame instead (docs/GLUTTER-ISSUES.md).
		s.binding.Scheduler().AddPostFrameCallback(func(time.Duration) {
			if s.outputScroll.HasClients() {
				s.outputScroll.JumpTo(s.outputScroll.Position().MaxScrollExtent())
			}
		})
		children = append(children, m.NewContainer(
			m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
				return m.NewText(lines[i], m.TextOpts{Style: t.TextTheme.BodySmall})
			}, m.ListViewOpts{ItemCount: m.Some(len(lines)), Controller: s.outputScroll}),
			m.ContainerOpts{Height: m.Some(140.0), Padding: m.NewEdgeInsetsFromLTRB(24, 0, 24, 8)}))
	}
	return m.NewContainer(m.NewColumn(children, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin, CrossAxisAlignment: m.CrossAxisAlignmentStretch}),
		m.ContainerOpts{Color: m.Some(t.ColorScheme.SurfaceContainer())})
}

// stateBadge is the state of a program as a small coloured badge: an update to install, a file
// that is missing, or the others in a quiet colour.
func stateBadge(bc m.BuildContext, st app.State, words string) m.Widget {
	t := m.ThemeOf(bc)
	bg, fg := t.ColorScheme.SurfaceContainerHighest(), t.ColorScheme.OnSurfaceVariant()
	switch st {
	case app.Outdated:
		bg, fg = t.ColorScheme.PrimaryContainer(), t.ColorScheme.OnPrimaryContainer()
	case app.Missing:
		bg, fg = t.ColorScheme.ErrorContainer(), t.ColorScheme.OnErrorContainer()
	}
	return m.NewContainer(m.NewText(words, m.TextOpts{Style: t.TextTheme.LabelMedium.CopyWith(m.TextStyleOpts{Color: m.Some(fg)})}),
		m.ContainerOpts{
			Padding:    m.NewEdgeInsetsSymmetric(2, 8),
			Decoration: m.NewBoxDecoration(m.BoxDecorationOpts{Color: m.Some(bg), BorderRadius: m.NewBorderRadiusCircular(8)}),
		})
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

// programRow is a row of the list: the icon, the whole menu name, the program's name and version
// with the state as a coloured badge, and the buttons Update (when outdated or missing), Open and
// Remove. A tap selects it.
func (s *softState) programRow(bc m.BuildContext, p listed) m.Widget {
	t := m.ThemeOf(bc)
	subtitle := []m.Widget{m.NewText(safe(p.Name)+" · "+safe(p.Version), m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})})}
	trailing := []m.Widget{}
	st := app.ProgramState(p.Program)
	if words := app.ProgramStateWords(p.Program); words != "" {
		subtitle = append(subtitle, stateBadge(bc, st, safe(words)))
	}
	if st == app.Outdated || st == app.Missing {
		trailing = append(trailing, m.NewFilledButtonTonal(s.idle(func() { s.update(bc, []string{p.Name}) }), m.NewText("Update")))
	}
	trailing = append(trailing, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(4.0)}),
		m.NewIconButton(func() { s.open(bc, p.Name) }, m.NewIcon(m.Icons.OpenInNew()), m.IconButtonOpts{Tooltip: "Open " + title(p)}),
		m.NewIconButton(s.idle(func() { s.askRemove(bc, p) }), m.NewIcon(m.Icons.DeleteOutline()), m.IconButtonOpts{Tooltip: "Remove " + title(p)}))
	name := p.Name
	return m.NewListTile(m.ListTileOpts{
		Leading:        programIcon(bc, p, 40),
		Title:          m.NewText(title(p), m.TextOpts{MaxLines: m.Some(2), Overflow: m.TextOverflowEllipsis}),
		Subtitle:       m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 2, 0, 0), m.NewWrap(subtitle, m.WrapOpts{Spacing: 8, RunSpacing: 4, CrossAxisAlignment: m.WrapCrossAlignmentCenter})),
		Trailing:       m.NewRow(trailing, m.RowOpts{MainAxisSize: m.MainAxisSizeMin}),
		ContentPadding: m.NewEdgeInsetsFromLTRB(24, 0, 12, 0),
		Selected:       s.selected == name,
		OnTap: func() {
			s.SetState(func() {
				if s.selected == name {
					s.selected = ""
				} else {
					s.selected = name
				}
			})
			if s.selected == name {
				s.loadReports(name)
			}
		},
	})
}
