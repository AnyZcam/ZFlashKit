//go:build !darwin && !windows

package main

// keepAwake keeps the computer from going to sleep on its own until the
// function it returns is called. On this system the app does not ask for
// it.
func keepAwake() (release func()) { return func() {} }
