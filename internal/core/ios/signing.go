package ios

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
)

// maxCertificates bounds the certificates Teams reads.
const maxCertificates = 100

// maxProfileDevices bounds the devices of a profile that are kept.
const maxProfileDevices = 200

// validTeam matches an Apple development team: ten characters of A-Z and 0-9.
var validTeam = regexp.MustCompile(`^[A-Z0-9]{10}$`)

// ValidTeam says whether s is an Apple development team.
func ValidTeam(s string) bool { return validTeam.MatchString(s) }

// Teams returns the teams of the Apple Development certificates of the user's keychains that
// are valid at now, sorted (docs/SPEC.md §23.3). Only the public certificates are read, so no
// keychain asks for a password.
func (t Tool) Teams(ctx context.Context, now time.Time, out Output) ([]string, error) {
	res := t.run(ctx, Security, out, "find-certificate", "-a", "-c", "Apple Development", "-p")
	if ctx.Err() != nil {
		return nil, errors.NewErr(TagTeamsCancelled, ctx.Err())
	}
	if res.StartErr != nil || res.ExitErr != nil {
		return nil, errors.New(TagTeamsFailed, "security could not list the Apple Development certificates", "words", refusal(answer{}, res))
	}
	var teams []string
	rest := res.Stdout
	for n := 0; n < maxCertificates; n++ {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil || block.Type != "CERTIFICATE" || now.Before(cert.NotBefore) || now.After(cert.NotAfter) ||
			!strings.HasPrefix(cert.Subject.CommonName, "Apple Development") || len(cert.Subject.OrganizationalUnit) != 1 {
			continue
		}
		if team := cert.Subject.OrganizationalUnit[0]; ValidTeam(team) && !slices.Contains(teams, team) {
			teams = append(teams, team)
		}
	}
	slices.Sort(teams)
	return teams, nil
}

// Profile is what a provisioning profile says (docs/SPEC.md §23.3).
type Profile struct {
	// Name is the profile's name.
	Name string
	// Team is its team (TeamIdentifier).
	Team string
	// AppID is its application identifier: <team>.<bundle identifier>, or <team>.*.
	AppID string
	// Expires is its end.
	Expires time.Time
	// Devices are the UDIDs of the devices it names.
	Devices []string
}

// ReadProfile decodes a provisioning profile with security cms and reads what it says.
func (t Tool) ReadProfile(ctx context.Context, file string, out Output) (Profile, error) {
	if !filepath.IsAbs(file) {
		return Profile{}, errors.New(TagProfileArgInvalid, "a profile is read by its full path", "file", file)
	}
	info, err := os.Lstat(file)
	if err != nil {
		return Profile{}, errors.NewErr(TagProfileReadFailed, err).SetMetadata("file", file)
	}
	if !info.Mode().IsRegular() || info.Size() > MaxPlistBytes {
		return Profile{}, errors.New(TagProfileTooLarge, "the profile is not a file of at most the size Soft reads", "file", file, "bytes", info.Size())
	}
	res := t.run(ctx, Security, out, "cms", "-D", "-i", file)
	if ctx.Err() != nil {
		return Profile{}, errors.NewErr(TagProfileCancelled, ctx.Err())
	}
	if res.StartErr != nil || res.ExitErr != nil {
		return Profile{}, errors.New(TagProfileDecodeFailed, "security could not decode the profile", "file", file, "words", refusal(answer{}, res))
	}
	v, err := ReadPlist(res.Stdout)
	if err != nil {
		return Profile{}, err
	}
	return profileOf(v)
}

// profileOf takes what a profile says out of its property list.
func profileOf(v any) (Profile, error) {
	root, _ := v.(map[string]any)
	var p Profile
	p.Name, _ = root["Name"].(string)
	teams, _ := root["TeamIdentifier"].([]any)
	if len(teams) > 0 {
		p.Team, _ = teams[0].(string)
	}
	p.Expires, _ = root["ExpirationDate"].(time.Time)
	entitlements, _ := root["Entitlements"].(map[string]any)
	p.AppID, _ = entitlements["application-identifier"].(string)
	devices, _ := root["ProvisionedDevices"].([]any)
	for _, d := range devices {
		if s, ok := d.(string); ok && ValidUDID(s) && len(p.Devices) < maxProfileDevices {
			p.Devices = append(p.Devices, s)
		}
	}
	if !ValidTeam(p.Team) || p.Expires.IsZero() || !strings.HasPrefix(p.AppID, p.Team+".") {
		return Profile{}, errors.New(TagProfileInvalid, "the profile does not say its team, end and application identifier", "team", p.Team, "appID", text(p.AppID))
	}
	p.Name = text(p.Name)
	return p, nil
}

// Check says whether the profile signs the app of the bundle identifier for the team, on the
// device of the UDID, at now: IOSProfileWrong names what does not fit.
func (p Profile) Check(team, id, udid string, now time.Time) error {
	var wrong string
	switch {
	case p.Team != team:
		wrong = "team"
	case p.AppID != team+"."+id && p.AppID != team+".*":
		wrong = "identifier"
	case !slices.Contains(p.Devices, udid):
		wrong = "device"
	case !now.Before(p.Expires):
		wrong = "ended"
	}
	if wrong != "" {
		return errors.New(TagProfileWrong, "the provisioning profile does not fit the app", "wrong", wrong, "team", p.Team, "appID", p.AppID,
			"expires", p.Expires.Format(time.RFC3339))
	}
	return nil
}

// simulatorSupported says whether a Mac of the architecture runs glutter-ios's Simulator apps.
func simulatorSupported(arch string) error {
	if arch != "arm64" {
		return errors.New(TagSimulatorUnsupported, "glutter-ios builds for the Simulators of Apple silicon only", "arch", arch)
	}
	return nil
}
