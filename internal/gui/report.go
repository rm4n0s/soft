package gui

import (
	"strconv"
	"strings"
	"time"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/services"
	"github.com/rm4n0s/soft/internal/app"
)

// The sizes of the report window (docs/SPEC.md §16.1, D44).
const (
	reportWindowWidth  = 960.0
	reportWindowHeight = 660.0
	// reportListWidth is the first width of the list of a report's parts.
	reportListWidth = 320.0
)

// reportSection is a block of a part of a report: a heading and its text, or a list.
type reportSection struct {
	heading string
	text    string
	items   []string
	// mono draws the text in a fixed-width font: a file and a line.
	mono bool
}

// reportPart is one entry of the list of a report: its title, the words under it, the severity
// of a finding ("" for the others), its blocks, and what Copy copies of it. Every text is made
// safe.
type reportPart struct {
	title, subtitle, severity string
	sections                  []reportSection
	copy                      string
}

// reportParts are the parts of a report, in the order of its list: for a review its summary, its
// findings and what was sent; for an about what the application is, its license and platforms,
// what it needs, its developer, its sources and what was sent.
func reportParts(r app.Report) []reportPart {
	t := app.ReportText
	var parts []reportPart
	add := func(title, subtitle string, sections ...reportSection) {
		lines := []string{title}
		for _, s := range sections {
			lines = append(lines, "")
			if s.heading != "" {
				lines = append(lines, s.heading+":")
			}
			if s.text != "" {
				lines = append(lines, s.text)
			}
			for _, i := range s.items {
				lines = append(lines, "  "+i)
			}
		}
		parts = append(parts, reportPart{title: title, subtitle: subtitle, sections: sections, copy: strings.Join(lines, "\n") + "\n"})
	}
	notKnown := func(s string) string {
		if s == "" {
			return "not known"
		}
		return t(s)
	}
	switch {
	case r.Review != nil:
		rv := r.Review
		add("Summary", capitalized(app.VerdictWords(rv.Verdict)), reportSection{text: t(rv.Summary)})
		for _, f := range rv.Findings {
			p := reportPart{title: t(f.Title), subtitle: app.FindingPlace(f), severity: t(f.Severity), copy: app.FindingCopyText(f)}
			if where := app.FindingPlace(f); where != "" {
				p.sections = append(p.sections, reportSection{heading: "Where", text: where, mono: true})
			}
			if f.What != "" {
				p.sections = append(p.sections, reportSection{heading: "What it is", text: t(f.What)})
			}
			if f.Fix != "" {
				p.sections = append(p.sections, reportSection{heading: "What to do", text: t(f.Fix)})
			}
			parts = append(parts, p)
		}
	case r.About != nil:
		a, d := r.About, r.About.Developer
		add("Summary", "What it is", reportSection{text: t(a.Summary)})
		add("License and platforms", notKnown(a.License), reportSection{heading: "License", text: notKnown(a.License)}, reportSection{heading: "Platforms", text: notKnown(a.Platforms)})
		add("Needs", "What it needs to run", reportSection{text: notKnown(a.Needs)})
		dev := []reportSection{
			{heading: "Name", text: notKnown(d.Name) + developerKind(d.Kind)},
			{heading: "Profile", text: notKnown(d.Profile)},
			{heading: "Activity", text: notKnown(d.Activity)},
		}
		if len(d.OtherProjects) > 0 {
			var projects []string
			for _, p := range d.OtherProjects {
				projects = append(projects, t(p))
			}
			dev = append(dev, reportSection{heading: "Other projects", items: projects})
		}
		add("Developer", notKnown(d.Name), dev...)
		var sources []string
		for _, s := range a.Sources {
			sources = append(sources, t(s))
		}
		if len(sources) == 0 {
			sources = []string{"none given"}
		}
		add("Sources", plural(len(a.Sources), "source", "sources"), reportSection{items: sources})
	}
	sent := app.SentLines(r.Sent)
	sections := []reportSection{{text: strings.Join(sent, "\n")}}
	if r.Review != nil {
		sections = append(sections, reportSection{heading: "Keep in mind", text: app.ReviewAdvice})
	}
	add("What was sent", plural(r.Sent.Files, "file", "files"), sections...)
	return parts
}

