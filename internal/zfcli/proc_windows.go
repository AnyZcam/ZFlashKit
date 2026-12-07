package zfcli

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// createNoWindow starts a console program without a console window.
const createNoWindow = 0x08000000

// hide keeps a program the app starts from showing a window of its own:
// zfc is a console program, and Windows would open a console for it.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// CanInterrupt is whether a running zfc can be asked to stop its job
// cleanly. Windows has no interrupt signal for a program without a
// console: there the job is canceled by its serial, once zfc has ended.
const CanInterrupt = false

func interrupt(*os.Process) error { return errors.New("no interrupt signal on Windows") }
