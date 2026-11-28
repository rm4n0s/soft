package ios_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/ios/iostest"
)

// The made-up teams of the tests.
const (
	team      = "ABCDE12345"
	otherTeam = "Q7W3E9R2T5"
)

// now is the time of the tests.
var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func TestTeams(t *testing.T) {
	ctx := context.Background()
	day := 24 * time.Hour
	tests := []struct {
		name  string
		certs [][]byte
		want  []string
	}{
		{"none", nil, nil},
		{"one", [][]byte{iostest.Certificate(t, team, now.Add(-day), now.Add(300*day))}, []string{team}},
		{"two, and one twice", [][]byte{
			iostest.Certificate(t, team, now.Add(-day), now.Add(300*day)),
			iostest.Certificate(t, otherTeam, now.Add(-day), now.Add(300*day)),
			iostest.Certificate(t, team, now.Add(-2*day), now.Add(200*day)),
		}, []string{team, otherTeam}},
		{"ended, not yet begun, not for development, a team that is not one", [][]byte{
			iostest.Certificate(t, team, now.Add(-400*day), now.Add(-day)),
			iostest.Certificate(t, otherTeam, now.Add(day), now.Add(300*day)),
			iostest.CertificateNamed(t, "Apple Distribution: Alex Example ("+otherTeam+")", otherTeam, now.Add(-day), now.Add(300*day)),
			iostest.CertificateNamed(t, "Apple Development: Alex Example", "abc-12345", now.Add(-day), now.Add(300*day)),
			[]byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"),
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := iostest.New(nil)
			f.SetCertificates(tt.certs...)
			teams, err := tool(t, f).Teams(ctx, now, nil)
			if err != nil || !slices.Equal(teams, tt.want) {
				t.Errorf("Teams() = %q, %v; want %q", teams, err, tt.want)
			}
			if calls := f.Calls(); !slices.Equal(calls, []string{"security find-certificate -a -c Apple Development -p"}) {
				t.Errorf("calls %q", calls)
			}
		})
	}
	f := iostest.New(nil)
	f.Fail("find-certificate", "security: SecKeychainSearchCopyNext: The specified item could not be found in the keychain.", 44, "")
	_, err := tool(t, f).Teams(ctx, now, nil)
	errtest.Route(t, err, "Tool.Teams.IOSTeamsFailed")
	f.FailStart("find-certificate")
	_, err = tool(t, f).Teams(ctx, now, nil)
	errtest.Route(t, err, "Tool.Teams.IOSTeamsFailed")
	_, err = tool(t, f).Teams(errtest.Cancelled(), now, nil)
	errtest.Route(t, err, "Tool.Teams.IOSTeamsCancelled")
}

