// The pages beside setup and the operations: the camera's overview, what
// shows when it is unplugged, the log, and the settings.
import { useEffect, useRef, useState, type ReactNode } from "react";
import { setPrefs, type Backend, type Op } from "./backend";
import { t } from "./i18n";
import { App, Log, type CameraState, type LogLine, type Theme, type UpdateState } from "./mygo";
import { Bar, Icon, Status, type IconName } from "./ui";

/** The camera went away after it had connected. */
export function Gone({ onSetup }: { onSetup: () => void }) {
  return (
    <div className="page center">
      <Icon name="camera" size={64} stroke="var(--grey)" width={1.3}>
        <path d="M3 3l18 18" stroke="var(--bad)" strokeWidth={1.6} />
      </Icon>
      <span className="title" style={{ marginTop: 4 }}>
        {t.goneTitle()}
      </span>
      <span className="body" style={{ maxWidth: 400 }}>
        {t.goneBody()}
      </span>
      <button type="button" className="btn shadow" style={{ marginTop: 20 }} onClick={onSetup}>
        {t.setupAgain()}
      </button>
    </div>
  );
}

interface OverviewProps {
  camera: CameraState;
  model: string;
  /** The button of an operation: whether it can be started, and why not. */
  nav: (op: Op) => { disabled: boolean; title?: string; onClick: () => void };
  onRefresh: () => void;
  /** Starts setup again: how a newer ZFlashCore gets on the memory card. */
  onSetup: () => void;
}

/** Why a camera that is on the cable is not connected, in a sentence. */
export function troubleText(camera: CameraState): string {
  return camera.trouble === "busy" ? t.usbBusy() : camera.trouble === "silent" ? t.usbSilent() : camera.trouble === "helper" ? t.usbHelper() : t.usbReading();
}

