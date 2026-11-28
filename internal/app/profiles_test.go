package app

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/github"
)

// profiles is the list of an application, as "login" or "login+token".
func profiles(t *testing.T, a *App) []string {
	t.Helper()
	list, err := a.Profiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, p := range list {
		if p.HasToken {
			out = append(out, p.Login+"+token")
		} else {
			out = append(out, p.Login)
		}
	}
	return out
}

func TestTheProfilesOfDiscover(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.open(t, nil)
	steps := []struct {
		name   string
		do     func() error
		want   []string
		tokens map[string]string
	}{
		{"a new Soft", func() error { return nil }, []string{"rm4n0s"}, map[string]string{}},
		{"added with a token", func() error { return a.AddProfile(ctx, "Acme", "ghp_acme") }, []string{"rm4n0s", "Acme+token"}, map[string]string{"acme": "ghp_acme"}},
		{"added without", func() error { return a.AddProfile(ctx, "someone", "") }, []string{"rm4n0s", "Acme+token", "someone"}, map[string]string{"acme": "ghp_acme"}},
		{"renamed: the token moves", func() error { return a.EditProfile(ctx, "acme", ProfileEdit{Login: "acme-corp"}) },
			[]string{"rm4n0s", "acme-corp+token", "someone"}, map[string]string{"acme-corp": "ghp_acme"}},
		{"renamed in another case: the token stays", func() error { return a.EditProfile(ctx, "acme-corp", ProfileEdit{Login: "Acme-Corp"}) },
			[]string{"rm4n0s", "Acme-Corp+token", "someone"}, map[string]string{"acme-corp": "ghp_acme"}},
		{"a token set", func() error { return a.EditProfile(ctx, "someone", ProfileEdit{Token: "ghp_someone"}) },
			[]string{"rm4n0s", "Acme-Corp+token", "someone+token"}, map[string]string{"acme-corp": "ghp_acme", "someone": "ghp_someone"}},
		{"a token replaced", func() error { return a.EditProfile(ctx, "someone", ProfileEdit{Token: "ghp_new"}) },
			[]string{"rm4n0s", "Acme-Corp+token", "someone+token"}, map[string]string{"acme-corp": "ghp_acme", "someone": "ghp_new"}},
		{"a token removed", func() error { return a.EditProfile(ctx, "Someone", ProfileEdit{RemoveToken: true}) },
			[]string{"rm4n0s", "Acme-Corp+token", "someone"}, map[string]string{"acme-corp": "ghp_acme"}},
		{"renamed with a new token", func() error { return a.EditProfile(ctx, "acme-corp", ProfileEdit{Login: "acme", Token: "ghp_acme2"}) },
			[]string{"rm4n0s", "acme+token", "someone"}, map[string]string{"acme": "ghp_acme2"}},
		{"removed: its token too", func() error { return a.RemoveProfile(ctx, "ACME") }, []string{"rm4n0s", "someone"}, map[string]string{}},
		{"the first removed", func() error { return a.RemoveProfile(ctx, "rm4n0s") }, []string{"someone"}, map[string]string{}},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			if err := s.do(); err != nil {
				t.Fatal(err)
			}
			if got := profiles(t, a); !slices.Equal(got, s.want) {
				t.Errorf("profiles %q, want %q", got, s.want)
			}
			tokens := map[string]string{}
			for login, k := range f.profileKeys {
				if k.key != "" {
					tokens[login] = k.key
				}
			}
			if !reflect.DeepEqual(tokens, s.tokens) {
				t.Errorf("keyring %q, want %q", tokens, s.tokens)
			}
		})
	}
}

