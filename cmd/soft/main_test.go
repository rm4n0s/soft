package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/source"
	"github.com/rm4n0s/soft/internal/core/store"
)

var updateGoldens = flag.Bool("update-goldens", false, "rewrite the golden files of this package")

var when = time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)

// fakeApp is an application with fixed content that records what it was asked.
type fakeApp struct {
	opts app.Options
	// cut says that FromProfiles's list was cut by GitHub's limit; tokens are what its tokens read.
	cut    bool
	tokens []app.TokenFound
	// typed is what soft key set reads; keyStored says whether a key is stored.
	typed     string
	keyStored bool
	// terminal says that standard input is a terminal, on which answers are typed.
	terminal bool
	answers  []string
	// reports are the kept reports.
	reports   []app.Report
	calls     []string
	failWith  error
	settings  map[string]any
	closeErr  error
	noProgram bool
	// profiles are the profiles; nil is rm4n0s, and acme with a token.
	profiles []app.Profile
	// fixedExpiry makes the profiles of IOSApps end at a fixed time instead of five days from
	// now.
	fixedExpiry bool
}

func (f *fakeApp) record(call string, args ...any) {
	f.calls = append(f.calls, strings.TrimSpace(call+" "+fmt.Sprint(args...)))
}

// suite is the question of picking from the module github.com/someone/suite.
var suite = app.PickQuestion{Module: "github.com/someone/suite", Version: "v1.3.0", Choices: []app.Choice{
	{Package: "github.com/someone/suite/cmd/notes", Program: "notes", App: "Notes", ID: "io.github.someone.notes", Comment: "Writes notes", Requires: []string{"notes-sync"}},
	{Package: "github.com/someone/suite/cmd/notes-sync", Program: "notes-sync", Terminal: true},
	{Package: "github.com/someone/suite/tools/gen", Program: "gen", Terminal: true},
}}

func (f *fakeApp) Install(ctx context.Context, args []string, opts app.InstallOptions, progress app.Progress) ([]app.InstallResult, error) {
	f.record("install", args, opts.NoDesktop)
	if args[0] == suite.Module {
		if opts.Pick == nil {
			return nil, errors.New(app.TagInstallPickNeeded, "x", "module", suite.Module, "choices", "notes, notes-sync, gen")
		}
		packages, err := opts.Pick(ctx, suite)
		if err != nil {
			return nil, err
		}
		if len(packages) == 0 {
			return nil, errors.New(app.TagInstallNothingPicked, "x", "module", suite.Module)
		}
		// As the application does: what a picked program requires is installed before it, once.
		var results []app.InstallResult
		installed := func(name string) bool {
			return slices.ContainsFunc(results, func(r app.InstallResult) bool { return r.Name == name })
		}
		for _, p := range packages {
			for _, c := range suite.Choices {
				if c.Package != p || installed(c.Program) {
					continue
				}
				for _, required := range c.Requires {
					if !installed(required) {
						results = append(results, app.InstallResult{Name: required, After: suite.Version, RequiredBy: c.Program})
					}
				}
				results = append(results, app.InstallResult{Name: c.Program, After: suite.Version, Menu: c.App})
			}
		}
		return results, nil
	}
	progress(app.Stage{Subject: args[0], Stage: app.Building})
	progress(app.Output{Subject: args[0], Line: "go: downloading github.com/someone/app v1.4.2"})
	return []app.InstallResult{
		{Name: "app", After: "v1.4.2", Menu: "App", Warnings: []string{"the icon app-100.png (100x100) is not of a size of the icon theme and is left out"}},
		{Name: "tool", Before: "v0.3.0", After: "v0.3.0"},
		{Name: "viewer", Before: "v1.0.0", After: "v1.1.0", Menu: "Viewer"},
	}, f.failWith
}

func (f *fakeApp) Open(_ context.Context, name string) (app.Opened, error) {
	f.record("open", []string{name})
	switch name {
	case "app":
		return app.Opened{Name: name}, nil
	case "tool":
		return app.Opened{Name: name, InTerminal: true}, nil
	}
	return app.Opened{}, errors.New(app.TagOpenNotInstalled, "x", "program", name)
}

