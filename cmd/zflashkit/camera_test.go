package main

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"zflashkit/internal/backend"
	"zflashkit/internal/backend/sim"
)

// A job's percentage goes from the share of the stages behind it and how
// far the stage it is in is.
func TestPercent(t *testing.T) {
	install, revert, flash := backend.Stages(backend.OpInstall), backend.Stages(backend.OpRevert), backend.Stages(backend.OpFlash)
	// An install of a file that is on the card already has no upload.
	fromCard := install[1:]
	cases := []struct {
		op     backend.Op
		stages []backend.Stage
		p      backend.Progress
		want   int
	}{
		{backend.OpInstall, install, backend.Progress{Stage: backend.StageUpload}, 0},
		{backend.OpInstall, install, backend.Progress{Stage: backend.StageUpload, Done: 50, Total: 100, Bytes: true}, 9},
		{backend.OpInstall, install, backend.Progress{Stage: backend.StageCheck}, 19},
		{backend.OpInstall, install, backend.Progress{Stage: backend.StageBackup}, 39},
		{backend.OpInstall, install, backend.Progress{Stage: backend.StageWrite, Done: 0, Total: 33}, 55},
		{backend.OpInstall, install, backend.Progress{Stage: backend.StageWrite, Done: 33, Total: 33}, 96},
		{backend.OpInstall, install, backend.Progress{Stage: backend.StageVerify, Done: 33, Total: 33}, 99}, // 100 is said when the job has ended
		{backend.OpInstall, fromCard, backend.Progress{Stage: backend.StageCheck}, 0},
		{backend.OpInstall, fromCard, backend.Progress{Stage: backend.StageBackup}, 24},
		{backend.OpInstall, fromCard, backend.Progress{Stage: backend.StageWrite, Done: 33, Total: 33}, 95},
		{backend.OpInstall, fromCard, backend.Progress{Stage: backend.StageUpload}, 0}, // not a stage of this job
		{backend.OpRevert, revert, backend.Progress{Stage: backend.StageCheck}, 0},
		{backend.OpRevert, revert, backend.Progress{Stage: backend.StageCleanup}, 96},
		{backend.OpFlash, flash, backend.Progress{Stage: backend.StageWrite, Legs: []backend.Leg{{Region: backend.RegionMain, Done: 1, Total: 2}, {Region: backend.RegionNAND, Done: 10, Total: 10}}}, 78},
		{backend.OpFlash, flash, backend.Progress{Stage: backend.StageCleanup}, 98},
		{backend.OpFlash, flash, backend.Progress{Stage: backend.StageWrite, Legs: []backend.Leg{{Region: backend.RegionMain, Total: 0}, {Region: backend.RegionNAND, Total: 0}}}, 20},
	}
	for _, c := range cases {
		if got := percent(c.op, c.stages, c.p); got != c.want {
			t.Errorf("%s at %s (%d of %d): %d%%, want %d%%", c.op, c.p.Stage, c.p.Done, c.p.Total, got, c.want)
		}
	}
	// The shares of an operation's stages are the whole of it.
	for op, shares := range stageShares {
		sum := 0
		for _, stage := range backend.Stages(op) {
			if shares[stage] == 0 {
				t.Errorf("%s: no share for %s", op, stage)
			}
			sum += shares[stage]
		}
		if sum != 100 || len(shares) != len(backend.Stages(op)) {
			t.Errorf("%s: its stages make %d%%", op, sum)
		}
	}
}

// A file flash writes and verifies each unit in turn. A verify sample must
// not hide the write progress that follows it.
func TestFlashProgressDoesNotStickOnVerify(t *testing.T) {
	cam := newCamera(&Log{}, func() string { return "ZR" })
	stages := backend.Stages(backend.OpFlash)
	cam.job = JobState{Op: backend.OpFlash, Phase: JobRun, Stages: stages, Stage: stages[0], CanStop: true, StartedAt: time.Now().UnixMilli()}
	for unit := int64(1); unit <= 10; unit++ {
		cam.progress("flash", backend.Progress{Stage: backend.StageWrite, Done: unit, Total: 10})
		cam.progress("flash", backend.Progress{Stage: backend.StageVerify, Done: unit, Total: 10})
		if job := cam.Job(); job.Stage != backend.StageWrite || job.Done != unit || job.Total != 10 {
			t.Fatalf("after unit %d: stage %s, %d of %d", unit, job.Stage, job.Done, job.Total)
		}
	}
}

// service returns the camera service on the simulated camera, plugged in.
func service(t *testing.T) (*Camera, *sim.World) {
	t.Helper()
	world := sim.New("0.2.0")
	cam := newCamera(&Log{}, func() string { return "ZR" })
	cam.listen(world.Camera())
	cam.use(world.Camera())
	world.SetModel("ZR")
	world.SetPlugged(true)
	if state := cam.State(); state.Link != backend.LinkConnected || state.Camera != "ZR" {
		t.Fatalf("the simulated camera did not connect: %+v", state)
	}
	return cam, world
}

