package launch

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// defaultTerminalCases are the terminals found when the setting names none: Terminal, through
// osascript, whatever is in PATH.
func defaultTerminalCases(run []string) []terminalCase {
	var want []string
	want = append(want, osascript)
	for _, line := range terminalScript {
		want = append(want, "-e", line)
	}
	want = append(want, run...)
	return []terminalCase{
		{"Terminal", nil, "", want},
		{"Terminal before what is in PATH", map[string]string{"xterm": "/usr/bin/xterm", "xdg-terminal-exec": "/usr/bin/xdg-terminal-exec"}, "", want},
	}
}

// defaultTerminalRefusals are the refusals when the setting names no terminal: none on macOS,
// which always has Terminal.
func defaultTerminalRefusals(string) []refusal { return nil }

// TestTerminalScriptQuotesEveryWord runs the AppleScript with osascript, with "return" in place
// of telling Terminal (no window opens), and then the line that Terminal would run: the path and
// the name stay arguments of the shell, whatever they hold.
func TestTerminalScriptQuotesEveryWord(t *testing.T) {
	dir := t.TempDir()
	program := fixture(t, dir, "my 'tool'", "echo hello; exit 3")
	name := `tool "$(touch ` + filepath.Join(dir, "pwned") + `)"; touch ` + filepath.Join(dir, "pwned2") + "'; touch " + filepath.Join(dir, "pwned3")
	tell := slices.Index(terminalScript, `tell application "Terminal"`)
	if tell < 0 || terminalScript[tell+2] != "do script command_line" {
		t.Fatalf("the script is %q", terminalScript)
	}
	lines := append(append(slices.Clone(terminalScript[:tell]), "return command_line"), terminalScript[tell+4:]...)
	var args []string
	for _, line := range lines {
		args = append(args, "-e", line)
	}
	args = append(args, "/bin/sh", "-c", script, "sh", program, name)
	out, err := exec.Command(osascript, args...).Output()
	if err != nil {
		t.Fatalf("osascript: %v", err)
	}
	line := strings.TrimSuffix(string(out), "\n")
	if !strings.HasPrefix(line, "exec '/bin/sh' '-c' ") {
		t.Fatalf("the line is %q", line)
	}
	// Terminal's shell is the user's; zsh and sh read single quotes alike.
	for _, shell := range []string{"/bin/sh", "/bin/zsh"} {
		cmd := exec.Command(shell, "-c", line)
		cmd.Stdin = strings.NewReader("\n")
		got, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: %v", shell, err)
		}
		if want := "hello\n\n" + name + " ended (status 3). Press Enter to close."; string(got) != want {
			t.Errorf("%s printed %q, want %q", shell, got, want)
		}
	}
	for _, f := range []string{"pwned", "pwned2", "pwned3"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("the name ran a command: %s exists", f)
		}
	}
}
