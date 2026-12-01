package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"

	"zflashkit/internal/backend"
)

// CameraState is the camera as the pages show it.
type CameraState struct {
	Link backend.Link `json:"link"`
	// The rest is what the camera said last, and stays while it is away.
	Model           string `json:"model"`
	Firmware        string `json:"firmware"`
	Battery         int    `json:"battery"`
	Patched         bool   `json:"patched"`
	WriteProtection bool   `json:"writeProtection"`
}

// JobPhase is where a firmware job is.
type JobPhase string

// The phases of a job.
const (
	JobIdle   JobPhase = "idle"
	JobRun    JobPhase = "run"
	JobDone   JobPhase = "done"
	JobFailed JobPhase = "failed"
)

// JobState is the firmware job that runs, or ran last.
type JobState struct {
	Op      backend.Op    `json:"op"`
	Phase   JobPhase      `json:"phase"`
	Percent int           `json:"percent"`
	Stage   backend.Stage `json:"stage"`
	// Image is the name of the file being written.
	Image string `json:"image"`
	// BootloaderIncluded is whether the job writes the bootloader region:
	// a flash with write protection off.
	BootloaderIncluded bool `json:"bootloaderIncluded"`
}

// CameraChanged is sent when the camera connects, goes away or reports
// something new.
var CameraChanged = mygo.NewEvent[CameraState]("camera")

// JobChanged is sent as a firmware job advances.
var JobChanged = mygo.NewEvent[JobState]("job")

// Camera is the camera on USB and the firmware jobs it runs.
type Camera struct {
	cam    backend.Camera
	server backend.Server
	log    *Log
	// model returns the camera model chosen in setup.
	model func() string

	mu    sync.Mutex
	state CameraState
	job   JobState
}

func newCamera(cam backend.Camera, server backend.Server, log *Log, model func() string) *Camera {
	c := &Camera{cam: cam, server: server, log: log, model: model}
	c.state.Link = backend.LinkDisconnected
	c.job.Phase = JobIdle
	return c
}

// watch starts following the camera. Call it once the app is ready.
func (c *Camera) watch() {
	c.cam.Subscribe(backend.CameraEvents{
		Changed: c.changed,
		Log:     func(message string) { c.log.say(message, LevelInfo, SourceOS) },
	})
}

// changed takes what the camera reports.
func (c *Camera) changed(link backend.Link, info backend.CameraInfo) {
	c.mu.Lock()
	was := c.state.Link
	c.state.Link = link
	if link == backend.LinkConnected {
		c.state.Model, c.state.Firmware, c.state.Battery = info.Model, info.Firmware, info.Battery
		c.state.Patched, c.state.WriteProtection = info.Patched, info.WriteProtection
	}
	state, running := c.state, c.job.Phase == JobRun
	c.mu.Unlock()

	if link != was {
		switch link {
		case backend.LinkConnected:
			c.log.ok("camera connected: " + state.Model + " fw " + state.Firmware + " (usb)")
		case backend.LinkRestarting:
			c.log.warn("camera rebooting…")
		case backend.LinkDisconnected:
			// A job that was running says so itself, as it fails.
			if !running {
				c.log.warn("usb: camera disconnected")
			}
		}
	}
	CameraChanged.Broadcast(state)
}

// State returns the camera as it is now.
func (c *Camera) State() CameraState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// Job returns the firmware job that runs, or ran last.
func (c *Camera) Job() JobState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.job
}

// modelNow is the connected camera's model, else the one chosen in setup.
func (c *Camera) modelNow() string {
	c.mu.Lock()
	model := c.state.Model
	c.mu.Unlock()
	if model == "" {
		model = c.model()
	}
	return model
}

// Images lists the firmware images an operation offers for the camera.
func (c *Camera) Images(ctx context.Context, op backend.Op) ([]backend.Image, error) {
	return c.server.Images(ctx, c.modelNow(), op)
}

// ChooseImage asks the user for a .bin file of this computer. It returns
// nil when they cancel.
func (c *Camera) ChooseImage(ctx context.Context) (*backend.Image, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  mygo.CallerWindow(ctx),
		Filters: []mygo.FileFilter{{Name: "Firmware", Extensions: []string{"bin"}}},
	})
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	info, err := os.Stat(paths[0])
	if err != nil {
		return nil, err
	}
	return &backend.Image{Name: filepath.Base(paths[0]), Size: info.Size(), Path: paths[0]}, nil
}

