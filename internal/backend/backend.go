// Package backend declares what ZFlashKit needs from outside the app: the
// camera on USB, the memory card in a reader, and the ZFlashKit server.
//
// The app is written against these interfaces only. Until the USB protocol
// and the server exist, package sim implements all three; the real ones
// replace it in main.go without the rest of the app changing.
package backend

import (
	"context"
	"errors"

	"zflashkit/cameras"
)

// Models are the cameras ZFlashKit supports, in the order setup offers them:
// the folders of package cameras.
var Models = cameras.IDs()

// Op is a firmware operation.
type Op string

// The firmware operations.
const (
	OpPatch  Op = "patch"
	OpRevert Op = "revert"
	OpFlash  Op = "flash"
)

// Link is the state of the USB connection to the camera.
type Link string

// The states of the connection.
const (
	LinkDisconnected Link = "disconnected"
	LinkConnected    Link = "connected"
	// LinkRestarting is a camera that went away to restart, and reconnects
	// on its own.
	LinkRestarting Link = "restarting"
)

// CameraInfo is what a connected camera says about itself.
type CameraInfo struct {
	Model    string `json:"model"`
	Firmware string `json:"firmware"`
	// Battery is the charge, in percent.
	Battery int `json:"battery"`
	// Patched is whether a patch is applied to the firmware.
	Patched bool `json:"patched"`
	// WriteProtection is whether the camera blocks writes to its
	// bootloader region.
	WriteProtection bool `json:"writeProtection"`
}

// Stage is a step of a firmware job, in the order they run.
type Stage string

// The stages of a job.
const (
	StageBattery  Stage = "battery"
	StageChecksum Stage = "checksum"
	StageUpload   Stage = "upload"
	StageErase    Stage = "erase"
	StageWrite    Stage = "write"
	StageVerify   Stage = "verify"
)

// Stages lists the stages of a job in order.
var Stages = []Stage{StageBattery, StageChecksum, StageUpload, StageErase, StageWrite, StageVerify}

// Image is a firmware image or a patch file.
type Image struct {
	Name string `json:"name"`
	// Size is in bytes.
	Size int64 `json:"size"`
	// Path is where the file is on this computer, for a file the user
	// chose by hand; it is empty for an image of the catalog.
	Path string `json:"path,omitempty"`
}

// Progress is how far a job got.
type Progress struct {
	Stage   Stage
	Percent int
}

// ErrDisconnected is what Camera.Run returns when the camera went away
// before the job finished.
var ErrDisconnected = errors.New("camera disconnected")

// ErrNoCamera is returned by the camera's methods while none is connected.
var ErrNoCamera = errors.New("no camera connected")

// CameraEvents are the callbacks of Camera.Subscribe. They may be called
// from any goroutine.
type CameraEvents struct {
	// Changed is called when the link or what the camera reports changes.
	Changed func(Link, CameraInfo)
	// Log is called with each line ZFlashCore writes to its log.
	Log func(message string)
}

// Camera is a camera running ZFlashCore, reached over USB.
type Camera interface {
	// Subscribe registers the callbacks, and calls Changed with the
	// state of the moment.
	Subscribe(CameraEvents)
	// SetWriteProtection turns the bootloader's write protection on or
	// off. The setting is stored on the camera.
	SetWriteProtection(ctx context.Context, on bool) error
	// Run performs op with image and reports its progress. It returns
	// once the job is done, ErrDisconnected when the camera went away
	// before that.
	Run(ctx context.Context, op Op, image Image, progress func(Progress)) error
}

// CardKind is a type of memory card.
type CardKind string

// The cards the cameras take.
const (
	CardCFexpressB CardKind = "CFexpress Type B"
	CardSD         CardKind = "SD"
	// CardUnknown is a card whose reader does not say which it is.
	CardUnknown CardKind = ""
)

// DefaultCard is the card a camera model boots ZFlashCore from, as package
// cameras knows it: what a card of unknown kind is taken for.
func DefaultCard(model string) CardKind {
	if c, ok := cameras.Find(model); ok && c.Card.Kind == cameras.KindSD {
		return CardSD
	}
	return CardCFexpressB
}

// PartitionTable is the partition table of a card.
type PartitionTable string

// The partition tables. The cameras read cards with an MBR only.
const (
	TableMBR PartitionTable = "mbr"
	TableGPT PartitionTable = "gpt"
)

// FormatError is a card the cameras cannot use as it is, and which the
// app does not make usable: its owner has to format it, as FAT32 or exFAT.
// It is a card with another file system, with none, or with partitions
// among which the app would have to guess.
type FormatError struct {
	// Found is the file system the card has instead, as "NTFS", or ""
	// where the reader cannot tell or the file system is not the trouble.
	Found string
	// Err says what the reader found.
	Err error
}

func (e *FormatError) Error() string { return e.Err.Error() }
func (e *FormatError) Unwrap() error { return e.Err }

// ErrCanceled is what a CardReader's methods return when the user
// declined what the system asked them: its password, or its consent.
var ErrCanceled = errors.New("canceled by the user")

// CardReader is the memory card in a card reader of this computer. Its
// methods act on the card Watch reported last.
type CardReader interface {
	// Watch follows the card reader until ctx is done: it calls fn with
	// the state of the moment, then when a card is inserted or removed.
	// fn may be called from any goroutine, also before Watch returns.
	Watch(ctx context.Context, fn func(present bool, kind CardKind))
	// PartitionTable reads which partition table the card has. It fails
	// with a *FormatError for a card the camera could not use and its
	// owner has to format: one without a partition table, or without a
	// FAT32 or exFAT file system where the camera looks for it.
	PartitionTable(ctx context.Context) (PartitionTable, error)
	// AddMBR turns a card that has a GPT only into a card with an MBR,
	// keeping the card's files. It returns ErrCanceled when the user
	// does not let it, and a *FormatError for a card that turns out to
	// be one its owner has to format.
	AddMBR(ctx context.Context) error
	// CopyOS copies the ZFlashCore image at path to the card's file
	// system, under its own name.
	CopyOS(ctx context.Context, path string, progress func(percent int)) error
	// Unmount makes the card safe to remove. The card stays in the
	// reader, and Watch tells when it is taken out.
	Unmount(ctx context.Context) error
}

// Release is a version of the ZFlashKit app.
type Release struct {
	Version string `json:"version"`
	// URL is the page to download it from.
	URL string `json:"url"`
}

// Server is the ZFlashKit server.
type Server interface {
	// DownloadOS downloads the ZFlashCore image for a camera model and
	// returns where it saved it.
	DownloadOS(ctx context.Context, model string, progress func(percent int)) (path string, err error)
	// LatestRelease returns the newest version of the app.
	LatestRelease(ctx context.Context) (Release, error)
	// Images lists the firmware images an operation offers for a camera
	// model. Where this list comes from (the server, the app's own
	// files, or the backups ZFlashCore keeps) is not decided yet.
	Images(ctx context.Context, model string, op Op) ([]Image, error)
}
