package zfccam

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"zflashkit/internal/backend"
	"zflashkit/internal/zfcli"
)

// result reads a line of zfc's standard output.
func result(t *testing.T, line string) *zfcli.Result {
	t.Helper()
	var r zfcli.Result
	if err := json.Unmarshal([]byte(line), &r); err != nil {
		t.Fatalf("%v in %s", err, line)
	}
	return &r
}

// TestReadRealCamera reads the answers of a ZR that runs ZFlashCore 0.1.0,
// as zfc printed them.
func TestReadRealCamera(t *testing.T) {
	out, err := os.ReadFile("../../zfcli/testdata/zr-refresh.stdout")
	if err != nil {
		t.Fatal(err)
	}
	run := &zfcli.Run{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		run.Results = append(run.Results, *result(t, line))
	}
	info, problem := read(run)
	if problem != "" {
		t.Fatal(problem)
	}
	want := backend.CameraInfo{
		Model: "M1", Firmware: "1.10",
		Core:      backend.Core{Version: "0.1.0", Date: "2026-12-03", ID: "c78f54cd"},
		CardReady: true, Plugin: backend.Plugin{State: backend.PluginNone},
		Policy: backend.PolicyMain, CanFlash: true,
	}
	if !reflect.DeepEqual(info, want) {
		t.Errorf("got  %+v\nwant %+v", info, want)
	}

	if _, problem := read(&zfcli.Run{}); problem == "" {
		t.Error("a run without answers was read as a camera")
	}
}

