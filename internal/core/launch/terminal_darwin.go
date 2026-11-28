package launch

// osascript runs AppleScript; it is part of macOS.
const osascript = "/usr/bin/osascript"

// terminalScript is the AppleScript that has Terminal run a command: its arguments are the
// words of the command. Terminal runs a command only as a line of text for the user's shell, so
// every word is quoted for the shell by AppleScript itself (quoted form of), and the line starts
// with exec so that the window's shell ends with the command.
var terminalScript = []string{
	"on run argv",
	`set command_line to "exec"`,
	"repeat with word_ in argv",
	`set command_line to command_line & " " & quoted form of word_`,
	"end repeat",
	`tell application "Terminal"`,
	"activate",
	"do script command_line",
	"end tell",
	"end run",
}

// defaultTerminal returns the terminal that runs the command run when the setting names none:
// macOS's Terminal, through osascript, which is always there.
func (l Launcher) defaultTerminal(run []string) (term string, args []string, ok bool) {
	for _, line := range terminalScript {
		args = append(args, "-e", line)
	}
	return osascript, append(args, run...), true
}
