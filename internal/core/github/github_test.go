package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// now is the clock of the tests.
var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// fakeGitHub is a fake API and raw-file server on 127.0.0.1 that records the requests it got.
type fakeGitHub struct {
	server   *httptest.Server
	mu       sync.Mutex
	requests []*http.Request
	// search and raw answer the requests of each kind.
	search   func(w http.ResponseWriter, r *http.Request)
	raw      func(w http.ResponseWriter, r *http.Request)
	contents func(w http.ResponseWriter, r *http.Request)
}

// newFake starts a fake GitHub, stopped when the test ends.
func newFake(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Clone(context.Background()))
		search, raw, contents := f.search, f.raw, f.contents
		f.mu.Unlock()
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/repos/") && contents != nil:
			contents(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/search/repositories") && search != nil:
			search(w, r)
		case strings.HasPrefix(r.URL.Path, "/raw/") && raw != nil:
			raw(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

// client is a client of the fake, with token.
func (f *fakeGitHub) client(token string) *Client {
	return New(Options{API: f.server.URL + "/api", Raw: f.server.URL + "/raw", Token: token, Now: func() time.Time { return now }})
}

// last is the last request the fake got.
func (f *fakeGitHub) last(t *testing.T) *http.Request {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("the fake got no request")
	}
	return f.requests[len(f.requests)-1]
}

// answer is a search's answer with the items given as JSON objects.
func answer(total int, items ...string) string {
	return fmt.Sprintf(`{"total_count":%d,"incomplete_results":false,"items":[%s]}`, total, strings.Join(items, ","))
}

// item is a result of a search.
func item(owner, name, description string) string {
	return fmt.Sprintf(`{"name":%s,"full_name":%s,"owner":{"login":%s},"description":%s,"default_branch":"main",
"stargazers_count":42,"pushed_at":"2026-11-20T10:00:00Z","topics":["soft-app","go"],"archived":false,
"license":{"spdx_id":"MIT"},"html_url":"https://evil.example/"}`, jsonText(name), jsonText(owner+"/"+name), jsonText(owner), jsonText(description))
}

// jsonText is s as a JSON string.
func jsonText(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestSearch(t *testing.T) {
	f := newFake(t)
	f.search = func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, answer(2, item("rm4n0s", "soft", "Installs Go apps"), item("someone", "notes", "")))
	}
	page, err := f.client("ghp_secret").Search(context.Background(), "notes topic:soft-app", 2)
	if err != nil {
		t.Fatal(err)
	}
	r := f.last(t)
	q := r.URL.Query()
	if r.URL.Path != "/api/search/repositories" || q.Get("q") != "notes topic:soft-app" || q.Get("sort") != "stars" || q.Get("order") != "desc" ||
		q.Get("per_page") != "30" || q.Get("page") != "2" {
		t.Errorf("request %s", r.URL)
	}
	if r.Header.Get("User-Agent") != "soft" || r.Header.Get("Authorization") != "Bearer ghp_secret" ||
		r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
		t.Errorf("headers %v", r.Header)
	}
	want := Repo{Owner: "rm4n0s", Name: "soft", Description: "Installs Go apps", License: "MIT", DefaultBranch: "main", Stars: 42,
		Updated: time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC), Topics: []string{"soft-app", "go"}}
	if page.Total != 2 || len(page.Repos) != 2 || !equalRepo(page.Repos[0], want) || page.Repos[1].Name != "notes" {
		t.Errorf("page %+v", page)
	}
	if page.Repos[0].URL() != "https://github.com/rm4n0s/soft" || page.Repos[0].FullName() != "rm4n0s/soft" {
		t.Errorf("URL %s, full name %s", page.Repos[0].URL(), page.Repos[0].FullName())
	}
}

// equalRepo compares two repositories.
func equalRepo(a, b Repo) bool {
	return a.Owner == b.Owner && a.Name == b.Name && a.Description == b.Description && a.License == b.License &&
		a.DefaultBranch == b.DefaultBranch && a.Stars == b.Stars && a.Updated.Equal(b.Updated) && slices.Equal(a.Topics, b.Topics) &&
		a.Archived == b.Archived
}

