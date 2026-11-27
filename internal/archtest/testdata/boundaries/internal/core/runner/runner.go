// Package runner breaks rule 6: it starts programs, which only gotool may.
package runner

import "os/exec"

// Command returns a command.
func Command() *exec.Cmd {
	return exec.Command("true")
}