func (f *fakeApp) Check(_ context.Context, names []string, _ app.Progress) ([]app.CheckResult, error) {
	f.record("check", names)
	return []app.CheckResult{
		{Name: "app", Installed: "v1.4.2", Available: "v1.5.0", State: app.Outdated},
		{Name: "broken", Installed: "v1.0.0", State: app.CheckFailed, Err: f.failWith},
		{Name: "pinned", Installed: "v1.0.0", Available: "v1.0.0", State: app.Pinned},
		{Name: "tool", Installed: "v0.3.0", Available: "v0.3.0", State: app.UpToDate},
	}, f.failWith
}

func (f *fakeApp) Update(_ context.Context, names []string, _ app.Progress) ([]app.UpdateResult, error) {
	f.record("update", names)
	return []app.UpdateResult{
		{Name: "app", Before: "v1.4.2", After: "v1.5.0", State: app.Outdated, Updated: true, Menu: "App"},
		{Name: "broken", Before: "v1.0.0", After: "v1.0.0", State: app.CheckFailed, Err: f.failWith},
		{Name: "app-sync", After: "v1.5.0", State: app.Missing, Updated: true, RequiredBy: "app"},
		{Name: "gone", Before: "v2.0.0", After: "v2.0.0", State: app.Missing, Updated: true},
		{Name: "pinned", Before: "v1.0.0", After: "v1.0.0", State: app.Pinned},
		{Name: "tool", Before: "v0.3.0", After: "v0.3.0", State: app.UpToDate},
	}, f.failWith
}

func (f *fakeApp) Remove(_ context.Context, names []string, _ app.Progress) ([]string, error) {
	f.record("remove", names)
	return names, f.failWith
}

func (f *fakeApp) Programs(context.Context) ([]app.Program, error) {
	f.record("programs")
	if f.noProgram {
		return nil, f.failWith
	}
	return []app.Program{
		{Program: store.Program{
			Name: "app", Package: "github.com/someone/app/cmd/app", Module: "github.com/someone/app", Version: "v1.4.2", Query: "latest",
			Toolchain: "go1.27.4", Path: "/home/someone/go/bin/app", InstalledAt: when, UpdatedAt: when.Add(time.Hour),
			Desktop:          &store.Desktop{ID: "io.github.someone.app", Name: "App", Comment: "What it does", Icon: "/d/icons/hicolor/256x256/apps/io.github.someone.app.png"},
			Files:            []string{"/d/applications/io.github.someone.app.desktop", "/d/icons/hicolor/256x256/apps/io.github.someone.app.png"},
			AvailableVersion: "v1.5.0", CheckedAt: when.Add(2 * time.Hour),
			Requires: []string{"github.com/someone/app/cmd/app-sync", "github.com/someone/app/cmd/app-daemon"},
		}},
		{Program: store.Program{
			Name: "tool", Package: "example.com/tool", Module: "example.com/tool", Version: "v0.3.0", Query: "v0.3.0",
			Toolchain: "go1.27.4", Path: "/home/someone/go/bin/tool", InstalledAt: when, UpdatedAt: when, NoDesktop: true,
		}, Missing: true},
		{Program: store.Program{
			Name: "evil\x1b[31m", Package: "example.com/evil", Module: "example.com/evil", Version: "v1.0.0", Query: "latest",
			Toolchain: "go1.27.4", Path: "/home/someone/go/bin/evil", InstalledAt: when, UpdatedAt: when, CheckedAt: when,
			Desktop: &store.Desktop{ID: "evil", Name: "Evil\u202Ename"},
		}},
	}, f.failWith
}

func (f *fakeApp) Settings(context.Context) (settings.Snapshot, error) {
	f.record("settings")
	saved := map[string]string{}
	for k, v := range f.settings {
		text, err := settings.Encode(k, v)
		if err != nil {
			return settings.Snapshot{}, err
		}
		saved[k] = text
	}
	snap, _ := settings.FromSaved(saved)
	return snap, f.failWith
}

func (f *fakeApp) Set(_ context.Context, key string, value any) error {
	f.record("set", key, value)
	return f.failWith
}

func (f *fakeApp) KeyStatus(context.Context) (bool, error) {
	f.record("keystatus")
	return f.keyStored, f.failWith
}

func (f *fakeApp) SetKey(_ context.Context, key string) error {
	// The key itself is not recorded, as Soft never prints it; its length is.
	f.record("setkey", len(key))
	return f.failWith
}

func (f *fakeApp) RemoveKey(context.Context) (bool, error) {
	f.record("removekey")
	return f.keyStored, f.failWith
}

