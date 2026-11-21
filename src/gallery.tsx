// Every camera of ../cameras in every drawing of setup, on one page: for
// whoever draws or changes a camera. `npm run dev:web` serves it at
// /gallery.html; the app does not include it.
//
//   ?camera=Z8     one camera only
//   ?still         the drawings held still, each at the end of its story
//   ?end           with ?still: the card of the slot drawing where its way ends
//   ?parts         the parts of each view, outlined and named
//   ?lang=ja       the words in another language
import { createRoot } from "react-dom/client";
import { buttonName, buttonTitle, cameras, cardName, powerTitle, prepIntro, prepTitle, problems, type CameraModel, type View } from "./cameras";
import { BatteryFigure, CardReaderFigure, ChordFigure, LampFigure, ModelIcon, PrepSign, SlotFigure, UsbFigure } from "./illustrations";
import { messagesIn } from "./locales";
import { sideName } from "./words";

const query = new URLSearchParams(location.search);
const only = query.get("camera");
const t = messagesIn(query.get("lang") ?? "en");
const showParts = query.has("parts");

/** A view as its file draws it, at four units to the millimetre, with its parts marked. */
function Sheet({ view }: { view: View }) {
  const k = 4;
  return (
    <figure style={{ margin: 0 }}>
      <svg
        className="illus"
        viewBox={`${-10} ${-10} ${view.width + 20} ${view.height + 20}`}
        width={(view.width + 20) * k}
        height={(view.height + 20) * k}
        fill="none"
        stroke="var(--ink)"
        strokeWidth={2}
        strokeLinejoin="round"
        strokeLinecap="round"
        style={{ width: (view.width + 20) * k, maxWidth: "none" }}
      >
        <rect x="0" y="0" width={view.width} height={view.height} stroke="var(--bd2)" strokeWidth={1} strokeDasharray="4 4" vectorEffect="non-scaling-stroke" />
        <g className="view" dangerouslySetInnerHTML={{ __html: view.markup }} />
        {showParts &&
          Object.entries(view.parts).map(([id, p]) => (
            <g key={id}>
              <rect x={p.x} y={p.y} width={p.w} height={p.h} stroke="#e0218a" strokeWidth={1} vectorEffect="non-scaling-stroke" />
              <text x={p.x + p.w + 0.6} y={p.cy + 1} fill="#e0218a" stroke="none" fontSize={2.6}>
                {id}
              </text>
            </g>
          ))}
      </svg>
      <figcaption className="small dim">
        {view.name}.svg · {view.width} × {view.height} mm · {Object.keys(view.parts).join(", ")}
      </figcaption>
    </figure>
  );
}

function Camera({ camera }: { camera: CameraModel }) {
  const { card } = camera;
  const slot = card.slots[card.use]!;
  const names = camera.chord.map((b) => buttonName(b, t));
  return (
    <section className="col" style={{ gap: 18 }}>
      <h2 style={{ margin: 0, display: "flex", alignItems: "center", gap: 16 }}>
        <span className="model" aria-pressed="false" style={{ minHeight: 0, padding: 12, cursor: "default" }}>
          <ModelIcon camera={camera} />
        </span>
        <span className="model" aria-pressed="true" style={{ minHeight: 0, padding: 12, cursor: "default" }}>
          <ModelIcon camera={camera} />
        </span>
        {camera.name}
        <span className="small dim" style={{ fontWeight: 400 }}>
          {camera.support} · {cardName(card.kind)} card{slot.label ? ", slot " + slot.label : ""} · {camera.battery.name}
        </span>
      </h2>

      <div style={{ display: "flex", flexWrap: "wrap", gap: 18, alignItems: "flex-start" }}>
        <figure className="card" style={{ margin: 0, padding: 20, width: 320 }}>
          <SlotFigure label="slot" camera={camera} />
          <figcaption className="small dim">{slot.label ? t.slotText(cardName(card.kind), slot.label) : t.slotTextOne(cardName(card.kind))}</figcaption>
        </figure>
        <figure className="card" style={{ margin: 0, padding: 20, width: 320 }}>
          <BatteryFigure label="battery" full={t.full()} camera={camera} />
          <figcaption className="small dim">{t.battCap()}</figcaption>
        </figure>
        <figure className="card" style={{ margin: 0, padding: 20, width: 400 }}>
          <LampFigure label="lamp" camera={camera} lamp={t.lamp()} />
        </figure>
        <figure className="card" style={{ margin: 0, padding: 20, width: 400 }}>
          <UsbFigure label="usb" camera={camera} found={false} />
        </figure>
        <figure className="card" style={{ margin: 0, padding: 20, width: 330 }}>
          <CardReaderFigure label="card" sd={card.kind === "sd"} waiting={false} out={false} ejecting={false} />
        </figure>
      </div>

      <div className="card figure stack" style={{ width: 700, boxSizing: "border-box" }}>
        <ChordFigure label="chord" camera={camera} lamp={t.lamp()} side={(v) => sideName(v, t)} />
        {names.length > 0 && (
          <ul role="list" className="legend">
            {(camera.prepare ?? []).map((p, i) => (
              <li key={"first" + i}>
                <PrepSign toward={p.toward} />
                {prepTitle(p, t)}
              </li>
            ))}
            {camera.chord.map((b, i) => (
              <li key={i}>
                <span className="num">{i + 1}</span>
                {buttonTitle(b, t)}
              </li>
            ))}
            <li>
              <span className="on">ON</span>
              {powerTitle(t)}
            </li>
          </ul>
        )}
      </div>
      <p className="body" style={{ margin: 0, maxWidth: 700 }}>
        {names.length === 3 ? prepIntro(camera, t) + t.s4Body(names[0]!, names[1]!, names[2]!) : t.s4NoChord(camera.name)}
      </p>

      <div style={{ display: "flex", flexWrap: "wrap", gap: 18, alignItems: "flex-start" }}>
        {Object.values(camera.views).map((view) => (
          <Sheet key={view.name} view={view} />
        ))}
      </div>
    </section>
  );
}

function Gallery() {
  const shown = cameras.filter((c) => !only || c.id === only);
  return (
    <div className={query.has("still") ? (query.has("end") ? "still end" : "still") : ""} style={{ padding: 24, display: "flex", flexDirection: "column", gap: 48, color: "var(--ink)", background: "var(--win)", minHeight: "100vh", boxSizing: "border-box" }}>
      {problems.map((p) => (
        <p key={p} style={{ margin: 0, color: "var(--bad)", fontWeight: 600 }}>
          {p}
        </p>
      ))}
      {shown.map((c) => (
        <Camera key={c.id} camera={c} />
      ))}
      {shown.length === 0 && <p>No camera to show.</p>}
    </div>
  );
}

document.documentElement.style.height = "auto";
document.body.style.height = "auto";
document.body.style.overflow = "auto";
createRoot(document.getElementById("root")!).render(<Gallery />);
