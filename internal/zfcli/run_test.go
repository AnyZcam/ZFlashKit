package zfcli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The tests run this test program in place of zfc: started with
// ZFCLI_TEST_CHILD set, it prints what that names and ends.
func TestMain(m *testing.M) {
	if script := os.Getenv("ZFCLI_TEST_CHILD"); script != "" {
		os.Exit(child(script))
	}
	os.Exit(m.Run())
}

// The lines below are zfc's own, as its source writes them: a refresh in
// one batch, and an install with its progress.
const (
	helloLine  = `{"t":"hello","generation":7,"version":1,"dev":0,"text":0,"model":"ZR","build":"0.1.0","ms":61}`
	helloOut   = `{"op":"hello","opcode":"0x01","id":0,"result":"OK","code":0,"phase":null,"detail":null,"job":null,"exit":0,"sent":true,"in_doubt":false,"retry_safe":null,"data":{"build":"0.1.0","dev":0,"generation":7,"max_rx":4096,"max_tx":4096,"model":"ZR","mutation_policy":2,"ops":["0x01","0x02","0x03","0x04","0x10","0x11","0x12","0x13","0x14","0x15","0x16","0x17","0x18","0x22","0x23","0x24","0x25","0x26","0x29"],"text":0,"version":1}}`
	verOut     = `{"op":"ver","opcode":"0x02","id":1,"result":"OK","code":0,"phase":0,"detail":0,"job":0,"exit":0,"sent":true,"in_doubt":false,"retry_safe":null,"data":{"build_date":"2026-12-02","build_utc":"2026-12-02T18:04:11Z","build_utc_epoch":1796234651,"dev_extract":false,"dirty":false,"flags":100,"git_hash":"","git_short":"","git_valid":false,"hex":"00","inputs_hash":"","inputs_short":"","inputs_valid":true,"model":"ZR","product":"ZFlashCore","profile":1,"profile_name":"N","release":true,"schema":1,"text_shell":false,"version":"0.1.0","view":4,"wcid":true}}`
	status0Out = `{"op":"status","opcode":"0x02","id":2,"result":"OK","code":0,"phase":0,"detail":0,"job":0,"exit":0,"sent":true,"in_doubt":false,"retry_safe":null,"data":{"activity":0,"activity_name":"idle","archive":2,"archive_name":"present","cancel_requested":false,"detached":false,"done":12,"durable_phase":2,"durable_phase_name":"PREPARED","error":15,"generation":7,"hex":"00","job_generation":6,"job_serial":25,"link":2,"link_name":"bound_control","mount_reason":0,"mount_state":2,"mount_state_name":"READY","operation":"0x15","origin_id":1,"page_errors":0,"progress_unit":3,"progress_unit_name":"transaction_units","result":3,"result_name":"cancelled","rx_leases_held":0,"rx_leases_quarantined":0,"schema":1,"step_done":0,"step_total":4294967295,"total":33,"view":0}}`
	status1Out = `{"op":"status","opcode":"0x02","id":3,"result":"OK","code":0,"phase":0,"detail":0,"job":0,"exit":0,"sent":true,"in_doubt":false,"retry_safe":null,"data":{"forward_sha256":"00","hex":"00","name":"zr-fenestra-c110.zplugin","regions":[[1,33],[0,0],[0,0]],"transaction":"00","u32":[25,12,33,0,0,15,1,11,1,12,1,65546,6,4],"u64":[9,0,1796234651],"u8":[21,0,2,2,3,1,1,0],"view":1}}`
	status2Out = `{"op":"status","opcode":"0x02","id":4,"result":"OK","code":0,"phase":0,"detail":0,"job":0,"exit":0,"sent":true,"in_doubt":false,"retry_safe":null,"data":{"battery_reason":0,"boot_mount_state":2,"boot_mount_state_name":"READY","card_status":4,"card_status_name":"mounted","firmware":"Ver.01.10.00","hex":"00","known_mask":29,"mount_state":2,"mount_state_name":"READY","serial":"0000000","stale_mask":1,"view":2}}`
	historyOut = `{"op":"history","opcode":"0x18","id":5,"result":"OK","code":0,"phase":0,"detail":0,"job":0,"exit":0,"sent":true,"in_doubt":false,"retry_safe":null,"text":"HISTORY state=present name=\"zr-fenestra-c110.zplugin\" vendor=\"Nikon\" model=\"ZR\" firmware=0001000a format=00000006 members=00000001 entry_count=00000021 phase=PREPARED last_tag=00000001/0000000b pending_tag=00000001/0000000c revertable=yes\r\nMEMBER index=00000000 region=00000001 units=00000021 stock_sha256=aa result_sha256=bb revertable=yes\r\n"}`
	listFail   = `{"op":"list","opcode":"0x12","id":6,"result":"UNAVAILABLE","code":9,"phase":0,"detail":0,"job":0,"exit":1,"error":"device_error","sent":true,"in_doubt":false,"retry_safe":null,"text":"ERR card\r\n"}`

	progressA  = `{"t":"progress","id":1,"op":"install","src":"state","host_bytes":96,"activity":"plan_check","unit":"transaction_units","done":0,"total":4294967295,"step_done":0,"step_total":4294967295,"page_errors":0,"ms":1001}`
	progressB  = `{"t":"progress","id":1,"op":"install","src":"state","host_bytes":288,"activity":"target_io","unit":"transaction_units","done":12,"total":33,"step_done":3,"step_total":8,"page_errors":0,"mode":"sequential","li":{"state":"idle","units_done":0,"units_total":0,"unit":0,"phase":"none","step_done":0,"step_total":0,"attempt":0,"failures":0},"eg":{"state":"running","units_done":12,"units_total":33,"unit":12,"phase":"program","step_done":3,"step_total":8,"attempt":1,"failures":0,"touched":true},"ms":14020}`
	installOut = `{"op":"install","opcode":"0x15","id":1,"result":"OK","code":0,"phase":8,"detail":0,"job":42,"exit":0,"sent":true,"in_doubt":false,"retry_safe":null,"text":"PLUGIN metadata=ok vendor=\"Nikon\" model=\"ZR\" firmware=0001000a members=00000001\r\nPLUGIN plan=apply\r\nDONE PLUGIN active\r\n"}`
	lostOut    = `{"op":"install","opcode":"0x15","id":1,"result":"NO_FIN","code":null,"phase":null,"detail":null,"job":42,"exit":3,"error":"link_lost","msg":"read: device not configured","sent":true,"in_doubt":true,"retry_safe":false,"recovered":{"ok":true,"generation":8,"status":{"activity":7,"activity_name":"target_io","archive_name":"present","detached":true,"done":14,"durable_phase_name":"PREPARED","job_serial":42,"mount_state_name":"READY","operation":"0x15","result_name":"unknown_or_running","total":33,"view":0},"matches_request":true,"job_result":"unknown_or_running"}}`
	noDevice   = `{"t":"error","exit":3,"error":"no_device","stage":"connect","sent":false,"retry_safe":true,"msg":"open /dev/cu.usbmodemNOPE: no such file or directory","not_sent":["ver","info","history"]}`
	interruptN = `{"t":"note","msg":"interrupt: cancelling at the next control boundary; interrupt again to abandon","id":1}`
	cancelOut  = `{"op":"install","opcode":"0x15","id":1,"result":"CANCELLED","code":5,"phase":3,"detail":15,"job":43,"exit":130,"error":"interrupted","sent":true,"in_doubt":false,"retry_safe":null,"text":"ERR PLUGIN cancelled\r\n","data":{"cancelled":true}}`
)

