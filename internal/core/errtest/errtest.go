// Package errtest has what tests of every package use to assert an error by its route
// (CLAUDE.md "Testing errors").
package errtest

import (
	"context"
	"testing"

	"github.com/rm4n0s/errors"
)

// Route fails the test unless err is an *errors.Error whose route holds every given part, and
// returns the error's metadata. A part is a piece of the route, such as "Store.Save->write" or
// "write.WriteFailed"; the last part should end with the Tag.
func Route(t testing.TB, err error, parts ...string) map[string]any {
	t.Helper()
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T: %v", err, err)
	}
	for _, part := range parts {
		if !appErr.HasRoute(part) {
			t.Errorf("unexpected failure path: %s (want %s)", appErr.Route(), part)
		}
	}
	return appErr.Metadata
}

// Cancelled returns a context that is already cancelled.
func Cancelled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}
