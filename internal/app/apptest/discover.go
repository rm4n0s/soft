package apptest

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/github"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/store"
)

// Results returns fixed results of a search, inspected: Soft's own (featured), an application
// whose module is elsewhere, a repository without soft.toml, one whose soft.toml is refused, one
// that could not be read, and an archived one.
func Results() []app.Result {
	updated := Now.Add(-7 * 24 * time.Hour)
	repo := func(owner, name, description string, stars int) github.Repo {
		return github.Repo{Owner: owner, Name: name, Description: description, DefaultBranch: "main", Stars: stars, Updated: updated,
			License: "MIT", Topics: []string{"soft-app"}}
	}
	archived := repo("someone", "old", "An old viewer", 2)
	archived.Archived = true
	return []app.Result{
		{Repo: repo("rm4n0s", "soft", "Installs Go applications, with their menu entries", 120), Inspected: true, HasManifest: true,
			Module: "github.com/rm4n0s/soft", Apps: []app.ResultApp{{Name: "Soft", ID: "io.github.rm4n0s.soft", Platforms: []string{"linux"}}}},
		{Repo: repo("someone", "notes", "Writes notes", 12), Inspected: true, HasManifest: true, Module: "example.org/notes",
			Apps: []app.ResultApp{{Name: "Notes", ID: "notes", Platforms: []string{"linux"}}, {Name: "Sync", ID: "sync", Terminal: true, Platforms: []string{"linux"}}}},
		{Repo: repo("someone", "tool", "A command-line tool", 3), Inspected: true, Module: "github.com/someone/tool"},
		{Repo: repo("someone", "evil", "", 1), Inspected: true, HasManifest: true, Module: "github.com/someone/evil",
			// The errors are literals: the real ones are made where they are found.
			Refused: &errors.Error{Tag: manifest.TagCmdInvalid, Metadata: map[string]any{"app": 1, "cmd": "./../evil"}}},
		{Repo: repo("someone", "away", "", 0), Err: &errors.Error{Tag: github.TagRawUnreachable}},
		{Repo: archived, Inspected: true, HasManifest: true, Module: "github.com/someone/old",
			Apps: []app.ResultApp{{Name: "Old", ID: "old", Platforms: []string{"linux"}}}},
	}
}

// SetResults makes Search return results; FromProfiles returns those whose owner is a profile.
func (f *Fake) SetResults(results []app.Result) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results = slices.Clone(results)
}

// FromProfiles returns the results of SetResults whose owner is one of the profiles.
func (f *Fake) FromProfiles(ctx context.Context) (app.Results, error) {
	f.record("FromProfiles", nil)
	if f.OnFromProfiles != nil {
		return f.OnFromProfiles(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	profiles := f.profilesLocked()
	var out []app.Result
	for _, r := range f.results {
		if slices.ContainsFunc(profiles, func(p app.Profile) bool { return strings.EqualFold(p.Login, r.Owner) }) {
			out = append(out, r)
		}
	}
	// What each profile's token reads: its results, and the private ones.
	var tokens []app.TokenFound
	for _, p := range profiles {
		if !p.HasToken {
			continue
		}
		found := app.TokenFound{Login: p.Login}
		for _, r := range out {
			if strings.EqualFold(p.Login, r.Owner) {
				found.Results++
				if r.Private {
					found.Private++
				}
			}
		}
		tokens = append(tokens, found)
	}
	return app.Results{Total: len(out), Results: out, Tokens: tokens}, nil
}

// Search returns the results of SetResults whose name or description holds one of the words,
// or all of them for no words.
func (f *Fake) Search(ctx context.Context, words string, all bool, page int) (app.Results, error) {
	kind := "soft-app"
	if all {
		kind = "all"
	}
	f.record("Search", []string{words, kind})
	if f.OnSearch != nil {
		return f.OnSearch(ctx, words, all, page)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []app.Result
	for _, r := range f.results {
		text := strings.ToLower(r.Name + " " + r.Description)
		if words == "" || slices.ContainsFunc(strings.Fields(strings.ToLower(words)), func(w string) bool { return strings.Contains(text, w) }) {
			out = append(out, r)
		}
	}
	return app.Results{Total: len(out) + 40, Results: out}, nil
}

// Inspect returns the results as they are: the fixed ones were inspected.
// With All it records "Inspect all".
func (f *Fake) Inspect(_ context.Context, results []app.Result, opts ...app.InspectOpts) []app.Result {
	var args []string
	if len(opts) > 0 && opts[0].All {
		args = []string{"all"}
	}
	f.record("Inspect", args)
	return slices.Clone(results)
}

// ReviewModule reviews a module: the fixed review, after the question.
func (f *Fake) ReviewModule(ctx context.Context, module, version string, confirm app.Confirm, progress app.Progress) (app.Report, error) {
	f.record("ReviewModule", []string{module})
	return f.askModel(ctx, "", module, store.ReportReview, confirm, progress)
}

// AboutModule finds out about a module: the fixed about, after the question.
func (f *Fake) AboutModule(ctx context.Context, module, version string, confirm app.Confirm, progress app.Progress) (app.Report, error) {
	f.record("AboutModule", []string{module})
	return f.askModel(ctx, "", module, store.ReportAbout, confirm, progress)
}

// ModuleReports returns the reports kept of a module.
func (f *Fake) ModuleReports(_ context.Context, module string) ([]app.Report, error) {
	f.record("ModuleReports", []string{module})
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []app.Report
	for _, r := range f.reports {
		if r.Module == module {
			out = append(out, r)
		}
	}
	return out, nil
}

// GitHubTokenStatus says whether a token was stored. The token is never recorded.
func (f *Fake) GitHubTokenStatus(context.Context) (bool, error) {
	f.record("GitHubTokenStatus", nil)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.token != "", nil
}

// SetGitHubToken stores a token, which the test reads back with GitHubToken.
func (f *Fake) SetGitHubToken(_ context.Context, token string) error {
	f.record("SetGitHubToken", nil)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.token = token
	return nil
}

// RemoveGitHubToken removes the token; it says whether one was stored.
func (f *Fake) RemoveGitHubToken(context.Context) (bool, error) {
	f.record("RemoveGitHubToken", nil)
	f.mu.Lock()
	defer f.mu.Unlock()
	had := f.token != ""
	f.token = ""
	return had, nil
}

// GitHubToken returns the token SetGitHubToken stored.
func (f *Fake) GitHubToken() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.token
}
