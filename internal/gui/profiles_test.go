package gui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// profilesFake is the Discover fake with two profiles, the second with a token.
func profilesFake(t *testing.T) *apptest.Fake {
	fake := discoverFake(t)
	fake.SetProfiles([]app.Profile{{Login: "rm4n0s"}, {Login: "someone", HasToken: true}})
	return fake
}

// profileChanges are the calls of a fake that change the profiles, and the lists read.
func profileChanges(fake *apptest.Fake) []string {
	var out []string
	for _, c := range fake.Calls() {
		if strings.HasPrefix(c, "AddProfile") || strings.HasPrefix(c, "EditProfile") || strings.HasPrefix(c, "RemoveProfile") || c == "FromProfiles" {
			out = append(out, c)
		}
	}
	return out
}

// fields are the text fields of the open dialog.
func fields(tester *gluttertest.Tester) gluttertest.Finder {
	return gluttertest.Descendant(gluttertest.ByType[*m.AlertDialog](), gluttertest.ByType[*m.TextField]())
}

func TestDiscoverProfilesGolden(t *testing.T) {
	for _, dark := range []bool{false, true} {
		suffix := ""
		if dark {
			suffix = "-dark"
		}
		t.Run("profiles"+suffix, func(t *testing.T) {
			tester := testutil.New(t, 900, 600)
			if dark {
				testutil.Dark(tester)
			}
			s := pump(t, tester, profilesFake(t))
			openDiscoverPage(t, tester, s)
			testutil.Settle(t, tester, func() bool { return s.disc.profilesLoaded })
			finds(t, tester, "From your profiles (6 repositories)")
			tester.MatchesGolden("discover-profiles" + suffix)
			tap(tester, gluttertest.ByText("Add profile…"))
			tester.MatchesGolden("profile-add" + suffix)
			tap(tester, gluttertest.ByText("Cancel"))
			tap(tester, gluttertest.ByText("someone · token"))
			tester.MatchesGolden("profile-edit" + suffix)
		})
	}
}

func TestTheProfilesButtons(t *testing.T) {
	const secret = "ghp_secret_token"
	fake := profilesFake(t)
	tester := testutil.New(t, 900, 700)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	testutil.Settle(t, tester, func() bool { return s.disc.profilesLoaded })

	tap(tester, gluttertest.ByText("Add profile…"))
	if enabled(tester, "Add") {
		t.Error("Add is enabled without a login")
	}
	tester.EnterText(gluttertest.First(fields(tester)), "acme")
	tester.EnterText(gluttertest.Last(fields(tester)), secret)
	tap(tester, gluttertest.ByText("Add"))
	testutil.Settle(t, tester, func() bool { return !s.disc.loading && len(s.disc.profiles) == 3 })
	if fake.ProfileToken("acme") != secret {
		t.Errorf("the token stored is %q", fake.ProfileToken("acme"))
	}
	for _, w := range tester.Widgets(gluttertest.ByType[*m.Text]()) {
		if strings.Contains(w.(*m.Text).Data().Value(), secret) {
			t.Fatal("a widget holds the token after Add")
		}
	}
	finds(t, tester, "The profile acme was added.")

	// "Remove the token" removes it at once, with no Save.
	tap(tester, gluttertest.ByText("someone · token"))
	tap(tester, gluttertest.ByText("Remove the token"))
	testutil.Settle(t, tester, func() bool {
		return !s.disc.loading && s.disc.saving == "" && slices.ContainsFunc(s.disc.profiles, func(p app.Profile) bool { return p.Login == "someone" && !p.HasToken })
	})
	// The snack of the add goes first: snacks wait their turn.
	testutil.WaitFor(t, tester, "the snack of the removed token", func() bool {
		tester.Pump(500 * time.Millisecond)
		return tester.Exists(gluttertest.ByText("The token of someone was removed."))
	})
	if tester.Exists(gluttertest.ByType[*profileDialog]()) {
		t.Error("the dialog stays open after Remove the token")
	}
	tap(tester, gluttertest.ByText("someone"))
	if tester.Exists(gluttertest.ByText("Remove the token")) {
		t.Error("a profile without a token has Remove the token")
	}
	tester.EnterText(gluttertest.First(fields(tester)), "other")
	tap(tester, gluttertest.ByText("Save"))
	testutil.Settle(t, tester, func() bool {
		return !s.disc.loading && slices.ContainsFunc(s.disc.profiles, func(p app.Profile) bool { return p.Login == "other" })
	})

	// The × of the first chip removes rm4n0s, after the question.
	tap(tester, gluttertest.First(gluttertest.ByIcon(m.Icons.Close())))
	finds(t, tester, "Remove the profile rm4n0s?")
	tap(tester, gluttertest.ByText("Keep"))
	tap(tester, gluttertest.First(gluttertest.ByIcon(m.Icons.Close())))
	tap(tester, gluttertest.ByText("Remove"))
	testutil.Settle(t, tester, func() bool { return !s.disc.loading && len(s.disc.profiles) == 2 })

	want := []string{"FromProfiles", "AddProfile acme token", "FromProfiles", "EditProfile someone  no token", "FromProfiles", "EditProfile someone other", "FromProfiles", "RemoveProfile rm4n0s", "FromProfiles"}
	if got := profileChanges(fake); !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
}

