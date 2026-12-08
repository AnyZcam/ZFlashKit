package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"zflashkit/cameras"
	"zflashkit/internal/backend"
	"zflashkit/internal/saplugin"
	"zflashkit/internal/zfcli"
)

// CameraState is the camera as the pages show it. Beside Link and Trouble,
// it is what the camera said last, which stays while it is away.
type CameraState struct {
	Link    backend.Link    `json:"link"`
	Trouble backend.Trouble `json:"trouble"`
	// Model is the camera as ZFlashCore names it, and Camera the camera of
	// the app's own list that it is, or "" for one the app does not know.
	Model  string `json:"model"`
	Camera string `json:"camera"`
	// Firmware is the version of the camera's own firmware, as "1.10".
	Firmware  string         `json:"firmware"`
	Core      backend.Core   `json:"core"`
	CardReady bool           `json:"cardReady"`
	Plugin    backend.Plugin `json:"plugin"`
	Policy    backend.Policy `json:"policy"`
	CanFlash  bool           `json:"canFlash"`
	// Busy is a job the camera runs that is not this app's own, or nil.
	Busy *backend.Job `json:"busy"`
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
	Op    backend.Op `json:"op"`
	Phase JobPhase   `json:"phase"`
	// Stages are the stages of the job, in the order they run, and Stage
	// the one it is in.
	Stages []backend.Stage `json:"stages"`
	Stage  backend.Stage   `json:"stage"`
	// Percent is how far the whole job is.
	Percent int `json:"percent"`
	// Done and Total count the work of the stage; Total is zero while the
	// camera does not know it. Bytes is whether they count the bytes of a
	// file, and not units of flash.
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
	Bytes bool  `json:"bytes"`
	// Legs are the two regions of a flash that writes both.
	Legs []backend.Leg `json:"legs"`
	// File is the name of the file the job works from, or "" for a
	// restore.
	File string `json:"file"`
	// CanStop is whether the job can still be stopped, and Stopping
	// whether the user asked for it.
	CanStop  bool `json:"canStop"`
	Stopping bool `json:"stopping"`
	// Lost is a job whose connection was lost: the camera goes on with
	// it, and the app follows it once the camera is back.
	Lost bool `json:"lost"`
	// StartedAt is when the job started, in milliseconds since 1970, and
	// Took how long it ran, once it has ended.
	StartedAt int64 `json:"startedAt"`
	Took      int64 `json:"took"`
	// Class and Reason say how a job failed, and Detail what the camera
	// said of it.
	Class  backend.FailureClass `json:"class"`
	Reason backend.Reason       `json:"reason"`
	Detail string               `json:"detail"`
}

// PluginFile is a plugin file of this computer the user chose, and what it
// says it is for.
type PluginFile struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// Size is in bytes.
	Size int64 `json:"size"`
	// Valid is whether the file is a plugin file ZFlashCore reads, and
	// whole. Damaged is a plugin file whose contents are not what its own
	// checksum says: a copy that was cut short, say. The rest is what the
	// file says it is for.
	Valid   bool `json:"valid"`
	Damaged bool `json:"damaged"`
	// Model is the camera it is for, as the app's list names it, and
	// Firmware the firmware version, as "1.10".
	Model    string `json:"model"`
	Firmware string `json:"firmware"`
	// Fits is whether it is for the connected camera and its firmware:
	// "yes", "no", or "unknown" where the app cannot tell.
	Fits string `json:"fits"`
	// NAND is whether it changes the firmware in NAND flash, which not
	// every ZFlashCore writes.
	NAND bool `json:"nand"`
}

// ImageFile is a firmware image of this computer the user chose.
type ImageFile struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// StartRequest is what an operation works from.
type StartRequest struct {
	// Plugin is the path of a plugin file on this computer, and CardFile
	// the name of one on the camera's card: one of them, for an install.
	Plugin   string `json:"plugin"`
	CardFile string `json:"cardFile"`
	// Main and NAND are the paths of the firmware images of a flash:
	// either, or both.
	Main string `json:"main"`
	NAND string `json:"nand"`
}

// CameraChanged is sent when the camera connects, goes away or reports
// something new.
var CameraChanged = mygo.NewEvent[CameraState]("camera")

// JobChanged is sent as a firmware job advances.
var JobChanged = mygo.NewEvent[JobState]("job")

