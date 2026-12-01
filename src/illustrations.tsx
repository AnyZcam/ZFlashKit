// The line drawings of setup. The camera in them is the one the user chose:
// its views are the SVG files of ../cameras, and what the drawings point at
// (the card slot, the battery, the buttons, the lamp, the USB connector) is
// where that camera's camera.json says. They keep their left-to-right
// layout in every language.
import { useId, type CSSProperties, type ReactNode } from "react";
import { cardName, partOf, type CameraModel, type Direction, type Offset, type Part, type Slot, type View } from "./cameras";

interface FigureProps {
  label: string;
  width: number;
  height: number;
  /** Where the figure starts, for one that is cut to what it holds. */
  top?: number;
  maxWidth: number;
  /** A name of its own, for a figure whose animations are written for it alone. */
  name?: string;
  children: ReactNode;
}

function Figure({ label, width, height, top = 0, maxWidth, name, children }: FigureProps) {
  return (
    <svg
      role="img"
      aria-label={label}
      className={name ? "illus " + name : "illus"}
      viewBox={`0 ${top} ${width} ${height}`}
      fill="none"
      stroke="var(--ink)"
      strokeWidth={2}
      strokeLinejoin="round"
      strokeLinecap="round"
      style={{ maxWidth }}
    >
      {children}
    </svg>
  );
}

/** A view of the camera, put somewhere in a figure at some scale. */
interface Placed {
  view: View;
  x: number;
  y: number;
  k: number;
}

/**
 * Puts a view in a box, as large as fits and no larger than `most` units to
 * the millimetre: in the middle of it, or against its `left` or `right`.
 */
function fit(view: View, x: number, y: number, w: number, h: number, most = 1.5, side: "left" | "middle" | "right" = "middle"): Placed {
  const k = Math.min(w / view.width, h / view.height, most);
  const free = w - view.width * k;
  return { view, k, x: x + (side === "left" ? 0 : side === "right" ? free : free / 2), y: y + (h - view.height * k) / 2 };
}

/** The lowest point of a view in the figure. */
function foot(at: Placed): number {
  return at.y + at.view.height * at.k;
}

/** Where a part is in the figure. */
interface Spot {
  x: number;
  y: number;
  left: number;
  right: number;
  top: number;
  bottom: number;
}

function spot(at: Placed, part: Part): Spot {
  const left = at.x + part.x * at.k;
  const top = at.y + part.y * at.k;
  return { x: at.x + part.cx * at.k, y: at.y + part.cy * at.k, left, top, right: left + part.w * at.k, bottom: top + part.h * at.k };
}

/** A part of a view that turns as the figure tells its story: which, and the animation that turns it. */
interface Turning {
  part: string;
  /** The degrees it turns by: where it rests in a drawing that is held still. */
  turn: number;
  animation: string;
}

interface CameraViewProps {
  at: Placed;
  /** Parts drawn again in the accent colour. */
  hot?: string[];
  /** The power switch: lit as it is switched on, or, `resting`, only pointed out. */
  power?: string;
  resting?: boolean;
  /** Parts that turn about their own middle. */
  turning?: Turning[];
  className?: string;
  style?: CSSProperties;
}

/**
 * A view of the camera, as its SVG file draws it. The parts named in `hot`
 * are drawn again in the accent colour, `power` as the switch that is
 * about to be worked, and the parts of `turning` are taken out of the
 * drawing and drawn again turning.
 */
function CameraView({ at, hot = [], power, resting, turning = [], className, style }: CameraViewProps) {
  const { view, x, y, k } = at;
  // What turns is drawn once, turning: it is left out of the still drawing.
  let still = view.markup;
  for (const t of turning) still = still.replace(view.parts[t.part]?.markup ?? "\u0000", "");
  return (
    <g className={className ? "view " + className : "view"} style={style} transform={`translate(${x} ${y}) scale(${k})`}>
      <g dangerouslySetInnerHTML={{ __html: still }} />
      {turning.map((t) => {
        const p = view.parts[t.part];
        return (
          p && (
            <g key={t.part} transform={`translate(${p.cx} ${p.cy})`}>
              <g style={{ transform: `rotate(${t.turn}deg)`, animation: t.animation }}>
                <g transform={`translate(${-p.cx} ${-p.cy})`} dangerouslySetInnerHTML={{ __html: p.markup }} />
              </g>
            </g>
          )
        );
      })}
      {power && <g className={resting ? "pwr rest" : "pwr"} dangerouslySetInnerHTML={{ __html: view.parts[power]?.markup ?? "" }} />}
      {hot.map((id) => (
        <g key={id} className="hot" dangerouslySetInnerHTML={{ __html: view.parts[id]?.markup ?? "" }} />
      ))}
    </g>
  );
}

/** The icon of a camera model, for the list setup starts with. */
export function ModelIcon({ camera }: { camera: { icon: string } }) {
  return (
    <svg
      aria-hidden="true"
      className="cam"
      width={64}
      height={48}
      viewBox="0 0 64 48"
      fill="none"
      strokeWidth={1.6}
      strokeLinejoin="round"
      strokeLinecap="round"
      dangerouslySetInnerHTML={{ __html: camera.icon }}
    />
  );
}

interface CardReaderProps {
  label: string;
  /** An SD card rather than a CFexpress Type B. */
  sd: boolean;
  /** No card yet: the card slides in, again and again. */
  waiting: boolean;
  /** The card is out of the reader. */
  out: boolean;
  /** The card is unmounted and still in the reader: it slides out. */
  ejecting: boolean;
}