// child plays zfc. A script is steps joined by newlines: "out LINE" and
// "err LINE" print, "sleep MS" waits, "exit N" ends, "args" prints the
// arguments as a result's msg, "wait" waits for an interrupt and "hang"
// for ever.
func child(script string) int {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	for _, step := range strings.Split(script, "\n") {
		verb, rest, _ := strings.Cut(step, " ")
		switch verb {
		case "out":
			fmt.Fprintln(os.Stdout, rest)
		case "err":
			fmt.Fprintln(os.Stderr, rest)
		case "sleep":
			var ms int
			fmt.Sscan(rest, &ms)
			time.Sleep(time.Duration(ms) * time.Millisecond)
		case "args":
			line, _ := json.Marshal(map[string]any{"op": "args", "result": "OK", "msg": strings.Join(os.Args[1:], "|")})
			fmt.Fprintln(os.Stdout, string(line))
		case "wait":
			<-signals
		case "hang":
			select {}
		case "exit":
			var code int
			fmt.Sscan(rest, &code)
			return code
		}
	}
	return 0
}

// play runs a script as zfc.
func play(t *testing.T, ctx context.Context, opt Options, command []string, steps ...string) *Run {
	t.Helper()
	client := &Client{Path: os.Args[0], Env: []string{"ZFCLI_TEST_CHILD=" + strings.Join(steps, "\n")}}
	run, err := client.Run(ctx, opt, command)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func TestRunRefresh(t *testing.T) {
	var events []string
	opt := Options{Port: "/dev/cu.usbmodem1", Flags: []string{"--keep-going"}, Event: func(e Event) { events = append(events, e.T) }}
	command := Batch([]string{"hello"}, []string{"ver"}, []string{"status", "0"}, []string{"status", "1"}, []string{"status", "2"}, []string{"history"}, []string{"list"})
	run := play(t, context.Background(), opt, command,
		"err "+helloLine, "out "+helloOut, "out "+verOut, "out "+status0Out, "out "+status1Out, "out "+status2Out,
		"out "+historyOut, "out "+listFail, "args", "exit 1")

	if run.Exit != 1 || run.Killed || len(run.Stray) != 0 {
		t.Fatalf("exit %d, killed %v, stray %q", run.Exit, run.Killed, run.Stray)
	}
	wantArgs := "--tty|/dev/cu.usbmodem1|--keep-going|batch|hello|--next|ver|--next|status|0|--next|status|1|--next|status|2|--next|history|--next|list"
	if got := run.Result("args").Msg; got != wantArgs {
		t.Errorf("arguments\n got %s\nwant %s", got, wantArgs)
	}
	if run.Hello == nil || run.Hello.Model != "ZR" || !reflect.DeepEqual(events, []string{"hello"}) {
		t.Errorf("hello %+v, events %v", run.Hello, events)
	}

	hello, ok := run.Result("hello").Hello()
	if !ok || hello.Model != "ZR" || bool(hello.Dev) || !hello.Has(OpInstall) || !hello.Has(OpPush) || hello.Has(0x30) {
		t.Errorf("hello data %+v %v", hello, ok)
	}
	build, ok := run.Result("ver").Build()
	if !ok || !build.Release || build.Version != "0.1.0" || build.Model != "ZR" || build.BuildDate != "2026-12-02" || build.DevExtract {
		t.Errorf("build %+v %v", build, ok)
	}

	// Three results are named "status": they are told apart by their view.
	var status Status
	var tx Transaction
	var boot Boot
	for i := range run.Results {
		r := &run.Results[i]
		if s, ok := r.Status(); ok {
			status = s
		}
		if x, ok := r.Transaction(); ok {
			tx = x
		}
		if b, ok := r.Boot(); ok {
			boot = b
		}
	}
	if status.Activity != ActivityIdle || status.Busy() || status.Archive != ArchivePresent || status.Phase != PhasePrepared ||
		status.JobSerial != 25 || status.Mount != MountReady || status.Operation != "0x15" || status.Done != 12 || status.Total != 33 ||
		status.StepTotal != Unknown || status.JobResult != "cancelled" {
		t.Errorf("status %+v", status)
	}
	if done, total := tx.Units(); done != 12 || total != 33 || !tx.Torn() || !tx.Degraded() || tx.Name != "zr-fenestra-c110.zplugin" || tx.AppliedUnix() != 1796234651 {
		t.Errorf("transaction %+v: %d of %d, torn %v, degraded %v", tx, done, total, tx.Torn(), tx.Degraded())
	}
	if boot.Card != CardMounted || !boot.FirmwareKnown() || !boot.FirmwareStale() || boot.Firmware != "Ver.01.10.00" {
		t.Errorf("boot %+v", boot)
	}

	history, ok := ParseHistory(run.Result("history").Text)
	if !ok || history.Phase != PhasePrepared || history.Pending != "00000001/0000000c" || !history.Revertable || history.Units() != 33 {
		t.Errorf("history %+v %v", history, ok)
	}
	list := run.Result("list")
	if list.OK() || !list.Answered() || list.Result != FinUnavailable || list.Exit != ExitDevice || !reflect.DeepEqual(list.Lines(), []string{"ERR card"}) {
		t.Errorf("list %+v", list)
	}
}

// TestRealCamera reads what a ZR running ZFlashCore 0.1.0 answered to the
// refresh, as zfc 0.1.0 printed it (its serial number taken out, and its
// card's listing cut short).
func TestRealCamera(t *testing.T) {
	out, err := os.ReadFile("testdata/zr-refresh.stdout")
	if err != nil {
		t.Fatal(err)
	}
	var results []Result
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var r Result
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("%v in %s", err, line)
		}
		results = append(results, r)
	}
	if len(results) != 8 {
		t.Fatalf("%d results, want 8", len(results))
	}
	hello, ok := results[0].Hello()
	if !ok || hello.Model != "M1" || bool(hello.Dev) || !hello.Has(OpFlash) || !hello.Has(OpActivate) {
		t.Errorf("hello %+v %v", hello, ok)
	}
	build, ok := results[1].Build()
	if !ok || build.Model != "M1" || !build.Release || build.Version != "0.1.0" || build.BuildDate != "2026-12-03" || build.InputsShort != "c78f54cd" || build.DevExtract {
		t.Errorf("build %+v %v", build, ok)
	}
	status, ok := results[2].Status()
	if !ok || status.Busy() || status.Archive != ArchiveEmpty || status.Phase != PhaseUnobserved || status.Mount != MountReady || status.JobResult != "success" {
		t.Errorf("status %+v %v", status, ok)
	}
	tx, ok := results[3].Transaction()
	if done, total := tx.Units(); !ok || done != 0 || total != 0 || tx.Torn() || tx.Degraded() || tx.Name != "" {
		t.Errorf("transaction %+v %v", tx, ok)
	}
	boot, ok := results[4].Boot()
	if !ok || boot.Card != CardMounted || boot.Firmware != "Ver.01.10.k0" || !boot.FirmwareKnown() || !boot.FirmwareStale() {
		t.Errorf("boot %+v %v", boot, ok)
	}
	if number, ok := FirmwareNumber(boot.Firmware); !ok || number != 0x0001000a {
		t.Errorf("firmware %q read as %#x %v", boot.Firmware, number, ok)
	}
	// Each view is read by its own reader only.
	if _, ok := results[2].Boot(); ok {
		t.Error("view 0 read as view 2")
	}
	if _, ok := results[4].Status(); ok {
		t.Error("view 2 read as view 0")
	}
	if got := ParseInfo(results[5].Text).Mutation; got != PolicyNOR {
		t.Errorf("mutation %q", got)
	}
	history, ok := ParseHistory(results[6].Text)
	if !ok || history.State != HistoryEmpty || history.Revertable {
		t.Errorf("history %+v %v", history, ok)
	}
	files := ParseList(results[7].Text)
	patches := 0
	for _, f := range files {
		if f.IsPatch() {
			patches++
		}
	}
	if len(files) != 6 || patches != 0 {
		t.Errorf("%d files, %d patches: %+v", len(files), patches, files)
	}
}

