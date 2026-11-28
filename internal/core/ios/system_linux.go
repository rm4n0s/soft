package ios

import "github.com/rm4n0s/errors"

// TagNotOnThisSystem is the error of the iOS operations on Linux.
const TagNotOnThisSystem = "IOSNotOnThisSystem"

// Supported says whether this system runs Xcode: Linux does not.
func Supported() error {
	return errors.New(TagNotOnThisSystem, "iOS apps are built and installed on macOS only")
}

// SimulatorSupported says whether this computer runs the Simulators: Linux does not.
func SimulatorSupported() error { return Supported() }