func TestTheProfilesSearch(t *testing.T) {
	f := newFake(t)
	f.search = func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, answer(2, item("acme", "tool", ""), strings.Replace(item("acme", "secret", ""), `"archived":false`, `"archived":false,"private":true`, 1)))
	}
	query := ProfilesQuery([]string{"rm4n0s", "acme"})
	if query != "topic:soft-app user:rm4n0s user:acme" {
		t.Errorf("ProfilesQuery() = %q", query)
	}
	page, err := f.client("").Search(context.Background(), query, 1)
	if err != nil || len(page.Repos) != 2 || page.Repos[0].Private || !page.Repos[1].Private {
		t.Fatalf("Search() = %+v, %v", page, err)
	}
	r := f.last(t)
	if q := r.URL.Query(); q.Get("q") != query || q.Get("page") != "1" {
		t.Errorf("request %s", r.URL)
	}
	if _, ok := r.Header["Authorization"]; ok {
		t.Error("an Authorization header was sent without a token")
	}
	// The query of 20 profiles of the longest logins fits.
	logins := make([]string, 20)
	for i := range logins {
		logins[i] = strings.Repeat("a", MaxLoginRunes-2) + fmt.Sprintf("%02d", i)
	}
	if _, err := f.client("").Search(context.Background(), ProfilesQuery(logins), 1); err != nil {
		t.Errorf("the query of 20 profiles: %v", err)
	}
}

func TestValidLogin(t *testing.T) {
	tests := []struct {
		login string
		want  bool
	}{
		{"rm4n0s", true},
		{"Some-One", true},
		{"a", true},
		{strings.Repeat("a", 39), true},
		{strings.Repeat("a", 40), false},
		{"", false},
		{"-acme", false},
		{"acme-", false},
		{"ac_me", false},
		{"ac.me", false},
		{"acme user:other", false},
		{"ac\u202eme", false},
	}
	for _, tt := range tests {
		t.Run(tt.login, func(t *testing.T) {
			if got := ValidLogin(tt.login); got != tt.want {
				t.Errorf("ValidLogin(%q) = %v, want %v", tt.login, got, tt.want)
			}
		})
	}
}

func TestHostileResults(t *testing.T) {
	f := newFake(t)
	evil := "\x1b[2J\u202e\u0007"
	f.search = func(w http.ResponseWriter, r *http.Request) {
		long := strings.Repeat("a", 2000)
		_, _ = fmt.Fprint(w, answer(-5,
			item("someone", "app", "Does things"+evil+long),
			item("-evil", "app", ""),
			item("someone", "../etc", ""),
			item("some one", "app", ""),
			strings.Replace(item("someone", "branchy", ""), `"default_branch":"main"`, `"default_branch":"../../x"`, 1),
			strings.Replace(item("someone", "topics", ""), `"topics":["soft-app","go"]`, `"topics":["Soft App","ok-1","`+strings.Repeat("t", 60)+`"]`, 1),
			strings.Replace(item("someone", "license", ""), `"spdx_id":"MIT"`, `"spdx_id":`+jsonText("MIT"+evil), 1),
			strings.Replace(item("someone", "nolicense", ""), `"license":{"spdx_id":"MIT"}`, `"license":null`, 1),
		))
	}
	page, err := f.client("").Search(context.Background(), "x", 1)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range page.Repos {
		names = append(names, r.Name)
		for _, text := range []string{r.Description, r.License} {
			if sanitize.HasUnsafe(text) {
				t.Errorf("%s has an unsafe text %q", r.Name, text)
			}
		}
	}
	if want := []string{"app", "topics", "license", "nolicense"}; !slices.Equal(names, want) || page.Skipped != 4 || page.Total != 0 {
		t.Fatalf("repositories %q, skipped %d, total %d", names, page.Skipped, page.Total)
	}
	if n := len([]rune(page.Repos[0].Description)); n > maxDescription {
		t.Errorf("a description of %d characters", n)
	}
	if !slices.Equal(page.Repos[1].Topics, []string{"ok-1"}) || page.Repos[3].License != "" {
		t.Errorf("topics %q, license %q", page.Repos[1].Topics, page.Repos[3].License)
	}
}