// run starts an operation and follows the job to its end: it returns the
// states the job went through.
func run(t *testing.T, cam *Camera, op backend.Op, request StartRequest) []JobState {
	t.Helper()
	if err := cam.Start(op, request); err != nil {
		t.Fatalf("start %s: %v", op, err)
	}
	var seen []JobState
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		job := cam.Job()
		if len(seen) == 0 || !reflect.DeepEqual(seen[len(seen)-1], job) {
			seen = append(seen, job)
		}
		if job.Phase != JobRun {
			return seen
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s did not end", op)
	return nil
}

// forward checks that a job only went forward: through its stages in their
// order, with a percentage that never fell.
func forward(t *testing.T, seen []JobState) {
	t.Helper()
	at, percent := 0, 0
	for _, job := range seen {
		now := slices.Index(job.Stages, job.Stage)
		if now < at || job.Percent < percent {
			t.Errorf("the job went back: stage %s (%d%%) after stage %d (%d%%)", job.Stage, job.Percent, at, percent)
		}
		at, percent = max(at, now), job.Percent
	}
}

func TestInstallAndRevert(t *testing.T) {
	cam, _ := service(t)

	// What cannot be started says why.
	if err := cam.Start(backend.OpRevert, StartRequest{}); err == nil {
		t.Error("a revert started on a camera without a plugin")
	}
	if err := cam.Start(backend.OpInstall, StartRequest{}); err == nil {
		t.Error("an install started without a file")
	}

	seen := run(t, cam, backend.OpInstall, StartRequest{CardFile: "simulated.zplugin"})
	last := seen[len(seen)-1]
	if last.Phase != JobDone || last.Percent != 100 || last.File != "simulated.zplugin" || last.CanStop || last.Took <= 0 {
		t.Errorf("install ended as %+v", last)
	}
	// A file that is on the card already is not sent again.
	if want := []backend.Stage{backend.StageCheck, backend.StageBackup, backend.StageWrite, backend.StageVerify}; !reflect.DeepEqual(last.Stages, want) {
		t.Errorf("stages %v, want %v", last.Stages, want)
	}
	forward(t, seen)
	// It could be stopped until the camera began to keep the original.
	stoppable := map[backend.Stage]bool{}
	for _, job := range seen {
		if job.Phase == JobRun {
			stoppable[job.Stage] = stoppable[job.Stage] || job.CanStop
		}
	}
	if !stoppable[backend.StageCheck] || stoppable[backend.StageWrite] || stoppable[backend.StageVerify] {
		t.Errorf("the job could be stopped in: %v", stoppable)
	}
	if state := cam.State(); state.Plugin.State != backend.PluginInstalled || !state.Plugin.Revertable {
		t.Errorf("after the install the camera has %+v", state.Plugin)
	}

	// With a plugin installed, another install and a flash are refused.
	if err := cam.Start(backend.OpInstall, StartRequest{CardFile: "simulated.zplugin"}); err == nil {
		t.Error("a second install started")
	}
	if err := cam.Start(backend.OpFlash, StartRequest{Main: "/tmp/eg.bin"}); err == nil {
		t.Error("a flash started over an installed plugin")
	}

	cam.Dismiss()
	seen = run(t, cam, backend.OpRevert, StartRequest{})
	last = seen[len(seen)-1]
	if last.Phase != JobDone || last.Percent != 100 {
		t.Errorf("revert ended as %+v", last)
	}
	forward(t, seen)
	if state := cam.State(); state.Plugin.State != backend.PluginNone {
		t.Errorf("after the revert the camera has %+v", state.Plugin)
	}
}

func TestJobsThatFail(t *testing.T) {
	cam, world := service(t)

	// The camera turns the file down: nothing was changed.
	world.SetFault("refused")
	seen := run(t, cam, backend.OpInstall, StartRequest{CardFile: "simulated.zplugin"})
	last := seen[len(seen)-1]
	if last.Phase != JobFailed || last.Class != backend.FailRefused || last.Reason != backend.ReasonTarget || last.Detail == "" {
		t.Errorf("a refused install ended as %+v", last)
	}
	if state := cam.State(); state.Plugin.State != backend.PluginNone {
		t.Errorf("after a refusal the camera has %+v", state.Plugin)
	}
	cam.Dismiss()

	// The write fails halfway: the camera has to be recovered, and that is
	// the one thing it lets be started.
	world.SetFault("interrupted")
	seen = run(t, cam, backend.OpInstall, StartRequest{CardFile: "simulated.zplugin"})
	last = seen[len(seen)-1]
	if last.Phase != JobFailed || last.Class != backend.FailInterrupted {
		t.Errorf("an install that failed while writing ended as %+v", last)
	}
	if state := cam.State(); state.Plugin.State != backend.PluginInterrupted {
		t.Errorf("after it the camera has %+v", state.Plugin)
	}
	cam.Dismiss()
	if err := cam.Start(backend.OpInstall, StartRequest{CardFile: "simulated.zplugin"}); err == nil {
		t.Error("an install started on a camera to recover")
	}
	seen = run(t, cam, backend.OpRevert, StartRequest{})
	if last = seen[len(seen)-1]; last.Phase != JobDone {
		t.Errorf("the recovery ended as %+v", last)
	}
	if state := cam.State(); state.Plugin.State != backend.PluginNone {
		t.Errorf("after the recovery the camera has %+v", state.Plugin)
	}
	cam.Dismiss()

	// The cable drops out while the camera writes: the job is followed, and
	// ends as the camera ended it.
	world.SetFault("lost")
	seen = run(t, cam, backend.OpInstall, StartRequest{CardFile: "simulated.zplugin"})
	lost := false
	for _, job := range seen {
		lost = lost || job.Lost
	}
	if last = seen[len(seen)-1]; !lost || last.Phase != JobDone || last.Lost {
		t.Errorf("an install that lost its cable: lost %v, ended as %+v", lost, last)
	}
	forward(t, seen)
}

func TestStop(t *testing.T) {
	cam, _ := service(t)
	if err := cam.Stop(); err == nil {
		t.Error("stopped without a job")
	}
	if err := cam.Start(backend.OpInstall, StartRequest{CardFile: "simulated.zplugin"}); err != nil {
		t.Fatal(err)
	}
	if err := cam.Stop(); err != nil {
		t.Fatalf("stop while the camera checks: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for cam.Job().Phase == JobRun && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if job := cam.Job(); job.Phase != JobFailed || job.Class != backend.FailStopped {
		t.Errorf("a stopped install ended as %+v", job)
	}
	if state := cam.State(); state.Plugin.State != backend.PluginNone {
		t.Errorf("after a stop the camera has %+v", state.Plugin)
	}
	cam.Dismiss()

	// Once the camera writes, it is too late.
	if err := cam.Start(backend.OpInstall, StartRequest{CardFile: "simulated.zplugin"}); err != nil {
		t.Fatal(err)
	}
	for cam.Job().Phase == JobRun && cam.Job().CanStop && time.Now().Before(deadline.Add(10*time.Second)) {
		time.Sleep(20 * time.Millisecond)
	}
	if err := cam.Stop(); !errors.Is(err, backend.ErrTooLate) {
		t.Errorf("stop while the camera writes: %v", err)
	}
	for cam.Job().Phase == JobRun {
		time.Sleep(20 * time.Millisecond)
	}
	if job := cam.Job(); job.Phase != JobDone {
		t.Errorf("the install ended as %+v", job)
	}
}

// A flash ends by discarding the camera's record of a plugin, and no job is
// started on a camera whose ZFlashCore is not of the app's own versions.
func TestFlashAndFit(t *testing.T) {
	cam, world := service(t)
	if state := cam.State(); state.Core.Fit != backend.FitOK || state.Core.Version != "0.2.0" || state.Core.Wants != "0.2" {
		t.Fatalf("the simulated camera's ZFlashCore: %+v", state.Core)
	}
	seen := run(t, cam, backend.OpFlash, StartRequest{Main: "/tmp/eg.bin"})
	if last := seen[len(seen)-1]; last.Phase != JobDone || last.Percent != 100 {
		t.Errorf("the flash ended as %+v", last)
	}
	went := map[backend.Stage]bool{}
	for _, job := range seen {
		went[job.Stage] = true
	}
	for _, stage := range backend.Stages(backend.OpFlash) {
		if !went[stage] {
			t.Errorf("the flash did not go through %s", stage)
		}
	}
	if stages := backend.Stages(backend.OpFlash); stages[len(stages)-1] != backend.StageCleanup {
		t.Errorf("a flash ends with %s", stages[len(stages)-1])
	}
	forward(t, seen)
	cam.Dismiss()

	request := StartRequest{CardFile: "simulated.zplugin", Main: "/tmp/eg.bin"}
	for _, fit := range []backend.Fit{backend.FitOld, backend.FitNew} {
		world.SetCore(fit)
		if state := cam.State(); state.Core.Fit != fit || state.Core.Wants != "0.2" || state.Link != backend.LinkConnected {
			t.Errorf("%s: the camera says %+v", fit, state.Core)
		}
		for _, op := range []backend.Op{backend.OpInstall, backend.OpRevert, backend.OpFlash} {
			if err := cam.Start(op, request); err == nil {
				t.Errorf("%s started on a camera whose ZFlashCore is %s", op, fit)
			}
		}
	}
	world.SetCore(backend.FitOK)
	if err := cam.Start(backend.OpInstall, request); err != nil {
		t.Errorf("an install on a camera whose ZFlashCore fits again: %v", err)
	}
	cam.Stop()
	for cam.Job().Phase == JobRun {
		time.Sleep(20 * time.Millisecond)
	}
}
