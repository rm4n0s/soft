package app

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/github"
	"github.com/rm4n0s/soft/internal/core/keyring"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// The Tags of Discover.
const (
	TagSearchWordsInvalid = "SearchWordsInvalid"
	TagGitHubNoModule     = "GitHubNoModule"
)

// Limits of Discover (docs/SPEC.md §22).
const (
	// MaxSearchRunes is the longest search the user may type.
	MaxSearchRunes = 256
	// maxInspected is how many results of a page Inspect looks at, MaxInspectedAll how many of
	// the profiles' list, inspectWorkers how many at once.
	maxInspected    = 20
	MaxInspectedAll = 200
	inspectWorkers  = 4
	// maxModulePath bounds the module path read from a go.mod.
	maxModulePath = 300
)

// The qualifiers a search adds to the user's words.
const (
	// TopicQualifier keeps a search to the repositories of Soft's topic.
	TopicQualifier = "topic:soft-app"
	// GoQualifier is a search of all Go repositories.
	GoQualifier = "language:Go"
)

// ResultApp is an application that a repository's soft.toml names.
type ResultApp struct {
	// Name, ID and Comment are those of its [[app]], checked like an install's.
	Name, ID, Comment string
	// Terminal says that it runs in a terminal.
	Terminal bool
	// Platforms are where it runs.
	Platforms []string
}

// Result is a repository that a search found, and what Inspect found of it.
type Result struct {
	github.Repo
	// Inspected says that Inspect read its soft.toml and go.mod; Err says why it could not.
	Inspected bool
	Err       error
	// HasManifest says that it has a soft.toml; Apps are the applications it names, or Refused
	// says why it is refused (its sentence is app.Message's).
	HasManifest bool
	Apps        []ResultApp
	Refused     error
	// Module is the module path of its go.mod; empty when it has no go.mod Soft can read.
	Module string
	// FoundBy is the profile whose token found it, which reads its files when it is private;
	// empty for the GitHub token.
	FoundBy string
}

// CutWords say that GitHub's limit left some of the profiles' repositories out of their list.
const CutWords = "GitHub gives the first 1000 repositories of a search: the profiles have more, which are not listed."

// Results are a page of a search, or the profiles' list.
type Results struct {
	// Total is the number of results GitHub counts; Results those of the page; Skipped the
	// results left out because GitHub gave a name that is no name.
	Total   int
	Results []Result
	Skipped int
	// Cut says that GitHub's limit of 1000 results a search left some of the profiles' out.
	Cut bool
	// Tokens are what the search of each profile with a token found, in the profiles' order.
	Tokens []TokenFound
}

// TokenFound is what the search of a profile with a token found: its results, and how many of
// them are private, which only the token can read (docs/SPEC.md §22.4).
type TokenFound struct {
	Login            string
	Results, Private int
}

// TokenFoundWords say what a profile's token reads: its private repositories, or none, with what
// the token needs to read them.
func TokenFoundWords(f TokenFound) string {
	login := sanitize.Display(f.Login, 60)
	switch f.Private {
	case 0:
		return login + ": its token reads no private repository. To list the private ones, give the token access to them (a fine-grained token: Repository access to them and Metadata: read; a classic token: the repo scope)."
	case 1:
		return login + ": its token reads 1 private repository."
	}
	return login + ": its token reads " + strconv.Itoa(f.Private) + " private repositories."
}

// Search returns a page of the repositories GitHub finds for the user's words: among those of
// the topic soft-app, or among all Go repositories with all.
func (a *App) Search(ctx context.Context, words string, all bool, page int) (Results, error) {
	words = strings.TrimSpace(words)
	if utf8.RuneCountInString(words) > MaxSearchRunes || !utf8.ValidString(words) || sanitize.HasUnsafe(words) {
		return Results{}, errors.New(TagSearchWordsInvalid, "a search is one line of at most 256 characters", "words", sanitize.Display(words, 80))
	}
	query := TopicQualifier
	if all {
		query = GoQualifier
	}
	if words != "" {
		query = words + " " + query
	}
	found, err := a.github(ctx).Search(ctx, query, page)
	if err != nil {
		return Results{}, err
	}
	a.log.Info("GitHub was searched", "words", words, "all", all, "page", page, "results", len(found.Repos), "total", found.Total)
	return results(found), nil
}

// results makes the results of a page of GitHub's.
func results(page github.Page) Results {
	r := Results{Total: page.Total, Skipped: page.Skipped}
	for _, repo := range page.Repos {
		r.Results = append(r.Results, Result{Repo: repo})
	}
	return r
}

// github is a client of GitHub with the user's token, when the keyring has one. A keyring that
// cannot be asked is no reason not to search: the search goes without a token.
func (a *App) github(ctx context.Context) *github.Client {
	token, err := a.githubKeyring.Get(ctx)
	if err != nil {
		token = ""
		if e, ok := errors.FromError(err); !ok || e.Tag != keyring.TagKeyMissing {
			a.log.Warn("the GitHub token cannot be read; GitHub is asked without it", "err", err)
		}
	}
	return github.New(github.Options{API: a.githubAPI, Raw: a.githubRaw, Token: token, Now: a.now})
}

// InspectOpts are the options of Inspect.
type InspectOpts struct {
	// All reads the files of the first MaxInspectedAll results, for the profiles' list, instead of
	// a search's first 20.
	All bool
}

