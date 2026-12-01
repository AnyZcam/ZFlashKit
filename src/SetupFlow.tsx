// Setup, in six steps: choose the camera, prepare the memory card on this
// computer, put the card and a battery in the camera, start the camera in
// firmware mode, check its lamp, and connect it over USB.
import { useEffect, useState, type ReactNode } from "react";
import type { Backend } from "./backend";
import { buttonName, buttonTitle, byChip, cameraOf, cardName, powerTitle, prepIntro, prepTitle } from "./cameras";
import { t } from "./i18n";
import { BatteryFigure, CardReaderFigure, ChordFigure, LampFigure, ModelIcon, PrepSign, SlotFigure, UsbFigure } from "./illustrations";
import { Log, Setup } from "./mygo";
import { Bar, Icon, Status, type StatusKind } from "./ui";
import { sideName } from "./words";

interface Props {
  backend: Backend;
  step: number;
  /** The camera connected while the last step waits for it. */
  found: boolean;
  model: string;
  onModel: (model: string) => void;
  onStep: (step: number) => void;
  onRescan: () => void;
  onDone: () => void;
}

function Heading({ title, body, gap = 12, children }: { title: string; body: string; gap?: number; children?: ReactNode }) {
  return (
    <div className="col" style={{ gap }}>
      <span className="title">{title}</span>
      <span className="body">{body}</span>
      {children}
    </div>
  );
}

function Back({ onClick }: { onClick: () => void }) {
  return (
    <button type="button" className="btn" onClick={onClick}>
      {t.back()}
    </button>
  );
}

function Continue({ enabled = true, onClick }: { enabled?: boolean; onClick: () => void }) {
  return (
    <button type="button" className="btn primary" disabled={!enabled} onClick={onClick}>
      {t.cont()}
    </button>
  );
}

/** A line of the memory card step: its mark, what it says, and what goes at its end. */
function CheckRow({ kind, text, basis, children }: { kind: StatusKind; text: string; basis?: number; children?: ReactNode }) {
  return (
    <div className={"row" + (basis ? " wrap" : "")}>
      <Status kind={kind} />
      <span style={{ flex: basis ? `1 1 ${basis}px` : undefined, minWidth: 0, color: kind === "idle" ? "var(--dim)" : "var(--ink)" }}>{text}</span>
      {children}
    </div>
  );
}

