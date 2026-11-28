package gui

import (
	"context"
	"strconv"
	"strings"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/store"
)

// discoverState is the state of the Discover page (docs/SPEC.md §22).
type discoverState struct {
	// field is the search field's text; all says that it searches all Go repositories.
	field *m.TextEditingController
	all   bool
	// loaded says that the profiles' list was asked for once; loading that a search runs, seq
	// numbers the searches so that an older answer is left out.
	loaded, loading bool
	seq             int
	// title says what the results are; total how many GitHub counts.
	title   string
	results []app.Result
	total   int
	// failure is the sentence of why the last search failed.
	failure string
	// profiles are the profiles as last read; profilesLoaded says that they were read,
	// profilesFailure why not.
	profiles        []app.Profile
	profilesLoaded  bool
	profilesFailure string
}

// profilesTitle is the title of the profiles' repositories.
const profilesTitle = "From your profiles"

// openDiscover is the Discover page shown: the profiles and their repositories are read the first
// time.
func (s *softState) openDiscover() {
	if s.disc.loaded {
		return
	}
	s.disc.loaded = true
	s.loadProfiles()
	s.search()
}

// search searches GitHub on a goroutine for what the field holds, among soft-app repositories or
// all Go ones, and reads the results' soft.toml and go.mod; an empty field among soft-app
// repositories is the profiles' list.
func (s *softState) search() {
	w := s.Widget()
	s.disc.seq++
	seq, words, all := s.disc.seq, strings.TrimSpace(s.disc.field.Text()), s.disc.all
	featured := words == "" && !all
	title := profilesTitle
	switch {
	case featured:
	case words == "":
		title = "All Go repositories"
	default:
		title = "Results for " + strconv.Quote(safe(words))
	}
	s.SetState(func() { s.disc.loading, s.disc.failure = true, "" })
	var results []app.Result
	var total int
	s.GoErr(func(ctx context.Context) error {
		var found app.Results
		var err error
		if featured {
			found, err = w.app.FromProfiles(ctx)
		} else {
			found, err = w.app.Search(ctx, words, all, 1)
		}
		if err != nil {
			return err
		}
		results, total = w.app.Inspect(ctx, found.Results), found.Total
		return nil
	}, func(err error) {
		if seq != s.disc.seq {
			return // an older search: a newer one was sent since
		}
		s.SetState(func() {
			s.disc.loading = false
			s.lastErr = err
			if err != nil {
				w.opts.Logger.Error("GitHub cannot be searched", "err", err)
				s.disc.failure, s.disc.results, s.disc.total = app.Message(err), nil, 0
				return
			}
			s.disc.title, s.disc.results, s.disc.total = title, results, total
		})
	})
}