// Camera is the camera on USB and the firmware jobs it runs.
type Camera struct {
	log *Log
	// model returns the camera model chosen in setup.
	model func() string

	mu sync.Mutex
	// cam is the backend the camera is reached through. There are two, the
	// one on USB and the simulated one, of which one is listened to.
	cam   backend.Camera
	state CameraState
	job   JobState
	// cancel gives up waiting for a job whose connection was lost.
	cancel context.CancelFunc
	// awake is the hold that keeps the computer from sleeping while a job
	// runs.
	awake func()
}

func newCamera(log *Log, model func() string) *Camera {
	c := &Camera{log: log, model: model}
	c.state.Link = backend.LinkDisconnected
	c.state.Plugin.State = backend.PluginNone
	c.job.Phase = JobIdle
	return c
}

// listen follows a backend: what it reports is taken while it is the one
// in use.
func (c *Camera) listen(cam backend.Camera) {
	current := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.cam == cam
	}
	cam.Subscribe(backend.CameraEvents{
		Changed: func(info backend.CameraInfo) {
			if current() {
				c.changed(info)
			}
		},
		Log: func(message string) {
			if current() {
				c.log.say(message, LevelInfo, SourceOS)
			}
		},
		Note: func(message string, warn bool) {
			if !current() {
				return
			}
			if warn {
				c.log.warn(message)
			} else {
				c.log.dim(message)
			}
		},
	})
}

// use makes a backend the one the camera is reached through. It is refused
// while a job runs.
func (c *Camera) use(cam backend.Camera) bool {
	c.mu.Lock()
	if c.cam == cam {
		c.mu.Unlock()
		return true
	}
	if c.job.Phase == JobRun {
		c.mu.Unlock()
		return false
	}
	c.cam = cam
	c.state = CameraState{Link: backend.LinkDisconnected, Plugin: backend.Plugin{State: backend.PluginNone}}
	c.mu.Unlock()
	c.changed(cam.Info())
	return true
}

// backend returns the backend in use.
func (c *Camera) backend() backend.Camera {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cam
}

// changed takes what the camera reports.
func (c *Camera) changed(info backend.CameraInfo) {
	c.mu.Lock()
	was := c.state
	c.state.Link, c.state.Trouble, c.state.Busy = info.Link, info.Trouble, info.Busy
	if info.Link == backend.LinkConnected {
		c.state.Model, c.state.Firmware, c.state.Core = info.Model, info.Firmware, info.Core
		c.state.CardReady, c.state.Plugin, c.state.Policy, c.state.CanFlash = info.CardReady, info.Plugin, info.Policy, info.CanFlash
		c.state.Camera = ""
		if known, ok := cameras.ByModel(info.Model); ok {
			c.state.Camera = known.ID
		}
	}
	state, running := c.state, c.job.Phase == JobRun
	c.mu.Unlock()

	if state.Link != was.Link {
		switch state.Link {
		case backend.LinkFound:
			c.log.dim("usb: camera found, reading it")
		case backend.LinkConnected:
			c.log.ok("camera connected: " + describe(state))
		case backend.LinkDisconnected:
			// A job that was running says so itself.
			if !running && was.Link != "" {
				c.log.warn("usb: camera disconnected")
			}
		}
	}
	if state.Link == backend.LinkConnected && state.Plugin != was.Plugin && (state.Plugin.State != backend.PluginNone || was.Link == backend.LinkConnected) {
		line := "plugin: " + pluginStates[state.Plugin.State]
		if state.Plugin.Name != "" {
			line += " (" + state.Plugin.Name + ")"
		}
		if state.Plugin.Detail != "" {
			line += ": " + state.Plugin.Detail
		}
		if state.Plugin.State == backend.PluginInterrupted || state.Plugin.State == backend.PluginUnavailable {
			c.log.warn(line)
		} else {
			c.log.app(line)
		}
	}
	CameraChanged.Broadcast(state)
}

// pluginStates are the states of the camera's plugin, in the log's words.
var pluginStates = map[backend.PluginState]string{
	backend.PluginNone: "none", backend.PluginInstalled: "installed",
	backend.PluginInterrupted: "interrupted", backend.PluginUnavailable: "unavailable",
}

