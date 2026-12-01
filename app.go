package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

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
}

// Preferences are the user's settings of the app.
type Preferences struct {
	Theme Theme `json:"theme"`
	// Language is the tag of the language the user chose, or "auto" to
	// follow the computer's.
	Language string `json:"language"`
	// SystemLanguage is the language "auto" shows.
	SystemLanguage string `json:"systemLanguage"`
}

// UpdateState is whether a newer version of the app is out.
type UpdateState struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
}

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
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// loadSettings reads the settings, or the defaults when there are none.
func loadSettings() settings {
	s := settings{Theme: ThemeAuto}
	path, err := settingsPath()
	if err != nil {
		return s
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	if json.Unmarshal(data, &s) != nil || themeSource(s.Theme) == "" {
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

	mu       sync.Mutex
	settings settings
	update   UpdateState
	release  backend.Release
}

func newApp(server backend.Server, log *Log, simulated bool, s settings) *App {
	return &App{server: server, log: log, simulated: simulated, settings: s}
}

// Info returns what does not change while the app runs.
func (a *App) Info() AppInfo {
	return AppInfo{
		Version:   mygo.App.Version(),
		Platform:  runtime.GOOS,
		Simulated: a.simulated,
		Models:    backend.Models,
		Languages: languageNames,
	}
}

// Preferences returns the user's settings.
func (a *App) Preferences() Preferences {
	a.mu.Lock()
	theme := a.settings.Theme
	a.mu.Unlock()
	language := mygo.App.ChosenLocale()
	if language == "" {
		language = "auto"
	}
	system := i18n.Match(mygo.App.PreferredLanguages(), mygo.App.Languages())
	if system == "" {
		system = "en"
	}
	return Preferences{Theme: theme, Language: language, SystemLanguage: system}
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

// Update returns what the last check for updates found.
func (a *App) Update() UpdateState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.update
}

// CheckForUpdate asks the server for the newest version of the app.
func (a *App) CheckForUpdate(ctx context.Context) (UpdateState, error) {
	release, err := a.server.LatestRelease(ctx)
	if err != nil {
		return a.Update(), err
	}
	state := UpdateState{Available: newer(release.Version, mygo.App.Version()), Version: release.Version}
	a.mu.Lock()
	changed := a.update != state
	a.update, a.release = state, release
	a.mu.Unlock()
	if changed {
		UpdateChanged.Broadcast(state)
	}
	return state, nil
}

// OpenUpdate shows the user where to get the newer version.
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
