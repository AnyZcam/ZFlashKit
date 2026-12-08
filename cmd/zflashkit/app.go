package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"

	"zflashkit/internal/backend"
)

// Theme is the appearance the user chose.
type Theme string

// The appearances. Auto follows the computer's.
const (
	ThemeAuto  Theme = "auto"
	ThemeLight Theme = "light"
	ThemeDark  Theme = "dark"
)

// Language is a language the app is written in.
type Language struct {
	// Tag is its BCP 47 tag, such as "zh-Hans".
	Tag string `json:"tag"`
	// Name is its name in itself, such as "简体中文".
	Name string `json:"name"`
}

// AppInfo is what does not change while the app runs.
type AppInfo struct {
	Version string `json:"version"`
	// Platform is "darwin" or "windows".
	Platform string `json:"platform"`
	// Simulated is whether the camera, the card reader and the server
	// are the simulator's.
	Simulated bool `json:"simulated"`
	// Models are the cameras setup offers.
	Models    []string   `json:"models"`
	Languages []Language `json:"languages"`
	// Helper is the program the app talks to the camera with, and its
	// version, or "" for an app that has none it can use.
	Helper string `json:"helper"`
}

// Preferences are the user's settings of the app.
type Preferences struct {
	Theme Theme `json:"theme"`
	// Language is the tag of the language the user chose, or "auto" to
	// follow the computer's.
	Language string `json:"language"`
	// SystemLanguage is the language "auto" shows.
	SystemLanguage string `json:"systemLanguage"`
	// CheckUpdates is whether the app looks for a newer version of itself
	// when it starts.
	CheckUpdates bool `json:"checkUpdates"`
	// Agreed is whether the user agreed to the disclaimer: the app shows
	// it, and nothing else can be done, until they have.
	Agreed bool `json:"agreed"`
}

// UpdateState is whether a newer version of the app is out, and how far the
// app is with installing it.
type UpdateState struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	// Notes are what the version brings, in Markdown, or "".
	Notes string `json:"notes"`
	// Installs is whether the app can install the version itself. Where
	// it cannot (a development build, an app that may not write where it
	// is installed), the user is sent to the download page.
	Installs bool `json:"installs"`
	// Phase is where the install is: UpdateIdle until it is asked for.
	Phase UpdatePhase `json:"phase"`
	// Percent is how far the download is.
	Percent int `json:"percent"`
}

// UpdatePhase is where the install of an update is.
type UpdatePhase string

// The phases of an update.
const (
	UpdateIdle        UpdatePhase = ""
	UpdateDownloading UpdatePhase = "downloading"
	// UpdateReady is an update that is downloaded and checked: the app
	// starts as the new version the next time it starts.
	UpdateReady  UpdatePhase = "ready"
	UpdateFailed UpdatePhase = "failed"
)

// UpdateChanged is sent when the app learns of a newer version, or that
// there is none.
var UpdateChanged = mygo.NewEvent[UpdateState]("update")

// languageNames are the languages as the design names them, in its order.
var languageNames = []Language{
	{"en", "English"}, {"zh-Hans", "简体中文"}, {"zh-Hant", "繁體中文"}, {"ja", "日本語"},
	{"ko", "한국어"}, {"de", "Deutsch"}, {"fr", "Français"}, {"es", "Español"},
	{"pt", "Português"}, {"ru", "Русский"}, {"ar", "العربية"}, {"hi", "हिन्दी"},
}

// settings is what the app keeps between launches, in settings.json of
// its data directory. The language is kept by MyGo (App.SetLocale).
type settings struct {
	Theme Theme `json:"theme"`
	// CheckUpdates is whether the app looks for a newer version of itself
	// when it starts. It does unless the user turned that off.
	CheckUpdates bool `json:"checkUpdates"`
	// Agreed is whether the user agreed to the disclaimer the app shows
	// when it is first started.
	Agreed bool `json:"agreed"`
}

// defaultSettings are the settings of an app that keeps none yet.
var defaultSettings = settings{Theme: ThemeAuto, CheckUpdates: true}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// loadSettings reads the settings, or the defaults when there are none.
func loadSettings() settings {
	path, err := settingsPath()
	if err != nil {
		return defaultSettings
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return defaultSettings
	}
	return readSettings(data)
}

// readSettings reads the settings as they are kept. What the file does not
// say, as a setting that came after it was written, is the default.
func readSettings(data []byte) settings {
	s := defaultSettings
	if json.Unmarshal(data, &s) != nil {
		return defaultSettings
	}
	if themeSource(s.Theme) == "" {
		s.Theme = ThemeAuto
	}
	return s
}

func (s settings) save() error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// themeSource is the appearance of MyGo for a theme, or "" for a theme
// there is not.
func themeSource(t Theme) mygo.ThemeSource {
	switch t {
	case ThemeAuto:
		return mygo.ThemeSystem
	case ThemeLight:
		return mygo.ThemeLight
	case ThemeDark:
		return mygo.ThemeDark
	}
	return ""
}

