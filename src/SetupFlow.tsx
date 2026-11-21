// Setup, in six steps: choose the camera, prepare the memory card on this
// computer, put the card and a battery in the camera, start the camera in
// firmware mode, check its lamp, and connect it over USB.
import { useState, type ReactNode } from "react";
import type { Backend } from "./backend";
import { t } from "./i18n";
import { BatteryFigure, CardReaderFigure, ChordFigure, LampFigure, SlotFigure, UsbFigure } from "./illustrations";
import { Log, Setup } from "./mygo";
import { Bar, Icon, Status, type StatusKind } from "./ui";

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

  const sd = card.kind === "SD";
  const slot = sd ? "2" : "1";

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
          <div role="group" aria-label={t.camera()} className="models">
            {info.models.map((m) => (
              <button key={m} type="button" className="model" aria-pressed={backend.chosenModel === m} onClick={() => onModel(m)}>
                <Icon name="camera" className="cam" size={36} width={1.4} cap={false} stroke="var(--ink2)" />
                <span>{m}</span>
                <Icon name="tick" className="tick" size={16} width={2.8} stroke="transparent" />
              </button>
            ))}
          </div>
          <div className="spacer" />
          <div className="actions end">
            <Continue enabled={!!backend.chosenModel} onClick={() => go(1)} />
          </div>
        </div>
      )}

      {step === 1 && card.card !== "error" && (
        <div className="page" style={{ gap: 22 }}>
          <div className="card figure" style={{ padding: 20 }}>
            <CardReaderFigure label={cardAlt} sd={sd} waiting={card.card === "wait"} out={cardOut} ejecting={ejecting} />
          </div>
          <Heading title={t.s2Title()} body={t.s2Body()} gap={10}>
            <span style={{ display: "flex", alignItems: "flex-start", gap: 8, fontWeight: 600 }}>
              <Icon name="warn" size={20} stroke="var(--warn)" width={2} style={{ marginTop: 1 }} />
              <span>{t.s2Card()}</span>
            </span>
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

      {step === 2 && (
        <div className="page">
          <div className="figures">
            <figure className="card">
              <SlotFigure label={t.slotAlt(slot)} sd={sd} />
              <figcaption>{t.slotText(sd ? "SD" : "CFB", slot)}</figcaption>
            </figure>
            <figure className="card">
              <BatteryFigure label={t.battAlt()} full={t.full()} />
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

      {step === 3 && (
        <div className="page">
          <div className="card figure">
            <ChordFigure label={t.chordAlt()} lamp={t.lamp()} />
          </div>
          <Heading title={t.s4Title()} body={t.s4Body()} />
          <div className="grow" />
          <div className="actions">
            <Back onClick={() => go(2)} />
            <Continue onClick={() => go(4)} />
          </div>
        </div>
      )}

      {step === 4 && (
        <div className="page">
          <div className="card figure">
            <LampFigure label={t.lampAlt()} lamp={t.lamp()} />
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

      {step === 5 && (
        <div className="page">
          <div className="card figure" style={{ padding: "16px 20px" }}>
            <UsbFigure label={t.usbAlt()} found={found} />
          </div>
          <Heading title={t.s6Title()} body={t.s6Body()} />
          <div className="col" style={{ gap: 12 }}>
            <div className="card row tall">
              <Status kind={found ? "ok" : "spin"} />
              <span aria-live="polite">{found ? t.usbFound(model) : t.usbWait()}</span>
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
