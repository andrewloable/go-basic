package runtime

import (
	"os"
	"os/exec"
	"syscall"
)

// shellCommand returns the process that runs command in cmd.exe.
func shellCommand(command string) *exec.Cmd {
	shell := os.Getenv("COMSPEC")
	if shell == "" {
		shell = "cmd.exe"
	}
	cmd := exec.Command(shell)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: shellLine(shell, command)}
	return cmd
}

// shellLine returns the command line for cmd.exe. The arguments of exec.Command
// cannot be used: they would get \" for each quote in command, which cmd.exe does
// not understand. With /S it removes only the first and the last quote.
func shellLine(shell, command string) string {
	return `"` + shell + `" /S /C "` + command + `"`
}
