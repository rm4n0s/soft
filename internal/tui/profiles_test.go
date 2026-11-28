package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
)

// profilesFake is the Discover fake with two profiles, the second with a token.
func profilesFake() *apptest.Fake {
	fake := discoverFake()
	fake.SetProfiles([]app.Profile{{Login: "rm4n0s"}, {Login: "someone", HasToken: true}})
	return fake
}

// changes are the calls of a fake that change something, without the reads.
func changes(fake *apptest.Fake) []string {
	var out []string
	for _, c := range fake.Calls() {
		if strings.HasPrefix(c, "AddProfile") || strings.HasPrefix(c, "EditProfile") || strings.HasPrefix(c, "RemoveProfile") || c == "FromProfiles" {
			out = append(out, c)
		}
	}
	return out
}

func TestProfilesGolden(t *testing.T) {
	const secret = "ghp_secret_token"
	fake := profilesFake()
	h := newHarness(t, fake, 80, 24)
	h.press("/")
	golden(t, "discover-profiles", h.screen())
	h.press("ctrl+p")
	golden(t, "profiles", h.screen())
	h.press("a")
	h.typeText("acme")
	h.press("tab")
	h.typeText(secret)
	golden(t, "profiles-add", h.screen())
	if strings.Contains(h.screen(), secret) || strings.Contains(strings.Join(fake.Calls(), " "), secret) {
		t.Fatal("the token is drawn or recorded")
	}
	h.press("enter")
	if fake.ProfileToken("acme") != secret || h.m.prof.form != nil {
		t.Errorf("the token stored is %q; the form %v", fake.ProfileToken("acme"), h.m.prof.form)
	}
	if !strings.Contains(h.screen(), "Added the profile acme.") || !strings.Contains(h.screen(), "acme") {
		t.Errorf("the page after the add:\n%s", h.screen())
	}
	h.press("down") // someone, who has a token
	if !strings.Contains(h.screen(), "t remove token") {
		t.Errorf("the keys of a profile with a token lack t:\n%s", h.screen())
	}
	h.press("e")
	golden(t, "profiles-edit", h.screen())
	h.press("esc", "t") // t on the list removes the token at once
	if !strings.Contains(h.screen(), "Removed the token of someone.") {
		t.Errorf("the page after t:\n%s", h.screen())
	}
	h.press("d")
	golden(t, "profiles-remove", h.screen())
	h.press("y")
	h.press("esc")
	want := []string{"FromProfiles", "AddProfile acme token", "EditProfile someone  no token", "RemoveProfile someone", "FromProfiles"}
	if got := changes(fake); !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
	if got, _ := fake.Profiles(context.Background()); len(got) != 2 || got[0].Login != "rm4n0s" || got[1].Login != "acme" || !got[1].HasToken {
		t.Errorf("profiles %+v", got)
	}
}