// describe is a connected camera in a line of the log.
func describe(s CameraState) string {
	name := s.Model
	if s.Camera != "" && s.Camera != s.Model {
		name = s.Camera + " (" + s.Model + ")"
	}
	line := name
	if s.Firmware != "" {
		line += ", firmware " + s.Firmware
	}
	core := s.Core.Version
	if core == "" {
		core = s.Core.ID
	}
	line += ", zflashcore " + core
	if s.Core.Date != "" {
		line += " of " + s.Core.Date
	}
	if s.Core.Dev {
		line += " (development build)"
	}
	return line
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

// Refresh reads the camera again.
func (c *Camera) Refresh(ctx context.Context) error {
	return c.backend().Refresh(ctx)
}

// Plugins lists the plugin files on the memory card in the camera.
func (c *Camera) Plugins(ctx context.Context) ([]backend.CardFile, error) {
	files, err := c.backend().Files(ctx)
	if files == nil {
		files = []backend.CardFile{}
	}
	return files, err
}

// ChoosePlugin asks the user for a plugin file of this computer, and reads
// what it is for. It returns nil when they cancel.
func (c *Camera) ChoosePlugin(ctx context.Context) (*PluginFile, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  mygo.CallerWindow(ctx),
		Filters: []mygo.FileFilter{{Name: "ZFlashCore plugin", Extensions: []string{"zplugin", "spt"}}},
	})
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	file, err := c.inspect(paths[0])
	if err != nil {
		return nil, err
	}
	return &file, nil
}

// inspect reads what a plugin file says it is for, and whether that is the
// connected camera.
func (c *Camera) inspect(path string) (PluginFile, error) {
	info, err := os.Stat(path)
	if err != nil {
		return PluginFile{}, err
	}
	file := PluginFile{Path: path, Name: filepath.Base(path), Size: info.Size(), Fits: "unknown"}
	header, err := saplugin.Read(path)
	switch {
	case errors.Is(err, saplugin.ErrDamaged):
		// What it is for can still be said.
		file.Damaged = true
		c.log.warn("plugin: " + file.Name + ": " + err.Error())
	case errors.Is(err, saplugin.ErrFormat):
		c.log.warn("plugin: " + file.Name + ": " + err.Error())
		return file, nil
	case err != nil:
		return PluginFile{}, err
	default:
		file.Valid = true
	}
	file.Model, file.Firmware = header.Model, zfcli.FirmwareText(header.Firmware)
	file.NAND = header.Version == saplugin.VersionBundle || header.Region == 2

	// The camera names itself after its ZFlashCore build, and a plugin
	// names the camera's model: the app's list says which is which.
	c.mu.Lock()
	state := c.state
	c.mu.Unlock()
	if state.Link == backend.LinkConnected {
		camera := state.Camera
		if camera == "" {
			camera = state.Model
		}
		switch {
		case !strings.EqualFold(camera, header.Model):
			if state.Camera != "" {
				file.Fits = "no"
			}
		case state.Firmware == "":
		case state.Firmware != file.Firmware:
			file.Fits = "no"
		default:
			file.Fits = "yes"
		}
	}
	c.log.app(fmt.Sprintf("plugin: %s is for %s %s, firmware %s", file.Name, header.Vendor, header.Model, file.Firmware))
	return file, nil
}

// ChooseImage asks the user for a firmware image of this computer. It
// returns nil when they cancel.
func (c *Camera) ChooseImage(ctx context.Context) (*ImageFile, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: mygo.CallerWindow(ctx)})
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	info, err := os.Stat(paths[0])
	if err != nil {
		return nil, err
	}
	return &ImageFile{Path: paths[0], Name: filepath.Base(paths[0]), Size: info.Size()}, nil
}

// The share of a job each of its stages takes: how long they take. Those
// of an install and of a revert were measured on a ZR, with a plugin of 33
// units sent from a Mac (47 s and 25 s); those of a flash are an estimate.
var stageShares = map[backend.Op]map[backend.Stage]int{
	backend.OpInstall: {backend.StageUpload: 19, backend.StageCheck: 20, backend.StageBackup: 16, backend.StageWrite: 41, backend.StageVerify: 4},
	backend.OpRevert:  {backend.StageCheck: 18, backend.StageWrite: 72, backend.StageVerify: 6, backend.StageCleanup: 4},
	backend.OpFlash:   {backend.StageUpload: 18, backend.StageCheck: 2, backend.StageWrite: 70, backend.StageVerify: 8, backend.StageCleanup: 2},
}

// percent is how far a job is, from the stages it has, the one it is in,
// and how far that stage is.
func percent(op backend.Op, stages []backend.Stage, p backend.Progress) int {
	shares := stageShares[op]
	before, whole, found := 0, 0, false
	for _, stage := range stages {
		if stage == p.Stage {
			found = true
		}
		if !found {
			before += shares[stage]
		}
		whole += shares[stage]
	}
	if !found || whole == 0 {
		return 0
	}
	frac := 0.0
	switch {
	case len(p.Legs) > 0:
		for _, leg := range p.Legs {
			if leg.Total > 0 {
				frac += float64(leg.Done) / float64(leg.Total) / float64(len(p.Legs))
			}
		}
	case p.Total > 0:
		frac = float64(p.Done) / float64(p.Total)
	}
	return min(99, int((float64(before)+frac*float64(shares[p.Stage]))*100/float64(whole)))
}

