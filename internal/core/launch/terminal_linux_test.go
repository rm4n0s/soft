package launch

// defaultTerminalCases are the terminals found when the setting names none.
func defaultTerminalCases(run []string) []terminalCase {
	return []terminalCase{
		{"xdg-terminal-exec", map[string]string{"xdg-terminal-exec": "/usr/bin/xdg-terminal-exec", "konsole": "/usr/bin/konsole"}, "", append([]string{"/usr/bin/xdg-terminal-exec"}, run...)},
		{"the first of the list", map[string]string{"konsole": "/usr/bin/konsole", "xterm": "/usr/bin/xterm"}, "", append([]string{"/usr/bin/konsole", "-e"}, run...)},
		{"a terminal without arguments", map[string]string{"foot": "/usr/bin/foot"}, "", append([]string{"/usr/bin/foot"}, run...)},
	}
}

// defaultTerminalRefusals are the refusals when the setting names no terminal.
func defaultTerminalRefusals(path string) []refusal {
	return []refusal{{"no terminal", path, "", "Launcher.StartInTerminal.OpenNoTerminal", nil}}
}
