package storage

import "path/filepath"

// otherDirs decides the folders that have no flag (docs/SPEC.md §5.1): the autostart folder,
// $XDG_CONFIG_HOME/autostart else ~/.config/autostart (empty when HOME is not known either), and
// the runtime folder, $XDG_RUNTIME_DIR/soft else <state>/run. The menu entries' folder is not
// one of them on Linux: it is in the data folder (applicationsDir), so it is left empty.
func otherDirs(state string, env Env) (autostart, runtime, applications string) {
	if dir := env["XDG_CONFIG_HOME"]; filepath.IsAbs(dir) {
		autostart = filepath.Join(dir, "autostart")
	} else if home := env["HOME"]; filepath.IsAbs(home) {
		autostart = filepath.Join(home, ".config", "autostart")
	}
	return autostart, runtimeDir(state, env), ""
}

// applicationsDir is the folder of the menu entries: <data>/applications.
func applicationsDir(d Dirs) string { return filepath.Join(d.Data, "applications") }