func TestTooManyResults(t *testing.T) {
	f := newFake(t)
	f.search = func(w http.ResponseWriter, r *http.Request) {
		var items []string
		for i := range PerPage + 5 {
			items = append(items, item("someone", fmt.Sprintf("app%d", i), ""))
		}
		_, _ = fmt.Fprint(w, answer(100, items...))
	}
	page, err := f.client("").Search(context.Background(), "x", 1)
	if err != nil || len(page.Repos) != PerPage || page.Skipped != 5 {
		t.Errorf("%d repositories, %d skipped, %v", len(page.Repos), page.Skipped, err)
	}
}

func TestThePerPageOfASearch(t *testing.T) {
	tests := []struct {
		name     string
		perPage  int
		page     int
		sent     string
		valid    bool
		returned int
	}{
		{"the default", 0, 1, "30", true, 30},
		{"a hundred", 100, 1, "100", true, 100},
		{"the last page of a hundred", 100, 10, "100", true, 100},
		{"past GitHub's 1000", 100, 11, "", false, 0},
		{"more than GitHub gives", 500, 1, "100", true, 100},
		{"below one", -3, 1, "1", true, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.search = func(w http.ResponseWriter, r *http.Request) {
				var items []string
				for i := range MaxPerPage + 5 {
					items = append(items, item("someone", fmt.Sprintf("app%d", i), ""))
				}
				_, _ = fmt.Fprint(w, answer(5000, items...))
			}
			page, err := f.client("").Search(context.Background(), "x", tt.page, SearchOpts{PerPage: tt.perPage})
			if !tt.valid {
				errtest.Route(t, err, "Client.Search.GitHubPageInvalid")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := f.last(t).URL.Query().Get("per_page"); got != tt.sent {
				t.Errorf("per_page %q, want %q", got, tt.sent)
			}
			if len(page.Repos) != tt.returned {
				t.Errorf("%d repositories, want %d", len(page.Repos), tt.returned)
			}
		})
	}
}

func TestTheRateLimit(t *testing.T) {
	reset := now.Add(42 * time.Second)
	tests := []struct {
		name    string
		status  int
		headers map[string]string
		token   string
		want    time.Time
	}{
		{"the primary limit", http.StatusForbidden, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": fmt.Sprint(reset.Unix())}, "", reset},
		{"a secondary limit", http.StatusForbidden, map[string]string{"Retry-After": "30"}, "ghp_x", now.Add(30 * time.Second)},
		{"too many requests", http.StatusTooManyRequests, nil, "", now.Add(time.Minute)},
		{"a reset far away", http.StatusForbidden, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": fmt.Sprint(now.Add(48 * time.Hour).Unix())}, "", now.Add(time.Minute)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.search = func(w http.ResponseWriter, r *http.Request) {
				for k, v := range tt.headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tt.status)
			}
			_, err := f.client(tt.token).Search(context.Background(), "x", 1)
			meta := errtest.Route(t, err, "Client.Search.GitHubRateLimited")
			if meta["reset"] != tt.want.Format(time.RFC3339) || meta["token"] != (tt.token != "") {
				t.Errorf("metadata %v, want the reset %s", meta, tt.want.Format(time.RFC3339))
			}
		})
	}
}

