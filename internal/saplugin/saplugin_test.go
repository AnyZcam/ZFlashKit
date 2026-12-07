package saplugin

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// single builds the header of a one-member plugin file of size bytes.
func single(vendor, model string, firmware uint32, records int, size uint64) []byte {
	b := make([]byte, headerBytes)
	copy(b, Magic)
	le := binary.LittleEndian
	le.PutUint16(b[8:], VersionSingle)
	le.PutUint16(b[10:], headerBytes)
	le.PutUint16(b[12:], 32)
	le.PutUint32(b[16:], uint32(records))
	le.PutUint32(b[20:], 1)
	le.PutUint32(b[24:], firmware)
	copy(b[32:], vendor)
	copy(b[64:], model)
	le.PutUint64(b[104:], headerBytes)
	le.PutUint64(b[112:], headerBytes+uint64(records)*32)
	le.PutUint64(b[120:], size)
	return b
}

func TestParseSingle(t *testing.T) {
	h, err := Parse(single("Nikon", "ZR", 0x0001000a, 33499, 1386957), 1386957)
	if err != nil {
		t.Fatal(err)
	}
	want := Header{Version: 6, Vendor: "Nikon", Model: "ZR", Firmware: 0x0001000a, Members: 1, Region: 1, Records: 33499}
	if h != want {
		t.Errorf("got %+v, want %+v", h, want)
	}
}

func TestParseBundle(t *testing.T) {
	b := make([]byte, envelopeBytes)
	copy(b, Magic)
	le := binary.LittleEndian
	le.PutUint16(b[8:], VersionBundle)
	le.PutUint16(b[10:], envelopeBytes)
	le.PutUint16(b[12:], 24)
	le.PutUint32(b[16:], 0x00020005)
	le.PutUint32(b[20:], 2)
	le.PutUint64(b[24:], 4096)
	copy(b[32:], "Nikon")
	copy(b[64:], "Z6III")
	h, err := Parse(b, 4096)
	if err != nil {
		t.Fatal(err)
	}
	want := Header{Version: 7, Vendor: "Nikon", Model: "Z6III", Firmware: 0x00020005, Members: 2}
	if h != want {
		t.Errorf("got %+v, want %+v", h, want)
	}
}

func TestParseRefuses(t *testing.T) {
	good := single("Nikon", "ZR", 0x0001000a, 1, 1000)
	change := func(fn func(b []byte)) []byte {
		b := append([]byte{}, good...)
		fn(b)
		return b
	}
	cases := map[string]struct {
		head []byte
		size int64
	}{
		"empty":                           {nil, 0},
		"another file":                    {[]byte("\x89PNG\r\n\x1a\n0000000000000000"), 24},
		"old version":                     {change(func(b []byte) { b[8] = 5 }), 1000},
		"cut short":                       {good[:100], 1000},
		"wrong size":                      {good, 999},
		"no vendor":                       {change(func(b []byte) { clear(b[32:64]) }), 1000},
		"vendor not text":                 {change(func(b []byte) { b[33] = 0xff }), 1000},
		"text after zero":                 {change(func(b []byte) { b[70] = 'x' }), 1000},
		"reserved set":                    {change(func(b []byte) { b[14] = 1 }), 1000},
		"flags set":                       {change(func(b []byte) { b[28] = 1 }), 1000},
		"table elsewhere":                 {change(func(b []byte) { b[104] = 8 }), 1000},
		"data elsewhere":                  {change(func(b []byte) { b[112]++ }), 1000},
		"records without anything to put": {single("Nikon", "ZR", 0x0001000a, 23, 1000), 1000},
		"quote in the model":              {change(func(b []byte) { copy(b[64:], `Z"R`) }), 1000},
	}
	for name, c := range cases {
		if _, err := Parse(c.head, c.size); !errors.Is(err, ErrFormat) {
			t.Errorf("%s: got %v, want ErrFormat", name, err)
		}
	}
}