func TestProfilesThatAreRefused(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.open(t, nil)
	if err := a.AddProfile(ctx, "acme", ""); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		err   error
		route string
	}{
		{"a login with a space", a.AddProfile(ctx, "acme user:other", ""), "App.AddProfile.ProfileLoginInvalid"},
		{"a login starting with -", a.AddProfile(ctx, "-acme", ""), "App.AddProfile.ProfileLoginInvalid"},
		{"a login too long", a.AddProfile(ctx, strings.Repeat("a", 40), ""), "App.AddProfile.ProfileLoginInvalid"},
		{"a token with a space", a.AddProfile(ctx, "other", "ghp a"), "App.AddProfile.ProfileTokenInvalid"},
		{"there already, in another case", a.AddProfile(ctx, "ACME", ""), "App.AddProfile.ProfileExists"},
		{"an edit of nobody", a.EditProfile(ctx, "nobody", ProfileEdit{}), "App.EditProfile.ProfileMissing"},
		{"an edit to a bad login", a.EditProfile(ctx, "acme", ProfileEdit{Login: "a_b"}), "App.EditProfile.ProfileEditLoginInvalid"},
		{"an edit to another's login", a.EditProfile(ctx, "acme", ProfileEdit{Login: "RM4N0S"}), "App.EditProfile.ProfileEditExists"},
		{"an edit with a bad token", a.EditProfile(ctx, "acme", ProfileEdit{Token: "a\x1bb"}), "App.EditProfile.ProfileEditTokenInvalid"},
		{"a token set and removed", a.EditProfile(ctx, "acme", ProfileEdit{Token: "ghp_x", RemoveToken: true}), "App.EditProfile.ProfileEditTwoTokens"},
		{"a remove of nobody", a.RemoveProfile(ctx, "nobody"), "App.RemoveProfile.ProfileRemoveMissing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errtest.Route(t, tt.err, tt.route)
		})
	}
	if got := profiles(t, a); !slices.Equal(got, []string{"rm4n0s", "acme"}) {
		t.Errorf("a refusal changed the profiles: %q", got)
	}
	t.Run("too many", func(t *testing.T) {
		for i := len(profiles(t, a)); i < MaxProfiles; i++ {
			if err := a.AddProfile(ctx, "p"+strings.Repeat("x", i), ""); err != nil {
				t.Fatal(err)
			}
		}
		errtest.Route(t, a.AddProfile(ctx, "one-more", ""), "App.AddProfile.ProfilesTooMany")
	})
	t.Run("a keyring that refuses the token keeps the list", func(t *testing.T) {
		if err := a.RemoveProfile(ctx, "acme"); err != nil {
			t.Fatal(err)
		}
		f.profileKey("locked").(*fakeKeyring).err = errors.New("TestKeyringLocked", "the keyring is locked")
		errtest.Route(t, a.AddProfile(ctx, "locked", "ghp_locked"), "TestKeyringLocked")
		if slices.Contains(profiles(t, a), "locked+token") {
			t.Error("a profile whose token was refused was added")
		}
	})
}

