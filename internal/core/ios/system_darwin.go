package ios

import "runtime"

// Supported says whether this system runs Xcode: macOS does.
func Supported() error { return nil }

// SimulatorSupported says whether this Mac runs the Simulators that glutter-ios builds for:
// those of Apple silicon (docs/SPEC.md §23.2).
func SimulatorSupported() error { return simulatorSupported(runtime.GOARCH) }