/** The camera: what it reports, and the operations to start. */
export function Overview({ camera, model, nav, onRefresh, onSetup }: OverviewProps) {
  const connected = camera.link === "connected";
  const plugin = camera.plugin;
  const bad = "var(--bad)";
  const core = [camera.core.version || camera.core.id, camera.core.date, camera.core.dev ? t.coreDev() : ""].filter(Boolean).join(" · ");
  const patchValue: [string, string?] =
    plugin.state === "installed"
      ? [(plugin.name ? plugin.name + " · " : "") + t.applied()]
      : plugin.state === "interrupted"
        ? [t.interrupted(), bad]
        : plugin.state === "unavailable"
          ? [t.unavailable(), bad]
          : [t.none()];
  const rows: [string, string, string?][] = [
    [t.firmware(), camera.firmware || t.unknown()],
    [t.core(), core || t.unknown()],
    [t.cardRow(), camera.cardReady ? t.cardReady() : t.cardMissing(), camera.cardReady ? undefined : bad],
    [t.patchLabel(), ...patchValue],
  ];
  const ops: [Op, IconName, string][] = [
    ["install", "patch", t.patch()],
    ["revert", "revert", plugin.state === "interrupted" ? t.recover() : t.revert()],
    ["flash", "flash", t.flash()],
  ];
  // What needs the user's eye before anything else: a write that was cut
  // short, a job the camera runs on its own, storage that cannot be used, a
  // ZFlashCore that is not of the app's own versions.
  const banners: { title: string; body: string; action?: { label: string; op?: Op; onClick?: () => void } }[] = [];
  const wants = camera.core.wants + ".x";
  if (connected && camera.core.fit === "old") banners.push({ title: t.bnCoreOldTitle(), body: t.bnCoreOldBody(camera.core.version, wants), action: { label: t.setupAgain(), onClick: onSetup } });
  if (connected && camera.core.fit === "new") banners.push({ title: t.bnCoreNewTitle(), body: t.bnCoreNewBody(camera.core.version, wants) });
  if (connected && camera.busy) banners.push({ title: t.bnBusyTitle(), body: t.bnBusyBody() + (camera.busy.total > 0 ? " " + t.unitsOf(String(camera.busy.done), String(camera.busy.total)) : "") });
  if (connected && !camera.busy && plugin.state === "interrupted") banners.push({ title: t.bnIntTitle(), body: t.bnIntBody(), action: { label: t.recoverNow(), op: "revert" } });
  if (connected && plugin.state === "unavailable") banners.push({ title: t.bnUnTitle(), body: t.bnUnBody(), action: camera.canFlash ? { label: t.goFlash(), op: "flash" } : undefined });
  if (connected && camera.policy === "none") banners.push({ title: t.bnPolicy(), body: "" });
  return (
    <div className="page">
      <div style={{ display: "flex", alignItems: "center", gap: 14 }}>
        <span
          aria-hidden="true"
          style={{ width: 56, height: 56, flexShrink: 0, display: "flex", alignItems: "center", justifyContent: "center", borderRadius: 13, background: "var(--il2)", border: "1px solid var(--rule)" }}
        >
          <Icon name="camera" size={30} stroke={connected ? "var(--ink)" : "var(--grey)"} width={1.6} cap={false} />
        </span>
        <div className="col">
          <span style={{ fontSize: 27, fontWeight: 700, lineHeight: 1.2 }}>{model}</span>
          <span className="dim">{connected ? t.overUsb() : t.found()}</span>
        </div>
      </div>
      {!connected && (
        <div className="card row tall" role="status">
          <Status kind={camera.trouble ? "warn" : "spin"} />
          <span>{troubleText(camera)}</span>
        </div>
      )}
      {connected && (
        <>
          {banners.map((b) => (
            <div key={b.title} className="note" role="status">
              <span className="col" style={{ gap: 4 }}>
                <span style={{ fontWeight: 600 }}>{b.title}</span>
                {b.body && <span>{b.body}</span>}
              </span>
              {b.action && (
                <button type="button" className="btn small" style={{ boxShadow: "none" }} {...(b.action.op ? nav(b.action.op) : { onClick: b.action.onClick })}>
                  {b.action.label}
                </button>
              )}
            </div>
          ))}
          <div className="col" style={{ gap: 24 }}>
            <div className="group">
              {rows.map(([key, value, color]) => (
                <div key={key} className="row tall between">
                  <span>{key}</span>
                  <span style={{ color: color ?? "var(--dim)", overflowWrap: "anywhere", textAlign: "end" }}>{value}</span>
                </div>
              ))}
            </div>
            <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", alignItems: "center", gap: "8px 16px", padding: "0 2px" }}>
              <span className="small dim">{t.ovHint()}</span>
              <button type="button" className="btn small" onClick={onRefresh}>
                {t.refresh()}
              </button>
            </div>
          </div>
          <div className="grow" />
          <div role="group" aria-label={t.firmware()} className="actions end wrap">
            {ops.map(([op, icon, label]) => (
              <button key={op} type="button" className="btn icon" {...nav(op)}>
                <Icon name={icon} size={19} width={1.9} cap={icon !== "flash"} />
                {label}
              </button>
            ))}
          </div>
        </>
      )}
    </div>
  );
}

/** Everything ZFlashKit and ZFlashCore did in this session, newest last. */
export function LogPage({ lines }: { lines: LogLine[] }) {
  const [copied, setCopied] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const timer = useRef(0);
  // The newest line stays in view, unless the user scrolled up to read.
  const pinned = useRef(true);
  useEffect(() => {
    const el = box.current;
    if (el && pinned.current) el.scrollTop = el.scrollHeight;
  }, [lines]);
  useEffect(() => () => clearTimeout(timer.current), []);

  const copy = () => {
    Log.copy();
    setCopied(true);
    clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setCopied(false), 1600);
  };

  return (
    <div className="page" style={{ gap: 14, minHeight: 0 }}>
      <div
        ref={box}
        className="log"
        role="log"
        aria-label={t.logNote()}
        onScroll={(e) => {
          const el = e.currentTarget;
          pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 24;
        }}
      >
        {lines.map((line) => (
          <div key={line.seq} className="log-line">
            <span className="t">{line.time}</span>
            <span className={"tag" + (line.source === "os" ? " os" : "")}>{line.source === "os" ? "[ZFlashCore]" : "[ZFlashKit]"}</span>
            <span className={"m " + line.level}>{line.message}</span>
          </div>
        ))}
      </div>
      <div className="actions end wrap" style={{ marginTop: 8 }}>
        <button type="button" className="btn icon" onClick={copy}>
          <Icon name="copy" size={19} width={1.9} />
          <span aria-live="polite">{copied ? t.copied() : t.copy()}</span>
        </button>
        <button type="button" className="btn icon" onClick={() => Log.report()}>
          <Icon name="bug" size={19} width={1.9} />
          {t.reportBug()}
        </button>
      </div>
    </div>
  );
}