func TestSearchFailures(t *testing.T) {
	tests := []struct {
		name   string
		query  string
		page   int
		answer func(w http.ResponseWriter, r *http.Request)
		route  string
	}{
		{"an empty query", "", 1, nil, "Client.Search.GitHubQueryInvalid"},
		{"a query too long", strings.Repeat("a", MaxQueryRunes+1), 1, nil, "Client.Search.GitHubQueryInvalid"},
		{"a query on two lines", "a\nb", 1, nil, "Client.Search.GitHubQueryInvalid"},
		{"page 0", "x", 0, nil, "Client.Search.GitHubPageInvalid"},
		{"a page past the results", "x", MaxPage + 1, nil, "Client.Search.GitHubPageInvalid"},
		{"a refusal", "x", 1, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnprocessableEntity) }, "Client.Search.GitHubRefused"},
		{"forbidden, not a limit", "x", 1, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-RateLimit-Remaining", "10")
			w.WriteHeader(http.StatusForbidden)
		}, "Client.Search.GitHubRefused"},
		{"a redirect", "x", 1, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://evil.example/", http.StatusFound)
		}, "Client.Search.GitHubRefused"},
		{"not JSON", "x", 1, func(w http.ResponseWriter, r *http.Request) { _, _ = fmt.Fprint(w, "<html>") }, "Client.Search.GitHubAnswerInvalid"},
		{"too large", "x", 1, func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, strings.Repeat(" ", MaxAnswerBytes+1))
		}, "Client.Search.GitHubAnswerTooLarge"},
		{"cut short", "x", 1, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			_, _ = fmt.Fprint(w, `{"total_count"`)
		}, "Client.Search.GitHubAnswerUnreadable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.search = tt.answer
			_, err := f.client("ghp_secret").Search(context.Background(), tt.query, tt.page)
			errtest.Route(t, err, tt.route)
			if strings.Contains(fmt.Sprint(err), "ghp_secret") {
				t.Error("the token is in the error")
			}
		})
	}
	t.Run("no server", func(t *testing.T) {
		f := newFake(t)
		c := f.client("ghp_secret")
		f.server.Close()
		_, err := c.Search(context.Background(), "x", 1)
		errtest.Route(t, err, "Client.Search.GitHubUnreachable")
		if strings.Contains(fmt.Sprint(err), "ghp_secret") {
			t.Error("the token is in the error")
		}
	})
	t.Run("a cancelled context", func(t *testing.T) {
		f := newFake(t)
		_, err := f.client("").Search(errtest.Cancelled(), "x", 1)
		errtest.Route(t, err, "Client.Search.GitHubCancelled")
	})
	t.Run("an address that is no address", func(t *testing.T) {
		_, err := New(Options{API: "http://[::1"}).Search(context.Background(), "x", 1)
		errtest.Route(t, err, "Client.Search.GitHubRequestInvalid")
	})
}

func TestRaw(t *testing.T) {
	f := newFake(t)
	f.raw = func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/raw/someone/notes/release/v1/soft.toml", "/raw/someone/notes/main/soft.toml":
			_, _ = fmt.Fprint(w, "[[app]]\n")
		default:
			http.NotFound(w, r)
		}
	}
	c := f.client("ghp_secret")
	data, found, err := c.Raw(context.Background(), "someone", "notes", "main", "soft.toml")
	if err != nil || !found || string(data) != "[[app]]\n" {
		t.Fatalf("Raw() = %q, %v, %v", data, found, err)
	}
	r := f.last(t)
	if _, ok := r.Header["Authorization"]; ok || r.Header.Get("User-Agent") != "soft" {
		t.Errorf("the raw request's headers %v", r.Header)
	}
	if _, found, err := c.Raw(context.Background(), "someone", "notes", "main", "go.mod"); found || err != nil {
		t.Errorf("a missing file: %v, %v", found, err)
	}
	if _, found, err := c.Raw(context.Background(), "someone", "notes", "release/v1", "soft.toml"); !found || err != nil {
		t.Errorf("a branch with a slash: %v, %v", found, err)
	}
}

