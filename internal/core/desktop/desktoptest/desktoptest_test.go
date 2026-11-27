package desktoptest

import (
	"context"
	"testing"

	"github.com/rm4n0s/soft/internal/core/desktop"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/icons"
)

func TestFake(t *testing.T) {
	ctx := context.Background()
	f := New()
	e := desktop.Entry{ID: "app", Program: "app"}
	plan := icons.Plan{Files: []icons.Planned{{Path: "/i/48/app.png"}}}
	files, err := f.Install(ctx, e, plan, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || f.Entries["app"].Program != "app" {
		t.Errorf("Install() = %v, %v", files, f.Entries)
	}
	// Another program cannot take the files.
	other := desktop.Entry{ID: "app", Program: "other"}
	errtest.Route(t, f.Check(ctx, other, icons.Plan{}, nil), "Fake.Check->Fake.check.FakeDesktopFileExists")
	// An update that drops the icon.
	files2, err := f.Install(ctx, e, icons.Plan{}, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(files2) != 1 || len(f.Files) != 1 {
		t.Errorf("after the update: %v, %v", files2, f.Files)
	}
	if err := f.Remove(ctx, "app", files2); err != nil {
		t.Fatal(err)
	}
	if len(f.Files) != 0 || len(f.Entries) != 0 {
		t.Errorf("after Remove: %v, %v", f.Files, f.Entries)
	}
	f.Foreign["x.desktop"] = true
	_, err = f.Install(ctx, desktop.Entry{ID: "x", Program: "x"}, icons.Plan{}, nil)
	errtest.Route(t, err, "Fake.Install->Fake.check.FakeDesktopFileExists")

	f.CheckErr, f.InstallErr, f.RemoveErr = true, true, true
	errtest.Route(t, f.Check(ctx, e, plan, nil), "Fake.Check.FakeDesktopCheckFailed")
	_, err = f.Install(ctx, e, plan, nil)
	errtest.Route(t, err, "Fake.Install.FakeDesktopInstallFailed")
	errtest.Route(t, f.Remove(ctx, "app", nil), "Fake.Remove.FakeDesktopRemoveFailed")
	if len(f.Calls) != 8 {
		t.Errorf("Calls = %v", f.Calls)
	}
}
