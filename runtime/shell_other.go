//go:build !windows

package runtime

import "os/exec"

// shellCommand returns the process that runs command in the shell.
func shellCommand(command string) *exec.Cmd {
	return exec.Command("/bin/sh", "-c", command)
}
