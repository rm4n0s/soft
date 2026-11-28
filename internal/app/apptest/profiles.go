package apptest

import (
	"context"
	"slices"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The Tags of the fake's profiles.
const (
	TagFakeProfileExists        = "FakeProfileExists"
	TagFakeProfileMissing       = "FakeProfileMissing"
	TagFakeProfileRemoveMissing = "FakeProfileRemoveMissing"
)

// profilesLocked returns the profiles; f.mu is held.
func (f *Fake) profilesLocked() []app.Profile {
	if f.profiles == nil {
		return []app.Profile{{Login: store.DefaultProfile}}
	}
	return f.profiles
}

// SetProfiles gives the fake its profiles; an empty list is no profile.
func (f *Fake) SetProfiles(profiles []app.Profile) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.profiles = append([]app.Profile{}, profiles...)
}

// ProfileToken returns the token stored for a login, which the test reads back; it is never
// recorded.
func (f *Fake) ProfileToken(login string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.profileTokens[strings.ToLower(login)]
}

// Profiles returns the profiles.
func (f *Fake) Profiles(context.Context) ([]app.Profile, error) {
	f.record("Profiles", nil)
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.profilesLocked()), nil
}

// indexLocked is the place of login among the profiles; f.mu is held.
func (f *Fake) indexLocked(login string) int {
	return slices.IndexFunc(f.profilesLocked(), func(p app.Profile) bool { return strings.EqualFold(p.Login, login) })
}

// AddProfile adds a profile; the call records "token" when one was given, never the token.
func (f *Fake) AddProfile(_ context.Context, login, token string) error {
	names := []string{login}
	if token != "" {
		names = append(names, "token")
	}
	f.record("AddProfile", names)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.indexLocked(login) >= 0 {
		return errors.New(TagFakeProfileExists, "the profile is in the list already", "login", login)
	}
	f.profiles = append(slices.Clone(f.profilesLocked()), app.Profile{Login: login, HasToken: token != ""})
	f.setTokenLocked(login, token)
	return nil
}

// EditProfile changes a profile; the call records the new login and "token" or "no token".
func (f *Fake) EditProfile(_ context.Context, login string, edit app.ProfileEdit) error {
	names := []string{login, edit.Login}
	switch {
	case edit.Token != "":
		names = append(names, "token")
	case edit.RemoveToken:
		names = append(names, "no token")
	}
	f.record("EditProfile", names)
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.indexLocked(login)
	if i < 0 {
		return errors.New(TagFakeProfileMissing, "there is no such profile", "login", login)
	}
	list := slices.Clone(f.profilesLocked())
	p := list[i]
	token := f.profileTokens[strings.ToLower(p.Login)]
	f.setTokenLocked(p.Login, "")
	if edit.Login != "" {
		p.Login = edit.Login
	}
	switch {
	case edit.Token != "":
		token, p.HasToken = edit.Token, true
	case edit.RemoveToken:
		token, p.HasToken = "", false
	}
	f.setTokenLocked(p.Login, token)
	list[i] = p
	f.profiles = list
	return nil
}

// RemoveProfile removes a profile and its token.
func (f *Fake) RemoveProfile(_ context.Context, login string) error {
	f.record("RemoveProfile", []string{login})
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.indexLocked(login)
	if i < 0 {
		return errors.New(TagFakeProfileRemoveMissing, "there is no such profile", "login", login)
	}
	f.setTokenLocked(f.profilesLocked()[i].Login, "")
	f.profiles = slices.Delete(slices.Clone(f.profilesLocked()), i, i+1)
	return nil
}

// setTokenLocked stores or, for an empty token, removes the token of a login; f.mu is held.
func (f *Fake) setTokenLocked(login, token string) {
	if f.profileTokens == nil {
		f.profileTokens = map[string]string{}
	}
	if token == "" {
		delete(f.profileTokens, strings.ToLower(login))
		return
	}
	f.profileTokens[strings.ToLower(login)] = token
}
