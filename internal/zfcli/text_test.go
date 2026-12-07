package zfcli

import (
	"reflect"
	"testing"
)

const sha = "606d6116dc8e1560fb1608743a18840e0f7ab2617d11bcf02af025405aca1542"

func TestParseHistory(t *testing.T) {
	occupied := `HISTORY state=present name="zr fenestra c110.zplugin" vendor="Nikon" model="ZR" firmware=0001000a format=00000006 members=00000001 entry_count=00000021 phase=ACTIVE last_tag=00000001/00000020 pending_tag=none revertable=yes` + "\r\n" +
		`MEMBER index=00000000 region=00000001 units=00000021 stock_sha256=` + sha + ` result_sha256=` + sha + ` revertable=yes` + "\r\n"
	// The same, as the help of zfc lays it out: rows that go on in lines
	// that start with blanks.
	wrapped := `HISTORY state=present name="zr fenestra c110.zplugin" vendor="Nikon" model="ZR"` + "\r\n" +
		`  firmware=0001000a format=00000006 members=00000001 entry_count=00000021` + "\r\n" +
		`  phase=ACTIVE` + "\r\n" +
		`  last_tag=00000001/00000020 pending_tag=none revertable=yes` + "\r\n" +
		`MEMBER index=00000000 region=00000001 units=00000021` + "\r\n" +
		`  stock_sha256=` + sha + ` result_sha256=` + sha + ` revertable=yes` + "\r\n"
	want := History{
		State: HistoryPresent, Name: "zr fenestra c110.zplugin", Vendor: "Nikon", Model: "ZR", Firmware: 0x0001000a,
		Phase: PhaseActive, Revertable: true, Members: []Member{{Region: 1, Units: 33, Revertable: true}},
	}
	for name, text := range map[string]string{"one line": occupied, "wrapped": wrapped} {
		got, ok := ParseHistory(text)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v %v, want %+v", name, got, ok, want)
		}
		if got.Units() != 33 {
			t.Errorf("%s: %d units, want 33", name, got.Units())
		}
	}

	cases := []struct {
		text string
		want History
	}{
		{"HISTORY state=empty entry_count=00000000 last_tag=none pending_tag=none revertable=no\r\n", History{State: HistoryEmpty}},
		{"HISTORY state=legacy history_version=00000003 revertable=no\r\n", History{State: HistoryLegacy}},
		{"HISTORY state=orphaned revertable=no\r\n", History{State: HistoryOrphaned}},
		{"HISTORY state=unavailable revertable=no\r\n", History{State: HistoryUnavailable}},
		{
			`HISTORY state=degraded name="p.zplugin" vendor="Nikon" model="ZR" firmware=0001000a format=00000006 members=00000001 entry_count=00000021 phase=PREPARED last_tag=00000001/0000000b pending_tag=00000001/0000000c revertable=yes` + "\r\n",
			History{State: HistoryDegraded, Name: "p.zplugin", Vendor: "Nikon", Model: "ZR", Firmware: 0x0001000a, Phase: PhasePrepared, Pending: "00000001/0000000c", Revertable: true},
		},
	}
	for _, c := range cases {
		got, ok := ParseHistory(c.text)
		if !ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q:\n got %+v %v\nwant %+v", c.text, got, ok, c.want)
		}
	}

	for _, text := range []string{"", "ERR card\r\n", "DONE LIST\r\n", "HISTORY revertable=no\r\n"} {
		if got, ok := ParseHistory(text); ok {
			t.Errorf("%q read as a history: %+v", text, got)
		}
	}
}

func TestParseList(t *testing.T) {
	text := `FILE name="SAPPLED.BIN" bytes=312320 kind=data` + "\r\n" +
		`FILE name="zr fenestra c110.zplugin" bytes=1386957 kind=zplugin` + "\r\n" +
		`FILE name="old.spt" bytes=2048 kind=spt` + "\r\n" +
		`FILE name="Z_R_0110.bin" bytes=117159984 kind=image` + "\r\n" +
		`FILE name="?" bytes=0 kind=unknown extra=1` + "\r\n" +
		`SOMETHING new=row` + "\r\n" +
		"DONE LIST\r\n"
	want := []CardFile{
		{"SAPPLED.BIN", 312320, KindData},
		{"zr fenestra c110.zplugin", 1386957, KindPatch},
		{"old.spt", 2048, KindPatchScript},
		{"Z_R_0110.bin", 117159984, KindImage},
		{"?", 0, "unknown"},
	}
	got := ParseList(text)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	patches := 0
	for _, f := range got {
		if f.IsPatch() {
			patches++
		}
	}
	if patches != 2 {
		t.Errorf("%d patches, want 2", patches)
	}
	if files := ParseList("DONE LIST\r\n"); len(files) != 0 {
		t.Errorf("an empty card lists %+v", files)
	}
}

func TestParseInfo(t *testing.T) {
	text := "model=ZR fw_stock=Ver.01.10.00 card=mounted nf_state=00000002 plugin_check=1 mutation=nor+nisi\r\n"
	if got := ParseInfo(text).Mutation; got != PolicyAll {
		t.Errorf("mutation %q, want %q", got, PolicyAll)
	}
	if got := ParseInfo("model=ZR\r\n").Mutation; got != "" {
		t.Errorf("mutation %q where info does not say", got)
	}
}

func TestFirmware(t *testing.T) {
	cases := map[string]uint32{"Ver.01.10.00": 0x0001000a, "Ver.02.01.00": 0x00020001, "1.10": 0x0001000a, " Ver.01.00.00 ": 0x00010000}
	for text, want := range cases {
		if got, ok := FirmwareNumber(text); !ok || got != want {
			t.Errorf("FirmwareNumber(%q) = %#x %v, want %#x", text, got, ok, want)
		}
	}
	for _, text := range []string{"", "stale", "unknown", "Ver.x.y", "Ver.01"} {
		if got, ok := FirmwareNumber(text); ok {
			t.Errorf("FirmwareNumber(%q) = %#x, want none", text, got)
		}
	}
	for number, want := range map[uint32]string{0x0001000a: "1.10", 0x00020001: "2.01", 0x00010000: "1.00"} {
		if got := FirmwareText(number); got != want {
			t.Errorf("FirmwareText(%#x) = %q, want %q", number, got, want)
		}
	}
}

func TestRows(t *testing.T) {
	rows := Rows("PLUGIN verify_unit region=00000001 unit=0000000c status=ok\r\n\r\nDONE PLUGIN active\r\n")
	if len(rows) != 2 {
		t.Fatalf("%d rows, want 2", len(rows))
	}
	if rows[0].Head() != "PLUGIN" || rows[0].Words[1] != "verify_unit" || rows[0].Pairs["status"] != "ok" {
		t.Errorf("first row %+v", rows[0])
	}
	if !reflect.DeepEqual(rows[1].Words, []string{"DONE", "PLUGIN", "active"}) {
		t.Errorf("second row %+v", rows[1])
	}
}