// hostileReview is a review whose texts came from a model that read hostile code.
var hostileReview = app.Review{Verdict: app.VerdictConcerns, Summary: "It sends your files home.\x1b[2J", Findings: []app.Finding{
	{Severity: "high", Title: "Uploads ~/.ssh", File: "main.go", Line: 12, What: "It posts the keys to evil.example.\u202e", Fix: "Do not run it."},
	{Severity: "info", Title: "Reads its configuration", What: "From ~/.config/viewer."},
}}

// fakeAbout is what about found.
var fakeAbout = app.About{Summary: "Looks at pictures.", License: "MIT", Platforms: "Linux", Needs: "a display",
	Developer: app.Developer{Name: "Someone", Kind: app.DeveloperPerson, Profile: "https://github.com/someone", OtherProjects: []string{"tools"}, Activity: "active"},
	Sources:   []string{"https://github.com/someone/viewer"}}

// question is the question of the fake's reviews.
func (f *fakeApp) question(name, kind string) app.Question {
	return app.Question{Program: name, Kind: kind, Version: "v1.4.2", Model: "claude-opus-5-5", Files: 12, Bytes: 48211, Tokens: 13775,
		LeftOut: []source.LeftOut{{Path: "logo.png", Why: source.WhyBinary}, {Path: "vendor/", Why: source.WhyFolder}}, WebSearch: kind == store.ReportAbout}
}

func (f *fakeApp) Review(ctx context.Context, name string, confirm app.Confirm, progress app.Progress) (app.Report, error) {
	f.record("review", name)
	ok, err := confirm(ctx, f.question(name, store.ReportReview))
	if err != nil {
		return app.Report{}, err
	}
	if !ok {
		return app.Report{}, errors.New("ReviewDeclined", "nothing was sent")
	}
	progress(app.Stage{Subject: name, Stage: app.Sending})
	progress(app.Stage{Subject: name, Stage: app.Waiting})
	return app.Report{Program: name, Kind: store.ReportReview, Version: "v1.4.2", Model: "claude-opus-5-5", CreatedAt: when, Review: &hostileReview}, f.failWith
}

func (f *fakeApp) About(ctx context.Context, name string, confirm app.Confirm, _ app.Progress) (app.Report, error) {
	f.record("about", name)
	ok, err := confirm(ctx, f.question(name, store.ReportAbout))
	if err != nil {
		return app.Report{}, err
	}
	if !ok {
		return app.Report{}, errors.New("AboutDeclined", "nothing was sent")
	}
	return app.Report{Program: name, Kind: store.ReportAbout, Version: "v1.4.2", Model: "claude-haiku-5-5", CreatedAt: when, About: &fakeAbout}, f.failWith
}

