// Package sim stands in for the camera, the card reader and the server
// while the USB protocol and the server are not built: a made-up world
// that the Simulator window of the app controls, with the timings of the
// design prototype.
package sim

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"zflashkit/internal/backend"
)

// State is what the Simulator window shows and sets.
type State struct {
	// RealCamera hands the camera to the one on this computer's USB: the
	// controls of the camera below then do nothing.
	RealCamera bool `json:"realCamera"`
	// Plugged is whether the camera is on USB.
	Plugged bool `json:"plugged"`
	// Plugin is where the camera stands with plugins.
	Plugin backend.PluginState `json:"plugin"`
	// Core is how the camera's ZFlashCore fits the app: "ok", "old" for one
	// from before the app's, "new" for one from after it.
	Core backend.Fit `json:"core"`
	// Fault is what goes wrong in the next job: "" for nothing, "refused"
	// for a camera that turns the file down, "interrupted" for a write
	// that fails halfway, "lost" for a cable that drops out for a moment
	// while the camera writes.
	Fault string `json:"fault"`
	// CardIn is whether a card is in the reader.
	CardIn bool `json:"cardIn"`
	// CardKind is the card that is, or will be, inserted.
	CardKind backend.CardKind `json:"cardKind"`
	// Table is the partition table of that card.
	Table backend.PartitionTable `json:"table"`
	// Unreadable makes reading the card's file system fail.
	Unreadable bool `json:"unreadable"`
	// WrongFormat makes the card one that is formatted as NTFS, which
	// the cameras do not read: its owner has to format it.
	WrongFormat bool `json:"wrongFormat"`
	// TooLarge makes the card one larger than 2 TB, which the camera
	// cannot start from.
	TooLarge bool `json:"tooLarge"`
	// CFexpress4 makes the card one that says it is a CFexpress 4.0
	// card, as one in a reader on Thunderbolt or USB4 does.
	CFexpress4 bool `json:"cfexpress4"`
	// Fixed makes the reader show the card as a fixed disk, as some
	// CFexpress readers do: it is taken for the card once the user
	// chooses it.
	Fixed bool `json:"fixed"`
	// Download is how the download of ZFlashCore goes: "" for well,
	// "offline" for a server that stops answering halfway, "damaged" for a
	// file that is not the one of the server's list, "none" for a camera
	// the server has no ZFlashCore for, "app" for one whose builds need a
	// newer app, "list" for a list of builds the app does not trust.
	Download string `json:"download"`
	// RealServer hands the server's part to the real one: the controls of
	// the server then do nothing.
	RealServer bool `json:"realServer"`
	// UpdateAvailable makes the server offer a newer version of the app.
	UpdateAvailable bool `json:"updateAvailable"`
	// RealCard hands the memory card step to this computer's own card
	// reader: the controls of the card above then do nothing.
	RealCard bool `json:"realCard"`
}

// cardWatcher is a caller of the card reader's Watch.
type cardWatcher struct {
	ctx context.Context
	fn  func(bool, backend.CardKind)
}

// World is the simulated camera, card reader and server.
type World struct {
	mu       sync.Mutex
	state    State
	model    string
	info     backend.CameraInfo
	camera   []backend.CameraEvents
	card     []cardWatcher
	onChange []func(State)
	// onUnsure is told of the card shown as a fixed disk, and chosen is
	// whether the user chose it as the card.
	onUnsure func([]backend.UnsureCard)
	chosen   bool
	version  string
	// job is the firmware job that runs, or nil.
	job *job
}

// job is a firmware job of the simulated camera.
type job struct {
	stop      chan struct{}
	committed bool
}

// New returns a world with no camera and no card, whose server offers an
// update of the app at version.
func New(version string) *World {
	return &World{
		version: version,
		state: State{
			CardKind:        backend.CardCFexpressB,
			Table:           backend.TableGPT,
			UpdateAvailable: true,
			Plugin:          backend.PluginNone,
			Core:            backend.FitOK,
		},
		info: backend.CameraInfo{
			Firmware: "1.10", Core: backend.Core{Date: "2026-12-07", ID: "simulated"},
			CardReady: true, Policy: backend.PolicyAll, CanFlash: true,
		},
	}
}

