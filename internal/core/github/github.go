// Package github speaks GitHub's REST API for Discover (docs/SPEC.md §22): the search of
// repositories and the raw files of a repository. Everything GitHub returns is hostile text: it
// is bounded, and every name that Soft uses again (an owner, a repository, a branch, a topic) is
// checked; descriptions and licenses are made safe. The token goes to the API only.
package github

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// The Tags of this package's errors.
const (
	TagQueryInvalid      = "GitHubQueryInvalid"
	TagPageInvalid       = "GitHubPageInvalid"
	TagRequestInvalid    = "GitHubRequestInvalid"
	TagUnreachable       = "GitHubUnreachable"
	TagCancelled         = "GitHubCancelled"
	TagRateLimited       = "GitHubRateLimited"
	TagRefused           = "GitHubRefused"
	TagAnswerUnreadable  = "GitHubAnswerUnreadable"
	TagAnswerTooLarge    = "GitHubAnswerTooLarge"
	TagAnswerInvalid     = "GitHubAnswerInvalid"
	TagRawNameInvalid    = "GitHubRawNameInvalid"
	TagRawRequestInvalid = "GitHubRawRequestInvalid"
	TagRawUnreachable    = "GitHubRawUnreachable"
	TagRawCancelled      = "GitHubRawCancelled"
	TagRawRefused        = "GitHubRawRefused"
	TagRawUnreadable     = "GitHubRawUnreadable"
	TagRawTooLarge       = "GitHubRawTooLarge"
	// The Tags of Contents.
	TagContentsNameInvalid    = "GitHubContentsNameInvalid"
	TagContentsRequestInvalid = "GitHubContentsRequestInvalid"
	TagContentsUnreachable    = "GitHubContentsUnreachable"
	TagContentsCancelled      = "GitHubContentsCancelled"
	TagContentsRefused        = "GitHubContentsRefused"
	TagContentsUnreadable     = "GitHubContentsUnreadable"
	TagContentsTooLarge       = "GitHubContentsTooLarge"
)

// The addresses of GitHub that Soft reaches.
const (
	// API is GitHub's REST API.
	API = "https://api.github.com"
	// Raw serves the files of repositories.
	Raw = "https://raw.githubusercontent.com"
)

// Limits of docs/SPEC.md §22.
const (
	// Timeout is how long a request may take.
	Timeout = 20 * time.Second
	// MaxQueryRunes is the longest query a search sends: the user's 256 characters and Soft's
	// qualifiers, or the qualifiers of 20 profiles.
	MaxQueryRunes = 1024
	// PerPage is the number of results of a page, unless SearchOpts says another; MaxPerPage is
	// the most GitHub gives.
	PerPage    = 30
	MaxPerPage = 100
	// MaxResults is how many results of a search GitHub serves: the first 1000. MaxPage is the
	// last page of PerPage results.
	MaxResults = 1000
	MaxPage    = (MaxResults + PerPage - 1) / PerPage
	// MaxAnswerBytes is the largest answer of the API that Soft reads: a page of 100 results.
	MaxAnswerBytes = 4 << 20
	// MaxRawBytes is the largest raw file that Soft reads.
	MaxRawBytes = 64 << 10
	// maxDescription, maxLicense and maxTopics bound the texts of a result.
	maxDescription = 350
	maxLicense     = 64
	maxTopics      = 20
)

// Topic is the topic of the repositories of Soft's applications.
const Topic = "soft-app"

// MaxLoginRunes is the longest login GitHub gives a user or an organization.
const MaxLoginRunes = 39

// ProfilesQuery is the search of the repositories with the topic soft-app of the logins, which
// are the caller's to check (ValidLogin).
func ProfilesQuery(logins []string) string {
	var b strings.Builder
	b.WriteString("topic:" + Topic)
	for _, l := range logins {
		b.WriteString(" user:" + l)
	}
	return b.String()
}