// buildDiscover builds the Discover page: the search field, its switch and Refresh, what the
// results are, and a card for each result; the running operation below.
func (s *softState) buildDiscover(bc m.BuildContext) m.Widget {
	t := m.ThemeOf(bc)
	muted := t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	decoration := m.NewInputDecoration(m.InputDecorationOpts{
		HintText:   m.Some("Search GitHub, such as notes or image viewer"),
		PrefixIcon: m.NewIcon(m.Icons.Search()),
		Border:     m.NewOutlineInputBorder(),
		IsDense:    m.Some(true),
	})
	bar := m.NewRow([]m.Widget{
		m.NewExpanded(m.NewTextField(m.TextFieldOpts{
			Controller:  s.disc.field,
			Decoration:  &decoration,
			MaxLength:   m.Some(app.MaxSearchRunes),
			OnSubmitted: func(string) { s.search() },
		})),
		m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
		m.NewFilterChip(m.NewText("All Go repositories"), m.FilterChipOpts{
			Selected:   s.disc.all,
			OnSelected: func(v bool) { s.SetState(func() { s.disc.all = v }); s.search() },
		}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(4.0)}),
		m.NewIconButton(func() { s.search() }, m.NewIcon(m.Icons.Refresh()), m.IconButtonOpts{Tooltip: "Refresh"}),
	}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})
	kind := "The apps of your GitHub profiles, and the repositories with the topic soft-app"
	if s.disc.all {
		kind = "All Go repositories on GitHub"
	}
	var status m.Widget
	switch {
	case s.disc.loading:
		status = m.NewRow([]m.Widget{
			m.NewSizedBox(m.NewCircularProgressIndicator(m.CircularProgressIndicatorOpts{StrokeWidth: m.Some(2.0)}), m.SizedBoxOpts{Width: m.Some(16.0), Height: m.Some(16.0)}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
			m.NewText("Asking GitHub…", m.TextOpts{Style: muted}),
		})
	case s.disc.failure != "":
		failed := s.lastErr
		status = m.NewRow([]m.Widget{
			m.NewFlexible(m.NewText(s.disc.failure, m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.Error())})})),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
			m.NewTextButtonIcon(func() {
				s.copyText(app.ErrorText(failed, nil), func(ok bool) {
					if ok {
						s.snack(s.home, "The error was copied to the clipboard.")
					}
				})
			}, m.NewText("Copy"), m.TextButtonIconOpts{Icon: m.NewIcon(m.Icons.ContentCopy(), m.IconOpts{Size: m.Some(16.0)})}),
		}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentCenter})
	case s.disc.title == profilesTitle && len(s.disc.results) == 0 && s.disc.profilesLoaded && len(s.disc.profiles) == 0:
		status = m.NewText(s.disc.title+": none yet.", m.TextOpts{Style: muted})
	case s.disc.title != "" && len(s.disc.results) == 0:
		status = m.NewText(s.disc.title+": GitHub found no repository.", m.TextOpts{Style: muted})
	case s.disc.title != "":
		count := plural(len(s.disc.results), "repository", "repositories")
		if s.disc.total > len(s.disc.results) {
			count += " of " + strconv.Itoa(s.disc.total)
		}
		status = m.NewText(s.disc.title+" ("+count+")", m.TextOpts{Style: t.TextTheme.TitleSmall})
	default:
		status = m.NewSizedBox(nil)
	}
	var results m.Widget = m.NewSizedBox(nil)
	if !s.disc.loading && s.disc.failure == "" && len(s.disc.results) > 0 {
		results = m.NewSelectionArea(m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
			return s.resultCard(bc, s.disc.results[i])
		}, m.ListViewOpts{ItemCount: m.Some(len(s.disc.results)), Padding: m.NewEdgeInsetsFromLTRB(16, 0, 16, 16)}))
	}
	children := []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 20, 24, 0), m.NewText("Discover", m.TextOpts{Style: t.TextTheme.HeadlineSmall})),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 4, 24, 0), m.NewText(kind, m.TextOpts{Style: muted})),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 16, 24, 0), bar),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 8, 24, 0), s.buildProfiles(bc)),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(24, 4, 24, 8), status),
		m.NewExpanded(results),
	}
	if s.op != nil {
		children = append(children, s.buildProgress(bc))
	}
	return m.NewColumn(children, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// resultCard is a result: its name and address, description, stars, last update, license and
// whether it is archived, its apps and their platforms (or why not), its module when it differs,
// and Install, Review… and About….
func (s *softState) resultCard(bc m.BuildContext, r app.Result) m.Widget {
	t := m.ThemeOf(bc)
	muted := t.TextTheme.BodySmall.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	meta := []string{strconv.Itoa(r.Stars)}
	if !r.Updated.IsZero() {
		meta = append(meta, "updated "+app.Ago(r.Updated, s.Widget().opts.Now()))
	}
	if r.License != "" && r.License != "NOASSERTION" {
		meta = append(meta, safe(r.License))
	}
	if r.Archived {
		meta = append(meta, "archived")
	}
	lines := []m.Widget{
		m.NewText(r.FullName(), m.TextOpts{Style: t.TextTheme.TitleMedium}),
		m.NewText(r.URL(), m.TextOpts{Style: muted}),
	}
	if r.Description != "" {
		lines = append(lines, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 6, 0, 0), m.NewText(safe(r.Description), m.TextOpts{Style: t.TextTheme.BodyMedium})))
	}
	star := m.NewIcon(m.Icons.StarBorder(), m.IconOpts{Size: m.Some(14.0), Color: m.Some(t.ColorScheme.OnSurfaceVariant())})
	lines = append(lines, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 6, 0, 0), m.NewRow([]m.Widget{
		star,
		m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(4.0)}),
		m.NewFlexible(m.NewText(strings.Join(meta, " · "), m.TextOpts{Style: muted})),
	})))
	if words := app.ResultWords(r); words != "" {
		color := t.ColorScheme.OnSurface()
		if r.Refused != nil || r.Err != nil {
			color = t.ColorScheme.Error()
		}
		lines = append(lines, m.NewText(words, m.TextOpts{Style: t.TextTheme.BodyMedium.CopyWith(m.TextStyleOpts{Color: m.Some(color)})}))
	}
	if r.ModuleDiffers() {
		lines = append(lines, m.NewText("Module: "+safe(r.Module), m.TextOpts{Style: muted}))
	}
	// The operations a card starts outlive the card (the page changes, the list scrolls): they
	// use the context below the navigator, as the tray's do.
	var install, review, about func()
	if r.Module != "" {
		install = s.idle(func() { s.installResult(s.home, r) })
		review = s.idle(func() { s.askModule(s.home, r.Module, store.ReportReview) })
		about = s.idle(func() { s.askModule(s.home, r.Module, store.ReportAbout) })
	}
	lines = append(lines, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 10, 0, 0), m.NewWrap([]m.Widget{
		m.NewFilledButtonTonal(install, m.NewText("Install")),
		m.NewOutlinedButton(review, m.NewText("Review…")),
		m.NewOutlinedButton(about, m.NewText("About…")),
	}, m.WrapOpts{Spacing: 8, RunSpacing: 8})))
	return m.NewCardOutlined(m.NewPadding(m.NewEdgeInsetsAll(16),
		m.NewColumn(lines, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})),
		m.CardOpts{Margin: m.NewEdgeInsetsSymmetric(6, 0)})
}

