// What the app knows of each camera model, read from the folders of
// ../cameras: a camera.json of facts and the SVG drawings beside it.
// cameras/README.md says how they are written; the Go side reads the same
// files (package cameras), and its tests hold them to the rules.
import { t } from "./i18n";
import type { Messages } from "./locales";

/** The side of a drawing something comes from. */
export type Direction = "left" | "right" | "up" | "down";
export type CardKind = "cfb" | "sd";
export type SlotKind = CardKind | "microsd";

/** A part of a drawing: an element of the view's SVG file that carries data-part. */
export interface Ref {
  view: string;
  part: string;
}

/** Moves a mark from where the drawing code would put it: x and y, in the units of the figure. */
export type Offset = [number, number];

export interface Button extends Ref {
  /** What is printed on the button, the same in every language. */
  label?: string;
  /** A button without printed letters: the message "part<Name>" names it. */
  name?: string;
  /** The side the finger that holds it comes from. */
  finger: Direction;
  tag?: Offset;
}

/** A control to set before the buttons are held: a lock to release, a lever to move. */
export interface Prep extends Ref {
  /** The messages "part<Name>" and "prep<Name>" name it and say what to do with it. */
  name: string;
  /** The side of the drawing it is moved to. */
  toward: Direction;
  /** The side the finger that moves it comes from. */
  finger?: Direction;
  /** The part that turns as it is set (a ring with its marks), about its own middle, by `turn` degrees. */
  moves?: string;
  turn?: number;
  /** Where it is on the camera, when its view is an enlarged drawing of it alone: a part of another view. */
  at?: Ref;
  tag?: Offset;
}

/** A card slot: what the camera calls it, the card it takes, and where it is in the drawing of the slots. */
export interface Slot {
  label: string;
  kind: SlotKind;
  part?: string;
  tag?: Offset;
}

/** The power switch, and how a finger works it. */
export interface Power extends Ref {
  /** The part a finger pushes sideways (the tab of a collar); a switch without one is pressed. */
  lever?: string;
  /** The side the lever is pushed to, to switch on. */
  toward?: Direction;
  /** The side the finger comes from. */
  finger?: Direction;
  /** The part that turns as the lever is pushed (the collar with what is printed on it), about its own middle, by `turn` degrees. */
  moves?: string;
  turn?: number;
  /** Where the switch is on the camera, when its view is an enlarged drawing of it: a part of another view. */
  at?: Ref;
  tag?: Offset;
}

/** camera.json. */
interface Facts {
  id: string;
  name: string;
  /** The camera's image processor, as Nikon names it: "EXPEED 7". Setup groups the cameras by it. */
  chip: string;
  /** "planned" is a camera with nothing of what follows: see PlannedCamera. */
  support: "verified" | "unverified" | "unknown" | "planned";
  sources: string[];
  card: {
    kind: CardKind;
    slots: Slot[];
    use: number;
    door: Ref & { from: Direction };
    /**
     * The drawing of the slots with their cover open, seen straight from the
     * side the card goes in from. It has the slots' parts and the card (part
     * "card"), end on in its slot: the card goes straight in, or, in a
     * drawing from another side, moves across it by `slide`.
     */
    bay?: { view: string; slide?: Offset };
  };
  battery: { name: string; door: Ref & { from: Direction } };
  /** What is set before the buttons are held; most cameras have nothing. */
  prepare?: Prep[];
  chord: Button[];
  power: Power;
  lamp: Ref & { tag?: Offset };
  usb: Ref & { from: "left" | "right" };
}

/** Where a part is in its view, in the view's own units (millimetres). */
export interface Part {
  x: number;
  y: number;
  w: number;
  h: number;
  cx: number;
  cy: number;
  /** The element itself, to draw it again in another colour. */
  markup: string;
}

/** A drawing of the camera from one side. */
export interface View {
  name: string;
  width: number;
  height: number;
  /** What is inside its <svg>. */
  markup: string;
  parts: Record<string, Part>;
}

export interface CameraModel extends Facts {
  views: Record<string, View>;
  /** What is inside the <svg> of the icon, drawn on 64 by 48. */
  icon: string;
}

