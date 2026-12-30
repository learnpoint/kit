package main

import (
	"os"
	"syscall"
)

// Windows can only send console events to a whole process group, so kit needs
// its own; otherwise the test would interrupt itself.
func interruptible() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// interrupt sends Ctrl+Break, because a new process group ignores Ctrl+C.
// Go reports both as os.Interrupt.
func interrupt(p *os.Process) error {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")
	if ok, _, err := proc.Call(syscall.CTRL_BREAK_EVENT, uintptr(p.Pid)); ok == 0 {
		return err
	}
	return nil
}