/** Step 2: a card reader on a cable to the computer, and the card. */
export function CardReaderFigure({ label, sd, waiting, out, ejecting }: CardReaderProps) {
  const busy = !out && !ejecting;
  const led = busy ? "var(--led)" : "var(--ctlbd)";
  const animation = waiting ? "mCard 2400ms ease-in-out infinite" : ejecting ? "mCardOut 2400ms ease-in-out infinite" : "none";
  return (
    <Figure label={label} width={400} height={176} maxWidth={330}>
      <g style={{ animation, transform: out ? "translateX(4px)" : "translateX(40px)" }}>
        {sd ? (
          <g transform="translate(0,100)">
            <path d="M0 0H34L44 10V30H0Z" fill="var(--il)" />
            <path d="M7 10h16M7 17h10" />
          </g>
        ) : (
          <g transform="translate(0,99)">
            <rect x="0" y="0" width="42" height="32" rx="3" fill="var(--il)" />
            <path d="M7 10h18M7 17h11" />
          </g>
        )}
      </g>
      {waiting && <path d="M12 82h30M34 75l8 7-8 7" stroke="var(--acc)" strokeWidth={2.5} />}
      {ejecting && <path d="M42 82H12M20 75l-8 7 8 7" stroke="var(--acc)" strokeWidth={2.5} />}
      <rect x="70" y="92" width="52" height="46" rx="7" fill="var(--il)" />
      <rect x="67" y="97" width="6" height="36" rx="3" fill="var(--bd2)" strokeWidth={1.5} />
      {busy && (
        <>
          <circle cx="109" cy="104" r="11" fill={led} opacity={0.2} stroke="none" style={{ animation: "mGlow 900ms ease-in-out infinite" }} />
          <circle cx="109" cy="104" r="6.5" fill={led} opacity={0.3} stroke="none" />
        </>
      )}
      <circle cx="109" cy="104" r="3.5" fill={led} stroke="none" style={{ animation: busy ? "mPulse 900ms ease-in-out infinite" : "none" }} />
      <path d="M122 122C148 122 148 141 177 141" />
      <g transform="translate(170,26)">
        <rect x="20" y="0" width="150" height="98" rx="7" fill="var(--il)" />
        <path d="M0 122H190L176 106H14Z" fill="var(--il)" />
        <path d="M80 114h30" strokeWidth={1.5} />
      </g>
    </Figure>
  );
}

/**
 * A cover swung open, on the side its contents go in from; and where the
 * line to the slots leaves it: the middle of its far edge for a cover on a
 * side, its far corner on the side of the slots (`toRight`) for one above
 * or below.
 */
function flap(s: Spot, from: Direction, toRight: boolean): { d: string; x: number; y: number } {
  const out = 22;
  const wide = 8;
  const corner = toRight ? s.right + wide : s.left - wide;
  switch (from) {
    case "right":
      return { d: `M${s.right} ${s.top}L${s.right + out} ${s.top - wide}V${s.bottom + wide}L${s.right} ${s.bottom}`, x: s.right + out, y: s.y };
    case "left":
      return { d: `M${s.left} ${s.top}L${s.left - out} ${s.top - wide}V${s.bottom + wide}L${s.left} ${s.bottom}`, x: s.left - out, y: s.y };
    case "up":
      return { d: `M${s.left} ${s.top}L${s.left - wide} ${s.top - out}H${s.right + wide}L${s.right} ${s.top}`, x: corner, y: s.top - out };
    default:
      return { d: `M${s.left} ${s.bottom}L${s.left - wide} ${s.bottom + out}H${s.right + wide}L${s.right} ${s.bottom}`, x: corner, y: s.bottom + out };
  }
}

/** How wide the plain drawing of the slots makes the opening of a slot. */
const SLOT_WIDTH = { cfb: 42, sd: 34, microsd: 18 };

/** What a slot is called in a drawing: its number, and its card where the slots differ or have no number. */
function slotName(slot: Slot, slots: Slot[]): string {
  const mixed = slots.some((s) => s.kind !== slots[0]!.kind);
  return [slot.label, mixed || !slot.label ? cardName(slot.kind).replace(" Type B", "") : ""].filter(Boolean).join(" · ");
}

/**
 * Step 3: where the card cover is on the camera, and beside it the slots
 * behind that cover, with the card going into the one this camera boots
 * from. A camera with a drawing of its slots (card.bay) shows them as its
 * manual does, where they are and the way they lie; one without shows them
 * as a plain list.
 */
