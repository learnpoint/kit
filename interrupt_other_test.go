//go:build !windows

package main

import (
	"os"
	"syscall"
)

func interruptible() *syscall.SysProcAttr { return nil }

func interrupt(p *os.Process) error { return p.Signal(os.Interrupt) }
