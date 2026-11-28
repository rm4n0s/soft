package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	appErrors "github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/github"
	"github.com/rm4n0s/soft/internal/core/store"
)

// fakeResults are the results of the fake's searches: an app of the topic, one whose module is
// elsewhere, one without soft.toml, one refused, one that could not be read and a hostile one.
func fakeResults() []app.Result {
	updated := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	repo := func(owner, name, description string, stars int) github.Repo {
		return github.Repo{Owner: owner, Name: name, Description: description, DefaultBranch: "main", Stars: stars, Updated: updated,
			License: "MIT", Topics: []string{"soft-app"}}
	}
	refused := appErrors.New("ManifestCmdInvalid", "x", "app", 1, "cmd", "./../evil")
	unreachable := appErrors.New("GitHubRawUnreachable", "x")
	return []app.Result{
		{Repo: repo("rm4n0s", "soft", "Installs Go applications, with their menu entries", 120), Inspected: true, HasManifest: true,
			Module: "github.com/rm4n0s/soft", Apps: []app.ResultApp{{Name: "Soft", ID: "io.github.rm4n0s.soft", Platforms: []string{"linux"}}}},
		{Repo: repo("someone", "notes", "Writes notes", 12), Inspected: true, HasManifest: true, Module: "example.org/notes",
			Apps: []app.ResultApp{{Name: "Notes", ID: "notes", Platforms: []string{"linux"}}, {Name: "Sync", ID: "sync", Terminal: true, Platforms: []string{"linux"}}}},
		{Repo: repo("someone", "tool", "", 3), Inspected: true, Module: "github.com/someone/tool"},
		{Repo: repo("someone", "evil", "", 1), Inspected: true, HasManifest: true, Refused: refused, Module: "github.com/someone/evil"},
		{Repo: repo("someone", "away", "", 0), Err: unreachable},
		{Repo: github.Repo{Owner: "someone", Name: "hostile", Description: "Nice\x1b[2J\u202e app", DefaultBranch: "main", Archived: true}, Inspected: true},
	}
}

func (f *fakeApp) FromProfiles(context.Context) (app.Results, error) {
	f.record("fromprofiles")
	if f.failWith != nil {
		return app.Results{}, f.failWith
	}
	return app.Results{Total: 1, Results: fakeResults()[:1], Cut: f.cut, Tokens: f.tokens}, nil
}

func (f *fakeApp) Profiles(context.Context) ([]app.Profile, error) {
	f.record("profiles")
	if f.profiles == nil {
		return []app.Profile{{Login: "rm4n0s"}, {Login: "acme", HasToken: true}}, f.failWith
	}
	return f.profiles, f.failWith
}

func (f *fakeApp) AddProfile(_ context.Context, login, token string) error {
	f.record("profileadd", login, " ", len(token))
	return f.failWith
}

func (f *fakeApp) EditProfile(_ context.Context, login string, edit app.ProfileEdit) error {
	f.record("profileedit", fmt.Sprintf("%s %q %d %v", login, edit.Login, len(edit.Token), edit.RemoveToken))
	return f.failWith
}

func (f *fakeApp) RemoveProfile(_ context.Context, login string) error {
	f.record("profileremove", login)
	return f.failWith
}

func (f *fakeApp) UpdateSoft(ctx context.Context, progress app.Progress) ([]app.UpdateResult, error) {
	f.record("updatesoft")
	if f.failWith != nil {
		return nil, f.failWith
	}
	return []app.UpdateResult{
		{Name: "gsoft", Before: "v0.12.0", After: "v0.12.1", State: app.Outdated, Updated: true, Menu: "Soft"},
		{Name: "tsoft", Before: "v0.12.1", After: "v0.12.1", State: app.UpToDate},
	}, nil
}

func (f *fakeApp) Search(_ context.Context, words string, all bool, page int) (app.Results, error) {
	f.record("search", fmt.Sprintf("%q %v %d", words, all, page))
	if f.failWith != nil {
		return app.Results{}, f.failWith
	}
	if words == "nothing" {
		return app.Results{}, nil
	}
	return app.Results{Total: 42, Results: fakeResults()}, nil
}

func (f *fakeApp) Inspect(_ context.Context, results []app.Result, opts ...app.InspectOpts) []app.Result {
	if len(opts) > 0 && opts[0].All {
		f.record("inspect all", len(results))
		return results
	}
	f.record("inspect", len(results))
	return results
}

func (f *fakeApp) GitHubTokenStatus(context.Context) (bool, error) {
	f.record("githubstatus")
	return f.keyStored, f.failWith
}