// developerKind says, after a developer's name, whether it is a person or an organization.
func developerKind(kind string) string {
	switch kind {
	case app.DeveloperPerson:
		return " (a person)"
	case app.DeveloperOrganization:
		return " (an organization)"
	}
	return ""
}

// reportKey names the window of a report: one window per report of a subject and kind.
func reportKey(r app.Report) string {
	return r.Kind + "|" + r.Program + "|" + r.Module
}

// reportWindow is an open report window.
type reportWindow struct {
	controller *m.RegularWindowController
	entry      *m.WindowEntry
}

// reportClosing removes a report window from the list of open ones when it is closed.
type reportClosing struct {
	m.RegularWindowControllerDelegateBase
	done func()
}

// OnWindowDestroyed forgets the window.
func (c reportClosing) OnWindowDestroyed() { c.done() }

// openReport shows a report in a window of its own (docs/SPEC.md §16.1, D44); a window of the
// same report that is open is brought back, showing the report given.
func (s *softState) openReport(r app.Report) {
	key := reportKey(r)
	if s.reportWindows == nil {
		s.reportWindows = map[string]*reportWindow{}
	}
	if w, ok := s.reportWindows[key]; ok {
		if s.reportShown[key].CreatedAt.Equal(r.CreatedAt) {
			w.controller.Activate()
			return
		}
		// A newer report of the same subject: its window is made anew.
		delete(s.reportWindows, key)
		w.controller.Destroy()
	}
	bc := s.Context()
	registry := m.WindowRegistryOf(bc)
	win := &reportWindow{}
	controller, err := m.NewRegularWindowController(bc, m.Size{Width: reportWindowWidth, Height: reportWindowHeight}, m.RegularWindowControllerOpts{
		Title: app.ReportTitle(r),
		Delegate: reportClosing{done: func() {
			if s.closingReports {
				return
			}
			registry.Unregister(win.entry)
			if s.reportWindows[key] == win {
				delete(s.reportWindows, key)
			}
		}},
	})
	if err != nil {
		s.Widget().opts.Logger.Error("the report window cannot be opened", "err", err)
		s.snack(s.home, "The report window cannot be opened.")
		return
	}
	if s.reportShown == nil {
		s.reportShown = map[string]app.Report{}
	}
	s.reportShown[key] = r
	win.controller = controller
	win.entry = m.NewWindowEntry(controller, func(m.BuildContext) m.Widget {
		return m.NewMaterialApp(m.MaterialAppOpts{
			Title:                      app.ReportTitle(s.reportShown[key]),
			Theme:                      theme(m.BrightnessLight),
			DarkTheme:                  theme(m.BrightnessDark),
			ThemeMode:                  s.themeMode(),
			DebugShowCheckedModeBanner: m.Some(false),
			Home:                       s.newReportView(s.reportShown[key]),
		})
	})
	s.reportWindows[key] = win
	registry.Register(win.entry)
}

// closeReports closes the report windows: they go with the app (docs/SPEC.md §16.1). Dispose
// runs while the tree is locked and a window that ends tells its widget, so they end after the
// frame.
func (s *softState) closeReports() {
	s.closingReports = true
	windows := s.reportWindows
	s.reportWindows = nil
	if len(windows) == 0 {
		return
	}
	s.binding.Scheduler().AddPostFrameCallback(func(time.Duration) {
		for _, w := range windows {
			w.controller.Destroy()
		}
	})
}

// newReportView is the page of a report window.
func (s *softState) newReportView(r app.Report) *reportView {
	opts := s.Widget().opts
	return &reportView{StatefulWidget: m.NewStatefulWidgetBase(m.WidgetOpts{Key: m.NewValueKey(reportKey(r) + "|" + r.CreatedAt.String())}),
		report: r, when: app.WhenWords(r.CreatedAt, opts.Now()), copyText: s.copyText}
}

