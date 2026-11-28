package tui

import (
	"context"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/github"
	"github.com/rm4n0s/soft/internal/core/manifest"
)

// discoverFake is the fake application with the fixed programs and search results.
func discoverFake() *apptest.Fake {
	fake := apptest.NewFake(apptest.Programs())
	fake.SetResults(apptest.Results())
	return fake
}

func TestDiscoverGolden(t *testing.T) {
	fake := discoverFake()
	h := newHarness(t, fake, 80, 24)
	h.press("/")
	h.checkSize(80, 24)
	golden(t, "discover-featured", h.screen())
	if x, y, ok := h.m.cursor(); !ok || x != len("Search: ") || y != 2 {
		t.Errorf("cursor %d,%d,%v", x, y, ok)
	}
	h.typeText("notes tool")
	h.press("enter", "down", "down")
	h.checkSize(80, 24)
	golden(t, "discover-results", h.screen())
	calls(t, fake, "FromProfiles", "Inspect all", "Search notes tool soft-app", "Inspect")
	h.press("esc", "/")
	if h.m.mode != modeDiscover || len(h.m.disc.results) != 2 {
		t.Errorf("Discover did not keep its results: mode %d, %d results", h.m.mode, len(h.m.disc.results))
	}
	calls(t, fake, "FromProfiles", "Inspect all", "Search notes tool soft-app", "Inspect") // read once
}

func TestDiscoverAllAndNoResults(t *testing.T) {
	fake := discoverFake()
	h := newHarness(t, fake, 80, 24)
	h.press("/", "tab")
	if !h.m.disc.all || !strings.Contains(h.screen(), "GitHub, all Go repositories") || !strings.Contains(h.screen(), "All Go repositories (6 repositories of 46)") {
		t.Errorf("the screen after Tab:\n%s", h.screen())
	}
	h.typeText("nothing-matches")
	h.press("enter")
	golden(t, "discover-none", h.screen())
	h.press("tab")
	calls(t, fake, "FromProfiles", "Inspect all", "Search  all", "Inspect", "Search nothing-matches all", "Inspect", "Search nothing-matches soft-app", "Inspect")
}

func TestDiscoverRateLimited(t *testing.T) {
	fake := discoverFake()
	fake.OnFromProfiles = func(context.Context) (app.Results, error) {
		return app.Results{}, errors.New(github.TagRateLimited, "x", "reset", "2026-11-27T12:01:00Z", "token", false)
	}
	h := newHarness(t, fake, 80, 24)
	h.press("/")
	errtest.Route(t, h.m.lastErr, "GitHubRateLimited")
	golden(t, "discover-limited", h.screen())
}

func TestDiscoverKeys(t *testing.T) {
	fake := discoverFake()
	h := newHarness(t, fake, 80, 24)
	h.press("/", "enter") // the featured list again: an empty field among soft-app repositories
	h.typeText("o")       // four of the fixed results have an "o"
	h.press("enter")
	steps := []struct {
		key      string
		inList   bool
		selected int
	}{
		{"down", true, 0}, {"down", true, 1}, {"j", true, 2}, {"end", true, 3}, {"down", true, 3}, {"pgup", true, 0},
		{"pgdown", true, 3}, {"home", true, 0}, {"k", false, 0}, {"down", true, 0}, {"/", false, 0},
	}
	for _, s := range steps {
		h.press(s.key)
		if h.m.disc.inList != s.inList || h.m.disc.selected != s.selected {
			t.Errorf("after %s: in the list %v, selected %d; want %v, %d", s.key, h.m.disc.inList, h.m.disc.selected, s.inList, s.selected)
		}
	}
	h.press("backspace", "x", "ctrl+u")
	if len(h.m.disc.field) != 0 {
		t.Errorf("the field holds %q", string(h.m.disc.field))
	}
	h.send(tea.PasteMsg{Content: "a\nb\x1b"})
	if string(h.m.disc.field) != "a b" {
		t.Errorf("a paste made %q", string(h.m.disc.field))
	}
	h.press("esc")
	if h.m.mode != modeList {
		t.Errorf("mode %d after Esc", h.m.mode)
	}
	h.press("/", "down", "q")
	if !h.quit {
		t.Error("q in the results does not quit")
	}
}

