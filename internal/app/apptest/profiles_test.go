package apptest

import (
	"context"
	"reflect"
	"testing"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestTheFakesProfiles(t *testing.T) {
	ctx := context.Background()
	f := NewFake(nil)
	f.SetResults(Results())
	if got, _ := f.Profiles(ctx); !reflect.DeepEqual(got, []app.Profile{{Login: "rm4n0s"}}) {
		t.Fatalf("Profiles() = %+v", got)
	}
	if found, _ := f.FromProfiles(ctx); len(found.Results) != 1 || found.Results[0].Name != "soft" {
		t.Errorf("FromProfiles() = %+v", found)
	}
	if err := f.AddProfile(ctx, "Someone", "ghp_someone"); err != nil {
		t.Fatal(err)
	}
	if found, _ := f.FromProfiles(ctx); len(found.Results) != 6 {
		t.Errorf("FromProfiles() with someone = %d results", len(found.Results))
	}
	if err := f.EditProfile(ctx, "someone", app.ProfileEdit{Login: "other"}); err != nil {
		t.Fatal(err)
	}
	if f.ProfileToken("other") != "ghp_someone" || f.ProfileToken("someone") != "" {
		t.Errorf("the token did not move with the login: %q, %q", f.ProfileToken("other"), f.ProfileToken("someone"))
	}
	if err := f.EditProfile(ctx, "other", app.ProfileEdit{RemoveToken: true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.Profiles(ctx); !reflect.DeepEqual(got, []app.Profile{{Login: "rm4n0s"}, {Login: "other"}}) {
		t.Errorf("Profiles() = %+v", got)
	}
	if err := f.RemoveProfile(ctx, "rm4n0s"); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, f.AddProfile(ctx, "OTHER", ""), "Fake.AddProfile.FakeProfileExists")
	errtest.Route(t, f.EditProfile(ctx, "nobody", app.ProfileEdit{}), "Fake.EditProfile.FakeProfileMissing")
	errtest.Route(t, f.RemoveProfile(ctx, "nobody"), "Fake.RemoveProfile.FakeProfileRemoveMissing")
	f.SetProfiles(nil)
	if got, _ := f.Profiles(ctx); len(got) != 0 {
		t.Errorf("Profiles() after SetProfiles(nil) = %+v", got)
	}
}