// ValidLogin says whether s is a login GitHub gives a user or an organization: 1 to 39 ASCII
// letters, digits and '-', not starting or ending with '-'.
func ValidLogin(s string) bool {
	if s == "" || len(s) > MaxLoginRunes || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// Repo is a repository of a search's results, checked and bounded.
type Repo struct {
	// Owner and Name are the repository's owner and name: letters, digits, '-', '_' and '.'.
	Owner, Name string
	// Description and License (its SPDX id) are made safe; they may be empty.
	Description, License string
	// DefaultBranch is the branch the raw files are read from.
	DefaultBranch string
	// Stars counts the repository's stars; Updated is when it was last pushed to.
	Stars   int
	Updated time.Time
	// Topics are the repository's topics, each of lower-case letters, digits and '-'.
	Topics []string
	// Archived says that the repository is read-only.
	Archived bool
	// Private says that the repository is private: its files are read through the API, with the
	// token that found it (Contents).
	Private bool
}

// FullName is "owner/name".
func (r Repo) FullName() string { return r.Owner + "/" + r.Name }

// URL is the repository's address on GitHub, made by Soft from its checked names; it is shown,
// never opened.
func (r Repo) URL() string { return "https://github.com/" + r.FullName() }

// Page is a page of a search's results.
type Page struct {
	// Total is the number of results GitHub counts; Repos are those of the page, in its order.
	Total int
	Repos []Repo
	// Skipped counts the results left out because a name of theirs is not one GitHub gives.
	Skipped int
}

// Options are what a Client is made with.
type Options struct {
	// API and Raw are the base addresses; empty are GitHub's own. Tests give a fake server's.
	API, Raw string
	// Token is the user's GitHub token, sent to the API only; empty sends none.
	Token string
	// Transport makes the requests; nil is a transport of its own with the proxy of the
	// environment.
	Transport http.RoundTripper
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// Client speaks to GitHub.
type Client struct {
	api, raw, token string
	http            *http.Client
	now             func() time.Time
}

// New returns a client. It follows no redirect, so that nothing it sends goes to another address.
func New(opts Options) *Client {
	c := &Client{api: strings.TrimRight(opts.API, "/"), raw: strings.TrimRight(opts.Raw, "/"), token: opts.Token, now: opts.Now}
	if c.api == "" {
		c.api = API
	}
	if c.raw == "" {
		c.raw = Raw
	}
	if c.now == nil {
		c.now = time.Now
	}
	transport := opts.Transport
	if transport == nil {
		transport = &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 10 * time.Second}
	}
	c.http = &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c
}

// SearchOpts are the options of a search.
type SearchOpts struct {
	// PerPage is the number of results of a page, within 1 and MaxPerPage; 0 is PerPage.
	PerPage int
}

// Search returns a page of the repositories that query finds, the most starred first: one of
// the pages within GitHub's first MaxResults results. The query is GitHub's search syntax, one
// line of at most MaxQueryRunes characters.
func (c *Client) Search(ctx context.Context, query string, page int, opts ...SearchOpts) (Page, error) {
	perPage := PerPage
	if len(opts) > 0 && opts[0].PerPage != 0 {
		perPage = max(1, min(opts[0].PerPage, MaxPerPage))
	}
	if query == "" || utf8.RuneCountInString(query) > MaxQueryRunes || !utf8.ValidString(query) || sanitize.HasUnsafe(query) {
		return Page{}, errors.New(TagQueryInvalid, "a search is one line of 1 to 1024 characters", "query", sanitize.Display(query, 100))
	}
	if page < 1 || (page-1)*perPage >= MaxResults {
		return Page{}, errors.New(TagPageInvalid, "GitHub serves the first 1000 results of a search", "page", page, "per_page", perPage)
	}
	values := url.Values{"q": {query}, "sort": {"stars"}, "order": {"desc"}, "per_page": {strconv.Itoa(perPage)}, "page": {strconv.Itoa(page)}}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+"/search/repositories?"+values.Encode(), nil)
	if err != nil {
		return Page{}, errors.NewErr(TagRequestInvalid, err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "soft")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Page{}, errors.NewErr(TagCancelled, ctx.Err())
		}
		// The error of the transport names the address, which holds no secret: the token is in a
		// header.
		return Page{}, errors.NewErr(TagUnreachable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		if reset, limited := c.rateLimit(resp); limited {
			return Page{}, errors.New(TagRateLimited, "GitHub's limit of searches is reached", "reset", reset.UTC().Format(time.RFC3339),
				"token", c.token != "")
		}
		return Page{}, errors.New(TagRefused, "GitHub refused the search", "status", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxAnswerBytes+1))
	if err != nil {
		return Page{}, errors.NewErr(TagAnswerUnreadable, err)
	}
	if len(data) > MaxAnswerBytes {
		return Page{}, errors.New(TagAnswerTooLarge, "GitHub's answer is larger than Soft reads", "max", MaxAnswerBytes)
	}
	var answer searchAnswer
	if err := json.Unmarshal(data, &answer); err != nil {
		return Page{}, errors.NewErr(TagAnswerInvalid, err)
	}
	return answer.page(perPage), nil
}

