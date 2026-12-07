package zfcli

import (
	"encoding/json"
	"strconv"
	"strings"
)

// The states of the patch archive, as status view 0 names them.
const (
	ArchiveUnknown  = "unknown"
	ArchiveEmpty    = "empty"
	ArchivePresent  = "present"
	ArchiveDegraded = "degraded"
	ArchiveLegacy   = "legacy"
	ArchiveOrphan   = "orphan"
)

// The phases of a patch transaction that the camera keeps across restarts.
const (
	PhaseUnobserved = "unobserved"
	PhaseIntent     = "INTENT"
	PhasePrepared   = "PREPARED"
	PhaseActive     = "ACTIVE"
	PhaseReverting  = "REVERTING"
	PhaseCleaning   = "CLEANUP"
)

// MountReady is the state of the camera's private storage in which patches
// can be installed and reverted.
const MountReady = "READY"

// CardMounted is the state of the memory card in the camera in which files
// can be put on it.
const CardMounted = "mounted"

// flag is a yes or no that zfc prints as true or false in some records and
// as 1 or 0 in others.
type flag bool

func (f *flag) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	*f = s == "true" || (s != "false" && s != "0" && s != "null" && s != `""`)
	return nil
}

// Hello is the data of the hello command: what the camera said in the
// handshake.
type Hello struct {
	Version int  `json:"version"`
	Dev     flag `json:"dev"`
	// Model is the camera as its ZFlashCore names it: the model's own name,
	// as "ZR", or the one its released builds carry, as "M1".
	Model string `json:"model"`
	Build string `json:"build"`
	// Ops are the operations this ZFlashCore has, as "0x15".
	Ops []string `json:"ops"`
	// Profile is what zfc knows of that model, or nil for a model that is
	// not in its table.
	Profile *Profile `json:"profile"`
}

// Profile is a camera model of zfc's table of the models it is made for.
type Profile struct {
	// Canonical is the model's own name, as "ZR", whichever name the
	// camera gave.
	Canonical string `json:"canonical"`
}

// Name is the camera model: its own name where zfc knows the model, and
// what the camera said otherwise.
func (h Hello) Name() string {
	if h.Profile != nil && h.Profile.Canonical != "" {
		return h.Profile.Canonical
	}
	return h.Model
}

// View is the number of the status view a result carries, or -1 for a
// result that carries none.
func (r *Result) View() int {
	var d struct {
		View *int `json:"view"`
	}
	if !r.decode(&d) || d.View == nil {
		return -1
	}
	return *d.View
}

// Hello reads the data of a hello result.
func (r *Result) Hello() (Hello, bool) {
	var h Hello
	return h, r.decode(&h)
}

// Has reports whether this ZFlashCore has the operation of that number.
func (h Hello) Has(op byte) bool {
	want := "0x" + strconv.FormatUint(uint64(op)|0x100, 16)[1:]
	for _, have := range h.Ops {
		if strings.EqualFold(have, want) {
			return true
		}
	}
	return false
}

// The numbers of the operations the app asks for.
const (
	OpUpload   = 0x13
	OpCheck    = 0x14
	OpInstall  = 0x15
	OpRevert   = 0x16
	OpFlash    = 0x17
	OpPush     = 0x25
	OpCardHash = 0x26
	OpActivate = 0x29
)

// Build is status view 4, which a bare `ver` returns: which ZFlashCore
// this is.
type Build struct {
	Model       string `json:"model"`
	ProfileName string `json:"profile_name"`
	GitShort    string `json:"git_short"`
	InputsShort string `json:"inputs_short"`
	BuildUTC    string `json:"build_utc"`
	Dirty       bool   `json:"dirty"`
	// DevExtract is a development build, which has more operations than
	// the ones that are released.
	DevExtract bool `json:"dev_extract"`
	// Release, Product, Version and BuildDate are those of a released
	// build, as "ZFlashCore", "0.1.0" and "2026-11-30".
	Release   bool   `json:"release"`
	Product   string `json:"product"`
	Version   string `json:"version"`
	BuildDate string `json:"build_date"`
}

// Build reads the data of a ver result.
func (r *Result) Build() (Build, bool) {
	var b Build
	return b, r.View() == 4 && r.decode(&b)
}

// Status is status view 0: what the camera does now, and where its patch
// transaction stands.
type Status struct {
	// Operation is the operation of the job that runs or ran last, as
	// "0x15".
	Operation string `json:"operation"`
	// Activity is what the worker does: "idle" when no job runs.
	Activity string `json:"activity_name"`
	// JobSerial numbers the job, for cancel; zero when there was none.
	JobSerial uint32 `json:"job_serial"`
	// Detached is a job whose connection went away, and which goes on.
	Detached        bool `json:"detached"`
	CancelRequested bool `json:"cancel_requested"`
	// Archive is the state of the patch archive: see the Archive constants.
	Archive string `json:"archive_name"`
	// Phase is the phase of the patch transaction: see the Phase constants.
	Phase string `json:"durable_phase_name"`
	// JobResult is how the job that ran last ended: "success", "failed",
	// "cancelled", "recovery_required", or "unknown_or_running".
	JobResult string `json:"result_name"`
	// Error is the reason of a job that failed, as a Result's Detail.
	Error     int32  `json:"error"`
	Done      uint32 `json:"done"`
	Total     uint32 `json:"total"`
	StepDone  uint32 `json:"step_done"`
	StepTotal uint32 `json:"step_total"`
	// Mount is the state of the camera's private storage: MountReady, or
	// why it cannot be used.
	Mount       string `json:"mount_state_name"`
	MountReason int    `json:"mount_reason"`
}

