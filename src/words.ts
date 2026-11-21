import type { Op } from "./backend";
import { t } from "./i18n";

/** The words of an operation: its name, what it does, and how it ends. */
export function opWords(op: Op) {
  return {
    patch: { label: t.patch(), verb: t.patchVerb(), ing: t.patchIng(), desc: t.patchDesc(), start: t.patchStart(), done: t.patchDone(), doneBody: t.patchDoneBody() },
    revert: { label: t.revert(), verb: t.revertVerb(), ing: t.revertIng(), desc: t.revertDesc(), start: t.revertStart(), done: t.revertDone(), doneBody: t.revertDoneBody() },
    flash: { label: t.flash(), verb: t.flashVerb(), ing: t.flashIng(), desc: t.flashDesc(), start: t.flashStart(), done: t.flashDone(), doneBody: t.flashDoneBody() },
  }[op];
}
