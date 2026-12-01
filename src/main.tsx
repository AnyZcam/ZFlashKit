import { createRoot } from "react-dom/client";
import { App } from "./App";
import { load, useBackend } from "./backend";
import { SimulatorPanel } from "./Simulator";

// The simulator's window loads the same page, with ?view=simulator.
const simulator = new URLSearchParams(location.search).get("view") === "simulator";

function Main() {
  const backend = useBackend();
  // The window shows its background until the Go side has answered.
  return backend ? <App backend={backend} /> : null;
}

if (simulator) document.title = "Simulator";
if (!simulator) load().catch((err) => console.error("zflashkit: could not reach the app", err));
createRoot(document.getElementById("root")!).render(simulator ? <SimulatorPanel /> : <Main />);
