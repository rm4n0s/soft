// Package launch starts an installed program when the user asks (docs/SPEC.md §12.7): by its
// full path, with no arguments, detached from Soft, and in a terminal when it needs one. It is the
// only package that starts a program other than the Go command and the Android SDK's tools.
package launch

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of this package's errors.
const (
	TagPathInvalid          = "LaunchPathInvalid"
	TagTerminalPathInvalid  = "LaunchTerminalProgramInvalid"
	TagStartFailed          = "LaunchStartFailed"
	TagNoTerminal           = "OpenNoTerminal"
	TagTerminalInvalid      = "LaunchTerminalInvalid"
	TagTerminalStartFailed  = "LaunchTerminalStartFailed"
	TagTerminalPathRelative = "LaunchTerminalPathRelative"
)

// script is what a terminal runs: the program, then a line that says it ended, and a wait for
// Enter. The program's path is $1 and its name $2: arguments of the shell, never part of its
// text, so that nothing of them is read as a command.
const script = `"$1"; s=$?; printf '\n%s ended (status %d). Press Enter to close.' "$2" "$s"; read -r _`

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

// Launcher starts programs. Its zero value is not usable: make it with New.
type Launcher struct {
	env  storage.Env
	home string
	// lookPath finds a program in the PATH of env; start starts a command and does not wait
	// for it. Tests replace both.
	lookPath func(name string) (string, error)
	start    func(cmd *exec.Cmd) error
}

// New returns a launcher that starts programs with env (without its SOFT_ variables) in the
// user's home folder.
func New(env storage.Env) Launcher {
	own := storage.Env{}
	for name, value := range env {
		if !strings.HasPrefix(name, "SOFT_") {
			own[name] = value
		}
	}
	l := Launcher{env: own, home: env["HOME"]}
	l.lookPath = l.findInPath
	l.start = startDetached
	return l
}

// findInPath finds name in the PATH of the launcher's environment. A name with a slash is no
// name of PATH: joined to a folder of it, "../" could leave the folder.
func (l Launcher) findInPath(name string) (string, error) {
	if strings.Contains(name, "/") {
		return "", exec.ErrNotFound
	}
	for _, dir := range filepath.SplitList(l.env["PATH"]) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, name)
		if p, err := exec.LookPath(path); err == nil {
			return p, nil
		}
	}
	return "", exec.ErrNotFound
}

// startDetached starts cmd and reaps it on a goroutine of its own when it ends: Soft does not wait
// for the program, and a program that ends must not stay a zombie while Soft runs.
func startDetached(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		// The program is the user's: how it ends is no failure of Soft's, and nothing waits for it.
		_ = cmd.Wait()
	}()
	return nil
}

// command makes the command of a program with its arguments: in a new session, in the home
// folder, with the launcher's environment and no standard streams (they are /dev/null).
func (l Launcher) command(path string, args ...string) *exec.Cmd {
	cmd := exec.Command(path, args...)
	cmd.Dir = l.home
	cmd.Env = l.env.List()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

// Start starts the program at path, which must be absolute, with no arguments.
func (l Launcher) Start(_ context.Context, path string) error {
	if !filepath.IsAbs(path) {
		return errors.New(TagPathInvalid, "the program's path is not absolute", "path", path)
	}
	if err := l.start(l.command(path)); err != nil {
		return errors.NewErr(TagStartFailed, err).SetMetadata("path", path)
	}
	return nil
}

// StartInTerminal starts the program at path in a terminal that stays open until Enter is
// pressed. terminal is the setting terminal.command: words of a command line that the program's
// command is added to; empty finds xdg-terminal-exec, else a terminal of the list.
func (l Launcher) StartInTerminal(_ context.Context, path, name, terminal string) error {
	if !filepath.IsAbs(path) {
		return errors.New(TagTerminalPathInvalid, "the program's path is not absolute", "path", path)
	}
	run := []string{"/bin/sh", "-c", script, "sh", path, name}
	var term string
	var before []string
	switch words := strings.Fields(terminal); {
	case len(words) > 0:
		if strings.HasPrefix(words[0], "-") {
			return errors.New(TagTerminalInvalid, "the terminal of the setting starts with -", "terminal", words[0])
		}
		term, before = words[0], words[1:]
		if !filepath.IsAbs(term) {
			found, err := l.lookPath(term)
			if err != nil {
				return errors.New(TagTerminalPathRelative, "the terminal of the setting is not in PATH", "terminal", term)
			}
			term = found
		}
	default:
		if found, err := l.lookPath("xdg-terminal-exec"); err == nil {
			term = found
			break
		}
		for _, t := range terminals {
			if found, err := l.lookPath(t.name); err == nil {
				term, before = found, t.before
				break
			}
		}
		if term == "" {
			return errors.New(TagNoTerminal, "no terminal was found", "program", name)
		}
	}
	args := append(append([]string{}, before...), run...)
	if err := l.start(l.command(term, args...)); err != nil {
		return errors.NewErr(TagTerminalStartFailed, err).SetMetadata("terminal", term)
	}
	return nil
}