// The words of the log for the operations and their stages.
var (
	opNames    = map[backend.Op]string{backend.OpInstall: "install", backend.OpRevert: "revert", backend.OpFlash: "flash"}
	stageNames = map[backend.Stage]string{
		backend.StageUpload: "sending the file to the camera's card", backend.StageCheck: "the camera checks, without writing",
		backend.StageBackup: "the camera keeps the original", backend.StageWrite: "the camera writes",
		backend.StageVerify: "the camera reads back what it wrote", backend.StageCleanup: "the camera discards what it kept",
	}
)

// Start runs a firmware operation. It returns once the job has started:
// JobChanged tells how it goes.
func (c *Camera) Start(op backend.Op, request StartRequest) error {
	name, ok := opNames[op]
	if !ok {
		return errors.New("unknown operation " + string(op))
	}
	file := ""
	switch op {
	case backend.OpInstall:
		file = request.CardFile
		if request.Plugin != "" {
			file = filepath.Base(request.Plugin)
		}
		if file == "" {
			return errors.New("no plugin file chosen")
		}
	case backend.OpFlash:
		var names []string
		for _, path := range []string{request.Main, request.NAND} {
			if path != "" {
				names = append(names, filepath.Base(path))
			}
		}
		if len(names) == 0 {
			return errors.New("no firmware image chosen")
		}
		file = strings.Join(names, ", ")
	}

	c.mu.Lock()
	plugin := c.state.Plugin.State
	switch {
	case c.job.Phase == JobRun:
		c.mu.Unlock()
		return errors.New("a job is already running")
	case c.state.Link != backend.LinkConnected:
		c.mu.Unlock()
		return backend.ErrNoCamera
	case c.state.Busy != nil:
		c.mu.Unlock()
		return errors.New("the camera is running another job")
	case c.state.Core.Fit == backend.FitOld || c.state.Core.Fit == backend.FitNew:
		c.mu.Unlock()
		return errors.New("the camera's ZFlashCore " + c.state.Core.Version + " and this app, which works with ZFlashCore " + c.state.Core.Wants + ", are not made for each other")
	case op != backend.OpRevert && c.state.Policy == backend.PolicyNone:
		c.mu.Unlock()
		return errors.New("this ZFlashCore does not write to this camera")
	case op == backend.OpInstall && plugin != backend.PluginNone:
		c.mu.Unlock()
		return errors.New("the camera has a plugin already: revert it first")
	case op == backend.OpRevert && plugin != backend.PluginInstalled && plugin != backend.PluginInterrupted:
		c.mu.Unlock()
		return errors.New("there is no plugin to revert")
	case op == backend.OpFlash && !c.state.CanFlash:
		c.mu.Unlock()
		return errors.New("this ZFlashCore does not write firmware images")
	case op == backend.OpFlash && (plugin == backend.PluginInstalled || plugin == backend.PluginInterrupted):
		// A flash replaces the firmware the camera's record of the plugin
		// is about, and discards that record: a plugin is taken back first,
		// so that nothing of it stays in a region the flash does not write.
		c.mu.Unlock()
		return errors.New("the camera has a plugin: revert it first")
	case op == backend.OpFlash && request.NAND != "" && c.state.Policy != backend.PolicyAll:
		c.mu.Unlock()
		return errors.New("this ZFlashCore does not write the NAND region")
	}
	stages := backend.Stages(op)
	if op == backend.OpInstall && request.Plugin == "" {
		stages = stages[1:] // the file is on the card already
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.job = JobState{Op: op, Phase: JobRun, Stages: stages, Stage: stages[0], File: file, CanStop: true, StartedAt: time.Now().UnixMilli()}
	job, cam := c.job, c.cam
	c.awake = keepAwake()
	c.mu.Unlock()

	if file != "" {
		c.log.app(name + ": " + file)
	}
	c.log.app(name + ": started")
	JobChanged.Broadcast(job)

	go func() {
		progress := func(p backend.Progress) { c.progress(name, p) }
		var err error
		switch op {
		case backend.OpInstall:
			err = cam.Install(ctx, backend.PluginSource{Path: request.Plugin, CardName: request.CardFile}, progress)
		case backend.OpRevert:
			err = cam.Revert(ctx, progress)
		case backend.OpFlash:
			err = cam.Flash(ctx, backend.FlashImages{Main: request.Main, NAND: request.NAND}, progress)
		}
		cancel()
		c.ended(name, err)
	}()
	return nil
}

// progress takes how far the job is.
func (c *Camera) progress(name string, p backend.Progress) {
	c.mu.Lock()
	if c.job.Phase != JobRun {
		c.mu.Unlock()
		return
	}
	// A job only goes forward: a stage it has left is not come back to.
	at, now := -1, -1
	for i, stage := range c.job.Stages {
		if stage == c.job.Stage {
			at = i
		}
		if stage == p.Stage {
			now = i
		}
	}
	if now < at {
		c.mu.Unlock()
		return
	}
	entered := now > at
	wasLost := c.job.Lost
	c.job.Stage, c.job.Done, c.job.Total, c.job.Bytes = p.Stage, p.Done, p.Total, p.Bytes
	c.job.Legs, c.job.Lost = p.Legs, p.Lost
	c.job.Percent = max(c.job.Percent, percent(c.job.Op, c.job.Stages, p))
	if p.Committed {
		c.job.CanStop = false
	}
	job := c.job
	c.mu.Unlock()

	if entered {
		words := stageNames[p.Stage]
		if job.Op == backend.OpFlash && p.Stage == backend.StageCleanup {
			// A flash kept nothing itself: what goes is the record of a
			// plugin, which is about the firmware that was there before.
			words = "the camera discards its record of a plugin"
		}
		c.log.app(name + ": " + words)
	}
	if p.Lost && !wasLost {
		c.log.warn(name + ": connection lost, the camera goes on with the job")
	}
	JobChanged.Broadcast(job)
}

// ended takes how the job ended.
func (c *Camera) ended(name string, err error) {
	c.mu.Lock()
	c.job.Took = time.Now().UnixMilli() - c.job.StartedAt
	c.job.CanStop, c.job.Stopping, c.job.Lost = false, false, false
	var failure *backend.Failure
	switch {
	case err == nil:
		c.job.Phase, c.job.Percent = JobDone, 100
	case errors.As(err, &failure):
		c.job.Phase, c.job.Class, c.job.Reason, c.job.Detail = JobFailed, failure.Class, failure.Reason, failure.Text
	default:
		c.job.Phase, c.job.Class, c.job.Detail = JobFailed, backend.FailInternal, err.Error()
		if errors.Is(err, context.Canceled) {
			// The user gave up waiting for a camera that did not come
			// back.
			c.job.Class = backend.FailUnknown
		}
	}
	job := c.job
	awake := c.awake
	c.awake, c.cancel = nil, nil
	c.mu.Unlock()
	if awake != nil {
		awake()
	}
	seconds := fmt.Sprintf("%.1f s", float64(job.Took)/1000)
	if err != nil {
		c.log.warn(name + ": failed after " + seconds + ": " + err.Error())
	} else {
		c.log.ok(name + ": complete in " + seconds)
	}
	JobChanged.Broadcast(job)
}

// Stop asks the job that runs to stop. Once the camera has committed to
// the job it cannot be stopped; a job whose connection was lost is given up
// on instead, and goes on in the camera.
func (c *Camera) Stop() error {
	c.mu.Lock()
	if c.job.Phase != JobRun {
		c.mu.Unlock()
		return errors.New("no job is running")
	}
	lost, cancel, cam := c.job.Lost, c.cancel, c.cam
	c.mu.Unlock()
	if lost {
		c.log.warn("no longer waiting for the camera: its job goes on without the app")
		if cancel != nil {
			cancel()
		}
		return nil
	}
	// A job that was started this instant may not have reached the camera
	// yet: it is given a moment.
	err := cam.Stop()
	for wait := 0; err != nil && !errors.Is(err, backend.ErrTooLate) && wait < 20; wait++ {
		time.Sleep(50 * time.Millisecond)
		if running, _ := c.running(); !running {
			break
		}
		err = cam.Stop()
	}
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.job.Stopping = true
	job := c.job
	c.mu.Unlock()
	c.log.app("stop requested")
	JobChanged.Broadcast(job)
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

// running reports whether a job runs, and whether the camera has committed
// to it.
func (c *Camera) running() (running, committed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.job.Phase == JobRun, c.job.Phase == JobRun && !c.job.CanStop
}
