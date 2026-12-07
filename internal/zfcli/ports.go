package zfcli

import (
	"context"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
)

// A camera that runs ZFlashCore is this USB device, whatever its model. Its
// first interface is a serial port, which is all the app uses.
const (
	VendorID  = 0x1209
	ProductID = 0x0001
)

// EnvPort names the environment variable that gives the camera's serial
// port in place of looking for it by its USB identity: a way out for a
// computer on which the search fails. The camera is taken to be connected
// while that port is there.
const EnvPort = "ZFLASHKIT_CAMERA_PORT"

// Port is the serial port of a connected camera that runs ZFlashCore.
type Port struct {
	// Path is what zfc gets as --tty: a device, as /dev/cu.usbmodem1101,
	// or the name of a COM port, as COM7.
	Path string
	// Serial is the USB serial number of the camera, where the system
	// tells it.
	Serial string
}

// Ports returns the serial ports of the cameras connected to this computer
// that run ZFlashCore, in the order of their names. Other serial devices are
// not among them, and must never be handed to zfc: it resets the device at
// the other end of a port as it opens it.
func Ports(ctx context.Context) ([]Port, error) {
	if path := os.Getenv(EnvPort); path != "" {
		if runtime.GOOS != "windows" {
			if _, err := os.Stat(path); err != nil {
				return nil, nil
			}
		}
		return []Port{{Path: path}}, nil
	}
	ports, err := ports(ctx)
	sort.Slice(ports, func(i, j int) bool { return ports[i].Path < ports[j].Path })
	return ports, err
}

// Watch follows the camera's serial port until ctx is done. It calls fn
// with the port when a camera is connected, and with a port without a path
// when it is gone; first with the state of the moment. With several cameras
// connected the first is the one it follows. log, which may be nil, hears of
// a search that fails.
func Watch(ctx context.Context, every time.Duration, fn func(Port), log func(string)) {
	var last Port
	var seen string
	first, failed := true, ""
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		// The search itself asks the system at length: it is run when the
		// serial devices of the computer changed, which is cheap to see.
		if now := glance(); first || now != seen || now == always {
			seen = now
			ports, err := Ports(ctx)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				if log != nil && err.Error() != failed {
					log("looking for the camera failed: " + err.Error())
				}
				failed = err.Error()
			} else {
				failed = ""
				var port Port
				if len(ports) > 0 {
					port = ports[0]
				}
				if first || port != last {
					if len(ports) > 1 && log != nil {
						log("several cameras are connected: using " + port.Path)
					}
					last = port
					fn(port)
				}
				first = false
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// always is what glance returns on a system where looking is cheap enough
// to do each time.
const always = "\x00always"

// names joins device names into what glance returns.
func names(paths []string) string {
	sort.Strings(paths)
	return strings.Join(paths, "\n")
}