// App is the app itself: its version, the user's settings and updates.
type App struct {
	server    backend.Server
	log       *Log
	simulated bool
	helper    string
	// plugins is the address of the page plugins are published on.
	plugins string

	// busy reports whether the app is at something a restart would cut
	// short: a job on the camera, a memory card being written.
	busy func() bool

	mu       sync.Mutex
	settings settings
	update   UpdateState
	release  backend.Release
	// pending is the update the framework found, which it installs.
	pending *mygo.Update
}

func newApp(server backend.Server, log *Log, simulated bool, s settings, helper, plugins string) *App {
	return &App{server: server, log: log, simulated: simulated, settings: s, helper: helper, plugins: plugins}
}

// Info returns what does not change while the app runs.
func (a *App) Info() AppInfo {
	return AppInfo{
		Version:   mygo.App.Version(),
		Platform:  runtime.GOOS,
		Simulated: a.simulated,
		Models:    backend.Models,
		Languages: languageNames,
		Helper:    a.helper,
	}
}

// Preferences returns the user's settings.
func (a *App) Preferences() Preferences {
	a.mu.Lock()
	theme, check, agreed := a.settings.Theme, a.settings.CheckUpdates, a.settings.Agreed
	a.mu.Unlock()
	language := mygo.App.ChosenLocale()
	if language == "" {
		language = "auto"
	}
	system := i18n.Match(mygo.App.PreferredLanguages(), mygo.App.Languages())
	if system == "" {
		system = "en"
	}
	return Preferences{Theme: theme, Language: language, SystemLanguage: system, CheckUpdates: check, Agreed: agreed}
}

// SetTheme chooses the appearance of the app, and keeps it.
func (a *App) SetTheme(theme Theme) (Preferences, error) {
	source := themeSource(theme)
	if source == "" {
		theme, source = ThemeAuto, mygo.ThemeSystem
	}
	mygo.Theme.SetSource(source)
	a.mu.Lock()
	a.settings.Theme = theme
	s := a.settings
	a.mu.Unlock()
	a.log.app("appearance: " + string(theme))
	return a.Preferences(), s.save()
}

// SetLanguage chooses the language of the app, by its tag, or "auto" to
// follow the computer's. MyGo keeps the choice.
func (a *App) SetLanguage(tag string) Preferences {
	if tag == "auto" {
		mygo.App.SetLocale("")
	} else {
		mygo.App.SetLocale(tag)
	}
	a.log.app("language: " + tag)
	return a.Preferences()
}

// Agree keeps that the user agreed to the disclaimer: it is not shown
// again.
func (a *App) Agree() (Preferences, error) {
	a.mu.Lock()
	a.settings.Agreed = true
	s := a.settings
	a.mu.Unlock()
	a.log.app("disclaimer: agreed")
	return a.Preferences(), s.save()
}

// Quit ends the app: what the disclaimer offers to who does not agree.
func (a *App) Quit() {
	mygo.App.Quit()
}

// SetCheckUpdates chooses whether the app looks for a newer version of
// itself when it starts, and keeps the choice. Turned on, it looks now.
func (a *App) SetCheckUpdates(on bool) (Preferences, error) {
	a.mu.Lock()
	changed := a.settings.CheckUpdates != on
	a.settings.CheckUpdates = on
	s := a.settings
	a.mu.Unlock()
	if changed {
		if on {
			a.log.app("check for updates on startup: on")
			go a.CheckForUpdate(context.Background())
		} else {
			a.log.app("check for updates on startup: off")
		}
	}
	return a.Preferences(), s.save()
}

// OpenPlugins shows the user the page plugins are published on, in their
// browser: the app keeps no list of them and downloads none.
func (a *App) OpenPlugins() {
	a.log.app("plugins: open the release page")
	mygo.Shell.OpenExternal(a.plugins)
}

// site is the app's page on the web.
const site = "https://anyz.cam/zflashkit"

// OpenSite shows the user the app's page on the web, in their browser: the
// app's name in the sidebar is the link to it.
func (a *App) OpenSite() {
	a.log.app("open " + site)
	mygo.Shell.OpenExternal(site)
}

// Update returns what the last check for updates found.
func (a *App) Update() UpdateState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.update
}

// CheckForUpdate looks for a newer version of the app. An app that can
// replace itself asks the framework's updater, which takes a version only
// when it is signed with the app's update key; any other asks the server
// which version is the newest, to send the user to its download page.
func (a *App) CheckForUpdate(ctx context.Context) (UpdateState, error) {
	var (
		state   UpdateState
		release backend.Release
		pending *mygo.Update
	)
	if mygo.Updater.Enabled() {
		up, err := mygo.Updater.Check(ctx)
		if err != nil {
			return a.Update(), err
		}
		state.Installs = true
		if up != nil {
			state.Available, state.Version, state.Notes, pending = true, up.Version, up.Notes, up
		}
	} else {
		var err error
		if release, err = a.server.LatestRelease(ctx); err != nil {
			return a.Update(), err
		}
		state = UpdateState{Available: newer(release.Version, mygo.App.Version()), Version: release.Version, Notes: release.Notes}
		// The simulated server's version has no page: its install is
		// played, so that the pages of an update can be seen.
		state.Installs = a.simulated && release.URL == ""
	}
	a.mu.Lock()
	// An install that has begun is not forgotten for a check that finds
	// the same version again.
	if a.update.Phase != UpdateIdle && a.update.Version == state.Version {
		state.Phase, state.Percent = a.update.Phase, a.update.Percent
	}
	changed := a.update != state
	a.update, a.release, a.pending = state, release, pending
	a.mu.Unlock()
	if changed {
		UpdateChanged.Broadcast(state)
	}
	return state, nil
}

