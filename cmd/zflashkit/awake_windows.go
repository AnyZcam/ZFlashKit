package main

import (
	"runtime"
	"sync"

	"golang.org/x/sys/windows"
)

// What a thread can ask of Windows: that the system stays awake, for as
// long as the thread says so.
const (
	esSystemRequired = 0x00000001
	esContinuous     = 0x80000000
)

var setThreadExecutionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")

// keepAwake keeps the computer from going to sleep on its own until the
// function it returns is called: a computer that sleeps suspends USB, and
// the app would lose the camera in the middle of a job. Windows takes the
// request from a thread, and keeps it while that thread lives: a thread of
// its own holds it.
func keepAwake() (release func()) {
	done, held := make(chan struct{}), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		setThreadExecutionState.Call(esContinuous | esSystemRequired)
		close(held)
		<-done
		setThreadExecutionState.Call(esContinuous)
	}()
	<-held
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}