// reportView is the page of a report window: the header with the verdict and Copy all, the
// filter of the findings, the list of the parts and the part selected.
type reportView struct {
	m.StatefulWidget
	report   app.Report
	when     string
	copyText func(text string, done func(ok bool))
}

// CreateState makes the state of the page.
func (v *reportView) CreateState() m.State { return &reportViewState{listWidth: reportListWidth} }

// reportViewState is the state of a report's page: the parts, the severity the list shows (""
// for all), the part selected, the width of the list, and what was just copied.
type reportViewState struct {
	m.StateOf[*reportView]
	parts     []reportPart
	filter    string
	selected  int
	listWidth float64
	copied    string
}

// InitState makes the parts of the report.
func (s *reportViewState) InitState() { s.parts = reportParts(s.Widget().report) }

// visible are the indexes of the parts the list shows: the findings of the filter's severity,
// and the parts that are no finding.
func (s *reportViewState) visible() []int {
	var out []int
	for i, p := range s.parts {
		if s.filter == "" || p.severity == "" || p.severity == s.filter {
			out = append(out, i)
		}
	}
	return out
}

// move selects the part delta places away in the list.
func (s *reportViewState) move(delta int) {
	visible := s.visible()
	at := 0
	for i, p := range visible {
		if p == s.selected {
			at = i
		}
	}
	at = max(0, min(len(visible)-1, at+delta))
	s.SetState(func() { s.selected, s.copied = visible[at], "" })
}

// copy puts text on the clipboard and marks what was copied.
func (s *reportViewState) copy(what, text string) {
	s.Widget().copyText(text, func(ok bool) {
		if ok && s.Mounted() {
			s.SetState(func() { s.copied = what })
		}
	})
}

// Build builds the page.
func (s *reportViewState) Build(bc m.BuildContext) m.Widget {
	v := s.Widget()
	t := m.ThemeOf(bc)
	muted := t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	copyAll, copyAllIcon := "Copy all", m.Icons.ContentCopy()
	if s.copied == "all" {
		copyAll, copyAllIcon = "Copied", m.Icons.Check()
	}
	headerLine := []m.Widget{m.NewText(app.ReportTitle(v.report), m.TextOpts{Style: t.TextTheme.TitleLarge})}
	if v.report.Review != nil {
		headerLine = append(headerLine, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}), verdictChip(bc, v.report.Review.Verdict))
	}
	header := m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 16, 16, 12), m.NewRow([]m.Widget{
		m.NewExpanded(m.NewColumn([]m.Widget{
			m.NewRow(headerLine, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentCenter}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(4.0)}),
			m.NewText("By "+app.ChoiceWords(v.report.Model)+", "+v.when+" · "+app.SentLines(v.report.Sent)[0], m.TextOpts{Style: muted}),
		}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})),
		m.NewFilledButtonTonalIcon(func() { s.copy("all", app.ReportCopyText(v.report, v.when)) }, m.NewText(copyAll),
			m.FilledButtonIconOpts{Icon: m.NewIcon(copyAllIcon)}),
	}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentCenter}))

	var list []m.Widget
	if filters := s.filterChips(bc); filters != nil {
		list = append(list, m.NewPadding(m.NewEdgeInsetsFromLTRB(12, 8, 12, 4), filters))
	}
	visible := s.visible()
	list = append(list, m.NewExpanded(m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
		return s.partTile(bc, visible[i])
	}, m.ListViewOpts{ItemCount: m.Some(len(visible)), Padding: m.NewEdgeInsetsSymmetric(4, 8)})))

	body := &splitView{
		left:    m.NewColumn(list, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch}),
		right:   s.partView(bc),
		width:   s.listWidth,
		initial: reportListWidth, minFixed: 220, minOther: 320,
		onWidth: func(w float64) { s.SetState(func() { s.listWidth = w }) },
	}
	page := m.NewColumn([]m.Widget{header, m.NewDivider(m.DividerOpts{Height: m.Some(1.0)}), m.NewExpanded(body)},
		m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
	return m.NewScaffold(m.ScaffoldOpts{Body: m.NewCallbackShortcuts([]m.CallbackShortcutEntry{
		{Activator: m.NewSingleActivator(services.LogicalKeyboardKeyArrowUp), Callback: func() { s.move(-1) }},
		{Activator: m.NewSingleActivator(services.LogicalKeyboardKeyArrowDown), Callback: func() { s.move(1) }},
	}, m.NewFocus(page, m.FocusOpts{Autofocus: true}))})
}