func TestTheProfilesSearches(t *testing.T) {
	ctx := context.Background()
	g := newFakeGitHub(t)
	g.repoWith("rm4n0s", "soft", "Installs Go apps", 120, false)
	g.repoWith("acme", "secret", "A private app", 3, true)
	g.repoWith("acme", "tool", "A public tool", 9, false)
	g.private["acme/secret"] = "Bearer ghp_acme"
	g.files["acme/secret/soft.toml"] = "[[app]]\ncmd = \"./cmd/secret\"\nname = \"Secret\"\n"
	g.files["acme/secret/go.mod"] = "module github.com/acme/secret\n"
	g.files["acme/tool/go.mod"] = "module github.com/acme/tool\n"
	f := newFixture(t)
	gh := &fakeKeyring{key: "ghp_global"}
	a := f.open(t, func(o *Options) { g.options(o); o.GitHubKeyring = gh })
	for _, add := range [][2]string{{"acme", "ghp_acme"}, {"someone", ""}} {
		if err := a.AddProfile(ctx, add[0], add[1]); err != nil {
			t.Fatal(err)
		}
	}
	found, err := a.FromProfiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantQueries := []string{"topic:soft-app user:rm4n0s user:someone", "topic:soft-app user:acme"}
	if !slices.Equal(g.queries, wantQueries) || !slices.Equal(g.tokens, []string{"Bearer ghp_global", "Bearer ghp_acme"}) {
		t.Errorf("queries %q, tokens %q", g.queries, g.tokens)
	}
	var names, by []string
	for _, r := range found.Results {
		names, by = append(names, r.FullName()), append(by, r.FoundBy)
	}
	// Each search gave the three: merged, the profile's token kept for each, the most starred first.
	if !slices.Equal(names, []string{"rm4n0s/soft", "acme/tool", "acme/secret"}) || !slices.Equal(by, []string{"acme", "acme", "acme"}) || found.Total != 3 {
		t.Errorf("results %q found by %q, total %d", names, by, found.Total)
	}
	// The token of acme read its search's three results, one of them private.
	if !reflect.DeepEqual(found.Tokens, []TokenFound{{Login: "acme", Results: 3, Private: 1}}) {
		t.Errorf("tokens %+v", found.Tokens)
	}
	inspected := a.Inspect(ctx, found.Results)
	secret := inspected[2]
	if secret.Err != nil || !secret.HasManifest || len(secret.Apps) != 1 || secret.Apps[0].Name != "Secret" || secret.Module != "github.com/acme/secret" {
		t.Errorf("the private result: %+v", secret)
	}
	if tool := inspected[1]; tool.Err != nil || tool.Module != "github.com/acme/tool" {
		t.Errorf("the public result: %+v", tool)
	}
	for _, c := range g.contents {
		if !strings.HasPrefix(c, "acme/secret/contents/") || !strings.HasSuffix(c, " main Bearer ghp_acme") {
			t.Errorf("a file was read through the API that is not the private one's, or with another token: %q", c)
		}
	}
	if len(g.contents) != 2 {
		t.Errorf("the private files read: %q", g.contents)
	}
	t.Run("no profile asks nothing", func(t *testing.T) {
		for _, login := range []string{"rm4n0s", "acme", "someone"} {
			if err := a.RemoveProfile(ctx, login); err != nil {
				t.Fatal(err)
			}
		}
		asked := len(g.queries)
		found, err := a.FromProfiles(ctx)
		if err != nil || len(found.Results) != 0 || len(g.queries) != asked {
			t.Errorf("FromProfiles() without profiles = %+v, %v; %d searches", found, err, len(g.queries)-asked)
		}
	})
	t.Run("a profile's token that cannot be read", func(t *testing.T) {
		if err := a.AddProfile(ctx, "locked", "ghp_locked"); err != nil {
			t.Fatal(err)
		}
		f.profileKey("locked").(*fakeKeyring).err = errors.New("TestKeyringLocked", "the keyring is locked")
		_, err := a.FromProfiles(ctx)
		errtest.Route(t, err, "TestKeyringLocked")
		inspected := a.Inspect(ctx, []Result{{Repo: secret.Repo, FoundBy: "locked"}})
		errtest.Route(t, inspected[0].Err, "TestKeyringLocked")
	})
}

func TestTokenFoundWords(t *testing.T) {
	tests := []struct {
		f    TokenFound
		want string
	}{
		{TokenFound{Login: "rm4n0s", Results: 12, Private: 5}, "rm4n0s: its token reads 5 private repositories."},
		{TokenFound{Login: "rm4n0s", Results: 8, Private: 1}, "rm4n0s: its token reads 1 private repository."},
		{TokenFound{Login: "rm4n0s", Results: 7}, "rm4n0s: its token reads no private repository. To list the private ones, give the token access to them (a fine-grained token: Repository access to them and Metadata: read; a classic token: the repo scope)."},
		{TokenFound{Login: "evil\x1b[2J", Private: 2}, "evil\uFFFD[2J: its token reads 2 private repositories."},
	}
	for _, tt := range tests {
		if got := TokenFoundWords(tt.f); got != tt.want {
			t.Errorf("TokenFoundWords(%+v) = %q, want %q", tt.f, got, tt.want)
		}
	}
}

