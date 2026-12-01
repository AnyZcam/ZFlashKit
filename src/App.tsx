// The main window: the sidebar, the header, and the page beside them.
// What is shown follows the design's rules: setup until a camera has
// connected once, then the camera's overview, its operations, the log and
// the settings.
import { isMyGo, runtime } from "mygo-runtime";
import { useEffect, useRef, useState } from "react";
import { setChosenModel, type Backend, type Op } from "./backend";
import { modelName } from "./cameras";
import { t, useLocale } from "./i18n";
import { App as AppService, Camera, Log, Setup, type Image } from "./mygo";
import { Operation, type Selection } from "./Operation";
import { Gone, LogPage, Overview, Settings } from "./pages";
import { SetupFlow } from "./SetupFlow";
import { Icon } from "./ui";
import { opWords } from "./words";

type Page = "ov" | "op" | "log" | "set";

const noSelection: Selection = { index: -1, custom: null, ack: false };

const platform = isMyGo() ? runtime().platform : "darwin";

export function App({ backend }: { backend: Backend }) {
  useLocale();
  const { info, camera, job, update, card } = backend;

  const [page, setPage] = useState<Page>("ov");
  // The operation being set up; a job that runs, or ran, names its own.
  const [picked, setPicked] = useState<Op | null>(null);
  const [images, setImages] = useState<Image[]>([]);
  const [selection, setSelection] = useState<Selection>(noSelection);
  // Whether a camera has connected in this session: setup is over.
  const [ever, setEver] = useState(camera.link === "connected");
  const [step, setStep] = useState(0);
  const [alert, setAlert] = useState(false);
  // The alert that asks the user to format their card, with the file
  // system the card was found to have, or "".
  const [formatAlert, setFormatAlert] = useState<{ found: string } | null>(null);

  const connected = camera.link === "connected";
  const restarting = camera.link === "restarting";
  const running = job.phase === "run";
  const op = job.phase !== "idle" ? (job.op as Op) : picked;
  const inSetup = !ever && !restarting;
  // Setup goes by the model the user chose, from its first step to its
  // last, whatever camera is on the cable meanwhile; once setup is done,
  // the camera names itself.
  const model = (inSetup ? backend.chosenModel : camera.model) || camera.model || backend.chosenModel || info.models[0] || "";
  const hasModel = !!(camera.model || backend.chosenModel);
  // The model as Nikon writes it, for whatever shows it.
  const modelShown = modelName(model);

  const gone = camera.link === "disconnected" && ever;
  const onOp = page === "op" && !!op;
  const onOv = page === "ov" || (page === "op" && !op);
  // The camera answered while setup waits for it on USB (its last step).
  const found = connected && !ever;

  // Setup says where it starts, once.
  const greeted = useRef(false);
  useEffect(() => {
    if (greeted.current) return;
    greeted.current = true;
    if (!connected) Log.add("setup: choose a camera model", "dim");
  }, []);

  // A card that is not formatted as the cameras read them: the user is
  // asked to format it, each time such a card is found. The alert stays
  // when that card is taken out, which is what it asks for, and goes when
  // another card is read in its place.
  useEffect(() => {
    if (card.card === "format") setFormatAlert({ found: card.found });
    else if (card.card !== "wait") setFormatAlert(null);
  }, [card.card]);

  // The camera came or went.
  const link = useRef(camera.link);
  useEffect(() => {
    if (link.current === camera.link) return;
    link.current = camera.link;
    if (connected) {
      if (ever) return;
      // A camera that shows up on its own needs no setup. On the last
      // step it is what setup waits for: Continue ends it.
      if (step !== 5) {
        setEver(true);
        Setup.cancel();
      }
      setPage("ov");
    } else if (job.phase === "idle" && picked) {
      setPicked(null);
      if (page === "op") setPage("ov");
    }
  }, [camera.link]);

  const opOff = (o: Op) => {
    if (running) return job.op !== o;
    if (job.phase !== "idle" && job.op === o) return false; // its result is still to be read
    return !connected || (o === "patch" && camera.patched) || (o === "revert" && !camera.patched);
  };

  const pickOp = (o: Op) => {
    if (job.phase !== "idle" && job.op === o) return setPage("op");
    if (opOff(o)) return;
    if (picked === o && job.phase === "idle") return setPage("op");
    if (job.phase !== "idle") Camera.dismiss();
    setPicked(o);
    setSelection(noSelection);
    setImages([]);
    setPage("op");
    Log.add(o + ": select image", "info");
    Camera.images(o).then(setImages, (err) => Log.add(o + ": could not list images: " + err.message, "warn"));
  };

  const finish = () => {
    Camera.dismiss();
    setPicked(null);
    setSelection(noSelection);
    setPage("ov");
  };

  const start = () => {
    const files = selection.custom ? [...images, selection.custom] : images;
    const image = files[selection.index];
    if (!op || !image || !selection.ack) return;
    Camera.start(op, image).catch((err) => Log.add(op + ": could not start: " + err.message, "warn"));
  };

  const pickModel = (m: string) => {
    setChosenModel(m);
    Setup.selectModel(m);
  };

  const goStep = (n: number) => {
    if (n === 0) Setup.cancel();
    if (n === 1 && step === 0) Setup.scan();
    if (n === 5 && step !== 5) Log.add("setup: waiting for camera on usb", "dim");
    setStep(n);
  };

  const finishSetup = () => {
    setEver(true);
    Setup.cancel();
    Log.add("setup complete", "ok");
  };

  const runSetupAgain = () => {
    if (running) return;
    Setup.cancel();
    setEver(false);
    setStep(0);
    setPicked(null);
    setSelection(noSelection);
    setPage("ov");
    Log.add("setup: choose a camera model", "dim");
  };

  const toggleProtection = () => {
    if (!connected || running) return;
    if (camera.writeProtection) setAlert(true);
    else Camera.setWriteProtection(true).catch(() => {});
  };

  const firmware = t.fwVer(camera.firmware);
  const words = op ? opWords(op) : null;
  const title = page === "log" ? t.log() : page === "set" ? t.settings() : onOp && words ? words.label : hasModel ? modelShown : t.camera();
  // During setup the header names the camera the user chose and no
  // firmware: choosing a model does not tell which firmware it runs.
  const subtitle =
    page === "set" || inSetup
      ? ""
      : connected
        ? onOv
          ? firmware
          : modelShown + " · " + firmware
        : restarting
          ? t.restarting()
          : gone
            ? t.goneTitle()
            : "";

  const nav = (o: Op) => ({ "aria-pressed": onOp && op === o, disabled: opOff(o), onClick: () => pickOp(o) });

  return (
    <div className={"window " + (platform === "darwin" ? "mac" : "win")}>
      <nav className="sidebar">
        <div className="sidebar-top" />

        <button type="button" className="nav" aria-pressed={page === "ov"} onClick={() => setPage("ov")}>
          <Icon name="camera" cap={false} />
          {t.camera()}
        </button>

        <div className="nav-head">{t.firmware()}</div>
        <button type="button" className="nav" {...nav("patch")}>
          <Icon name="patch" />
          <span className="nav-grow">{t.patch()}</span>
          <span className="nav-tag">{camera.patched && camera.link !== "disconnected" ? t.applied() : ""}</span>
        </button>
        <button type="button" className="nav" {...nav("revert")}>
          <Icon name="revert" />
          {t.revert()}
        </button>
        <button type="button" className="nav" {...nav("flash")}>
          <Icon name="flash" cap={false} />
          {t.flash()}
        </button>

        <div className="nav-head">{t.advanced()}</div>
        <button type="button" className="nav" aria-pressed={page === "log"} onClick={() => setPage("log")}>
          <Icon name="log" />
          {t.log()}
        </button>
        <button type="button" className="nav" aria-pressed={page === "set"} onClick={() => setPage("set")}>
          <Icon name="settings" />
          {t.settings()}
        </button>

        <div className="grow" style={{ minHeight: 16 }} />
        <div className="brand">
          <span className="brand-name">ZFlashKit</span>
          <span className="brand-ver">v{info.version}</span>
        </div>
        {update.available && (
          <button type="button" className="update" onClick={() => AppService.openUpdate()}>
            <Icon name="update" size={16} width={2} />
            <span>{t.update(update.version)}</span>
          </button>
        )}
        <div className="device">
          <span
            aria-hidden="true"
            className="device-dot"
            style={{
              background: connected ? "var(--ok)" : restarting ? "var(--busy)" : "var(--grey)",
              animation: restarting ? "mPulse 900ms ease-in-out infinite" : "none",
            }}
          />
          {connected ? t.connected(modelShown) : restarting ? t.restarting() : t.noCamera()}
        </div>
      </nav>

      <div className="main">
        <header className="header">
          <div className="header-in">
            <h1>{title}</h1>
            <span className="header-sub">{subtitle}</span>
          </div>
        </header>

        <div className="scroll">
          <div className="content">
            {onOv && inSetup && (
              <SetupFlow
                backend={backend}
                step={step}
                found={found}
                model={model}
                onModel={pickModel}
                onStep={goStep}
                onRescan={() => Setup.scan()}
                onDone={finishSetup}
              />
            )}
            {onOv && gone && <Gone onSetup={runSetupAgain} />}
            {onOv && !inSetup && !gone && (
              <Overview camera={camera} model={modelShown} nav={(o) => ({ disabled: opOff(o), onClick: () => pickOp(o) })} />
            )}
            {onOp && op && (
              <Operation
                op={op}
                job={job}
                camera={camera}
                model={modelShown}
                images={images}
                selection={selection}
                onSelection={setSelection}
                onStart={start}
                onFinish={finish}
              />
            )}
            {page === "log" && <LogPage lines={backend.log} />}
            {page === "set" && (
              <Settings backend={backend} locked={!connected || running} running={running} onProtection={toggleProtection} />
            )}
          </div>
        </div>
      </div>

      {formatAlert && !alert && (
        <div className="scrim">
          <div role="alertdialog" aria-modal="true" aria-label={t.fmtTitle()} className="alert">
            <Icon name="warn" size={44} stroke="var(--warn)" width={1.6} cap={false} />
            <span className="alert-title">{t.fmtTitle()}</span>
            <p>{(formatAlert.found ? t.fmtFound(formatAlert.found) + " " : "") + t.fmtBody()}</p>
            <div className="alert-buttons">
              <button type="button" className="keep" autoFocus onClick={() => setFormatAlert(null)}>
                {t.ok()}
              </button>
            </div>
          </div>
        </div>
      )}

      {alert && (
        <div className="scrim">
          <div role="alertdialog" aria-modal="true" aria-label={t.mTitle()} className="alert">
            <Icon name="warn" size={44} stroke="var(--bad)" width={1.6} cap={false} />
            <span className="alert-title">{t.mTitle()}</span>
            <p>{t.mBody()}</p>
            <div className="alert-buttons">
              <button type="button" className="keep" autoFocus onClick={() => setAlert(false)}>
                {t.keepOn()}
              </button>
              <button
                type="button"
                className="off"
                onClick={() => {
                  setAlert(false);
                  Camera.setWriteProtection(false).catch(() => {});
                }}
              >
                {t.turnOff()}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
