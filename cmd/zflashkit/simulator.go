package main

import (
	"runtime"
	"sync"

	"github.com/egoist/mygo"

	"zflashkit/internal/backend"
	"zflashkit/internal/backend/sim"
	"zflashkit/internal/cardreader"
)

// SimulatorChanged is sent when a control of the simulator changes.
var SimulatorChanged = mygo.NewEvent[sim.State]("simulator")

// Simulator controls the simulated camera, card reader and server from
// its own window, while the real ones are not built. In an app with the
// real ones it does nothing.
type Simulator struct {
	world *sim.World // nil with the real backends
	// realCamera is whether the camera on this computer's USB can be
	// reached: the program that talks to it is there.
	realCamera bool
	// realServer is whether the app knows where the real server is.
	realServer bool
	// locked reports whether a job runs: the camera is not swapped then.
	locked func() bool

	mu   sync.Mutex
	win  *mygo.Window
	main *mygo.Window
}

// Enabled reports whether the app runs on the simulator.
func (s *Simulator) Enabled() bool { return s.world != nil }

// State returns the controls as they are set.
func (s *Simulator) State() sim.State {
	if s.world == nil {
		return sim.State{}
	}
	return s.world.State()
}

// SetPlugged plugs the camera in, or pulls its cable.
func (s *Simulator) SetPlugged(plugged bool) {
	if s.world != nil {
		s.world.SetPlugged(plugged)
	}
}

// RealCameraSupported reports whether the camera on this computer's USB
// can take the place of the simulated one.
func (s *Simulator) RealCameraSupported() bool { return s.realCamera }

// SetRealCamera hands the camera to the one on this computer's USB, or
// back to the simulated one. It does nothing while a job runs.
func (s *Simulator) SetRealCamera(real bool) {
	if s.world != nil && !(s.locked != nil && s.locked()) {
		s.world.SetRealCamera(real && s.realCamera)
	}
}

// SetPlugin puts the simulated camera in a state of its plugin: "none",
// "installed", "interrupted" or "unavailable".
func (s *Simulator) SetPlugin(state backend.PluginState) {
	if s.world != nil {
		s.world.SetPlugin(state)
	}
}

// SetCore gives the simulated camera a ZFlashCore that fits the app ("ok"),
// one from before the app's ("old") or one from after it ("new").
func (s *Simulator) SetCore(fit backend.Fit) {
	if s.world != nil {
		s.world.SetCore(fit)
	}
}

// SetFault chooses what goes wrong in the simulated camera's next job: ""
// for nothing, "refused", "interrupted" or "lost".
func (s *Simulator) SetFault(fault string) {
	if s.world != nil {
		s.world.SetFault(fault)
	}
}

// SetCardIn inserts the card into the reader, or removes it.
func (s *Simulator) SetCardIn(in bool) {
	if s.world != nil {
		s.world.SetCardIn(in)
	}
}

// SetCardKind chooses the card that is inserted.
func (s *Simulator) SetCardKind(kind backend.CardKind) {
	if s.world != nil {
		s.world.SetCardKind(kind)
	}
}

// SetTable chooses the partition table of the card.
func (s *Simulator) SetTable(table backend.PartitionTable) {
	if s.world != nil {
		s.world.SetTable(table)
	}
}

// SetUnreadable makes the card's file system unreadable, or readable.
func (s *Simulator) SetUnreadable(unreadable bool) {
	if s.world != nil {
		s.world.SetUnreadable(unreadable)
	}
}

// SetTooLarge makes the card one larger than 2 TB, which the camera cannot
// start from, or one that is not.
func (s *Simulator) SetTooLarge(large bool) {
	if s.world != nil {
		s.world.SetTooLarge(large)
	}
}

// SetCFexpress4 makes the card one that says it is a CFexpress 4.0 card, or
// one that does not.
func (s *Simulator) SetCFexpress4(on bool) {
	if s.world != nil {
		s.world.SetCFexpress4(on)
	}
}

// SetFixed makes the reader show the card as a fixed disk, as some
// CFexpress readers do, or as a card.
func (s *Simulator) SetFixed(fixed bool) {
	if s.world != nil {
		s.world.SetFixed(fixed)
	}
}

// SetWrongFormat makes the card one that is not formatted as FAT32 or
// exFAT, which its owner has to format, or one that is.
func (s *Simulator) SetWrongFormat(wrong bool) {
	if s.world != nil {
		s.world.SetWrongFormat(wrong)
	}
}

// RealCardSupported reports whether this computer's own card reader can
// take the memory card step: on macOS and Windows.
func (s *Simulator) RealCardSupported() bool { return cardreader.Supported() }

// SetRealCard hands the memory card step to this computer's card reader,
// which then acts on the card that is in it, or back to the simulated one.
func (s *Simulator) SetRealCard(real bool) {
	if s.world != nil {
		s.world.SetRealCard(real && cardreader.Supported())
	}
}

// SetDownload chooses how the download of ZFlashCore goes: "" for well,
// or the way it fails: "offline", "damaged", "none", "app" or "list".
func (s *Simulator) SetDownload(outcome string) {
	if s.world != nil {
		s.world.SetDownload(outcome)
	}
}

// RealServerSupported reports whether the app can ask the real server:
// whether it knows where one is.
func (s *Simulator) RealServerSupported() bool { return s.realServer }

// SetRealServer hands the server's part (the list of ZFlashCore builds,
// their download, the newest version of the app) to the real server, or
// back to the simulated one.
func (s *Simulator) SetRealServer(real bool) {
	if s.world != nil {
		s.world.SetRealServer(real && s.realServer)
	}
}

// SetUpdateAvailable makes the server offer a newer version of the app, or
// none.
func (s *Simulator) SetUpdateAvailable(available bool) {
	if s.world != nil {
		s.world.SetUpdateAvailable(available)
	}
}

// show opens the simulator's window beside the main window, or brings it
// to the front. It runs on the main thread.
func (s *Simulator) show() {
	if s.world == nil {
		return
	}
	s.mu.Lock()
	win, main := s.win, s.main
	s.mu.Unlock()
	if win != nil && !win.IsDestroyed() {
		win.Show()
		win.Focus()
		return
	}
	opts := mygo.WindowOptions{
		Title:             "Simulator",
		URL:               "/?view=simulator",
		Width:             320,
		Height:            820,
		UseContentSize:    true,
		DisableResize:     true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		Parent:            main,
		BackgroundColor:   "light-dark(#EFEFF1, #2A2A2D)",
		Page:              pageOptions,
	}
	if runtime.GOOS == "windows" {
		// Windows gives the window its menu bar, and wider letters.
		opts.Height += 56
	}
	if main != nil && !main.IsDestroyed() {
		// Beside the main window, where there is room on its right.
		b := main.Bounds()
		opts.X, opts.Y = b.X+b.Width+16, b.Y+40
	}
	win = mygo.NewWindow(opts)
	s.mu.Lock()
	s.win = win
	s.mu.Unlock()
}
