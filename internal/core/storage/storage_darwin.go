package storage

import "path/filepath"

// otherDirs decides the folders that have no flag on macOS (docs/SPEC.md §5.1, D48): the
// autostart folder is ~/Library/LaunchAgents, the runtime folder $XDG_RUNTIME_DIR/soft else
// <state>/run, and the applications' folder, where the app bundles go, ~/Applications. The two
// from HOME are empty when HOME is not known.
func otherDirs(state string, env Env) (autostart, runtime, applications string) {
	if home := env["HOME"]; filepath.IsAbs(home) {
		autostart = filepath.Join(home, "Library", "LaunchAgents")
		applications = filepath.Join(home, "Applications")
	}
	return autostart, runtimeDir(state, env), applications
}

// applicationsDir is the folder of the app bundles: the one Resolve found, else
// <data>/Applications (no HOME, or Dirs made by hand).
func applicationsDir(d Dirs) string {
	if d.Applications != "" {
		return d.Applications
	}
	return filepath.Join(d.Data, "Applications")
}