export function SlotFigure({ label, camera }: { label: string; camera: CameraModel }) {
  const { door, slots, use, bay } = camera.card;
  // The slots are drawn on the side the cover opens to, or on the right.
  const mirrored = door.from === "left";

  if (bay) {
    const at = fit(camera.views[door.view]!, mirrored ? 208 : 6, 40, 146, 150, 1.3, mirrored ? "right" : "left");
    const open = flap(spot(at, partOf(camera, door)), door.from, !mirrored);
    const frame = { x: mirrored ? 6 : 180, y: 12, w: 174, h: 206 };
    const edge = mirrored ? frame.x + frame.w : frame.x;
    const view = camera.views[bay.view]!;
    const inside = fit(view, frame.x + 7, frame.y + 7, frame.w - 14, frame.h - 14, 9);
    return (
      <Figure label={label} width={360} height={230} maxWidth={330}>
        <CameraView at={at} />
        <path d={open.d} fill="var(--tint)" stroke="var(--acc)" style={{ animation: "mCover 2600ms ease-in-out infinite" }} />
        <path d={`M${open.x} ${open.y}L${edge} ${Math.min(Math.max(open.y, frame.y + 20), frame.y + frame.h - 20)}`} stroke="var(--grey)" strokeWidth={1.5} strokeDasharray="3 4" />
        <rect x={frame.x} y={frame.y} width={frame.w} height={frame.h} rx="10" fill="var(--il)" stroke="var(--ctlbd)" strokeWidth={1.5} />
        {/* The card of the drawing goes straight into its slot, away from the viewer; or it moves across the drawing, by the way camera.json gives. */}
        <CameraView
          at={inside}
          className={bay.slide ? "bay" : "bay push"}
          hot={[slots[use]!.part!]}
          style={bay.slide ? { ["--sx" as string]: bay.slide[0] + "px", ["--sy" as string]: bay.slide[1] + "px" } : undefined}
        />
        {slots.map((slot, i) => {
          const s = spot(inside, view.parts[slot.part!]!);
          const [dx, dy] = slot.tag ?? [-12, 4];
          return (
            <text
              key={i}
              x={s.x + dx}
              y={s.y + dy}
              textAnchor={dx < 0 ? "end" : dx > 0 ? "start" : "middle"}
              fill={i === use ? "var(--acc)" : "var(--ink)"}
              stroke="none"
              fontSize={12}
              fontWeight={700}
            >
              {slotName(slot, slots)}
            </text>
          );
        })}
      </Figure>
    );
  }

  const at = fit(camera.views[door.view]!, mirrored ? 154 : 8, 30, 198, 170, 1.5, mirrored ? "right" : "left");
  const open = flap(spot(at, partOf(camera, door)), door.from, !mirrored);
  const inset = mirrored ? 8 : 240;
  const edge = mirrored ? inset + 112 : inset;
  const pitch = slots.length <= 2 ? 64 : 44;
  const first = 75 - (pitch * slots.length) / 2 + 18;
  return (
    <Figure label={label} width={360} height={230} maxWidth={330}>
      <CameraView at={at} />
      <path d={open.d} fill="var(--tint)" stroke="var(--acc)" style={{ animation: "mCover 2600ms ease-in-out infinite" }} />
      <path d={`M${open.x} ${open.y}L${edge} ${Math.min(Math.max(open.y, 60), 170)}`} stroke="var(--grey)" strokeWidth={1.5} strokeDasharray="3 4" />
      <g transform={`translate(${inset},40)`}>
        <rect x="0" y="0" width="112" height="150" rx="10" fill="var(--il)" stroke="var(--ctlbd)" strokeWidth={1.5} />
        {slots.map((s, i) => (
          <g key={i} transform={`translate(0,${first + pitch * i})`}>
            <text x="12" y="-5" fill="var(--ink)" stroke="none" fontSize={12} fontWeight={600}>
              {slotName(s, slots)}
            </text>
            <rect x="12" y="8" width={SLOT_WIDTH[s.kind]} height="13" rx="3" stroke={i === use ? "var(--acc)" : "var(--grey)"} strokeWidth={2.5} />
            {/* The card slides to its slot, again and again. It stays under the line of the name, which may be as long as "1 · CFexpress". */}
            {i === use && (
              <g stroke="var(--acc)">
                <path d="M80 14.5H61M69 7.5l-8 7 8 7" strokeWidth={2.5} />
                <rect x="84" y="2" width="21" height="27" rx="3" fill="var(--tint)" style={{ animation: "mSlot 2600ms ease-in-out infinite" }} />
              </g>
            )}
          </g>
        ))}
      </g>
    </Figure>
  );
}

/**
 * Step 3: a full battery going into its chamber, where this camera has it.
 * It slides in under the outline of the camera, again and again.
 */
export function BatteryFigure({ label, full, camera }: { label: string; full: string; camera: CameraModel }) {
  const { door } = camera.battery;
  const view = camera.views[door.view]!;
  // The camera leaves room for the battery on the side it goes in from.
  const room = 84;
  const box = {
    down: [30, 6, 300, 224 - room],
    up: [30, 6 + room, 300, 224 - room],
    left: [16 + room, 16, 328 - room, 198],
    right: [16, 16, 328 - room, 198],
  }[door.from] as [number, number, number, number];
  const at = fit(view, ...box);
  const s = spot(at, partOf(camera, door));
  // The battery is drawn standing, its contacts up, and turned to face the camera.
  const [bx, by, turn] = {
    down: [s.x, s.bottom + 50, 0],
    up: [s.x, s.top - 50, 180],
    left: [s.left - 50, s.y, 90],
    right: [s.right + 50, s.y, -90],
  }[door.from] as [number, number, number];
  const beside = door.from === "down" || door.from === "up";
  // "Full" stands beside a battery that goes in from below or above, and
  // under one that goes in from a side, or over it where there is no room.
  const fullY = beside ? by + 5 : by + 34 > 222 ? by - 24 : by + 34;
  return (
    <Figure label={label} width={360} height={230} maxWidth={330}>
      {/* The battery is drawn standing, so "up" is into the camera on whichever side it goes in. */}
      <g transform={`translate(${bx} ${by}) rotate(${turn})`}>
        <path d="M0 -31V-43M-7 -37l7 -7 7 7" stroke="var(--acc)" strokeWidth={2.5} />
        <g style={{ animation: "mBattery 2600ms ease-in-out infinite" }}>
          <rect x="-6" y="-26" width="12" height="5" rx="1.5" fill="var(--il)" />
          <rect x="-15" y="-21" width="30" height="42" rx="4" fill="var(--il)" />
          <rect x="-10" y="-16" width="20" height="8" rx="1.5" fill="var(--ok)" stroke="none" />
          <rect x="-10" y="-4" width="20" height="8" rx="1.5" fill="var(--ok)" stroke="none" />
          <rect x="-10" y="8" width="20" height="8" rx="1.5" fill="var(--ok)" stroke="none" />
        </g>
      </g>
      <CameraView at={at} />
      <text
        x={beside ? bx + 25 : bx}
        y={fullY}
        textAnchor={beside ? "start" : "middle"}
        fill="var(--ok)"
        stroke="none"
        fontSize={13}
        fontWeight={600}
      >
        {full}
      </text>
    </Figure>
  );
}

