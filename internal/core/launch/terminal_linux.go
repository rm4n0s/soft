package launch

// terminals are the terminals tried in order when neither the setting nor xdg-terminal-exec
// gives one, each with the arguments that come before the command it runs.
var terminals = []struct {
	name   string
	before []string
}{
	{"ptyxis", []string{"--new-window", "--"}},
	{"kgx", []string{"--"}},
	{"gnome-terminal", []string{"--"}},
	{"konsole", []string{"-e"}},
	{"xfce4-terminal", []string{"-x"}},
	{"foot", nil},
	{"kitty", nil},
	{"alacritty", []string{"-e"}},
	{"xterm", []string{"-e"}},
}

// defaultTerminal finds the terminal that runs the command run when the setting names none:
// xdg-terminal-exec, else the first of terminals in PATH. It returns the terminal and its
// arguments; ok is false when none is found.
func (l Launcher) defaultTerminal(run []string) (term string, args []string, ok bool) {
	if found, err := l.lookPath("xdg-terminal-exec"); err == nil {
		return found, run, true
	}
	for _, t := range terminals {
		if found, err := l.lookPath(t.name); err == nil {
			return found, append(append([]string{}, t.before...), run...), true
		}
	}
	return "", nil, false
}
