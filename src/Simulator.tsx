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
  // Whether this computer's own card reader can take the memory card step.
  const [realCards, setRealCards] = useState(false);
  useEffect(() => {
    const off = events.simulator.on(setState);
    Simulator.state().then((s) => setState((now) => now ?? s));
    Simulator.realCardSupported().then(setRealCards);
    return off;
  }, []);
  if (!state) return null;
  const real = state.realCard;

  return (
    <div className="sim">
      <section>
        <h2>Camera</h2>
        <div className="group">
          <div className="sim-row">
            <span className="state">
              <i className={state.plugged ? "on" : ""} />
              {state.restarting ? "Restarting" : state.plugged ? "Plugged in" : "Unplugged"}
            </span>
            <button type="button" className="btn" onClick={() => Simulator.setPlugged(!state.plugged)}>
              {state.plugged ? "Unplug Camera" : "Plug In Camera"}
            </button>
          </div>
          <div className="sim-row">
            <span>Restart</span>
            <button type="button" className="btn" disabled={!state.plugged || state.restarting} onClick={() => Simulator.restartCamera()}>
              Restart Camera
            </button>
          </div>
        </div>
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
          <Toggle label="Unreadable" disabled={real} on={state.unreadable} onChange={(on) => Simulator.setUnreadable(on)} />
        </div>
        {real && (
          <p className="sim-note" style={{ marginTop: 6 }}>
            Setup now acts on the real card: it copies a file to it and unmounts it, and Add MBR replaces its GPT with an MBR.
          </p>
        )}
      </section>

      <section>
        <h2>Server</h2>
        <div className="group">
          <Choice
            label="ZFlashCore download"
            value={state.downloadFails ? "fail" : "ok"}
            options={[
              ["ok", "OK"],
              ["fail", "Fail"],
            ]}
            onChange={(v) => Simulator.setDownloadFails(v === "fail")}
          />
          <Toggle label="App update available" on={state.updateAvailable} onChange={(on) => Simulator.setUpdateAvailable(on)} />
        </div>
      </section>

      <p className="sim-note">Stands in for the camera, the card reader and the server until they are built.</p>
    </div>
  );
}
