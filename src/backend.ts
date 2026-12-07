// What the Go side knows, kept up to date for the page: the camera, the
// firmware job, the memory card step of setup, the log, and the app's own
// settings. The services and events are in mygo.ts, generated from the Go
// code.
import { useSyncExternalStore } from "react";
import {
  App,
  Camera,
  Log,
  Setup,
  events,
  type AppInfo,
  type CameraState,
  type CardState,
  type JobState,
  type LogLine,
  type Preferences,
  type UpdateState,
} from "./mygo";

/** The firmware operations, in the order the app lists them. */
export type Op = "install" | "revert" | "flash";
export const OPS: readonly Op[] = ["install", "revert", "flash"];

export interface Backend {
  info: AppInfo;
  prefs: Preferences;
  /** The camera model chosen in setup, or "". */
  chosenModel: string;
  camera: CameraState;
  job: JobState;
  card: CardState;
  log: LogLine[];
  update: UpdateState;
}

let state: Backend | null = null;
const listeners = new Set<() => void>();

function set(patch: Partial<Backend>) {
  if (!state) return;
  state = { ...state, ...patch };
  for (const fn of listeners) fn();
}

/** Changes what the page knows of the app's settings, after it set them. */
export function setPrefs(prefs: Preferences) {
  set({ prefs });
}

export function setChosenModel(chosenModel: string) {
  set({ chosenModel });
}

function addLine(line: LogLine) {
  if (!state || state.log.some((l) => l.seq === line.seq)) return;
  set({ log: [...state.log, line].slice(-500) });
}

/** Reads the state of the Go side, then follows its events. */
export async function load(): Promise<void> {
  // Events that arrive while the first answers are on their way are newer
  // than those answers: they are kept, and win.
  const early: Partial<Backend> = {};
  const lines: LogLine[] = [];
  const follow = <K extends keyof Backend>(key: K) => (value: Backend[K]) => {
    if (state) set({ [key]: value } as Pick<Backend, K>);
    else early[key] = value;
  };
  events.camera.on(follow("camera"));
  events.job.on(follow("job"));
  events.card.on(follow("card"));
  events.update.on(follow("update"));
  events.log.on((line) => (state ? addLine(line) : lines.push(line)));

  const [info, prefs, chosenModel, camera, job, card, log, update] = await Promise.all([
    App.info(),
    App.preferences(),
    Setup.model(),
    Camera.state(),
    Camera.job(),
    Setup.state(),
    Log.lines(),
    App.update(),
  ]);
  state = { info, prefs, chosenModel, camera, job, card, log, update, ...early };
  for (const line of lines) addLine(line);
  for (const fn of listeners) fn();
}

function subscribe(fn: () => void) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** The state of the Go side, or null until it is read. */
export function useBackend(): Backend | null {
  return useSyncExternalStore(subscribe, () => state);
}

/** How long something took or has run, as 0:38 or 4:07. */
export function formatDuration(ms: number): string {
  const seconds = Math.max(0, Math.round(ms / 1000));
  return Math.floor(seconds / 60) + ":" + String(seconds % 60).padStart(2, "0");
}

/** A size in bytes as the design writes it: 412 KB, 1.1 MB. */
export function formatSize(bytes: number): string {
  if (bytes >= 1048576) return (bytes / 1048576).toFixed(1) + " MB";
  if (bytes >= 1024) return Math.round(bytes / 1024) + " KB";
  return bytes + " B";
}