// Camera, CardReader and Server return the three backends of the world.
func (w *World) Camera() backend.Camera         { return (*camera)(w) }
func (w *World) CardReader() backend.CardReader { return (*cardReader)(w) }
func (w *World) Server() backend.Server         { return (*server)(w) }

// State returns the controls as they are set.
func (w *World) State() State {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.state
}

// OnChange calls fn whenever a control changes.
func (w *World) OnChange(fn func(State)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.onChange = append(w.onChange, fn)
}

// SetModel makes the simulated camera the model chosen in setup: what it
// reports when it is plugged in next, and, if it is plugged in already,
// what it reports from now on.
func (w *World) SetModel(model string) {
	w.update(func() func() {
		if w.model == model {
			return nil
		}
		w.model = model
		if !w.state.Plugged {
			return nil
		}
		w.info.Model = model
		return w.cameraChanged()
	})
}

// update changes the controls under the lock, then tells the listeners.
// change returns what to do once the lock is released.
func (w *World) update(change func() (after func())) {
	w.mu.Lock()
	after := change()
	state := w.state
	listeners := append([]func(State){}, w.onChange...)
	w.mu.Unlock()
	if after != nil {
		after()
	}
	for _, fn := range listeners {
		fn(state)
	}
}

// The program the app would talk to the simulated camera with, and the
// ZFlashCore the camera runs: one of its line, one from before it, one from
// after it.
const simClient = "0.2.0"

var simCores = map[backend.Fit]string{backend.FitOK: "0.2.0", backend.FitOld: "0.1.0", backend.FitNew: "0.3.0"}

// cameraInfo is what the camera reports, with the lock held.
func (w *World) cameraInfo() backend.CameraInfo {
	info := w.info
	info.Link = backend.LinkDisconnected
	if w.state.Plugged {
		info.Link = backend.LinkConnected
	}
	info.Core.Version = simCores[w.state.Core]
	info.Core.Fit, info.Core.Wants = backend.FitOf(info.Core.Version, simClient), backend.Line(simClient)
	info.Plugin = backend.Plugin{State: w.state.Plugin}
	switch w.state.Plugin {
	case backend.PluginInstalled:
		info.Plugin.Name, info.Plugin.Revertable, info.Plugin.Units = "simulated.zplugin", true, simUnits
	case backend.PluginInterrupted:
		info.Plugin.Name, info.Plugin.Revertable = "simulated.zplugin", true
		info.Plugin.Units, info.Plugin.Done, info.Plugin.Detail = simUnits, simUnits/3, "phase PREPARED"
	case backend.PluginUnavailable:
		info.Plugin.Detail = "storage FAILED"
	}
	return info
}

// cameraChanged returns a function that tells the camera's subscribers its
// state of the moment, with the lock held.
func (w *World) cameraChanged(logs ...string) func() {
	info := w.cameraInfo()
	subs := append([]backend.CameraEvents{}, w.camera...)
	return func() {
		for _, s := range subs {
			if s.Changed != nil {
				s.Changed(info)
			}
			for _, line := range logs {
				if s.Log != nil {
					s.Log(line)
				}
			}
		}
	}
}

// SetPlugged plugs the camera in, or pulls its cable.
func (w *World) SetPlugged(plugged bool) {
	w.update(func() func() {
		if w.state.Plugged == plugged {
			return nil
		}
		w.state.Plugged = plugged
		if !plugged {
			return w.cameraChanged()
		}
		if w.model == "" {
			w.model = backend.Models[0]
		}
		w.info.Model = w.model
		return w.cameraChanged("ready, firmware " + w.info.Firmware)
	})
}