func TestInstallFromDiscover(t *testing.T) {
	fake := discoverFake()
	fake.SetModule(app.PickQuestion{Module: "example.org/notes", Version: "v1.3.0", Choices: apptest.Notes().Choices})
	h := newHarness(t, fake, 80, 24)
	h.press("/")
	h.typeText("notes")
	h.press("enter", "down")
	h.pressNoWait("enter")
	h.until(func() bool { return h.m.mode == modePick })
	h.pressNoWait("space")
	h.press("enter")
	calls(t, fake, "FromProfiles", "Inspect all", "Search notes soft-app", "Inspect", "Install example.org/notes", "Picked example.com/notes/cmd/notes@v1.3.0")
	if h.m.mode != modeList || !strings.Contains(h.screen(), "installed notes v1.0.0") {
		t.Errorf("mode %d:\n%s", h.m.mode, h.screen())
	}
}

func TestAResultWithoutAModule(t *testing.T) {
	fake := discoverFake()
	h := newHarness(t, fake, 80, 24)
	h.press("/")
	h.typeText("away")
	h.press("enter", "down", "enter")
	errtest.Route(t, h.m.lastErr, "Result.InstallModule.GitHubNoModule")
	if h.m.mode != modeDiscover || !strings.Contains(h.screen(), "has no go.mod that Soft can read") {
		t.Errorf("mode %d:\n%s", h.m.mode, h.screen())
	}
	h.press("r")
	errtest.Route(t, h.m.lastErr, "Result.InstallModule.GitHubNoModule")
}

func TestAReviewFromDiscover(t *testing.T) {
	fake := discoverFake()
	h := newHarness(t, fake, 80, 30)
	h.press("/")
	h.typeText("notes")
	h.press("enter", "down")
	h.pressNoWait("r")
	h.until(func() bool { return h.m.mode == modeAsk })
	if !strings.Contains(h.screen(), "the source of example.org/notes v1.0.0") {
		t.Errorf("the question:\n%s", h.screen())
	}
	h.press("y")
	if h.m.mode != modeReport || !strings.Contains(h.screen(), "Review of example.org/notes v1.0.0") {
		t.Fatalf("mode %d:\n%s", h.m.mode, h.screen())
	}
	h.press("esc")
	if h.m.mode != modeDiscover {
		t.Errorf("the report went back to mode %d, not Discover", h.m.mode)
	}
	h.pressNoWait("a")
	h.until(func() bool { return h.m.mode == modeAsk })
	h.press("n")
	if h.m.mode != modeDiscover || !strings.Contains(h.screen(), "Nothing was sent.") {
		t.Errorf("mode %d after a no:\n%s", h.m.mode, h.screen())
	}
	calls(t, fake, "FromProfiles", "Inspect all", "Search notes soft-app", "Inspect", "ReviewModule example.org/notes", "AboutModule example.org/notes")
	// A review of an installed program still goes back to the list.
	h.press("esc")
	h.pressNoWait("r")
	h.until(func() bool { return h.m.mode == modeAsk })
	h.press("y", "esc")
	if h.m.mode != modeList {
		t.Errorf("the report of an installed program went back to mode %d", h.m.mode)
	}
}

func TestOneOperationAtATimeInDiscover(t *testing.T) {
	fake := discoverFake()
	fake.Hold()
	h := newHarness(t, fake, 80, 24)
	h.pressNoWait("c")
	h.until(func() bool { return h.m.op != nil && h.m.op.stage.Stage != "" })
	h.pressNoWait("/")
	h.until(func() bool { return len(h.m.disc.results) > 0 })
	h.pressNoWait("down", "enter")
	if !strings.Contains(h.screen(), "one thing at a time") {
		t.Errorf("the screen:\n%s", h.screen())
	}
	h.pressNoWait("r")
	if !strings.Contains(h.screen(), "one thing at a time") {
		t.Errorf("the screen:\n%s", h.screen())
	}
	fake.Release()
	h.settle()
}

func TestAnOlderSearchIsLeftOut(t *testing.T) {
	h := newHarness(t, discoverFake(), 80, 24)
	h.press("/")
	h.send(discoverMsg{seq: h.m.disc.seq - 1, title: "old", results: apptest.Results()[:1]})
	if h.m.disc.title == "old" {
		t.Error("an older search's answer was taken")
	}
}

