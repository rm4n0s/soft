package ios_test

import (
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/ios"
)

func TestSupported(t *testing.T) {
	errtest.Route(t, ios.Supported(), "Supported.IOSNotOnThisSystem")
	errtest.Route(t, ios.SimulatorSupported(), "SimulatorSupported->Supported.IOSNotOnThisSystem")
}