func (f *fakeApp) SetGitHubToken(_ context.Context, token string) error {
	f.record("githubset", len(token))
	return f.failWith
}

func (f *fakeApp) RemoveGitHubToken(context.Context) (bool, error) {
	f.record("githubremove")
	return f.keyStored, f.failWith
}

func (f *fakeApp) ReviewModule(ctx context.Context, module, version string, confirm app.Confirm, progress app.Progress) (app.Report, error) {
	f.record("reviewmodule", fmt.Sprintf("%s %q", module, version))
	q := f.question("", store.ReportReview)
	q.Module = module
	ok, err := confirm(ctx, q)
	if err != nil {
		return app.Report{}, err
	}
	if !ok {
		return app.Report{}, appErrors.New("ReviewDeclined", "nothing was sent")
	}
	return app.Report{Module: module, Kind: store.ReportReview, Version: "v1.3.0", Model: "claude-opus-5-5", CreatedAt: when, Review: &hostileReview}, f.failWith
}

func (f *fakeApp) AboutModule(ctx context.Context, module, version string, confirm app.Confirm, _ app.Progress) (app.Report, error) {
	f.record("aboutmodule", fmt.Sprintf("%s %q", module, version))
	q := f.question("", store.ReportAbout)
	q.Module = module
	if _, err := confirm(ctx, q); err != nil {
		return app.Report{}, err
	}
	return app.Report{Module: module, Kind: store.ReportAbout, Version: "v1.3.0", Model: "claude-haiku-5-5", CreatedAt: when, About: &fakeAbout}, f.failWith
}

func (f *fakeApp) ModuleReports(_ context.Context, module string) ([]app.Report, error) {
	f.record("modulereports", module)
	var out []app.Report
	for _, r := range f.reports {
		if r.Module == module {
			out = append(out, r)
		}
	}
	return out, nil
}

func TestSearchCallsTheApplication(t *testing.T) {
	tests := []struct {
		args []string
		want []string
	}{
		{[]string{"search"}, []string{"profiles", "fromprofiles", "inspect all 1"}},
		{[]string{"profile", "add", "acme"}, []string{"profileadd acme 0"}},
		{[]string{"profile", "add", "--token", "acme"}, []string{"profileadd acme 9"}},
		{[]string{"profile", "edit", "--login", "acme-corp", "acme"}, []string{`profileedit acme "acme-corp" 0 false`}},
		{[]string{"profile", "edit", "acme", "--token"}, []string{`profileedit acme "" 9 false`}},
		{[]string{"profile", "edit", "--no-token", "acme"}, []string{`profileedit acme "" 0 true`}},
		{[]string{"profile", "remove", "acme"}, []string{"profileremove acme"}},
		{[]string{"search", "note", "taking"}, []string{`search "note taking" false 1`, "inspect 6"}},
		{[]string{"search", "--all"}, []string{`search "" true 1`, "inspect 6"}},
		{[]string{"github", "key", "set"}, []string{"githubset 9"}},
		{[]string{"review", "--yes", "example.com/notes@v1"}, []string{`reviewmodule example.com/notes "v1"`}},
		{[]string{"about", "--yes", "example.com/notes"}, []string{`aboutmodule example.com/notes ""`}},
		{[]string{"review", "--last", "example.com/notes"}, []string{"modulereports example.com/notes"}},
	}
	for _, tt := range tests {
		f := &fakeApp{typed: "ghp_token"}
		if _, stderr, status := runOver(t, f, tt.args...); status != 0 {
			t.Errorf("%q: status %d, %s", tt.args, status, stderr)
		}
		got := f.calls[:len(f.calls)-1] // without close
		if len(got) < len(tt.want) {
			t.Errorf("%q: calls %q", tt.args, f.calls)
			continue
		}
		got = got[:len(tt.want)]
		for i := range tt.want {
			if got[i] != tt.want[i] {
				t.Errorf("%q: calls %q, want %q", tt.args, f.calls, tt.want)
				break
			}
		}
	}
}

func TestSearchSaysWhenTheProfilesListIsCut(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		cut    bool
		stdout bool
		stderr bool
	}{
		{"whole", []string{"search"}, false, false, false},
		{"cut", []string{"search"}, true, true, false},
		{"cut, as JSON", []string{"search", "--json"}, true, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runOver(t, &fakeApp{cut: tt.cut}, tt.args...)
			if status != 0 {
				t.Fatalf("status %d, %s", status, stderr)
			}
			if got := strings.Contains(stdout, app.CutWords); got != tt.stdout {
				t.Errorf("the sentence on standard output: %v, want %v:\n%s", got, tt.stdout, stdout)
			}
			if got := strings.Contains(stderr, app.CutWords); got != tt.stderr {
				t.Errorf("the sentence on standard error: %v, want %v:\n%s", got, tt.stderr, stderr)
			}
		})
	}
}