// rateLimit says whether a refusal is GitHub's rate limit, and when it ends: the reset that
// GitHub gives, or the seconds it says to wait, or a minute.
func (c *Client) rateLimit(resp *http.Response) (time.Time, bool) {
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusTooManyRequests {
		return time.Time{}, false
	}
	retry, hasRetry := resp.Header.Get("Retry-After"), resp.Header.Get("Retry-After") != ""
	if resp.Header.Get("X-RateLimit-Remaining") != "0" && !hasRetry && resp.StatusCode != http.StatusTooManyRequests {
		return time.Time{}, false // a refusal of another kind
	}
	if hasRetry {
		if s, err := strconv.Atoi(retry); err == nil && s >= 0 && s <= 3600 {
			return c.now().Add(time.Duration(s) * time.Second), true
		}
	}
	if s, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
		if reset := time.Unix(s, 0); reset.After(c.now()) && reset.Before(c.now().Add(2*time.Hour)) {
			return reset, true
		}
	}
	return c.now().Add(time.Minute), true
}

// searchAnswer is the part of GitHub's answer to a search that Soft reads.
type searchAnswer struct {
	TotalCount int `json:"total_count"`
	Items      []struct {
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
		Description   string    `json:"description"`
		DefaultBranch string    `json:"default_branch"`
		Stars         int       `json:"stargazers_count"`
		PushedAt      time.Time `json:"pushed_at"`
		Topics        []string  `json:"topics"`
		Archived      bool      `json:"archived"`
		Private       bool      `json:"private"`
		License       *struct {
			SPDXID string `json:"spdx_id"`
		} `json:"license"`
	} `json:"items"`
}

// page checks the answer's results: one whose owner, name or branch is not one GitHub gives is
// left out, the texts are made safe and bounded, and topics that are not topics are left out.
func (a searchAnswer) page(perPage int) Page {
	p := Page{Total: max(0, a.TotalCount)}
	for i, item := range a.Items {
		if i >= perPage {
			p.Skipped += len(a.Items) - i
			break
		}
		if !ValidName(item.Owner.Login) || !ValidName(item.Name) || !ValidBranch(item.DefaultBranch) {
			p.Skipped++
			continue
		}
		r := Repo{
			Owner: item.Owner.Login, Name: item.Name, DefaultBranch: item.DefaultBranch,
			Description: sanitize.Display(item.Description, maxDescription),
			Stars:       max(0, item.Stars), Updated: item.PushedAt, Archived: item.Archived, Private: item.Private,
		}
		if item.License != nil {
			r.License = sanitize.Display(item.License.SPDXID, maxLicense)
		}
		for _, t := range item.Topics {
			if len(r.Topics) < maxTopics && validTopic(t) {
				r.Topics = append(r.Topics, t)
			}
		}
		p.Repos = append(p.Repos, r)
	}
	return p
}

// ValidName says whether s is a name GitHub gives an owner or a repository: 1 to 100 letters,
// digits, '-', '_' and '.', not "." or "..", not starting with '-'.
func ValidName(s string) bool {
	if s == "" || len(s) > 100 || s == "." || s == ".." || s[0] == '-' {
		return false
	}
	for _, r := range s {
		if !nameRune(r) {
			return false
		}
	}
	return true
}

// nameRune says whether r may be in a name of GitHub's: an ASCII letter or digit, '-', '_' or '.'.
func nameRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return r == '-' || r == '_' || r == '.'
}

