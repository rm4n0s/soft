package main

import (
	"context"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
)

// The Tags of soft profile.
const (
	tagProfileActionUnknown = "SoftProfileActionUnknown"
	tagProfileLoginMissing  = "SoftProfileLoginMissing"
	tagProfileFlagMisplaced = "SoftProfileFlagMisplaced"
)

// profile runs soft profile (docs/SPEC.md §14, §22.4): no action lists the profiles; add, edit
// and remove change them. A token is read from standard input, without echo on a terminal, and
// never printed.
func (c *cli) profile(ctx context.Context, a application, cf commandFlags, args []string) error {
	action := ""
	if len(args) > 0 {
		action = args[0]
	}
	switch {
	case action != "" && action != "add" && action != "edit" && action != "remove":
		return errors.New(tagProfileActionUnknown, "soft profile takes add, edit or remove", "action", action)
	case action != "" && len(args) != 2:
		return errors.New(tagProfileLoginMissing, "soft profile "+action+" takes one login", "action", action)
	case (cf.token && action != "add" && action != "edit") || ((cf.noToken || cf.login != "") && action != "edit"):
		return errors.New(tagProfileFlagMisplaced, "--token goes with add and edit, --no-token and --login with edit", "action", action)
	}
	if action == "" {
		return c.listProfiles(ctx, a)
	}
	login := args[1]
	token := ""
	if cf.token {
		var err error
		if token, err = c.in.Line(c.stderr, "GitHub token of "+safe(login)+" (it is not shown): ", true); err != nil {
			return err
		}
	}
	switch action {
	case "add":
		if err := a.AddProfile(ctx, login, token); err != nil {
			return err
		}
		c.printf("added profile %s%s\n", login, withToken(token != ""))
	case "edit":
		edit := app.ProfileEdit{Login: cf.login, Token: token, RemoveToken: cf.noToken}
		if err := a.EditProfile(ctx, login, edit); err != nil {
			return err
		}
		switch {
		case cf.login != "" && cf.login != login:
			c.printf("profile %s is now %s\n", login, cf.login)
		default:
			c.printf("changed profile %s\n", login)
		}
		if token != "" {
			c.printf("Its token is stored in the keyring.\n")
		}
		if cf.noToken {
			c.printf("Its token was removed from the keyring.\n")
		}
	case "remove":
		if err := a.RemoveProfile(ctx, login); err != nil {
			return err
		}
		c.printf("removed profile %s\n", login)
	}
	return nil
}

// withToken is " (with a token)" when has is true.
func withToken(has bool) string {
	if has {
		return " (with a token)"
	}
	return ""
}

// listProfiles prints the profiles and whether each has a token.
func (c *cli) listProfiles(ctx context.Context, a application) error {
	profiles, err := a.Profiles(ctx)
	if err != nil {
		return err
	}
	if len(profiles) == 0 {
		c.printf("No profile. Add a GitHub user or organization with: soft profile add <login>\n")
		return nil
	}
	rows := make([][]string, 0, len(profiles))
	for _, p := range profiles {
		token := "no"
		if p.HasToken {
			token = "yes (private repositories too)"
		}
		rows = append(rows, []string{p.Login, token})
	}
	c.table([]string{"PROFILE", "TOKEN"}, rows)
	return nil
}
