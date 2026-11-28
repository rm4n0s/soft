package storage

import "path/filepath"

// applicationsName is the name of the menu entries' folder in the data folder.
const applicationsName = "applications"

// autostartFrom is the autostart folder Resolve finds from HOME and XDG_CONFIG_HOME.
func autostartFrom(home, xdgConfig string) string {
	if xdgConfig != "" {
		return filepath.Join(xdgConfig, "autostart")
	}
	return filepath.Join(home, ".config", "autostart")
}

// applicationsFrom is the applications' folder Resolve finds from HOME: none on Linux, where it
// is in the data folder.
func applicationsFrom(string) string { return "" }
