package zfcli

import (
	"encoding/json"
	"strings"
)

// The exit codes of zfc: the class of what happened.
const (
	ExitOK          = 0   // done, or a local answer
	ExitDevice      = 1   // the camera refused or failed, or its answer did not verify
	ExitUsage       = 2   // the arguments, a local file, or a permission
	ExitTransport   = 3   // the link was lost, or the answer never came
	ExitTimeout     = 4   // the port is in use, the camera does not answer, or a wait ran out
	ExitConsent     = 5   // the camera asked for a confirmation, which zfc declines
	ExitInterrupted = 130 // zfc was asked to stop
)

// The answers of the camera zfc reports in Result.Result, and the ones zfc
// gives itself.
const (
	FinOK          = "OK"
	FinBadArgs     = "BAD_ARGS"
	FinUnsupported = "UNSUPPORTED"
	FinBusy        = "BUSY"
	FinEngineError = "ENGINE_ERROR"
	FinCancelled   = "CANCELLED"
	FinStale       = "STALE"
	FinUnavailable = "UNAVAILABLE"
	FinNone        = "NO_FIN"   // the request went out and no answer came
	FinNotSent     = "NOT_SENT" // nothing went out
)

// The activities of the camera's worker, as status view 0 and the progress
// records name them.
const (
	ActivityIdle      = "idle"
	ActivityDiscovery = "discovery"
	ActivityMount     = "mount"
	ActivityPlanCheck = "plan_check"
	ActivityConsent   = "await_consent"
	ActivityRecheck   = "recheck"
	ActivityArchive   = "archive_root_io"
	ActivityTarget    = "target_io"
	ActivityVerify    = "verify"
	ActivityTransfer  = "transfer"
	ActivityCleanup   = "cleanup"
	ActivityStopping  = "stopping"
)

// The numbers of the activities a Result's Phase gives.
const (
	PhasePlanCheck = 3
	PhaseArchive   = 6
	PhaseTarget    = 7
	PhaseVerify    = 8
	PhaseTransfer  = 9
	PhaseCleanup   = 10
)

// The reasons ZFlashCore gives for a patch job that failed: Result.Detail.
const (
	DetailOK          = 0
	DetailIO          = 1  // a file, the card, or flash could not be read or written
	DetailFormat      = 2  // not a patch file this ZFlashCore reads
	DetailTarget      = 3  // for another vendor, model or firmware
	DetailOrder       = 4  // records out of order
	DetailFileHash    = 5  // the file is not what its hash says
	DetailPreimage    = 6  // the firmware is not what the patch expects
	DetailBase        = 8  // the region is not what the patch expects
	DetailResult      = 9  // the result is not what the patch says
	DetailState       = 10 // the archive is occupied (install) or empty (revert)
	DetailSpace       = 11 // no room for the archive
	DetailConfirm     = 12
	DetailVerify      = 13 // what was written did not read back
	DetailUnavailable = 14 // not in this build
	DetailCancelled   = 15
)

// Unknown is a counter the camera has not bounded yet: a total of this
// many means "not known".
const Unknown = 0xFFFFFFFF

// Result is the record zfc prints on standard output for a command.
type Result struct {
	// Op is the command, as "install" or "flash both".
	Op     string `json:"op"`
	Opcode string `json:"opcode"`
	ID     uint16 `json:"id"`
	// Result is the camera's answer, or zfc's own NO_FIN or NOT_SENT.
	Result string `json:"result"`
	// Code, Phase, Detail and Job are the numbers of the camera's answer;
	// they are nil without one.
	Code   *uint8  `json:"code"`
	Phase  *uint8  `json:"phase"`
	Detail *int32  `json:"detail"`
	Job    *uint32 `json:"job"`
	// Exit is the exit code this command stands for.
	Exit  int    `json:"exit"`
	Error string `json:"error"`
	Stage string `json:"stage"`
	Msg   string `json:"msg"`
	// Sent is whether anything may have reached the camera.
	Sent bool `json:"sent"`
	// InDoubt is a command that changes the camera and ended without an
	// answer: it must not be run again blindly.
	InDoubt       bool  `json:"in_doubt"`
	RetrySafe     *bool `json:"retry_safe"`
	WindowAborted bool  `json:"window_aborted"`
	// Text is what ZFlashCore wrote, its lines ending in CR LF.
	Text string `json:"text"`
	// Data is what zfc decoded, by the command: see the To methods.
	Data   json.RawMessage `json:"data"`
	Stream *Stream         `json:"stream"`
	// Staging is the upload that --upload ran first.
	Staging   *Result    `json:"staging"`
	Output    string     `json:"output"`
	Partial   string     `json:"partial"`
	Recovered *Recovered `json:"recovered"`
}