func TestProfilesKeys(t *testing.T) {
	fake := profilesFake()
	h := newHarness(t, fake, 80, 24)
	h.press("/", "ctrl+p", "down", "e")
	// The login is changed and the token kept: the form starts with the login, and an empty token.
	h.press("backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	h.typeText("other")
	h.press("enter")
	h.press("a", "esc")       // a form closed with Esc changes nothing
	h.press("d", "n")         // a question answered no keeps the profile
	h.press("t")              // removes the token of other
	h.press("t")              // other has no token left: nothing to remove
	h.press("e", "shift+tab") // from the login back to the token
	h.typeText("ghp_new")
	h.press("enter")
	want := []string{"FromProfiles", `EditProfile someone other`, "EditProfile other  no token", "EditProfile other  token"}
	if got := changes(fake); !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
	if fake.ProfileToken("other") != "ghp_new" {
		t.Errorf("the token of other is %q", fake.ProfileToken("other"))
	}
	h.press("esc")
	if h.m.mode != modeDiscover {
		t.Errorf("Esc went to mode %d", h.m.mode)
	}
}

func TestDiscoverWithoutProfiles(t *testing.T) {
	fake := discoverFake()
	fake.SetProfiles(nil)
	h := newHarness(t, fake, 80, 24)
	h.press("/")
	golden(t, "discover-no-profile", h.screen())
	h.press("ctrl+p")
	golden(t, "profiles-none", h.screen())
}

func TestAProfileRefused(t *testing.T) {
	fake := profilesFake()
	h := newHarness(t, fake, 80, 24)
	h.press("/", "ctrl+p", "a")
	h.typeText("rm4n0s")
	h.press("enter")
	if h.m.lastErr == nil || !strings.Contains(h.screen(), "in the list already") {
		t.Errorf("the refusal is not shown:\n%s", h.screen())
	}
}

// copied presses key and returns what its command puts on the clipboard.
func copied(t *testing.T, h *harness, key string) string {
	t.Helper()
	_, cmd := h.m.Update(h.keyMsg(key))
	if cmd == nil {
		t.Fatalf("%s copies nothing; the screen:\n%s", key, h.screen())
	}
	return fmt.Sprint(cmd())
}

func TestTheErrorShownIsCopied(t *testing.T) {
	t.Run("a failed operation, with its output", func(t *testing.T) {
		fake := apptest.NewFake(apptest.Programs())
		fake.OnInstall = func(_ context.Context, args []string, _ app.InstallOptions, progress app.Progress) ([]app.InstallResult, error) {
			progress(app.Output{Subject: args[0], Line: "go: example.com/broken: no such module"})
			return nil, errors.New("GoInstallFailed", "x", "arg", "example.com/broken@latest", "output", "go: example.com/broken: no such module")
		}
		h := newHarness(t, fake, 80, 24)
		h.press("i")
		h.typeText("example.com/broken")
		h.press("enter")
		if !h.m.failureShown() {
			t.Fatalf("no failure is shown:\n%s", h.screen())
		}
		golden(t, "failure-copy", h.screen())
		text := copied(t, h, "y")
		if !strings.Contains(text, app.Message(h.m.lastErr)) || !strings.Contains(text, "Tag: ") || !strings.Contains(text, "Route: ") || !strings.Contains(text, "Output:") {
			t.Errorf("copied %q", text)
		}
		if !strings.Contains(h.screen(), "The error was copied to the clipboard.") || !strings.Contains(h.screen(), app.Message(h.m.lastErr)) {
			t.Errorf("the screen after y:\n%s", h.screen())
		}
	})
	t.Run("Discover's failure, with ctrl+y", func(t *testing.T) {
		fake := discoverFake()
		fake.OnFromProfiles = func(context.Context) (app.Results, error) {
			return app.Results{}, errors.New("GitHubRateLimited", "x", "reset", "2026-11-27T12:01:00Z", "token", false)
		}
		h := newHarness(t, fake, 80, 24)
		h.press("/")
		golden(t, "discover-failure-copy", h.screen())
		if text := copied(t, h, "ctrl+y"); !strings.Contains(text, "Tag: GitHubRateLimited") {
			t.Errorf("copied %q", text)
		}
	})
	t.Run("y with no failure is no copy", func(t *testing.T) {
		fake := apptest.NewFake(apptest.Programs())
		h := newHarness(t, fake, 80, 24)
		if _, cmd := h.m.Update(h.keyMsg("y")); cmd != nil {
			t.Error("y copied without a failure")
		}
	})
}

func TestUpdateSoftFromSettings(t *testing.T) {
	fake := apptest.NewFake(append(apptest.Programs(), apptest.SoftPrograms()...))
	h := newHarness(t, fake, 80, 30)
	h.press("s", "end")
	golden(t, "settings-soft", h.screen())
	h.press("enter")
	if h.m.mode != modeList {
		t.Errorf("the update is not shown on the list: mode %d", h.m.mode)
	}
	golden(t, "update-soft", h.screen())
	calls(t, fake, "UpdateSoft", "Update gsoft tsoft")
}