interface SettingsProps {
  backend: Backend;
}

export function Settings({ backend }: SettingsProps) {
  const { prefs, info } = backend;
  const themes: [Theme, string][] = [
    ["auto", t.auto()],
    ["light", t.light()],
    ["dark", t.dark()],
  ];
  const system = info.languages.find((l) => l.tag === prefs.systemLanguage)?.name ?? "English";

  return (
    <div className="page">
      <div className="col" style={{ gap: 12 }}>
        <div className="section-head">{t.general()}</div>
        <div className="card setting">
          <div className="col">
            <span>{t.appearance()}</span>
            <span className="small dim">{t.appearanceDesc()}</span>
          </div>
          <span role="group" aria-label={t.appearance()} className="segmented">
            {themes.map(([theme, label]) => (
              <button key={theme} type="button" aria-pressed={prefs.theme === theme} onClick={() => App.setTheme(theme).then(setPrefs)}>
                {label}
              </button>
            ))}
          </span>
        </div>
        <div className="card setting">
          <div className="col">
            <label htmlFor="language">{t.language()}</label>
            <span className="small dim">{t.langDesc()}</span>
          </div>
          <span className="select">
            <select id="language" value={prefs.language} onChange={(e) => App.setLanguage(e.target.value).then(setPrefs)}>
              <option value="auto">
                {t.auto()} ({system})
              </option>
              {info.languages.map((l) => (
                <option key={l.tag} value={l.tag} lang={l.tag}>
                  {l.name}
                </option>
              ))}
            </select>
            <span aria-hidden="true" className="chevron">
              <svg width="10" height="12" viewBox="0 0 10 12" fill="none" stroke="#FFF" strokeWidth={1.6} strokeLinecap="round" strokeLinejoin="round">
                <path d="M2 4.5l3-3 3 3M2 7.5l3 3 3-3" />
              </svg>
            </span>
          </span>
        </div>
        <div className="card setting">
          <div className="col">
            <span id="check-updates">{t.checkUpdates()}</span>
            <span className="small dim">{t.checkUpdatesDesc()}</span>
          </div>
          <button
            type="button"
            role="switch"
            className="switch"
            aria-checked={prefs.checkUpdates}
            aria-labelledby="check-updates"
            onClick={() => App.setCheckUpdates(!prefs.checkUpdates).then(setPrefs)}
          >
            <span aria-hidden="true" className="track">
              <span className="thumb" />
            </span>
          </button>
        </div>
        <div className="card setting plain">
          <span>{t.version()}</span>
          <span className="dim nums">ZFlashKit {info.version}</span>
        </div>
        {info.helper && (
          <div className="card setting plain">
            <span>{t.helperRow()}</span>
            <span className="dim nums" style={{ overflowWrap: "anywhere", textAlign: "end" }}>
              {info.helper}
            </span>
          </div>
        )}
        <div className="card setting plain">
          <span>{t.license()}</span>
          <span className="dim">CC BY-NC-SA 4.0</span>
        </div>
      </div>

      <div className="col" style={{ padding: "0 2px", gap: 8 }}>
        <div className="section-head" style={{ padding: 0 }}>
          {t.disclaimer()}
        </div>
        <p className="small dim" style={{ margin: 0 }}>
          {t.disclaimerBody()}
        </p>
        <p className="small dim" style={{ margin: 0 }}>
          {t.riskBody()}
        </p>
      </div>
    </div>
  );
}

/**
 * What the app shows when it is first started, over everything else: the
 * disclaimer, to agree to or to leave the app by.
 */
