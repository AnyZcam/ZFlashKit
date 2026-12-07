package zfcli

import (
	"strconv"
	"strings"
)

// Some of what ZFlashCore knows comes as text only: rows of a word and
// key=value pairs, as
//
//	HISTORY state=present name="a patch.zplugin" phase=ACTIVE revertable=yes
//
// The readers below take what they know from such rows and leave the rest:
// a key they do not know, or a row they cannot read, is passed over, never
// guessed at.

// Row is a row of device text: its bare words, and its key=value pairs.
type Row struct {
	Words []string
	Pairs map[string]string
}

// Head is the first word of the row, or "".
func (r Row) Head() string {
	if len(r.Words) == 0 {
		return ""
	}
	return r.Words[0]
}

// Rows reads device text into rows, a row per line. A line that starts with
// blanks goes on with the row before it.
func Rows(text string) []Row {
	var rows []Row
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		more := line[0] == ' ' || line[0] == '\t'
		if !more || len(rows) == 0 {
			rows = append(rows, Row{Pairs: map[string]string{}})
		}
		row := &rows[len(rows)-1]
		for _, token := range tokens(line) {
			key, value, pair := strings.Cut(token, "=")
			if !pair || key == "" {
				row.Words = append(row.Words, unquote(token))
				continue
			}
			row.Pairs[key] = unquote(value)
		}
	}
	return rows
}

// tokens splits a line at its blanks, keeping what is between double quotes
// together.
func tokens(line string) []string {
	var out []string
	var b strings.Builder
	quoted, any := false, false
	for _, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
			any = true
			b.WriteRune(r)
		case (r == ' ' || r == '\t') && !quoted:
			if any {
				out = append(out, b.String())
				b.Reset()
				any = false
			}
		default:
			any = true
			b.WriteRune(r)
		}
	}
	if any {
		out = append(out, b.String())
	}
	return out
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// The states of the patch history, as the history command names them.
const (
	HistoryEmpty       = "empty"
	HistoryPresent     = "present"
	HistoryDegraded    = "degraded"
	HistoryLegacy      = "legacy"
	HistoryOrphaned    = "orphaned"
	HistoryUnavailable = "unavailable"
)

// Member is a region an installed patch changed.
type Member struct {
	Region     uint32
	Units      uint32
	Revertable bool
}

// History is what the history command says: the patch the camera has, and
// whether it can take it back.
type History struct {
	// State is one of the History constants.
	State string
	// Name is the card file name of the patch, and Vendor, Model and
	// Firmware what it was made for.
	Name     string
	Vendor   string
	Model    string
	Firmware uint32
	// Phase is where its transaction stands: see the Phase constants.
	Phase string
	// Pending is the unit that was being written, as "region/unit", or ""
	// for none.
	Pending string
	// Revertable is whether this ZFlashCore can restore the firmware from
	// what it kept.
	Revertable bool
	Members    []Member
}

// ParseHistory reads the text of a history result. It reports false when
// the text has no HISTORY row.
func ParseHistory(text string) (History, bool) {
	var h History
	found := false
	for _, row := range Rows(text) {
		switch row.Head() {
		case "HISTORY":
			found = true
			p := row.Pairs
			h.State, h.Name, h.Vendor, h.Model = p["state"], p["name"], p["vendor"], p["model"]
			h.Firmware = hex32(p["firmware"])
			h.Phase = p["phase"]
			if tag := p["pending_tag"]; tag != "none" {
				h.Pending = tag
			}
			h.Revertable = p["revertable"] == "yes"
		case "MEMBER":
			p := row.Pairs
			h.Members = append(h.Members, Member{Region: hex32(p["region"]), Units: hex32(p["units"]), Revertable: p["revertable"] == "yes"})
		}
	}
	return h, found && h.State != ""
}

// Units is how many units the patch changed, over its regions.
func (h History) Units() int {
	n := 0
	for _, m := range h.Members {
		n += int(m.Units)
	}
	return n
}

func hex32(s string) uint32 {
	n, _ := strconv.ParseUint(s, 16, 32)
	return uint32(n)
}

// The kinds of file the list command tells apart.
const (
	KindPatch       = "zplugin"
	KindPatchScript = "spt"
	KindImage       = "image"
	KindData        = "data"
)

// CardFile is a file in the root of the memory card in the camera.
type CardFile struct {
	Name  string
	Bytes int64
	// Kind is one of the Kind constants, or "unknown".
	Kind string
}

// IsPatch reports whether the file is one the camera can install.
func (f CardFile) IsPatch() bool { return f.Kind == KindPatch || f.Kind == KindPatchScript }

// ParseList reads the text of a list result: the files on the card.
func ParseList(text string) []CardFile {
	var files []CardFile
	for _, row := range Rows(text) {
		if row.Head() != "FILE" || row.Pairs["name"] == "" {
			continue
		}
		size, _ := strconv.ParseInt(row.Pairs["bytes"], 10, 64)
		files = append(files, CardFile{Name: row.Pairs["name"], Bytes: size, Kind: row.Pairs["kind"]})
	}
	return files
}

// The policies of a ZFlashCore build on what it writes, as info names them.
const (
	PolicyAll         = "nor+nisi"
	PolicyNOR         = "nor"
	PolicyUnqualified = "unqualified"
)

// Info is what the info command says, of which the app takes the policy on
// writing: the rest comes from the status views.
type Info struct {
	// Mutation is one of the Policy constants, or "" where info does not
	// say.
	Mutation string
}

// ParseInfo reads the text of an info result.
func ParseInfo(text string) Info {
	var info Info
	for _, row := range Rows(text) {
		if v, ok := row.Pairs["mutation"]; ok {
			info.Mutation = v
		}
	}
	return info
}

// FirmwareNumber turns the firmware version as the camera gives it,
// "Ver.01.10.00", into the one a patch names: the major version in the
// upper half and the minor in the lower, 0x0001000a. It reports false for a
// string that is not such a version.
func FirmwareNumber(version string) (uint32, bool) {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(version), "Ver."), ".")
	if len(parts) < 2 {
		return 0, false
	}
	major, err1 := strconv.ParseUint(parts[0], 10, 16)
	minor, err2 := strconv.ParseUint(parts[1], 10, 16)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return uint32(major)<<16 | uint32(minor), true
}

// FirmwareText writes a firmware number as the cameras show it: "1.10".
func FirmwareText(number uint32) string {
	minor := strconv.Itoa(int(number & 0xffff))
	if len(minor) < 2 {
		minor = "0" + minor
	}
	return strconv.Itoa(int(number>>16)) + "." + minor
}
