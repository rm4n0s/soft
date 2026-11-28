package ios

import (
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestSimulatorSupported(t *testing.T) {
	if err := simulatorSupported("arm64"); err != nil {
		t.Errorf("arm64: %v", err)
	}
	for _, arch := range []string{"amd64", "386", ""} {
		errtest.Route(t, simulatorSupported(arch), "simulatorSupported.IOSSimulatorUnsupported")
	}
}
