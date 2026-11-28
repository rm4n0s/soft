package app

import (
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/github"
	"github.com/rm4n0s/soft/internal/core/keyring"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The Tags of the profiles.
const (
	TagProfileLoginInvalid     = "ProfileLoginInvalid"
	TagProfileExists           = "ProfileExists"
	TagProfilesTooMany         = "ProfilesTooMany"
	TagProfileTokenInvalid     = "ProfileTokenInvalid"
	TagProfileMissing          = "ProfileMissing"
	TagProfileEditLoginInvalid = "ProfileEditLoginInvalid"
	TagProfileEditExists       = "ProfileEditExists"
	TagProfileEditTokenInvalid = "ProfileEditTokenInvalid"
	TagProfileEditTwoTokens    = "ProfileEditTwoTokens"
	TagProfileRemoveMissing    = "ProfileRemoveMissing"
)

// MaxProfiles is the most profiles Discover keeps (docs/SPEC.md §22.4).
const MaxProfiles = 20

// Profile is a GitHub profile of Discover: a user's or an organization's login, and whether the
// keyring holds a token of it. The token itself is never here.
type Profile struct {
	Login    string
	HasToken bool
}

// ProfileEdit is a change of a profile: a new login (empty keeps it), a new token (empty keeps
// it), or the token removed.
type ProfileEdit struct {
	Login       string
	Token       string
	RemoveToken bool
}

// Profiles returns the profiles in the user's order.
func (a *App) Profiles(ctx context.Context) ([]Profile, error) {
	list, err := a.store.Profiles(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Profile, 0, len(list))
	for _, p := range list {
		out = append(out, Profile{Login: p.Login, HasToken: p.Token})
	}
	return out, nil
}

// indexOfProfile is the place of login in list, in any case; -1 when it is not there.
func indexOfProfile(list []store.Profile, login string) int {
	return slices.IndexFunc(list, func(p store.Profile) bool { return strings.EqualFold(p.Login, login) })
}

// AddProfile adds a profile at the end of the list, with its token when token is not empty. The
// token goes to the keyring only.
func (a *App) AddProfile(ctx context.Context, login, token string) error {
	if !github.ValidLogin(login) {
		return errors.New(TagProfileLoginInvalid, "a GitHub login is 1 to 39 letters, digits and '-'", "login", sanitize.Display(login, 60))
	}
	if token != "" && !keyring.ValidKey(token) {
		return errors.New(TagProfileTokenInvalid, "a token is 1 to 1000 characters with no space or control character", "login", login)
	}
	list, err := a.store.Profiles(ctx)
	if err != nil {
		return err
	}
	if indexOfProfile(list, login) >= 0 {
		return errors.New(TagProfileExists, "the profile is in the list already", "login", login)
	}
	if len(list) >= MaxProfiles {
		return errors.New(TagProfilesTooMany, "Discover keeps 20 profiles at most", "max", MaxProfiles)
	}
	if token != "" {
		if err := a.profileKeyring(login).Set(ctx, token); err != nil {
			return err
		}
	}
	if err := a.store.PutProfiles(ctx, append(list, store.Profile{Login: login, Token: token != ""})); err != nil {
		if token != "" {
			a.removeProfileToken(ctx, login)
		}
		return err
	}
	a.log.Info("a GitHub profile was added", "login", login, "token", token != "")
	return nil
}

// EditProfile changes a profile: its login (its token moves with it), its token (set or
// replaced), or removes its token.
func (a *App) EditProfile(ctx context.Context, login string, edit ProfileEdit) error {
	list, err := a.store.Profiles(ctx)
	if err != nil {
		return err
	}
	i := indexOfProfile(list, login)
	if i < 0 {
		return errors.New(TagProfileMissing, "there is no such profile", "login", sanitize.Display(login, 60))
	}
	old := list[i]
	newLogin := old.Login
	if edit.Login != "" {
		newLogin = edit.Login
	}
	switch {
	case !github.ValidLogin(newLogin):
		return errors.New(TagProfileEditLoginInvalid, "a GitHub login is 1 to 39 letters, digits and '-'", "login", sanitize.Display(newLogin, 60))
	case edit.Token != "" && edit.RemoveToken:
		return errors.New(TagProfileEditTwoTokens, "a token cannot be set and removed at once", "login", old.Login)
	case edit.Token != "" && !keyring.ValidKey(edit.Token):
		return errors.New(TagProfileEditTokenInvalid, "a token is 1 to 1000 characters with no space or control character", "login", old.Login)
	}
	if j := indexOfProfile(list, newLogin); j >= 0 && j != i {
		return errors.New(TagProfileEditExists, "another profile has the login", "login", newLogin)
	}
	sameItem := strings.EqualFold(old.Login, newLogin) // the keyring finds a token by the login in lower case
	hasToken := old.Token
	switch {
	case edit.Token != "":
		if err := a.profileKeyring(newLogin).Set(ctx, edit.Token); err != nil {
			return err
		}
		hasToken = true
	case old.Token && !edit.RemoveToken && !sameItem:
		token, err := a.profileKeyring(old.Login).Get(ctx)
		if err != nil {
			return err
		}
		if err := a.profileKeyring(newLogin).Set(ctx, token); err != nil {
			return err
		}
	case edit.RemoveToken:
		hasToken = false
	}
	list[i] = store.Profile{Login: newLogin, Token: hasToken}
	if err := a.store.PutProfiles(ctx, list); err != nil {
		return err
	}
	// The old item goes once the list no longer names it: after a rename, or when the token was
	// removed.
	if old.Token && (!sameItem || edit.RemoveToken) {
		a.removeProfileToken(ctx, old.Login)
	}
	a.log.Info("a GitHub profile was changed", "login", old.Login, "new", newLogin, "token", hasToken)
	return nil
}

// RemoveProfile removes a profile and its token.
func (a *App) RemoveProfile(ctx context.Context, login string) error {
	list, err := a.store.Profiles(ctx)
	if err != nil {
		return err
	}
	i := indexOfProfile(list, login)
	if i < 0 {
		return errors.New(TagProfileRemoveMissing, "there is no such profile", "login", sanitize.Display(login, 60))
	}
	old := list[i]
	if err := a.store.PutProfiles(ctx, slices.Delete(list, i, i+1)); err != nil {
		return err
	}
	if old.Token {
		a.removeProfileToken(ctx, old.Login)
	}
	a.log.Info("a GitHub profile was removed", "login", old.Login)
	return nil
}

// removeProfileToken removes the token of a login from the keyring. A keyring that fails is
// logged: the list no longer names the token, and a new token of the login replaces it.
func (a *App) removeProfileToken(ctx context.Context, login string) {
	if _, err := a.profileKeyring(login).Remove(ctx); err != nil {
		a.log.Warn("the token of a removed GitHub profile cannot be removed from the keyring", "login", login, "err", err)
	}
}

// profileClient is a client of GitHub with the token of a profile; with the GitHub token when
// login is empty.
func (a *App) profileClient(ctx context.Context, login string) (*github.Client, error) {
	if login == "" {
		return a.github(ctx), nil
	}
	token, err := a.profileKeyring(login).Get(ctx)
	if err != nil {
		return nil, err
	}
	return github.New(github.Options{API: a.githubAPI, Raw: a.githubRaw, Token: token, Now: a.now}), nil
}

// FromProfiles returns the repositories with the topic soft-app of the profiles (docs/SPEC.md
// §22.1): one search of the profiles without a token, with the GitHub token, and one of each
// profile with a token, with its token; every page of each, 100 results a page, up to the 1000
// GitHub serves of a search (Cut says that its limit left some out); merged without doubles, the
// most starred first. With no profile, GitHub is not asked.
func (a *App) FromProfiles(ctx context.Context) (Results, error) {
	profiles, err := a.store.Profiles(ctx)
	if err != nil {
		return Results{}, err
	}
	type search struct {
		by     string // the profile whose token searches; empty for the GitHub token
		logins []string
	}
	var searches []search
	var open []string
	for _, p := range profiles {
		if p.Token {
			searches = append(searches, search{by: p.Login, logins: []string{p.Login}})
		} else {
			open = append(open, p.Login)
		}
	}
	if len(open) > 0 {
		searches = append([]search{{logins: open}}, searches...)
	}
	var out Results
	seen := map[string]int{}
	for _, s := range searches {
		client, err := a.profileClient(ctx, s.by)
		if err != nil {
			return Results{}, err
		}
		query := github.ProfilesQuery(s.logins)
		total, read := 0, 0
		found := TokenFound{Login: s.by}
		for number := 1; ; number++ {
			page, err := client.Search(ctx, query, number, github.SearchOpts{PerPage: github.MaxPerPage})
			if err != nil {
				return Results{}, err
			}
			if number == 1 {
				total = page.Total
				out.Total += total
			}
			out.Skipped += page.Skipped
			for _, repo := range page.Repos {
				found.Results++
				if repo.Private {
					found.Private++
				}
				key := strings.ToLower(repo.FullName())
				if i, ok := seen[key]; ok {
					out.Total--
					if s.by != "" {
						out.Results[i] = Result{Repo: repo, FoundBy: s.by} // a profile's token can read it
					}
					continue
				}
				seen[key] = len(out.Results)
				out.Results = append(out.Results, Result{Repo: repo, FoundBy: s.by})
			}
			read += len(page.Repos) + page.Skipped
			// The last page: GitHub gave fewer than a page, or all it counts, or all it serves.
			if len(page.Repos)+page.Skipped < github.MaxPerPage || read >= total || number*github.MaxPerPage >= github.MaxResults {
				break
			}
		}
		if total > github.MaxResults {
			out.Cut = true
		}
		if s.by != "" {
			out.Tokens = append(out.Tokens, found)
		}
	}
	sort.SliceStable(out.Results, func(i, j int) bool {
		if out.Results[i].Stars != out.Results[j].Stars {
			return out.Results[i].Stars > out.Results[j].Stars
		}
		return strings.ToLower(out.Results[i].FullName()) < strings.ToLower(out.Results[j].FullName())
	})
	a.log.Info("the profiles' repositories were read from GitHub", "profiles", len(profiles), "searches", len(searches), "results", len(out.Results), "cut", out.Cut)
	return out, nil
}

// ErrorText is what a UI copies of a failure (docs/SPEC.md D42): the sentence of Message, the Tag
// and route of every error it holds, and the output given, one line each. It holds nothing an
// error does not: no secret is ever in one.
func ErrorText(err error, output []string) string {
	if err == nil {
		return ""
	}
	lines := []string{Message(err), ""}
	for _, e := range errors.All(err) {
		lines = append(lines, "Tag: "+e.Tag, "Route: "+e.Route())
	}
	if len(output) > 0 {
		lines = append(lines, "", "Output:")
		for _, l := range output {
			lines = append(lines, sanitize.Display(l, 1000))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}