func TestRunJob(t *testing.T) {
	var progress []Progress
	opt := Options{Port: "COM7", Progress: func(p Progress) { progress = append(progress, p) }}
	run := play(t, context.Background(), opt, []string{"install", "p.zplugin"},
		"err "+helloLine, "err "+progressA, "err "+progressB, "out "+installOut)

	if run.Exit != 0 || len(run.Results) != 1 {
		t.Fatalf("exit %d, %d results", run.Exit, len(run.Results))
	}
	r := run.Last()
	if !r.OK() || r.PhaseNumber() != PhaseVerify || r.DetailNumber() != DetailOK || r.Job == nil || *r.Job != 42 || len(r.Lines()) != 3 {
		t.Errorf("result %+v", r)
	}
	if len(progress) != 2 {
		t.Fatalf("%d progress records, want 2", len(progress))
	}
	a, b := progress[0], progress[1]
	if a.Activity != ActivityPlanCheck || a.Total == nil || *a.Total != Unknown || a.EG != nil {
		t.Errorf("first progress %+v", a)
	}
	if b.Activity != ActivityTarget || *b.Done != 12 || *b.Total != 33 || b.EG == nil || b.EG.UnitsDone != 12 || b.EG.Phase != "program" || b.LI == nil || b.LI.State != "idle" || b.Mode != "sequential" {
		t.Errorf("second progress %+v", b)
	}
	// The two streams are read side by side: their lines are kept in the
	// order they were read, which is each stream's own order.
	var out, errs int
	for _, line := range run.Lines {
		if line.Err {
			errs++
		} else {
			out++
		}
	}
	if out != 1 || errs != 3 {
		t.Errorf("kept %d lines of standard output and %d of standard error: %+v", out, errs, run.Lines)
	}
}

