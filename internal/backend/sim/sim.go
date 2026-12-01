// Package sim stands in for the camera, the card reader and the server
// while the USB protocol and the server are not built: a made-up world
// that the Simulator window of the app controls, with the timings of the
// design prototype.
package sim

import (
	"bytes"
	"context"
	"errors"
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
	// Plugged is whether the camera is on USB.
	Plugged bool `json:"plugged"`
	// Restarting is whether the camera is away to restart.
	Restarting bool `json:"restarting"`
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
	// DownloadFails makes the download of ZFlashCore fail halfway.
	DownloadFails bool `json:"downloadFails"`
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
	restart  *time.Timer
	version  string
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
		},
		info: backend.CameraInfo{Firmware: "C2.00", Battery: 78, WriteProtection: true},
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

// link is the camera's connection, with the lock held.
func (w *World) link() backend.Link {
	switch {
	case w.state.Restarting:
		return backend.LinkRestarting
	case w.state.Plugged:
		return backend.LinkConnected
	}
	return backend.LinkDisconnected
}

// cameraChanged returns a function that tells the camera's subscribers its
// state of the moment, with the lock held.
func (w *World) cameraChanged(logs ...string) func() {
	link, info := w.link(), w.info
	subs := append([]backend.CameraEvents{}, w.camera...)
	return func() {
		for _, s := range subs {
			if s.Changed != nil {
				s.Changed(link, info)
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
		if w.state.Plugged == plugged && !w.state.Restarting {
			return nil
		}
		if w.restart != nil {
			w.restart.Stop()
		}
		w.state.Plugged, w.state.Restarting = plugged, false
		if !plugged {
			return w.cameraChanged()
		}
		if w.model == "" {
			w.model = backend.Models[0]
		}
		w.info.Model = w.model
		return w.cameraChanged(w.ready())
	})
}

// ready is what ZFlashCore logs once it is up, with the lock held.
func (w *World) ready() string {
	return "ready, firmware " + w.info.Firmware + ", battery " + strconv.Itoa(w.info.Battery) + "%"
}

// Restart makes a plugged camera go away for a moment, as one that
// restarts does.
func (w *World) Restart() {
	w.update(func() func() {
		if !w.state.Plugged || w.state.Restarting {
			return nil
		}
		w.state.Restarting = true
		w.restart = time.AfterFunc(2400*time.Millisecond, func() {
			w.update(func() func() {
				if !w.state.Restarting {
					return nil
				}
				w.state.Restarting = false
				return w.cameraChanged(w.ready())
			})
		})
		return w.cameraChanged()
	})
}

// SetCardIn inserts the card into the reader, or removes it.
func (w *World) SetCardIn(in bool) {
	w.update(func() func() {
		if w.state.CardIn == in {
			return nil
		}
		w.state.CardIn = in
		return w.cardChanged()
	})
}

// cardChanged returns a function that tells the reader's watchers, with
// the lock held.
func (w *World) cardChanged() func() {
	in, kind := w.state.CardIn, w.state.CardKind
	watchers := w.watchers()
	return func() {
		for _, fn := range watchers {
			fn(in, kind)
		}
	}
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
	kind := w.state.CardKind
	watchers := w.watchers()
	return func() {
		for _, fn := range watchers {
			fn(false, kind)
			fn(true, kind)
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

// SetDownloadFails makes the download of ZFlashCore fail, or succeed.
func (w *World) SetDownloadFails(fails bool) {
	w.update(func() func() {
		w.state.DownloadFails = fails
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

func (c *camera) Subscribe(events backend.CameraEvents) {
	w := (*World)(c)
	w.mu.Lock()
	w.camera = append(w.camera, events)
	link, info := w.link(), w.info
	w.mu.Unlock()
	if events.Changed != nil {
		events.Changed(link, info)
	}
}

func (c *camera) SetWriteProtection(ctx context.Context, on bool) error {
	w := (*World)(c)
	w.mu.Lock()
	if w.link() != backend.LinkConnected {
		w.mu.Unlock()
		return backend.ErrNoCamera
	}
	w.info.WriteProtection = on
	after := w.cameraChanged()
	w.mu.Unlock()
	after()
	return nil
}

// The share of a job at which each stage starts, in percent, and how much
// each tick adds.
var (
	stageStarts = []int{0, 6, 14, 30, 42, 86}
	tickSteps   = []int{2, 1, 3, 2, 1, 2}
)

func (c *camera) Run(ctx context.Context, op backend.Op, image backend.Image, progress func(backend.Progress)) error {
	w := (*World)(c)
	percent := 0
	for tick := 1; ; tick++ {
		w.mu.Lock()
		connected := w.link() == backend.LinkConnected
		w.mu.Unlock()
		if !connected {
			return backend.ErrDisconnected
		}
		stage := backend.Stages[0]
		for i, start := range stageStarts {
			if percent >= start {
				stage = backend.Stages[i]
			}
		}
		progress(backend.Progress{Stage: stage, Percent: percent})
		if percent >= 100 {
			break
		}
		if err := sleep(ctx, 90*time.Millisecond); err != nil {
			return err
		}
		percent = min(100, percent+tickSteps[tick%len(tickSteps)])
	}
	w.mu.Lock()
	switch op {
	case backend.OpPatch:
		w.info.Patched = true
	case backend.OpRevert:
		w.info.Patched = false
	}
	after := w.cameraChanged()
	w.mu.Unlock()
	after()
	return nil
}

// cardReader is the world as a backend.CardReader.
type cardReader World

var errNoCard = errors.New("no card in the reader")

func (r *cardReader) Watch(ctx context.Context, fn func(bool, backend.CardKind)) {
	w := (*World)(r)
	w.mu.Lock()
	w.card = append(w.card, cardWatcher{ctx, fn})
	in, kind := w.state.CardIn, w.state.CardKind
	w.mu.Unlock()
	fn(in, kind)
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
	for percent := 0; percent < 100; percent += 5 {
		progress(percent)
		if err := sleep(ctx, 100*time.Millisecond); err != nil {
			return "", err
		}
		w.mu.Lock()
		fails := w.state.DownloadFails
		w.mu.Unlock()
		if fails && percent >= 40 {
			return "", errors.New("the server did not answer")
		}
	}
	progress(100)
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
	return backend.Release{Version: "0.2.0"}, nil
}

func (s *server) Images(ctx context.Context, model string, op backend.Op) ([]backend.Image, error) {
	m := strings.ToLower(model)
	const kb, mb = 1 << 10, 1 << 20
	switch op {
	case backend.OpPatch:
		return []backend.Image{
			{Name: m + "_c2.01_hotfix.bin", Size: 412 * kb},
			{Name: m + "_c2.01_patch.bin", Size: 11 * mb / 10},
			{Name: m + "_c2.10_rc1_patch.bin", Size: 14 * mb / 10},
		}, nil
	case backend.OpRevert:
		return []backend.Image{
			{Name: "backup_c2.00.bin", Size: 8 * mb},
			{Name: "backup_c1.90.bin", Size: 78 * mb / 10},
			{Name: "factory_c1.00.bin", Size: 72 * mb / 10},
		}, nil
	case backend.OpFlash:
		return []backend.Image{
			{Name: m + "_c2.10_full.bin", Size: 82 * mb / 10},
			{Name: m + "_c2.01_full.bin", Size: 81 * mb / 10},
			{Name: m + "_c2.00_full.bin", Size: 8 * mb},
		}, nil
	}
	return nil, errors.New("unknown operation " + string(op))
}