// installResult installs a result's module through the picker; the Programs page shows the
// install.
func (s *softState) installResult(bc m.BuildContext, r app.Result) {
	module, err := r.InstallModule()
	if err != nil {
		s.showFailure(bc, "Installing "+r.FullName(), err, nil)
		return
	}
	s.SetState(func() { s.page = pagePrograms })
	s.install(bc, []string{module}, false)
}

// askModule reviews a module (kind store.ReportReview) or finds out about it before it is
// installed; the report is shown in a dialog, and kept for its programs' details.
func (s *softState) askModule(bc m.BuildContext, module, kind string) {
	a := s.Widget().app
	run, noun, title := a.ReviewModule, "A review", "Reviewing "+module
	if kind == store.ReportAbout {
		run, noun, title = a.AboutModule, "A question about a module", "Finding out about "+module
	}
	var report app.Report
	op := s.start(bc, noun, title, func(ctx context.Context, progress app.Progress, ask asks) ([]string, error) {
		r, err := run(ctx, module, "", ask.confirm, progress)
		if err != nil {
			return nil, err
		}
		report = r // read on the UI thread, after GoErr handed the end over
		return nil, nil
	})
	if op != nil {
		op.onDone = func() { s.showModuleReport(bc, report) }
	}
}

// showModuleReport shows the report of a module in a dialog.
func (s *softState) showModuleReport(bc m.BuildContext, r app.Report) {
	m.ShowDialog[any](bc, func(bc m.BuildContext) m.Widget {
		t := m.ThemeOf(bc)
		rows := []m.Widget{m.NewText(app.ReportHeader(r, "", app.WhenWords(r.CreatedAt, s.Widget().opts.Now())),
			m.TextOpts{Style: t.TextTheme.BodySmall.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSurfaceVariant())})})}
		switch {
		case r.Review != nil:
			rows = append(rows, s.buildReview(bc, *r.Review)...)
		case r.About != nil:
			for _, l := range app.AboutLines(*r.About) {
				rows = append(rows, m.NewText(l, m.TextOpts{Style: t.TextTheme.BodyMedium}))
			}
		}
		heading := "Review"
		if r.Kind == store.ReportAbout {
			heading = "About"
		}
		return m.NewAlertDialog(m.AlertDialogOpts{
			Title: m.NewText(heading),
			Content: m.NewSizedBox(m.NewSelectionArea(m.NewSingleChildScrollView(
				m.NewColumn(rows, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart, MainAxisSize: m.MainAxisSizeMin}))),
				m.SizedBoxOpts{Width: m.Some(520.0), Height: m.Some(420.0)}),
			Actions: []m.Widget{m.NewFilledButton(func() { m.NavigatorPop(bc) }, m.NewText("Close"))},
		})
	})
}