func TestRunFailures(t *testing.T) {
	// The camera is not there: no result, an error record, the commands
	// that were not run.
	run := play(t, context.Background(), Options{Port: "/dev/cu.usbmodemNOPE"}, []string{"ver"}, "err "+noDevice, "exit 3")
	if run.Exit != ExitTransport || len(run.Results) != 0 || run.Failure == nil || run.Failure.Error != "no_device" ||
		run.Failure.Stage != "connect" || !run.Failure.RetrySafe || !reflect.DeepEqual(run.NotSent, []string{"ver", "info", "history"}) {
		t.Errorf("no device: exit %d, failure %+v, not sent %v", run.Exit, run.Failure, run.NotSent)
	}

	// The link was lost in a job: no answer, and what zfc saw afterwards.
	run = play(t, context.Background(), Options{}, []string{"install", "p.zplugin"}, "err "+helloLine, "out "+lostOut, "exit 3")
	r := run.Last()
	if r == nil || r.Answered() || !r.InDoubt || r.Result != FinNone || r.Recovered == nil || !r.Recovered.OK || !r.Recovered.MatchesRequest {
		t.Fatalf("lost link: %+v", r)
	}
	seen, ok := StatusOf(r.Recovered.Status)
	if !ok || !seen.Busy() || !seen.Detached || seen.Activity != ActivityTarget || seen.JobSerial != 42 || seen.Done != 14 {
		t.Errorf("status after the loss %+v %v", seen, ok)
	}

	// What is not JSON is kept apart, and a program that cannot be started
	// is an error.
	run = play(t, context.Background(), Options{}, []string{"ver"}, "out panic: runtime error", "err goroutine 1 [running]:", "exit 2")
	if run.Exit != ExitUsage || len(run.Stray) != 2 || len(run.Results) != 0 {
		t.Errorf("garbage: exit %d, stray %q", run.Exit, run.Stray)
	}
	if _, err := (&Client{Path: os.Args[0] + ".missing"}).Run(context.Background(), Options{}, []string{"ver"}); err == nil {
		t.Error("a zfc that is not there ran")
	}
	if _, err := (&Client{}).Run(context.Background(), Options{}, []string{"ver"}); err == nil {
		t.Error("a client without a program ran")
	}
}

