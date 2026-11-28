package main

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// The Tags of soft search and soft github.
const (
	tagSearchJSONFailed    = "SoftSearchJSONFailed"
	tagGitHubActionUnknown = "SoftGitHubActionUnknown"
	tagGitHubKeyUnknown    = "SoftGitHubKeyActionUnknown"
)

// maxDescription is the most characters of a description the table shows.
const maxDescription = 50

// resultJSON is a result as soft search --json prints it.
type resultJSON struct {
	Repository  string    `json:"repository"`
	URL         string    `json:"url"`
	Description string    `json:"description"`
	Stars       int       `json:"stars"`
	Updated     string    `json:"updated"`
	License     string    `json:"license"`
	Topics      []string  `json:"topics"`
	Archived    bool      `json:"archived"`
	Module      *string   `json:"module"`
	Manifest    string    `json:"manifest"`
	Apps        []appJSON `json:"apps"`
	Problem     *string   `json:"problem"`
}

// appJSON is an application of a result's soft.toml.
type appJSON struct {
	Name      string   `json:"name"`
	ID        string   `json:"id"`
	Comment   string   `json:"comment"`
	Terminal  bool     `json:"terminal"`
	Platforms []string `json:"platforms"`
}

// search runs soft search: the soft-app repositories of the profiles without words, else GitHub's search among
// soft-app repositories, or all Go repositories with --all; then their soft.toml and go.mod.
func (c *cli) search(ctx context.Context, a application, cf commandFlags, words []string) error {
	var found app.Results
	var err error
	if len(words) == 0 && !cf.all {
		profiles, perr := a.Profiles(ctx)
		if perr != nil {
			return perr
		}
		if len(profiles) == 0 {
			c.printf("No profile is in Discover: search lists the soft-app repositories of the GitHub users and organizations you add with: soft profile add <login>\n")
			return nil
		}
		found, err = a.FromProfiles(ctx)
	} else {
		found, err = a.Search(ctx, strings.Join(words, " "), cf.all, 1)
	}
	if err != nil {
		return err
	}
	var inspect []app.InspectOpts
	if len(words) == 0 && !cf.all {
		inspect = append(inspect, app.InspectOpts{All: true}) // the profiles' list, all of it
	}
	results := a.Inspect(ctx, found.Results, inspect...)
	if cf.json {
		out := make([]resultJSON, 0, len(results))
		for _, r := range results {
			out = append(out, toJSON(r))
		}
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return errors.NewErr(tagSearchJSONFailed, err)
		}
		c.printf("%s\n", safeJSON(data))
		for _, f := range found.Tokens {
			c.warnf("%s\n", app.TokenFoundWords(f))
		}
		if found.Cut {
			c.warnf("%s\n", app.CutWords)
		}
		return nil
	}
	if len(results) == 0 {
		c.printf("GitHub found no repository.\n")
		for _, f := range found.Tokens {
			c.printf("%s\n", app.TokenFoundWords(f))
		}
		return nil
	}
	rows := make([][]string, 0, len(results))
	for _, r := range results {
		repo := r.FullName()
		if r.ModuleDiffers() {
			repo += " (module " + safe(r.Module) + ")"
		}
		if r.Archived {
			repo += " (archived)"
		}
		rows = append(rows, []string{strconv.Itoa(r.Stars), repo, sanitize.Display(r.Description, maxDescription), app.ResultWords(r)})
	}
	c.table([]string{"STARS", "REPOSITORY", "DESCRIPTION", "APPS"}, rows)
	if more := found.Total - len(results); more > 0 && len(words)+boolCount(cf.all) > 0 {
		c.printf("\n%d more on GitHub; add words to narrow the search.\n", more)
	}
	if len(found.Tokens) > 0 {
		c.printf("\n")
	}
	for _, f := range found.Tokens {
		c.printf("%s\n", app.TokenFoundWords(f))
	}
	if found.Cut {
		c.printf("\n%s\n", app.CutWords)
	}
	return nil
}

// boolCount is 1 for true.
func boolCount(b bool) int {
	if b {
		return 1
	}
	return 0
}

// toJSON is a result as JSON: every text as GitHub and the soft.toml gave it, which safeJSON
// escapes.
func toJSON(r app.Result) resultJSON {
	j := resultJSON{
		Repository: r.FullName(), URL: r.URL(), Description: r.Description, Stars: r.Stars, Updated: timeText(r.Updated),
		License: r.License, Topics: r.Topics, Archived: r.Archived, Apps: []appJSON{},
	}
	if j.Topics == nil {
		j.Topics = []string{}
	}
	if r.Module != "" {
		m := r.Module
		j.Module = &m
	}
	switch {
	case !r.Inspected:
		j.Manifest = "unknown"
	case !r.HasManifest:
		j.Manifest = "none"
	case r.Refused != nil:
		j.Manifest = "refused"
	default:
		j.Manifest = "ok"
	}
	for _, problem := range []error{r.Err, r.Refused} {
		if problem != nil {
			p := app.Message(problem)
			j.Problem = &p
		}
	}
	for _, ra := range r.Apps {
		j.Apps = append(j.Apps, appJSON{Name: ra.Name, ID: ra.ID, Comment: ra.Comment, Terminal: ra.Terminal, Platforms: ra.Platforms})
	}
	return j
}

// githubKey runs soft github key: no argument says whether a token is stored, set stores one,
// remove removes it. The token is never printed.
func (c *cli) githubKey(ctx context.Context, a application, args []string) error {
	action := ""
	if len(args) == 1 {
		action = args[0]
	}
	switch action {
	case "set":
		token, err := c.in.Line(c.stderr, "GitHub token (it is not shown): ", true)
		if err != nil {
			return err
		}
		if err := a.SetGitHubToken(ctx, token); err != nil {
			return err
		}
		c.printf("The GitHub token is stored in the keyring.\n")
	case "remove":
		removed, err := a.RemoveGitHubToken(ctx)
		if err != nil {
			return err
		}
		if removed {
			c.printf("The GitHub token was removed from the keyring.\n")
		} else {
			c.printf("No GitHub token was stored in the keyring.\n")
		}
	default:
		stored, err := a.GitHubTokenStatus(ctx)
		if err != nil {
			return err
		}
		if stored {
			c.printf("A GitHub token is stored in the keyring.\n")
		} else {
			c.printf("No GitHub token is stored in the keyring. Searches work without one, 10 a minute; store one with: soft github key set\n")
		}
	}
	return nil
}