// Busy reports whether a job runs on the camera.
func (s Status) Busy() bool { return s.Activity != "" && s.Activity != ActivityIdle }

// Status reads the data of a `status 0` result.
func (r *Result) Status() (Status, bool) {
	var s Status
	return s, r.View() == 0 && r.decode(&s) && s.Activity != ""
}

// StatusOf reads status view 0 where zfc gives it outside a result's own
// data: in what it saw after a failure.
func StatusOf(data json.RawMessage) (Status, bool) {
	var s Status
	return s, len(data) > 0 && json.Unmarshal(data, &s) == nil && s.Activity != ""
}

// Transaction is status view 1: the patch transaction the camera keeps.
type Transaction struct {
	U64 []uint64 `json:"u64"`
	U32 []uint32 `json:"u32"`
	U8  []int    `json:"u8"`
	// Name is the card file name of the installed patch.
	Name string `json:"name"`
}

// Transaction reads the data of a `status 1` result.
func (r *Result) Transaction() (Transaction, bool) {
	var t Transaction
	return t, r.View() == 1 && r.decode(&t) && len(t.U32) >= 14 && len(t.U8) >= 8 && len(t.U64) >= 3
}

// Units returns how many units of the transaction are written for good,
// and how many it touches; total is zero when the camera does not know.
func (t Transaction) Units() (done, total uint32) {
	done, total = t.U32[1], t.U32[2]
	if total == Unknown {
		total = 0
	}
	return done, total
}

// Torn reports whether a unit was being written when the transaction
// stopped: the mark of a write that power or a cancel cut short.
func (t Transaction) Torn() bool { return t.U32[9] != Unknown }

// Degraded reports whether only one of the two copies of the transaction's
// record is good.
func (t Transaction) Degraded() bool { return t.U8[6] == 1 }

// AppliedUnix is when the patch was applied, in seconds since 1970, or zero
// where the camera's clock did not say.
func (t Transaction) AppliedUnix() int64 { return int64(t.U64[2]) }

// Boot is status view 2: what the camera found when it started.
type Boot struct {
	// Card is the state of the memory card in the camera: CardMounted,
	// or why it cannot be used.
	Card string `json:"card_status_name"`
	// Firmware is the camera's own firmware, as "Ver.01.10.00".
	Firmware  string `json:"firmware"`
	KnownMask int    `json:"known_mask"`
	// StaleMask has bit 0 set once flash was written in this session:
	// Firmware is then what the camera started with.
	StaleMask int `json:"stale_mask"`
}

// Boot reads the data of a `status 2` result.
func (r *Result) Boot() (Boot, bool) {
	var b Boot
	return b, r.View() == 2 && r.decode(&b)
}

// FirmwareKnown reports whether Firmware was read, and FirmwareStale
// whether flash was written since.
func (b Boot) FirmwareKnown() bool { return b.KnownMask&1 != 0 && b.Firmware != "" }
func (b Boot) FirmwareStale() bool { return b.StaleMask&1 != 0 }

// LegView is a region of status view 3.
type LegView struct {
	State      string `json:"state_name"`
	Phase      string `json:"phase_name"`
	UnitsDone  uint32 `json:"units_done"`
	UnitsTotal uint32 `json:"units_total"`
	StepDone   uint32 `json:"step_done"`
	StepTotal  uint32 `json:"step_total"`
	Failures   uint32 `json:"failures"`
}

// Legs is status view 3: the two regions of the job that runs.
type Legs struct {
	// Kind is the job, as "plugin_apply" or "file_both".
	Kind   string  `json:"kind_name"`
	Mode   string  `json:"mode_name"`
	Active bool    `json:"active"`
	LI     LegView `json:"li"`
	EG     LegView `json:"eg"`
}

// Legs reads the data of a `status 3` result.
func (r *Result) Legs() (Legs, bool) {
	var l Legs
	return l, r.View() == 3 && r.decode(&l) && l.Kind != ""
}

// Leg is the region as a progress record gives it.
func (l LegView) Leg() *Leg {
	return &Leg{State: l.State, UnitsDone: l.UnitsDone, UnitsTotal: l.UnitsTotal, Phase: l.Phase,
		StepDone: l.StepDone, StepTotal: l.StepTotal, Failures: l.Failures}
}

// Upload is the data of an upload result.
type Upload struct {
	SHA256 string `json:"sha256"`
	// Name is the name the file has on the card.
	Name string `json:"name"`
}

// Upload reads the data of an upload result that was done.
func (r *Result) Upload() (Upload, bool) {
	var u Upload
	return u, r.OK() && r.decode(&u) && u.Name != ""
}

// CardHash is the data of a card-hash result.
type CardHash struct {
	ByteCount uint32 `json:"byte_count"`
	CRC32     string `json:"crc32"`
}

// CardHash reads the data of a card-hash result.
func (r *Result) CardHash() (CardHash, bool) {
	var h CardHash
	return h, r.decode(&h) && h.CRC32 != ""
}

// Cancelled reports whether the camera said it stopped the job, in the
// result of a command that was interrupted.
func (r *Result) Cancelled() bool {
	var d struct {
		Cancelled bool `json:"cancelled"`
	}
	return r.decode(&d) && d.Cancelled || r != nil && r.Result == FinCancelled
}