export function SetupFlow({ backend, step, found, model, onModel, onStep, onRescan, onDone }: Props) {
  const { card, info } = backend;
  const [lampNo, setLampNo] = useState(false);
  const go = (n: number) => {
    setLampNo(false);
    onStep(n);
  };

  // The camera being set up: its card, its slot, its buttons and its
  // drawings are those of its folder in cameras/.
  const cam = cameraOf(backend.chosenModel) ?? cameraOf(model);
  // Without it there is nothing to show after the first step: back to it.
  useEffect(() => {
    if (step > 0 && !cam) onStep(0);
  }, [step, cam, onStep]);
  const sd = cam?.card.kind === "sd";
  const cardKind = cardName(cam?.card.kind ?? "cfb");
  const slot = cam?.card.slots[cam.card.use]?.label ?? "";
  const buttons = (cam?.chord ?? []).map((b) => buttonName(b));
  const [buttonA = "", buttonB = "", buttonC = ""] = buttons;
  // What has to be set on the camera before the buttons are held, said first.
  const prepare = cam?.prepare ?? [];
  const first = cam ? prepIntro(cam) : "";

  // The memory card step, as the Go side reports it.
  const unmounted = card.unmount === "done";
  const cardReady = (card.card === "mbr" || card.card === "added") && card.copy === "done" && unmounted;
  const cardOut = card.card === "wait" || (!card.present && unmounted);
  const ejecting = card.present && unmounted;
  const table: Record<string, [StatusKind, string]> = {
    wait: ["idle", t.rtWait()],
    reading: ["spin", t.rtReading()],
    mbr: ["ok", t.rtMbr()],
    gpt: ["warn", t.rtGpt()],
    adding: ["spin", t.rtAdding()],
    added: ["ok", t.rtAdded()],
    format: ["warn", t.rtFormat()],
  };
  const [tableKind, tableText] = table[card.card] ?? table.wait!;
  const copy: Record<string, [StatusKind, string]> = {
    idle: ["idle", t.rzIdle()],
    dl: ["spin", t.rzDl()],
    dlfail: ["warn", t.rzFail()],
    run: ["spin", t.rzRun()],
    done: ["ok", t.rzDone()],
  };
  const [copyKind, copyText] = copy[card.copy] ?? copy.idle!;
  const copying = card.copy === "run" || card.copy === "dl";
  const eject: [StatusKind, string] =
    card.unmount === "run" ? ["spin", t.ruRun()] : unmounted ? ["ok", t.ruDone()] : ["idle", t.ruIdle()];
  const cardAlt = card.card === "wait" ? t.cardAltWait() : unmounted ? (card.present ? t.cardAltDone() : t.cardAltOut()) : t.cardAltBusy();

  return (
    <div className="page" style={{ gap: 30 }}>
      <div className="ob-head">
        <span>{t.obHead(String(step + 1))}</span>
        <span aria-hidden="true" className="ob-dots">
          {[0, 1, 2, 3, 4, 5].map((n) => (
            <span key={n} className={n === step ? "now" : n < step ? "past" : ""} />
          ))}
        </span>
      </div>

      {step === 0 && (
        <div className="page">
          <Heading title={t.s1Title()} body={t.s1Body()} />
          {/* The cameras by processor. A model is offered once its folder in
              cameras/ could be read; the planned ones are shown, greyed out,
              and say on hover and on focus that they are not there yet. */}
          <div className="chips">
            {byChip(info.models).map((g) => (
              <div key={g.chip} role="group" aria-label={g.chip} className="chip">
                <span className="section-head">{g.chip}</span>
                <div className="models">
                  {g.offered.map((c) => (
                    <button key={c.id} type="button" className="model" aria-pressed={backend.chosenModel === c.id} onClick={() => onModel(c.id)}>
                      <ModelIcon camera={c} />
                      <span>{c.name}</span>
                      <Icon name="tick" className="tick" size={16} width={2.8} stroke="transparent" />
                    </button>
                  ))}
                  {g.planned.map((c) => (
                    <button key={c.id} type="button" className="model planned" aria-disabled="true" aria-describedby={"soon-" + c.id}>
                      <ModelIcon camera={c} />
                      <span>{c.name}</span>
                      <span role="tooltip" id={"soon-" + c.id} className="tip">
                        {t.soonTip()}
                      </span>
                    </button>
                  ))}
                </div>
              </div>
            ))}
          </div>
          <div className="spacer" />
          <div className="actions end">
            <Continue enabled={!!cameraOf(backend.chosenModel)} onClick={() => go(1)} />
          </div>
        </div>
      )}

      {step === 1 && card.card !== "error" && (
        <div className="page" style={{ gap: 22 }}>
          <div className="card figure" style={{ padding: 20 }}>
            <CardReaderFigure label={cardAlt} sd={sd} waiting={card.card === "wait"} out={cardOut} ejecting={ejecting} />
          </div>
          {/* Once the card is unmounted, all that is left is to take it out; then it is ready. */}
          <Heading
            title={!unmounted ? t.s2Title(cardKind) : card.present ? t.s2TitleOut() : t.s2TitleDone()}
            body={!unmounted ? t.s2Body(cardKind, cam?.name ?? model) : card.present ? t.s2BodyOut() : t.s2BodyDone()}
            gap={10}
          >
            {!unmounted && (
              <span style={{ display: "flex", alignItems: "flex-start", gap: 8, fontWeight: 600 }}>
                <Icon name="warn" size={20} stroke="var(--warn)" width={2} style={{ marginTop: 1 }} />
                <span>{t.s2Card()}</span>
              </span>
            )}
          </Heading>
          <div className="group">
            <CheckRow kind={card.card === "wait" ? "spin" : "ok"} text={card.card === "wait" ? t.rcWait() : t.rcOk(card.kind)} basis={card.name ? 200 : undefined}>
              {/* Which of the computer's disks this is, as its reader names it. */}
              {card.card !== "wait" && card.name && (
                <span className="small dim" style={{ minWidth: 0, overflowWrap: "anywhere" }}>
                  {card.name}
                </span>
              )}
            </CheckRow>
            <CheckRow kind={tableKind} text={tableText} basis={240}>
              {card.card === "gpt" && (
                <button type="button" className="btn small" onClick={() => Setup.addMBR()}>
                  {t.addMbr()}
                </button>
              )}
              {card.card === "format" && (
                <button type="button" className="btn small" onClick={onRescan}>
                  {t.checkAgain()}
                </button>
              )}
            </CheckRow>
            <CheckRow kind={copyKind} text={copyText} basis={220}>
              {card.copy === "dlfail" && (
                <button type="button" className="btn small" onClick={() => Setup.chooseOS().catch(() => {})}>
                  {t.chooseFile()}
                </button>
              )}
              {copying && (
                <span style={{ flex: "1 1 180px", minWidth: 0, display: "flex", alignItems: "center", gap: 10 }}>
                  <Bar percent={card.percent} label={copyText} style={{ flexGrow: 1 }} />
                  <span className="nums dim" style={{ flex: "0 0 44px", textAlign: "end" }}>
                    {card.percent}%
                  </span>
                </span>
              )}
            </CheckRow>
            <CheckRow kind={eject[0]} text={eject[1]} />
          </div>
          <div className="grow" />
          <div className="actions">
            <Back onClick={() => go(0)} />
            <Continue enabled={cardReady} onClick={() => go(2)} />
          </div>
        </div>
      )}

      {step === 1 && card.card === "error" && (
        <div className="page center">
          <Icon name="warn" size={56} stroke="var(--bad)" width={1.5} />
          <span className="title" style={{ marginTop: 4 }}>
            {t.errTitle()}
          </span>
          <span className="body" style={{ maxWidth: 400 }}>
            {t.errBody()}
          </span>
          <button type="button" className="btn primary" style={{ marginTop: 20 }} onClick={onRescan}>
            {t.tryAgain()}
          </button>
        </div>
      )}

      {step === 2 && cam && (
        <div className="page">
          <div className="figures">
            <figure className="card">
              <SlotFigure label={slot ? t.slotAlt(cardKind, slot) : t.slotAltOne(cardKind)} camera={cam} />
              <figcaption>{slot ? t.slotText(cardKind, slot) : t.slotTextOne(cardKind)}</figcaption>
            </figure>
            <figure className="card">
              <BatteryFigure label={t.battAlt()} full={t.full()} camera={cam} />
              <figcaption>{t.battCap()}</figcaption>
            </figure>
          </div>
          <Heading title={t.s3Title()} body={t.s3Body()} />
          <div className="spacer" />
          <div className="actions">
            <Back onClick={() => go(1)} />
            <Continue onClick={() => go(3)} />
          </div>
        </div>
      )}

      {step === 3 && cam && (
        <div className="page">
          <div className="card figure stack">
            <ChordFigure
              label={buttons.length === 3 ? first + t.chordAlt(cam.name, buttonA, buttonB, buttonC) : t.chordAltNone(cam.name)}
              camera={cam}
              lamp={t.lamp()}
              side={sideName}
            />
            {/* Which sign is which control, and which number is which button. */}
            {buttons.length > 0 && (
              <ul role="list" className="legend">
                {prepare.map((p, i) => (
                  <li key={"first" + i}>
                    <PrepSign toward={p.toward} />
                    {prepTitle(p)}
                  </li>
                ))}
                {cam.chord.map((b, i) => (
                  <li key={i}>
                    <span aria-hidden="true" className="num">
                      {i + 1}
                    </span>
                    {buttonTitle(b)}
                  </li>
                ))}
                {/* The switch the last finger works, marked as in the drawing. */}
                <li>
                  <span aria-hidden="true" className="on">
                    ON
                  </span>
                  {powerTitle()}
                </li>
              </ul>
            )}
          </div>
          <Heading title={t.s4Title()} body={buttons.length === 3 ? first + t.s4Body(buttonA, buttonB, buttonC) : t.s4NoChord(cam.name)} />
          <div className="grow" />
          <div className="actions">
            <Back onClick={() => go(2)} />
            <Continue onClick={() => go(4)} />
          </div>
        </div>
      )}

      {step === 4 && cam && (
        <div className="page">
          <div className="card figure">
            <LampFigure label={t.lampAlt()} camera={cam} lamp={t.lamp()} />
          </div>
          <Heading title={t.s5Title()} body={t.s5Body()} />
          {lampNo && (
            <div className="note">
              <span>{t.lampNoNote()}</span>
              <button type="button" className="btn small" style={{ boxShadow: "none" }} onClick={() => go(3)}>
                {t.tryAgain()}
              </button>
            </div>
          )}
          <div className="grow" />
          <div className="actions wrap">
            <Back onClick={() => go(3)} />
            <div style={{ display: "flex", gap: 12 }}>
              <button
                type="button"
                className="btn"
                onClick={() => {
                  setLampNo(true);
                  Log.add("setup: lamp not blinking", "warn");
                }}
              >
                {t.no()}
              </button>
              <button type="button" className="btn primary" onClick={() => go(5)}>
                {t.yes()}
              </button>
            </div>
          </div>
        </div>
      )}

      {step === 5 && cam && (
        <div className="page">
          <div className="card figure" style={{ padding: "16px 20px" }}>
            <UsbFigure label={t.usbAlt()} camera={cam} found={found} />
          </div>
          <Heading title={t.s6Title()} body={t.s6Body()} />
          <div className="col" style={{ gap: 12 }}>
            <div className="card row tall">
              <Status kind={found ? "ok" : "spin"} />
              <span aria-live="polite">{found ? t.usbFound(cameraOf(backend.camera.model)?.name ?? (backend.camera.model || model)) : t.usbWait()}</span>
            </div>
            {found && (
              <p className="small dim" style={{ margin: 0, padding: "0 4px", animation: "mIn 200ms ease-out" }}>
                {t.tip()}
              </p>
            )}
          </div>
          <div className="grow" />
          <div className="actions">
            <Back onClick={() => go(4)} />
            <Continue enabled={found} onClick={onDone} />
          </div>
        </div>
      )}
    </div>
  );
}
