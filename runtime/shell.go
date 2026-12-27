package runtime

import (
	"errors"
	"os/exec"
)

// ShellStatement implements the statement SHELL command. As in BASIC, the exit
// code of the command is no error; an error means that the system shell did not
// start.
func ShellStatement(command string) error {
	RestoreTerminal() // INKEY$ may have changed the mode of the keyboard
	err := Shell(command)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil
	}
	return err
}
