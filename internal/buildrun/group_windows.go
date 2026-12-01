//go:build windows

package buildrun

import "os/exec"

// group leaves the build as it is: exec.CommandContext kills the build
// process when the context ends.
func group(*exec.Cmd) {}

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