// SetPlugin puts the camera in a state of its plugin.
func (w *World) SetPlugin(state backend.PluginState) {
	w.update(func() func() {
		switch state {
		case backend.PluginInstalled, backend.PluginInterrupted, backend.PluginUnavailable:
		default:
			state = backend.PluginNone
		}
		if w.state.Plugin == state {
			return nil
		}
		w.state.Plugin = state
		return w.cameraChanged()
	})
}

// SetCore gives the camera a ZFlashCore that fits the app ("ok"), one from
// before the app's ("old") or one from after it ("new").
func (w *World) SetCore(fit backend.Fit) {
	w.update(func() func() {
		if _, ok := simCores[fit]; !ok {
			fit = backend.FitOK
		}
		if w.state.Core == fit {
			return nil
		}
		w.state.Core = fit
		return w.cameraChanged()
	})
}

// SetFault chooses what goes wrong in the next job.
func (w *World) SetFault(fault string) {
	w.update(func() func() {
		w.state.Fault = fault
		return nil
	})
}

// SetRealCamera hands the camera to the one on this computer's USB, or
// back to the simulated one.
func (w *World) SetRealCamera(real bool) {
	w.update(func() func() {
		w.state.RealCamera = real
		return nil
	})
}

// SetCardIn inserts the card into the reader, or removes it.
func (w *World) SetCardIn(in bool) {
	w.update(func() func() {
		if w.state.CardIn == in {
			return nil
		}
		w.state.CardIn = in
		w.chosen = false
		return w.cardChanged()
	})
}

// cardChanged returns a function that tells the reader's watchers, with
// the lock held.
func (w *World) cardChanged() func() {
	in, kind := w.present(), w.state.CardKind
	watchers := w.watchers()
	tell, unsure := w.onUnsure, w.unsure()
	return func() {
		for _, fn := range watchers {
			fn(in, kind)
		}
		if tell != nil && len(watchers) > 0 {
			tell(unsure)
		}
	}
}

// present is whether the reader tells of a card, with the lock held: one
// shown as a fixed disk once the user chose it.
func (w *World) present() bool { return w.state.CardIn && (!w.state.Fixed || w.chosen) }

// unsure lists the card shown as a fixed disk until the user chooses it,
// with the lock held.
func (w *World) unsure() []backend.UnsureCard {
	if w.state.CardIn && w.state.Fixed && !w.chosen {
		return []backend.UnsureCard{{ID: "disk9", Name: "USB3.2 NVMe · 256.1 GB"}}
	}
	return []backend.UnsureCard{}
}

// SetTooLarge makes the card one larger than 2 TB, or one that is not.
func (w *World) SetTooLarge(large bool) {
	w.update(func() func() {
		if w.state.TooLarge == large {
			return nil
		}
		w.state.TooLarge = large
		if !w.state.CardIn {
			return nil
		}
		return w.swapCard()
	})
}

// SetCFexpress4 makes the card one that says it is a CFexpress 4.0 card, or
// one that does not.
func (w *World) SetCFexpress4(on bool) {
	w.update(func() func() {
		if w.state.CFexpress4 == on {
			return nil
		}
		w.state.CFexpress4 = on
		if !w.state.CardIn {
			return nil
		}
		return w.swapCard()
	})
}

// SetFixed makes the reader show the card as a fixed disk, or as a card.
func (w *World) SetFixed(fixed bool) {
	w.update(func() func() {
		if w.state.Fixed == fixed {
			return nil
		}
		w.state.Fixed, w.chosen = fixed, false
		if !w.state.CardIn {
			return nil
		}
		return w.cardChanged()
	})
}

// watchers returns the card reader's watchers that still watch, with the
// lock held.
func (w *World) watchers() []func(bool, backend.CardKind) {
	live := w.card[:0]
	var fns []func(bool, backend.CardKind)
	for _, c := range w.card {
		if c.ctx.Err() == nil {
			live = append(live, c)
			fns = append(fns, c.fn)
		}
	}
	clear(w.card[len(live):])
	w.card = live
	return fns
}