func TestRawFailures(t *testing.T) {
	tests := []struct {
		name                      string
		owner, repo, branch, file string
		answer                    func(w http.ResponseWriter, r *http.Request)
		route                     string
	}{
		{"an owner that is no name", "../x", "notes", "main", "soft.toml", nil, "Client.Raw.GitHubRawNameInvalid"},
		{"a branch with ..", "someone", "notes", "a/../b", "soft.toml", nil, "Client.Raw.GitHubRawNameInvalid"},
		{"a branch that starts with -", "someone", "notes", "-x", "soft.toml", nil, "Client.Raw.GitHubRawNameInvalid"},
		{"a file in a folder", "someone", "notes", "main", "a/soft.toml", nil, "Client.Raw.GitHubRawNameInvalid"},
		{"a refusal", "someone", "notes", "main", "soft.toml", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}, "Client.Raw.GitHubRawRefused"},
		{"too large", "someone", "notes", "main", "soft.toml", func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, strings.Repeat("#", MaxRawBytes+1))
		}, "Client.Raw.GitHubRawTooLarge"},
		{"cut short", "someone", "notes", "main", "soft.toml", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			_, _ = fmt.Fprint(w, "[[app")
		}, "Client.Raw.GitHubRawUnreadable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.raw = tt.answer
			_, _, err := f.client("").Raw(context.Background(), tt.owner, tt.repo, tt.branch, tt.file)
			errtest.Route(t, err, tt.route)
		})
	}
	t.Run("no server", func(t *testing.T) {
		f := newFake(t)
		c := f.client("")
		f.server.Close()
		_, _, err := c.Raw(context.Background(), "someone", "notes", "main", "soft.toml")
		errtest.Route(t, err, "Client.Raw.GitHubRawUnreachable")
	})
	t.Run("a cancelled context", func(t *testing.T) {
		f := newFake(t)
		_, _, err := f.client("").Raw(errtest.Cancelled(), "someone", "notes", "main", "soft.toml")
		errtest.Route(t, err, "Client.Raw.GitHubRawCancelled")
	})
	t.Run("an address that is no address", func(t *testing.T) {
		_, _, err := New(Options{Raw: "http://[::1"}).Raw(context.Background(), "someone", "notes", "main", "soft.toml")
		errtest.Route(t, err, "Client.Raw.GitHubRawRequestInvalid")
	})
}

func TestValidNames(t *testing.T) {
	for s, want := range map[string]bool{"soft": true, "rm4n0s": true, "a.b_c-d": true, "": false, ".": false, "..": false, "-x": false,
		"a/b": false, "a b": false, "é": false, strings.Repeat("a", 101): false} {
		if ValidName(s) != want {
			t.Errorf("ValidName(%q) = %v", s, !want)
		}
	}
	for s, want := range map[string]bool{"main": true, "release/v1": true, "feature-x": true, "": false, "-x": false, "/x": false, "a//b": false,
		"a/./b": false, "a/../b": false, "a b": false, "a?b": false, "a#b": false, "a%b": false, "a\\b": false, "a\u202eb": false} {
		if ValidBranch(s) != want {
			t.Errorf("ValidBranch(%q) = %v", s, !want)
		}
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	var mu sync.Mutex
	var reached []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		reached = append(reached, r.URL.Path+" "+r.Header.Get("Authorization"))
	}))
	t.Cleanup(other.Close)
	f := newFake(t)
	f.search = func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/search", http.StatusTemporaryRedirect)
	}
	f.raw = func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/raw", http.StatusMovedPermanently)
	}
	c := f.client("ghp_secret")
	_, err := c.Search(context.Background(), "x", 1)
	errtest.Route(t, err, "Client.Search.GitHubRefused")
	_, _, err = c.Raw(context.Background(), "someone", "notes", "main", "soft.toml")
	errtest.Route(t, err, "Client.Raw.GitHubRawRefused")
	f.contents = func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/contents", http.StatusFound)
	}
	_, _, err = c.Contents(context.Background(), "acme", "secret", "main", "soft.toml")
	errtest.Route(t, err, "Client.Contents.GitHubContentsRefused")
	mu.Lock()
	defer mu.Unlock()
	if len(reached) != 0 {
		t.Errorf("a redirect was followed: %q", reached)
	}
}

