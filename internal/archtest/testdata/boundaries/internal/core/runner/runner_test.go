package runner

import (
	"os/exec"
	"testing"
)

func TestCommand(t *testing.T) {
	_ = exec.Command("true")
}