func TestDiscoverWithoutProfiles(t *testing.T) {
	fake := discoverFake(t)
	fake.SetProfiles(nil)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	testutil.Settle(t, tester, func() bool { return s.disc.profilesLoaded })
	finds(t, tester, "From your profiles: none yet.")
	finds(t, tester, "No profile yet: add a GitHub user or organization to list its apps here.")
	tester.MatchesGolden("discover-no-profile")
}

func TestAProfileRefusedShowsWhy(t *testing.T) {
	fake := profilesFake(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	testutil.Settle(t, tester, func() bool { return s.disc.profilesLoaded })
	tap(tester, gluttertest.ByText("Add profile…"))
	tester.EnterText(gluttertest.First(fields(tester)), "RM4N0S")
	tap(tester, gluttertest.ByText("Add"))
	testutil.Settle(t, tester, func() bool { return tester.Exists(gluttertest.ByType[*failureDialog]()) })
	finds(t, tester, "Saving the profile failed")
}

func TestDiscoversFailureIsSelectedAndCopied(t *testing.T) {
	fake := discoverFake(t)
	fake.OnFromProfiles = func(context.Context) (app.Results, error) {
		return app.Results{}, errors.New("GitHubRateLimited", "x", "reset", "2026-11-27T12:01:00Z", "token", false)
	}
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	tester.MatchesGolden("discover-failure")
	if tester.Exists(gluttertest.ByText("Copy")) {
		t.Error("Discover's failure has a Copy button")
	}
	// The page's texts are selected with the mouse and copied from the right click's menu.
	sentence := gluttertest.ByText(s.disc.failure)
	selectText(tester, sentence)
	rightClick(tester, onText(tester, sentence))
	if copied := copyFromMenu(t, tester); !strings.Contains(copied, "GitHub's limit of searches") {
		t.Errorf("the clipboard holds %q", copied)
	}
}

func TestUpdateSoft(t *testing.T) {
	t.Run("from the banner of Programs", func(t *testing.T) {
		fake := apptest.NewFake(append(apptest.Programs(), apptest.SoftPrograms()...))
		tester := testutil.New(t, 900, 700)
		s := pump(t, tester, fake)
		finds(t, tester, "A new Soft is available: v0.12.1. Soft's programs run it from their next start.")
		tester.MatchesGolden("programs-soft-banner")
		tap(tester, gluttertest.ByText("Update Soft"))
		settle(t, tester, s)
		calls(t, fake, "UpdateSoft", "Update gsoft tsoft")
		if tester.Exists(gluttertest.ByText("Update Soft")) {
			t.Error("the banner stays after the update")
		}
	})
	t.Run("from Settings", func(t *testing.T) {
		fake := apptest.NewFake(append(apptest.Programs(), apptest.SoftPrograms()...))
		tester := testutil.New(t, 900, 2400)
		s := pump(t, tester, fake)
		openSettings(t, tester, s)
		finds(t, tester, "v0.12.1 is available. Updates Soft's own programs; they run the new version from their next start.")
		tap(tester, gluttertest.Last(gluttertest.ByText("Update Soft")))
		settle(t, tester, s)
		if s.page != pagePrograms {
			t.Errorf("page %d: the update is not shown", s.page)
		}
		if got := fake.Calls(); !slices.Contains(got, "UpdateSoft") || !slices.Contains(got, "Update gsoft tsoft") {
			t.Errorf("calls %q", got)
		}
	})
	t.Run("not installed by Soft", func(t *testing.T) {
		fake := apptest.NewFake(apptest.Programs())
		tester := testutil.New(t, 900, 2400)
		s := pump(t, tester, fake)
		openSettings(t, tester, s)
		tap(tester, gluttertest.ByText("Update Soft"))
		settle(t, tester, s)
		if !tester.Exists(gluttertest.ByType[*failureDialog]()) {
			t.Error("no failure is shown")
		}
	})
}

func TestSavingAProfileSaysSo(t *testing.T) {
	fake := discoverFake(t)
	tester := testutil.New(t, 900, 600)
	s := pump(t, tester, fake)
	openDiscoverPage(t, tester, s)
	release := make(chan struct{})
	s.changeProfiles(s.home, "Saving the profile", "The profile rm4n0s was changed.", func(ctx context.Context) error {
		select {
		case <-release: // the keyring answered
		case <-ctx.Done():
		}
		return nil
	})
	tester.Pump(10 * time.Millisecond)
	finds(t, tester, "Saving the profile… The keyring may ask for its password in a window of its own.")
	close(release)
	testutil.Settle(t, tester, func() bool { return s.disc.saving == "" })
	if tester.Exists(gluttertest.ByTextContaining("The keyring may ask")) {
		t.Error("the saving line stays after the save")
	}
}