// TestRead reads whole files: one whose contents are what its header says,
// and the same with its last bytes zeroed, as a copy that was cut short
// leaves it.
func TestRead(t *testing.T) {
	body := bytes.Repeat([]byte("records and literals "), 400)
	head := single("Nikon", "ZR", 0x0001000a, 3, uint64(headerBytes+len(body)))
	sum := sha256.Sum256(body)
	copy(head[224:], sum[:])
	whole := append(append([]byte{}, head...), body...)

	path := filepath.Join(t.TempDir(), "p.zplugin")
	if err := os.WriteFile(path, whole, 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := Read(path)
	if err != nil || h.Model != "ZR" || h.Records != 3 {
		t.Errorf("a whole file: %+v %v", h, err)
	}

	cut := append([]byte{}, whole...)
	clear(cut[len(cut)-512:])
	if err := os.WriteFile(path, cut, 0o644); err != nil {
		t.Fatal(err)
	}
	h, err = Read(path)
	if !errors.Is(err, ErrDamaged) || h.Model != "ZR" {
		t.Errorf("a file with its end zeroed: %+v %v", h, err)
	}

	if _, err := Read(filepath.Join(t.TempDir(), "missing.zplugin")); err == nil || errors.Is(err, ErrFormat) || errors.Is(err, ErrDamaged) {
		t.Errorf("a file that is not there: %v", err)
	}
}

// TestReadFile reads the plugin file ZFLASHKIT_TEST_PLUGIN names, where a
// real one is at hand, and says what it found.
func TestReadFile(t *testing.T) {
	path := os.Getenv("ZFLASHKIT_TEST_PLUGIN")
	if path == "" {
		t.Skip("ZFLASHKIT_TEST_PLUGIN is not set")
	}
	h, err := Read(path)
	t.Logf("%+v %v", h, err)
	if err != nil && !errors.Is(err, ErrDamaged) {
		t.Fatal(err)
	}
	if h.Vendor == "" || h.Model == "" || h.Firmware == 0 {
		t.Errorf("header without an identity: %+v", h)
	}
}

// The plugin files of the zplugin-examples repository are named after what
// they are for: the model, the plugin, "c" and the firmware version, as
// zr-fenestra-c110.zplugin and zf-fenestra-c301-slot2.zplugin.
var exampleName = regexp.MustCompile(`^([a-z0-9]+)-.+-c(\d)(\d\d)(?:-[a-z0-9]+)*\.zplugin$`)

// TestExamples reads every plugin file of the folder ZFLASHKIT_TEST_PLUGINS
// names, as the plugins folder of zplugin-examples: each is whole, and is
// for the model and the firmware its name says.
func TestExamples(t *testing.T) {
	dir := os.Getenv("ZFLASHKIT_TEST_PLUGINS")
	if dir == "" {
		t.Skip("ZFLASHKIT_TEST_PLUGINS is not set")
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.zplugin"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no plugin files in %s: %v", dir, err)
	}
	for _, path := range paths {
		name := filepath.Base(path)
		h, err := Read(path)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		t.Logf("%s: %s %s, firmware %d.%02d, version %d, %d records", name, h.Vendor, h.Model, h.Firmware>>16, h.Firmware&0xffff, h.Version, h.Records)
		m := exampleName.FindStringSubmatch(name)
		if m == nil {
			t.Errorf("%s: not named as model-plugin-cNNN.zplugin", name)
			continue
		}
		major, minor := uint32(m[2][0]-'0'), uint32(m[3][0]-'0')*10+uint32(m[3][1]-'0')
		if !strings.EqualFold(m[1], h.Model) || h.Firmware != major<<16|minor {
			t.Errorf("%s: is for %s, firmware %#08x", name, h.Model, h.Firmware)
		}
		if h.Vendor != "Nikon" {
			t.Errorf("%s: vendor %q", name, h.Vendor)
		}
	}
}
