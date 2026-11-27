// Package gotool may start the Go command.
package gotool

import "os/exec"

// Command returns the Go command.
func Command() *exec.Cmd {
	return exec.Command("go")
}
