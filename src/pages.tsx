// The pages beside setup and the operations: the camera's overview, what
// shows when it is unplugged, the log, and the settings.
import { useEffect, useRef, useState } from "react";
import { setPrefs, type Backend, type Op } from "./backend";
import { t } from "./i18n";
import { App, Log, type CameraState, type LogLine, type Theme } from "./mygo";
import { Icon, type IconName } from "./ui";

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
  nav: (op: Op) => { disabled: boolean; onClick: () => void };
}

/** The camera: what it reports, and the operations to start. */
export function Overview({ camera, model, nav }: OverviewProps) {
  const connected = camera.link === "connected";
  const rows: [string, string, string?][] = [
    [t.firmware(), camera.firmware],
    [t.battery(), camera.battery + "%"],
    [t.patchLabel(), camera.patched ? t.applied() : t.none()],
    [t.wp(), camera.writeProtection ? t.on() : t.off(), camera.writeProtection ? undefined : "var(--bad)"],
  ];
  const ops: [Op, IconName, string][] = [
    ["patch", "patch", t.patch()],
    ["revert", "revert", t.revert()],
    ["flash", "flash", t.flash()],
  ];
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
          <span className="dim">{connected ? t.overUsb() : t.restartLine()}</span>
        </div>
      </div>
      {connected && (
        <>
          <div className="col" style={{ gap: 24 }}>
            <div className="group">
              {rows.map(([key, value, color]) => (
                <div key={key} className="row tall between">
                  <span>{key}</span>
                  <span style={{ color: color ?? "var(--dim)" }}>{value}</span>
                </div>
              ))}
            </div>
            <div className="small dim" style={{ padding: "0 2px" }}>
              {t.ovHint()}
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
  /** The camera's settings cannot change: no camera, or a job is running. */
  locked: boolean;
  running: boolean;
  onProtection: () => void;
}

export function Settings({ backend, locked, running, onProtection }: SettingsProps) {
  const { camera, prefs, info } = backend;
  const connected = camera.link === "connected";
  const themes: [Theme, string][] = [
    ["auto", t.auto()],
    ["light", t.light()],
    ["dark", t.dark()],
  ];
  const system = info.languages.find((l) => l.tag === prefs.systemLanguage)?.name ?? "English";

  return (
    <div className="page">
      <div className="col" style={{ gap: 12 }}>
        <div className="section-head">{t.camera()}</div>
        <div className="group">
          <div className="setting" style={{ flexWrap: "nowrap", gap: 16 }}>
            <div className="col">
              <span>{t.wp()}</span>
              <span className="small dim">{t.wpDesc()}</span>
            </div>
            <button type="button" role="switch" className="switch" aria-checked={camera.writeProtection} aria-label={t.wp()} disabled={locked} onClick={onProtection}>
              <span aria-hidden="true" className="track">
                <span className="thumb" />
              </span>
            </button>
          </div>
        </div>
        <div className="small dim" style={{ padding: "0 2px" }}>
          {connected ? (running ? t.noteLocked() : t.noteStored()) : t.noteConnect()}
        </div>
      </div>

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
        <div className="card setting plain">
          <span>{t.version()}</span>
          <span className="dim nums">ZFlashKit {info.version}</span>
        </div>
        <div className="card setting plain">
          <span>{t.license()}</span>
          <span className="dim">GNU GPL v3.0</span>
        </div>
      </div>

      <div className="col" style={{ padding: "0 2px", gap: 8 }}>
        <div className="section-head" style={{ padding: 0 }}>
          {t.disclaimer()}
        </div>
        <p className="small dim" style={{ margin: 0 }}>
          {t.disclaimerBody()}
        </p>
      </div>
    </div>
  );
}
