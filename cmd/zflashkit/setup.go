package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"zflashkit/internal/backend"
)

// CardStep is where the check of the card's partition table is.
type CardStep string

// The steps of the partition table check.
const (
	CardWait    CardStep = "wait"    // no card yet
	CardReading CardStep = "reading" // reading the table
	CardMBR     CardStep = "mbr"     // it has an MBR: ready
	CardGPT     CardStep = "gpt"     // a GPT only: an MBR must be added
	CardAdding  CardStep = "adding"  // adding the MBR
	CardAdded   CardStep = "added"   // MBR added: ready
	CardFormat  CardStep = "format"  // not FAT32 or exFAT: the user has to format it
	CardUnfit   CardStep = "unfit"   // the camera cannot start from it: Unfit says why
	CardError   CardStep = "error"   // the card cannot be read
)

// CopyStep is where the copy of ZFlashCore to the card is.
type CopyStep string

// The steps of the copy.
const (
	CopyIdle           CopyStep = "idle"
	CopyDownloading    CopyStep = "dl"
	CopyDownloadFailed CopyStep = "dlfail"
	CopyRunning        CopyStep = "run"
	CopyDone           CopyStep = "done"
)

// UnmountStep is where the safe removal of the card is.
type UnmountStep string

// The steps of the safe removal.
const (
	UnmountIdle UnmountStep = "idle"
	UnmountRun  UnmountStep = "run"
	UnmountDone UnmountStep = "done"
)

// CardState is the memory card step of setup.
type CardState struct {
	// Present is whether a card is in the reader.
	Present bool             `json:"present"`
	Kind    backend.CardKind `json:"kind"`
	// Name is what the reader calls the card, with its size, or "" for a
	// reader that does not say.
	Name string   `json:"name"`
	Card CardStep `json:"card"`
	// Found is the file system of a card that has to be formatted (Card
	// is CardFormat), as "NTFS", or "" where the reader cannot tell.
	Found string `json:"found"`
	// Unfit is why the camera cannot start from the card (Card is
	// CardUnfit): "large", "sector" or "format", as backend.UnfitError
	// says.
	Unfit string `json:"unfit"`
	// CFexpress4 is a card that says it is a CFexpress 4.0 one, which
	// the camera may not start from: the page warns of it, and the steps
	// go on.
	CFexpress4 bool     `json:"cfexpress4"`
	Copy       CopyStep `json:"copy"`
	// Reason is why the download of ZFlashCore failed (Copy is
	// CopyDownloadFailed): "offline", "none", "app", "damaged", "list",
	// or "" where the app cannot tell.
	Reason string `json:"reason"`
	// Percent is how far the download or the copy is.
	Percent int         `json:"percent"`
	Unmount UnmountStep `json:"unmount"`
	// Unsure are the disks that may be the card or a drive, which the
	// user is asked to choose from while no card is found.
	Unsure []backend.UnsureCard `json:"unsure"`
}

// CardChanged is sent as the memory card step of setup advances.
var CardChanged = mygo.NewEvent[CardState]("card")

// Setup prepares a camera for ZFlashKit: the model the user chose, and the
// memory card that carries ZFlashCore to it.
type Setup struct {
	server backend.Server
	log    *Log
	// onModel hears the model the user chose.
	onModel func(model string)

	// mu guards what follows. The pages are told a state with it held, so
	// that they hear the states in the order they were.
	mu     sync.Mutex
	reader backend.CardReader
	model  string
	state  CardState
	// stopWatch ends the watch of the card reader: setup watches it from
	// Scan until the card it prepared is taken out, or until Cancel.
	stopWatch context.CancelFunc
	// watch numbers the watches, so that an ended one is not heard.
	watch int
	// heard is whether this watch told the state of the reader yet.
	heard bool
	// cancel ends the work on the card that is in the reader.
	cancel context.CancelFunc
}

func newSetup(reader backend.CardReader, server backend.Server, log *Log, onModel func(string)) *Setup {
	return &Setup{
		reader: reader, server: server, log: log, onModel: onModel,
		state: CardState{Kind: backend.CardCFexpressB, Card: CardWait, Copy: CopyIdle, Unmount: UnmountIdle, Unsure: []backend.UnsureCard{}},
	}
}

// setReader gives setup another card reader, and starts the memory card
// step over with it when setup is at that step.
func (s *Setup) setReader(reader backend.CardReader) {
	s.mu.Lock()
	same := s.reader == reader
	s.reader = reader
	watching := s.stopWatch != nil
	s.mu.Unlock()
	if watching && !same {
		s.Scan()
	}
}

// Model returns the camera model chosen in setup, or "".
func (s *Setup) Model() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.model
}