// ValidBranch says whether s is a branch Soft reads raw files from: 1 to 255 characters, none of
// them unsafe, a space, '\\', '?', '#' or '%', no empty, "." or ".." element, not starting with
// '-' or '/'.
func ValidBranch(s string) bool {
	if s == "" || len(s) > 255 || !utf8.ValidString(s) || sanitize.HasUnsafe(s) || s[0] == '-' || strings.ContainsAny(s, " \\?#%") {
		return false
	}
	for part := range strings.SplitSeq(s, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// validTopic says whether s is a GitHub topic: 1 to 50 lower-case letters, digits and '-'.
func validTopic(s string) bool {
	if s == "" || len(s) > 50 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// Raw returns a file at the root of a repository's branch, MaxRawBytes at most; found is false
// when the file is not there. No token is sent: raw files are public.
func (c *Client) Raw(ctx context.Context, owner, name, branch, file string) (data []byte, found bool, err error) {
	if !ValidName(owner) || !ValidName(name) || !ValidBranch(branch) || !ValidName(file) {
		return nil, false, errors.New(TagRawNameInvalid, "a raw file is asked for by checked names",
			"owner", sanitize.Display(owner, 100), "name", sanitize.Display(name, 100), "file", sanitize.Display(file, 100))
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	address := c.raw + "/" + owner + "/" + name + "/" + escapeBranch(branch) + "/" + file
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, false, errors.NewErr(TagRawRequestInvalid, err)
	}
	req.Header.Set("User-Agent", "soft")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, false, errors.NewErr(TagRawCancelled, ctx.Err())
		}
		return nil, false, errors.NewErr(TagRawUnreachable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, false, nil
	default:
		return nil, false, errors.New(TagRawRefused, "GitHub refused a raw file", "status", resp.StatusCode, "file", owner+"/"+name+"/"+file)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, MaxRawBytes+1))
	if err != nil {
		return nil, false, errors.NewErr(TagRawUnreadable, err).SetMetadata("file", owner+"/"+name+"/"+file)
	}
	if len(data) > MaxRawBytes {
		return nil, false, errors.New(TagRawTooLarge, "a raw file is larger than Soft reads", "file", owner+"/"+name+"/"+file, "max", MaxRawBytes)
	}
	return data, true, nil
}

// escapeBranch escapes each element of a branch for a path.
func escapeBranch(branch string) string {
	parts := strings.Split(branch, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// Contents returns a file at the root of a repository's branch through the API, MaxRawBytes at
// most, with the client's token: the way a private repository's files are read (docs/SPEC.md
// §22.4). found is false when the file is not there, or the token cannot see it.
func (c *Client) Contents(ctx context.Context, owner, name, branch, file string) (data []byte, found bool, err error) {
	if !ValidName(owner) || !ValidName(name) || !ValidBranch(branch) || !ValidName(file) {
		return nil, false, errors.New(TagContentsNameInvalid, "a file is asked for by checked names",
			"owner", sanitize.Display(owner, 100), "name", sanitize.Display(name, 100), "file", sanitize.Display(file, 100))
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	address := c.api + "/repos/" + owner + "/" + name + "/contents/" + file + "?" + url.Values{"ref": {branch}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, false, errors.NewErr(TagContentsRequestInvalid, err)
	}
	req.Header.Set("Accept", "application/vnd.github.raw+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "soft")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, false, errors.NewErr(TagContentsCancelled, ctx.Err())
		}
		return nil, false, errors.NewErr(TagContentsUnreachable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, false, nil
	default:
		return nil, false, errors.New(TagContentsRefused, "GitHub refused a file", "status", resp.StatusCode, "file", owner+"/"+name+"/"+file)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, MaxRawBytes+1))
	if err != nil {
		return nil, false, errors.NewErr(TagContentsUnreadable, err).SetMetadata("file", owner+"/"+name+"/"+file)
	}
	if len(data) > MaxRawBytes {
		return nil, false, errors.New(TagContentsTooLarge, "a file is larger than Soft reads", "file", owner+"/"+name+"/"+file, "max", MaxRawBytes)
	}
	return data, true, nil
}
