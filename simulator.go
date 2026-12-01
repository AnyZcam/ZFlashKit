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

// RestartCamera makes the camera go away for a moment, as one that
// restarts does.
func (s *Simulator) RestartCamera() {
	if s.world != nil {
		s.world.Restart()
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

// SetDownloadFails makes the download of ZFlashCore fail, or succeed.
func (s *Simulator) SetDownloadFails(fails bool) {
	if s.world != nil {
		s.world.SetDownloadFails(fails)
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
		Height:            664,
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
