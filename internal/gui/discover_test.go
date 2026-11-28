package gui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/github"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// discoverFake is the fake application with the fixed programs, icons and search results.
func discoverFake(t *testing.T) *apptest.Fake {
	fake := fakeWithIcons(t)
	fake.SetResults(apptest.Results())
	return fake
}

// openDiscover opens the Discover page and waits for its first results.
func openDiscoverPage(t *testing.T, tester *gluttertest.Tester, s *softState) {
	t.Helper()
	tester.Tap(gluttertest.ByText("Discover"))
	testutil.Settle(t, tester, func() bool { return s.disc.loaded && !s.disc.loading })
}

// searchFor types words into the search field and searches.
func searchFor(t *testing.T, tester *gluttertest.Tester, s *softState, words string) {
	t.Helper()
	tester.EnterText(gluttertest.ByType[*m.TextField](), words)
	tester.Tap(gluttertest.ByTooltip("Refresh"))
	testutil.Settle(t, tester, func() bool { return !s.disc.loading })
}

func TestDiscoverGolden(t *testing.T) {
	for _, dark := range []bool{false, true} {
		suffix := ""
		if dark {
			suffix = "-dark"
		}
		t.Run("discover"+suffix, func(t *testing.T) {
			tester := testutil.New(t, 900, 600)
			if dark {
				testutil.Dark(tester)
			}
			s := pump(t, tester, discoverFake(t))
			openDiscoverPage(t, tester, s)
			finds(t, tester, "From your profiles (1 repository)")
			tester.MatchesGolden("discover-featured" + suffix)

			tester = testutil.New(t, 900, 1150) // the whole list
			if dark {
				testutil.Dark(tester)
			}
			s = pump(t, tester, discoverFake(t))
			openDiscoverPage(t, tester, s)
			searchFor(t, tester, s, "o")
			finds(t, tester, "Results for \"o\" (4 repositories of 44)")
			finds(t, tester, "Notes (linux), Sync (linux)")
			finds(t, tester, "Module: example.org/notes")
			tester.MatchesGolden("discover-results" + suffix)
		})
	}
}

