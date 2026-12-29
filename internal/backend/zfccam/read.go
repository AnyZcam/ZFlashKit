package zfccam

import (
	"fmt"
	"strings"

	"zflashkit/internal/backend"
	"zflashkit/internal/zfcli"
)

// read puts the answers of the refresh into the app's words. It returns
// what is wrong with them when they are not those of a camera.
func read(run *zfcli.Run) (backend.CameraInfo, string) {
	var info backend.CameraInfo
	hello, ok := run.Result("hello").Hello()
	if !ok {
		return info, "zfc did not report the camera's handshake"
	}
	var (
		build      zfcli.Build
		status     zfcli.Status
		tx         zfcli.Transaction
		boot       zfcli.Boot
		haveStatus bool
		haveTx     bool
		haveBoot   bool
	)
	for i := range run.Results {
		r := &run.Results[i]
		if b, ok := r.Build(); ok {
			build = b
		}
		if s, ok := r.Status(); ok {
			status, haveStatus = s, true
		}
		if t, ok := r.Transaction(); ok {
			tx, haveTx = t, true
		}
		if b, ok := r.Boot(); ok {
			boot, haveBoot = b, true
		}
	}
	if !haveStatus {
		return info, "zfc did not report the camera's status"
	}

	// The model's own name where zfc knows the model: a released build
	// reports a name of its own, as "M1" for the ZR.
	info.Model = hello.Name()
	if hello.Profile == nil && build.Model != "" {
		info.Model = build.Model
	}
	info.Core = backend.Core{Dev: bool(hello.Dev) || build.DevExtract}
	switch {
	case build.Release && build.Version != "":
		info.Core.Version, info.Core.Date, info.Core.ID = build.Version, build.BuildDate, build.InputsShort
	case build.GitShort != "":
		info.Core.ID = build.GitShort
		if len(build.BuildUTC) >= 10 {
			info.Core.Date = build.BuildUTC[:10]
		}
	default:
		info.Core.ID = hello.Build
	}

	if haveBoot {
		if boot.FirmwareKnown() {
			// What the camera started with: after a write in the same
			// session it marks it stale, and still reports it.
			if number, ok := zfcli.FirmwareNumber(boot.Firmware); ok {
				info.Firmware = zfcli.FirmwareText(number)
			} else {
				info.Firmware = strings.TrimPrefix(boot.Firmware, "Ver.")
			}
		}
		info.CardReady = boot.Card == zfcli.CardMounted
	}

	switch zfcli.ParseInfo(textOf(run.Result("info"))).Mutation {
	case zfcli.PolicyAll:
		info.Policy = backend.PolicyAll
	case zfcli.PolicyNOR:
		info.Policy = backend.PolicyMain
	case zfcli.PolicyUnqualified:
		info.Policy = backend.PolicyNone
	}
	info.CanFlash = hello.Has(zfcli.OpFlash) && hello.Has(zfcli.OpPush)

	// The history is text even where the command failed: a camera whose
	// storage is not usable says so in it.
	history, haveHistory := zfcli.ParseHistory(textOf(run.Result("history")))
	info.Plugin = pluginOf(status, tx, haveTx, history, haveHistory)
	info.Busy = busyJob(status)
	return info, ""
}

func textOf(r *zfcli.Result) string {
	if r == nil {
		return ""
	}
	return r.Text
}

