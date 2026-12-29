// Package backend declares what ZFlashKit needs from outside the app: the
// camera on USB, the memory card in a reader, and the ZFlashKit server.
//
// The app is written against these interfaces only. The camera is reached
// through zfc (package zfccam) and the card reader through cardtool
// (package cardreader); package sim stands in for all three, the server
// included, which does not exist yet.
package backend

import (
	"context"
	"errors"

	"zflashkit/cameras"
	"zflashkit/internal/vers"
)

// Models are the cameras ZFlashKit supports, in the order setup offers them:
// the folders of package cameras.
var Models = cameras.IDs()

// Op is a firmware operation.
type Op string

// The firmware operations.
const (
	OpInstall Op = "install"
	OpRevert  Op = "revert"
	OpFlash   Op = "flash"
)

// Link is the state of the USB connection to the camera.
type Link string

// The states of the connection.
const (
	LinkDisconnected Link = "disconnected"
	// LinkFound is a camera that is on the cable and has not answered
	// yet, or does not: Trouble says why.
	LinkFound     Link = "found"
	LinkConnected Link = "connected"
)

// Trouble is why a camera that is on the cable is not connected.
type Trouble string

// The troubles of a camera that was found.
const (
	TroubleNone Trouble = ""
	// TroubleBusy is a camera whose port another program holds.
	TroubleBusy Trouble = "busy"
	// TroubleSilent is a camera that does not answer.
	TroubleSilent Trouble = "silent"
	// TroubleHelper is an app whose own program to talk to the camera is
	// missing, or is not one it can use.
	TroubleHelper Trouble = "helper"
)

// PluginState is where the camera stands with plugins.
type PluginState string

// The states of the camera's plugin.
const (
	// PluginNone is a camera on its own firmware.
	PluginNone PluginState = "none"
	// PluginInstalled is a camera with a plugin installed.
	PluginInstalled PluginState = "installed"
	// PluginInterrupted is a camera whose plugin was being installed, or
	// reverted, when the job stopped: it must be recovered before its own
	// firmware is started.
	PluginInterrupted PluginState = "interrupted"
	// PluginUnavailable is a camera that cannot tell, install or revert a
	// plugin: the storage it keeps the original firmware in is not usable.
	PluginUnavailable PluginState = "unavailable"
)

// Plugin is the plugin the camera has, or has none of. A plugin is a set of
// changes to the camera's firmware, which the camera can take back.
type Plugin struct {
	State PluginState `json:"state"`
	// Name is the file name of the plugin, as the camera kept it.
	Name string `json:"name"`
	// Revertable is whether the camera can take the plugin back.
	Revertable bool `json:"revertable"`
	// Degraded is whether one of the two copies of the camera's record of
	// the plugin is lost.
	Degraded bool `json:"degraded"`
	// Units is how many units of flash the plugin changes, and Done how
	// many of them an interrupted job had written; Units is zero where
	// the camera does not say.
	Units int `json:"units"`
	Done  int `json:"done"`
	// AppliedAt is when it was applied, in seconds since 1970, or zero
	// where the camera's clock did not say.
	AppliedAt int64 `json:"appliedAt"`
	// Detail is what the camera says of a state that is not PluginNone or
	// PluginInstalled, in its own words, for the log and a bug report.
	Detail string `json:"detail"`
}

// Core is the ZFlashCore a camera runs.
type Core struct {
	// Version is its version, as "0.2.0", or "" for a build without one.
	Version string `json:"version"`
	// Date is the day it was built, as "2026-12-03".
	Date string `json:"date"`
	// ID tells builds of the same version apart.
	ID string `json:"id"`
	// Dev is a development build.
	Dev bool `json:"dev"`
	// Fit is whether this ZFlashCore and the app are made for each other,
	// and Wants the versions of ZFlashCore the app works with, as "0.2".
	Fit   Fit    `json:"fit"`
	Wants string `json:"wants"`
}

// Fit is whether a camera's ZFlashCore and the app are made for each other.
// They are when the first two numbers of their versions are the same: those
// of ZFlashCore, and those of the program the app talks to it with.
type Fit string

// The ways a ZFlashCore fits the app.
const (
	// FitUnknown is a ZFlashCore without a version to go by: a development
	// build. The app works with it as it finds it.
	FitUnknown Fit = ""
	FitOK      Fit = "ok"
	// FitOld is a ZFlashCore from before the app's: the memory card needs
	// the newer one.
	FitOld Fit = "old"
	// FitNew is a ZFlashCore from after the app's: the app needs an update.
	FitNew Fit = "new"
)

