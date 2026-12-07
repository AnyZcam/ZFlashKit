package zfcli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Windows: a camera's serial port is a COM port, as those of other serial
// devices are. Windows keeps, for each device that is present, its hardware
// identifiers and, for a serial port, the name of its COM port: the ports
// whose device is the first interface of the camera are the camera's. This
// is how zfc itself finds the COM port of the camera it reads the status of.

// comPortClass is the class of the devices that are COM ports.
var comPortClass = windows.GUID{Data1: 0x86e0d1e0, Data2: 0x8089, Data3: 0x11d0, Data4: [8]byte{0x9c, 0xe4, 0x08, 0x00, 0x3e, 0x30, 0x1f, 0x73}}

// The hardware identifier of the camera's serial interface, and that of a
// camera whose serial port is its only interface.
var portHardwareIDs = []string{
	fmt.Sprintf(`USB\VID_%04X&PID_%04X&MI_00`, VendorID, ProductID),
	fmt.Sprintf(`USB\VID_%04X&PID_%04X`, VendorID, ProductID),
}

// glance: asking Windows for its COM ports is quick, and done each time.
func glance() string { return always }

func ports(ctx context.Context) ([]Port, error) {
	set, err := windows.SetupDiGetClassDevsEx(&comPortClass, "", 0, windows.DIGCF_PRESENT|windows.DIGCF_DEVICEINTERFACE, 0, "")
	if err != nil {
		return nil, fmt.Errorf("list the COM ports: %w", err)
	}
	defer set.Close()
	var ports []Port
	for i := 0; ; i++ {
		dev, err := set.EnumDeviceInfo(i)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			return ports, nil
		}
		if err != nil {
			return ports, fmt.Errorf("list the COM ports: %w", err)
		}
		value, err := set.DeviceRegistryProperty(dev, windows.SPDRP_HARDWAREID)
		if err != nil {
			continue // a port without hardware identifiers is not a USB one
		}
		ids, _ := value.([]string)
		if !isCamera(ids) {
			continue
		}
		key, err := set.OpenDevRegKey(dev, windows.DICS_FLAG_GLOBAL, 0, windows.DIREG_DEV, windows.KEY_QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, err := registry.Key(key).GetStringValue("PortName")
		registry.Key(key).Close()
		if err != nil || name == "" {
			continue
		}
		ports = append(ports, Port{Path: name})
	}
}

// isCamera reports whether hardware identifiers are those of a camera's
// serial port.
func isCamera(ids []string) bool {
	for _, id := range ids {
		for _, want := range portHardwareIDs {
			if strings.EqualFold(id, want) {
				return true
			}
		}
	}
	return false
}