// SetCardKind chooses the card that is inserted.
func (w *World) SetCardKind(kind backend.CardKind) {
	w.update(func() func() {
		if kind != backend.CardSD {
			kind = backend.CardCFexpressB
		}
		if w.state.CardKind == kind {
			return nil
		}
		w.state.CardKind = kind
		if !w.state.CardIn {
			return nil
		}
		// Another card: the one in the reader is swapped for it.
		return w.swapCard()
	})
}

// SetTable chooses the partition table of the card.
func (w *World) SetTable(table backend.PartitionTable) {
	w.update(func() func() {
		if table != backend.TableMBR {
			table = backend.TableGPT
		}
		if w.state.Table == table {
			return nil
		}
		w.state.Table = table
		if !w.state.CardIn {
			return nil
		}
		return w.swapCard()
	})
}

// SetUnreadable makes the card's file system unreadable, or readable.
func (w *World) SetUnreadable(unreadable bool) {
	w.update(func() func() {
		if w.state.Unreadable == unreadable {
			return nil
		}
		w.state.Unreadable = unreadable
		if !w.state.CardIn {
			return nil
		}
		return w.swapCard()
	})
}

// SetWrongFormat makes the card one that is not formatted as FAT32 or
// exFAT, or one that is.
func (w *World) SetWrongFormat(wrong bool) {
	w.update(func() func() {
		if w.state.WrongFormat == wrong {
			return nil
		}
		w.state.WrongFormat = wrong
		if !w.state.CardIn {
			return nil
		}
		return w.swapCard()
	})
}

// swapCard returns a function that tells the watchers the card left and
// another came, with the lock held.
func (w *World) swapCard() func() {
	kind, in := w.state.CardKind, w.present()
	watchers := w.watchers()
	return func() {
		for _, fn := range watchers {
			fn(false, kind)
			if in {
				fn(true, kind)
			}
		}
	}
}

// SetRealCard hands the memory card step to this computer's card reader,
// or back to the simulated one.
func (w *World) SetRealCard(real bool) {
	w.update(func() func() {
		w.state.RealCard = real
		return nil
	})
}

// downloads are the ways the download of ZFlashCore fails.
var downloads = map[string]error{
	"offline": backend.ErrOffline, "damaged": backend.ErrDamaged, "none": backend.ErrNoBuild,
	"app": backend.ErrAppOld, "list": backend.ErrUntrusted,
}

// SetDownload chooses how the download of ZFlashCore goes: "" for well, or
// one of the ways it fails.
func (w *World) SetDownload(outcome string) {
	w.update(func() func() {
		if downloads[outcome] == nil {
			outcome = ""
		}
		w.state.Download = outcome
		return nil
	})
}

// SetRealServer hands the server's part to the real one, or back to the
// simulated one.
func (w *World) SetRealServer(real bool) {
	w.update(func() func() {
		w.state.RealServer = real
		return nil
	})
}

// SetUpdateAvailable makes the server offer a newer version, or none.
func (w *World) SetUpdateAvailable(available bool) {
	w.update(func() func() {
		w.state.UpdateAvailable = available
		return nil
	})
}

// sleep waits for d, or until ctx is done.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// camera is the world as a backend.Camera.
type camera World

// simUnits is how many units of flash the simulated plugin changes.
const simUnits = 33

func (c *camera) Subscribe(events backend.CameraEvents) {
	w := (*World)(c)
	w.mu.Lock()
	w.camera = append(w.camera, events)
	info := w.cameraInfo()
	w.mu.Unlock()
	if events.Changed != nil {
		events.Changed(info)
	}
}

func (c *camera) Info() backend.CameraInfo {
	w := (*World)(c)
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.cameraInfo()
}

func (c *camera) Refresh(ctx context.Context) error {
	w := (*World)(c)
	w.mu.Lock()
	after := w.cameraChanged()
	w.mu.Unlock()
	after()
	return nil
}

func (c *camera) Files(ctx context.Context) ([]backend.CardFile, error) {
	w := (*World)(c)
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.state.Plugged {
		return nil, backend.ErrNoCamera
	}
	return []backend.CardFile{{Name: "simulated.zplugin", Size: 1386957}}, nil
}