func TestReadProfile(t *testing.T) {
	ctx := context.Background()
	expires := now.Add(7 * 24 * time.Hour)
	file := iostest.Profile(t, t.TempDir(), team, team+"."+appID, expires, phoneUDID, "-bad udid", padUDID)
	f := iostest.New(nil)
	p, err := tool(t, f).ReadProfile(ctx, file, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := ios.Profile{Name: "iOS Team Provisioning Profile: " + team + "." + appID, Team: team, AppID: team + "." + appID,
		Expires: expires, Devices: []string{phoneUDID, padUDID}}
	if p.Name != want.Name || p.Team != want.Team || p.AppID != want.AppID || !p.Expires.Equal(want.Expires) || !slices.Equal(p.Devices, want.Devices) {
		t.Errorf("ReadProfile() = %+v, want %+v", p, want)
	}
	if calls := f.Calls(); !slices.Equal(calls, []string{"security cms -D -i " + file}) {
		t.Errorf("calls %q", calls)
	}

	if err := p.Check(team, appID, phoneUDID, now); err != nil {
		t.Errorf("Check() = %v", err)
	}
	wildcard := p
	wildcard.AppID = team + ".*"
	if err := wildcard.Check(team, appID, padUDID, now); err != nil {
		t.Errorf("Check() of a wildcard profile = %v", err)
	}
	for _, tt := range []struct {
		wrong          string
		team, id, udid string
		at             time.Time
	}{
		{"team", otherTeam, appID, phoneUDID, now},
		{"identifier", team, "io.example.other", phoneUDID, now},
		{"device", team, appID, simUDID, now},
		{"ended", team, appID, phoneUDID, expires},
	} {
		meta := errtest.Route(t, p.Check(tt.team, tt.id, tt.udid, tt.at), "Profile.Check.IOSProfileWrong")
		if meta["wrong"] != tt.wrong {
			t.Errorf("wrong %q, want %q", meta["wrong"], tt.wrong)
		}
	}
}

func TestReadProfileRefuses(t *testing.T) {
	ctx := context.Background()
	expires := now.Add(7 * 24 * time.Hour)
	dir := t.TempDir()
	good := iostest.Profile(t, t.TempDir(), team, team+"."+appID, expires, phoneUDID)
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	link := filepath.Join(dir, "link.mobileprovision")
	if err := os.Symlink(good, link); err != nil {
		t.Fatal(err)
	}
	noTeam := write("noteam.mobileprovision", strings.Replace(mustRead(t, good), "<key>TeamIdentifier</key><array><string>"+team+"</string></array>", "", 1))
	otherApp := write("otherapp.mobileprovision", strings.Replace(mustRead(t, good), "<string>"+team+"."+appID+"</string>", "<string>"+otherTeam+"."+appID+"</string>", 1))
	noEnd := write("noend.mobileprovision", strings.Replace(mustRead(t, good), "<key>ExpirationDate</key>", "<key>Expiration</key>", 1))
	tests := []struct {
		name  string
		file  string
		setup func(f *iostest.Fake)
		ctx   context.Context
		route string
	}{
		{"a relative path", "profile.mobileprovision", nil, nil, "Tool.ReadProfile.IOSProfileArgInvalid"},
		{"no file", filepath.Join(dir, "gone.mobileprovision"), nil, nil, "Tool.ReadProfile.IOSProfileReadFailed"},
		{"a folder", dir, nil, nil, "Tool.ReadProfile.IOSProfileTooLarge"},
		{"a link", link, nil, nil, "Tool.ReadProfile.IOSProfileTooLarge"},
		{"too large", write("large.mobileprovision", strings.Repeat(" ", ios.MaxPlistBytes+1)), nil, nil, "Tool.ReadProfile.IOSProfileTooLarge"},
		{"security refuses it", good, func(f *iostest.Fake) { f.Fail("cms", "security: failed to decode message", 1, "") }, nil, "Tool.ReadProfile.IOSProfileDecodeFailed"},
		{"security does not start", good, func(f *iostest.Fake) { f.FailStart("cms") }, nil, "Tool.ReadProfile.IOSProfileDecodeFailed"},
		{"cancelled", good, nil, errtest.Cancelled(), "Tool.ReadProfile.IOSProfileCancelled"},
		{"not a property list", write("text.mobileprovision", "hello"), nil, nil, "Tool.ReadProfile->ReadPlist"},
		{"no team", noTeam, nil, nil, "Tool.ReadProfile->profileOf.IOSProfileInvalid"},
		{"an identifier of another team", otherApp, nil, nil, "Tool.ReadProfile->profileOf.IOSProfileInvalid"},
		{"no end", noEnd, nil, nil, "Tool.ReadProfile->profileOf.IOSProfileInvalid"},
		{"an array", write("array.mobileprovision", "<plist><array/></plist>"), nil, nil, "Tool.ReadProfile->profileOf.IOSProfileInvalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := iostest.New(nil)
			if tt.setup != nil {
				tt.setup(f)
			}
			ctx := cmpCtx(tt.ctx, ctx)
			_, err := tool(t, f).ReadProfile(ctx, tt.file, nil)
			errtest.Route(t, err, tt.route)
		})
	}
}

// cmpCtx returns ctx, or else the fallback.
func cmpCtx(ctx, fallback context.Context) context.Context {
	if ctx == nil {
		return fallback
	}
	return ctx
}

// mustRead returns a file's text.
func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