func TestDiscoverReadsTheProfilesListOnce(t *testing.T) {
	fake := discoverFake(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	tap(tester, gluttertest.ByText("Programs"))
	openDiscoverPage(t, tester, s)
	tester.Tap(gluttertest.ByTooltip("Refresh")) // and again on Refresh
	testutil.Settle(t, tester, func() bool { return !s.disc.loading })
	calls(t, fake, "FromProfiles", "Inspect all", "FromProfiles", "Inspect all")
}

func TestTheSwitchOfAllGoRepositories(t *testing.T) {
	fake := discoverFake(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	tester.Tap(gluttertest.ByText("All Go repositories"))
	testutil.Settle(t, tester, func() bool { return !s.disc.loading && s.disc.title == "All Go repositories" })
	finds(t, tester, "All Go repositories on GitHub")
	searchFor(t, tester, s, "nothing-matches")
	finds(t, tester, "Results for \"nothing-matches\": GitHub found no repository.")
	calls(t, fake, "FromProfiles", "Inspect all", "Search  all", "Inspect", "Search nothing-matches all", "Inspect")
}

func TestDiscoverRateLimited(t *testing.T) {
	fake := discoverFake(t)
	fake.OnFromProfiles = func(context.Context) (app.Results, error) {
		return app.Results{}, errors.New(github.TagRateLimited, "x", "reset", "2026-11-27T12:01:00Z", "token", false)
	}
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	errtest.Route(t, s.lastErr, "GitHubRateLimited")
	finds(t, tester, "GitHub's limit of searches is reached until 2026-11-27T12:01:00Z. With a GitHub token GitHub allows more: soft github key set.")
}

func TestInstallFromDiscover(t *testing.T) {
	fake := discoverFake(t)
	fake.SetModule(app.PickQuestion{Module: "example.org/notes", Version: "v1.3.0", Choices: apptest.Notes().Choices})
	tester := testutil.New(t, 900, 900)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	searchFor(t, tester, s, "notes")
	tester.Tap(gluttertest.ByText("Install"))
	testutil.WaitFor(t, tester, "the picker", func() bool { return tester.Exists(gluttertest.ByType[*pickDialog]()) })
	tester.Pump(time.Second)
	if s.page != pagePrograms {
		t.Errorf("page %d: the install is not shown", s.page)
	}
	tester.Tap(gluttertest.ByText("notes-sync"))
	tester.Pump(time.Second)
	tester.Pump(time.Second)
	tester.Tap(gluttertest.Last(gluttertest.ByText("Install")))
	settle(t, tester, s)
	calls(t, fake, "FromProfiles", "Inspect all", "Search notes soft-app", "Inspect", "Install example.org/notes", "Picked example.com/notes/cmd/notes-sync@v1.3.0")
}

func TestAResultWithoutAModuleCannotBeInstalled(t *testing.T) {
	fake := discoverFake(t)
	tester := testutil.New(t, 900, 900)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	searchFor(t, tester, s, "away")
	for _, label := range []string{"Install", "Review…", "About…"} {
		if enabled(tester, label) {
			t.Errorf("%s can be pressed for a result without a module", label)
		}
	}
	s.installResult(s.home, s.disc.results[0])
	tester.Pump(time.Second)
	finds(t, tester, "Installing someone/away failed")
	finds(t, tester, "someone/away has no go.mod that Soft can read, so it cannot be installed.")
}

func TestAReviewFromDiscover(t *testing.T) {
	fake := discoverFake(t)
	tester := testutil.New(t, 900, 900)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	searchFor(t, tester, s, "notes")
	askFor(t, tester, "Review…")
	finds(t, tester, "Review the code of example.org/notes?")
	tester.Tap(gluttertest.ByText("Send"))
	testutil.Settle(t, tester, func() bool { return s.op == nil && len(s.reportWindows) == 1 })
	opened(t, tester, "Review of example.org/notes v1.0.0") // the report opens in its window
	if s.page != pageDiscover {
		t.Errorf("page %d after the report", s.page)
	}
	askFor(t, tester, "About…")
	tester.Tap(gluttertest.Last(gluttertest.ByText("Cancel")))
	settle(t, tester, s)
	finds(t, tester, "Nothing was sent.")
	calls(t, fake, "FromProfiles", "Inspect all", "Search notes soft-app", "Inspect", "ReviewModule example.org/notes", "AboutModule example.org/notes")
}

func TestTheGitHubToken(t *testing.T) {
	const token = "ghp_secret_token"
	fake := discoverFake(t)
	tester := testutil.New(t, 900, 2000)
	s := pump(t, tester, fake)
	openSettings(t, tester, s)
	testutil.Settle(t, tester, func() bool { return s.tokenKnown })
	finds(t, tester, "No token is stored: GitHub allows 10 searches a minute. A token needs no scope.")
	field := gluttertest.At(gluttertest.ByType[*m.TextField](), 2) // terminal, key, token, team
	tester.EnterText(field, token)
	tester.PumpAndSettle()
	tap(tester, gluttertest.At(gluttertest.ByText("Save"), 2))
	testutil.Settle(t, tester, func() bool { return s.tokenStored })
	if fake.GitHubToken() != token || fake.Key() != "" || s.tokenController.Text() != "" {
		t.Errorf("token %q, key %q, field %q after Save", fake.GitHubToken(), fake.Key(), s.tokenController.Text())
	}
	for _, w := range tester.Widgets(gluttertest.ByType[*m.Text]()) {
		if strings.Contains(w.(*m.Text).Data().Value(), token) {
			t.Errorf("a text shows the token: %q", w.(*m.Text).Data().Value())
		}
	}
	finds(t, tester, "A token is stored in the keyring: GitHub allows 30 searches a minute.")
	finds(t, tester, "The GitHub token is stored in the keyring.")
	tap(tester, gluttertest.Last(gluttertest.ByText("Remove")))
	testutil.Settle(t, tester, func() bool { return !s.tokenStored })
	if fake.GitHubToken() != "" {
		t.Errorf("token %q after Remove", fake.GitHubToken())
	}
	if !slices.Contains(fake.Calls(), "RemoveGitHubToken") {
		t.Errorf("calls %q", fake.Calls())
	}
}

func TestAHostileResultIsMadeSafe(t *testing.T) {
	evil := "\x1b[2J\u202e\u0007"
	results := apptest.Results()
	results[1].Description = "Writes notes" + evil
	results[1].License = "MIT" + evil
	results[1].Module = "example.org/notes" + evil
	results[1].Apps[0].Name = "Notes" + evil
	results[3].Refused = &errors.Error{Tag: manifest.TagCmdInvalid, Metadata: map[string]any{"app": 1, "cmd": "./" + evil}}
	fake := fakeWithIcons(t)
	fake.SetResults(results)
	tester := testutil.New(t, 900, 1400)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	searchFor(t, tester, s, "e")
	finds(t, tester, "someone/notes")
	finds(t, tester, "someone/evil")
	for _, w := range tester.Widgets(gluttertest.ByType[*m.Text]()) {
		if text := w.(*m.Text).Data().Value(); sanitize.HasUnsafe(text) {
			t.Errorf("a text is not safe: %q", text)
		}
	}
}

func TestTheProfilesListIsAllOfIt(t *testing.T) {
	fake := discoverFake(t)
	var many []app.Result
	for i := range 45 {
		many = append(many, app.Result{Repo: github.Repo{Owner: "rm4n0s", Name: "app" + strconv.Itoa(i), DefaultBranch: "main"}})
	}
	fake.OnFromProfiles = func(context.Context) (app.Results, error) {
		return app.Results{Total: 1200, Results: many, Cut: true}, nil
	}
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	calls(t, fake, "FromProfiles", "Inspect all") // the files of all of them are read
	if len(s.disc.results) != 45 {
		t.Errorf("%d results are listed", len(s.disc.results))
	}
	finds(t, tester, app.CutWords)
	tester.MatchesGolden("discover-cut")
	searchFor(t, tester, s, "notes")
	if tester.Exists(gluttertest.ByText(app.CutWords)) {
		t.Error("a search says that the profiles' list was cut")
	}
}