/**
 * How a finger is turned to come from each side (it is drawn coming from
 * the left), where it starts its way in, and where the number of its
 * button stands unless camera.json says.
 */
const FINGER: Record<Direction, { turn: number; dx: number; dy: number; tag: Offset }> = {
  left: { turn: 0, dx: -28, dy: 0, tag: [-34, 30] },
  right: { turn: 180, dx: 28, dy: 0, tag: [48, -28] },
  up: { turn: 90, dx: 0, dy: -28, tag: [30, -40] },
  down: { turn: 270, dx: 0, dy: 28, tag: [30, 40] },
};

/** One unit towards each side. */
const STEP: Record<Direction, [number, number]> = { left: [-1, 0], right: [1, 0], up: [0, -1], down: [0, 1] };

/** A finger with its tip at a point, coming from a side, `reach` long. */
function Finger({ x, y, from, reach }: { x: number; y: number; from: Direction; reach: number }) {
  return (
    <g transform={`translate(${x} ${y}) rotate(${FINGER[from].turn})`}>
      <path d={`M${-reach} -10H0a10 10 0 0 1 0 20H${-reach}`} fill="var(--il)" />
      <path d="M-2 -6.5a7 6.5 0 0 1 0 13" strokeWidth={1.5} />
    </g>
  );
}

/**
 * The lamp's caption, at the end of a thin line from the lamp. It stands
 * on a line of its own under the camera, a little to the left of the lamp;
 * `tag` moves it from there.
 */
function LampCaption({ s, under, text, tag = [0, 0] }: { s: Spot; under: number; text: string; tag?: Offset }) {
  // The words end a little to the left of the lamp; where the figure has
  // no room for them there, they start a little to its right.
  const fits = s.x - 16 + tag[0] > 120;
  const tx = fits ? s.x - 16 + tag[0] : s.x + 16 + tag[0];
  const ty = under + 16 + tag[1];
  const before = fits;
  // The line stops short of the words: above them, or below.
  const ex = tx + (before ? 4 : -4);
  const ey = ty > s.y ? ty - 12 : ty + 6;
  const len = Math.hypot(ex - s.x, ey - s.y) || 1;
  return (
    <>
      <path d={`M${s.x + ((ex - s.x) / len) * 8} ${s.y + ((ey - s.y) / len) * 8}L${ex} ${ey}`} stroke="var(--grey)" strokeWidth={1.5} />
      <text x={tx} y={ty} textAnchor={before ? "end" : "start"} fill="var(--ink)" stroke="none" fontSize={12} fontWeight={600}>
        {text}
      </text>
    </>
  );
}

/** The views a figure of the buttons shows, from left to right. */
const SIDES = ["front", "top", "back"];

/**
 * An arrow for a control that is moved: drawn pointing right, and turned.
 * The sign of the control stands at `tag` unless camera.json says where.
 */
const ARROW: Record<Direction, { turn: number; tag: Offset }> = {
  right: { turn: 0, tag: [0, -32] },
  left: { turn: 180, tag: [0, -32] },
  down: { turn: 90, tag: [-34, 0] },
  up: { turn: 270, tag: [-34, 0] },
};

/**
 * The sign of a control that is set before the buttons are held: an arrow
 * in a ring, pointing the way the control is moved. The buttons have
 * numbers on discs; this is told apart from them at a glance.
 */
function Sign({ toward }: { toward: Direction }) {
  return (
    <>
      <circle r="9.5" fill="var(--il)" stroke="var(--acc)" strokeWidth={2} />
      <path d="M-4.5 0H4.5M1 -3.5L4.5 0L1 3.5" transform={`rotate(${ARROW[toward].turn})`} stroke="var(--acc)" strokeWidth={2} />
    </>
  );
}

/** That sign on its own, for the list under the drawing. */
export function PrepSign({ toward }: { toward: Direction }) {
  return (
    <svg aria-hidden="true" className="sign" width={22} height={22} viewBox="-11 -11 22 22" fill="none" strokeLinejoin="round" strokeLinecap="round">
      <Sign toward={toward} />
    </svg>
  );
}

/** One animation of a figure's story: its name, how long the story is, and what holds at which time. */
function frames(name: string, total: number, stops: [number, string][]): string {
  return `@keyframes ${name}{${stops.map(([at, css]) => `${Math.min(100, (at / total) * 100).toFixed(2)}%{${css}}`).join("")}}`;
}

/** Shown or hidden, at a place. */
function pose(seen: boolean, x: number, y: number): string {
  return `opacity:${seen ? 1 : 0};transform:translate(${x.toFixed(1)}px,${y.toFixed(1)}px)`;
}

interface ChordProps {
  label: string;
  camera: CameraModel;
  /** What the lamp is called. */
  lamp: string;
  /** What a view is called: "Front", "Top", "Back". */
  side: (view: string) => string;
}

