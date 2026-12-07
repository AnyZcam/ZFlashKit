package zfccam

import (
	"errors"
	"strings"

	"zflashkit/internal/backend"
	"zflashkit/internal/zfcli"
)

// unanswered returns the failure of a run in which zfc did not get to its
// commands: it could not be run, the camera was not there, or it did not
// answer. It returns nil for a run that has results.
func unanswered(run *zfcli.Run, err error) *backend.Failure {
	switch {
	case errors.Is(err, backend.ErrNoCamera):
		return &backend.Failure{Class: backend.FailNotStarted, Reason: backend.ReasonNoCamera}
	case err != nil:
		return &backend.Failure{Class: backend.FailInternal, Reason: backend.ReasonHelper, Text: err.Error()}
	case run == nil:
		return &backend.Failure{Class: backend.FailInternal, Text: "zfc was not run"}
	case len(run.Results) > 0:
		return nil
	}
	if e := run.Failure; e != nil {
		f := &backend.Failure{Class: backend.FailNotStarted, Text: e.Msg}
		switch e.Error {
		case "busy":
			f.Reason = backend.ReasonBusy
		case "no_hello":
			f.Reason = backend.ReasonSilent
		case "no_device", "open_failed", "link_lost":
			f.Reason = backend.ReasonNoCamera
		case "local_file", "local_io", "permission":
			f.Reason = backend.ReasonFile
		case "interrupted":
			// The user stopped the job before zfc had sent anything.
			f.Class = backend.FailStopped
		case "usage":
			// The arguments are the app's own.
			f.Class = backend.FailInternal
		default:
			if e.Exit == zfcli.ExitTimeout {
				f.Reason = backend.ReasonSilent
			}
		}
		return f
	}
	if run.Killed {
		return &backend.Failure{Class: backend.FailNotStarted, Reason: backend.ReasonSilent, Text: "zfc was ended after it did not answer in time"}
	}
	return &backend.Failure{Class: backend.FailInternal, Text: "zfc printed no result: " + strings.Join(run.Stray, " | ")}
}

// refusal returns the failure of a command the camera answered with
// anything but a yes, or that zfc itself turned down; nil for a command
// that was done. op says what the command was, for the reasons that depend
// on it. A command without an answer is not a refusal: see lost.
func refusal(r *zfcli.Result, op string) *backend.Failure {
	switch {
	case r == nil:
		return &backend.Failure{Class: backend.FailInternal, Text: "zfc printed no result for " + op}
	case r.OK():
		return nil
	}
	f := &backend.Failure{Class: backend.FailRefused, Text: said(r)}
	switch {
	case r.Exit == zfcli.ExitInterrupted:
		f.Class = backend.FailStopped
	case r.Error == "staging_failed" && r.Staging != nil:
		// The upload that goes before the command is what failed.
		if lost(r.Staging) {
			f.Reason = backend.ReasonLost
			return f
		}
		inner := refusal(r.Staging, "upload")
		if inner != nil {
			inner.Text = said(r.Staging)
			return inner
		}
	case r.Error == "verify_failed":
		// What came back from the camera is not what was sent.
		f.Reason = backend.ReasonDamaged
	case r.Error == "not_advertised":
		f.Reason = backend.ReasonUnavailable
	case !r.Answered():
		f.Reason = backend.ReasonLost
	case r.Result == zfcli.FinUnavailable:
		f.Reason = backend.ReasonUnavailable
		if strings.Contains(r.Text, "ERR card") {
			f.Reason = backend.ReasonCard
		}
	case r.Result == zfcli.FinBusy:
		f.Reason = backend.ReasonWorking
	case r.Result == zfcli.FinBadArgs:
		f.Reason = backend.ReasonFormat
	case r.Result == zfcli.FinCancelled:
		f.Class = backend.FailStopped
	case r.Result == zfcli.FinEngineError:
		f.Reason = reasonOf(r.DetailNumber(), op)
		// A plugin job that fails once the camera has begun to write has
		// left its firmware changed; what the camera then says of its
		// state settles it (see settle).
		if phase := r.PhaseNumber(); (op == "install" || op == "revert") && phase >= zfcli.PhaseArchive && phase != zfcli.PhaseTransfer {
			f.Class = backend.FailInterrupted
		}
	}
	return f
}

// reasonOf is why ZFlashCore failed a job, from the number it gives.
func reasonOf(detail int, op string) backend.Reason {
	switch detail {
	case zfcli.DetailIO:
		return backend.ReasonCardFile
	case zfcli.DetailFormat, zfcli.DetailOrder:
		return backend.ReasonFormat
	case zfcli.DetailTarget:
		return backend.ReasonTarget
	case zfcli.DetailFileHash:
		return backend.ReasonDamaged
	case zfcli.DetailPreimage, zfcli.DetailBase, zfcli.DetailResult:
		return backend.ReasonPreimage
	case zfcli.DetailState:
		switch op {
		case "revert":
			return backend.ReasonNothing
		case "upload":
			// A folder of the file's name is in the way on the card.
			return backend.ReasonCardFile
		}
		return backend.ReasonOccupied
	case zfcli.DetailSpace:
		return backend.ReasonSpace
	case zfcli.DetailVerify:
		return backend.ReasonVerify
	case zfcli.DetailUnavailable:
		return backend.ReasonUnavailable
	}
	return backend.ReasonOther
}

// lost reports whether a command went out and no answer came: the link
// broke, or zfc gave up waiting, or was ended.
func lost(r *zfcli.Result) bool {
	return r != nil && r.Sent && !r.Answered() && r.Exit != zfcli.ExitInterrupted
}

// said is what the camera and zfc said of a command that failed, in a
// line.
func said(r *zfcli.Result) string {
	var parts []string
	if lines := r.Lines(); len(lines) > 0 {
		// The camera's last words are the ones that say why.
		parts = append(parts, lines[len(lines)-1])
	}
	if r.Msg != "" {
		parts = append(parts, r.Msg)
	}
	if len(parts) == 0 {
		parts = append(parts, r.Result)
		if r.Error != "" {
			parts = append(parts, r.Error)
		}
	}
	return strings.Join(parts, "; ")
}
