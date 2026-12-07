//go:build !windows

package zfcli

import (
	"os"
	"os/exec"
)

// hide keeps a program the app starts from showing a window of its own.
// Only Windows gives one to a console program.
func hide(*exec.Cmd) {}

// CanInterrupt is whether a running zfc can be asked to stop its job
// cleanly: with an interrupt signal, which Windows does not have.
const CanInterrupt = true

// interrupt asks zfc to stop: it cancels its job at the next point the
// protocol allows, and prints its result.
func interrupt(p *os.Process) error { return p.Signal(os.Interrupt) }