// pluginOf says where the camera stands with plugins: from the state of its
// archive and the phase of its transaction (status), what the transaction
// touched (tx), and what the history says of it.
func pluginOf(status zfcli.Status, tx zfcli.Transaction, haveTx bool, history zfcli.History, haveHistory bool) backend.Plugin {
	unavailable := func(detail string) backend.Plugin {
		return backend.Plugin{State: backend.PluginUnavailable, Detail: detail}
	}
	if status.Mount != zfcli.MountReady {
		return unavailable(fmt.Sprintf("storage %s (reason %d)", status.Mount, status.MountReason))
	}
	if haveHistory {
		switch history.State {
		case zfcli.HistoryLegacy, zfcli.HistoryOrphaned, zfcli.HistoryUnavailable:
			return unavailable("history " + history.State)
		}
	}
	switch status.Archive {
	case zfcli.ArchiveLegacy, zfcli.ArchiveOrphan:
		return unavailable("archive " + status.Archive)
	case zfcli.ArchiveEmpty:
		return backend.Plugin{State: backend.PluginNone}
	case zfcli.ArchivePresent, zfcli.ArchiveDegraded:
	default:
		// The archive was not looked at yet: the history is what tells.
		if haveHistory && history.State == zfcli.HistoryEmpty {
			return backend.Plugin{State: backend.PluginNone}
		}
		if !haveHistory || (history.State != zfcli.HistoryPresent && history.State != zfcli.HistoryDegraded) {
			return unavailable("archive " + status.Archive)
		}
	}

	p := backend.Plugin{Degraded: status.Archive == zfcli.ArchiveDegraded}
	phase := status.Phase
	if haveHistory {
		p.Name, p.Revertable, p.Units = history.Name, history.Revertable, history.Units()
		p.Degraded = p.Degraded || history.State == zfcli.HistoryDegraded
		if history.Phase != "" {
			phase = history.Phase
		}
	}
	torn := false
	if haveTx {
		done, total := tx.Units()
		p.Done = int(done)
		if p.Units == 0 {
			p.Units = int(total)
		}
		if p.Name == "" {
			p.Name = tx.Name
		}
		p.Degraded = p.Degraded || tx.Degraded()
		p.AppliedAt = tx.AppliedUnix()
		torn = tx.Torn()
	}
	if phase == zfcli.PhaseActive {
		p.State = backend.PluginInstalled
		p.Done = p.Units
		return p
	}
	// A transaction that is neither absent nor complete: a write, or a
	// restore, that stopped on the way.
	p.State = backend.PluginInterrupted
	p.Detail = fmt.Sprintf("phase %s, %d of %d units", phase, p.Done, p.Units)
	if torn {
		p.Detail += ", a unit was being written"
	}
	return p
}

// busyJob is the firmware job the camera runs, or nil: for a camera that is
// idle, and for one that only reads.
func busyJob(status zfcli.Status) *backend.Job {
	if !status.Busy() {
		return nil
	}
	var op backend.Op
	switch status.Operation {
	case "0x15":
		op = backend.OpInstall
	case "0x16":
		op = backend.OpRevert
	case "0x17":
		op = backend.OpFlash
	default:
		return nil
	}
	job := &backend.Job{Op: op, Stage: stageOf(op, status.Activity), Done: int64(status.Done)}
	if status.Total != zfcli.Unknown {
		job.Total = int64(status.Total)
	}
	return job
}

// stageOf is the stage of an operation the camera's worker is in.
func stageOf(op backend.Op, activity string) backend.Stage {
	switch activity {
	case zfcli.ActivityTransfer:
		return backend.StageUpload
	case zfcli.ActivityArchive:
		if op == backend.OpInstall {
			return backend.StageBackup
		}
		// A restore marks its transaction here, before it writes.
		return backend.StageCheck
	case zfcli.ActivityTarget:
		return backend.StageWrite
	case zfcli.ActivityVerify:
		if op == backend.OpFlash {
			// A flash reads each unit back as it writes it; the camera
			// calls that verify, and it is part of the writing.
			return backend.StageWrite
		}
		return backend.StageVerify
	case zfcli.ActivityCleanup:
		// A revert discards what it kept, and a flash does, once it has
		// written. An install keeps it: it only tidies up.
		if op == backend.OpInstall {
			return backend.StageVerify
		}
		return backend.StageCleanup
	}
	return backend.StageCheck
}

// committed reports whether the camera goes on with the job without its
// connection once its worker is in that activity.
func committed(activity string) bool {
	switch activity {
	case zfcli.ActivityArchive, zfcli.ActivityTarget, zfcli.ActivityVerify, zfcli.ActivityCleanup:
		return true
	}
	return false
}