func TestSearchSaysWhatTheTokensRead(t *testing.T) {
	tokens := []app.TokenFound{{Login: "acme", Results: 4, Private: 3}, {Login: "other", Results: 2}}
	stdout, stderr, status := runOver(t, &fakeApp{tokens: tokens}, "search")
	if status != 0 {
		t.Fatalf("status %d, %s", status, stderr)
	}
	for _, f := range tokens {
		if !strings.Contains(stdout, app.TokenFoundWords(f)) {
			t.Errorf("standard output lacks %q:\n%s", app.TokenFoundWords(f), stdout)
		}
	}
	_, stderr, _ = runOver(t, &fakeApp{tokens: tokens}, "search", "--json")
	if !strings.Contains(stderr, app.TokenFoundWords(tokens[1])) {
		t.Errorf("standard error of --json lacks the tokens: %s", stderr)
	}
}

func TestGitHubKeyActions(t *testing.T) {
	open := func(context.Context, app.Options) (application, error) { return &fakeApp{}, nil }
	tests := []struct {
		args  []string
		route string
	}{
		{[]string{"github", "token"}, "run.SoftGitHubActionUnknown"},
		{[]string{"github", "key", "show"}, "run.SoftGitHubKeyActionUnknown"},
	}
	for _, tt := range tests {
		err := run(context.Background(), tt.args, nil, nil, io.Discard, io.Discard, open)
		errtest.Route(t, err, tt.route)
		if _, _, status := runOver(t, &fakeApp{}, tt.args...); status != 2 {
			t.Errorf("%q: status %d, want a usage error", tt.args, status)
		}
	}
}

func TestTheGitHubTokenIsNeverPrinted(t *testing.T) {
	const token = "ghp_secret_token"
	for _, args := range [][]string{{"github", "key", "set"}, {"github", "key"}, {"github", "key", "remove"}} {
		f := &fakeApp{typed: token, keyStored: true}
		stdout, stderr, status := runOver(t, f, args...)
		if status != 0 || strings.Contains(stdout+stderr, token) || strings.Contains(strings.Join(f.calls, " "), token) {
			t.Errorf("soft %v: status %d\n%s%s", args, status, stdout, stderr)
		}
	}
	f := &fakeApp{typed: token}
	if _, _, status := runOver(t, f, "github", "key", "set"); status != 0 || !slices.Contains(f.calls, "githubset "+strconv.Itoa(len(token))) {
		t.Errorf("status %d, calls %q", status, f.calls)
	}
}

func TestProfileRefusals(t *testing.T) {
	open := func(context.Context, app.Options) (application, error) { return &fakeApp{}, nil }
	tests := []struct {
		args  []string
		route string
	}{
		{[]string{"profile", "rename", "acme"}, "cli.profile.SoftProfileActionUnknown"},
		{[]string{"profile", "add"}, "cli.profile.SoftProfileLoginMissing"},
		{[]string{"profile", "remove", "--token", "acme"}, "cli.profile.SoftProfileFlagMisplaced"},
		{[]string{"profile", "add", "--no-token", "acme"}, "cli.profile.SoftProfileFlagMisplaced"},
		{[]string{"profile", "--login", "x"}, "cli.profile.SoftProfileFlagMisplaced"},
	}
	for _, tt := range tests {
		err := run(context.Background(), tt.args, nil, nil, io.Discard, io.Discard, open)
		errtest.Route(t, err, tt.route)
	}
}

func TestAProfilesTokenIsNeverPrinted(t *testing.T) {
	const token = "ghp_profile_secret"
	for _, args := range [][]string{{"profile", "add", "--token", "acme"}, {"profile", "edit", "--token", "acme"}, {"profile"}} {
		f := &fakeApp{typed: token}
		stdout, stderr, status := runOver(t, f, args...)
		if status != 0 || strings.Contains(stdout+stderr, token) || strings.Contains(strings.Join(f.calls, " "), token) {
			t.Errorf("soft %v: status %d\n%s%s", args, status, stdout, stderr)
		}
	}
}

func TestUpdateSelfTakesNothingElse(t *testing.T) {
	open := func(context.Context, app.Options) (application, error) { return &fakeApp{}, nil }
	for _, args := range [][]string{{"update", "--self", "gsoft"}, {"update", "--self", "--check"}} {
		err := run(context.Background(), args, nil, nil, io.Discard, io.Discard, open)
		errtest.Route(t, err, "cli.command.SoftUpdateSelfAlone")
	}
}
