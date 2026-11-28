package apptest

import (
	"context"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/store"
)

// TagFakeSoftNotInstalled is the Tag of the fake's UpdateSoft without Soft's programs.
const TagFakeSoftNotInstalled = "FakeSoftNotInstalled"

// SoftPrograms are Soft's own programs as Soft installed them: gsoft, for which the last check
// found v0.12.1, and tsoft, up to date.
func SoftPrograms() []app.Program {
	return []app.Program{
		{Program: store.Program{
			Name: "gsoft", Package: app.SoftModule + "/cmd/gsoft", Module: app.SoftModule, Version: "v0.12.0",
			Query: "latest", Toolchain: "go1.27.4", Path: "/home/user/go/bin/gsoft", AvailableVersion: "v0.12.1",
			InstalledAt: Now.Add(-24 * time.Hour), UpdatedAt: Now.Add(-24 * time.Hour), CheckedAt: Now.Add(-time.Hour),
			Desktop: &store.Desktop{ID: "gsoft", Name: "Soft", Icon: "gsoft"},
		}},
		{Program: store.Program{
			Name: "tsoft", Package: app.SoftModule + "/cmd/tsoft", Module: app.SoftModule, Version: "v0.12.1",
			Query: "latest", Toolchain: "go1.27.4", Path: "/home/user/go/bin/tsoft",
			InstalledAt: Now.Add(-24 * time.Hour), UpdatedAt: Now.Add(-time.Hour), CheckedAt: Now.Add(-time.Hour),
		}},
	}
}

// UpdateSoft updates Soft's own programs in the list, as Update does.
func (f *Fake) UpdateSoft(ctx context.Context, progress app.Progress) ([]app.UpdateResult, error) {
	f.record("UpdateSoft", nil)
	f.mu.Lock()
	var names []string
	for _, p := range f.programs {
		if p.Module == app.SoftModule {
			names = append(names, p.Name)
		}
	}
	f.mu.Unlock()
	if len(names) == 0 {
		return nil, errors.New(TagFakeSoftNotInstalled, "none of Soft's programs is in the list")
	}
	return f.Update(ctx, names, progress)
}