// SelectModel chooses the camera to set up.
func (s *Setup) SelectModel(model string) {
	if !slices.Contains(backend.Models, model) {
		return
	}
	s.mu.Lock()
	s.model = model
	s.mu.Unlock()
	if s.onModel != nil {
		s.onModel(model)
	}
	s.log.app("setup: camera model " + model)
}

// State returns the memory card step as it is now.
func (s *Setup) State() CardState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// set changes the state on behalf of the work ctx belongs to, and tells
// the pages. It reports false, and changes nothing, once that work was
// canceled: the card left, or setup started over.
func (s *Setup) set(ctx context.Context, change func(*CardState)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	change(&s.state)
	CardChanged.Broadcast(s.state)
	return true
}

// begin cancels the work on the card and returns the context of new work,
// with the lock held.
func (s *Setup) begin() context.Context {
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	return ctx
}

// reset puts the steps back to where they are without a card, with the
// lock held.
func (s *Setup) reset() {
	s.state.Name, s.state.Found, s.state.Unfit, s.state.CFexpress4 = "", "", "", false
	s.state.Card, s.state.Copy, s.state.Percent, s.state.Unmount = CardWait, CopyIdle, 0, UnmountIdle
}

// Scan starts the memory card step, or starts it over: it waits for a
// card, checks its partition table, copies ZFlashCore to it and unmounts
// it.
func (s *Setup) Scan() {
	s.mu.Lock()
	// The work on the card ends before the watch does: a reader lets go
	// of the card when its watch ends, and work that still ran then
	// could take hold of it again.
	s.begin()
	if s.stopWatch != nil {
		s.stopWatch()
	}
	ctx, stop := context.WithCancel(context.Background())
	s.stopWatch = stop
	s.watch++
	watch, reader := s.watch, s.reader
	s.heard = false
	s.state.Present = false
	s.state.Unsure = []backend.UnsureCard{}
	s.reset()
	CardChanged.Broadcast(s.state)
	s.mu.Unlock()
	if chooser, ok := reader.(backend.CardChooser); ok {
		chooser.OnUnsure(func(list []backend.UnsureCard) { s.unsureChanged(watch, list) })
	}
	// The reader tells the state of the moment first: a card that is in
	// it already is read at once.
	reader.Watch(ctx, func(present bool, kind backend.CardKind) { s.cardChanged(watch, present, kind) })
}

// unsureChanged hears of the disks that may be the card or a drive.
func (s *Setup) unsureChanged(watch int, list []backend.UnsureCard) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if watch != s.watch || s.stopWatch == nil {
		return // a watch that ended
	}
	if list == nil {
		list = []backend.UnsureCard{}
	}
	if slices.Equal(list, s.state.Unsure) {
		return
	}
	s.state.Unsure = list
	for _, c := range list {
		s.log.dim("setup: " + c.Name + " may be the memory card, or a drive: the user is asked")
	}
	CardChanged.Broadcast(s.state)
}

// ChooseCard takes a disk that may be the card or a drive for the card, as
// the user said it is the card.
func (s *Setup) ChooseCard(id string) error {
	s.mu.Lock()
	chooser, ok := s.reader.(backend.CardChooser)
	name := ""
	for _, c := range s.state.Unsure {
		if c.ID == id {
			name = c.Name
		}
	}
	watching := s.stopWatch != nil
	s.mu.Unlock()
	if !ok || !watching || name == "" {
		return errors.New("that disk is not one that may be the card")
	}
	s.log.app("setup: the user chose " + name + " as the memory card")
	return chooser.Choose(id)
}

// Cancel leaves the memory card step: the app stops looking at cards.
func (s *Setup) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The work first, then the watch, as in Scan.
	if s.cancel != nil {
		s.cancel()
	}
	s.endWatch()
}

// endWatch stops watching the card reader, with the lock held.
func (s *Setup) endWatch() {
	if s.stopWatch != nil {
		s.stopWatch()
		s.stopWatch = nil
	}
	s.watch++
}

// cardChanged hears a card going into the reader or leaving it.
func (s *Setup) cardChanged(watch int, present bool, kind backend.CardKind) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if watch != s.watch || s.stopWatch == nil {
		return // a watch that ended
	}
	first := !s.heard
	s.heard = true
	if kind == backend.CardUnknown {
		// The reader does not say: the card the camera takes.
		kind = backend.DefaultCard(s.model)
	}

	// Once the card is unmounted, all that is left is for it to be taken
	// out. That ends the step: the reader is left alone from then on, and
	// a card that goes into it is not prepared a second time.
	if s.state.Unmount == UnmountDone {
		if present {
			return
		}
		s.state.Present = false
		s.endWatch()
		s.log.app("card removed from reader")
		CardChanged.Broadcast(s.state)
		return
	}

	was := s.state.Present
	s.state.Present, s.state.Kind = present, kind
	switch {
	case present == was:
		if first && !present {
			s.log.dim("setup: waiting for a memory card")
		}
	case present:
		// readCard tells the pages, with the card's table being read.
		go s.readCard(s.begin(), s.reader)
		return
	default:
		// The card left before it was unmounted: the step starts over
		// with the next card.
		written := s.state.Card == CardAdding || s.state.Copy == CopyRunning || s.state.Copy == CopyDone
		s.begin()
		s.reset()
		if written {
			s.log.warn("card removed from reader before it was unmounted")
		} else {
			s.log.app("card removed from reader")
		}
	}
	CardChanged.Broadcast(s.state)
}