// filterChips are the chips that keep the list to the findings of a severity, with their counts;
// nil for a report without findings.
func (s *reportViewState) filterChips(bc m.BuildContext) m.Widget {
	counts := map[string]int{}
	total := 0
	for _, p := range s.parts {
		if p.severity != "" {
			counts[p.severity]++
			total++
		}
	}
	if total == 0 {
		return nil
	}
	chip := func(label, severity string) m.Widget {
		return m.NewFilterChip(m.NewText(label), m.FilterChipOpts{
			Selected:      s.filter == severity,
			ShowCheckmark: m.Some(false),
			OnSelected: func(bool) {
				s.SetState(func() {
					s.filter = severity
					if visible := s.visible(); len(visible) > 0 && !containsInt(visible, s.selected) {
						s.selected = visible[0]
					}
				})
			},
		})
	}
	chips := []m.Widget{chip("All "+strconv.Itoa(total), "")}
	for _, sev := range app.Severities() {
		if n := counts[sev]; n > 0 {
			chips = append(chips, chip(capitalized(sev)+" "+strconv.Itoa(n), sev))
		}
	}
	return m.NewWrap(chips, m.WrapOpts{Spacing: 6, RunSpacing: 6})
}

// containsInt says whether xs holds x.
func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// partTile is the entry of a part in the list: a severity badge for a finding, its title and the
// words under it.
func (s *reportViewState) partTile(bc m.BuildContext, i int) m.Widget {
	p := s.parts[i]
	t := m.ThemeOf(bc)
	var leading m.Widget
	if p.severity != "" {
		leading = severityBadge(bc, p.severity)
	}
	var subtitle m.Widget
	if p.subtitle != "" {
		subtitle = m.NewText(p.subtitle, m.TextOpts{MaxLines: m.Some(1), Overflow: m.TextOverflowEllipsis})
	}
	return m.NewListTile(m.ListTileOpts{
		Leading:           leading,
		Title:             m.NewText(p.title, m.TextOpts{MaxLines: m.Some(2), Overflow: m.TextOverflowEllipsis}),
		Subtitle:          subtitle,
		Selected:          i == s.selected,
		SelectedTileColor: m.Some(t.ColorScheme.SecondaryContainer()),
		SelectedColor:     m.Some(t.ColorScheme.OnSecondaryContainer()),
		Dense:             m.Some(true),
		Shape:             m.NewRoundedRectangleBorder(m.RoundedRectangleBorderOpts{BorderRadius: m.NewBorderRadiusCircular(12)}),
		OnTap:             func() { s.SetState(func() { s.selected, s.copied = i, "" }) },
	})
}

