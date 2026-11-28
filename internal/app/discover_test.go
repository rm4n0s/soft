package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/store"
)

// fakeGitHub is a fake of GitHub's search and raw files on 127.0.0.1: repos are the results of
// every search, files the raw files by "owner/name/file".
type fakeGitHub struct {
	server *httptest.Server
	mu     sync.Mutex
	repos  []string
	files  map[string]string
	// queries are the searches' queries and tokens the Authorization headers, in order.
	queries, tokens []string
	refuse          int
	// private are the private repositories, "owner/name", with the Authorization that reads
	// their files; contents are the requests of their files.
	private  map[string]string
	contents []string
	// total is the total_count of every search when not 0, else the number of repos; pages are
	// the pages asked for, "page/per_page".
	total int
	pages []string
}

// newFakeGitHub starts a fake GitHub, stopped when the test ends.
func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	g := &fakeGitHub{files: map[string]string{}, private: map[string]string{}}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/api/search/repositories") {
			g.queries = append(g.queries, r.URL.Query().Get("q"))
			g.tokens = append(g.tokens, r.Header.Get("Authorization"))
			if g.refuse != 0 {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.WriteHeader(g.refuse)
				return
			}
			// The page asked for, of per_page results.
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
			g.pages = append(g.pages, strconv.Itoa(page)+"/"+strconv.Itoa(perPage))
			from, to := min(len(g.repos), (page-1)*perPage), min(len(g.repos), page*perPage)
			total := g.total
			if total == 0 {
				total = len(g.repos)
			}
			_, _ = fmt.Fprintf(w, `{"total_count":%d,"items":[%s]}`, total, strings.Join(g.repos[from:to], ","))
			return
		}
		if rest, ok := strings.CutPrefix(r.URL.Path, "/api/repos/"); ok {
			// owner/name/contents/file: a private repository's file, for its token only.
			parts := strings.SplitN(rest, "/", 4)
			g.contents = append(g.contents, rest+" "+r.URL.Query().Get("ref")+" "+r.Header.Get("Authorization"))
			if len(parts) == 4 && parts[2] == "contents" && r.Header.Get("Authorization") == g.private[parts[0]+"/"+parts[1]] {
				if data, ok := g.files[parts[0]+"/"+parts[1]+"/"+parts[3]]; ok {
					_, _ = fmt.Fprint(w, data)
					return
				}
			}
			http.NotFound(w, r)
			return
		}
		if file, ok := strings.CutPrefix(r.URL.Path, "/raw/"); ok {
			if owner, rest, _ := strings.Cut(file, "/"); g.private[owner+"/"+strings.SplitN(rest, "/", 2)[0]] != "" {
				http.NotFound(w, r) // a private repository's files are not served raw
				return
			}
			if r.Header.Get("Authorization") != "" {
				w.WriteHeader(http.StatusTeapot) // the token goes to the API only
				return
			}
			parts := strings.SplitN(file, "/", 4) // owner, name, branch, file
			if len(parts) == 4 {
				if data, ok := g.files[parts[0]+"/"+parts[1]+"/"+parts[3]]; ok {
					_, _ = fmt.Fprint(w, data)
					return
				}
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(g.server.Close)
	return g
}

// repo adds a result of every search.
func (g *fakeGitHub) repo(owner, name, description string) {
	g.repoWith(owner, name, description, 7, false)
}

// repoWith adds a result of every search, with its stars, private or not.
func (g *fakeGitHub) repoWith(owner, name, description string, stars int, private bool) {
	item := map[string]any{"name": name, "owner": map[string]any{"login": owner}, "description": description, "default_branch": "main",
		"stargazers_count": stars, "pushed_at": "2026-11-20T10:00:00Z", "topics": []string{"soft-app"}, "private": private}
	data, _ := json.Marshal(item)
	g.repos = append(g.repos, string(data))
}

// options points an App at the fake.
func (g *fakeGitHub) options(o *Options) {
	o.GitHubAPI, o.GitHubRaw = g.server.URL+"/api", g.server.URL+"/raw"
}

func TestFeaturedAndSearch(t *testing.T) {
	ctx := context.Background()
	g := newFakeGitHub(t)
	g.repo("rm4n0s", "soft", "Installs Go apps")
	f := newFixture(t)
	gh := &fakeKeyring{}
	a := f.open(t, func(o *Options) { g.options(o); o.GitHubKeyring = gh })
	featured, err := a.FromProfiles(ctx)
	if err != nil || len(featured.Results) != 1 || featured.Results[0].FullName() != "rm4n0s/soft" {
		t.Fatalf("Featured() = %+v, %v", featured, err)
	}
	if _, err := a.Search(ctx, "  notes  ", false, 1); err != nil {
		t.Fatal(err)
	}
	if err := a.SetGitHubToken(ctx, "ghp_secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Search(ctx, "", true, 2); err != nil {
		t.Fatal(err)
	}
	want := []string{"topic:soft-app user:rm4n0s", "notes topic:soft-app", "language:Go"}
	if !slices.Equal(g.queries, want) || !slices.Equal(g.tokens, []string{"", "", "Bearer ghp_secret"}) {
		t.Errorf("queries %q, tokens %q", g.queries, g.tokens)
	}
	_, err = a.Search(ctx, strings.Repeat("x", MaxSearchRunes+1), false, 1)
	errtest.Route(t, err, "App.Search.SearchWordsInvalid")
	_, err = a.Search(ctx, "a\x1bb", false, 1)
	errtest.Route(t, err, "App.Search.SearchWordsInvalid")
	g.refuse = http.StatusForbidden
	_, err = a.Search(ctx, "x", false, 1)
	errtest.Route(t, err, "App.Search->Client.Search.GitHubRateLimited")
	_, err = a.FromProfiles(ctx)
	errtest.Route(t, err, "App.FromProfiles->Client.Search.GitHubRateLimited")
}

func TestAKeyringThatFailsSearchesWithoutAToken(t *testing.T) {
	g := newFakeGitHub(t)
	f := newFixture(t)
	a := f.open(t, func(o *Options) {
		g.options(o)
		o.GitHubKeyring = &fakeKeyring{err: errors.New("TestNoKeyring", "no Secret Service")}
	})
	if _, err := a.Search(context.Background(), "x", false, 1); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.tokens, []string{""}) {
		t.Errorf("tokens %q", g.tokens)
	}
}

