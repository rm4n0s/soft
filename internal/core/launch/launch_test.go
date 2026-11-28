package launch

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// recorder is a launcher whose programs are found in found and whose commands are recorded,
// never started.
func recorder(t *testing.T, found map[string]string) (*Launcher, *[]*exec.Cmd) {
	t.Helper()
	l := New(storage.Env{"HOME": "/home/u", "PATH": "/usr/bin", "SOFT_STATE_DIR": "/s", "LANG": "C"})
	var started []*exec.Cmd
	l.lookPath = func(name string) (string, error) {
		if p, ok := found[name]; ok {
			return p, nil
		}
		return "", exec.ErrNotFound
	}
	l.start = func(cmd *exec.Cmd) error {
		started = append(started, cmd)
		return nil
	}
	return &l, &started
}

func TestStart(t *testing.T) {
	l, started := recorder(t, nil)
	if err := l.Start(context.Background(), "/home/u/go/bin/viewer"); err != nil {
		t.Fatal(err)
	}
	cmd := (*started)[0]
	if cmd.Path != "/home/u/go/bin/viewer" || !slices.Equal(cmd.Args, []string{"/home/u/go/bin/viewer"}) || cmd.Dir != "/home/u" {
		t.Errorf("command %s %q in %s", cmd.Path, cmd.Args, cmd.Dir)
	}
	if !slices.Equal(cmd.Env, []string{"HOME=/home/u", "LANG=C", "PATH=/usr/bin"}) {
		t.Errorf("environment %q", cmd.Env)
	}
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid || cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil {
		t.Error("the program is not in a session of its own without standard streams")
	}
	err := l.Start(context.Background(), "viewer")
	errtest.Route(t, err, "Launcher.Start.LaunchPathInvalid")
	l.start = func(*exec.Cmd) error { return errors.New("TestStartRefused", "no") }
	err = l.Start(context.Background(), "/home/u/go/bin/viewer")
	errtest.Route(t, err, "Launcher.Start.LaunchStartFailed")
}

func TestStartInTerminal(t *testing.T) {
	const path, name = "/home/u/go/bin/my tool", `tool "$(touch x)"`
	run := []string{"/bin/sh", "-c", script, "sh", path, name}
	tests := []struct {
		name     string
		found    map[string]string
		terminal string
		want     []string
	}{
		{"the setting", map[string]string{"wezterm": "/usr/bin/wezterm"}, "wezterm start --", append([]string{"/usr/bin/wezterm", "start", "--"}, run...)},
		{"the setting, a full path", nil, "/opt/term/term -e", append([]string{"/opt/term/term", "-e"}, run...)},
		{"xdg-terminal-exec", map[string]string{"xdg-terminal-exec": "/usr/bin/xdg-terminal-exec", "konsole": "/usr/bin/konsole"}, "", append([]string{"/usr/bin/xdg-terminal-exec"}, run...)},
		{"the first of the list", map[string]string{"konsole": "/usr/bin/konsole", "xterm": "/usr/bin/xterm"}, "", append([]string{"/usr/bin/konsole", "-e"}, run...)},
		{"a terminal without arguments", map[string]string{"foot": "/usr/bin/foot"}, "", append([]string{"/usr/bin/foot"}, run...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, started := recorder(t, tt.found)
			if err := l.StartInTerminal(context.Background(), path, name, tt.terminal); err != nil {
				t.Fatal(err)
			}
			cmd := (*started)[0]
			if got := append([]string{cmd.Path}, cmd.Args[1:]...); !slices.Equal(got, tt.want) {
				t.Errorf("command %q, want %q", got, tt.want)
			}
			if !cmd.SysProcAttr.Setsid || cmd.Dir != "/home/u" || slices.ContainsFunc(cmd.Env, func(e string) bool { return strings.HasPrefix(e, "SOFT_") }) {
				t.Errorf("session %v, folder %s, environment %q", cmd.SysProcAttr.Setsid, cmd.Dir, cmd.Env)
			}
		})
	}
	refusals := []struct {
		name, path, terminal, route string
		found                       map[string]string
	}{
		{"a relative path", "tool", "", "Launcher.StartInTerminal.LaunchTerminalProgramInvalid", nil},
		{"no terminal", path, "", "Launcher.StartInTerminal.OpenNoTerminal", nil},
		{"a setting that starts with -", path, "-e evil", "Launcher.StartInTerminal.LaunchTerminalInvalid", nil},
		{"a setting not in PATH", path, "wezterm start", "Launcher.StartInTerminal.LaunchTerminalPathRelative", nil},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			l, started := recorder(t, tt.found)
			err := l.StartInTerminal(context.Background(), tt.path, "tool", tt.terminal)
			errtest.Route(t, err, tt.route)
			if len(*started) != 0 {
				t.Error("something was started")
			}
		})
	}
	t.Run("the terminal cannot be started", func(t *testing.T) {
		l, _ := recorder(t, map[string]string{"xterm": "/usr/bin/xterm"})
		l.start = func(*exec.Cmd) error { return errors.New("TestStartRefused", "no") }
		err := l.StartInTerminal(context.Background(), path, "tool", "")
		errtest.Route(t, err, "Launcher.StartInTerminal.LaunchTerminalStartFailed")
	})
}

// fixture writes a program of the test's own: a shell script.
func fixture(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheScriptKeepsItsArgumentsArguments(t *testing.T) {
	dir := t.TempDir()
	program := fixture(t, dir, "my tool", "echo hello; exit 3")
	name := `tool "$(touch ` + filepath.Join(dir, "pwned") + `)"; touch ` + filepath.Join(dir, "pwned2")
	cmd := exec.Command("/bin/sh", "-c", script, "sh", program, name)
	cmd.Stdin = strings.NewReader("\n")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	want := "hello\n\n" + name + " ended (status 3). Press Enter to close."
	if string(out) != want {
		t.Errorf("printed %q, want %q", out, want)
	}
	for _, f := range []string{"pwned", "pwned2"} {
		if _, err := os.Stat(filepath.Join(dir, f)); !os.IsNotExist(err) {
			t.Errorf("the name was run as a command: %s exists", f)
		}
	}
}

func TestStartDetachedStartsAndReaps(t *testing.T) {
	dir := t.TempDir()
	mark := filepath.Join(dir, "ran")
	program := fixture(t, dir, "prog", `pwd > "`+mark+`"; echo "$SOFT_STATE_DIR" >> "`+mark+`"`)
	l := New(storage.Env{"HOME": dir, "PATH": "/usr/bin:/bin", "SOFT_STATE_DIR": "/secret"})
	if err := l.Start(context.Background(), program); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		data, err := os.ReadFile(mark)
		if err == nil && strings.Count(string(data), "\n") == 2 {
			if string(data) != dir+"\n\n" {
				t.Errorf("the program ran with %q", data)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the program did not run")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFindInPath(t *testing.T) {
	dir := t.TempDir()
	fixture(t, dir, "term", "")
	l := New(storage.Env{"PATH": "relative:" + dir})
	if p, err := l.findInPath("term"); err != nil || p != filepath.Join(dir, "term") {
		t.Errorf("findInPath = %s, %v", p, err)
	}
	for _, name := range []string{"nothing", "../" + filepath.Base(dir) + "/term", "./term"} {
		if p, err := l.findInPath(name); err == nil {
			t.Errorf("findInPath(%s) found %s", name, p)
		}
	}
}
