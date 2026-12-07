import type { Op } from "./backend";
import { t } from "./i18n";
import type { Messages } from "./locales";
import type { JobState } from "./mygo";

/**
 * The words of an operation: its name, what it does, and how it ends. A
 * restore of a camera whose write was interrupted is called a recovery.
 */
export function opWords(op: Op, recovering = false) {
  const revert = { label: t.revert(), ing: t.revertIng(), desc: t.revertDesc(), start: t.revertStart(), done: t.revertDone(), doneBody: t.revertDoneBody() };
  return {
    install: { label: t.patch(), ing: t.patchIng(), desc: t.patchDesc(), start: t.patchStart(), done: t.patchDone(), doneBody: t.patchDoneBody() },
    revert: recovering ? { ...revert, label: t.recover(), ing: t.recoverIng(), desc: t.recoverDesc(), start: t.recoverStart() } : revert,
    flash: { label: t.flash(), ing: t.flashIng(), desc: t.flashDesc(), start: t.flashStart(), done: t.flashDone(), doneBody: t.flashDoneBody() },
  }[op];
}

/** What a stage of an operation is called. */
export function stageLabel(op: Op, stage: string): string {
  switch (stage) {
    case "upload":
      return t.stUp();
    case "check":
      // A restore has no file to check: it reads what the camera kept.
      return op === "revert" ? t.stPrepare() : t.stCheck();
    case "backup":
      return t.stBackup();
    case "write":
      return op === "install" ? t.stWritePatch() : op === "revert" ? t.stRestore() : t.stWriteImages();
    case "verify":
      return t.stVerify();
    case "cleanup":
      return t.stCleanup();
  }
  return stage;
}

/** Why a job failed, in a sentence. */
function reasonText(reason: string, fallback: string): string {
  const texts: Record<string, () => string> = {
    "no-camera": t.rNoCamera,
    busy: t.rBusy,
    silent: t.rSilent,
    file: t.rFile,
    helper: t.rHelper,
    card: t.rCard,
    "card-file": t.rCardFile,
    format: t.rFormat,
    target: t.rTarget,
    damaged: t.rDamaged,
    preimage: t.rPreimage,
    occupied: t.rOccupied,
    nothing: t.rNothing,
    space: t.rSpace,
    verify: t.rVerify,
    unavailable: t.rUnavailable,
    image: t.rImage,
    working: t.rWorking,
    lost: t.rLost,
  };
  return (texts[reason] ?? (() => fallback))();
}

/** What the page says of a job that failed: what happened, and what it left the camera in. */
export function failureWords(job: JobState): { title: string; body: string } {
  switch (job.class) {
    case "not-started":
      return { title: t.fNotStarted(), body: reasonText(job.reason, t.rSilent()) };
    case "refused":
      return { title: t.fRefused(), body: reasonText(job.reason, t.rOther()) };
    case "interrupted": {
      const state = job.op === "flash" ? t.fFlashBroken() : t.fInterruptedBody();
      return { title: t.fInterrupted(), body: job.reason === "verify" ? t.rVerify() + " " + state : state };
    }
    case "stopped":
      return { title: t.fStopped(), body: t.fStoppedBody() };
    case "unknown":
      return { title: t.fUnknown(), body: t.fUnknownBody() };
  }
  return { title: t.fInternal(), body: job.reason === "helper" ? t.rHelper() : t.fInternalBody() };
}

/** What a side of the camera is called: the name of one of its views. */
export function sideName(view: string, m: Messages = t): string {
  // An enlarged drawing of something on a side is named after that side
  // ("top-switch"); one of a control alone has no side to name.
  const side = view.split("-")[0];
  return side === "front" ? m.sideFront() : side === "top" ? m.sideTop() : side === "back" ? m.sideBack() : "";
}