export function Agreement({ onAgree, onExit }: { onAgree: () => void; onExit: () => void }) {
  const [agreed, setAgreed] = useState(false);
  return (
    <div className="scrim">
      <div role="dialog" aria-modal="true" aria-labelledby="agreement-title" className="alert agreement">
        <Icon name="warn" size={44} stroke="var(--warn)" width={1.6} cap={false} />
        <span id="agreement-title" className="alert-title">
          {t.disclaimer()}
        </span>
        <p>{t.disclaimerBody()}</p>
        <p>{t.riskBody()}</p>
        <label className="ack">
          <input type="checkbox" checked={agreed} autoFocus onChange={(e) => setAgreed(e.target.checked)} />
          <span>{t.agreeLine()}</span>
        </label>
        <div className="alert-buttons">
          <button type="button" className="keep" disabled={!agreed} onClick={onAgree}>
            {t.agree()}
          </button>
          <button type="button" className="plain" onClick={onExit}>
            {t.exit()}
          </button>
        </div>
      </div>
    </div>
  );
}

/** Markdown's marks for bold, code and links, taken off: the words stay. */
function plain(text: string): string {
  return text
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/(\*\*|__|`)/g, "")
    .trim();
}

/** Release notes, which are Markdown, set as text with its headings and lists. */
function Notes({ text }: { text: string }) {
  const out: ReactNode[] = [];
  let items: string[] = [];
  const list = () => {
    if (!items.length) return;
    out.push(
      <ul key={out.length}>
        {items.map((item, i) => (
          <li key={i}>{item}</li>
        ))}
      </ul>,
    );
    items = [];
  };
  for (const raw of text.split("\n")) {
    const line = raw.trim();
    const item = /^[-*+]\s+(.*)$/.exec(line);
    if (item) {
      items.push(plain(item[1]!));
      continue;
    }
    list();
    if (!line) continue;
    const head = /^#{1,6}\s+(.*)$/.exec(line);
    out.push(head ? <strong key={out.length}>{plain(head[1]!)}</strong> : <span key={out.length}>{plain(line)}</span>);
  }
  list();
  return <div className="notes">{out}</div>;
}

/**
 * A newer version of the app: what it brings, and the way to it. An app
 * that can replace itself installs it and restarts; one that cannot sends
 * the user to the download page.
 */
export function UpdateSheet({ update, busy, onClose }: { update: UpdateState; busy: boolean; onClose: () => void }) {
  const downloading = update.phase === "downloading";
  const ready = update.phase === "ready";
  const progress = t.updProgress(String(update.percent));
  return (
    <div className="scrim">
      <div role="dialog" aria-modal="true" aria-labelledby="update-title" className="alert update-sheet">
        <Icon name="update" size={40} stroke="var(--acc)" width={1.6} />
        <span id="update-title" className="alert-title">
          {t.updTitle(update.version)}
        </span>
        {update.notes && <Notes text={update.notes} />}
        {downloading && (
          <div role="status" className="update-progress">
            <Bar percent={update.percent} label={progress} />
            <span className="small dim nums">{progress}</span>
          </div>
        )}
        {update.phase === "failed" && <p role="alert">{t.updFailed()}</p>}
        {ready && <p role="status">{busy ? t.updBusy() : t.updReady()}</p>}
        <div className="alert-buttons">
          {!update.installs ? (
            <button
              type="button"
              className="keep"
              autoFocus
              onClick={() => {
                App.openUpdate();
                onClose();
              }}
            >
              {t.updPage()}
            </button>
          ) : ready ? (
            <button type="button" className="keep" disabled={busy} onClick={() => App.restartForUpdate().catch(() => {})}>
              {t.updRestart()}
            </button>
          ) : (
            <button type="button" className="keep" autoFocus disabled={downloading} onClick={() => App.installUpdate().catch(() => {})}>
              {update.phase === "failed" ? t.tryAgain() : t.updInstall()}
            </button>
          )}
          <button type="button" className="plain" onClick={onClose}>
            {t.updLater()}
          </button>
        </div>
      </div>
    </div>
  );
}
