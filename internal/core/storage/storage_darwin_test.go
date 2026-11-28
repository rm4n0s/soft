package storage

import "path/filepath"

// applicationsName is the name of the app bundles' folder in the data folder, without HOME.
const applicationsName = "Applications"

// autostartFrom is the folder of the launch agents Resolve finds from HOME; XDG_CONFIG_HOME
// does not count on macOS.
func autostartFrom(home, _ string) string { return filepath.Join(home, "Library", "LaunchAgents") }

// applicationsFrom is the applications' folder Resolve finds from HOME, "" without one.
func applicationsFrom(home string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(home, "Applications")
}
