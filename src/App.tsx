// The main window: the sidebar, the header, and the page beside them.
// What is shown follows the design's rules: setup until a camera has
// connected once, then the camera's overview, its operations, the log and
// the settings.
import { isMyGo, runtime } from "mygo-runtime";
import { useEffect, useRef, useState } from "react";
import { setChosenModel, setPrefs, type Backend, type Op } from "./backend";
import { modelName } from "./cameras";
import { t, useLocale } from "./i18n";
import { App as AppService, Camera, Log, Setup, type CardFile } from "./mygo";
import { noSelection, Operation, type Selection } from "./Operation";
import { Agreement, Gone, LogPage, Overview, Settings, UpdateSheet } from "./pages";
import { SetupFlow } from "./SetupFlow";
import { Icon } from "./ui";
import { opWords } from "./words";

type Page = "ov" | "op" | "log" | "set";

const platform = isMyGo() ? runtime().platform : "darwin";

export function App({ backend }: { backend: Backend }) {
  useLocale();
  const { info, camera, job, update, card } = backend;
  // The disclaimer of the first start is over everything until it is
  // agreed to: what is under it cannot be reached.
  const agreeing = !backend.prefs.agreed;

  const [page, setPage] = useState<Page>("ov");
  // The operation being set up; a job that runs, or ran, names its own.
  const [picked, setPicked] = useState<Op | null>(null);
  // The plugin files on the camera's card, or null while they are read.
  const [plugins, setPlugins] = useState<CardFile[] | null>(null);
  const [selection, setSelection] = useState<Selection>(noSelection);
  // Whether a camera has connected in this session: setup is over.
  const [ever, setEver] = useState(camera.link === "connected");
  const [step, setStep] = useState(0);
  // The alert that asks the user to format their card, with the file
  // system the card was found to have, or "".
  const [formatAlert, setFormatAlert] = useState<{ found: string } | null>(null);
  // The sheet of a newer version of the app: what it brings, and the way to it.
  const [updateSheet, setUpdateSheet] = useState(false);

  const connected = camera.link === "connected";
  // A camera that is on the cable and has not answered yet, or does not.
  const seen = camera.link === "found";
  const running = job.phase === "run";
  const op = job.phase !== "idle" ? (job.op as Op) : picked;
  const inSetup = !ever;
  // The camera names itself, in ZFlashCore's words: the app's list says
  // which camera that is, and a name it does not know is shown as it is.
  const named = camera.camera || camera.model;
  // Setup goes by the model the user chose, from its first step to its
  // last, whatever camera is on the cable meanwhile; once setup is done,
  // the camera names itself.
  const model = (inSetup ? backend.chosenModel : named) || named || backend.chosenModel || info.models[0] || "";
  const hasModel = !!(named || backend.chosenModel);
  const plugin = camera.plugin.state;
  // A revert of a camera whose job was cut short is a recovery.
  const recovering = plugin === "interrupted";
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

  // Why an operation cannot be started now, or "" when it can.
  const opWhy = (o: Op): string => {
    if (!connected) return t.noCamera();
    if (camera.busy) return t.offBusy();
    // A ZFlashCore from before or after the app's own is not given a job.
    if (camera.core.fit === "old" || camera.core.fit === "new") return t.offCore();
    if (o === "revert") return plugin === "installed" || plugin === "interrupted" ? "" : plugin === "unavailable" ? t.offUnavailable() : t.offNoPatch();
    if (camera.policy === "none") return t.offPolicy();
    // An install needs a camera on its own firmware, and so does a flash,
    // which replaces what the camera's record of a plugin is about and
    // discards that record. A camera whose plugin storage is lost can
    // still be flashed: it is the way out.
    if (plugin === "installed" || plugin === "interrupted") return t.offPatched();
    if (o === "install") return plugin === "unavailable" ? t.offUnavailable() : "";
    return camera.canFlash ? "" : t.offNoFlash();
  };
  const opOff = (o: Op) => {
    if (running) return job.op !== o;
    if (job.phase !== "idle" && job.op === o) return false; // its result is still to be read
    return opWhy(o) !== "";
  };

  // The plugin files on the camera's card are read when a write is set up:
  // it takes a few seconds on a card with many files.
  const listing = useRef(0);
  const listPlugins = () => {
    const mine = ++listing.current;
    setPlugins(null);
    Camera.plugins().then(
      (files) => mine === listing.current && setPlugins(files),
      (err) => {
        if (mine !== listing.current) return;
        setPlugins([]);
        Log.add("could not list the plugin files on the camera's card: " + err.message, "warn");
      },
    );
  };

  const pickOp = (o: Op) => {
    if (job.phase !== "idle" && job.op === o) return setPage("op");
    if (opOff(o)) return;
    if (picked === o && job.phase === "idle") return setPage("op");
    if (job.phase !== "idle") Camera.dismiss();
    setPicked(o);
    setSelection(noSelection);
    setPage("op");
    if (o === "install") listPlugins();
  };

  const finish = () => {
    Camera.dismiss();
    setPicked(null);
    setSelection(noSelection);
    setPage("ov");
  };

  // Puts a failed job away and stays on its page, with what was chosen.
  const retry = () => {
    const failed = job.op as Op;
    Camera.dismiss();
    setPicked(failed);
    setSelection((s) => ({ ...s, ack: false }));
    if (failed === "install") listPlugins();
  };

  // Leaves a job that ended for another operation.
  const go = (o: Op) => {
    Camera.dismiss();
    setPicked(o);
    setSelection(noSelection);
    setPage("op");
    if (o === "install") listPlugins();
  };

  const start = () => {
    if (!op || !selection.ack) return;
    const request = { plugin: "", cardFile: "", main: "", nand: "" };
    if (op === "install") {
      if (selection.card) request.cardFile = selection.card;
      else if (selection.local) request.plugin = selection.local.path;
      else return;
    }
    if (op === "flash") {
      request.main = selection.main?.path ?? "";
      request.nand = selection.nand?.path ?? "";
      if (!request.main && !request.nand) return;
    }
    Camera.start(op, request).catch((err) => Log.add(op + ": could not start: " + err.message, "warn"));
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

  const firmware = camera.firmware ? t.fwVer(camera.firmware) : "";
  const words = op ? opWords(op, op === "revert" && recovering) : null;
  // What the sidebar says of a camera that is on the cable and not connected.
  const seenLine = camera.trouble === "busy" ? t.foundBusy() : camera.trouble === "silent" || camera.trouble === "helper" ? t.foundSilent() : t.found();
  const title = page === "log" ? t.log() : page === "set" ? t.settings() : onOp && words ? words.label : hasModel ? modelShown : t.camera();
  // During setup the header names the camera the user chose and no
  // firmware: choosing a model does not tell which firmware it runs.
  const subtitle =
    page === "set" || inSetup
      ? ""
      : connected
        ? onOv
          ? firmware
          : [modelShown, firmware].filter(Boolean).join(" · ")
        : seen
          ? seenLine
          : gone
            ? t.goneTitle()
            : "";

  // A button of an operation says why it is off, to whoever points at it.
  const nav = (o: Op) => ({ "aria-pressed": onOp && op === o, disabled: opOff(o), title: opOff(o) && !running ? opWhy(o) : undefined, onClick: () => pickOp(o) });

  return (
    <div className={"window " + (platform === "darwin" ? "mac" : "win")}>
      <nav className="sidebar" inert={agreeing}>
        <div className="sidebar-top" />

        <button type="button" className="nav" aria-pressed={page === "ov"} onClick={() => setPage("ov")}>
          <Icon name="camera" cap={false} />
          {t.camera()}
        </button>

        <div className="nav-head">{t.patchLabel()}</div>
        <button type="button" className="nav" {...nav("install")}>
          <Icon name="patch" />
          <span className="nav-grow">{t.patch()}</span>
          <span className="nav-tag">{plugin === "installed" && camera.link !== "disconnected" ? t.applied() : ""}</span>
        </button>
        <button type="button" className="nav" {...nav("revert")}>
          <Icon name="revert" />
          <span className="nav-grow">{recovering ? t.recover() : t.revert()}</span>
          <span className="nav-tag">{recovering && camera.link !== "disconnected" ? t.interrupted() : ""}</span>
        </button>
        <div className="nav-head">{t.firmware()}</div>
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
          {/* The name is the link to the app's page on the web. */}
          <button type="button" className="brand-name" onClick={() => AppService.openSite()}>
            ZFlashKit
          </button>
          <span className="brand-ver">v{info.version}</span>
        </div>
        {update.available && (
          <button type="button" className="update" onClick={() => setUpdateSheet(true)}>
            <Icon name="update" size={16} width={2} />
            <span>{update.phase === "downloading" ? t.updProgress(String(update.percent)) : update.phase === "ready" ? t.updRestart() : t.update(update.version)}</span>
          </button>
        )}
        <div className="device">
          <span
            aria-hidden="true"
            className="device-dot"
            style={{
              background: connected ? "var(--ok)" : seen ? "var(--busy)" : "var(--grey)",
              animation: seen && !camera.trouble ? "mPulse 900ms ease-in-out infinite" : "none",
            }}
          />
          {connected ? t.connected(modelShown) : seen ? seenLine : t.noCamera()}
        </div>
      </nav>

      <div className="main" inert={agreeing}>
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
                seen={seen}
                model={model}
                onModel={pickModel}
                onStep={goStep}
                onRescan={() => Setup.scan()}
                onDone={finishSetup}
              />
            )}
            {onOv && gone && <Gone onSetup={runSetupAgain} />}
            {onOv && !inSetup && !gone && (
              <Overview
                camera={camera}
                model={modelShown}
                nav={(o) => ({ disabled: opOff(o), title: opOff(o) && !running ? opWhy(o) : undefined, onClick: () => pickOp(o) })}
                onRefresh={() => Camera.refresh().catch((err) => Log.add("could not read the camera: " + err.message, "warn"))}
                onSetup={runSetupAgain}
              />
            )}
            {onOp && op && (
              <Operation
                op={op}
                job={job}
                camera={camera}
                plugins={plugins}
                selection={selection}
                onSelection={setSelection}
                onStart={start}
                onFinish={finish}
                onRetry={retry}
                onGo={go}
              />
            )}
            {page === "log" && <LogPage lines={backend.log} />}
            {page === "set" && <Settings backend={backend} />}
          </div>
        </div>
      </div>

      {agreeing && <Agreement onAgree={() => AppService.agree().then(setPrefs)} onExit={() => AppService.quit()} />}

      {updateSheet && update.available && !agreeing && (
        <UpdateSheet
          update={update}
          // The app does not restart while it writes: a job on the camera, or a memory card.
          busy={running || card.card === "adding" || card.copy === "run" || card.unmount === "run"}
          onClose={() => setUpdateSheet(false)}
        />
      )}

      {formatAlert && !agreeing && (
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

    </div>
  );
}