// partView is the part selected: its title, its blocks as selectable text, and Copy.
func (s *reportViewState) partView(bc m.BuildContext) m.Widget {
	t := m.ThemeOf(bc)
	if s.selected >= len(s.parts) {
		return m.NewSizedBox(nil)
	}
	p := s.parts[s.selected]
	copyLabel, copyIcon := "Copy", m.Icons.ContentCopy()
	if s.copied == "part" {
		copyLabel, copyIcon = "Copied", m.Icons.Check()
	}
	title := []m.Widget{}
	if p.severity != "" {
		title = append(title, severityBadge(bc, p.severity), m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(10.0)}))
	}
	title = append(title, m.NewExpanded(m.NewText(p.title, m.TextOpts{Style: t.TextTheme.TitleLarge})),
		m.NewTextButtonIcon(func() { s.copy("part", p.copy) }, m.NewText(copyLabel), m.TextButtonIconOpts{Icon: m.NewIcon(copyIcon)}))
	blocks := []m.Widget{m.NewRow(title, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentCenter})}
	for _, sec := range p.sections {
		var content []m.Widget
		if sec.heading != "" {
			content = append(content, m.NewText(sec.heading, m.TextOpts{Style: t.TextTheme.LabelLarge.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.Primary())})}),
				m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(4.0)}))
		}
		if sec.text != "" {
			style := t.TextTheme.BodyLarge
			if sec.mono {
				style = style.CopyWith(m.TextStyleOpts{FontFamily: "monospace"})
			}
			content = append(content, m.NewText(sec.text, m.TextOpts{Style: style}))
		}
		for _, item := range sec.items {
			content = append(content, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 2, 0, 2), m.NewText("•  "+item, m.TextOpts{Style: t.TextTheme.BodyLarge})))
		}
		blocks = append(blocks, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 18, 0, 0),
			m.NewColumn(content, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})))
	}
	return m.NewSelectionArea(m.NewSingleChildScrollView(m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 16, 24, 24),
		m.NewColumn(blocks, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch}))))
}

// verdictChip is the verdict of a review as a coloured chip with its icon.
func verdictChip(bc m.BuildContext, verdict string) m.Widget {
	t := m.ThemeOf(bc)
	bg, fg, icon := t.ColorScheme.PrimaryContainer(), t.ColorScheme.OnPrimaryContainer(), m.Icons.CheckCircle()
	switch verdict {
	case app.VerdictConcerns:
		bg, fg, icon = t.ColorScheme.TertiaryContainer(), t.ColorScheme.OnTertiaryContainer(), m.Icons.Warning()
	case app.VerdictDangerous:
		bg, fg, icon = t.ColorScheme.ErrorContainer(), t.ColorScheme.OnErrorContainer(), m.Icons.Dangerous()
	}
	return m.NewContainer(m.NewRow([]m.Widget{
		m.NewIcon(icon, m.IconOpts{Size: m.Some(16.0), Color: m.Some(fg)}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(6.0)}),
		m.NewText(capitalized(app.VerdictWords(verdict)), m.TextOpts{Style: t.TextTheme.LabelLarge.CopyWith(m.TextStyleOpts{Color: m.Some(fg)})}),
	}, m.RowOpts{MainAxisSize: m.MainAxisSizeMin}), m.ContainerOpts{
		Padding:    m.NewEdgeInsetsSymmetric(4, 10),
		Decoration: m.NewBoxDecoration(m.BoxDecorationOpts{Color: m.Some(bg), BorderRadius: m.NewBorderRadiusCircular(16)}),
	})
}

// severityBadge is the severity of a finding as a small coloured badge.
func severityBadge(bc m.BuildContext, severity string) m.Widget {
	t := m.ThemeOf(bc)
	bg, fg := severityColors(t, severity)
	return m.NewContainer(m.NewText(strings.ToUpper(severity), m.TextOpts{Style: t.TextTheme.LabelSmall.CopyWith(m.TextStyleOpts{Color: m.Some(fg)})}),
		m.ContainerOpts{
			Width:      m.Some(70.0),
			Alignment:  m.AlignmentCenter,
			Padding:    m.NewEdgeInsetsSymmetric(3, 6),
			Decoration: m.NewBoxDecoration(m.BoxDecorationOpts{Color: m.Some(bg), BorderRadius: m.NewBorderRadiusCircular(8)}),
		})
}

// severityColors are the background and text colours of a severity.
func severityColors(t *m.ThemeData, severity string) (bg, fg m.Color) {
	switch severity {
	case "critical", "high":
		return t.ColorScheme.ErrorContainer(), t.ColorScheme.OnErrorContainer()
	case "medium":
		return t.ColorScheme.TertiaryContainer(), t.ColorScheme.OnTertiaryContainer()
	case "low":
		return t.ColorScheme.SecondaryContainer(), t.ColorScheme.OnSecondaryContainer()
	}
	return t.ColorScheme.SurfaceContainerHighest(), t.ColorScheme.OnSurfaceVariant()
}