func TestInspect(t *testing.T) {
	g := newFakeGitHub(t)
	for _, name := range []string{"notes", "plain", "refused", "nomod", "elsewhere", "badmod", "phone", "nowhere"} {
		g.repo("someone", name, "")
	}
	g.files["someone/notes/soft.toml"] = "[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\nid = \"io.example.Notes\"\nicon = \"missing.svg\"\n" +
		"[[app]]\ncmd = \"./cmd/sync\"\nname = \"Sync\"\nterminal = true\n"
	g.files["someone/notes/go.mod"] = "// The notes.\nmodule github.com/someone/notes // the module\n\ngo 1.21\n"
	g.files["someone/plain/go.mod"] = "module github.com/someone/plain\n"
	g.files["someone/refused/soft.toml"] = "[[app]]\ncmd = \"./../evil\"\nname = \"Evil\"\n"
	g.files["someone/refused/go.mod"] = "module github.com/someone/refused\n"
	g.files["someone/nomod/soft.toml"] = "[[app]]\ncmd = \".\"\nname = \"X\"\n"
	g.files["someone/elsewhere/go.mod"] = "module \"example.org/elsewhere\"\n"
	g.files["someone/badmod/go.mod"] = "module -toolexec=evil\n"
	g.files["someone/phone/soft.toml"] = "[[app]]\ncmd = \".\"\nname = \"Phone\"\nid = \"io.example.phone\"\nplatforms = [\"android\", \"linux\"]\n" +
		"[[app]]\ncmd = \"./cmd/p\"\nname = \"Pocket\"\nid = \"io.example.pocket\"\nplatforms = [\"android\"]\n"
	g.files["someone/nowhere/soft.toml"] = "[[app]]\ncmd = \".\"\nname = \"Later\"\nplatforms = [\"windows\"]\n"
	f := newFixture(t)
	a := f.open(t, g.options)
	found, err := a.Search(context.Background(), "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	rs := a.Inspect(context.Background(), found.Results)
	got := map[string]Result{}
	for _, r := range rs {
		got[r.Name] = r
		if r.Err != nil || !r.Inspected {
			t.Errorf("%s: %v, inspected %v", r.Name, r.Err, r.Inspected)
		}
	}
	notes := got["notes"]
	if len(notes.Apps) != 2 || notes.Apps[0].ID != "io.example.Notes" || !notes.Apps[1].Terminal || notes.Module != "github.com/someone/notes" || notes.ModuleDiffers() {
		t.Errorf("notes %+v", notes)
	}
	words := map[string]string{
		"notes": "Notes (" + manifest.Computer + "), Sync (" + manifest.Computer + ")", "plain": "no soft.toml", "nomod": "X (" + manifest.Computer + ")", "elsewhere": "no soft.toml",
		"phone": "Phone (android, linux), Pocket (android)", "nowhere": "Later (no platform this Soft knows)",
		"refused": "soft.toml refused: The module's soft.toml: the cmd of application 1 must be \".\" or start with \"./\", not ./../evil",
	}
	for name, want := range words {
		if w := ResultWords(got[name]); w != want {
			t.Errorf("ResultWords(%s) = %q, want %q", name, w, want)
		}
	}
	errtest.Route(t, got["refused"].Refused, "ManifestCmdInvalid")
	if m, err := got["elsewhere"].InstallModule(); err != nil || m != "example.org/elsewhere" || !got["elsewhere"].ModuleDiffers() {
		t.Errorf("elsewhere: %s, %v", m, err)
	}
	for _, name := range []string{"nomod", "badmod"} {
		_, err := got[name].InstallModule()
		errtest.Route(t, err, "Result.InstallModule.GitHubNoModule")
	}
}

func TestInspectLooksAtTwentyFourAtATime(t *testing.T) {
	g := newFakeGitHub(t)
	for i := range 25 {
		g.repo("someone", fmt.Sprintf("app%02d", i), "")
	}
	f := newFixture(t)
	a := f.open(t, g.options)
	found, err := a.Search(context.Background(), "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	rs := a.Inspect(context.Background(), found.Results)
	inspected := 0
	for _, r := range rs {
		if r.Inspected {
			inspected++
		}
	}
	if len(rs) != 25 || inspected != maxInspected || !rs[maxInspected-1].Inspected || rs[maxInspected].Inspected {
		t.Errorf("%d results, %d inspected", len(rs), inspected)
	}
}

func TestInspectThatFails(t *testing.T) {
	g := newFakeGitHub(t)
	g.repo("someone", "notes", "")
	f := newFixture(t)
	a := f.open(t, g.options)
	found, err := a.Search(context.Background(), "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	g.server.Close()
	rs := a.Inspect(context.Background(), found.Results)
	errtest.Route(t, rs[0].Err, "App.Inspect->App.Inspect.func1->App.inspect->Client.Raw.GitHubRawUnreachable")
	if w := ResultWords(rs[0]); !strings.HasPrefix(w, "cannot be read: ") {
		t.Errorf("ResultWords = %q", w)
	}
}

func TestModulePath(t *testing.T) {
	tests := map[string]string{
		"module example.com/a\n":                     "example.com/a",
		"\n\t module   example.com/a  // x\n":        "example.com/a",
		"module \"example.com/q\"\n":                 "example.com/q",
		"module `example.com/r`\n":                   "example.com/r",
		"go 1.21\n":                                  "",
		"modules example.com/a\n":                    "",
		"module -x\n":                                "",
		"module example.com/a/...\n":                 "",
		"module single\n":                            "",
		"module " + strings.Repeat("a/", 200) + "\n": "",
		"module example.com/a b\n":                   "",
	}
	for data, want := range tests {
		got, ok := modulePath([]byte(data))
		if got != want || ok != (want != "") {
			t.Errorf("modulePath(%q) = %q, %v; want %q", data, got, ok, want)
		}
	}
}

func TestGitHubToken(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	gh := &fakeKeyring{}
	a := f.open(t, func(o *Options) { o.GitHubKeyring = gh })
	if ok, err := a.GitHubTokenStatus(ctx); ok || err != nil {
		t.Fatalf("GitHubTokenStatus() = %v, %v", ok, err)
	}
	if err := a.SetGitHubToken(ctx, "ghp_secret"); err != nil {
		t.Fatal(err)
	}
	if ok, err := a.GitHubTokenStatus(ctx); !ok || err != nil || f.keys.key != "" {
		t.Fatalf("GitHubTokenStatus() = %v, %v; the Claude key %q", ok, err, f.keys.key)
	}
	if removed, err := a.RemoveGitHubToken(ctx); !removed || err != nil {
		t.Fatalf("RemoveGitHubToken() = %v, %v", removed, err)
	}
	if removed, err := a.RemoveGitHubToken(ctx); removed || err != nil {
		t.Fatalf("a second RemoveGitHubToken() = %v, %v", removed, err)
	}
	gh.err = errors.New("TestNoKeyring", "no Secret Service")
	errtest.Route(t, a.SetGitHubToken(ctx, "x"), "TestNoKeyring")
	_, err := a.RemoveGitHubToken(ctx)
	errtest.Route(t, err, "TestNoKeyring")
	log, err := os.ReadFile(f.iso.Dirs.LogFile())
	if err != nil {
		t.Fatal(err)
	}
	if data := string(log); strings.Contains(data, "ghp_secret") || !strings.Contains(data, "a GitHub token was stored") {
		t.Errorf("the log:\n%s", log)
	}
}

func TestAReviewBeforeAnInstall(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.go_.add("example.com/viewer", "v1.0.0", []string{"cmd/viewer"}, map[string]string{
		"go.mod": "module example.com/viewer", "README.md": "# Viewer", "cmd/viewer/main.go": "package main",
	})
	claude := newFakeClaude(t, reviewAnswer)
	a := f.open(t, func(o *Options) { o.ClaudeURL = claude.server.URL })
	if err := a.Set(ctx, settings.LLMModel, settings.ModelOpus); err != nil {
		t.Fatal(err)
	}
	f.keys.key = testAPIKey
	var q Question
	r, err := a.ReviewModule(ctx, "example.com/viewer", "", yes(&q), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Program != "" || r.Module != "example.com/viewer" || r.Version != "v1.0.0" || q.Module != "example.com/viewer" || q.Program != "" {
		t.Errorf("report %+v, question %+v", r, q)
	}
	user := fmt.Sprint(claude.requests()[0]["messages"])
	if !strings.Contains(user, `the Go module \"example.com/viewer\", version \"v1.0.0\"; it is not installed yet`) &&
		!strings.Contains(user, `the Go module "example.com/viewer", version "v1.0.0"; it is not installed yet`) {
		t.Errorf("the request does not say what it is of: %s", user)
	}
	if kept, err := a.ModuleReports(ctx, "example.com/viewer"); err != nil || len(kept) != 1 || kept[0].Kind != store.ReportReview {
		t.Fatalf("ModuleReports() = %+v, %v", kept, err)
	}
	if kept, err := a.Reports(ctx, "viewer"); err != nil || len(kept) != 0 {
		t.Fatalf("Reports() of a program not installed = %+v, %v", kept, err)
	}
	if _, err := a.Install(ctx, []string{"example.com/viewer/cmd/viewer"}, InstallOptions{NoDesktop: true}, nil); err != nil {
		t.Fatal(err)
	}
	kept, err := a.Reports(ctx, "viewer")
	if err != nil || len(kept) != 1 || kept[0].Program != "viewer" || kept[0].Module != "example.com/viewer" || kept[0].Review == nil {
		t.Fatalf("Reports() after the install = %+v, %v", kept, err)
	}
	if _, err := a.AboutModule(ctx, "example.com/viewer", "v1.0.0", func(context.Context, Question) (bool, error) { return false, nil }, nil); err == nil {
		t.Error("about was sent after a no")
	}
}

func TestAReviewOfAModuleRefusals(t *testing.T) {
	ctx := context.Background()
	_, a, _ := reviewFixture(t, reviewAnswer)
	tests := []struct {
		name, module, version, route string
	}{
		{"a pattern", "example.com/viewer/...", "", "App.ReviewModule->moduleTarget.ReviewModulePattern"},
		{"a flag", "-toolexec=evil", "", "App.ReviewModule->moduleTarget->Parse.ArgumentInvalid"},
		{"a version that is a flag", "example.com/viewer", "-x", "App.ReviewModule->moduleTarget->Parse.ArgumentVersionInvalid"},
		{"a module the Go command does not know", "example.com/nothing", "", "App.ReviewModule->App.askModel->fakeGo.Resolve"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := a.ReviewModule(ctx, tt.module, tt.version, yes(new(Question)), nil)
			errtest.Route(t, err, tt.route)
		})
	}
	_, err := a.AboutModule(ctx, "example.com/viewer/...", "", yes(new(Question)), nil)
	errtest.Route(t, err, "App.AboutModule->moduleTarget.ReviewModulePattern")
}

func TestAHostileRepositoryIsMadeSafe(t *testing.T) {
	ctx := context.Background()
	g := newFakeGitHub(t)
	evil := "\x1b[2J\u202e\u0007"
	g.repo("someone", "evil", "Nice"+evil)
	g.repo("someone", "names", "")
	g.repo("someone", "mod", "")
	// soft.toml writes the escape sequence, the bidi override and the bell as TOML escapes.
	tomlEvil := `\u001b[2J\u202e\u0007`
	g.files["someone/evil/soft.toml"] = "[[app]]\ncmd = \"./cmd/x" + tomlEvil + "\"\nname = \"X\"\n"
	g.files["someone/evil/go.mod"] = "module github.com/someone/evil\n"
	g.files["someone/names/soft.toml"] = "[[app]]\ncmd = \".\"\nname = \"Nice" + tomlEvil + "\"\n"
	g.files["someone/names/go.mod"] = "module github.com/someone/names\n"
	g.files["someone/mod/go.mod"] = "module example.org/mod" + evil + "\n"
	f := newFixture(t)
	a := f.open(t, g.options)
	if _, err := a.FromProfiles(ctx); err != nil {
		t.Fatal(err)
	}
	found, err := a.Search(ctx, "x", true, 1)
	if err != nil {
		t.Fatal(err)
	}
	rs := a.Inspect(ctx, found.Results)
	if len(rs) != 3 || rs[0].Refused == nil {
		t.Fatalf("results %+v", rs)
	}
	for _, r := range rs {
		texts := []string{r.Description, r.License, r.Module, ResultWords(r), Message(r.Refused), Message(r.Err)}
		if module, err := r.InstallModule(); err == nil {
			texts = append(texts, module)
		} else {
			texts = append(texts, Message(err))
		}
		for _, text := range texts {
			if sanitize.HasUnsafe(text) {
				t.Errorf("%s: an unsafe text %q", r.Name, text)
			}
		}
	}
	if got := f.launch.Calls(); len(got) != 0 {
		t.Errorf("Discover started %q", got)
	}
}
