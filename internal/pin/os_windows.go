package pin

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// launch runs exe and returns its exit code. Windows can't replace a running
// process, so this one waits for exe.
func launch(exe string, args, env []string) (int, error) {
	// The console sends Ctrl+C to both processes. Exe decides what to do with
	// it; this process only has to survive to pass on the exit code.
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)

	cmd := exec.Command(exe, args...)
	cmd.Env = env
	// The real files rather than writers, so exe can detect a terminal.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// moveFile moves a finished download into place and fails if to exists.
// os.Rename would replace it, and another kit that starts the file at that
// moment would get a sharing violation.
func moveFile(from, to string) error {
	fromPtr, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	toPtr, err := syscall.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return syscall.MoveFile(fromPtr, toPtr)
}
