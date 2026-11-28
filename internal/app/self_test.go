package app

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestUpdateSoft(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.go_.add(SoftModule, "v0.11.0", []string{"cmd/soft", "cmd/tsoft", "cmd/gsoft"}, map[string]string{"go.mod": "module " + SoftModule})
	f.notesModule(t)
	a := f.open(t, nil)

	_, err := a.UpdateSoft(ctx, nil)
	errtest.Route(t, err, "App.UpdateSoft.SoftNotInstalledBySoft")

	for _, arg := range []string{SoftModule + "/cmd/soft@latest", SoftModule + "/cmd/tsoft@v0.11.0", "github.com/someone/notes/cmd/notes-sync@latest"} {
		if _, err := a.Install(ctx, []string{arg}, InstallOptions{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	f.go_.add(SoftModule, "v0.12.0", []string{"cmd/soft", "cmd/tsoft", "cmd/gsoft"}, map[string]string{"go.mod": "module " + SoftModule})
	f.go_.add("github.com/someone/notes", "v1.4.0", []string{"cmd/notes-sync"}, map[string]string{"go.mod": "module github.com/someone/notes"})
	if _, err := a.Check(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	programs, err := a.Programs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := SoftNewer(programs); got != "v0.12.0" {
		t.Errorf("SoftNewer() = %q", got)
	}

	results, err := a.UpdateSoft(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range results {
		got = append(got, r.Name+" "+r.Before+" "+r.After)
	}
	// soft follows latest; tsoft is pinned to v0.11.0 and stays; notes is another module's.
	if !slices.Equal(got, []string{"soft v0.11.0 v0.12.0", "tsoft v0.11.0 v0.11.0"}) {
		t.Errorf("results %q", got)
	}
	if !strings.Contains(SoftUpdatedWords(results), "next start") || SoftUpdatedWords(results[1:]) != "" {
		t.Errorf("SoftUpdatedWords() = %q, %q", SoftUpdatedWords(results), SoftUpdatedWords(results[1:]))
	}
	if got := names(a, t); !slices.Contains(got, "notes-sync v1.3.0 latest") {
		t.Errorf("another module's program was updated: %q", got)
	}
	programs, _ = a.Programs(ctx)
	if got := SoftNewer(programs); got != "" {
		t.Errorf("SoftNewer() after the update = %q", got)
	}
}
