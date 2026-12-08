//go:build e2e

package main

// With the e2e tag, a test runner or an agent can drive the running app
// through the socket MYGO_AUTOMATION names (see MyGo's automation plugin).
// Release builds leave it out.
import (
	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"
)

// A window that is driven is often behind others: its page keeps drawing
// there, so that screenshots show what a user would see.
func init() { pageOptions.BackgroundThrottling = mygo.ThrottlingOff }