func TestTheAddresses(t *testing.T) {
	c := New(Options{Token: "ghp_secret"})
	if c.api != "https://api.github.com" || c.raw != "https://raw.githubusercontent.com" {
		t.Errorf("the addresses are %s and %s", c.api, c.raw)
	}
	c = New(Options{API: "http://127.0.0.1:1/api/", Raw: "http://127.0.0.1:1/raw/"})
	if c.api != "http://127.0.0.1:1/api" || c.raw != "http://127.0.0.1:1/raw" {
		t.Errorf("the addresses given are %s and %s", c.api, c.raw)
	}
}

func TestContents(t *testing.T) {
	f := newFake(t)
	f.contents = func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/repos/acme/secret/contents/soft.toml":
			_, _ = fmt.Fprint(w, "[[app]]\n")
		case "/api/repos/acme/secret/contents/huge":
			_, _ = fmt.Fprint(w, strings.Repeat("a", MaxRawBytes+1))
		case "/api/repos/acme/secret/contents/refused":
			w.WriteHeader(http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}
	ctx := context.Background()
	c := f.client("ghp_profile")
	data, found, err := c.Contents(ctx, "acme", "secret", "release/v1", "soft.toml")
	if err != nil || !found || string(data) != "[[app]]\n" {
		t.Fatalf("Contents() = %q, %v, %v", data, found, err)
	}
	r := f.last(t)
	if r.URL.Query().Get("ref") != "release/v1" || r.Header.Get("Authorization") != "Bearer ghp_profile" ||
		r.Header.Get("Accept") != "application/vnd.github.raw+json" || r.Header.Get("User-Agent") != "soft" {
		t.Errorf("request %s, headers %v", r.URL, r.Header)
	}
	if _, found, err := c.Contents(ctx, "acme", "secret", "main", "go.mod"); found || err != nil {
		t.Errorf("Contents() of a missing file = %v, %v", found, err)
	}
	tests := []struct {
		name                      string
		c                         *Client
		owner, repo, branch, file string
		route                     string
	}{
		{"an owner that is no name", c, "-acme", "secret", "main", "soft.toml", "Client.Contents.GitHubContentsNameInvalid"},
		{"a branch that is no branch", c, "acme", "secret", "../x", "soft.toml", "Client.Contents.GitHubContentsNameInvalid"},
		{"a file in a folder", c, "acme", "secret", "main", "a/b", "Client.Contents.GitHubContentsNameInvalid"},
		{"too large", c, "acme", "secret", "main", "huge", "Client.Contents.GitHubContentsTooLarge"},
		{"refused", c, "acme", "secret", "main", "refused", "Client.Contents.GitHubContentsRefused"},
		{"no server", New(Options{API: "http://127.0.0.1:1", Now: func() time.Time { return now }}), "acme", "secret", "main", "soft.toml", "Client.Contents.GitHubContentsUnreachable"},
		{"an API address that is no address", New(Options{API: "http://bad host"}), "acme", "secret", "main", "soft.toml", "Client.Contents.GitHubContentsRequestInvalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := tt.c.Contents(ctx, tt.owner, tt.repo, tt.branch, tt.file)
			errtest.Route(t, err, tt.route)
		})
	}
	t.Run("cancelled", func(t *testing.T) {
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		_, _, err := c.Contents(cctx, "acme", "secret", "main", "soft.toml")
		errtest.Route(t, err, "Client.Contents.GitHubContentsCancelled")
	})
	t.Run("an answer that breaks off", func(t *testing.T) {
		f.contents = func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = fmt.Fprint(w, "short")
		}
		_, _, err := c.Contents(ctx, "acme", "secret", "main", "soft.toml")
		errtest.Route(t, err, "Client.Contents.GitHubContentsUnreadable")
	})
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.requests {
		if strings.HasPrefix(r.URL.Path, "/raw/") {
			t.Errorf("Contents asked the raw server: %s", r.URL)
		}
	}
}