// A batch tells each of its results as zfc prints it.
func TestRunResults(t *testing.T) {
	upload := `{"op":"upload","opcode":"0x13","id":1,"result":"OK","code":0,"phase":9,"detail":0,"job":7,"exit":0,"sent":true,"in_doubt":false,"retry_safe":null,"data":{"name":"P.ZPLUGIN","sha256":"aa"},"stream":{"dir":"push","format":1,"announced":1386957,"bytes":1386957,"crc32":"0badf00d"}}`
	check, err := os.ReadFile("testdata/zr-check.stdout")
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	opt := Options{Result: func(r Result) { seen = append(seen, r.Op) }}
	run := play(t, context.Background(), opt, Batch([]string{"upload", "p.zplugin", "--in", "/tmp/p.zplugin"}, []string{"check", "p.zplugin"}),
		"err "+helloLine, "out "+upload, "sleep 50", "out "+strings.TrimSpace(string(check)))
	if !reflect.DeepEqual(seen, []string{"upload", "check"}) {
		t.Errorf("results told: %v", seen)
	}
	up, ok := run.Result("upload").Upload()
	if !ok || up.Name != "P.ZPLUGIN" {
		t.Errorf("upload %+v %v", up, ok)
	}
	// The camera's own answer to a check, as a ZR gave it.
	r := run.Result("check")
	if !r.OK() || r.PhaseNumber() != PhasePlanCheck || !strings.Contains(r.Text, "DONE PLUGIN CHECK") {
		t.Errorf("check %+v", r)
	}
	rows := Rows(r.Text)
	if rows[0].Pairs["vendor"] != "Nikon" || rows[0].Pairs["model"] != "ZR" || rows[0].Pairs["firmware"] != "0001000a" {
		t.Errorf("the camera's word on the plugin: %+v", rows[0])
	}
}

