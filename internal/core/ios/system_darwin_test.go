package ios_test

import (
	"runtime"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/ios"
)

func TestSupported(t *testing.T) {
	if err := ios.Supported(); err != nil {
		t.Errorf("Supported() = %v", err)
	}
	err := ios.SimulatorSupported()
	if runtime.GOARCH == "arm64" {
		if err != nil {
			t.Errorf("SimulatorSupported() = %v", err)
		}
		return
	}
	errtest.Route(t, err, "SimulatorSupported->simulatorSupported.IOSSimulatorUnsupported")
}
