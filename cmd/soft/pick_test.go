package main

import (
	"context"
	"slices"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestChosen(t *testing.T) {
	for answer, want := range map[string][]int{
		"1": {0}, "1,3": {0, 2}, " 3 , 1 ": {2, 0}, "2 2": {1}, "all": {0, 1, 2}, "A": {0, 1, 2}, "": nil,
	} {
		got, err := chosen(suite, answer)
		var wantPackages []string
		for _, i := range want {
			wantPackages = append(wantPackages, suite.Choices[i].Package)
		}
		if err != nil || !slices.Equal(got, wantPackages) {
			t.Errorf("chosen(%q) = %q, %v; want %q", answer, got, err, wantPackages)
		}
	}
	for _, answer := range []string{"0", "4", "one", "1,x", "-1"} {
		_, err := chosen(suite, answer)
		errtest.Route(t, err, "chosen.SoftPickInvalid")
	}
}

func TestPickByName(t *testing.T) {
	c := &cli{}
	got, err := c.pick(commandFlags{apps: listFlag{"gen", "io.github.someone.notes"}})(context.Background(), suite)
	if err != nil || !slices.Equal(got, []string{suite.Choices[2].Package, suite.Choices[0].Package}) {
		t.Errorf("pick = %q, %v", got, err)
	}
	_, err = c.pick(commandFlags{apps: listFlag{"Notes"}})(context.Background(), suite) // the menu name is not a program's name
	errtest.Route(t, err, "cli.pick.func2.SoftAppUnknown")
	if c.pick(commandFlags{}) != nil {
		t.Error("without a terminal and flags, something asks")
	}
}