func TestRunInterrupt(t *testing.T) {
	if !CanInterrupt {
		t.Skip("no interrupt signal on this system")
	}
	stop := make(chan struct{})
	notes := make(chan string, 4)
	opt := Options{Interrupt: stop, Progress: func(Progress) { close(stop) }, Event: func(e Event) { notes <- e.T }}
	run := play(t, context.Background(), opt, []string{"install", "p.zplugin"},
		"err "+helloLine, "err "+progressA, "wait", "err "+interruptN, "out "+cancelOut, "exit 130")
	if run.Exit != ExitInterrupted || !run.Interrupted || run.Killed {
		t.Fatalf("exit %d, interrupted %v, killed %v", run.Exit, run.Interrupted, run.Killed)
	}
	if r := run.Last(); r == nil || !r.Cancelled() || r.DetailNumber() != DetailCancelled {
		t.Errorf("result %+v", run.Last())
	}
}

func TestRunKilled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	run := play(t, ctx, Options{}, []string{"install", "p.zplugin"}, "err "+helloLine, "hang")
	if !run.Killed || run.Exit != -1 || run.Hello == nil {
		t.Errorf("killed %v, exit %d, hello %v", run.Killed, run.Exit, run.Hello)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("ending a zfc that hangs took %v", took)
	}
}

func TestVersion(t *testing.T) {
	v, err := ParseVersion("ZFlashCli 0.2.0 (SAP1 v1)")
	if err != nil || v.Number != "0.2.0" || v.Build != "" || v.Protocol != 1 || v.Check() != nil {
		t.Errorf("%+v %v %v", v, err, v.Check())
	}
	// A build that is not a release says where it is from.
	v, err = ParseVersion("ZFlashCli 0.2.0-dev+8ba6ae4f-dirty (SAP1 v1)")
	if err != nil || v.Number != "0.2.0" || v.Build != "-dev+8ba6ae4f-dirty" || v.Check() != nil {
		t.Errorf("%+v %v %v", v, err, v.Check())
	}
	for line, ok := range map[string]bool{
		"ZFlashCli 0.2.3 (SAP1 v1)":     true,
		"ZFlashCli 1.0.0-rc1 (SAP1 v1)": true,
		"zfc 0.2.0 (SAP1 v1)":           true,  // the name it had before 0.2.0
		"zfc 0.1.0 (SAP1 v1)":           false, // older than the app needs
		"ZFlashCli 0.2.0 (SAP1 v2)":     false, // another protocol
		"ZFlashCli — SAP1 v1 client":    false,
		"ZFlashCli 0.2.0":               false,
		"":                              false,
	} {
		v, err := ParseVersion(line)
		if got := err == nil && v.Check() == nil; got != ok {
			t.Errorf("%q: usable %v, want %v", line, got, ok)
		}
	}
}