// Line is the first two numbers of a version, as "0.2" of "0.2.1", or ""
// for a version that has not two.
func Line(version string) string { return vers.Line(version) }

// FitOf says how a ZFlashCore of a version fits a program that talks to
// it of another: the two fit when they are of the same line.
func FitOf(core, client string) Fit {
	a, b, ok1 := vers.Pair(core)
	c, d, ok2 := vers.Pair(client)
	switch {
	case !ok1 || !ok2:
		return FitUnknown
	case a == c && b == d:
		return FitOK
	case a < c || a == c && b < d:
		return FitOld
	}
	return FitNew
}

// Policy is what a ZFlashCore build lets itself write.
type Policy string

// The policies.
const (
	PolicyUnknown Policy = ""
	// PolicyAll is both regions: the main firmware and the NAND one.
	PolicyAll Policy = "all"
	// PolicyMain is the main firmware only.
	PolicyMain Policy = "main"
	// PolicyNone is a build that writes nothing: one for a camera or a
	// firmware it is not qualified for.
	PolicyNone Policy = "none"
)

// Stage is a step of a firmware job.
type Stage string

// The stages of a job.
const (
	// StageUpload is the file going to the memory card in the camera.
	StageUpload Stage = "upload"
	// StageCheck is the camera checking the file against its firmware,
	// without writing.
	StageCheck Stage = "check"
	// StageBackup is the camera keeping what the plugin replaces.
	StageBackup Stage = "backup"
	StageWrite  Stage = "write"
	StageVerify Stage = "verify"
	// StageCleanup is the camera discarding what it kept: after a revert,
	// and after a flash, which leaves nothing a kept original is about.
	StageCleanup Stage = "cleanup"
)

// Stages lists the stages of an operation, in the order they run. A flash
// has no verify stage of its own: it reads each unit back while it writes,
// and the camera calls that part of writing (the worker's verify).
func Stages(op Op) []Stage {
	switch op {
	case OpInstall:
		return []Stage{StageUpload, StageCheck, StageBackup, StageWrite, StageVerify}
	case OpRevert:
		return []Stage{StageCheck, StageWrite, StageVerify, StageCleanup}
	case OpFlash:
		return []Stage{StageUpload, StageCheck, StageWrite, StageCleanup}
	}
	return nil
}