// readCard checks the partition table of the card that was inserted.
func (s *Setup) readCard(ctx context.Context, reader backend.CardReader) {
	// What the reader calls the card, where it says: the user sees which
	// of their disks the app is about to write to.
	name := ""
	if named, ok := reader.(interface{ Describe() string }); ok {
		name = named.Describe()
	}
	// What the card says of itself, where its reader shows it.
	cfexpress4 := false
	if link, ok := reader.(backend.CardLink); ok {
		cfexpress4 = link.CFexpress4()
	}
	var kind backend.CardKind
	if !s.set(ctx, func(st *CardState) {
		st.Name, st.Found, st.Unfit, st.CFexpress4 = name, "", "", cfexpress4
		st.Card, st.Copy, st.Percent, st.Unmount = CardReading, CopyIdle, 0, UnmountIdle
		kind = st.Kind
	}) {
		return
	}
	detected := "card detected: " + strings.ToLower(string(kind))
	if name != "" {
		detected += " (" + name + ")"
	}
	s.log.ok(detected)
	if cfexpress4 {
		s.log.warn("card: it says it runs at PCI Express 4.0, as CFexpress 4.0 cards do: the camera may not start from it")
	}

	table, err := reader.PartitionTable(ctx)
	switch {
	case ctx.Err() != nil:
		return
	case err != nil:
		s.failed(ctx, "card: ", err)
	case table == backend.TableMBR:
		if s.set(ctx, func(st *CardState) { st.Card = CardMBR }) {
			s.log.ok("partition table: mbr")
			s.copyOS(ctx, reader, "")
		}
	default:
		if s.set(ctx, func(st *CardState) { st.Card = CardGPT }) {
			s.log.warn("partition table: gpt only, mbr needed")
		}
	}
}

// failed shows that the card cannot be used. A card that is not formatted
// as the cameras read them is for the user to format, which the page asks
// them to; any other trouble is the card that could not be read.
func (s *Setup) failed(ctx context.Context, what string, err error) {
	var format *backend.FormatError
	var unfit *backend.UnfitError
	if errors.As(err, &unfit) {
		if s.set(ctx, func(st *CardState) { st.Card, st.Unfit = CardUnfit, unfit.Why }) {
			s.log.warn(what + err.Error() + ": the camera cannot start from this card")
		}
		return
	}
	if errors.As(err, &format) {
		if s.set(ctx, func(st *CardState) { st.Card, st.Found = CardFormat, format.Found }) {
			s.log.warn(what + err.Error() + ": it has to be formatted as FAT32 or exFAT")
		}
		return
	}
	if s.set(ctx, func(st *CardState) { st.Card = CardError }) {
		s.log.warn(what + err.Error())
	}
}

// AddMBR adds an MBR to a card that has a GPT only, then goes on with the
// copy.
func (s *Setup) AddMBR() {
	s.mu.Lock()
	if s.state.Card != CardGPT || s.stopWatch == nil {
		s.mu.Unlock()
		return
	}
	ctx, reader := s.begin(), s.reader
	s.state.Card = CardAdding
	CardChanged.Broadcast(s.state)
	s.mu.Unlock()
	s.log.app("converting card to mbr")

	go func() {
		err := reader.AddMBR(ctx)
		switch {
		case ctx.Err() != nil:
		case errors.Is(err, backend.ErrCanceled):
			// The user did not let it: the card is as it was.
			if s.set(ctx, func(st *CardState) { st.Card = CardGPT }) {
				s.log.app("the conversion to mbr was canceled")
			}
		case err != nil:
			s.failed(ctx, "card: could not convert to mbr: ", err)
		default:
			if s.set(ctx, func(st *CardState) { st.Card = CardAdded }) {
				s.log.ok("card converted to mbr")
				s.copyOS(ctx, reader, "")
			}
		}
	}()
}