// OpenUpdate shows the user where to get the newer version: what an app
// that cannot install it itself offers.
func (a *App) OpenUpdate() {
	a.mu.Lock()
	release, available := a.release, a.update.Available
	a.mu.Unlock()
	if !available {
		return
	}
	a.log.app("update: open download page for " + release.Version)
	if release.URL != "" {
		mygo.Shell.OpenExternal(release.URL)
	}
}

// setUpdatePhase tells the pages how far the install is.
func (a *App) setUpdatePhase(phase UpdatePhase, percent int) {
	a.mu.Lock()
	changed := a.update.Phase != phase || a.update.Percent != percent
	a.update.Phase, a.update.Percent = phase, percent
	state := a.update
	a.mu.Unlock()
	if changed {
		UpdateChanged.Broadcast(state)
	}
}

// InstallUpdate downloads the newer version, checks it, and puts it in the
// app's place; the app then starts again as that version, unless it is at
// something a restart would cut short. It returns once the download has
// begun: UpdateChanged tells how it goes.
func (a *App) InstallUpdate() error {
	a.mu.Lock()
	state := a.update
	switch {
	case !state.Available || !state.Installs:
		a.mu.Unlock()
		return errors.New("there is no update this app can install")
	case state.Phase == UpdateDownloading || state.Phase == UpdateReady:
		a.mu.Unlock()
		return nil
	}
	again := state.Phase == UpdateFailed
	a.mu.Unlock()
	a.setUpdatePhase(UpdateDownloading, 0)
	a.log.app("update: installing " + state.Version)
	go func() {
		// A second try starts from what the server says now: what the
		// first one went by may be what was wrong with it, as when a
		// newer version came out in between.
		if again {
			if _, err := a.CheckForUpdate(context.Background()); err != nil {
				a.log.warn("update: could not look for " + state.Version + " again: " + err.Error())
				a.setUpdatePhase(UpdateFailed, 0)
				return
			}
		}
		a.mu.Lock()
		state, pending := a.update, a.pending
		a.mu.Unlock()
		if !state.Available || !state.Installs {
			// The version is not offered any more.
			a.setUpdatePhase(UpdateIdle, 0)
			return
		}
		a.setUpdatePhase(UpdateDownloading, 0)
		progress := func(downloaded, total int64) {
			if total > 0 {
				a.setUpdatePhase(UpdateDownloading, int(min(downloaded, total)*100/total))
			}
		}
		var err error
		if pending != nil {
			err = pending.Install(context.Background(), progress)
		} else {
			// The simulated update: its download is played.
			for done := int64(0); done <= 20; done++ {
				progress(done, 20)
				time.Sleep(150 * time.Millisecond)
			}
		}
		if err != nil {
			a.log.warn("update: could not install " + state.Version + ": " + err.Error())
			a.setUpdatePhase(UpdateFailed, 0)
			return
		}
		a.log.ok("update: " + state.Version + " is installed, and runs when the app starts again")
		a.setUpdatePhase(UpdateReady, 100)
		// The user asked for the restart with the install. It waits
		// while something is written: the pages then offer it.
		if a.busy == nil || !a.busy() {
			a.RestartForUpdate()
		}
	}()
	return nil
}

// RestartForUpdate starts the app again, as the version that was
// installed. It does not while a job runs on the camera or a memory card is
// written.
func (a *App) RestartForUpdate() error {
	a.mu.Lock()
	ready, simulated := a.update.Phase == UpdateReady, a.pending == nil
	a.mu.Unlock()
	switch {
	case !ready:
		return errors.New("no update is installed")
	case a.busy != nil && a.busy():
		return errors.New("a job is running: the app restarts when it has ended")
	case simulated:
		// There is no new version to start: the simulated update ends
		// where the app would restart.
		a.log.app("update: the app would restart here (simulated)")
		a.mu.Lock()
		a.update.Phase, a.update.Percent = UpdateIdle, 0
		state := a.update
		a.mu.Unlock()
		UpdateChanged.Broadcast(state)
		return nil
	}
	a.log.app("update: restarting")
	mygo.App.Relaunch()
	return nil
}

// newer reports whether version a is newer than version b, comparing the
// numbers between their dots.
func newer(a, b string) bool {
	as, bs := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}