func TestBatch(t *testing.T) {
	if got := Batch([]string{"revert"}); !reflect.DeepEqual(got, []string{"revert"}) {
		t.Errorf("one command: %v", got)
	}
	got := Batch([]string{"status", "0"}, []string{"history"})
	if want := []string{"batch", "status", "0", "--next", "history"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// trace reads a run of zfc as the app recorded it from a real camera: a
// line per line zfc printed, with its stream and when it came.
func trace(t *testing.T, name string) (progress []Progress, result Result) {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		parts := strings.SplitN(line, " ", 3)
		if len(parts) != 3 {
			t.Fatalf("%s: %q", name, line)
		}
		switch {
		case parts[0] == "out":
			if err := json.Unmarshal([]byte(parts[2]), &result); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		case strings.Contains(parts[2], `"t":"progress"`):
			var p Progress
			if err := json.Unmarshal([]byte(parts[2]), &p); err != nil {
				t.Fatalf("%s: %v in %s", name, err, parts[2])
			}
			progress = append(progress, p)
		}
	}
	return progress, result
}

// activities is the activities a job went through, each once.
func activities(progress []Progress) []string {
	var seen []string
	for _, p := range progress {
		if len(seen) == 0 || seen[len(seen)-1] != p.Activity {
			seen = append(seen, p.Activity)
		}
	}
	return seen
}

// TestRealJobs reads an install and a revert of a plugin of 33 units as a
// ZR running ZFlashCore 0.1.0 reported them through zfc 0.1.0.
func TestRealJobs(t *testing.T) {
	progress, result := trace(t, "zr-install.trace")
	if want := []string{ActivityPlanCheck, ActivityArchive, ActivityTarget, ActivityVerify}; !reflect.DeepEqual(activities(progress), want) {
		t.Errorf("install went through %v, want %v", activities(progress), want)
	}
	if !result.OK() || result.Op != "install" || result.PhaseNumber() != PhaseVerify || !strings.HasSuffix(strings.TrimSpace(result.Text), "DONE PLUGIN active") {
		t.Errorf("install ended as %+v", result)
	}
	// The camera counts the units it has written, of a total it knows from
	// the start of the write, and reports the region it works on.
	written := uint32(0)
	for _, p := range progress {
		if p.Src != "state" || p.Done == nil || p.Total == nil || p.EG == nil || p.LI == nil || p.Mode != "sequential" {
			t.Fatalf("progress record %+v", p)
		}
		if p.Activity == ActivityTarget {
			if *p.Total != 33 || *p.Done < written || *p.Done > 33 {
				t.Errorf("writing: %d of %d after %d", *p.Done, *p.Total, written)
			}
			written = *p.Done
		}
		if p.Activity == ActivityArchive && (p.StepTotal == nil || *p.StepTotal != Unknown) {
			t.Errorf("keeping the original: a step total of %v", p.StepTotal)
		}
	}
	if written < 30 {
		t.Errorf("the last count of the write was %d", written)
	}

	progress, result = trace(t, "zr-revert.trace")
	if want := []string{ActivityPlanCheck, ActivityArchive, ActivityTarget, ActivityVerify}; !reflect.DeepEqual(activities(progress), want) {
		t.Errorf("revert went through %v, want %v", activities(progress), want)
	}
	if !result.OK() || result.Op != "revert" || result.PhaseNumber() != PhaseCleanup || !strings.HasSuffix(strings.TrimSpace(result.Text), "DONE PLUGIN REVERT stock") {
		t.Errorf("revert ended as %+v", result)
	}
}

// TestRealCameraInstalled reads what the same camera answered to the
// refresh while the plugin was installed.
func TestRealCameraInstalled(t *testing.T) {
	out, err := os.ReadFile("testdata/zr-refresh-installed.stdout")
	if err != nil {
		t.Fatal(err)
	}
	var status Status
	var tx Transaction
	var history History
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var r Result
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		if s, ok := r.Status(); ok {
			status = s
		}
		if x, ok := r.Transaction(); ok {
			tx = x
		}
		if r.Op == "history" {
			history, _ = ParseHistory(r.Text)
		}
	}
	if status.Archive != ArchivePresent || status.Phase != PhaseActive || status.Busy() || status.Operation != "0x15" || status.JobResult != "success" {
		t.Errorf("status %+v", status)
	}
	if done, total := tx.Units(); done != 33 || total != 33 || tx.Torn() || tx.Degraded() || tx.Name != "zr-fenestra-c110.zplugin" || tx.AppliedUnix() != 0 {
		t.Errorf("transaction %+v", tx)
	}
	want := History{State: HistoryPresent, Name: "zr-fenestra-c110.zplugin", Vendor: "Nikon", Model: "ZR", Firmware: 0x0001000a,
		Phase: PhaseActive, Revertable: true, Members: []Member{{Region: 1, Units: 33, Revertable: true}}}
	if !reflect.DeepEqual(history, want) {
		t.Errorf("history %+v", history)
	}
}