// step is a stage of a simulated job, and how long it takes.
type step struct {
	stage backend.Stage
	time  time.Duration
	// units is whether the stage counts units of flash; bytes whether it
	// counts the bytes of a file of that size.
	units bool
	bytes int64
}

func (c *camera) Install(ctx context.Context, plugin backend.PluginSource, progress func(backend.Progress)) error {
	steps := []step{
		{stage: backend.StageUpload, time: 900 * time.Millisecond, bytes: 1386957},
		{stage: backend.StageCheck, time: 1500 * time.Millisecond},
		{stage: backend.StageBackup, time: 800 * time.Millisecond},
		{stage: backend.StageWrite, time: 3200 * time.Millisecond, units: true},
		{stage: backend.StageVerify, time: 1200 * time.Millisecond, units: true},
	}
	if plugin.Path == "" {
		steps = steps[1:]
	}
	return c.run(ctx, backend.OpInstall, steps, progress)
}

func (c *camera) Revert(ctx context.Context, progress func(backend.Progress)) error {
	return c.run(ctx, backend.OpRevert, []step{
		{stage: backend.StageCheck, time: 1200 * time.Millisecond},
		{stage: backend.StageWrite, time: 2800 * time.Millisecond, units: true},
		{stage: backend.StageVerify, time: 1200 * time.Millisecond, units: true},
		{stage: backend.StageCleanup, time: 500 * time.Millisecond},
	}, progress)
}

func (c *camera) Flash(ctx context.Context, images backend.FlashImages, progress func(backend.Progress)) error {
	return c.run(ctx, backend.OpFlash, []step{
		{stage: backend.StageUpload, time: 2500 * time.Millisecond, bytes: 88157351},
		{stage: backend.StageCheck, time: 800 * time.Millisecond},
		// A flash writes and verifies one unit after the other: its
		// verify is part of the writing, not a stage of its own.
		{stage: backend.StageWrite, time: 7500 * time.Millisecond, units: true},
		{stage: backend.StageCleanup, time: 500 * time.Millisecond},
	}, progress)
}

func (c *camera) Stop() error {
	w := (*World)(c)
	w.mu.Lock()
	defer w.mu.Unlock()
	switch {
	case w.job == nil:
		return errors.New("no job is running")
	case w.job.committed:
		return backend.ErrTooLate
	}
	select {
	case <-w.job.stop:
	default:
		close(w.job.stop)
	}
	return nil
}