/**
 * Step 4: the camera from each side that has one of the buttons, and the
 * story of starting it. A control that has to be set first is moved by a
 * finger; fingers arrive one by one to hold the three buttons; a last
 * finger works the power switch; the lamp blinks three times. The times of
 * the story are worked out here for each camera, and its animations are
 * written from them.
 */
export function ChordFigure({ label, camera, lamp, side }: ChordProps) {
  const name = "story" + useId().replace(/[^a-zA-Z0-9]/g, "");
  const prepare = camera.prepare ?? [];
  // Enlarged drawings of single controls, each with where its control is on the camera.
  const enlarged = [camera.power, ...prepare].flatMap((c) => (c.at && c.at.view !== c.view ? [{ view: c.view, at: c.at }] : []));
  const used = new Set([
    ...enlarged.flatMap((e) => [e.view, e.at.view]),
    ...prepare.map((p) => p.view),
    ...camera.chord.map((b) => b.view),
    camera.power.view,
    camera.lamp.view,
  ]);
  // The sides of the camera stand from left to right in the order of
  // SIDES. An enlarged drawing of something on one of them, named after it
  // ("top-switch"), stands where that side would.
  const rank = (v: string) => {
    const at = SIDES.indexOf(v.split("-")[0]!);
    return at < 0 ? SIDES.length : at;
  };
  const names = [...used].sort((a, b) => rank(a) - rank(b));
  // Any other enlarged drawing stands right after the view its control is
  // on; of two on the same view, the one whose control is higher comes first.
  const level = (e: (typeof enlarged)[number]) => partOf(camera, e.at).cy;
  for (const e of [...enlarged].sort((a, b) => level(b) - level(a))) {
    if (rank(e.view) < SIDES.length) continue;
    names.splice(names.indexOf(e.view), 1);
    names.splice(names.indexOf(e.at.view) + 1, 0, e.view);
  }
  const views = names.map((n) => camera.views[n]!);

  // The views stand in a row, all at one scale, with room around each
  // for the fingers and the numbers. A camera with something to set first
  // has a longer list and a longer sentence under the drawing, and is
  // drawn a little lower for it.
  const margin = 54;
  const gap = views.length > 2 ? 44 : 60;
  const top = 52;
  const span = views.reduce((sum, v) => sum + v.width, 0);
  const tall = Math.max(...views.map((v) => v.height));
  const k = Math.min(1.7, (prepare.length ? 164 : 186) / tall, (700 - 2 * margin - gap * (views.length - 1)) / span);
  const width = 2 * margin + span * k + gap * (views.length - 1);
  const placed: Record<string, Placed> = {};
  let x = margin;
  for (const view of views) {
    placed[view.name] = { view, k, x, y: top + ((tall - view.height) * k) / 2 };
    x += view.width * k + gap;
  }
  // An enlarged drawing stands at the height of its control, as far as the row lets it.
  for (const e of enlarged) {
    const own = placed[e.view]!;
    const want = spot(placed[e.at.view]!, partOf(camera, e.at)).y - (own.view.height * k) / 2;
    own.y = Math.min(Math.max(want, top), top + (tall - own.view.height) * k);
  }
  /** How far a finger reaches to come in from outside its view, over the edge on its side. */
  const reach = (at: Placed, s: Spot, from: Direction) =>
    Math.max(50, { left: s.x - at.x, right: at.x + at.view.width * k - s.x, up: s.y - at.y, down: foot(at) - s.y }[from] + 14);

  // A camera whose buttons are not known is shown at rest: where its
  // switch and its lamp are, and nothing happening.
  const held = camera.chord.length > 0;
  const buttons = camera.chord.map((b) => {
    const at = placed[b.view]!;
    const s = spot(at, partOf(camera, b));
    return { ...b, s, reach: reach(at, s, b.finger) };
  });

  // What is set first. A finger moves it: a part that turns carries the
  // control round its middle, any other control is pushed a little way.
  const firsts = prepare.map((p) => {
    const at = placed[p.view]!;
    const part = partOf(camera, p);
    const s = spot(at, part);
    const [dx, dy] = p.tag ?? ARROW[p.toward].tag;
    let [sx, sy] = [STEP[p.toward][0] * 9, STEP[p.toward][1] * 9];
    const hub = p.moves ? at.view.parts[p.moves] : undefined;
    if (hub && p.turn) {
      const a = (p.turn * Math.PI) / 180;
      const [vx, vy] = [part.cx - hub.cx, part.cy - hub.cy];
      sx = (vx * Math.cos(a) - vy * Math.sin(a) - vx) * k;
      sy = (vx * Math.sin(a) + vy * Math.cos(a) - vy) * k;
    }
    return { ...p, s, dx, dy, sx, sy, turns: !!hub, reach: p.finger ? reach(at, s, p.finger) : 0 };
  });

  // The power switch: a finger pushes its lever to the side, or presses
  // it. A collar that is drawn turning carries the lever round its middle.
  const powerAt = placed[camera.power.view]!;
  const power = spot(powerAt, partOf(camera, camera.power));
  const [onX, onY] = camera.power.tag ?? [-30, -12];
  const leverPart = camera.power.lever ? powerAt.view.parts[camera.power.lever]! : partOf(camera, camera.power);
  const lever = spot(powerAt, leverPart);
  const thumb = camera.power.finger ?? "up";
  const collar = camera.power.moves ? powerAt.view.parts[camera.power.moves] : undefined;
  let push: [number, number, number, number] | undefined;
  if (collar && camera.power.turn) {
    const a = (camera.power.turn * Math.PI) / 180;
    const [vx, vy] = [leverPart.cx - collar.cx, leverPart.cy - collar.cy];
    push = [0, 0, (vx * Math.cos(a) - vy * Math.sin(a) - vx) * k, (vx * Math.sin(a) + vy * Math.cos(a) - vy) * k];
  } else if (camera.power.lever && camera.power.toward) {
    const [ux, uy] = STEP[camera.power.toward];
    push = [-ux * 5, -uy * 5, ux * 5, uy * 5];
  }
  const light = spot(placed[camera.lamp.view]!, partOf(camera, camera.lamp));
  const captions = top + tall * k + 36;

  // The line that joins an enlarged drawing to where its control is on the
  // camera. It runs straight where the control is on the side of the camera
  // the drawing stands at; else it goes round the camera, over it or under
  // it, so that it crosses neither.
  const joins = enlarged.map((e) => {
    const own = placed[e.view]!;
    const anchor = placed[e.at.view]!;
    const place = spot(anchor, partOf(camera, e.at));
    const right = own.x > anchor.x;
    const middle = anchor.x + (anchor.view.width * k) / 2;
    const ownMiddle = own.x + (own.view.width * k) / 2;
    const neighbours = Math.abs(names.indexOf(e.view) - names.indexOf(e.at.view)) === 1;
    if (neighbours && (right ? place.x >= middle : place.x <= middle)) {
      const edge = right ? own.x : own.x + own.view.width * k;
      return { place, d: `M${place.x} ${place.y}L${edge} ${own.y + (own.view.height * k) / 2}`, reach: place.y };
    }
    const over = place.y < anchor.y + (anchor.view.height * k) / 2;
    const level = over ? Math.min(anchor.y, own.y) - 9 : Math.max(foot(anchor), foot(own), views.length > 1 ? captions + 1 : 0) + 9;
    return { place, d: `M${place.x} ${place.y}V${level}H${ownMiddle}V${over ? own.y : foot(own)}`, reach: level };
  });

  // The story, in milliseconds: what is set first, the three buttons one
  // after the other, the power switch, the lamp, and a rest before it
  // starts over.
  let t = 200;
  const firstAt = firsts.map(() => {
    const at = { in: t, at: t + 350, go: t + 500, done: t + 1000, out: t + 1300, gone: t + 1600 };
    t += 1800;
    return at;
  });
  const buttonAt = buttons.map(() => {
    const at = { in: t, at: t + 400 };
    t += 700;
    return at;
  });
  t += 300;
  const switchAt = { in: t, at: t + 400, go: t + 550, done: t + 950, out: t + 1300, gone: t + 1600 };
  const on = switchAt.done;
  const blinks = [0, 1, 2].map((i) => on + 250 + i * 380);
  const fade = blinks[2]! + 800;
  const faded = fade + 350;
  const total = faded + 250;
  const play = (what: string, easing = "ease-in-out") => `${name}${what} ${total}ms ${easing} infinite`;

  const css: string[] = [];
  if (held) {
    firsts.forEach((f, i) => {
      const at = firstAt[i]!;
      if (f.finger) {
        const away = FINGER[f.finger];
        css.push(
          frames(`${name}p${i}`, total, [
            [0, pose(false, away.dx, away.dy)],
            [at.in, pose(false, away.dx, away.dy)],
            [at.at, pose(true, 0, 0)],
            [at.go, pose(true, 0, 0)],
            [at.done, pose(true, f.sx, f.sy)],
            [at.out, pose(true, f.sx, f.sy)],
            [at.gone, pose(false, f.sx + away.dx, f.sy + away.dy)],
            [total, pose(false, f.sx + away.dx, f.sy + away.dy)],
          ]),
        );
      }
      if (f.turns) {
        css.push(
          frames(`${name}r${i}`, total, [
            [0, "transform:rotate(0deg)"],
            [at.go, "transform:rotate(0deg)"],
            [at.done, `transform:rotate(${f.turn}deg)`],
            [fade, `transform:rotate(${f.turn}deg)`],
            [faded, "transform:rotate(0deg)"],
            [total, "transform:rotate(0deg)"],
          ]),
          // The control itself is lit, where it turns with its ring.
          `.illus.${name} .view [data-part="${f.part}"]{fill:var(--acc);stroke:var(--acc)}`,
        );
      }
    });
    buttons.forEach((b, i) => {
      const at = buttonAt[i]!;
      const away = FINGER[b.finger];
      css.push(
        frames(`${name}b${i}`, total, [
          [0, pose(false, away.dx, away.dy)],
          [at.in, pose(false, away.dx, away.dy)],
          [at.at, pose(true, 0, 0)],
          [fade, pose(true, 0, 0)],
          [faded, pose(false, 0, 0)],
          [total, pose(false, away.dx, away.dy)],
        ]),
      );
    });
    // The finger on the switch: across the lever, or down on the switch and off it again.
    const away = FINGER[thumb];
    const [ax, ay, bx, by] = push ?? [away.dx * 0.36, away.dy * 0.36, 0, 0];
    if (collar) {
      css.push(
        frames(`${name}w`, total, [
          [0, "transform:rotate(0deg)"],
          [switchAt.go, "transform:rotate(0deg)"],
          [switchAt.done, `transform:rotate(${camera.power.turn}deg)`],
          [fade, `transform:rotate(${camera.power.turn}deg)`],
          [faded, "transform:rotate(0deg)"],
          [total, "transform:rotate(0deg)"],
        ]),
        // The lever is lit, where it turns with its collar.
        `.illus.${name} .view [data-part="${camera.power.lever ?? camera.power.part}"]{fill:var(--acc);stroke:var(--acc)}`,
      );
    }
    css.push(
      frames(`${name}s`, total, [
        [0, pose(false, ax + away.dx, ay + away.dy)],
        [switchAt.in, pose(false, ax + away.dx, ay + away.dy)],
        [switchAt.at, pose(true, ax, ay)],
        [switchAt.go, pose(true, ax, ay)],
        [switchAt.done, pose(true, bx, by)],
        [switchAt.out, push ? pose(true, bx, by) : pose(true, ax, ay)],
        [switchAt.gone, pose(false, (push ? bx : ax) + away.dx, (push ? by : ay) + away.dy)],
        [total, pose(false, (push ? bx : ax) + away.dx, (push ? by : ay) + away.dy)],
      ]),
      frames(`${name}on`, total, [
        [0, "fill:var(--tint)"],
        [on - 120, "fill:var(--tint)"],
        [on, "fill:var(--acc)"],
        [fade, "fill:var(--acc)"],
        [faded, "fill:var(--tint)"],
        [total, "fill:var(--tint)"],
      ]),
      `.illus.${name} .view .pwr,.illus.${name} .view .pwr *{animation:${play("on", "linear")}}`,
      frames(`${name}l`, total, [
        [0, "opacity:0"],
        ...blinks.flatMap((b): [number, string][] => [
          [b, "opacity:0"],
          [b + 40, "opacity:1"],
          [b + 200, "opacity:1"],
          [b + 240, "opacity:0"],
        ]),
        [total, "opacity:0"],
      ]),
    );
  }

  // The figure is as tall as what it holds: every height one of its marks reaches.
  const tip = (y: number, from: Direction, far: number) => (from === "up" ? y - far : from === "down" ? y + far : y);
  const reached = [
    ...views.flatMap((v) => [placed[v.name]!.y, foot(placed[v.name]!)]),
    ...buttons.flatMap((b) => {
      const y = b.s.y + (b.tag ?? FINGER[b.finger].tag)[1];
      return [y - 10, y + 10, tip(b.s.y, b.finger, b.reach)];
    }),
    ...firsts.flatMap((f) => [f.s.y + f.dy - 10, f.s.y + f.dy + 10, ...(f.finger ? [tip(f.s.y, f.finger, f.reach)] : [])]),
    power.y + onY - 10,
    ...(held ? [tip(lever.y, thumb, reach(powerAt, lever, thumb))] : []),
    ...joins.map((j) => j.reach),
    foot(placed[camera.lamp.view]!) + 16 + (camera.lamp.tag?.[1] ?? 0) + 4,
    ...(views.length > 1 ? [captions + 4] : []),
  ];
  const first = Math.min(...reached) - 8;
  const height = Math.max(...reached) + 8 - first;
  return (
    <Figure label={label} width={width} height={height} top={first} maxWidth={width} name={name}>
      <style>{css.join("")}</style>
      {views.map((view) => (
        <CameraView
          key={view.name}
          at={placed[view.name]!}
          hot={[...firsts.filter((f) => !f.turns), ...camera.chord].filter((b) => b.view === view.name).map((b) => b.part)}
          power={camera.power.view === view.name && !(collar && held) ? camera.power.part : undefined}
          resting={!held}
          turning={[
            ...firsts.flatMap((f, i) => (f.turns && f.view === view.name ? [{ part: f.moves!, turn: f.turn ?? 0, animation: play("r" + i) }] : [])),
            ...(collar && held && camera.power.view === view.name ? [{ part: camera.power.moves!, turn: camera.power.turn ?? 0, animation: play("w") }] : []),
          ]}
        />
      ))}
      {views.length > 1 &&
        views.map((view) => (
          <text key={view.name} x={placed[view.name]!.x} y={captions} fill="var(--dim)" stroke="none" fontSize={12} fontWeight={600}>
            {side(view.name)}
          </text>
        ))}

      <LampCaption s={light} under={foot(placed[camera.lamp.view]!)} text={lamp} tag={camera.lamp.tag} />

      <text x={power.x + onX} y={power.y + onY} textAnchor="middle" fill="var(--acc)" stroke="none" fontSize={12} fontWeight={700}>
        ON
      </text>

      {/* What is set first: its sign, and, where no finger shows it, an arrow the way it is moved. */}
      {firsts.map((f, i) => {
        const len = Math.hypot(f.dx, f.dy) || 1;
        const sideways = f.toward === "left" || f.toward === "right";
        return (
          <g key={i}>
            <path d={`M${f.s.x + (f.dx / len) * 8} ${f.s.y + (f.dy / len) * 8}L${f.s.x + f.dx} ${f.s.y + f.dy}`} stroke="var(--acc)" strokeWidth={1.5} />
            <g transform={`translate(${f.s.x + f.dx} ${f.s.y + f.dy})`}>
              <Sign toward={f.toward} />
            </g>
            {!f.finger && (
              <path
                d="M-11 0H11M4 -6L11 0L4 6"
                transform={`translate(${sideways ? f.s.x : f.s.right + 9} ${sideways ? f.s.bottom + 9 : f.s.y}) rotate(${ARROW[f.toward].turn})`}
                stroke="var(--acc)"
                strokeWidth={2.5}
              />
            )}
          </g>
        );
      })}

      {buttons.map((b, i) => {
        const [dx, dy] = b.tag ?? FINGER[b.finger].tag;
        const len = Math.hypot(dx, dy) || 1;
        return (
          <g key={i}>
            <path d={`M${b.s.x + (dx / len) * 11} ${b.s.y + (dy / len) * 11}L${b.s.x + dx} ${b.s.y + dy}`} stroke="var(--acc)" strokeWidth={1.5} />
            <circle cx={b.s.x + dx} cy={b.s.y + dy} r="10" fill="var(--acc)" stroke="none" />
            <text x={b.s.x + dx} y={b.s.y + dy + 4.5} textAnchor="middle" fill="#FFF" stroke="none" fontSize={13} fontWeight={700}>
              {i + 1}
            </text>
          </g>
        );
      })}

      {/* The fingers, in the order of the story. */}
      {firsts.map(
        (f, i) =>
          f.finger && (
            <g key={i} className="finger" style={{ animation: play("p" + i) }}>
              {/* It stops at the outer end of what it pushes, so that the lit control shows beyond its tip. */}
              <Finger
                x={f.s.x + STEP[f.finger][0] * ((f.s.right - f.s.left) / 2 + 4)}
                y={f.s.y + STEP[f.finger][1] * ((f.s.bottom - f.s.top) / 2 + 4)}
                from={f.finger}
                reach={f.reach}
              />
            </g>
          ),
      )}
      {buttons.map((b, i) => (
        <g key={i} className="finger" style={{ animation: play("b" + i) }}>
          <Finger x={b.s.x} y={b.s.y} from={b.finger} reach={b.reach} />
        </g>
      ))}
      {held && (
        <g className="finger" style={{ animation: play("s") }}>
          <Finger
            x={lever.x + (camera.power.lever ? STEP[thumb][0] * ((lever.right - lever.left) / 2 + 4) : 0)}
            y={lever.y + (camera.power.lever ? STEP[thumb][1] * ((lever.bottom - lever.top) / 2 + 4) : 0)}
            from={thumb}
            reach={reach(powerAt, lever, thumb)}
          />
        </g>
      )}

      {/* An enlarged drawing of a control is joined to where the control is on the camera, over the fingers: a line from a small ring there. */}
      {joins.map((j, i) => (
        <g key={i} stroke="var(--grey)" strokeWidth={1.5}>
          <path d={j.d} strokeDasharray="3 4" />
          <circle cx={j.place.x} cy={j.place.y} r="3.5" fill="var(--il)" />
        </g>
      ))}

      {/* The lamp is drawn last: on some cameras it is right beside a button, under the finger that holds it. */}
      <circle cx={light.x} cy={light.y} r="4" fill="var(--il2)" strokeWidth={1.5} />
      {held && (
        <>
          <circle cx={light.x} cy={light.y} r="10" fill="var(--ok)" fillOpacity={0.25} stroke="none" style={{ animation: play("l", "linear") }} />
          <circle cx={light.x} cy={light.y} r="4.5" fill="var(--ok)" stroke="none" style={{ animation: play("l", "linear") }} />
        </>
      )}
    </Figure>
  );
}

