// ZFlashKit is the desktop app that installs and reverts plugins on a
// camera running ZFlashCore, and flashes its firmware.
//
// The window is a web page (src/) that calls the services bound here; the
// services reach the camera, the card reader and the server through the
// interfaces of internal/backend.
package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"

	"zflashkit/internal/backend"
	"zflashkit/internal/backend/sim"
	"zflashkit/internal/backend/zfccam"
	"zflashkit/internal/cardreader"
	"zflashkit/internal/hub"
	"zflashkit/internal/zfcli"
	"zflashkit/locales" // the catalogs make their languages the app's
)

// pageOptions are the options of the pages of both windows.
var pageOptions mygo.PageOptions

func main() {
	// On Windows the card reader starts the app again, as an
	// administrator, to add an MBR to a card: that run does it and ends.
	if code, ran := cardreader.RunHelper(os.Args[1:]); ran {
		os.Exit(code)
	}

	// One copy of the app talks to the camera: a second one would find
	// the camera's port taken.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	// A development build runs on the simulator, whose window can hand
	// the camera, the card reader and the server to the real ones. A
	// release has the real ones only: no simulator, and world is nil. It
	// gets one when it is started for the simulated camera
	// (ZFLASHKIT_CAMERA=sim), as for a demonstration.
	var world *sim.World
	if mygo.IsDev() || os.Getenv("ZFLASHKIT_CAMERA") == "sim" {
		world = sim.New(mygo.App.Version())
	}

	prefs := loadSettings()
	mygo.Theme.SetSource(themeSource(prefs.Theme))

	logs := &Log{}

	// The card reader is this computer's. With the simulator, the
	// simulated card stands in for it until the simulator's window hands
	// the memory card step to the real one.
	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		dataDir = os.TempDir()
	}
	realReader := cardreader.New(dataDir, logs.app)
	var reader, simReader backend.CardReader = realReader, nil
	if world != nil {
		simReader = world.CardReader()
		reader = simReader
	}
	// The camera on USB is reached through zfc, a program the app carries.
	// Without it the camera can be seen arriving, and no more.
	helper := findHelper()
	usb := zfccam.New(helper.path, helper.version, helper.err)
	logs.report = usb.Transcript

	// The server is the real one. With the simulator it is the simulated
	// one, unless the app was pointed at a server (ZFLASHKIT_SERVER), as a
	// development app is at one on this computer.
	real, hubErr := newHub(helper.version, logs)
	server := &servers{none: hubErr}
	if world != nil {
		server.simulated = world.Server()
	}
	if hubErr == nil {
		server.real = real
	}
	pointed := hubErr == nil && os.Getenv(hub.EnvServer) != ""
	if pointed {
		// An app pointed at another server takes its own updates from
		// there too. They are still checked against the key it was built
		// with.
		mygo.Updater.SetSource(hub.Updates{Client: real})
	}
	realServer := world == nil || pointed
	server.use(realServer)
	if world != nil {
		world.SetRealServer(realServer)
	}

	// The page of the plugins is reached through the server, so that it
	// can move without the app.
	plugins := hub.Address + "/plugins"
	if hubErr == nil {
		plugins = real.Base + "/plugins"
	}
	app := newApp(server, logs, world != nil, prefs, helper.says, plugins)
	setup := newSetup(reader, server, logs, func(model string) {
		if world != nil {
			world.SetModel(model)
			// The simulated card is the one this camera takes; the
			// Simulator window can still swap it for the other.
			world.SetCardKind(backend.DefaultCard(model))
		}
	})
	cam := newCamera(logs, setup.Model)
	// An update does not restart the app in the middle of a job on the
	// camera, nor while a memory card is written.
	app.busy = func() bool {
		running, _ := cam.running()
		return running || setup.writing()
	}
	var simulated backend.Camera
	if world != nil {
		simulated = world.Camera()
		cam.listen(simulated)
	}
	cam.listen(usb)
	// The camera is the one on USB, unless the app was started for the
	// simulated one (ZFLASHKIT_CAMERA=sim) or cannot reach a real one.
	realCamera := world == nil || (helper.err == nil && os.Getenv("ZFLASHKIT_CAMERA") != "sim")
	if realCamera {
		cam.use(usb)
	} else {
		cam.use(simulated)
	}
	if world != nil {
		world.SetRealCamera(realCamera)
	}
	simulator := &Simulator{world: world, realCamera: helper.err == nil, realServer: hubErr == nil, locked: func() bool {
		running, _ := cam.running()
		return running
	}}

	mygo.Bind(app)
	mygo.Bind(logs)
	mygo.Bind(setup)
	mygo.Bind(cam)
	mygo.Bind(simulator)

	mygo.App.WhenReady(func() {
		logs.dim("zflashkit ready")
		if helper.err != nil {
			logs.warn("the camera on usb cannot be reached: " + helper.err.Error())
		} else {
			logs.dim(helper.says)
		}
		if hubErr != nil {
			logs.warn("the server cannot be asked: " + hubErr.Error())
		} else if pointed {
			logs.dim("server: " + real.Base)
		}
		usb.Enable(realCamera)

		// Windows counts the borders it does not draw in a window's
		// size: eight pixels at the left, the right and the bottom, and
		// one at the top. With them the page gets what the design gives
		// it, at the smallest size too.
		width, height := 1180, 774
		minWidth, minHeight := 860, 620
		if runtime.GOOS == "windows" {
			width, height = width+16, height+9
			minWidth, minHeight = minWidth+16, minHeight+9
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "ZFlashKit",
			Width:     width,
			Height:    height,
			MinWidth:  minWidth,
			MinHeight: minHeight,
			// The page draws the title bar: the sidebar runs to the
			// top of the window under the traffic lights (macOS), and
			// the header keeps clear of the window buttons (Windows).
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 21, Y: 20},
			TitleBarHeight:       32,
			BackgroundColor:      "light-dark(#FFFFFF, #1F1F21)", // --win in src/style.css
			StateKey:             "main",
			URL:                  "/",
			Page:                 pageOptions,
		})

		if world != nil {
			simulator.main = win
			// The controls may change faster than their listeners are
			// told: each goes by the controls as they are when its turn
			// comes, so that the last one told leaves things as they are
			// set.
			var controls sync.Mutex
			world.OnChange(func(sim.State) {
				controls.Lock()
				defer controls.Unlock()
				state := world.State()
				SimulatorChanged.Broadcast(state)
				if state.RealCard && cardreader.Supported() {
					setup.setReader(realReader)
				} else {
					setup.setReader(simReader)
				}
				// The camera, too, is the simulated one or the one on USB.
				if state.RealCamera && helper.err == nil {
					if cam.use(usb) {
						usb.Enable(true)
					}
				} else if cam.use(simulated) {
					usb.Enable(false)
				}
				// The server is the simulated one or the real one, and
				// its answers changed with the controls.
				server.use(state.RealServer)
				if state.Download == "" {
					setup.retryDownload()
				}
				go app.CheckForUpdate(context.Background())
			})
			simulator.show()
		}
		mygo.App.SetMenu(menu(simulator))

		// Quitting, or closing the window, in the middle of a job is asked
		// about first: the camera goes on with what it has begun, and the
		// app would not be there to say how it ended.
		var leaving atomic.Bool
		ask := func() {
			running, committed := cam.running()
			if !running {
				mygo.App.Quit()
				return
			}
			detail := locales.QuitChecking()
			if committed {
				detail = locales.QuitWriting()
			}
			res, err := mygo.Dialog.Message(mygo.MessageOptions{
				Parent: win, Type: mygo.MessageWarning,
				Message: locales.QuitTitle(), Detail: detail,
				Buttons: []string{locales.QuitStay(), locales.QuitAnyway()}, DestructiveButtons: []int{1},
			})
			if err == nil && res.Button == 1 {
				leaving.Store(true)
				logs.warn("quitting during a job: the camera goes on with it on its own")
				mygo.App.Quit()
			}
		}
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			if running, _ := cam.running(); !running || leaving.Load() || e.SessionEnding {
				// zfc is ended without a word to the camera.
				usb.Abandon()
				return
			}
			e.PreventDefault()
			go ask()
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if running, _ := cam.running(); !running || leaving.Load() {
				return
			}
			e.PreventDefault()
			go ask()
		})

		if app.Preferences().CheckUpdates {
			go app.CheckForUpdate(context.Background())
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// menu is the application menu: macOS's menu bar, and on Windows the menus
// Alt opens.
func menu(simulator *Simulator) *mygo.Menu {
	items := []*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Role: mygo.RoleEditMenu},
	}
	if simulator.Enabled() || mygo.IsDev() {
		debug := []*mygo.MenuItem{}
		if simulator.Enabled() {
			debug = append(debug, &mygo.MenuItem{
				Label:       "Show Simulator",
				Accelerator: "CmdOrCtrl+Shift+S",
				Click:       func(*mygo.MenuItem, *mygo.Window) { simulator.show() },
			})
		}
		if mygo.IsDev() {
			debug = append(debug, &mygo.MenuItem{Role: mygo.RoleReload}, &mygo.MenuItem{Role: mygo.RoleToggleDevTools})
		}
		items = append(items, &mygo.MenuItem{Label: "Develop", Submenu: debug})
	}
	items = append(items, &mygo.MenuItem{Role: mygo.RoleWindowMenu})
	return mygo.NewMenu(items)
}

// helperProgram is zfc, the program the app runs to talk to the camera.
type helperProgram struct {
	path string
	// version is its version, as "0.2.0".
	version string
	// err is why it cannot be used, or nil.
	err error
	// says is what the log says of it: its version, and the ZFlashCli it
	// was built from.
	says string
}

// findHelper finds zfc among the app's resources and asks it for its
// version.
func findHelper() helperProgram {
	resources, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return helperProgram{err: err}
	}
	path, err := zfcli.Find(resources)
	if err != nil {
		return helperProgram{err: err}
	}
	version, err := zfcli.ReadVersion(context.Background(), path)
	if err == nil {
		err = version.Check()
	}
	if err != nil {
		return helperProgram{path: path, err: err}
	}
	says := version.Text
	// scripts/build-zfc.sh leaves the commit it built beside the program.
	if commit, err := os.ReadFile(filepath.Join(resources, zfcli.Program+".txt")); err == nil && len(commit) < 64 {
		says += ", commit " + strings.TrimSpace(string(commit))
	}
	if os.Getenv(zfcli.EnvPath) != "" {
		says += " (" + path + ")"
	}
	return helperProgram{path: path, version: version.Number, says: says}
}