// run plays a job: its stages one after the other, with what the controls
// make go wrong, and leaves the camera as the job would.
func (c *camera) run(ctx context.Context, op backend.Op, steps []step, progress func(backend.Progress)) error {
	w := (*World)(c)
	w.mu.Lock()
	switch {
	case !w.state.Plugged:
		w.mu.Unlock()
		return &backend.Failure{Class: backend.FailNotStarted, Reason: backend.ReasonNoCamera}
	case w.job != nil:
		w.mu.Unlock()
		return backend.ErrBusy
	}
	j := &job{stop: make(chan struct{})}
	w.job = j
	fault := w.state.Fault
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.job = nil
		w.mu.Unlock()
	}()

	// end leaves the camera in a state of its plugin, and tells of it.
	end := func(state backend.PluginState, fault bool) {
		w.update(func() func() {
			if op != backend.OpFlash || state == backend.PluginInterrupted {
				w.state.Plugin = state
			}
			if fault {
				w.state.Fault = ""
			}
			return w.cameraChanged()
		})
	}

	const tick = 100 * time.Millisecond
	for _, st := range steps {
		commits := st.stage == backend.StageBackup || st.stage == backend.StageWrite || st.stage == backend.StageVerify || st.stage == backend.StageCleanup
		if commits {
			w.mu.Lock()
			j.committed = true
			w.mu.Unlock()
		}
		if st.stage == backend.StageCheck && fault == "refused" {
			if err := sleep(ctx, st.time/2); err != nil {
				return err
			}
			end(w.State().Plugin, true)
			return &backend.Failure{Class: backend.FailRefused, Reason: backend.ReasonTarget, Text: "ERR PLUGIN target"}
		}
		lost := false
		for elapsed := time.Duration(0); elapsed < st.time; elapsed += tick {
			p := backend.Progress{Stage: st.stage, Committed: commits}
			frac := float64(elapsed) / float64(st.time)
			switch {
			case st.units:
				p.Done, p.Total = int64(frac*simUnits), simUnits
			case st.bytes > 0:
				p.Done, p.Total, p.Bytes = int64(frac*float64(st.bytes)), st.bytes, true
			}
			if op == backend.OpFlash && st.stage == backend.StageWrite {
				p.Legs = []backend.Leg{
					{Region: backend.RegionMain, Done: int64(frac * 673), Total: 673, Active: true},
					{Region: backend.RegionNAND, Done: min(int64(frac*1.6*13368), 13368), Total: 13368, Active: frac < 0.62},
				}
			}
			if st.stage == backend.StageWrite && frac >= 0.5 && fault == "interrupted" {
				end(backend.PluginInterrupted, true)
				return &backend.Failure{Class: backend.FailInterrupted, Reason: backend.ReasonVerify, Text: "ERR PLUGIN readback failed_units=00000001"}
			}
			// A cable that drops out while the camera writes: the camera
			// goes on, and the job is followed again once it is back.
			if st.stage == backend.StageWrite && frac >= 0.4 && fault == "lost" && !lost {
				lost = true
				p.Lost = true
				progress(p)
				if err := sleep(ctx, 2500*time.Millisecond); err != nil {
					return err
				}
			}
			w.mu.Lock()
			plugged := w.state.Plugged
			w.mu.Unlock()
			for !plugged {
				if !commits {
					return &backend.Failure{Class: backend.FailRefused, Reason: backend.ReasonLost}
				}
				p.Lost = true
				progress(p)
				if err := sleep(ctx, 300*time.Millisecond); err != nil {
					return &backend.Failure{Class: backend.FailUnknown}
				}
				w.mu.Lock()
				plugged = w.state.Plugged
				w.mu.Unlock()
			}
			p.Lost = false
			progress(p)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-j.stop:
				if !commits {
					return &backend.Failure{Class: backend.FailStopped}
				}
			case <-time.After(tick):
			}
		}
	}
	switch op {
	case backend.OpInstall:
		end(backend.PluginInstalled, fault != "")
	case backend.OpRevert:
		end(backend.PluginNone, fault != "")
	default:
		end(w.State().Plugin, fault != "")
	}
	return nil
}

// cardReader is the world as a backend.CardReader.
type cardReader World

var errNoCard = errors.New("no card in the reader")

func (r *cardReader) Watch(ctx context.Context, fn func(bool, backend.CardKind)) {
	w := (*World)(r)
	w.mu.Lock()
	w.card = append(w.card, cardWatcher{ctx, fn})
	in, kind := w.present(), w.state.CardKind
	tell, unsure := w.onUnsure, w.unsure()
	w.mu.Unlock()
	fn(in, kind)
	if tell != nil {
		tell(unsure)
	}
}

func (r *cardReader) OnUnsure(fn func([]backend.UnsureCard)) {
	w := (*World)(r)
	w.mu.Lock()
	w.onUnsure = fn
	w.mu.Unlock()
}

func (r *cardReader) Choose(id string) error {
	w := (*World)(r)
	var err error
	w.update(func() func() {
		if len(w.unsure()) == 0 || id != "disk9" {
			err = errNoCard
			return nil
		}
		w.chosen = true
		return w.cardChanged()
	})
	return err
}

func (r *cardReader) CFexpress4() bool {
	w := (*World)(r)
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.present() && w.state.CFexpress4
}

