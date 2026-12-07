package zfcli

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// macOS: a camera's serial port is a device named /dev/cu.usbmodem…, as
// those of other USB serial devices are. ioreg says which USB device each
// belongs to: it prints the registry of USB devices as a property list, in
// which the serial port is a descendant of its device. (-l is what makes it
// print the properties of the descendants, the port's device among them.)

const ioreg = "/usr/sbin/ioreg"

// glance is the serial devices of USB modems, which is where a camera's
// port shows up.
func glance() string {
	paths, _ := filepath.Glob("/dev/cu.usbmodem*")
	return names(paths)
}

func ports(ctx context.Context) ([]Port, error) {
	if glance() == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ioreg, "-a", "-r", "-l", "-c", "IOUSBHostDevice").Output()
	if err != nil {
		return nil, fmt.Errorf("ioreg: %w", err)
	}
	ports, err := portsOfRegistry(out)
	if err != nil {
		return nil, err
	}
	// The registry may still list a device whose node is gone already.
	present := ports[:0]
	for _, p := range ports {
		if _, err := os.Stat(p.Path); err == nil {
			present = append(present, p)
		}
	}
	return present, nil
}

// portsOfRegistry finds the cameras in what ioreg printed.
func portsOfRegistry(plist []byte) ([]Port, error) {
	if len(bytes.TrimSpace(plist)) == 0 {
		return nil, nil // no USB device at all
	}
	root, err := readPlist(plist)
	if err != nil {
		return nil, fmt.Errorf("ioreg: %w", err)
	}
	var ports []Port
	var walk func(node any)
	walk = func(node any) {
		switch n := node.(type) {
		case []any:
			for _, child := range n {
				walk(child)
			}
		case map[string]any:
			if number(n["idVendor"]) == VendorID && number(n["idProduct"]) == ProductID {
				if path := callout(n); path != "" {
					serial, _ := n["USB Serial Number"].(string)
					ports = append(ports, Port{Path: path, Serial: serial})
				}
				return
			}
			walk(n["IORegistryEntryChildren"])
		}
	}
	walk(root)
	return ports, nil
}

// callout returns the device of the serial port below a registry entry:
// the one a program opens to call out, /dev/cu.….
func callout(node map[string]any) string {
	if path, _ := node["IOCalloutDevice"].(string); strings.HasPrefix(path, "/dev/") {
		return path
	}
	children, _ := node["IORegistryEntryChildren"].([]any)
	for _, child := range children {
		if entry, ok := child.(map[string]any); ok {
			if path := callout(entry); path != "" {
				return path
			}
		}
	}
	return ""
}

func number(v any) int64 {
	n, _ := v.(int64)
	return n
}

// readPlist reads an XML property list into maps, slices, strings, int64s,
// float64s and bools.
func readPlist(data []byte) (any, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, errors.New("not a property list")
		}
		if start, ok := tok.(xml.StartElement); ok && start.Name.Local == "plist" {
			break
		}
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, errors.New("an empty property list")
		}
		if start, ok := tok.(xml.StartElement); ok {
			return plistValue(dec, start)
		}
	}
}

func plistValue(dec *xml.Decoder, start xml.StartElement) (any, error) {
	switch start.Name.Local {
	case "dict":
		dict := map[string]any{}
		key := ""
		for {
			tok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "key" {
					if key, err = plistText(dec); err != nil {
						return nil, err
					}
					continue
				}
				v, err := plistValue(dec, t)
				if err != nil {
					return nil, err
				}
				dict[key] = v
			case xml.EndElement:
				return dict, nil
			}
		}
	case "array":
		list := []any{}
		for {
			tok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.StartElement:
				v, err := plistValue(dec, t)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			case xml.EndElement:
				return list, nil
			}
		}
	case "true", "false":
		if err := dec.Skip(); err != nil {
			return nil, err
		}
		return start.Name.Local == "true", nil
	}
	text, err := plistText(dec)
	if err != nil {
		return nil, err
	}
	switch start.Name.Local {
	case "integer":
		n, err := strconv.ParseInt(strings.TrimSpace(text), 0, 64)
		if err != nil {
			// A number beyond an int64, which no key read here holds.
			return int64(0), nil
		}
		return n, nil
	case "real":
		f, _ := strconv.ParseFloat(strings.TrimSpace(text), 64)
		return f, nil
	}
	return text, nil // string, data, date
}

// plistText reads the text of an element up to its end.
func plistText(dec *xml.Decoder) (string, error) {
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				return "", io.ErrUnexpectedEOF
			}
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.StartElement:
			if err := dec.Skip(); err != nil {
				return "", err
			}
		case xml.EndElement:
			return b.String(), nil
		}
	}
}
