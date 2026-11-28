package apptest

import (
	"context"
	"slices"
	"testing"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestTheFakesPicking(t *testing.T) {
	ctx := context.Background()
	answer := func(packages ...string) app.Pick {
		return func(context.Context, app.PickQuestion) ([]string, error) { return packages, nil }
	}
	f := NewFake(nil)
	f.SetModule(Notes())
	results, err := f.Install(ctx, []string{"example.com/notes@v1", "example.com/other/cmd/x"}, app.InstallOptions{Pick: answer("example.com/notes/tools/gen")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Arg != "example.com/notes/tools/gen@v1.3.0" || results[1].Name != "x" {
		t.Errorf("results %+v", results)
	}
	if want := []string{"Install example.com/notes@v1 example.com/other/cmd/x", "Picked example.com/notes/tools/gen@v1.3.0 example.com/other/cmd/x"}; !slices.Equal(f.Calls(), want) {
		t.Errorf("calls %q", f.Calls())
	}
	tests := []struct {
		name  string
		pick  app.Pick
		route string
	}{
		{"nothing can ask", nil, "Fake.Install->Fake.expand.FakeInstallPickNeeded"},
		{"nothing picked", answer(), "Fake.Install->Fake.expand.FakeInstallNothingPicked"},
		{"a package the module does not have", answer("example.com/evil"), "Fake.Install->Fake.expand.FakeInstallPickInvalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.Install(ctx, []string{"example.com/notes"}, app.InstallOptions{Pick: tt.pick}, nil)
			errtest.Route(t, err, tt.route)
		})
	}
}

func TestTheFakesOpen(t *testing.T) {
	f := NewFake(Programs())
	for name, terminal := range map[string]bool{"editor": false, "lint": true} {
		o, err := f.Open(context.Background(), name)
		if err != nil || o.Name != name || o.InTerminal != terminal {
			t.Errorf("Open(%s) = %+v, %v", name, o, err)
		}
	}
	_, err := f.Open(context.Background(), "nothing")
	errtest.Route(t, err, "Fake.Open.FakeOpenNotInstalled")
}