// Job is a job that runs on the camera and that this app does not hold:
// one it found running, or one whose connection it lost.
type Job struct {
	// Op is the operation, or "" for a job that is none of the three.
	Op    Op    `json:"op"`
	Stage Stage `json:"stage"`
	// Done and Total count its units; Total is zero where the camera
	// does not know yet.
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// CameraInfo is the camera on USB: whether it is there, and what it says
// about itself. Beside Link and Trouble, it is what the camera said last,
// which stays while the camera is away.
type CameraInfo struct {
	Link    Link    `json:"link"`
	Trouble Trouble `json:"trouble"`
	// Model is the camera as ZFlashCore names it. It is a name of
	// ZFlashCore's own, and package cameras knows which camera it is.
	Model string `json:"model"`
	// Firmware is the version of the camera's own firmware, as "1.10",
	// or "" where the camera did not say.
	Firmware string `json:"firmware"`
	Core     Core   `json:"core"`
	// CardReady is whether the memory card in the camera can take files.
	CardReady bool   `json:"cardReady"`
	Plugin    Plugin `json:"plugin"`
	Policy    Policy `json:"policy"`
	// CanFlash is whether this ZFlashCore writes whole firmware images.
	CanFlash bool `json:"canFlash"`
	// Busy is a job that runs on the camera and is not this app's own, or
	// nil.
	Busy *Job `json:"busy"`
}

// CardFile is a file on the memory card in the camera.
type CardFile struct {
	Name string `json:"name"`
	// Size is in bytes.
	Size int64 `json:"size"`
}

// Region is one of the two regions of a camera's firmware.
type Region string

// The regions.
const (
	// RegionMain is the main firmware, in NOR flash: what ZFlashCore
	// calls EG.
	RegionMain Region = "main"
	// RegionNAND is the firmware in NAND flash: what ZFlashCore calls LI.
	RegionNAND Region = "nand"
)

// Leg is how far one region of a job is that writes both.
type Leg struct {
	Region Region `json:"region"`
	// Done and Total count its units; Total is zero while not known.
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
	// Active is whether the job is working on it now.
	Active bool `json:"active"`
}

// Progress is how far a job got.
type Progress struct {
	Stage Stage
	// Done and Total count the stage's work; Total is zero while the
	// camera does not know it. Bytes is whether they count bytes of a
	// file, and not units of flash.
	Done  int64
	Total int64
	Bytes bool
	// Legs are the two regions of a flash that writes both.
	Legs []Leg
	// Committed is a job the camera goes on with whatever happens to the
	// cable: from here on it cannot be stopped.
	Committed bool
	// Lost is a job whose connection was lost, and which is followed, or
	// waited for, from outside.
	Lost bool
}

// FailureClass is the kind of a job's failure: what it left the camera in,
// which decides what the user is offered next.
type FailureClass string

// The classes of failure.
const (
	// FailNotStarted is a job of which nothing reached the camera.
	FailNotStarted FailureClass = "not-started"
	// FailRefused is a job the camera turned down, or that ended, before
	// anything was written to its firmware.
	FailRefused FailureClass = "refused"
	// FailInterrupted is a write that did not complete: the camera has
	// to be recovered.
	FailInterrupted FailureClass = "interrupted"
	// FailUnknown is a job whose end the app could not learn.
	FailUnknown FailureClass = "unknown"
	// FailStopped is a job the user stopped.
	FailStopped FailureClass = "stopped"
	// FailInternal is the app's own fault.
	FailInternal FailureClass = "internal"
)

// Reason is why a job failed, as far as the app can put it in words.
type Reason string

// The reasons.
const (
	ReasonOther Reason = ""
	// Before anything was sent.
	ReasonNoCamera Reason = "no-camera"
	ReasonBusy     Reason = "busy"   // another program holds the port
	ReasonSilent   Reason = "silent" // the camera does not answer
	ReasonFile     Reason = "file"   // the file on this computer cannot be read
	ReasonHelper   Reason = "helper"
	// What the camera says of a file or of itself.
	ReasonCard        Reason = "card"        // no usable memory card in the camera
	ReasonCardFile    Reason = "card-file"   // the file is not on the card, or cannot be read there
	ReasonFormat      Reason = "format"      // not a plugin file this ZFlashCore reads
	ReasonTarget      Reason = "target"      // for another camera or firmware
	ReasonDamaged     Reason = "damaged"     // the file is not what its checksum says
	ReasonPreimage    Reason = "preimage"    // the firmware is not what the plugin expects
	ReasonOccupied    Reason = "occupied"    // a plugin is installed already
	ReasonNothing     Reason = "nothing"     // no plugin to revert
	ReasonSpace       Reason = "space"       // no room to keep the original
	ReasonVerify      Reason = "verify"      // what was written did not read back
	ReasonUnavailable Reason = "unavailable" // not in this ZFlashCore, or its storage is not usable
	ReasonImage       Reason = "image"       // not a firmware image the camera can write
	ReasonWorking     Reason = "working"     // the camera is at another job
	// ReasonLost is a connection lost before the camera began to write.
	ReasonLost Reason = "lost"
)

// Failure is the error of a job that did not complete.
type Failure struct {
	Class  FailureClass
	Reason Reason
	// Text is what the camera, or the program that talks to it, said, for
	// the log and a bug report.
	Text string
}

func (f *Failure) Error() string {
	s := string(f.Class)
	if f.Reason != "" {
		s += " (" + string(f.Reason) + ")"
	}
	if f.Text != "" {
		s += ": " + f.Text
	}
	return s
}

// PluginSource is the plugin file of an install: one on this computer,
// which goes to the camera's card first, or one that is on the card already.
type PluginSource struct {
	// Path is where the file is on this computer, or "".
	Path string
	// CardName is the name of a file on the camera's card, for a source
	// without a Path.
	CardName string
}

// FlashImages are the firmware images of a flash, as files of this
// computer: either, or both.
type FlashImages struct {
	Main string
	NAND string
}

// ErrNoCamera is returned by the camera's methods while none is connected.
var ErrNoCamera = errors.New("no camera connected")

// ErrBusy is returned by the camera's methods while it runs a job.
var ErrBusy = errors.New("the camera is running a job")

// ErrTooLate is what Camera.Stop returns once the camera has committed to
// the job.
var ErrTooLate = errors.New("the camera cannot stop the job any more")

// CameraEvents are the callbacks of Camera.Subscribe. They may be called
// from any goroutine.
type CameraEvents struct {
	// Changed is called when the link or what the camera reports changes.
	Changed func(CameraInfo)
	// Log is called with each line ZFlashCore wrote.
	Log func(message string)
	// Note is called with what the backend itself has to say; warn marks
	// what went wrong.
	Note func(message string, warn bool)
}

// Camera is a camera running ZFlashCore, reached over USB.
//
// A job is one call: Install, Revert and Flash return once the job has
// ended and the camera's state has been read again, nil for a job that was
// done and a *Failure for any other. A job whose connection is lost is
// followed until the camera says how it ended; ctx ends the wait.
type Camera interface {
	// Subscribe registers the callbacks, and calls Changed with the
	// state of the moment.
	Subscribe(CameraEvents)
	// Info returns the state of the moment.
	Info() CameraInfo
	// Refresh reads the camera again.
	Refresh(ctx context.Context) error
	// Files lists the plugin files on the memory card in the camera.
	Files(ctx context.Context) ([]CardFile, error)
	// Install has the camera check a plugin against its firmware, then
	// install it.
	Install(ctx context.Context, plugin PluginSource, progress func(Progress)) error
	// Revert has the camera take its plugin back. It is also what brings
	// a camera with an interrupted job back to its own firmware.
	Revert(ctx context.Context, progress func(Progress)) error
	// Flash writes whole firmware images to the camera.
	Flash(ctx context.Context, images FlashImages, progress func(Progress)) error
	// Stop asks the job that runs to stop. It returns ErrTooLate once the
	// camera has committed to it.
	Stop() error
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

// UnfitError is a card the camera cannot start ZFlashCore from, whatever
// the app does to its partition table.
type UnfitError struct {
	// Why is "large" for a card larger than 2 TiB, "sector" for one with
	// sectors larger than 2048 bytes, and "format" for a FAT32 file
	// system laid out as the camera does not read it, which formatting
	// the card in the camera mends.
	Why string
	// Err says what the reader found.
	Err error
}

func (e *UnfitError) Error() string { return e.Err.Error() }
func (e *UnfitError) Unwrap() error { return e.Err }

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
	// system, as the one file there that a camera starts from.
	CopyOS(ctx context.Context, path string, progress func(percent int)) error
	// Unmount makes the card safe to remove. The card stays in the
	// reader, and Watch tells when it is taken out.
	Unmount(ctx context.Context) error
}

// UnsureCard is a disk that may be the memory card or may be a drive: a
// fixed disk outside this computer, which is how some CFexpress readers
// show their card. The app takes it for the card only when the user
// chooses it.
type UnsureCard struct {
	ID string `json:"id"`
	// Name is what the disk calls itself, with its size.
	Name string `json:"name"`
}

// CardLink is a CardReader that may tell what the card's own PCI Express
// link can do, as a reader on Thunderbolt or USB4 shows it.
type CardLink interface {
	// CFexpress4 reports whether the card in the reader says it runs at
	// PCI Express 4.0 or faster, as CFexpress 4.0 cards do: the camera
	// may not start from it. It is false where the reader does not show
	// it.
	CFexpress4() bool
}

// CardChooser is a CardReader that may find such disks.
type CardChooser interface {
	// OnUnsure has fn told of the disks that may be the card, while the
	// reader is watched: at the first look of a watch, then each time
	// they change. It is called before Watch.
	OnUnsure(fn func([]UnsureCard))
	// Choose takes one of them for the card, as the user said it is:
	// Watch then tells it as a card that was inserted.
	Choose(id string) error
}

// Release is a version of the ZFlashKit app.
type Release struct {
	Version string `json:"version"`
	// URL is the page to download it from.
	URL string `json:"url"`
	// Notes are what the version brings, in Markdown, where the server
	// says.
	Notes string `json:"notes"`
}

// Server is the ZFlashKit server.
type Server interface {
	// DownloadOS downloads the ZFlashCore image for a camera model, or
	// finds the copy it kept, and returns where it is: a file that is
	// what the server's list says it is, under the name it gets on the
	// memory card. Its error is one of the ones below where it can tell.
	DownloadOS(ctx context.Context, model string, progress func(percent int)) (path string, err error)
	// LatestRelease returns the newest version of the app.
	LatestRelease(ctx context.Context) (Release, error)
}

// Why a ZFlashCore image could not be had from the server.
var (
	// ErrOffline is a server that cannot be reached, with nothing kept
	// from before to go by.
	ErrOffline = errors.New("the ZFlashKit server cannot be reached")
	// ErrNoBuild is a camera the server has no ZFlashCore for.
	ErrNoBuild = errors.New("the server has no ZFlashCore for this camera")
	// ErrAppOld is a camera whose ZFlashCore builds are all from after
	// this app: they go with a newer one.
	ErrAppOld = errors.New("the ZFlashCore builds for this camera need a newer ZFlashKit")
	// ErrDamaged is a download that is not the file the server's list
	// describes.
	ErrDamaged = errors.New("the download is not the file the server lists")
	// ErrUntrusted is a list of builds that is not signed by a key the
	// app carries.
	ErrUntrusted = errors.New("the server's list of ZFlashCore builds is not one this app trusts")
)