// Stream is what a transfer moved.
type Stream struct {
	Dir       string `json:"dir"`
	Announced uint64 `json:"announced"`
	Bytes     int64  `json:"bytes"`
	CRC32     string `json:"crc32"`
	End       string `json:"end"`
}

// Recovered is what zfc saw when it connected again after a failure.
type Recovered struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	Msg   string `json:"msg"`
	// Status is status view 0 of the camera, read after the failure.
	Status json.RawMessage `json:"status"`
	// MatchesRequest is whether that status is about the command that
	// failed; JobResult is then how its job ended, as "success".
	MatchesRequest bool   `json:"matches_request"`
	JobResult      string `json:"job_result"`
}

// OK reports whether the command was done.
func (r *Result) OK() bool { return r != nil && r.Exit == ExitOK && r.Result == FinOK }

// Answered reports whether the camera answered the command, whatever it
// answered.
func (r *Result) Answered() bool { return r != nil && r.Code != nil }

// PhaseNumber is the activity the camera's worker was in when it answered,
// or -1.
func (r *Result) PhaseNumber() int {
	if r == nil || r.Phase == nil {
		return -1
	}
	return int(*r.Phase)
}

// DetailNumber is the reason of a failed patch job, or -1.
func (r *Result) DetailNumber() int {
	if r == nil || r.Detail == nil {
		return -1
	}
	return int(*r.Detail)
}

// Lines returns what ZFlashCore wrote, a line each, without the empty ones.
func (r *Result) Lines() []string {
	if r == nil {
		return nil
	}
	return Lines(r.Text)
}

// Lines splits device text into its lines, without the empty ones.
func Lines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimRight(line, "\r \t"); strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// decode reads Data into v. It reports false for a result without data.
func (r *Result) decode(v any) bool {
	return r != nil && len(r.Data) > 0 && json.Unmarshal(r.Data, v) == nil
}

// Event is a record zfc prints on standard error other than progress: the
// handshake, a note, or why it could not start a command.
type Event struct {
	// T is the kind: "hello", "error", "note", "exit", "cancel_requested",
	// "control_reject", "challenge" or "debug".
	T string `json:"t"`

	// Of "hello": what the camera said of itself.
	Model string `json:"model"`
	Build string `json:"build"`

	// Of "error": a failure before any command ran. Nothing is on
	// standard output then.
	Exit      int    `json:"exit"`
	Error     string `json:"error"`
	Stage     string `json:"stage"`
	Op        string `json:"op"`
	Msg       string `json:"msg"`
	RetrySafe bool   `json:"retry_safe"`
	// NotSent are the commands that were not run ("error" and "exit").
	NotSent []string `json:"not_sent"`

	// Of "note".
	Reason string `json:"reason"`

	// Of "cancel_requested": the job the camera was asked to stop.
	Job uint32 `json:"job"`
}

// Leg is one of the two regions of a job that writes both: the NAND one
// (li) or the NOR one (eg).
type Leg struct {
	// State is "idle", "running", "done", "error" or "cancelled".
	State      string `json:"state"`
	UnitsDone  uint32 `json:"units_done"`
	UnitsTotal uint32 `json:"units_total"`
	// Phase is what the leg does, as "erase", "program" or "verify".
	Phase     string `json:"phase"`
	StepDone  uint32 `json:"step_done"`
	StepTotal uint32 `json:"step_total"`
	Failures  uint32 `json:"failures"`
}

// Progress is a progress record of standard error.
type Progress struct {
	ID uint16 `json:"id"`
	Op string `json:"op"`
	// Src is where the numbers come from: "state" or "ep0" for the
	// camera's own, "host" for what zfc counted itself.
	Src       string `json:"src"`
	HostBytes int64  `json:"host_bytes"`
	// Activity is what the camera's worker does, or "" in a record that
	// has zfc's own count only.
	Activity string `json:"activity"`
	Unit     string `json:"unit"`
	// Done and Total count units, StepDone and StepTotal what is within
	// one; a total of Unknown is not known yet. They are nil in a record
	// without the camera's numbers.
	Done      *uint32 `json:"done"`
	Total     *uint32 `json:"total"`
	StepDone  *uint32 `json:"step_done"`
	StepTotal *uint32 `json:"step_total"`
	// Mode, LI and EG are there for a job that reports its two regions.
	Mode string `json:"mode"`
	LI   *Leg   `json:"li"`
	EG   *Leg   `json:"eg"`
	// Announced is the size of a transfer, in bytes.
	Announced *uint64 `json:"announced"`
	// Ms is how long the command has run.
	Ms int64 `json:"ms"`
}
