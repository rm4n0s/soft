package main

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
)

// The Tags of picking on the command line.
const (
	tagAppUnknown  = "SoftAppUnknown"
	tagPickInvalid = "SoftPickInvalid"
)

// pick is how soft install picks from a module: --all takes every program, --app the ones it
// names, and on a terminal the person answers; otherwise nothing can ask (docs/SPEC.md §14).
func (c *cli) pick(cf commandFlags) app.Pick {
	switch {
	case cf.all:
		return func(_ context.Context, q app.PickQuestion) ([]string, error) {
			packages := make([]string, 0, len(q.Choices))
			for _, ch := range q.Choices {
				packages = append(packages, ch.Package)
			}
			return packages, nil
		}
	case len(cf.apps) > 0:
		apps := slices.Clone(cf.apps)
		return func(_ context.Context, q app.PickQuestion) ([]string, error) {
			var packages []string
			for _, name := range apps {
				i := slices.IndexFunc(q.Choices, func(ch app.Choice) bool { return ch.Program == name || (ch.ID != "" && ch.ID == name) })
				if i < 0 {
					return nil, errors.NewErrf(tagAppUnknown, "%s has no program named %s; its programs are: %s", q.Module, name, programs(q))
				}
				packages = append(packages, q.Choices[i].Package)
			}
			return packages, nil
		}
	case c.in != nil && c.in.Terminal():
		return c.askPick
	}
	return nil
}

// programs are the names of the choices, for a sentence.
func programs(q app.PickQuestion) string {
	names := make([]string, 0, len(q.Choices))
	for _, ch := range q.Choices {
		names = append(names, ch.Program)
	}
	return strings.Join(names, ", ")
}

// askPick lists the choices on standard error and reads which, by number, on the terminal.
func (c *cli) askPick(_ context.Context, q app.PickQuestion) ([]string, error) {
	c.warnf("%s\n", app.PickHeader(q))
	for i, ch := range q.Choices {
		c.warnf("  %d  %s\n", i+1, app.PickWords(ch))
	}
	if c.err != nil {
		return nil, c.err
	}
	answer, err := c.in.Line(c.stderr, `Install which? (numbers separated by commas, or "all"): `, false)
	if err != nil {
		return nil, err
	}
	return chosen(q, answer)
}

// chosen reads an answer: "all", or numbers separated by commas or spaces; empty picks nothing.
func chosen(q app.PickQuestion, answer string) ([]string, error) {
	answer = strings.ToLower(strings.TrimSpace(answer))
	var packages []string
	if answer == "all" || answer == "a" {
		for _, ch := range q.Choices {
			packages = append(packages, ch.Package)
		}
		return packages, nil
	}
	for _, f := range strings.FieldsFunc(answer, func(r rune) bool { return r == ',' || r == ' ' }) {
		n, err := strconv.Atoi(f)
		if err != nil || n < 1 || n > len(q.Choices) {
			return nil, errors.NewErrf(tagPickInvalid, "%s is not a number from 1 to %d, so nothing was installed", f, len(q.Choices))
		}
		if p := q.Choices[n-1].Package; !slices.Contains(packages, p) {
			packages = append(packages, p)
		}
	}
	return packages, nil
}
