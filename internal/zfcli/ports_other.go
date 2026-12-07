//go:build !darwin && !windows

package zfcli

import (
	"context"
	"os"
)

// Linux names a USB serial port after its device, which is also the port
// zfc takes there when it is given none.
const byID = "/dev/serial/by-id/usb-1209_0001-if00"

func glance() string { return always }

func ports(ctx context.Context) ([]Port, error) {
	if _, err := os.Stat(byID); err != nil {
		return nil, nil
	}
	return []Port{{Path: byID}}, nil
}
