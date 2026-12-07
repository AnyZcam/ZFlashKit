// Package saplugin reads the header of a plugin file (SAPLUGIN, a .zplugin
// or .spt file): what the plugin is made for, and whether the file is
// whole. The app reads it to tell the user before anything is sent to the
// camera; the camera checks the file itself, and is the one that decides.
//
// The format is docs/SAPLUGIN-SCHEMA.md of the zplugin-examples repository:
// a file is one member (version 6, a 256-byte header) or a bundle of up to
// three (version 7, a 128-byte envelope). Both start with the magic
// "ZPLUGIN\0" and carry the vendor at byte 32 and the model at byte 64. A
// plugin names the camera by its model, as "ZR", "Z8", "Z6III" or "Zf".
package saplugin

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// Magic is how a plugin file starts.
const Magic = "ZPLUGIN\x00"

// The versions of the format the cameras read.
const (
	VersionSingle = 6
	VersionBundle = 7
)

// The sizes of a member's header and of a bundle's envelope.
const (
	headerBytes   = 256
	envelopeBytes = 128
)

// ErrFormat is a file that is not a plugin file ZFlashCore reads: another
// kind of file, a plugin in an older format, or one that is cut short.
var ErrFormat = errors.New("not a plugin file ZFlashCore reads")

// ErrDamaged is a plugin file whose contents are not what its header says
// they are: a file that was damaged on its way to this computer. The header
// that Read returns with it is still what the file says it is for.
var ErrDamaged = errors.New("the plugin file is damaged: its contents do not match its checksum")

// Header is what a plugin file says of itself.
type Header struct {
	// Version is VersionSingle or VersionBundle.
	Version int
	// Vendor and Model name the camera the plugin is for.
	Vendor string
	Model  string
	// Firmware is the firmware version the plugin applies to: the major
	// version in the upper half and the minor in the lower, as 0x0001000a
	// for 1.10.
	Firmware uint32
	// Members is how many regions of the camera the plugin changes.
	Members int
	// Region is the region a single member changes, or zero for a bundle.
	Region uint32
	// Records is how many runs of bytes a single member replaces, or zero
	// for a bundle.
	Records int
}

// Read reads the header of the plugin file at path, and checks the file's
// contents against the checksum in it. A file that fails that check is
// returned with ErrDamaged, and its header.
func Read(path string) (Header, error) {
	f, err := os.Open(path)
	if err != nil {
		return Header{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Header{}, err
	}
	head := make([]byte, headerBytes)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Header{}, err
	}
	h, err := Parse(head[:n], info.Size())
	if err != nil {
		return Header{}, err
	}
	// The header carries the SHA-256 of everything after it, which is
	// what the camera checks first too: a file that fails here would be
	// sent to the camera for nothing.
	from, want := int64(headerBytes), head[224:256]
	if h.Version == VersionBundle {
		from, want = envelopeBytes, head[96:128]
	}
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return Header{}, err
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return Header{}, err
	}
	if !bytes.Equal(sum.Sum(nil), want) {
		return h, ErrDamaged
	}
	return h, nil
}

// Parse reads a header from the first bytes of a plugin file whose size is
// size. It does not look at the rest of the file.
func Parse(head []byte, size int64) (Header, error) {
	if len(head) < 16 || string(head[:8]) != Magic {
		return Header{}, ErrFormat
	}
	le := binary.LittleEndian
	h := Header{Version: int(le.Uint16(head[8:]))}
	headerSize, entrySize, reserved := le.Uint16(head[10:]), le.Uint16(head[12:]), le.Uint16(head[14:])
	switch h.Version {
	case VersionSingle:
		if len(head) < headerBytes || headerSize != headerBytes || entrySize != 32 || reserved != 0 {
			return Header{}, fmt.Errorf("%w: its header is not that of version 6", ErrFormat)
		}
		h.Records, h.Region, h.Firmware = int(le.Uint32(head[16:])), le.Uint32(head[20:]), le.Uint32(head[24:])
		h.Members = 1
		if declared := le.Uint64(head[120:]); declared != uint64(size) {
			return Header{}, fmt.Errorf("%w: it says it has %d bytes and has %d", ErrFormat, declared, size)
		}
		// The table of records follows the header, and what they put in
		// place follows the table: a record has at least a byte of it.
		records, table, data := uint64(h.Records), le.Uint64(head[104:]), le.Uint64(head[112:])
		if le.Uint32(head[28:]) != 0 || table != headerBytes || data != headerBytes+records*32 || data > uint64(size) || records > uint64(size)-data {
			return Header{}, fmt.Errorf("%w: its header is not laid out as that of version 6", ErrFormat)
		}
	case VersionBundle:
		if len(head) < envelopeBytes || headerSize != envelopeBytes || entrySize != 24 || reserved != 0 {
			return Header{}, fmt.Errorf("%w: its envelope is not that of version 7", ErrFormat)
		}
		h.Firmware, h.Members = le.Uint32(head[16:]), int(le.Uint32(head[20:]))
		if h.Members < 1 || h.Members > 3 {
			return Header{}, fmt.Errorf("%w: a bundle of %d members", ErrFormat, h.Members)
		}
		if declared := le.Uint64(head[24:]); declared != uint64(size) {
			return Header{}, fmt.Errorf("%w: it says it has %d bytes and has %d", ErrFormat, declared, size)
		}
	default:
		return Header{}, fmt.Errorf("%w: format version %d", ErrFormat, h.Version)
	}
	var ok1, ok2 bool
	h.Vendor, ok1 = identity(head[32:64])
	h.Model, ok2 = identity(head[64:96])
	if !ok1 || !ok2 {
		return Header{}, fmt.Errorf("%w: it does not name a vendor and a model", ErrFormat)
	}
	return h, nil
}

// identity reads a vendor or a model: printable ASCII without a double
// quote, padded with zeros.
func identity(field []byte) (string, bool) {
	end := len(field)
	for i, c := range field {
		if c == 0 {
			end = i
			break
		}
	}
	if end == 0 || end == len(field) {
		return "", false
	}
	for _, c := range field[:end] {
		if c < 0x20 || c > 0x7e || c == '"' {
			return "", false
		}
	}
	if strings.Trim(string(field[end:]), "\x00") != "" {
		return "", false
	}
	return string(field[:end]), true
}
