package main

import (
	"os"
	"os/exec"
	"strconv"
	"sync"
)

// keepAwake keeps the computer from going to sleep on its own until the
// function it returns is called: a computer that sleeps suspends USB, and
// the app would lose the camera in the middle of a job. macOS has a program
// for it, which holds the computer awake for as long as this app runs, or
// until it is ended.
func keepAwake() (release func()) {
	cmd := exec.Command("/usr/bin/caffeinate", "-i", "-w", strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return func() {}
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			cmd.Process.Kill()
			cmd.Wait()
		})
	}
}