func TestTheTokenField(t *testing.T) {
	const token = "ghp_secret_token"
	fake := discoverFake()
	h := newHarness(t, fake, 80, 24)
	h.press("s", "end", "up", "enter")
	if h.m.mode != modeKey || h.m.secret != secretToken {
		t.Fatalf("mode %d, secret %d", h.m.mode, h.m.secret)
	}
	h.typeText(token)
	keyNever(t, h, token)
	if !strings.Contains(h.screen(), "Token: "+strings.Repeat("•", len(token))) || !strings.Contains(h.screen(), "Type or paste the token") {
		t.Errorf("the field:\n%s", h.screen())
	}
	if x, _, ok := h.m.cursor(); !ok || x != len("Token: ")+len(token) {
		t.Errorf("cursor %d", x)
	}
	h.press("enter")
	keyNever(t, h, token)
	if fake.GitHubToken() != token || fake.Key() != "" || !strings.Contains(h.screen(), "The GitHub token is stored in the keyring.") {
		t.Fatalf("token %q, key %q:\n%s", fake.GitHubToken(), fake.Key(), h.screen())
	}
	if !strings.Contains(h.screen(), "GitHub token             stored") {
		t.Errorf("the row does not say it is stored:\n%s", h.screen())
	}
	h.press("enter", "enter")
	if fake.GitHubToken() != "" || !strings.Contains(h.screen(), "The GitHub token was removed from the keyring.") {
		t.Errorf("token %q:\n%s", fake.GitHubToken(), h.screen())
	}
	h.press("enter", "enter")
	if !strings.Contains(h.screen(), "No GitHub token was stored in the keyring.") {
		t.Errorf("the screen:\n%s", h.screen())
	}
}

func TestAHostileResultIsMadeSafe(t *testing.T) {
	fake := apptest.NewFake(apptest.Programs())
	fake.SetResults(hostileResults())
	h := newHarness(t, fake, 80, 24)
	h.press("/")
	h.typeText("e")
	h.press("enter", "down", "down")
	// screen fails the test on any escape sequence that is not a style.
	if screen := h.screen(); !strings.Contains(screen, "someone/notes") || !strings.Contains(screen, "someone/evil") {
		t.Errorf("the hostile results are not drawn:\n%s", screen)
	} // screen fails the test on any escape sequence that is not a style
	for _, bad := range []string{"\u202e", "\a"} {
		if strings.Contains(h.m.View().Content, bad) {
			t.Errorf("the Discover page has %q", bad)
		}
	}
	h.checkSize(80, 24)
}

// hostileResults are the fixed results with an escape sequence, a bidi override and a bell in
// every text a stranger wrote: a description, a license, a module, an app's name and a refusal.
func hostileResults() []app.Result {
	evil := "\x1b[2J\u202e\u0007"
	rs := apptest.Results()
	rs[1].Description = "Writes notes" + evil + strings.Repeat(" long", 100)
	rs[1].License = "MIT" + evil
	rs[1].Module = "example.org/notes" + evil
	rs[1].Apps[0].Name = "Notes" + evil
	rs[3].Refused = &errors.Error{Tag: manifest.TagCmdInvalid, Metadata: map[string]any{"app": 1, "cmd": "./" + evil}}
	return rs
}

func TestTheProfilesListIsAllOfItInTheTUI(t *testing.T) {
	fake := discoverFake()
	var many []app.Result
	for i := range 45 {
		many = append(many, app.Result{Repo: github.Repo{Owner: "rm4n0s", Name: "app" + strconv.Itoa(i), DefaultBranch: "main"}})
	}
	fake.OnFromProfiles = func(context.Context) (app.Results, error) {
		return app.Results{Total: 1200, Results: many, Cut: true}, nil
	}
	h := newHarness(t, fake, 80, 24)
	h.press("/")
	calls(t, fake, "FromProfiles", "Inspect all") // the files of all of them are read
	if len(h.m.disc.results) != 45 {
		t.Errorf("%d results are listed", len(h.m.disc.results))
	}
	golden(t, "discover-cut", h.screen())
	h.press("down", "end")
	if !strings.Contains(h.screen(), "rm4n0s/app44") {
		t.Errorf("the last result is not reached:\n%s", h.screen())
	}
}

func TestDiscoverSaysWhatTheTokensRead(t *testing.T) {
	fake := discoverFake()
	fake.OnFromProfiles = func(context.Context) (app.Results, error) {
		return app.Results{Total: 1, Results: apptest.Results()[:1], Tokens: []app.TokenFound{{Login: "rm4n0s", Results: 7}}}, nil
	}
	h := newHarness(t, fake, 80, 24)
	h.press("/")
	if !strings.Contains(h.screen(), "rm4n0s: its token reads no private repository.") {
		t.Errorf("the page does not say what the token reads:\n%s", h.screen())
	}
	golden(t, "discover-token-reads-none", h.screen())
}
