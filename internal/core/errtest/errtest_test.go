package errtest

import (
	"context"
	"testing"

	"github.com/rm4n0s/errors"
)

// fail makes an error, so that the route has a frame below the test.
func fail() error {
	return errors.New("ErrtestExample", "an example", "key", "value")
}

func TestRoute(t *testing.T) {
	meta := Route(t, fail(), "fail.ErrtestExample")
	if meta["key"] != "value" {
		t.Errorf("metadata = %v", meta)
	}
}

func TestCancelled(t *testing.T) {
	if err := Cancelled().Err(); !errors.Is(err, context.Canceled) {
		t.Errorf("Err() = %v", err)
	}
}
