//go:build !windows

package pin

import (
	"os"
	"syscall"
)

// launch replaces this process with exe, so output, exit code and signals
// need no forwarding. It only returns if exe can't be started.
func launch(exe string, args, env []string) (int, error) {
	return 0, syscall.Exec(exe, append([]string{exe}, args...), env)
}

// moveFile moves a finished download into place. Replacing a file another
// kit is running is safe here: that kit keeps the old one open.
func moveFile(from, to string) error {
	return os.Rename(from, to)
}