// copyOS puts ZFlashCore on the card and unmounts it. local is the user's
// own copy of ZFlashCore; without one it is downloaded first.
func (s *Setup) copyOS(ctx context.Context, reader backend.CardReader, local string) {
	progress := func(percent int) {
		s.set(ctx, func(st *CardState) { st.Percent = percent })
	}
	path := local
	if path == "" {
		if !s.set(ctx, func(st *CardState) { st.Copy, st.Reason, st.Percent = CopyDownloading, "", 0 }) {
			return
		}
		s.log.app("downloading zflashcore")
		var err error
		path, err = s.server.DownloadOS(ctx, s.Model(), progress)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if s.set(ctx, func(st *CardState) { st.Copy, st.Reason = CopyDownloadFailed, downloadReason(err) }) {
				s.log.warn("zflashcore download failed: " + err.Error())
			}
			return
		}
		s.log.ok("zflashcore downloaded")
	}

	if !s.set(ctx, func(st *CardState) { st.Copy, st.Percent = CopyRunning, 0 }) {
		return
	}
	s.log.app("copying zflashcore to card")
	if err := reader.CopyOS(ctx, path, progress); err != nil {
		if ctx.Err() != nil {
			return
		}
		// The user is about to take the card out: it is unmounted for
		// that, as far as it lets itself be.
		unmountErr := s.unmount(ctx, reader)
		if s.set(ctx, func(st *CardState) {
			st.Card = CardError
			if unmountErr == nil {
				// Nothing of the copy is left on a card that was
				// unmounted: taking it out is no trouble.
				st.Copy, st.Percent = CopyIdle, 0
			}
		}) {
			s.log.warn("card: could not copy zflashcore: " + err.Error())
			if unmountErr != nil {
				s.log.warn("card: could not unmount: " + unmountErr.Error())
			}
		}
		return
	}
	if !s.set(ctx, func(st *CardState) { st.Copy, st.Percent = CopyDone, 100 }) {
		return
	}
	s.log.ok("zflashcore copied to card")

	if !s.set(ctx, func(st *CardState) { st.Unmount = UnmountRun }) {
		return
	}
	s.log.app("unmounting card")
	if err := s.unmount(ctx, reader); err != nil {
		if s.set(ctx, func(st *CardState) { st.Card = CardError }) {
			s.log.warn("card: could not unmount: " + err.Error())
		}
		return
	}
	if s.set(ctx, func(st *CardState) { st.Unmount = UnmountDone }) {
		s.log.ok("card safely unmounted")
	}
}

// unmount makes the card safe to remove. A card that something else on the
// computer is reading just then (an indexer, a virus scanner) is tried
// again a few times.
func (s *Setup) unmount(ctx context.Context, reader backend.CardReader) error {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(1500 * time.Millisecond):
			}
		}
		if err = reader.Unmount(ctx); err == nil || ctx.Err() != nil {
			return err
		}
	}
	return err
}

// writing reports whether the memory card is being changed: a restart of
// the app would cut that short.
func (s *Setup) writing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Card == CardAdding || s.state.Copy == CopyRunning || s.state.Unmount == UnmountRun
}

// downloadReason is why the download of ZFlashCore failed, as the pages
// tell it apart.
func downloadReason(err error) string {
	switch {
	case errors.Is(err, backend.ErrOffline):
		return "offline"
	case errors.Is(err, backend.ErrNoBuild):
		return "none"
	case errors.Is(err, backend.ErrAppOld):
		return "app"
	case errors.Is(err, backend.ErrDamaged):
		return "damaged"
	case errors.Is(err, backend.ErrUntrusted):
		return "list"
	}
	return ""
}

// RetryDownload downloads ZFlashCore again after a download that failed.
func (s *Setup) RetryDownload() { s.retryDownload() }

// retryDownload downloads ZFlashCore again after a download that failed.
func (s *Setup) retryDownload() {
	s.mu.Lock()
	if s.state.Copy != CopyDownloadFailed || s.stopWatch == nil {
		s.mu.Unlock()
		return
	}
	ctx, reader := s.begin(), s.reader
	s.mu.Unlock()
	go s.copyOS(ctx, reader, "")
}

// ChooseOS asks the user for their own copy of ZFlashCore, after a
// download that failed, and copies it to the card. It reports whether they
// chose a file.
func (s *Setup) ChooseOS(ctx context.Context) (bool, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: mygo.CallerWindow(ctx)})
	if err != nil || len(paths) == 0 {
		return false, err
	}
	s.mu.Lock()
	if s.state.Copy != CopyDownloadFailed || s.stopWatch == nil {
		s.mu.Unlock()
		return false, nil
	}
	work, reader := s.begin(), s.reader
	s.mu.Unlock()
	s.log.app("using local zflashcore: " + filepath.Base(paths[0]))
	go s.copyOS(work, reader, paths[0])
	return true, nil
}