func TestPluginOf(t *testing.T) {
	ready := func(archive, phase string) zfcli.Status {
		return zfcli.Status{Activity: "idle", Mount: zfcli.MountReady, Archive: archive, Phase: phase}
	}
	tx := func(done, total uint32, inflight uint32, copies int) zfcli.Transaction {
		return zfcli.Transaction{
			U64:  []uint64{9, 0, 1796234651},
			U32:  []uint32{25, done, total, 0, 0, 0, 1, 11, 1, inflight, 1, 65546, 6, 4},
			U8:   []int{21, 0, 2, 2, 0, 1, copies, 0},
			Name: "p.zplugin",
		}
	}
	history := func(state, phase string, revertable bool) zfcli.History {
		return zfcli.History{State: state, Name: "p.zplugin", Phase: phase, Revertable: revertable, Members: []zfcli.Member{{Region: 1, Units: 33}}}
	}
	cases := []struct {
		name        string
		status      zfcli.Status
		tx          *zfcli.Transaction
		history     *zfcli.History
		want        backend.PluginState
		revertable  bool
		degraded    bool
		done, units int
	}{
		{name: "empty", status: ready("empty", "unobserved"), history: &zfcli.History{State: "empty"}, want: backend.PluginNone},
		{name: "empty, no history", status: ready("empty", "unobserved"), want: backend.PluginNone},
		{name: "applied", status: ready("present", "ACTIVE"), tx: ptr(tx(33, 33, zfcli.Unknown, 2)), history: ptr(history("present", "ACTIVE", true)),
			want: backend.PluginInstalled, revertable: true, done: 33, units: 33},
		{name: "applied, one copy", status: ready("degraded", "ACTIVE"), tx: ptr(tx(33, 33, zfcli.Unknown, 1)), history: ptr(history("degraded", "ACTIVE", true)),
			want: backend.PluginInstalled, revertable: true, degraded: true, done: 33, units: 33},
		{name: "write cut short", status: ready("present", "PREPARED"), tx: ptr(tx(12, 33, 12, 2)), history: ptr(history("present", "PREPARED", true)),
			want: backend.PluginInterrupted, revertable: true, done: 12, units: 33},
		{name: "restore cut short", status: ready("present", "REVERTING"), tx: ptr(tx(20, 33, zfcli.Unknown, 2)), history: ptr(history("present", "REVERTING", true)),
			want: backend.PluginInterrupted, revertable: true, done: 20, units: 33},
		{name: "before the first unit", status: ready("present", "INTENT"), history: ptr(history("present", "INTENT", true)),
			want: backend.PluginInterrupted, revertable: true, units: 33},
		{name: "storage failed", status: zfcli.Status{Activity: "idle", Mount: "FAILED", Archive: "unknown"}, want: backend.PluginUnavailable},
		{name: "orphan", status: ready("orphan", "unobserved"), history: &zfcli.History{State: "orphaned"}, want: backend.PluginUnavailable},
		{name: "legacy", status: ready("legacy", "unobserved"), want: backend.PluginUnavailable},
		{name: "history unavailable", status: ready("unknown", "unobserved"), history: &zfcli.History{State: "unavailable"}, want: backend.PluginUnavailable},
		{name: "not looked at, history empty", status: ready("unknown", "unobserved"), history: &zfcli.History{State: "empty"}, want: backend.PluginNone},
		{name: "not looked at, no history", status: ready("unknown", "unobserved"), want: backend.PluginUnavailable},
	}
	for _, c := range cases {
		var tx zfcli.Transaction
		var h zfcli.History
		if c.tx != nil {
			tx = *c.tx
		}
		if c.history != nil {
			h = *c.history
		}
		got := pluginOf(c.status, tx, c.tx != nil, h, c.history != nil)
		if got.State != c.want || got.Revertable != c.revertable || got.Degraded != c.degraded || got.Done != c.done || got.Units != c.units {
			t.Errorf("%s: got %+v", c.name, got)
		}
		if (got.State == backend.PluginInterrupted || got.State == backend.PluginUnavailable) && got.Detail == "" {
			t.Errorf("%s: no detail for the log", c.name)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestRefusal(t *testing.T) {
	cases := []struct {
		name, line, op string
		class          backend.FailureClass
		reason         backend.Reason
	}{
		{"wrong camera", `{"op":"check","result":"ENGINE_ERROR","code":4,"phase":3,"detail":3,"job":7,"exit":1,"error":"device_error","sent":true,"text":"PLUGIN metadata=fail error=target\r\nERR PLUGIN target\r\n"}`, "check", backend.FailRefused, backend.ReasonTarget},
		{"already applied", `{"op":"check","result":"ENGINE_ERROR","code":4,"phase":3,"detail":6,"job":7,"exit":1,"error":"device_error","sent":true,"text":"ERR PLUGIN record preimage\r\n"}`, "check", backend.FailRefused, backend.ReasonPreimage},
		{"old format", `{"op":"check","result":"ENGINE_ERROR","code":4,"phase":3,"detail":2,"job":7,"exit":1,"error":"device_error","sent":true,"text":"ERR PLUGIN format\r\n"}`, "check", backend.FailRefused, backend.ReasonFormat},
		{"archive occupied", `{"op":"install","result":"ENGINE_ERROR","code":4,"phase":3,"detail":10,"job":7,"exit":1,"error":"device_error","sent":true,"text":"ERR PLUGIN history state\r\n"}`, "install", backend.FailRefused, backend.ReasonOccupied},
		{"nothing to restore", `{"op":"revert","result":"ENGINE_ERROR","code":4,"phase":3,"detail":10,"job":7,"exit":1,"error":"device_error","sent":true,"text":"ERR PLUGIN history state\r\n"}`, "revert", backend.FailRefused, backend.ReasonNothing},
		{"no room", `{"op":"install","result":"ENGINE_ERROR","code":4,"phase":3,"detail":11,"job":7,"exit":1,"error":"device_error","sent":true}`, "install", backend.FailRefused, backend.ReasonSpace},
		{"readback", `{"op":"install","result":"ENGINE_ERROR","code":4,"phase":8,"detail":13,"job":7,"exit":1,"error":"device_error","sent":true,"text":"ERR PLUGIN readback failed_units=00000001\r\n"}`, "install", backend.FailInterrupted, backend.ReasonVerify},
		{"write error", `{"op":"install","result":"ENGINE_ERROR","code":4,"phase":7,"detail":1,"job":7,"exit":1,"error":"device_error","sent":true}`, "install", backend.FailInterrupted, backend.ReasonCardFile},
		{"file missing on card", `{"op":"check","result":"ENGINE_ERROR","code":4,"phase":3,"detail":1,"job":7,"exit":1,"error":"device_error","sent":true,"text":"ERR plugin_file\r\n"}`, "check", backend.FailRefused, backend.ReasonCardFile},
		{"no card", `{"op":"list","result":"UNAVAILABLE","code":9,"phase":0,"detail":0,"job":0,"exit":1,"error":"device_error","sent":true,"text":"ERR card\r\n"}`, "list", backend.FailRefused, backend.ReasonCard},
		{"storage", `{"op":"revert","result":"UNAVAILABLE","code":9,"phase":0,"detail":0,"job":0,"exit":1,"error":"device_error","sent":true}`, "revert", backend.FailRefused, backend.ReasonUnavailable},
		{"camera at work", `{"op":"install","result":"BUSY","code":3,"phase":0,"detail":0,"job":0,"exit":1,"error":"device_error","sent":true}`, "install", backend.FailRefused, backend.ReasonWorking},
		{"not in this build", `{"op":"flash","result":"NOT_SENT","code":null,"exit":1,"error":"not_advertised","sent":false}`, "flash", backend.FailRefused, backend.ReasonUnavailable},
		{"stopped", `{"op":"check","result":"CANCELLED","code":5,"phase":3,"detail":15,"job":43,"exit":130,"error":"interrupted","sent":true,"data":{"cancelled":true}}`, "check", backend.FailStopped, backend.ReasonOther},
		{"upload damaged", `{"op":"check","result":"NOT_SENT","code":null,"exit":1,"error":"staging_failed","sent":false,"staging":{"op":"upload","result":"ENGINE_ERROR","code":4,"phase":9,"detail":5,"job":3,"exit":1,"error":"device_error","sent":true,"text":"ERR upload_integrity\r\n"}}`, "check", backend.FailRefused, backend.ReasonDamaged},
		{"upload without a card", `{"op":"check","result":"NOT_SENT","code":null,"exit":1,"error":"staging_failed","sent":false,"staging":{"op":"upload","result":"UNAVAILABLE","code":9,"phase":0,"detail":0,"job":0,"exit":1,"error":"device_error","sent":true,"text":"ERR card\r\n"}}`, "check", backend.FailRefused, backend.ReasonCard},
		{"upload lost", `{"op":"check","result":"NOT_SENT","code":null,"exit":3,"error":"staging_failed","sent":false,"staging":{"op":"upload","result":"NO_FIN","code":null,"exit":3,"error":"link_lost","sent":true,"in_doubt":true}}`, "check", backend.FailRefused, backend.ReasonLost},
	}
	for _, c := range cases {
		f := refusal(result(t, c.line), c.op)
		if f == nil || f.Class != c.class || f.Reason != c.reason {
			t.Errorf("%s: got %+v, want %s (%s)", c.name, f, c.class, c.reason)
		}
	}
	if f := refusal(result(t, `{"op":"install","result":"OK","code":0,"phase":8,"detail":0,"job":42,"exit":0,"sent":true}`), "install"); f != nil {
		t.Errorf("a command that was done failed: %+v", f)
	}
}

func TestOutcome(t *testing.T) {
	run := func(lines ...string) *zfcli.Run {
		r := &zfcli.Run{Hello: &zfcli.Event{T: "hello"}}
		for _, line := range lines {
			r.Results = append(r.Results, *result(t, line))
		}
		return r
	}
	// No answer to a command that went out: the end is not known.
	f, uncertain, sent := outcome(run(`{"op":"install","result":"NO_FIN","code":null,"job":42,"exit":3,"error":"link_lost","sent":true,"in_doubt":true,"retry_safe":false}`), nil, "install")
	if f == nil || f.Class != backend.FailUnknown || !uncertain || !sent {
		t.Errorf("lost link: %+v uncertain %v sent %v", f, uncertain, sent)
	}
	// zfc ended, by the app or by itself, after it reached the camera.
	f, uncertain, sent = outcome(&zfcli.Run{Hello: &zfcli.Event{T: "hello"}, Killed: true, Exit: -1}, nil, "install")
	if f == nil || !uncertain || !sent {
		t.Errorf("zfc ended: %+v uncertain %v sent %v", f, uncertain, sent)
	}
	// The camera was not there: nothing was sent.
	gone := &zfcli.Run{Exit: 3, Failure: &zfcli.Event{T: "error", Exit: 3, Error: "no_device", Msg: "open: no such file"}}
	f, uncertain, sent = outcome(gone, nil, "install")
	if f == nil || f.Class != backend.FailNotStarted || f.Reason != backend.ReasonNoCamera || uncertain || sent {
		t.Errorf("no camera: %+v uncertain %v sent %v", f, uncertain, sent)
	}
	for token, reason := range map[string]backend.Reason{"busy": backend.ReasonBusy, "no_hello": backend.ReasonSilent, "local_file": backend.ReasonFile} {
		f := unanswered(&zfcli.Run{Exit: 4, Failure: &zfcli.Event{T: "error", Exit: 4, Error: token}}, nil)
		if f == nil || f.Class != backend.FailNotStarted || f.Reason != reason {
			t.Errorf("%s: %+v", token, f)
		}
	}
	if f := unanswered(&zfcli.Run{Exit: 2, Failure: &zfcli.Event{T: "error", Exit: 2, Error: "usage"}}, nil); f == nil || f.Class != backend.FailInternal {
		t.Errorf("usage: %+v", f)
	}
	// The user stopped the job as zfc was starting: nothing was sent.
	if f := unanswered(&zfcli.Run{Exit: 130, Interrupted: true, Failure: &zfcli.Event{T: "error", Exit: 130, Error: "interrupted"}}, nil); f == nil || f.Class != backend.FailStopped {
		t.Errorf("stopped at the start: %+v", f)
	}
	// Done.
	f, uncertain, sent = outcome(run(`{"op":"revert","result":"OK","code":0,"phase":10,"detail":0,"job":44,"exit":0,"sent":true}`), nil, "revert")
	if f != nil || uncertain || !sent {
		t.Errorf("done: %+v uncertain %v sent %v", f, uncertain, sent)
	}
}

func TestTranslate(t *testing.T) {
	u := func(n uint32) *uint32 { return &n }
	j := &job{op: backend.OpInstall}
	announced := uint64(1386957)

	p, ok := j.translate(zfcli.Progress{Op: "check", Src: "host", HostBytes: 700000, Announced: &announced})
	if !ok || p.Stage != backend.StageUpload || !p.Bytes || p.Done != 700000 || p.Total != 1386957 || p.Committed {
		t.Errorf("upload: %+v %v", p, ok)
	}
	p, ok = j.translate(zfcli.Progress{Op: "check", Src: "state", Activity: "plan_check", Done: u(0), Total: u(zfcli.Unknown)})
	if !ok || p.Stage != backend.StageCheck || p.Total != 0 || p.Committed {
		t.Errorf("check: %+v %v", p, ok)
	}
	p, _ = j.translate(zfcli.Progress{Op: "install", Src: "state", Activity: "archive_root_io", Done: u(0), Total: u(33)})
	if p.Stage != backend.StageBackup || !p.Committed {
		t.Errorf("backup: %+v", p)
	}
	p, _ = j.translate(zfcli.Progress{Op: "install", Src: "state", Activity: "target_io", Done: u(12), Total: u(33)})
	if p.Stage != backend.StageWrite || p.Done != 12 || p.Total != 33 || !p.Committed || len(p.Legs) != 0 {
		t.Errorf("write: %+v", p)
	}
	if j.committed != true || j.last.Stage != backend.StageWrite {
		t.Errorf("the job did not keep its state: %+v", j)
	}
	// An install writes everything before it reads back: verify is a stage of its own.
	if p, _ := j.translate(zfcli.Progress{Activity: "verify", Done: u(33), Total: u(33)}); p.Stage != backend.StageVerify {
		t.Errorf("install, verify: %+v", p)
	}
	if _, ok := j.translate(zfcli.Progress{Op: "install", Src: "host", HostBytes: 96}); ok {
		t.Error("a record with zfc's own count alone was told")
	}

	// A restore marks its transaction where a write keeps the original.
	r := &job{op: backend.OpRevert}
	if p, _ := r.translate(zfcli.Progress{Activity: "archive_root_io"}); p.Stage != backend.StageCheck {
		t.Errorf("restore, archive: %+v", p)
	}
	if p, _ := r.translate(zfcli.Progress{Activity: "cleanup"}); p.Stage != backend.StageCleanup {
		t.Errorf("restore, cleanup: %+v", p)
	}

	// A flash reports its two regions, and is the camera's once it writes.
	f := &job{op: backend.OpFlash}
	p, _ = f.translate(zfcli.Progress{Activity: "plan_check"})
	if p.Committed {
		t.Errorf("flash, reading its files: %+v", p)
	}
	// A file flash reads each unit back inside its write loop, so its worker
	// alternates target_io and verify: both belong to the write stage.
	for _, activity := range []string{"target_io", "verify"} {
		p, _ = f.translate(zfcli.Progress{Activity: activity, Done: u(5), Total: u(1208)})
		if p.Stage != backend.StageWrite || p.Done != 5 || p.Total != 1208 || !p.Committed {
			t.Errorf("flash, %s: %+v", activity, p)
		}
	}
	p, _ = f.translate(zfcli.Progress{Activity: "target_io", Done: u(100), Total: u(14041),
		EG: &zfcli.Leg{State: "running", UnitsDone: 90, UnitsTotal: 673}, LI: &zfcli.Leg{State: "done", UnitsDone: 13368, UnitsTotal: 13368}})
	want := []backend.Leg{{Region: backend.RegionMain, Done: 90, Total: 673, Active: true}, {Region: backend.RegionNAND, Done: 13368, Total: 13368}}
	if !p.Committed || !reflect.DeepEqual(p.Legs, want) {
		t.Errorf("flash, writing: %+v", p)
	}
	// It ends by discarding the camera's record of a plugin, which is about
	// the firmware that was there before.
	p, _ = f.translate(zfcli.Progress{Activity: "cleanup", Done: u(0), Total: u(12),
		EG: &zfcli.Leg{State: "done", UnitsDone: 673, UnitsTotal: 673}})
	if p.Stage != backend.StageCleanup || !p.Committed || len(p.Legs) != 0 {
		t.Errorf("flash, discarding the record: %+v", p)
	}
	// An install keeps what it kept: its tidying up is no stage of its own.
	if p, _ := j.translate(zfcli.Progress{Activity: "cleanup"}); p.Stage != backend.StageVerify {
		t.Errorf("install, cleanup: %+v", p)
	}
}

// A flash that failed says whether it may have written; where it does not,
// the activity it failed in tells. The words around the mark are made up
// here: the mark is what is read.
func TestFlashWrote(t *testing.T) {
	line := func(phase int, text string) *zfcli.Result {
		return result(t, `{"op":"flash eg","result":"ENGINE_ERROR","code":4,"phase":`+strconv.Itoa(phase)+`,"detail":1,"exit":1,"sent":true,"text":"`+text+`"}`)
	}
	cases := []struct {
		name string
		r    *zfcli.Result
		want bool
	}{
		{"it says nothing was changed", line(7, `ERR flash input changed_possible=0\r\n`), false},
		{"it says the flash was touched", line(3, `ERR flash unit changed_possible=1\r\n`), true},
		{"it failed while it checked the files", line(3, ""), false},
		{"it failed while it wrote", line(7, ""), true},
		{"it failed while it read back", line(8, ""), true},
		{"it failed while it discarded its record", line(10, ""), true},
	}
	for _, c := range cases {
		if got := flashWrote(c.r); got != c.want {
			t.Errorf("%s: wrote %v, want %v", c.name, got, c.want)
		}
	}
}

// zfc 0.2.0 names the model it found, whichever of its names the camera
// gave: that name is the camera's, and no longer the build's own.
func TestReadModelName(t *testing.T) {
	out, err := os.ReadFile("../../zfcli/testdata/zr-refresh.stdout")
	if err != nil {
		t.Fatal(err)
	}
	run := &zfcli.Run{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		r := result(t, line)
		if r.Op == "hello" {
			var data map[string]any
			if err := json.Unmarshal(r.Data, &data); err != nil {
				t.Fatal(err)
			}
			data["profile"] = map[string]any{"canonical": "ZR", "compat_id": 1, "nor_unit_bytes": 131072}
			r.Data, _ = json.Marshal(data)
		}
		run.Results = append(run.Results, *r)
	}
	info, problem := read(run)
	if problem != "" || info.Model != "ZR" {
		t.Errorf("model %q, problem %q", info.Model, problem)
	}
}

func TestCondense(t *testing.T) {
	var lines []string
	lines = append(lines, `PLUGIN metadata=ok vendor="Nikon" model="ZR" firmware=0001000a members=00000001`)
	for i := 0; i < 33; i++ {
		lines = append(lines, "PLUGIN unit=0x0000000"+string(rune('0'+i%10))+" current_crc32=aa expected_unit_sha256=bb")
	}
	lines = append(lines, "PLUGIN plan=apply")
	for i := 0; i < 2; i++ {
		lines = append(lines, "PLUGIN verify_unit region=00000001 unit=0000000"+string(rune('0'+i))+" status=ok")
	}
	lines = append(lines, "DONE PLUGIN active")
	got := condense(lines)
	want := []string{lines[0], lines[1], "… and 32 more lines like it", "PLUGIN plan=apply", lines[35], lines[36], "DONE PLUGIN active"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestCardName(t *testing.T) {
	for path, want := range map[string]string{
		"/Users/a/zr-fenestra-c110.zplugin": "zr-fenestra-c110.zplugin",
		"/tmp/My Patch v2.SPT":              "My Patch v2.SPT",
	} {
		if got := CardName(path); got != want {
			t.Errorf("CardName(%q) = %q, want %q", path, got, want)
		}
	}
	for _, path := range []string{"/tmp/パッチ.zplugin", "/tmp/a:b.zplugin", "/tmp/" + strings.Repeat("x", 70) + ".zplugin", "/tmp/.hidden.zplugin"} {
		got := CardName(path)
		if !strings.HasPrefix(got, "plugin-") || !strings.HasSuffix(got, ".zplugin") || len(got) != len("plugin-00000000.zplugin") {
			t.Errorf("CardName(%q) = %q", path, got)
		}
		if again := CardName(path); again != got {
			t.Errorf("CardName(%q) is %q, then %q", path, got, again)
		}
	}
}

func TestTranscript(t *testing.T) {
	c := New("zfc", "0.2.0", nil)
	c.trace.add(&zfcli.Run{
		Args: []string{"--tty", "/dev/cu.usbmodem1", "check", "p.zplugin", "--upload", "--in", "/Users/someone/Secret Folder/p.zplugin"},
		Exit: 0, Took: 7 * time.Second,
		Lines: []zfcli.Line{
			{Err: true, At: time.Second, Text: `{"t":"hello","model":"M1"}`},
			{At: 2 * time.Second, Text: `{"op":"status","data":{"firmware":"Ver.01.10.k0","hex":"0001ff","serial":"6001234","card_serial":"ABC","view":2}}`},
		},
	})
	got := c.Transcript()
	for _, secret := range []string{"someone", "Secret Folder", "6001234", "ABC", "0001ff"} {
		if strings.Contains(got, secret) {
			t.Errorf("the transcript tells %q:\n%s", secret, got)
		}
	}
	for _, kept := range []string{"--in p.zplugin", `"serial":"-"`, "Ver.01.10.k0", "exit 0", "err +1.00s"} {
		if !strings.Contains(got, kept) {
			t.Errorf("the transcript lacks %q:\n%s", kept, got)
		}
	}
}

// TestLiveCamera reads the camera that is on this computer's USB, without
// changing anything on it. It runs with ZFLASHKIT_LIVE_CAMERA set to the
// path of zfc.
func TestLiveCamera(t *testing.T) {
	path := os.Getenv("ZFLASHKIT_LIVE_CAMERA")
	if path == "" {
		t.Skip("ZFLASHKIT_LIVE_CAMERA is not set")
	}
	version, verr := zfcli.ReadVersion(context.Background(), path)
	if verr != nil {
		t.Fatal(verr)
	}
	c := New(path, version.Number, nil)
	changes := make(chan backend.CameraInfo, 16)
	c.Subscribe(backend.CameraEvents{
		Changed: func(info backend.CameraInfo) { changes <- info },
		Log:     func(m string) { t.Log("[ZFlashCore]", m) },
		Note:    func(m string, warn bool) { t.Log("[ZFlashKit]", m) },
	})
	start := time.Now()
	c.Enable(true)
	defer c.Enable(false)
	deadline := time.After(20 * time.Second)
	for {
		select {
		case info := <-changes:
			t.Logf("+%.2fs link=%s trouble=%q", time.Since(start).Seconds(), info.Link, info.Trouble)
			if info.Link != backend.LinkConnected {
				continue
			}
			t.Logf("camera: %+v", info)
			files, err := c.Files(context.Background())
			t.Logf("+%.2fs patch files on the card: %+v %v", time.Since(start).Seconds(), files, err)
			if err != nil {
				t.Error(err)
			}
			if err := c.Refresh(context.Background()); err != nil {
				t.Error(err)
			}
			if got := c.Transcript(); !strings.Contains(got, "batch hello") || strings.Contains(got, `"hex"`) {
				t.Errorf("transcript:\n%s", got)
			}
			return
		case <-deadline:
			t.Fatal("no camera answered in 20 s")
		}
	}
}

// realProgress reads the progress records of a job as the app recorded
// them from a ZR, and its result.
func realProgress(t *testing.T, name string) ([]zfcli.Progress, *zfcli.Result) {
	t.Helper()
	data, err := os.ReadFile("../../zfcli/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var progress []zfcli.Progress
	var last *zfcli.Result
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		parts := strings.SplitN(line, " ", 3)
		switch {
		case parts[0] == "out":
			last = result(t, parts[2])
		case strings.Contains(parts[2], `"t":"progress"`):
			var p zfcli.Progress
			if err := json.Unmarshal([]byte(parts[2]), &p); err != nil {
				t.Fatal(err)
			}
			progress = append(progress, p)
		}
	}
	return progress, last
}

// TestRealJobs puts a real install and a real revert, as a ZR reported
// them, into the app's words.
func TestRealJobs(t *testing.T) {
	cases := []struct {
		file   string
		op     backend.Op
		stages []backend.Stage
		// commits is the stage from which the job is the camera's.
		commits backend.Stage
	}{
		{"zr-install.trace", backend.OpInstall, []backend.Stage{backend.StageCheck, backend.StageBackup, backend.StageWrite, backend.StageVerify}, backend.StageBackup},
		// A revert marks its transaction, which is where it commits, in what
		// the page still shows as its first stage.
		{"zr-revert.trace", backend.OpRevert, []backend.Stage{backend.StageCheck, backend.StageWrite, backend.StageVerify}, backend.StageCheck},
	}
	for _, c := range cases {
		records, last := realProgress(t, c.file)
		j := &job{op: c.op}
		var stages []backend.Stage
		committed, written := false, int64(0)
		for _, r := range records {
			p, ok := j.translate(r)
			if !ok {
				t.Errorf("%s: a record of the camera's said nothing: %+v", c.file, r)
				continue
			}
			if len(stages) == 0 || stages[len(stages)-1] != p.Stage {
				stages = append(stages, p.Stage)
			}
			if p.Committed && !committed {
				committed = true
				if p.Stage != c.commits {
					t.Errorf("%s: the job became the camera's in %s, want %s", c.file, p.Stage, c.commits)
				}
			}
			if !p.Committed && committed {
				t.Errorf("%s: the job could be stopped again in %s", c.file, p.Stage)
			}
			if p.Bytes || len(p.Legs) != 0 {
				t.Errorf("%s: %+v", c.file, p)
			}
			if p.Stage == backend.StageWrite {
				if p.Total != 33 || p.Done < written {
					t.Errorf("%s: writing %d of %d after %d", c.file, p.Done, p.Total, written)
				}
				written = p.Done
			}
		}
		if !reflect.DeepEqual(stages, c.stages) {
			t.Errorf("%s: stages %v, want %v", c.file, stages, c.stages)
		}
		if f := refusal(last, string(c.op)); f != nil {
			t.Errorf("%s: a job that was done failed: %+v", c.file, f)
		}
		// What the camera wrote, for the log: a line per unit becomes one
		// line and a count.
		if lines := condense(zfcli.Lines(last.Text)); len(lines) > 12 {
			t.Errorf("%s: %d lines for the log", c.file, len(lines))
		}
	}
}

// TestReadRealCameraInstalled reads the same camera with the plugin
// installed.
func TestReadRealCameraInstalled(t *testing.T) {
	out, err := os.ReadFile("../../zfcli/testdata/zr-refresh-installed.stdout")
	if err != nil {
		t.Fatal(err)
	}
	run := &zfcli.Run{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		run.Results = append(run.Results, *result(t, line))
	}
	info, problem := read(run)
	if problem != "" {
		t.Fatal(problem)
	}
	want := backend.Plugin{State: backend.PluginInstalled, Name: "zr-fenestra-c110.zplugin", Revertable: true, Units: 33, Done: 33}
	if info.Plugin != want || info.Busy != nil || info.Model != "M1" {
		t.Errorf("got %+v, want the plugin %+v", info, want)
	}
}

// TestRealUpload puts a real upload of a plugin file from a Mac to a ZR's
// card, with the camera's check after it in the same run, into the app's
// words.
func TestRealUpload(t *testing.T) {
	data, err := os.ReadFile("../../zfcli/testdata/zr-upload-check.trace")
	if err != nil {
		t.Fatal(err)
	}
	j := &job{op: backend.OpInstall}
	run := &zfcli.Run{}
	sent := int64(-1)
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		parts := strings.SplitN(line, " ", 3)
		switch {
		case parts[0] == "out":
			run.Results = append(run.Results, *result(t, parts[2]))
		case strings.Contains(parts[2], `"t":"progress"`):
			var r zfcli.Progress
			if err := json.Unmarshal([]byte(parts[2]), &r); err != nil {
				t.Fatal(err)
			}
			p, ok := j.translate(r)
			if !ok || p.Stage != backend.StageUpload || !p.Bytes || p.Total != 1386957 || p.Done <= sent || p.Done > p.Total || p.Committed {
				t.Errorf("a record of the upload became %+v %v", p, ok)
			}
			sent = p.Done
		}
	}
	if sent < 1_000_000 {
		t.Errorf("the upload was last told at %d bytes", sent)
	}
	if len(run.Results) != 2 {
		t.Fatalf("%d results, want those of the upload and of the check", len(run.Results))
	}
	// The camera says what the file is called on its card, and that the
	// copy it has checks.
	upload, ok := run.Result("upload").Upload()
	if !ok || upload.Name != "zr-fenestra-c110.zplugin" || len(upload.SHA256) != 64 {
		t.Errorf("upload %+v %v", upload, ok)
	}
	if check := run.Result("check"); !check.OK() || !strings.Contains(check.Text, "DONE PLUGIN CHECK") {
		t.Errorf("check %+v", check)
	}
	if f := refusal(last(run), "check"); f != nil {
		t.Errorf("a run that was done failed: %+v", f)
	}
}