func (r *cardReader) PartitionTable(ctx context.Context) (backend.PartitionTable, error) {
	w := (*World)(r)
	if err := sleep(ctx, 1500*time.Millisecond); err != nil {
		return "", err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	switch {
	case !w.state.CardIn:
		return "", errNoCard
	case w.state.Unreadable:
		return "", errors.New("could not read the file system")
	case w.state.TooLarge:
		return "", &backend.UnfitError{Why: "large", Err: errors.New("the card holds 4.1 TB: the camera starts from cards of 2 TiB (2.2 TB) at most")}
	case w.state.WrongFormat:
		return "", &backend.FormatError{Found: "NTFS", Err: errors.New("the card has no FAT32 or exFAT partition for the camera (it has NTFS)")}
	}
	return w.state.Table, nil
}

func (r *cardReader) AddMBR(ctx context.Context) error {
	w := (*World)(r)
	if err := sleep(ctx, 1700*time.Millisecond); err != nil {
		return err
	}
	var err error
	w.update(func() func() {
		if !w.state.CardIn {
			err = errNoCard
			return nil
		}
		w.state.Table = backend.TableMBR
		return nil
	})
	return err
}

func (r *cardReader) CopyOS(ctx context.Context, path string, progress func(int)) error {
	w := (*World)(r)
	for percent := 0; percent < 100; percent += 4 {
		progress(percent)
		if err := sleep(ctx, 100*time.Millisecond); err != nil {
			return err
		}
		w.mu.Lock()
		in := w.state.CardIn
		w.mu.Unlock()
		if !in {
			return errNoCard
		}
	}
	progress(100)
	return nil
}

func (r *cardReader) Unmount(ctx context.Context) error {
	return sleep(ctx, 1200*time.Millisecond)
}

// server is the world as a backend.Server.
type server World

func (s *server) DownloadOS(ctx context.Context, model string, progress func(int)) (string, error) {
	w := (*World)(s)
	outcome := func() string {
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.state.Download
	}
	// What the server's list says is known before anything is downloaded.
	switch first := outcome(); first {
	case "none", "app", "list":
		if err := sleep(ctx, 400*time.Millisecond); err != nil {
			return "", err
		}
		return "", downloads[first]
	}
	for percent := 0; percent < 100; percent += 5 {
		progress(percent)
		if err := sleep(ctx, 100*time.Millisecond); err != nil {
			return "", err
		}
		if now := outcome(); now == "offline" && percent >= 40 {
			return "", fmt.Errorf("%w: the simulated server stopped answering", downloads[now])
		}
	}
	progress(100)
	// A file that is not the one of the list is known once it is all here.
	if outcome() == "damaged" {
		return "", downloads["damaged"]
	}
	return placeholderOS(model)
}

// placeholderOS writes the file the simulated download "downloaded": a
// megabyte that says what it is, for the real card reader to copy.
func placeholderOS(model string) (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "ZFlashKit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "zflashcore-"+strings.ToLower(model)+"-SIMULATED.img")
	line := []byte("This is not ZFlashCore: the ZFlashKit simulator wrote this placeholder. It is safe to delete.\n")
	data := bytes.Repeat(line, 1<<20/len(line)+1)[:1<<20]
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func (s *server) LatestRelease(ctx context.Context) (backend.Release, error) {
	w := (*World)(s)
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.state.UpdateAvailable {
		return backend.Release{Version: w.version}, nil
	}
	return backend.Release{Version: after(w.version), Notes: simNotes}, nil
}

// simNotes are the release notes of the simulated server's newer version.
const simNotes = `### Added
- A simulated new version, to try the update with.
- Release notes come from the app's CHANGELOG.md, a section a version.

### Fixed
- Nothing: this version does not exist.`

// after is a version that comes after another: the one that raises its
// second number.
func after(version string) string {
	parts := strings.Split(version, ".")
	if len(parts) >= 2 {
		if minor, err := strconv.Atoi(parts[1]); err == nil {
			return parts[0] + "." + strconv.Itoa(minor+1) + ".0"
		}
	}
	return version + ".1"
}
