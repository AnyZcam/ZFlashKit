// A firmware operation (patch, revert or flash): choosing its image and
// checking the camera, then the job as it runs, and how it ended.
import { formatSize, STAGES, type Op } from "./backend";
import { t } from "./i18n";
import { Camera, type CameraState, type Image, type JobState } from "./mygo";
import { Bar, Icon, Status } from "./ui";
import { opWords } from "./words";

/** What the user chose before starting: the image, and their word to keep the camera on. */
export interface Selection {
  /** The index of the image, among the catalog's then the user's own file; -1 for none. */
  index: number;
  /** A .bin file the user chose by hand. */
  custom: Image | null;
  ack: boolean;
}

interface Props {
  op: Op;
  job: JobState;
  camera: CameraState;
  model: string;
  images: Image[];
  selection: Selection;
  /** Changes the selection, from what it is at that moment. */
  onSelection: (change: (s: Selection) => Selection) => void;
  onStart: () => void;
  onFinish: () => void;
}

export function Operation({ op, job, camera, model, images, selection, onSelection, onStart, onFinish }: Props) {
  const words = opWords(op);

  if (job.phase === "run") {
    const at = STAGES.indexOf(job.stage as (typeof STAGES)[number]);
    const write = words.verb + (op === "flash" ? " " + (job.bootloaderIncluded ? t.blIncl() : t.blSkip()) : "");
    const labels = [t.stBatt(), t.stSum(), t.stUp(), t.stErase(), write, t.stVerify()];
    return (
      <div className="page">
        <div className="col" style={{ gap: 14 }}>
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "baseline", gap: 16 }}>
            <span style={{ fontSize: 19, fontWeight: 600 }}>{words.ing}</span>
            <span className="nums dim">{job.percent}%</span>
          </div>
          <Bar percent={job.percent} label={t.progress()} />
          <span className="mono dim" style={{ overflowWrap: "anywhere" }}>
            {job.image}
          </span>
        </div>
        <div className="group">
          {labels.map((label, i) => (
            <div key={i} className="row" style={{ minHeight: 56, padding: "11px 20px" }}>
              <Status kind={i < at ? "ok" : i === at ? "spin" : "idle"} />
              <span className="grow" style={{ color: i > at ? "var(--dim)" : "var(--ink)" }}>
                {label}
              </span>
            </div>
          ))}
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 8, color: "var(--warnt)" }}>
          <Icon name="warn" size={16} stroke="var(--warn)" width={2} cap={false} />
          <span>{t.dontDisc()}</span>
        </div>
      </div>
    );
  }

  if (job.phase === "done") {
    return (
      <div className="page center">
        <Icon name="done" size={56} stroke="var(--ok)" width={1.5} />
        <span style={{ fontSize: 21, fontWeight: 600, marginTop: 4 }}>{words.done}</span>
        <span className="dim" style={{ maxWidth: 340 }}>
          {words.doneBody}
        </span>
        <button type="button" className="btn primary shadow" style={{ padding: "0 28px", marginTop: 20 }} onClick={onFinish}>
          {t.ok()}
        </button>
      </div>
    );
  }

  if (job.phase === "failed") {
    return (
      <div className="page center">
        <Icon name="warn" size={56} stroke="var(--bad)" width={1.5} />
        <span style={{ fontSize: 21, fontWeight: 600, marginTop: 4 }}>{t.lostTitle()}</span>
        <span className="body" style={{ maxWidth: 380 }}>
          {t.lostBody(words.label)}
        </span>
        <button type="button" className="btn primary" style={{ padding: "0 22px", marginTop: 20 }} onClick={onFinish}>
          {t.ok()}
        </button>
      </div>
    );
  }

  const files = selection.custom ? [...images, selection.custom] : images;
  const custom = !!selection.custom && files[selection.index] === selection.custom;
  const checks: { ok: boolean; text: string; color?: string }[] = [
    { ok: true, text: t.ckUsb() },
    custom ? { ok: false, text: t.ckHand(model) } : { ok: true, text: t.ckBuilt(model) },
    { ok: true, text: t.ckBatt() },
    camera.writeProtection ? { ok: true, text: t.ckWp() } : { ok: false, text: t.ckWpOff(), color: "var(--bad)" },
  ];
  const browse = async () => {
    const image = await Camera.chooseImage().catch(() => null);
    if (image) onSelection((s) => ({ ...s, custom: image, index: images.length }));
  };

  return (
    <div className="page">
      <p className="body" style={{ margin: 0 }}>
        {words.desc}
      </p>

      <div className="col" style={{ gap: 12 }}>
        <div className="section-head">{t.fwImage()}</div>
        <div className="group clip">
          {files.map((f, i) => (
            <button key={i} type="button" className="file" aria-pressed={i === selection.index} onClick={() => onSelection((s) => ({ ...s, index: i }))}>
              <span className="name">{f.name}</span>
              <span className="size">{formatSize(f.size)}</span>
              <Icon name="tick" size={16} width={2.6} stroke="transparent" />
            </button>
          ))}
          <div className="row wrap between" style={{ minHeight: 0, gap: "8px 12px" }}>
            <span className="dim">{t.orBin()}</span>
            <button type="button" className="btn small" onClick={browse}>
              {t.chooseFile()}
            </button>
          </div>
        </div>
      </div>

      <div className="col" style={{ gap: 12 }}>
        <div className="section-head">{t.beforeStart()}</div>
        <div className="group">
          {checks.map((check, i) => (
            <div key={i} className="row">
              <Status kind={check.ok ? "ok" : "warn"} warnColor={check.color} />
              <span>{check.text}</span>
            </div>
          ))}
        </div>
      </div>

      <div className="grow" />
      <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", alignItems: "center", gap: "12px 20px" }}>
        <label className="ack">
          <input type="checkbox" checked={selection.ack} onChange={(e) => onSelection((s) => ({ ...s, ack: e.target.checked }))} />
          <span>{t.ack()}</span>
        </label>
        <button
          type="button"
          className="btn primary"
          style={{ marginInlineStart: "auto", padding: "0 16px", boxShadow: "0 1px 1px rgba(0, 0, 0, 0.06)" }}
          disabled={selection.index < 0 || !selection.ack}
          onClick={onStart}
        >
          {words.start}
        </button>
      </div>
    </div>
  );
}