func TestTheProfilesListHasEveryPage(t *testing.T) {
	tests := []struct {
		name    string
		repos   int
		doubles []int // indexes of repos given again at the end, on a later page
		total   int   // GitHub's count, when not the number of repos
		pages   []string
		results int
		cut     bool
	}{
		{"one page", 40, nil, 0, []string{"1/100"}, 40, false},
		{"three pages", 250, nil, 0, []string{"1/100", "2/100", "3/100"}, 250, false},
		{"a full last page", 200, nil, 0, []string{"1/100", "2/100"}, 200, false},
		{"doubles on a later page", 150, []int{3, 60}, 0, []string{"1/100", "2/100"}, 150, false},
		{"cut at GitHub's limit", 1000, nil, 5000, []string{"1/100", "2/100", "3/100", "4/100", "5/100", "6/100", "7/100", "8/100", "9/100", "10/100"}, 1000, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			g := newFakeGitHub(t)
			for i := range tt.repos {
				g.repoWith("rm4n0s", fmt.Sprintf("app%04d", i), "", 2000-i, false)
			}
			for _, i := range tt.doubles {
				g.repoWith("rm4n0s", fmt.Sprintf("app%04d", i), "", 2000-i, false)
			}
			g.total = tt.total
			f := newFixture(t)
			a := f.open(t, g.options)
			found, err := a.FromProfiles(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(g.pages, tt.pages) {
				t.Errorf("pages %q, want %q", g.pages, tt.pages)
			}
			if len(found.Results) != tt.results || found.Cut != tt.cut {
				t.Errorf("%d results, cut %v; want %d, %v", len(found.Results), found.Cut, tt.results, tt.cut)
			}
			for i, r := range found.Results {
				if want := fmt.Sprintf("rm4n0s/app%04d", i); r.FullName() != want {
					t.Fatalf("result %d is %s, want %s: merged out of order", i, r.FullName(), want)
				}
			}
		})
	}
}

func TestInspectOfTheProfilesList(t *testing.T) {
	tests := []struct {
		name      string
		repos     int
		opts      []InspectOpts
		inspected int
	}{
		{"a search's first 20", 30, nil, 20},
		{"all of the profiles' 30", 30, []InspectOpts{{All: true}}, 30},
		{"the profiles' first 200", 230, []InspectOpts{{All: true}}, MaxInspectedAll},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newFakeGitHub(t)
			rs := make([]Result, 0, tt.repos)
			for i := range tt.repos {
				name := fmt.Sprintf("app%03d", i)
				g.files["rm4n0s/"+name+"/go.mod"] = "module github.com/rm4n0s/" + name + "\n"
				rs = append(rs, Result{Repo: github.Repo{Owner: "rm4n0s", Name: name, DefaultBranch: "main"}})
			}
			f := newFixture(t)
			a := f.open(t, g.options)
			inspected := 0
			for _, r := range a.Inspect(context.Background(), rs, tt.opts...) {
				if r.Inspected {
					inspected++
					if r.Module != "github.com/rm4n0s/"+r.Name {
						t.Errorf("%s: module %q", r.Name, r.Module)
					}
				}
			}
			if inspected != tt.inspected {
				t.Errorf("%d inspected, want %d", inspected, tt.inspected)
			}
		})
	}
}

func TestTheGoCommandGetsTheProfilesAsPrivate(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.notesModule(t)
	a := f.open(t, nil)
	if _, err := a.Install(ctx, []string{"github.com/someone/notes/cmd/notes-sync@v1.3.0"}, InstallOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(f.go_.calls, func(c string) bool { return strings.HasPrefix(c, "with ") }) {
		t.Errorf("GOPRIVATE was given without a profile with a token: %q", f.go_.calls)
	}
	for _, add := range [][2]string{{"Acme", "ghp_acme"}, {"open", ""}, {"other", "ghp_other"}} {
		if err := a.AddProfile(ctx, add[0], add[1]); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name, own, want string
	}{
		{"without the user's own", "", "with GOPRIVATE=github.com/acme/*,github.com/other/*"},
		{"after the user's own", "corp.example/*,", "with GOPRIVATE=corp.example/*,github.com/acme/*,github.com/other/*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f.go_.mu.Lock()
			f.go_.goprivate, f.go_.calls = tt.own, nil
			f.go_.mu.Unlock()
			if _, err := a.Install(ctx, []string{"github.com/someone/notes/cmd/notes-sync@v1.3.0"}, InstallOptions{}, nil); err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(f.go_.calls, tt.want) {
				t.Errorf("calls %q, want %q", f.go_.calls, tt.want)
			}
		})
	}
}

