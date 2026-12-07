// Package cameras is what ZFlashKit knows of each camera model: the card it
// boots from and the slot that card goes in, the buttons that start it in
// firmware mode, where its lamp, power switch, battery and USB connector
// are, and the line drawings setup shows.
//
// Nothing of this is in the code. Each camera is a folder here, with a
// camera.json and its drawings as SVG files; index.json lists the folders
// in the order setup offers them, and after them the folders of the
// cameras that are planned: an icon and a name each, which setup shows
// greyed out and does not offer. README.md says how they are written and
// how to add a camera. The Go side reads the facts it needs from here, and
// the page draws from the same files.
package cameras

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"
)

// The facts are part of the program. The drawings are not: the page brings
// its own copy of them, and here only the tests read them.
//
//go:embed index.json */camera.json
var files embed.FS

// Direction is the side of a drawing something comes from.
type Direction string

// The sides of a drawing.
const (
	Left  Direction = "left"
	Right Direction = "right"
	Up    Direction = "up"
	Down  Direction = "down"
)

// The kinds of memory card and of card slot.
const (
	KindCFexpressB = "cfb"
	KindSD         = "sd"
	KindMicroSD    = "microsd"
)

// How sure the start-up recipe of a camera is.
const (
	// SupportVerified is a camera that was started this way.
	SupportVerified = "verified"
	// SupportUnverified is a recipe read from the firmware and not tried.
	SupportUnverified = "unverified"
	// SupportUnknown is a camera whose button combination is not known.
	SupportUnknown = "unknown"
	// SupportPlanned is a camera ZFlashKit does not work with yet: its
	// folder holds its name, its processor and its icon, nothing else.
	SupportPlanned = "planned"
)

// Ref points at a part of a drawing: an element of the view's SVG file
// that carries data-part.
type Ref struct {
	View string `json:"view"`
	Part string `json:"part"`
}

// Offset moves a mark from where the drawing code would put it: x and y,
// in the units of the figure, from the middle of the part.
type Offset [2]float64

// Slot is a card slot of the camera.
type Slot struct {
	// Label is what the camera calls the slot ("1", "2"), or "" for a slot
	// without a number.
	Label string `json:"label"`
	// Kind is the card it takes: KindCFexpressB, KindSD or KindMicroSD.
	Kind string `json:"kind"`
	// Part is the slot in the drawing of the slots (Card.Bay).
	Part string `json:"part,omitempty"`
	// Tag moves the name of the slot in that drawing: a name to the left of
	// the slot ends there, one to the right starts there, and one straight
	// above or below it (x 0) is centred on it.
	Tag *Offset `json:"tag,omitempty"`
}

// Bay is an enlarged drawing of the card slots with their cover open, seen
// straight from the side the card goes in from, so that the slots lie flat
// in it: where they are and which way they lie, as the camera's manual
// shows them.
type Bay struct {
	// View is the drawing. Its file has a part for each slot, and the
	// card, which carries data-part="card": seen end on, in its slot.
	View string `json:"view"`
	// Slide is for a drawing from another side, in which the card moves
	// across the picture to go in: how far, x and y in the units of that
	// drawing. Without it the card goes straight in, away from the viewer.
	Slide *Offset `json:"slide,omitempty"`
}

// Door is a cover of the camera, and the side its contents go in from.
type Door struct {
	Ref
	From Direction `json:"from"`
}

// Card is the memory card the camera boots ZFlashCore from.
type Card struct {
	// Kind is KindCFexpressB or KindSD.
	Kind string `json:"kind"`
	// Slots are the slots behind the cover, in the order they sit there.
	Slots []Slot `json:"slots"`
	// Use is which of Slots the card goes in.
	Use int `json:"use"`
	// Door is the cover of the slots.
	Door Door `json:"door"`
	// Bay is the drawing of the slots behind that cover.
	Bay *Bay `json:"bay,omitempty"`
}

// Battery is the camera's battery and the cover of its chamber.
type Battery struct {
	Name string `json:"name"`
	Door Door   `json:"door"`
}

// Button is one of the buttons held to start the camera in firmware mode.
type Button struct {
	Ref
	// Label is what is printed on the button ("ISO", "AF-ON"), the same in
	// every language. A button with a symbol has a Name instead.
	Label string `json:"label,omitempty"`
	// Name names a button without printed letters: the messages
	// "part<Name>" of the catalogs say it in each language.
	Name string `json:"name,omitempty"`
	// Finger is the side the finger that holds it comes from.
	Finger Direction `json:"finger"`
	// Tag moves the number of the button in the drawing.
	Tag *Offset `json:"tag,omitempty"`
}

// Switch is a control that has to be set before the buttons are held: a
// lock to release, a lever to move.
type Switch struct {
	Ref
	// Name names the control and says what to do with it: the messages
	// "part<Name>" and "prep<Name>" of the catalogs.
	Name string `json:"name"`
	// Toward is the side of the drawing the control is moved to.
	Toward Direction `json:"toward"`
	// Finger is the side the finger that moves it comes from.
	Finger Direction `json:"finger,omitempty"`
	// Moves is the part that turns as the control is set, where more of
	// the drawing moves than the control itself: a ring with its marks. It
	// turns about its own middle, by Turn degrees, clockwise if positive.
	Moves string  `json:"moves,omitempty"`
	Turn  float64 `json:"turn,omitempty"`
	// At is where the control is on the camera, when View is an enlarged
	// drawing of it alone: a part of another view, which a line joins to
	// the enlarged drawing.
	At *Ref `json:"at,omitempty"`
	// Tag moves the mark of the control in the drawing.
	Tag *Offset `json:"tag,omitempty"`
}

