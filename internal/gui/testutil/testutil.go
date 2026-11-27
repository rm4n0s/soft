// Package testutil is what the tests of the desktop UI share: a tester with the test fonts and a
// way to wait for the work that runs on goroutines (docs/SPEC.md §18).
package testutil

import (
	"testing"
	"time"

	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

// New returns a tester of a view of width×height logical pixels. Its text is drawn with the
// fonts bundled with Glutter (Roboto and Material Icons), never with the system's, so that a
// golden is the same on every machine. It has a fake desktop, so that no tray icon and no
// notification of a test reaches the user's desktop.
func New(t *testing.T, width, height float64) *gluttertest.Tester {
	t.Helper()
	tester, _ := NewWithDesktop(t, width, height)
	return tester
}

// NewWithDesktop is New that also returns the fake desktop: its tray and its notifications.
func NewWithDesktop(t *testing.T, width, height float64) (*gluttertest.Tester, *gluttertest.FakeDesktop) {
	t.Helper()
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "") // nothing of a test talks to the user's session
	tester := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: width, Height: height}})
	return tester, tester.FakeDesktop()
}

// Dark makes the platform ask for a dark theme.
func Dark(tester *gluttertest.Tester) {
	tester.SetPlatformConfiguration(func(c *ui.PlatformConfiguration) { c.PlatformBrightness = ui.BrightnessDark })
}

// WaitFor pumps frames until cond holds: the work of a State.GoErr, an image being decoded and
// the like run on goroutines of their own, in real time. It fails the test after 10 seconds.
func WaitFor(t *testing.T, tester *gluttertest.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		tester.Pump()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited 10 s for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// ImagesDecoded says whether every image on the screen has its picture.
func ImagesDecoded(tester *gluttertest.Tester) bool {
	for _, e := range tester.Elements(gluttertest.ByType[*widgets.RawImage]()) {
		if e.Widget().(*widgets.RawImage).Image() == nil {
			return false
		}
	}
	return true
}

// Settle pumps until the work on goroutines has ended and every image is decoded, then lets the
// animations end.
func Settle(t *testing.T, tester *gluttertest.Tester, done func() bool) {
	t.Helper()
	WaitFor(t, tester, "the work to end and the images to be decoded", func() bool { return done() && ImagesDecoded(tester) })
	tester.PumpAndSettle()
}