// Inspect reads the soft.toml and the go.mod of the first 20 results (200 with All), four at a
// time, and returns the results with what it found; the others are returned as they were. A
// result whose files cannot be read has its Err; the others are still read.
func (a *App) Inspect(ctx context.Context, rs []Result, opts ...InspectOpts) []Result {
	out := slices.Clone(rs)
	limit := maxInspected
	if len(opts) > 0 && opts[0].All {
		limit = MaxInspectedAll
	}
	// One client for each token, made before the work starts: the keyring is asked once for each.
	clients := map[string]*github.Client{}
	failed := map[string]error{}
	for i := range min(len(out), limit) {
		by := out[i].FoundBy
		if !out[i].Private {
			by = ""
		}
		if _, ok := clients[by]; ok || failed[by] != nil {
			continue
		}
		if c, err := a.profileClient(ctx, by); err != nil {
			failed[by] = err
		} else {
			clients[by] = c
		}
	}
	slots := make(chan struct{}, inspectWorkers)
	var wg sync.WaitGroup
	for i := range min(len(out), limit) {
		r := &out[i]
		by := r.FoundBy
		if !r.Private {
			by = ""
		}
		if err := failed[by]; err != nil {
			r.Err = err
			continue
		}
		client := clients[by]
		run := errors.Async(func() error { return a.inspect(ctx, client, r) })
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			r.Err = run() // each goroutine writes its own result only
		}()
	}
	wg.Wait()
	return out
}

// inspect reads a result's go.mod and soft.toml, and checks the soft.toml as an install would. A
// private repository's files are read through the API with the client's token, a public one's
// from the raw files, without a token.
func (a *App) inspect(ctx context.Context, client *github.Client, r *Result) error {
	read := client.Raw
	if r.Private {
		read = client.Contents
	}
	manifestData, hasManifest, err := read(ctx, r.Owner, r.Name, r.DefaultBranch, manifest.FileName)
	if err != nil {
		return err
	}
	modData, hasMod, err := read(ctx, r.Owner, r.Name, r.DefaultBranch, "go.mod")
	if err != nil {
		return err
	}
	r.Inspected, r.HasManifest = true, hasManifest
	if hasMod {
		r.Module, _ = modulePath(modData)
	}
	if !hasManifest {
		return nil
	}
	module := r.Module
	if module == "" {
		module = "github.com/" + r.FullName()
	}
	apps, _, err := manifest.Parse(manifestData, module)
	if err != nil {
		r.Refused = err
		return nil
	}
	for _, app := range apps {
		r.Apps = append(r.Apps, ResultApp{Name: app.Name, ID: app.ID, Comment: app.Comment, Terminal: app.Terminal, Platforms: app.Platforms})
	}
	return nil
}

// modulePath reads the module path of a go.mod: its module line, checked like an argument of an
// install. ok is false when it has none Soft takes.
func modulePath(data []byte) (path string, ok bool) {
	for line := range strings.SplitSeq(string(data), "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		rest, found := strings.CutPrefix(line, "module")
		if !found || rest == "" || (rest[0] != ' ' && rest[0] != '\t' && rest[0] != '"') {
			continue
		}
		path = strings.TrimSpace(rest)
		if unquoted, err := strconv.Unquote(path); err == nil {
			path = unquoted
		}
		arg, err := pkgarg.Parse(path)
		if err != nil || arg.Package != path || arg.IsPattern() || len(path) > maxModulePath || !strings.Contains(path, "/") {
			return "", false
		}
		return path, true
	}
	return "", false
}

// InstallModule is the module that installing the result installs: its go.mod's.
func (r Result) InstallModule() (string, error) {
	if r.Module == "" {
		return "", errors.New(TagGitHubNoModule, "the repository has no go.mod that Soft can read", "repository", r.FullName())
	}
	return r.Module, nil
}

// ModuleDiffers says that the module path is not the repository's address, which a UI shows.
func (r Result) ModuleDiffers() bool {
	return r.Module != "" && r.Module != "github.com/"+r.FullName()
}

// ResultWords says what a result's soft.toml gives, in one line: its applications and their
// platforms, or that it has none, or why it is refused.
func ResultWords(r Result) string {
	switch {
	case !r.Inspected && r.Err != nil:
		return "cannot be read: " + strings.TrimSuffix(strings.SplitN(Message(r.Err), "\n", 2)[0], ".")
	case !r.Inspected:
		return ""
	case !r.HasManifest:
		return "no soft.toml"
	case r.Refused != nil:
		return "soft.toml refused: " + strings.TrimSuffix(strings.SplitN(Message(r.Refused), "\n", 2)[0], ".")
	case len(r.Apps) == 0:
		return "soft.toml names no app"
	}
	parts := make([]string, 0, len(r.Apps))
	for _, app := range r.Apps {
		platforms := strings.Join(app.Platforms, ", ")
		if platforms == "" {
			platforms = "no platform this Soft knows"
		}
		parts = append(parts, sanitize.Display(app.Name, 80)+" ("+platforms+")")
	}
	return strings.Join(parts, ", ")
}

// GitHubTokenStatus says whether a GitHub token is stored in the keyring.
func (a *App) GitHubTokenStatus(ctx context.Context) (bool, error) {
	return a.githubKeyring.Status(ctx)
}

// SetGitHubToken stores the GitHub token in the keyring, replacing the one before. The token is
// logged nowhere.
func (a *App) SetGitHubToken(ctx context.Context, token string) error {
	if err := a.githubKeyring.Set(ctx, token); err != nil {
		return err
	}
	a.log.Info("a GitHub token was stored in the keyring")
	return nil
}

// RemoveGitHubToken removes the GitHub token from the keyring and says whether there was one.
func (a *App) RemoveGitHubToken(ctx context.Context) (bool, error) {
	removed, err := a.githubKeyring.Remove(ctx)
	if err != nil {
		return false, err
	}
	if removed {
		a.log.Info("the GitHub token was removed from the keyring")
	}
	return removed, nil
}
