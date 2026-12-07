package zfcli

import (
	"context"
	"os"
	"reflect"
	"testing"
)

// The registry of a Mac with a camera behind two hubs and, beside it, a
// serial device that is not a camera: ioreg's own output, cut down to the
// keys that matter.
func TestPortsOfRegistry(t *testing.T) {
	plist, err := os.ReadFile("testdata/ioreg-camera.plist")
	if err != nil {
		t.Fatal(err)
	}
	ports, err := portsOfRegistry(plist)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Port{{Path: "/dev/cu.usbmodem14201"}}; !reflect.DeepEqual(ports, want) {
		t.Errorf("got %+v, want %+v", ports, want)
	}

	if ports, err := portsOfRegistry(nil); err != nil || len(ports) != 0 {
		t.Errorf("no USB device: %+v %v", ports, err)
	}
	if _, err := portsOfRegistry([]byte("ioreg: error")); err == nil {
		t.Error("what is not a property list was read")
	}
}

// TestPortsHere says which cameras this Mac sees, for a look by hand.
func TestPortsHere(t *testing.T) {
	ports, err := Ports(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("cameras connected: %+v", ports)
}