/**
 * A camera ZFlashKit does not work with yet: its folder holds a name, a
 * processor and an icon. Setup shows it greyed out and does not offer it.
 */
export interface PlannedCamera {
  id: string;
  name: string;
  chip: string;
  icon: string;
}

const index = import.meta.glob<{ order: string[]; planned?: string[] }>("../cameras/index.json", { eager: true, import: "default" });
const facts = import.meta.glob<Facts>("../cameras/*/camera.json", { eager: true, import: "default" });
const drawings = import.meta.glob<string>("../cameras/*/*.svg", { eager: true, query: "?raw", import: "default" });

const SVG = "http://www.w3.org/2000/svg";
const DIRECTIONS = ["left", "right", "up", "down"];

// What a drawing may hold, as cameras/README.md says and the tests of the
// Go package enforce.
const SHAPES = new Set(["g", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon"]);
const ATTRIBUTES = new Set([
  "d", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r", "x1", "y1", "x2", "y2",
  "points", "fill-rule", "class", "data-part", "data-box",
]);
const CLASSES = new Set(["body", "glass", "thin", "faint", "solid", "ghost"]);

function parse(file: string, raw: string): Element {
  const doc = new DOMParser().parseFromString(raw, "image/svg+xml");
  const svg = doc.documentElement;
  if (svg.localName !== "svg" || svg.namespaceURI !== SVG || doc.querySelector("parsererror")) throw new Error(file + " is not an SVG file");
  return svg;
}

function quote(value: string): string {
  return value.replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

/**
 * Writes an element of a drawing again, from what a drawing may hold:
 * shapes, their geometry and their classes. The page puts this text into
 * itself, so nothing else of the file comes along: no comment, no other
 * element, no other attribute.
 */
function clean(el: Element): string {
  if (el.namespaceURI !== SVG || !SHAPES.has(el.localName)) return "";
  let out = "<" + el.localName;
  for (const a of el.attributes) {
    if (a.namespaceURI || !ATTRIBUTES.has(a.name)) continue;
    const value = a.name === "class" ? a.value.split(/\s+/).filter((c) => CLASSES.has(c)).join(" ") : a.value;
    out += ` ${a.name}="${quote(value)}"`;
  }
  const inside = [...el.children].map(clean).join("");
  return inside ? `${out}>${inside}</${el.localName}>` : out + "/>";
}

/** What is inside a drawing, written again by clean. */
function inner(svg: Element): string {
  return [...svg.children].map(clean).join("");
}

/** The numbers of a list such as a viewBox: `count` of them, or an error. */
function numbers(file: string, what: string, text: string | null, count: number): number[] {
  const list = (text ?? "").trim().split(/[\s,]+/).map(Number);
  if (list.length !== count || list.some((n) => !Number.isFinite(n))) throw new Error(`${file}: ${what}="${text ?? ""}" is not ${count} numbers`);
  return list;
}

function readView(file: string, name: string, raw: string): View {
  const svg = parse(file, raw);
  const [x0 = 0, y0 = 0, width = 0, height = 0] = numbers(file, "viewBox", svg.getAttribute("viewBox"), 4);
  if (x0 !== 0 || y0 !== 0 || !(width > 0 && height > 0)) throw new Error(file + ': the viewBox has to be "0 0 width height"');
  const parts: Record<string, Part> = {};
  for (const el of svg.querySelectorAll("[data-part]")) {
    const id = el.getAttribute("data-part")!;
    const attr = (...names: string[]) => names.map((n) => numbers(file, id + " " + n, el.getAttribute(n), 1)[0]!);
    let box: number[];
    if (el.hasAttribute("data-box")) box = numbers(file, id + " data-box", el.getAttribute("data-box"), 4);
    else if (el.localName === "circle") {
      const [cx = 0, cy = 0, r = 0] = attr("cx", "cy", "r");
      box = [cx - r, cy - r, 2 * r, 2 * r];
    } else if (el.localName === "ellipse") {
      const [cx = 0, cy = 0, rx = 0, ry = 0] = attr("cx", "cy", "rx", "ry");
      box = [cx - rx, cy - ry, 2 * rx, 2 * ry];
    } else if (el.localName === "rect") box = attr("x", "y", "width", "height");
    else throw new Error(`${file}: the part ${id} needs data-box`);
    const [x = 0, y = 0, w = 0, h = 0] = box;
    parts[id] = { x, y, w, h, cx: x + w / 2, cy: y + h / 2, markup: clean(el) };
  }
  return { name, width, height, markup: inner(svg), parts };
}

/** Says what is wrong with a camera.json the page could not draw from, by throwing. */
function check(dir: string, f: Facts) {
  const fail = (what: string): never => {
    throw new Error(`${dir}/camera.json: ${what}`);
  };
  const text = (what: string, v: unknown) => (typeof v === "string" && v !== "" ? v : fail(what + " is missing"));
  const ref = (what: string, r: Ref | undefined) => {
    if (!r || typeof r !== "object") return fail(what + " is missing");
    text(what + ".view", r.view);
    text(what + ".part", r.part);
  };
  const side = (what: string, v: unknown, among = DIRECTIONS) => (among.includes(v as string) ? v : fail(`${what} is not one of ${among.join(", ")}`));
  const tag = (what: string, v: unknown) => {
    if (v === undefined) return;
    if (!Array.isArray(v) || v.length !== 2 || v.some((n) => typeof n !== "number" || !Number.isFinite(n))) fail(what + " is not [x, y]");
  };
  text("id", f.id);
  text("name", f.name);
  text("chip", f.chip);
  if (!["cfb", "sd"].includes(f.card?.kind)) fail("card.kind is not cfb or sd");
  const slots = f.card.slots;
  if (!Array.isArray(slots) || slots.length === 0 || slots.length > 3) fail("card.slots has to hold one to three slots");
  for (const s of slots) if (typeof s?.label !== "string" || !["cfb", "sd", "microsd"].includes(s.kind)) fail("card.slots: a slot has a label and a kind");
  if (!Number.isInteger(f.card.use) || !slots[f.card.use]) fail("card.use is not one of the slots");
  ref("card.door", f.card.door);
  side("card.door.from", f.card.door.from);
  for (const s of slots) tag("card.slots: tag", s.tag);
  if (f.card.bay !== undefined) {
    text("card.bay.view", f.card.bay?.view);
    tag("card.bay.slide", f.card.bay.slide);
    for (const s of slots) text("card.slots: part (each slot has one where there is card.bay)", s.part);
  }
  text("battery.name", f.battery?.name);
  ref("battery.door", f.battery.door);
  side("battery.door.from", f.battery.door.from);
  if (!Array.isArray(f.chord) || (f.chord.length !== 0 && f.chord.length !== 3)) fail("chord has to hold three buttons, or none");
  f.chord.forEach((b, i) => {
    ref(`chord[${i}]`, b);
    side(`chord[${i}].finger`, b.finger);
    if (!b.label === !b.name) fail(`chord[${i}] needs a label or a name, one of them`);
    tag(`chord[${i}].tag`, b.tag);
  });
  if (f.prepare !== undefined && !Array.isArray(f.prepare)) fail("prepare is not a list");
  (f.prepare ?? []).forEach((p, i) => {
    ref(`prepare[${i}]`, p);
    text(`prepare[${i}].name`, p.name);
    side(`prepare[${i}].toward`, p.toward);
    if (p.finger !== undefined) side(`prepare[${i}].finger`, p.finger);
    if (p.moves !== undefined) {
      text(`prepare[${i}].moves`, p.moves);
      if (typeof p.turn !== "number" || !Number.isFinite(p.turn) || p.turn === 0) fail(`prepare[${i}].turn is needed with moves`);
    }
    if (p.at !== undefined) {
      ref(`prepare[${i}].at`, p.at);
      if (p.at.view === p.view) fail(`prepare[${i}].at is where the control is on another view than its own`);
    }
    if (f.chord.length === 0) fail("prepare: there is nothing to prepare for without the buttons");
    tag(`prepare[${i}].tag`, p.tag);
  });
  ref("power", f.power);
  tag("power.tag", f.power.tag);
  if (f.power.lever !== undefined) {
    text("power.lever", f.power.lever);
    side("power.toward", f.power.toward);
  }
  if (f.power.finger !== undefined) side("power.finger", f.power.finger);
  if (f.power.moves !== undefined) {
    text("power.moves", f.power.moves);
    if (typeof f.power.turn !== "number" || !Number.isFinite(f.power.turn) || f.power.turn === 0) fail("power.turn is needed with moves");
  }
  if (f.power.at !== undefined) {
    ref("power.at", f.power.at);
    if (f.power.at.view === f.power.view) fail("power.at is where the switch is on another view than its own");
  }
  ref("lamp", f.lamp);
  tag("lamp.tag", f.lamp.tag);
  ref("usb", f.usb);
  side("usb.from", f.usb.from, ["left", "right"]);
}

/** What is wrong with the folders that could not be read, for the page that shows every camera. */
export const problems: string[] = [];

function read(): CameraModel[] {
  const order = Object.values(index)[0]?.order ?? [];
  const all: CameraModel[] = [];
  for (const dir of order) {
    const base = `../cameras/${dir}/`;
    try {
      const f = facts[base + "camera.json"];
      if (!f) throw new Error(dir + " has no camera.json");
      const views: Record<string, View> = {};
      let icon = "";
      for (const [file, raw] of Object.entries(drawings)) {
        if (!file.startsWith(base)) continue;
        const name = file.slice(base.length, -".svg".length);
        if (name === "icon") icon = inner(parse(file, raw));
        else views[name] = readView(file, name, raw);
      }
      check(dir, f);
      const camera: CameraModel = { ...f, views, icon };
      // Every part the facts name is in the drawings.
      const refs: [string, Ref][] = [
        ["card.door", f.card.door],
        ["battery.door", f.battery.door],
        ["power", f.power],
        ["lamp", f.lamp],
        ["usb", f.usb],
        ...f.chord.map((b, i): [string, Ref] => [`chord[${i}]`, b]),
        ...(f.prepare ?? []).map((p, i): [string, Ref] => [`prepare[${i}]`, p]),
        ...(f.prepare ?? []).flatMap((p, i): [string, Ref][] => (p.at ? [[`prepare[${i}].at`, p.at]] : [])),
        ...(f.prepare ?? []).flatMap((p, i): [string, Ref][] => (p.moves ? [[`prepare[${i}].moves`, { view: p.view, part: p.moves }]] : [])),
        ...(f.power.lever ? [["power.lever", { view: f.power.view, part: f.power.lever }] as [string, Ref]] : []),
        ...(f.power.moves ? [["power.moves", { view: f.power.view, part: f.power.moves }] as [string, Ref]] : []),
        ...(f.power.at ? [["power.at", f.power.at] as [string, Ref]] : []),
        ...(f.card.bay ? [["card.bay (the card)", { view: f.card.bay.view, part: "card" }] as [string, Ref]] : []),
        ...(f.card.bay ? f.card.slots.map((s, i): [string, Ref] => [`card.slots[${i}]`, { view: f.card.bay!.view, part: s.part ?? "" }]) : []),
      ];
      for (const [what, ref] of refs) {
        if (!views[ref.view]?.parts[ref.part]) throw new Error(`${dir}: ${what}: ${ref.view}.svg has no part "${ref.part}"`);
      }
      all.push(camera);
    } catch (err) {
      // A folder that cannot be read is left out: the tests of the Go
      // package say what is wrong with it.
      problems.push(String(err instanceof Error ? err.message : err));
      console.error("zflashkit: camera", dir, err);
    }
  }
  return all;
}

/** The cameras, in the order setup offers them. */
export const cameras: readonly CameraModel[] = read();

function readPlanned(): PlannedCamera[] {
  const all: PlannedCamera[] = [];
  for (const dir of Object.values(index)[0]?.planned ?? []) {
    const base = `../cameras/${dir}/`;
    try {
      const f = facts[base + "camera.json"];
      const raw = drawings[base + "icon.svg"];
      if (!f || !f.id || !f.name || !f.chip || f.support !== "planned") throw new Error(dir + " has no camera.json of a planned camera");
      if (!raw) throw new Error(dir + " has no icon.svg");
      all.push({ id: f.id, name: f.name, chip: f.chip, icon: inner(parse(base + "icon.svg", raw)) });
    } catch (err) {
      problems.push(String(err instanceof Error ? err.message : err));
      console.error("zflashkit: camera", dir, err);
    }
  }
  return all;
}

/** The cameras ZFlashKit does not work with yet, in the order setup shows them. */
export const planned: readonly PlannedCamera[] = readPlanned();

/** The cameras of one processor: those setup offers, and those that are planned. */
export interface ChipGroup {
  chip: string;
  offered: CameraModel[];
  planned: PlannedCamera[];
}

/**
 * The cameras by processor, the newest first as the folders list them:
 * `offered` are the IDs setup offers, in its order.
 */
export function byChip(offered: readonly string[]): ChipGroup[] {
  const groups: ChipGroup[] = [];
  const group = (chip: string) => {
    let g = groups.find((g) => g.chip === chip);
    if (!g) groups.push((g = { chip, offered: [], planned: [] }));
    return g;
  };
  for (const id of offered) {
    const c = cameraOf(id);
    if (c) group(c.chip).offered.push(c);
  }
  for (const p of planned) group(p.chip).planned.push(p);
  return groups;
}

/** The camera with an ID, as the Go side and the camera itself name it. */
export function cameraOf(id: string): CameraModel | undefined {
  return cameras.find((c) => c.id === id);
}

/** A model as Nikon writes it: "Zf" for "ZF". */
export function modelName(id: string): string {
  return cameraOf(id)?.name ?? id;
}

/** The part of a drawing a fact points at. */
export function partOf(camera: CameraModel, ref: Ref): Part {
  return camera.views[ref.view]!.parts[ref.part]!;
}

/** A card as the app writes its kind. */
export function cardName(kind: SlotKind): string {
  return kind === "cfb" ? "CFexpress Type B" : kind === "sd" ? "SD" : "microSD";
}

/** The message of a camera's own vocabulary: "part" or "prep", and a name of camera.json. */
function said(kind: "part" | "prep", name: string, m: Messages): string {
  const key = kind + name.replace(/^./, (c) => c.toUpperCase());
  return (m as unknown as Record<string, (() => string) | undefined>)[key]?.() ?? name;
}

/** What a control that is set first is called, where it stands alone. */
export function prepTitle(prep: Prep, m: Messages = t): string {
  const name = said("part", prep.name, m);
  return name.charAt(0).toUpperCase() + name.slice(1);
}

/** What to do with a control before the buttons are held, as a sentence. */
export function prepText(prep: Prep, m: Messages = t): string {
  return said("prep", prep.name, m);
}

/**
 * What has to be set on a camera before its buttons are held, ready to
 * stand in front of the sentence about the buttons: with a space after it,
 * except in a language that writes none after a full stop.
 */
export function prepIntro(camera: CameraModel, m: Messages = t): string {
  return (camera.prepare ?? []).map((p) => prepText(p, m)).map((s) => (/[。！？]$/.test(s) ? s : s + " ")).join("");
}

/** What a button is called, in the language of the moment. */
export function buttonName(button: Button, m: Messages = t): string {
  // What is printed on a button stays in one piece at the end of a line: "AF-ON".
  if (button.label) return m.partNamed(button.label.replaceAll("-", "\u2011"));
  return said("part", button.name ?? "", m);
}

/**
 * A button's name where it stands alone, as in a legend: with a capital,
 * unless it begins with what is printed on the button (the "i" button).
 */
export function buttonTitle(button: Button, m: Messages = t): string {
  const name = buttonName(button, m);
  if (button.label && name.startsWith(button.label.replaceAll("-", "\u2011"))) return name;
  return name.charAt(0).toUpperCase() + name.slice(1);
}

/** What the power switch is called, where it stands alone. */
export function powerTitle(m: Messages = t): string {
  const name = m.partPower();
  return name.charAt(0).toUpperCase() + name.slice(1);
}
