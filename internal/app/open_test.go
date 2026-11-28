package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/settings"
)

func TestOpenAProgram(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.notesModule(t)
	a := f.open(t, nil)
	install(t, a, InstallOptions{}, "github.com/someone/notes/cmd/notes", "github.com/someone/notes/cmd/notes-sync")
	bin := f.iso.Dirs.Bin

	opened, err := a.Open(ctx, "notes")
	if err != nil || opened != (Opened{Name: "notes"}) {
		t.Fatalf("Open(notes) = %+v, %v", opened, err)
	}
	opened, err = a.Open(ctx, "notes-sync")
	if err != nil || !opened.InTerminal {
		t.Fatalf("Open(notes-sync) = %+v, %v", opened, err)
	}
	if err := a.Set(ctx, settings.TerminalCommand, "wezterm start --"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Open(ctx, "notes-sync"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"start " + filepath.Join(bin, "notes"),
		"terminal " + filepath.Join(bin, "notes-sync") + " notes-sync ",
		"terminal " + filepath.Join(bin, "notes-sync") + " notes-sync wezterm start --",
	}
	if got := f.launch.Calls(); !slices.Equal(got, want) {
		t.Errorf("started %q, want %q", got, want)
	}
}

func TestOpenAProgramRefusals(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.notesModule(t)
	a := f.open(t, nil)
	install(t, a, InstallOptions{}, "github.com/someone/notes/cmd/notes")
	_, err := a.Open(ctx, "nobody")
	errtest.Route(t, err, "App.Open.OpenProgramNotInstalled")
	f.launch.Err = errors.New("TestLaunchFailed", "no")
	_, err = a.Open(ctx, "notes")
	errtest.Route(t, err, "TestLaunchFailed")
	if err := os.Remove(filepath.Join(f.iso.Dirs.Bin, "notes")); err != nil {
		t.Fatal(err)
	}
	_, err = a.Open(ctx, "notes")
	errtest.Route(t, err, "App.Open.OpenProgramMissing")
	if n := len(f.launch.Calls()); n != 1 {
		t.Errorf("%d starts; a missing program was started", n)
	}
}

func TestNoOperationStartsAProgram(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.notesModule(t)
	f.appModule(t, "v1.0.0")
	a := f.open(t, nil)
	k := &asked{answer: []int{0, 1, 2}}
	if _, err := a.Install(ctx, []string{"github.com/someone/notes"}, InstallOptions{Pick: k.pick}, nil); err != nil {
		t.Fatal(err)
	}
	install(t, a, InstallOptions{}, "github.com/someone/app/cmd/app@v1.0.0")
	f.appModule(t, "v1.1.0")
	if _, err := a.Check(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Update(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Remove(ctx, []string{"app", "gen"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.launch.Calls(); len(got) != 0 {
		t.Errorf("an operation started %q", got)
	}
}
