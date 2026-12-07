// A firmware operation (install, revert or flash): choosing what it works
// from and checking the camera, then the job as it runs, and how it ended.
import { useEffect, useState } from "react";
import { formatDuration, formatSize, type Op } from "./backend";
import { modelName } from "./cameras";
import { t } from "./i18n";
import { App, Camera, Log, type CameraState, type CardFile, type ImageFile, type JobState, type PluginFile } from "./mygo";
import { Bar, Icon, Status, type StatusKind } from "./ui";
import { failureWords, opWords, stageLabel } from "./words";

/** What the user chose before starting: what the job works from, and their word to keep the camera on. */
export interface Selection {
  /** An install: a plugin file of this computer, or the name of one on the camera's card. */
  local: PluginFile | null;
  card: string;
  /** A flash: its firmware images, either or both. */
  main: ImageFile | null;
  nand: ImageFile | null;
  ack: boolean;
}

export const noSelection: Selection = { local: null, card: "", main: null, nand: null, ack: false };

interface Props {
  op: Op;
  job: JobState;
  camera: CameraState;
  /** The plugin files on the camera's card, or null while they are read. */
  plugins: CardFile[] | null;
  selection: Selection;
  /** Changes the selection, from what it is at that moment. */
  onSelection: (change: (s: Selection) => Selection) => void;
  onStart: () => void;
  /** Puts the job away, and leaves the operation. */
  onFinish: () => void;
  /** Puts the job away, and stays to try again. */
  onRetry: () => void;
  /** Goes to another operation. */
  onGo: (op: Op) => void;
}

/** A line of what was checked before a job: its mark and what it says. */
interface Check {
  kind: StatusKind;
  text: string;
  color?: string;
}

