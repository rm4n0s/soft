package gui

import (
	"testing"

	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/app/apptest"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/store"
	"github.com/rm4n0s/soft/internal/gui/testutil"
)

// noUnsafeText fails the test when a text on the screen holds a character that sanitize.Display
// does not let through, and returns the texts.
func noUnsafeText(t *testing.T, tester *gluttertest.Tester) []string {
	t.Helper()
	var texts []string
	for _, w := range tester.Widgets(gluttertest.Everything()) {
		tw, ok := w.(gluttertest.TextWidget)
		if !ok {
			continue
		}
		texts = append(texts, tw.PlainText())
		if sanitize.HasUnsafe(tw.PlainText()) {
			t.Errorf("an unsafe text is shown: %q", tw.PlainText())
		}
	}
	return texts
}

// TestHostileTextIsShownSafe shows a program whose every text came from a hostile module, in the
// list and in its details: nothing on the screen holds a control or format character
// (docs/SPEC.md §17).
func TestHostileTextIsShownSafe(t *testing.T) {
	evil := "\x1b[2J\u202e\u200b\x7f\u0085"
	hostile := app.Program{Program: store.Program{
		Name: "evil" + evil, Package: "example.com/evil" + evil, Module: "example.com/evil" + evil, Version: "v1.0.0" + evil,
		Query: "latest" + evil, Toolchain: "go1.27.4" + evil, Path: "/home/user/go/bin/evil" + evil,
		InstalledAt: apptest.Now, UpdatedAt: apptest.Now, CheckedAt: apptest.Now, AvailableVersion: "v2.0.0" + evil,
		Desktop: &store.Desktop{ID: "evil" + evil, Name: "Evil" + evil, Comment: "Does harm" + evil, Icon: "evil"},
		Files:   []string{"/home/user/.local/share/applications/evil" + evil + ".desktop"},
	}}
	tester := testutil.New(t, 900, 600)
	pump(t, tester, apptest.NewFake([]app.Program{hostile}))
	if texts := noUnsafeText(t, tester); len(texts) == 0 {
		t.Fatal("no text on the screen")
	}
	tap(tester, gluttertest.ByTextContaining("Evil"))
	noUnsafeText(t, tester)
	finds(t, tester, "Does harm\uFFFD[2J\uFFFD\uFFFD\uFFFD\uFFFD")
}
