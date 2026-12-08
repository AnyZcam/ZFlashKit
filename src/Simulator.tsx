// The simulator's window: the controls of the made-up camera, card reader
// and server the app runs on until the real ones are built. It is a
// developer's tool, in English only.
import { useEffect, useState } from "react";
import { useLocale } from "./i18n";
import { Simulator, events, type State } from "./mygo";

function Toggle({ label, on, disabled, onChange }: { label: string; on: boolean; disabled?: boolean; onChange: (on: boolean) => void }) {
  return (
    <div className="sim-row">
      <span>{label}</span>
      <button type="button" role="switch" className="switch" aria-checked={on} aria-label={label} disabled={disabled} onClick={() => onChange(!on)}>
        <span aria-hidden="true" className="track">
          <span className="thumb" />
        </span>
      </button>
    </div>
  );
}

interface ChoiceProps<T extends string> {
  label: string;
  value: T;
  options: [T, string][];
  disabled?: boolean;
  onChange: (v: T) => void;
}

/** A choice among more than fit side by side. */
function Pick<T extends string>({ label, value, options, disabled, onChange }: ChoiceProps<T>) {
  return (
    <div className="sim-row">
      <span>{label}</span>
      <span className="select" style={{ opacity: disabled ? 0.45 : 1 }}>
        <select aria-label={label} value={value} disabled={disabled} onChange={(e) => onChange(e.target.value as T)}>
          {options.map(([v, text]) => (
            <option key={v} value={v}>
              {text}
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
  );
}

function Choice<T extends string>({ label, value, options, disabled, onChange }: ChoiceProps<T>) {
  return (
    <div className="sim-row">
      <span>{label}</span>
      <span role="group" aria-label={label} className="segmented" style={{ opacity: disabled ? 0.45 : 1 }}>
        {options.map(([v, text]) => (
          <button key={v} type="button" aria-pressed={v === value} disabled={disabled} onClick={() => onChange(v)}>
            {text}
          </button>
        ))}
      </span>
    </div>
  );
}

export function SimulatorPanel() {
  useLocale();
  const [state, setState] = useState<State | null>(null);
  // Whether this computer's own card reader can take the memory card step,
  // and whether the camera on its USB can take the simulated one's place.
  const [realCards, setRealCards] = useState(false);
  const [realCameras, setRealCameras] = useState(false);
  const [realServers, setRealServers] = useState(false);
  useEffect(() => {
    const off = events.simulator.on(setState);
    Simulator.state().then((s) => setState((now) => now ?? s));
    Simulator.realCardSupported().then(setRealCards);
    Simulator.realCameraSupported().then(setRealCameras);
    Simulator.realServerSupported().then(setRealServers);
    return off;
  }, []);
  if (!state) return null;
  const real = state.realCard;
  const realCamera = state.realCamera;
  const realServer = state.realServer;

  return (
    <div className="sim">
      <section>
        <h2>Camera</h2>
        <div className="group">
          {realCameras && (
            <Choice
              label="Camera"
              value={realCamera ? "real" : "sim"}
              options={[
                ["sim", "Simulated"],
                ["real", "On USB"],
              ]}
              onChange={(v) => Simulator.setRealCamera(v === "real")}
            />
          )}
          <div className="sim-row">
            <span className="state">
              <i className={state.plugged && !realCamera ? "on" : ""} />
              {realCamera ? "The camera on this computer's USB" : state.plugged ? "Plugged in" : "Unplugged"}
            </span>
            {!realCamera && (
              <button type="button" className="btn" onClick={() => Simulator.setPlugged(!state.plugged)}>
                {state.plugged ? "Unplug Camera" : "Plug In Camera"}
              </button>
            )}
          </div>
          <Choice
            label="Plugin"
            disabled={realCamera}
            value={state.plugin}
            options={[
              ["none", "None"],
              ["installed", "Installed"],
              ["interrupted", "Cut short"],
              ["unavailable", "Lost"],
            ]}
            onChange={(v) => Simulator.setPlugin(v)}
          />
          <Choice
            label="ZFlashCore"
            disabled={realCamera}
            value={state.core}
            options={[
              ["ok", "Fits"],
              ["old", "Older"],
              ["new", "Newer"],
            ]}
            onChange={(v) => Simulator.setCore(v)}
          />
          <Choice
            label="Next job"
            disabled={realCamera}
            value={state.fault}
            options={[
              ["", "OK"],
              ["refused", "Refused"],
              ["interrupted", "Fails"],
              ["lost", "Cable"],
            ]}
            onChange={(v) => Simulator.setFault(v)}
          />
        </div>
        {realCamera && (
          <p className="sim-note" style={{ marginTop: 6 }}>
            The app now talks to the real camera: Install, Revert and Flash change its firmware.
          </p>
        )}
      </section>

      <section>
        <h2>Memory card</h2>
        <div className="group">
          {realCards && (
            <Choice
              label="Card reader"
              value={real ? "real" : "sim"}
              options={[
                ["sim", "Simulated"],
                ["real", "This computer"],
              ]}
              onChange={(v) => Simulator.setRealCard(v === "real")}
            />
          )}
          <div className="sim-row">
            <span className="state">
              <i className={state.cardIn && !real ? "on" : ""} />
              {real ? "The card in this computer's reader" : state.cardIn ? "In reader" : "Not inserted"}
            </span>
            {!real && (
              <button type="button" className="btn" onClick={() => Simulator.setCardIn(!state.cardIn)}>
                {state.cardIn ? "Remove Card" : "Insert Card"}
              </button>
            )}
          </div>
          <Choice
            label="Type"
            disabled={real}
            value={state.cardKind}
            options={[
              ["CFexpress Type B", "CFexpress B"],
              ["SD", "SD"],
            ]}
            onChange={(kind) => Simulator.setCardKind(kind)}
          />
          <Choice
            label="Partition table"
            disabled={real}
            value={state.table}
            options={[
              ["mbr", "MBR"],
              ["gpt", "GPT"],
            ]}
            onChange={(table) => Simulator.setTable(table)}
          />
          <Toggle label="Formatted as NTFS" disabled={real} on={state.wrongFormat} onChange={(on) => Simulator.setWrongFormat(on)} />
          <Toggle label="Shown as a fixed disk" disabled={real} on={state.fixed} onChange={(on) => Simulator.setFixed(on)} />
          <Toggle label="Larger than 2 TB" disabled={real} on={state.tooLarge} onChange={(on) => Simulator.setTooLarge(on)} />
          <Toggle label="CFexpress 4.0 (PCIe 4.0)" disabled={real} on={state.cfexpress4} onChange={(on) => Simulator.setCFexpress4(on)} />
          <Toggle label="Unreadable" disabled={real} on={state.unreadable} onChange={(on) => Simulator.setUnreadable(on)} />
        </div>
        {real && (
          <p className="sim-note" style={{ marginTop: 6 }}>
            Setup now acts on the real card: it copies a file to it and unmounts it, and Convert to MBR replaces its GPT with an MBR.
          </p>
        )}
      </section>

      <section>
        <h2>Server</h2>
        <div className="group">
          {realServers && (
            <Choice
              label="Server"
              value={realServer ? "real" : "sim"}
              options={[
                ["sim", "Simulated"],
                ["real", "Real"],
              ]}
              onChange={(v) => Simulator.setRealServer(v === "real")}
            />
          )}
          <Pick
            label="ZFlashCore download"
            disabled={realServer}
            value={state.download}
            options={[
              ["", "OK"],
              ["offline", "Server stops answering"],
              ["damaged", "Not the listed file"],
              ["none", "None for this camera"],
              ["app", "Needs a newer app"],
              ["list", "List not trusted"],
            ]}
            onChange={(v) => Simulator.setDownload(v)}
          />
          <Toggle label="App update available" disabled={realServer} on={state.updateAvailable} onChange={(on) => Simulator.setUpdateAvailable(on)} />
        </div>
        {realServer && (
          <p className="sim-note" style={{ marginTop: 6 }}>
            The app now asks the real server for ZFlashCore and for its own updates.
          </p>
        )}
      </section>

      <p className="sim-note">Stands in for the camera, the card reader and the server until they are built.</p>
    </div>
  );
}