function Checks({ checks }: { checks: Check[] }) {
  return (
    <div className="col" style={{ gap: 12 }}>
      <div className="section-head">{t.beforeStart()}</div>
      <div className="group">
        {checks.map((check, i) => (
          <div key={i} className="row">
            <Status kind={check.kind} warnColor={check.color} />
            <span>{check.text}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

/**
 * The foot of a page that starts a job: the user's word, and the button.
 * It stays at the foot of the window, as the buttons of setup do: what a
 * page has too much of goes under it.
 */
function StartBar({ ack, onAck, label, enabled, onStart }: { ack: boolean; onAck: (ack: boolean) => void; label: string; enabled: boolean; onStart: () => void }) {
  return (
    <div className="actions wrap foot" style={{ alignItems: "center", gap: "12px 20px" }}>
      <label className="ack">
        <input type="checkbox" checked={ack} onChange={(e) => onAck(e.target.checked)} />
        <span>{t.ack()}</span>
      </label>
      <button
        type="button"
        className="btn primary"
        style={{ marginInlineStart: "auto", padding: "0 16px", boxShadow: "0 1px 1px rgba(0, 0, 0, 0.06)" }}
        disabled={!enabled || !ack}
        onClick={onStart}
      >
        {label}
      </button>
    </div>
  );
}

/** How long the job has run, counted while the page shows. */
function Elapsed({ since }: { since: number }) {
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return <span className="nums dim">{formatDuration(now - since)}</span>;
}

/** The job as it runs. */
function Running({ op, job, recovering }: { op: Op; job: JobState; recovering: boolean }) {
  const words = opWords(op, recovering);
  const at = job.stages.indexOf(job.stage);
  // A count is shown where it moves: the camera gives a total of units from
  // early on, and counts them in the stages that go through them.
  const known = job.total > 0 && (job.done > 0 || job.stage === "write");
  const count = !known ? "" : job.bytes ? t.bytesOf(formatSize(job.done), formatSize(job.total)) : t.unitsOf(String(job.done), String(job.total));
  const stop = () => Camera.stop().catch((err) => Log.add("stop: " + err.message, "warn"));
  return (
    <div className="page">
      <div className="col" style={{ gap: 14 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "baseline", gap: 16 }}>
          <span style={{ fontSize: 19, fontWeight: 600 }}>{words.ing}</span>
          <span className="nums dim">{job.percent}%</span>
        </div>
        <Bar percent={job.percent} label={t.progress()} />
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "baseline", gap: 16 }}>
          <span className="mono dim" style={{ overflowWrap: "anywhere" }}>
            {job.file}
          </span>
          <span style={{ display: "flex", gap: 14, flexShrink: 0 }}>
            <span className="nums dim" aria-live="off">
              {count}
            </span>
            <Elapsed since={job.startedAt} />
          </span>
        </div>
      </div>

      {job.legs && job.legs.length > 1 && (
        <div className="group">
          {job.legs.map((leg) => (
            <div key={leg.region} className="row" style={{ gap: 14 }}>
              <span style={{ flex: "0 0 130px" }}>{leg.region === "main" ? t.legMain() : t.legNand()}</span>
              <Bar percent={leg.total > 0 ? Math.round((100 * leg.done) / leg.total) : 0} label={leg.region === "main" ? t.legMain() : t.legNand()} style={{ flexGrow: 1 }} />
              <span className="nums dim small" style={{ flex: "0 0 auto", minWidth: 120, textAlign: "end" }}>
                {leg.total > 0 ? t.unitsOf(String(leg.done), String(leg.total)) : ""}
              </span>
            </div>
          ))}
        </div>
      )}

      <div className="group">
        {job.stages.map((stage, i) => (
          <div key={stage} className="row" style={{ minHeight: 56, padding: "11px 20px" }}>
            <Status kind={i < at ? "ok" : i === at ? "spin" : "idle"} />
            <span className="grow" style={{ color: i > at ? "var(--dim)" : "var(--ink)" }}>
              {stageLabel(op, stage)}
            </span>
          </div>
        ))}
      </div>

      {job.lost ? (
        <div className="note" role="status">
          <span>{t.lostNow()}</span>
          <button type="button" className="btn small" style={{ boxShadow: "none" }} onClick={stop}>
            {t.stopWaiting()}
          </button>
        </div>
      ) : (
        <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", alignItems: "center", gap: "10px 16px", minHeight: 38 }}>
          <span style={{ display: "flex", alignItems: "center", gap: 8, color: "var(--warnt)" }}>
            <Icon name="warn" size={16} stroke="var(--warn)" width={2} cap={false} />
            <span>{t.dontDisc()}</span>
          </span>
          {job.canStop && (
            <button type="button" className="btn" disabled={job.stopping} onClick={stop}>
              {job.stopping ? t.stopping() : t.stop()}
            </button>
          )}
        </div>
      )}
    </div>
  );
}

/** How a job failed, and what to do next. */
function Failed({ job, camera, onFinish, onRetry, onGo }: { job: JobState; camera: CameraState; onFinish: () => void; onRetry: () => void; onGo: (op: Op) => void }) {
  const { title, body } = failureWords(job);
  // What the camera says of itself now decides what is offered: a camera
  // left with an interrupted write is recovered, whatever the job said.
  const interrupted = camera.plugin.state === "interrupted" && job.op !== "flash";
  const next: { label: string; run: () => void } | null = interrupted
    ? { label: t.recoverNow(), run: () => onGo("revert") }
    : job.class === "refused" && job.reason === "occupied"
      ? { label: t.goRestore(), run: () => onGo("revert") }
      : job.class === "internal"
        ? { label: t.reportBug(), run: () => Log.report() }
        : job.class === "not-started" || job.class === "refused" || job.class === "stopped" || (job.class === "interrupted" && job.op === "flash")
          ? { label: t.tryAgain(), run: onRetry }
          : null;
  return (
    <div className="page center">
      <Icon name="warn" size={56} stroke={job.class === "stopped" ? "var(--grey)" : "var(--bad)"} width={1.5} />
      <span style={{ fontSize: 21, fontWeight: 600, marginTop: 4 }}>{title}</span>
      <span className="body" style={{ maxWidth: 420 }}>
        {body}
      </span>
      {job.detail && (
        <span className="mono dim small" style={{ maxWidth: 460, overflowWrap: "anywhere", userSelect: "text", WebkitUserSelect: "text" }}>
          {job.detail}
        </span>
      )}
      <div style={{ display: "flex", gap: 12, marginTop: 20 }}>
        <button type="button" className={"btn" + (next ? "" : " primary")} style={{ padding: "0 22px" }} onClick={onFinish}>
          {t.ok()}
        </button>
        {next && (
          <button type="button" className="btn primary" style={{ padding: "0 22px" }} onClick={next.run}>
            {next.label}
          </button>
        )}
      </div>
    </div>
  );
}

export function Operation({ op, job, camera, plugins, selection, onSelection, onStart, onFinish, onRetry, onGo }: Props) {
  // A revert of a camera whose job was cut short is a recovery.
  const recovering = op === "revert" && camera.plugin.state === "interrupted";
  const words = opWords(op, recovering);

  if (job.phase === "run") return <Running op={op} job={job} recovering={recovering} />;

  if (job.phase === "done") {
    return (
      <div className="page center">
        <Icon name="done" size={56} stroke="var(--ok)" width={1.5} />
        <span style={{ fontSize: 21, fontWeight: 600, marginTop: 4 }}>{words.done}</span>
        <span className="dim" style={{ maxWidth: 360 }}>
          {words.doneBody}
        </span>
        <button type="button" className="btn primary shadow" style={{ padding: "0 28px", marginTop: 20 }} onClick={onFinish}>
          {t.ok()}
        </button>
      </div>
    );
  }

  if (job.phase === "failed") return <Failed job={job} camera={camera} onFinish={onFinish} onRetry={onRetry} onGo={onGo} />;

  const ack = (on: boolean) => onSelection((s) => ({ ...s, ack: on }));
  const usb: Check = { kind: "ok", text: t.ckUsb() };
  const card: Check = camera.cardReady ? { kind: "ok", text: t.ckCard() } : { kind: "warn", text: t.ckCardNo(), color: "var(--bad)" };

  if (op === "revert") {
    const plugin = camera.plugin;
    const rows: [string, string][] = [[t.patchLabel(), plugin.name || t.unknown()]];
    if (plugin.units > 0) rows.push([t.rowSize(), t.unitsN(String(plugin.units))]);
    if (plugin.appliedAt > 0) rows.push([t.applied(), new Date(plugin.appliedAt * 1000).toLocaleString()]);
    if (recovering && plugin.units > 0) rows.push([t.rowWritten(), t.unitsOf(String(plugin.done), String(plugin.units))]);
    const checks: Check[] = [usb, plugin.revertable ? { kind: "ok", text: t.ckRevertable() } : { kind: "warn", text: t.ckNotRevertable(), color: "var(--bad)" }];
    return (
      <div className="page">
        <p className="body" style={{ margin: 0 }}>
          {words.desc}
        </p>
        <div className="col" style={{ gap: 12 }}>
          <div className="section-head">{t.installed()}</div>
          <div className="group">
            {rows.map(([key, value]) => (
              <div key={key} className="row between">
                <span>{key}</span>
                <span className="dim" style={{ overflowWrap: "anywhere", textAlign: "end" }}>
                  {value}
                </span>
              </div>
            ))}
          </div>
          {plugin.degraded && (
            <div className="small dim" style={{ padding: "0 2px" }}>
              {t.degradedNote()}
            </div>
          )}
        </div>
        <Checks checks={checks} />
        <StartBar ack={selection.ack} onAck={ack} label={words.start} enabled={plugin.revertable} onStart={onStart} />
      </div>
    );
  }

  if (op === "flash") {
    const nandOff = camera.policy !== "all";
    const choose = async (which: "main" | "nand") => {
      const image = await Camera.chooseImage().catch(() => null);
      if (image) onSelection((s) => ({ ...s, [which]: image }));
    };
    const images: ["main" | "nand", string, ImageFile | null, boolean][] = [
      ["main", t.imgMain(), selection.main, false],
      ["nand", t.imgNand(), selection.nand, nandOff],
    ];
    const checks: Check[] = [usb, card, { kind: "ok", text: t.ckNoPatchFlash() }, { kind: "idle", text: t.ckImages() }];
    return (
      <div className="page">
        <div className="col" style={{ gap: 14 }}>
          <p className="body" style={{ margin: 0 }}>
            {words.desc} {t.flashBoot()}
          </p>
          <div className="note tight" role="note">
            <span>
              <strong>{t.flashOnly()}</strong> {t.flashNote()}
            </span>
          </div>
        </div>
        <div className="col" style={{ gap: 12 }}>
          <div className="section-head">{t.flashImages()}</div>
          <div className="group">
            {images.map(([which, label, image, off]) => (
              <div key={which} className="row wrap between" style={{ gap: "8px 12px", opacity: off ? 0.55 : 1 }}>
                <div className="col" style={{ minWidth: 0, flex: "1 1 240px" }}>
                  <span>{label}</span>
                  <span className={image ? "mono dim" : "small dim"} style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                    {off ? t.imgNandOff() : image ? image.name + " · " + formatSize(image.size) : t.imgNone()}
                  </span>
                </div>
                <button type="button" className="btn small" disabled={off} onClick={() => choose(which)}>
                  {t.chooseFile()}
                </button>
              </div>
            ))}
          </div>
          {selection.main && selection.nand && (
            <div className="small dim" style={{ padding: "0 2px" }}>
              {t.flashTime()}
            </div>
          )}
        </div>
        <Checks checks={checks} />
        <StartBar ack={selection.ack} onAck={ack} label={words.start} enabled={camera.cardReady && !!(selection.main || selection.nand)} onStart={onStart} />
      </div>
    );
  }

  // An install: the plugin files on the camera's card, and one of this computer.
  const local = selection.local;
  const browse = async () => {
    const file = await Camera.choosePlugin().catch(() => null);
    if (file) onSelection((s) => ({ ...s, local: file, card: "" }));
  };
  const usesLocal = !!local && !selection.card;
  const checks: Check[] = [usb];
  if (usesLocal || !selection.card) checks.push(card);
  if (usesLocal && local) {
    const model = modelName(local.model);
    if (local.damaged) checks.push({ kind: "warn", text: t.ckDamaged(), color: "var(--bad)" });
    else if (!local.valid) checks.push({ kind: "warn", text: t.ckInvalid(), color: "var(--bad)" });
    else if (local.fits === "yes") checks.push({ kind: "ok", text: t.ckFits(model, local.firmware) });
    else if (local.fits === "no") checks.push({ kind: "warn", text: t.ckFitsNo(model, local.firmware), color: "var(--bad)" });
    else checks.push({ kind: "idle", text: t.ckFitsUnknown(model, local.firmware) });
    if (local.valid && local.nand && camera.policy !== "all") checks.push({ kind: "warn", text: t.ckNand(), color: "var(--bad)" });
  } else if (selection.card) {
    checks.push({ kind: "idle", text: t.ckOnCard() });
  }
  checks.push({ kind: "ok", text: t.ckNoPatch() });
  const ready = selection.card ? true : !!local && local.valid && camera.cardReady;

  return (
    <div className="page">
      <p className="body" style={{ margin: 0 }}>
        {words.desc}
      </p>

      <div className="col" style={{ gap: 12 }}>
        <div className="section-head">{t.patchFile()}</div>
        <div className="group clip">
          {plugins === null && (
            <div className="row">
              <Status kind="spin" />
              <span className="dim">{t.listing()}</span>
            </div>
          )}
          {(plugins ?? []).map((f) => (
            <button key={f.name} type="button" className="file" aria-pressed={selection.card === f.name} onClick={() => onSelection((s) => ({ ...s, card: f.name }))}>
              <span className="name">{f.name}</span>
              <span className="where">{t.onCard()}</span>
              <span className="size">{formatSize(f.size)}</span>
              <Icon name="tick" size={16} width={2.6} stroke="transparent" />
            </button>
          ))}
          {local && (
            <button type="button" className="file" aria-pressed={usesLocal} onClick={() => onSelection((s) => ({ ...s, card: "" }))}>
              <span className="name">{local.name}</span>
              <span className="size">{formatSize(local.size)}</span>
              <Icon name="tick" size={16} width={2.6} stroke="transparent" />
            </button>
          )}
          <div className="row wrap between" style={{ minHeight: 0, gap: "8px 12px" }}>
            <span className="dim">{t.orPatch()}</span>
            <button type="button" className="btn small" onClick={browse}>
              {t.chooseFile()}
            </button>
          </div>
          {/* The app lists no plugins of its own: they are on a page. */}
          <div className="row wrap between" style={{ minHeight: 0, gap: "8px 12px" }}>
            <span className="dim">{t.pluginsRow()}</span>
            <button type="button" className="btn small" onClick={() => App.openPlugins()}>
              {t.pluginsOpen()}
            </button>
          </div>
        </div>
      </div>

      <Checks checks={checks} />

      <StartBar ack={selection.ack} onAck={ack} label={words.start} enabled={ready} onStart={onStart} />
    </div>
  );
}