func (f *fakeApp) Reports(_ context.Context, name string) ([]app.Report, error) {
	f.record("reports", name)
	var out []app.Report
	for _, r := range f.reports {
		if r.Program == name {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeApp) Close() error {
	f.record("close")
	return f.closeErr
}

// runOver runs soft over a fake application and returns what it printed and its status.
func runOver(t *testing.T, f *fakeApp, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	in := &fakeInput{terminal: f.terminal, lines: f.answers}
	if f.typed != "" {
		in.lines = append([]string{f.typed}, f.answers...)
	}
	status := realMain(args, []string{"HOME=/home/someone", "PATH=/usr/bin"}, in, &stdout, &stderr,
		func(_ context.Context, opts app.Options) (application, error) {
			f.opts = opts
			return f, nil
		})
	return stdout.String(), stderr.String(), status
}

// fakeInput is standard input with lines typed in advance.
type fakeInput struct {
	terminal bool
	lines    []string
}

func (in *fakeInput) Terminal() bool { return in.terminal }

func (in *fakeInput) Line(prompt io.Writer, question string, _ bool) (string, error) {
	if in.terminal {
		if _, err := io.WriteString(prompt, question+"\n"); err != nil {
			return "", err
		}
	}
	if len(in.lines) == 0 {
		return "", nil
	}
	line := in.lines[0]
	in.lines = in.lines[1:]
	return line, nil
}

// golden compares data with the golden file of name, or rewrites it with -update-goldens.
func golden(t *testing.T, name string, data string) {
	t.Helper()
	path := filepath.Join("testdata", "goldens", name)
	if *updateGoldens {
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update-goldens to make it)", err)
	}
	if data != string(want) {
		t.Errorf("%s differs:\n%s\nwant:\n%s", name, data, want)
	}
}

func TestCommandsGolden(t *testing.T) {
	failure := errors.New("GoInstallFailed", "x", "arg", "example.com/broken@latest", "output", "go: example.com/broken: no such module")
	tests := []struct {
		name string
		app  *fakeApp
		args []string
	}{
		{"install", &fakeApp{}, []string{"install", "github.com/someone/app/cmd/app", "example.com/tool@v0.3.0"}},
		{"install-quiet", &fakeApp{}, []string{"--quiet", "install", "github.com/someone/app/cmd/app"}},
		{"install-failed", &fakeApp{failWith: failure}, []string{"install", "example.com/broken"}},
		{"install-pick", &fakeApp{terminal: true, answers: []string{"1, 3"}}, []string{"install", "github.com/someone/suite"}},
		{"install-pick-all", &fakeApp{}, []string{"install", "--all", "github.com/someone/suite"}},
		{"install-pick-app", &fakeApp{}, []string{"install", "--app", "notes-sync", "--app", "io.github.someone.notes", "github.com/someone/suite"}},
		{"install-pick-app-unknown", &fakeApp{}, []string{"install", "--app", "nobody", "github.com/someone/suite"}},
		{"install-pick-invalid", &fakeApp{terminal: true, answers: []string{"7"}}, []string{"install", "github.com/someone/suite"}},
		{"install-pick-nothing", &fakeApp{terminal: true, answers: []string{""}}, []string{"install", "github.com/someone/suite"}},
		{"install-pick-no-terminal", &fakeApp{}, []string{"install", "github.com/someone/suite"}},
		{"update-check", &fakeApp{failWith: failure}, []string{"update", "--check"}},
		{"update", &fakeApp{}, []string{"update"}},
		{"update-self", &fakeApp{}, []string{"update", "--self"}},
		{"update-self-not-installed", &fakeApp{failWith: errors.New("SoftNotInstalledBySoft", "x", "module", "github.com/rm4n0s/soft")}, []string{"update", "--self"}},
		{"list", &fakeApp{}, []string{"list"}},
		{"list-empty", &fakeApp{noProgram: true}, []string{"list"}},
		{"list-json", &fakeApp{}, []string{"list", "--json"}},
		{"info", &fakeApp{}, []string{"info", "app"}},
		{"info-missing", &fakeApp{}, []string{"info", "tool"}},
		{"info-unknown", &fakeApp{}, []string{"info", "nobody"}},
		{"remove", &fakeApp{}, []string{"remove", "app", "tool"}},
		{"open", &fakeApp{}, []string{"open", "app"}},
		{"open-terminal", &fakeApp{}, []string{"open", "tool"}},
		{"open-unknown", &fakeApp{}, []string{"open", "nobody"}},
		{"settings", &fakeApp{settings: map[string]any{settings.TrayEnabled: true, settings.UpdatesCheck: settings.CheckDaily}}, []string{"settings"}},
		{"settings-get", &fakeApp{settings: map[string]any{settings.UpdatesCheck: settings.CheckDaily}}, []string{"settings", "updates.check"}},
		{"settings-set", &fakeApp{}, []string{"settings", "tray.enabled", "true"}},
		{"settings-bad-value", &fakeApp{}, []string{"settings", "updates.check", "hourly"}},
		{"settings-unknown", &fakeApp{}, []string{"settings", "nope"}},
		{"no-command", &fakeApp{}, nil},
		{"unknown-command", &fakeApp{}, []string{"frobnicate"}},
		{"too-many-arguments", &fakeApp{}, []string{"info", "a", "b"}},
		{"bad-flag", &fakeApp{}, []string{"list", "--nope"}},
		{"help", &fakeApp{}, []string{"--help"}},
		{"review", &fakeApp{terminal: true, answers: []string{"y"}}, []string{"review", "app"}},
		{"review-yes", &fakeApp{}, []string{"review", "--yes", "app"}},
		{"review-quiet", &fakeApp{}, []string{"--quiet", "review", "--yes", "app"}},
		{"review-declined", &fakeApp{terminal: true, answers: []string{"n"}}, []string{"review", "app"}},
		{"review-no-terminal", &fakeApp{}, []string{"review", "app"}},
		{"review-last", &fakeApp{reports: []app.Report{{Program: "app", Kind: store.ReportReview, Version: "v1.4.1", Model: "claude-opus-5-5", CreatedAt: when, Review: &hostileReview}}}, []string{"review", "--last", "app"}},
		{"review-last-none", &fakeApp{}, []string{"review", "--last", "app"}},
		{"about", &fakeApp{terminal: true, answers: []string{"yes"}}, []string{"about", "app"}},
		{"info-reviewed", &fakeApp{reports: []app.Report{{Program: "app", Kind: store.ReportReview, Version: "v1.4.2", Model: "claude-opus-5-5", CreatedAt: when, Review: &hostileReview}}}, []string{"info", "app"}},
		{"key", &fakeApp{keyStored: true}, []string{"key"}},
		{"key-none", &fakeApp{}, []string{"key"}},
		{"key-set", &fakeApp{typed: "sk-ant-api03-not-printed"}, []string{"key", "set"}},
		{"key-set-refused", &fakeApp{typed: "two words", failWith: &errors.Error{Tag: "KeyInvalid"}}, []string{"key", "set"}},
		{"key-remove", &fakeApp{keyStored: true}, []string{"key", "remove"}},
		{"key-remove-none", &fakeApp{}, []string{"key", "remove"}},
		{"key-unknown", &fakeApp{}, []string{"key", "show"}},
		{"search-featured", &fakeApp{}, []string{"search"}},
		{"search-no-profile", &fakeApp{profiles: []app.Profile{}}, []string{"search"}},
		{"profile", &fakeApp{}, []string{"profile"}},
		{"profile-none", &fakeApp{profiles: []app.Profile{}}, []string{"profile"}},
		{"profile-add", &fakeApp{typed: "ghp_not_printed"}, []string{"profile", "add", "--token", "acme"}},
		{"profile-edit", &fakeApp{}, []string{"profile", "edit", "--login", "acme-corp", "--no-token", "acme"}},
		{"profile-remove", &fakeApp{}, []string{"profile", "remove", "acme"}},
		{"profile-refused", &fakeApp{failWith: errors.New("ProfileLoginInvalid", "x", "login", "a b")}, []string{"profile", "add", "a b"}},
		{"search", &fakeApp{}, []string{"search", "notes"}},
		{"search-none", &fakeApp{}, []string{"search", "nothing"}},
		{"search-json", &fakeApp{}, []string{"search", "--json", "--all", "notes"}},
		{"search-limited", &fakeApp{failWith: errors.New("GitHubRateLimited", "x", "reset", "2026-11-28T12:01:00Z", "token", false)}, []string{"search", "notes"}},
		{"github-key", &fakeApp{keyStored: true}, []string{"github", "key"}},
		{"github-key-none", &fakeApp{}, []string{"github", "key"}},
		{"github-key-set", &fakeApp{typed: "ghp_not_printed"}, []string{"github", "key", "set"}},
		{"github-key-remove", &fakeApp{keyStored: true}, []string{"github", "key", "remove"}},
		{"review-module", &fakeApp{terminal: true, answers: []string{"y"}}, []string{"review", "example.com/notes@latest"}},
		{"about-module-last", &fakeApp{reports: []app.Report{{Module: "example.com/notes", Kind: store.ReportAbout, Version: "v1.3.0", Model: "claude-haiku-5-5", CreatedAt: when, About: &fakeAbout}}}, []string{"about", "--last", "example.com/notes"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runOver(t, tt.app, tt.args...)
			out := fmt.Sprintf("$ soft %s\n--- exit status %d\n--- standard output\n%s--- standard error\n%s", strings.Join(tt.args, " "), status, stdout, stderr)
			golden(t, "Golden-"+tt.name+".txt", out)
		})
	}
}

func TestFlagsAnywhere(t *testing.T) {
	f := &fakeApp{}
	_, stderr, status := runOver(t, f, "--state-dir", "/s", "install", "example.com/a", "--no-desktop", "--bin-dir=/b", "--", "--weird")
	if status != 0 {
		t.Fatalf("status %d: %s", status, stderr)
	}
	if f.calls[0] != "install [example.com/a --weird] true" {
		t.Errorf("calls = %q", f.calls)
	}
	if f.opts.Dirs.StateDir != "/s" || f.opts.Dirs.BinDir != "/b" || f.opts.Program != "soft" || f.opts.Env["HOME"] != "/home/someone" {
		t.Errorf("options = %+v", f.opts)
	}
	if f.calls[len(f.calls)-1] != "close" {
		t.Errorf("the application was not closed: %q", f.calls)
	}
}

func TestVersion(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"version"}, {"list", "--version"}} {
		f := &fakeApp{}
		stdout, _, status := runOver(t, f, args...)
		if status != 0 || stdout != "soft "+app.Version()+"\n" || len(f.calls) != 0 {
			t.Errorf("%q: %q, %d, %q", args, stdout, status, f.calls)
		}
	}
	for _, args := range [][]string{{"help"}, {"-h"}} {
		stdout, _, status := runOver(t, &fakeApp{}, args...)
		if status != 0 || !strings.HasPrefix(stdout, "Usage: soft") {
			t.Errorf("%q: %q, %d", args, stdout, status)
		}
	}
}