/** Step 5: the lamp of this camera blinks three times, then pauses. */
export function LampFigure({ label, camera, lamp }: { label: string; camera: CameraModel; lamp: string }) {
  const blink = "mBlink 2400ms steps(1, end) infinite";
  const at = fit(camera.views[camera.lamp.view]!, 50, 12, 260, 164, 1.6);
  const s = spot(at, partOf(camera, camera.lamp));
  return (
    <Figure label={label} width={360} height={212} maxWidth={400}>
      <CameraView at={at} />
      <circle cx={s.x} cy={s.y} r="10" stroke="var(--ok)" strokeWidth={1.5} style={{ animation: blink }} />
      <circle cx={s.x} cy={s.y} r="4.5" fill="var(--ok)" stroke="none" style={{ animation: blink }} />
      <LampCaption s={s} under={foot(at)} text={lamp} tag={camera.lamp.tag} />
    </Figure>
  );
}

/** Step 6: the camera on a USB cable to the computer; the cable is dashed until the camera is found. */
export function UsbFigure({ label, camera, found }: { label: string; camera: CameraModel; found: boolean }) {
  const color = found ? "var(--ok)" : "var(--acc)";
  // The computer stands on the side of the camera its connector is on.
  const right = camera.usb.from === "right";
  const at = fit(camera.views[camera.usb.view]!, right ? 10 : 194, 14, 236, 162, 1.5, right ? "right" : "left");
  const s = spot(at, partOf(camera, camera.usb));
  const plug = right ? s.right : s.left - 10;
  const from = right ? plug + 10 : plug;
  // The cable ends under the computer, which is drawn over it: the plug moves, and its end there is not seen to.
  const to = right ? 322 : 118;
  const bend = right ? 22 : -22;
  return (
    <Figure label={label} width={440} height={190} maxWidth={480}>
      <CameraView at={at} />
      {/* Until the camera is found, the plug keeps going into the connector. */}
      <g style={{ animation: found ? "none" : "mPlug 2600ms ease-in-out infinite", ["--dx" as string]: (right ? 12 : -12) + "px" }}>
        <rect x={plug} y={s.y - 4} width="10" height="8" rx="2" fill={color} stroke={color} />
        <path
          d={`M${from} ${s.y}C${from + bend} ${s.y} ${to - bend} 102 ${to} 102`}
          stroke={color}
          strokeWidth={2.5}
          strokeDasharray={found ? "none" : "6 6"}
          style={{ animation: found ? "none" : "mDash 700ms linear infinite" }}
        />
      </g>
      <g transform={`translate(${right ? 302 : 10},46)`}>
        <rect x="14" y="0" width="100" height="68" rx="6" fill="var(--il)" />
        <path d="M0 86H128L118 74H10Z" fill="var(--il)" />
      </g>
    </Figure>
  );
}