// stageLogs is what the log says as each stage starts, and who says it.
var stageLogs = map[backend.Stage]struct {
	message string
	source  Source
}{
	backend.StageBattery:  {"check battery", SourceOS},
	backend.StageChecksum: {"verify image checksum", SourceApp},
	backend.StageUpload:   {"upload image to camera", SourceApp},
	backend.StageErase:    {"erase target region", SourceOS},
	backend.StageVerify:   {"verify write", SourceOS},
}

// writeLogs is what the log says as the write stage of each operation
// starts.
var writeLogs = map[backend.Op]string{
	backend.OpPatch:  "apply patch",
	backend.OpRevert: "restore backup",
	backend.OpFlash:  "write image",
}

// Start runs a firmware operation with an image. It returns once the job
// has started: JobChanged tells how it goes.
func (c *Camera) Start(op backend.Op, image backend.Image) error {
	verb, ok := writeLogs[op]
	if !ok {
		return errors.New("unknown operation " + string(op))
	}
	if image.Name == "" {
		return errors.New("no image chosen")
	}
	c.mu.Lock()
	switch {
	case c.job.Phase == JobRun:
		c.mu.Unlock()
		return errors.New("a job is already running")
	case c.state.Link != backend.LinkConnected:
		c.mu.Unlock()
		return backend.ErrNoCamera
	case op == backend.OpPatch && c.state.Patched:
		c.mu.Unlock()
		return errors.New("a patch is already applied")
	case op == backend.OpRevert && !c.state.Patched:
		c.mu.Unlock()
		return errors.New("there is no patch to revert")
	}
	included := op == backend.OpFlash && !c.state.WriteProtection
	c.job = JobState{Op: op, Phase: JobRun, Stage: backend.StageBattery, Image: image.Name, BootloaderIncluded: included}
	job := c.job
	c.mu.Unlock()

	if op == backend.OpFlash {
		if included {
			verb += " (including bootloader region)"
		} else {
			verb += " (bootloader region skipped)"
		}
	}
	c.log.app("image: " + image.Name)
	c.log.app(string(op) + ": started")
	JobChanged.Broadcast(job)

	go func() {
		var last backend.Stage
		err := c.cam.Run(context.Background(), op, image, func(p backend.Progress) {
			if p.Stage != last {
				last = p.Stage
				if p.Stage == backend.StageWrite {
					c.log.say(verb, LevelInfo, SourceOS)
				} else if l, ok := stageLogs[p.Stage]; ok {
					c.log.say(l.message, LevelInfo, l.source)
				}
			}
			if p.Percent >= 100 {
				return // done is told once Run returns
			}
			c.mu.Lock()
			c.job.Stage, c.job.Percent = p.Stage, p.Percent
			job := c.job
			c.mu.Unlock()
			JobChanged.Broadcast(job)
		})

		c.mu.Lock()
		if err != nil {
			c.job.Phase = JobFailed
		} else {
			c.job.Phase, c.job.Percent = JobDone, 100
		}
		job := c.job
		c.mu.Unlock()
		switch {
		case errors.Is(err, backend.ErrDisconnected):
			c.log.warn("usb: camera disconnected during write, job failed")
		case err != nil:
			c.log.warn(string(op) + ": failed: " + err.Error())
		default:
			c.log.ok(string(op) + ": complete")
		}
		JobChanged.Broadcast(job)
	}()
	return nil
}

// Dismiss puts away a job that is done or failed.
func (c *Camera) Dismiss() {
	c.mu.Lock()
	if c.job.Phase == JobRun {
		c.mu.Unlock()
		return
	}
	c.job = JobState{Phase: JobIdle}
	job := c.job
	c.mu.Unlock()
	JobChanged.Broadcast(job)
}

// SetWriteProtection turns the bootloader's write protection on or off.
// It is locked while a job runs.
func (c *Camera) SetWriteProtection(ctx context.Context, on bool) error {
	c.mu.Lock()
	running := c.job.Phase == JobRun
	c.mu.Unlock()
	if running {
		return errors.New("locked while a job is running")
	}
	if err := c.cam.SetWriteProtection(ctx, on); err != nil {
		return err
	}
	if on {
		c.log.say("bootloader write protection: on", LevelOK, SourceOS)
	} else {
		c.log.say("bootloader write protection: OFF", LevelWarn, SourceOS)
	}
	return nil
}
