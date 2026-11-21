import type { Op } from "./backend";
import { t } from "./i18n";
import type { Messages } from "./locales";

/** The words of an operation: its name, what it does, and how it ends. */
export function opWords(op: Op) {
  return {
    patch: { label: t.patch(), verb: t.patchVerb(), ing: t.patchIng(), desc: t.patchDesc(), start: t.patchStart(), done: t.patchDone(), doneBody: t.patchDoneBody() },
    revert: { label: t.revert(), verb: t.revertVerb(), ing: t.revertIng(), desc: t.revertDesc(), start: t.revertStart(), done: t.revertDone(), doneBody: t.revertDoneBody() },
    flash: { label: t.flash(), verb: t.flashVerb(), ing: t.flashIng(), desc: t.flashDesc(), start: t.flashStart(), done: t.flashDone(), doneBody: t.flashDoneBody() },
  }[op];
}

/** What a side of the camera is called: the name of one of its views. */
export function sideName(view: string, m: Messages = t): string {
  // An enlarged drawing of something on a side is named after that side
  // ("top-switch"); one of a control alone has no side to name.
  const side = view.split("-")[0];
  return side === "front" ? m.sideFront() : side === "top" ? m.sideTop() : side === "back" ? m.sideBack() : "";
}