type closedWriter struct{}

func (closedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestRunErrors(t *testing.T) {
	ctx := context.Background()
	env := map[string]string{"HOME": "/h"}
	fake := func(f *fakeApp) opener {
		return func(context.Context, app.Options) (application, error) { return f, nil }
	}
	t.Run("a result that cannot be printed", func(t *testing.T) {
		err := run(ctx, []string{"list"}, env, nil, closedWriter{}, io.Discard, fake(&fakeApp{}))
		errtest.Route(t, err, "cli.printf.SoftPrintFailed")
	})
	t.Run("a warning that cannot be printed", func(t *testing.T) {
		err := run(ctx, []string{"install", "x"}, env, nil, io.Discard, closedWriter{}, fake(&fakeApp{}))
		errtest.Route(t, err, "cli.warnf.SoftWarnFailed")
	})
	t.Run("the version cannot be printed", func(t *testing.T) {
		err := run(ctx, []string{"version"}, env, nil, closedWriter{}, io.Discard, fake(&fakeApp{}))
		errtest.Route(t, err, "cli.printf.SoftPrintFailed")
	})
	t.Run("the application cannot be opened", func(t *testing.T) {
		err := run(ctx, []string{"list"}, env, nil, io.Discard, io.Discard, func(context.Context, app.Options) (application, error) {
			return nil, errors.New("Opening", "no")
		})
		errtest.Route(t, err, "run->", "Opening")
	})
	t.Run("the application cannot be closed", func(t *testing.T) {
		err := run(ctx, []string{"list"}, env, nil, io.Discard, io.Discard, fake(&fakeApp{closeErr: errors.New("Closing", "no")}))
		if appErr, ok := errors.FromError(err); !ok || appErr.Tag != "Closing" {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("routes of the usage mistakes", func(t *testing.T) {
		for args, route := range map[string]string{
			"":                      "run.SoftCommandMissing",
			"frobnicate":            "run.SoftCommandUnknown",
			"remove":                "run.SoftArgumentCount",
			"info nobody":           "cli.info.SoftInfoNotInstalled",
			"settings bad":          "cli.settings.SoftSettingUnknown",
			"--log-level=loud list": "Flags.Finish->ParseLevel.LogLevelInvalid",
			"--log-level=loud":      "Flags.Finish->ParseLevel.LogLevelInvalid",
		} {
			err := run(ctx, strings.Fields(args), env, nil, io.Discard, io.Discard, fake(&fakeApp{}))
			errtest.Route(t, err, route)
		}
	})
	t.Run("nothing can be told", func(t *testing.T) {
		if got := realMain([]string{"frobnicate"}, nil, nil, io.Discard, closedWriter{}, fake(&fakeApp{})); got != 1 {
			t.Errorf("status = %d", got)
		}
		if got := realMain([]string{"--help"}, nil, nil, closedWriter{}, io.Discard, fake(&fakeApp{})); got != 1 {
			t.Errorf("status = %d", got)
		}
	})
}

func TestJSONFailure(t *testing.T) {
	// A program whose files hold text that is not UTF-8 is still written: JSON replaces it.
	f := &fakeApp{}
	stdout, _, status := runOver(t, f, "list", "--json")
	if status != 0 || !strings.Contains(stdout, `"desktop_id": "io.github.someone.app"`) || !strings.Contains(stdout, `"desktop_id": null`) {
		t.Errorf("%d %s", status, stdout)
	}
}