func TestErrorText(t *testing.T) {
	one := errors.New(TagProfileExists, "the profile is in the list already", "login", "acme")
	two := errors.New(TagProfileMissing, "there is no such profile", "login", "nobody")
	tests := []struct {
		name   string
		err    error
		output []string
		want   []string
	}{
		{"none", nil, nil, nil},
		{"one", one, nil, []string{Message(one), "Tag: ProfileExists", "TestErrorText.ProfileExists"}},
		{"joined, with output", errors.Join(one, two), []string{"go: broken", "bad\x1bline"},
			[]string{"Tag: ProfileExists", "Tag: ProfileMissing", "Output:", "go: broken", "bad" + string(rune(0xfffd)) + "line"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ErrorText(tt.err, tt.output)
			if tt.err == nil && got != "" {
				t.Errorf("ErrorText(nil) = %q", got)
			}
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("ErrorText() = %q, lacks %q", got, w)
				}
			}
		})
	}
}

func TestAProfilesTokenIsInTheKeyringOnly(t *testing.T) {
	const token = "ghp_profile_secret_token"
	ctx := context.Background()
	g := newFakeGitHub(t)
	g.repoWith("acme", "secret", "A private app", 3, true)
	g.repoWith("acme", "tool", "A public tool", 9, false)
	g.private["acme/secret"] = "Bearer " + token
	g.files["acme/secret/go.mod"] = "module github.com/acme/secret\n"
	g.files["acme/tool/go.mod"] = "module github.com/acme/tool\n"
	f := newFixture(t)
	f.notesModule(t)
	a := f.open(t, func(o *Options) { g.options(o); o.GitHubKeyring = &fakeKeyring{} })
	if err := a.AddProfile(ctx, "acme", token); err != nil {
		t.Fatal(err)
	}
	found, err := a.FromProfiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	inspected := a.Inspect(ctx, found.Results)
	for _, r := range inspected {
		if r.Err != nil || r.Module == "" {
			t.Errorf("%s: %+v", r.FullName(), r)
		}
	}
	if _, err := a.Install(ctx, []string{"github.com/someone/notes/cmd/notes-sync@v1.3.0"}, InstallOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	// Refused tokens are in no error, and so in no copied text.
	refused := []error{a.AddProfile(ctx, "other", token+" two"), a.EditProfile(ctx, "acme", ProfileEdit{Token: token + "\x1b"})}
	for _, err := range refused {
		if err == nil || strings.Contains(ErrorText(err, nil), token) {
			t.Errorf("a refused token is in the error: %v", ErrorText(err, nil))
		}
	}
	// The token went to the API's search and its private files, in Authorization, and nowhere else.
	for i, q := range g.queries {
		mine := q == "topic:soft-app user:acme"
		if mine != (g.tokens[i] == "Bearer "+token) {
			t.Errorf("the search %q went with %q", q, g.tokens[i])
		}
	}
	for _, c := range g.contents {
		if !strings.HasPrefix(c, "acme/secret/") {
			t.Errorf("the token read another repository's file through the API: %q", c)
		}
	}
	for _, c := range f.go_.calls {
		if strings.Contains(c, token) {
			t.Errorf("the Go command got the token: %q", c)
		}
	}
	if !slices.Contains(f.go_.calls, "with GOPRIVATE=github.com/acme/*") {
		t.Errorf("the Go command did not get GOPRIVATE: %q", f.go_.calls)
	}
	for _, file := range []string{f.iso.Dirs.DatabaseFile(), f.iso.Dirs.LogFile()} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), token) {
			t.Errorf("%s holds the token", file)
		}
	}
}