// Mark is a part the drawings point out, and where its caption goes.
type Mark struct {
	Ref
	Tag *Offset `json:"tag,omitempty"`
}

// Power is the power switch, and how a finger works it.
type Power struct {
	Ref
	// Lever is the part of the switch a finger pushes sideways: the tab of
	// a collar round the shutter-release button. A switch without one is
	// pressed.
	Lever string `json:"lever,omitempty"`
	// Toward is the side the lever is pushed to, to switch on.
	Toward Direction `json:"toward,omitempty"`
	// Finger is the side the finger that works the switch comes from.
	Finger Direction `json:"finger,omitempty"`
	// Moves is the part that turns as the lever is pushed (the collar with
	// what is printed on it), about its own middle, by Turn degrees,
	// clockwise if positive.
	Moves string  `json:"moves,omitempty"`
	Turn  float64 `json:"turn,omitempty"`
	// At is where the switch is on the camera, when View is an enlarged
	// drawing of it: a part of another view, which a line joins to the
	// enlarged drawing.
	At *Ref `json:"at,omitempty"`
	// Tag moves the "ON" beside the switch.
	Tag *Offset `json:"tag,omitempty"`
}

// USB is the USB connector, and the side the cable leaves the drawing on.
type USB struct {
	Ref
	From Direction `json:"from"`
}

// Camera is a camera model.
type Camera struct {
	// ID is what the rest of the app knows the camera by, and the model
	// its patch files are made for.
	ID string `json:"id"`
	// Name is the model as Nikon writes it.
	Name string `json:"name"`
	// Core is the model as ZFlashCore names it in what it reports of
	// itself, where that is not the ID: its builds have names of their
	// own, as "M1" for the ZR. Patch files name the camera by its ID.
	Core string `json:"core,omitempty"`
	// Chip is the camera's image processor, as Nikon names it: "EXPEED 7".
	// Setup groups the cameras by it.
	Chip string `json:"chip"`
	// Support is SupportVerified, SupportUnverified or SupportUnknown; or
	// SupportPlanned, for a camera that has nothing of what follows.
	Support string `json:"support"`
	// Sources are where the facts are from: the manual pages, the notes.
	Sources []string `json:"sources"`
	Card    Card     `json:"card"`
	Battery Battery  `json:"battery"`
	// Prepare are the controls to set before the buttons are held, in the
	// order they are set. Most cameras have none.
	Prepare []Switch `json:"prepare,omitempty"`
	// Chord are the buttons to hold while the camera is switched on: three
	// of them, or none for a camera whose combination is not known.
	Chord []Button `json:"chord"`
	Power Power    `json:"power"`
	Lamp  Mark     `json:"lamp"`
	USB   USB      `json:"usb"`
}

// index is index.json.
type index struct {
	// Order are the folders of the cameras, in the order setup offers them.
	Order []string `json:"order"`
	// Planned are the folders of the cameras ZFlashKit does not work with
	// yet, in the order setup shows them, after the others of their
	// processor. The app's own code never offers them: All, IDs and Find
	// know the cameras of Order alone.
	Planned []string `json:"planned"`
}

var load = sync.OnceValue(func() []Camera {
	all, err := read()
	if err != nil {
		// The files are part of the program: the tests of this package
		// read every one of them.
		panic("cameras: " + err.Error())
	}
	return all
})

// read reads every camera of the index.
func read() ([]Camera, error) {
	data, err := files.ReadFile("index.json")
	if err != nil {
		return nil, err
	}
	var idx index
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("index.json: %w", err)
	}
	all := make([]Camera, 0, len(idx.Order))
	for _, dir := range idx.Order {
		data, err := files.ReadFile(path.Join(dir, "camera.json"))
		if err != nil {
			return nil, err
		}
		var c Camera
		if err := json.Unmarshal(data, &c); err != nil {
			return nil, fmt.Errorf("%s/camera.json: %w", dir, err)
		}
		all = append(all, c)
	}
	return all, nil
}

// All returns the cameras, in the order setup offers them.
func All() []Camera {
	return slices.Clone(load())
}

// IDs returns the IDs of the cameras, in the order setup offers them.
func IDs() []string {
	all := load()
	ids := make([]string, len(all))
	for i, c := range all {
		ids[i] = c.ID
	}
	return ids
}

// Find returns the camera with an ID.
func Find(id string) (Camera, bool) {
	for _, c := range load() {
		if c.ID == id {
			return c, true
		}
	}
	return Camera{}, false
}

// ByModel returns the camera ZFlashCore means by a model name: the one
// whose builds report that name, or whose ID it is.
func ByModel(model string) (Camera, bool) {
	if model == "" {
		return Camera{}, false
	}
	for _, c := range load() {
		if c.Core != "" && strings.EqualFold(c.Core, model) {
			return c, true
		}
	}
	for _, c := range load() {
		if strings.EqualFold(c.ID, model) {
			return c, true
		}
	}
	return Camera{}, false
}
