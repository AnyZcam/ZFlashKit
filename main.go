// ZFlashKit is the desktop app that patches, reverts and flashes the
// firmware of a camera running ZFlashCore.
//
// The window is a web page (src/) that calls the services bound here; the
// services reach the camera, the card reader and the server through the
// interfaces of internal/backend.
package main

import (
	"context"
	"log"
	"os"
	"runtime"
	"sync"

	"github.com/egoist/mygo"

	"zflashkit/internal/backend"
	"zflashkit/internal/backend/sim"
	"zflashkit/internal/cardreader"
	_ "zflashkit/locales" // the catalogs make their languages the app's
)

// pageOptions are the options of the pages of both windows.
var pageOptions mygo.PageOptions

func main() {
	// On Windows the card reader starts the app again, as an
	// administrator, to add an MBR to a card: that run does it and ends.
	if code, ran := cardreader.RunHelper(os.Args[1:]); ran {
		os.Exit(code)
	}

	// The camera's USB protocol and the server are not built yet: the
	// app runs on the simulator. The real backends replace these values,
	// and world stays nil.
	world := sim.New(mygo.App.Version())
	var (
		camera backend.Camera     = world.Camera()
		reader backend.CardReader = world.CardReader()
		server backend.Server     = world.Server()
	)

	prefs := loadSettings()
	mygo.Theme.SetSource(themeSource(prefs.Theme))

	logs := &Log{}

	// The card reader of this computer is real already. While the rest
	// is simulated, the simulated card stands in for it until the
	// simulator's window hands the memory card step to the real one.
	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		dataDir = os.TempDir()
	}
	realReader := cardreader.New(dataDir, logs.app)
	simReader := reader
	if world == nil {
		reader = realReader
	}
	app := newApp(server, logs, world != nil, prefs)
	setup := newSetup(reader, server, logs, func(model string) {
		if world != nil {
			world.SetModel(model)
			// The simulated card is the one this camera takes; the
			// Simulator window can still swap it for the other.
			world.SetCardKind(backend.DefaultCard(model))
		}
	})
	cam := newCamera(camera, server, logs, setup.Model)
	simulator := &Simulator{world: world}

	mygo.Bind(app)
	mygo.Bind(logs)
	mygo.Bind(setup)
	mygo.Bind(cam)
	mygo.Bind(simulator)

	mygo.App.WhenReady(func() {
		logs.dim("zflashkit ready")
		cam.watch()

		// Windows counts the borders it does not draw, eight pixels on
		// each side, in a window's size: the page gets what the design
		// gives it.
		width, height := 1180, 774
		if runtime.GOOS == "windows" {
			width, height = width+16, height+16
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "ZFlashKit",
			Width:     width,
			Height:    height,
			MinWidth:  860,
			MinHeight: 620,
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
				// The server's answers changed with the controls.
				if !state.DownloadFails {
					setup.retryDownload()
				}
				go app.CheckForUpdate(context.Background())
			})
			simulator.show()
		}
		mygo.App.SetMenu(menu(simulator))

		go app.CheckForUpdate(context.Background())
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
