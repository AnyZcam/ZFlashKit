package cameras

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The tests read every camera folder as the page will, and hold it to the
// rules of README.md: a camera that passes here draws in the app.

// box is where a part is in its drawing.
type box struct{ x, y, w, h float64 }

// drawing is an SVG file of a camera, as far as the app looks at it.
type drawing struct {
	width, height float64
	parts         map[string]box
}

// The elements and attributes a drawing may use. The page puts the files
// into itself as they are, so they hold shapes and nothing else.
var (
	shapes     = []string{"g", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon"}
	attributes = []string{
		"d", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r",
		"x1", "y1", "x2", "y2", "points", "fill-rule", "class", "data-part", "data-box",
	}
	// The root may also say how the file looks on its own, in a viewer.
	rootAttributes = []string{"xmlns", "viewBox", "fill", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin"}
	classes        = []string{"body", "glass", "thin", "faint", "solid", "ghost"}
)

// decimal is a number as both Go and the page read it: no "NaN", no "Inf",
// no hexadecimal.
var decimal = regexp.MustCompile(`^-?(\d+\.?\d*|\.\d+)$`)

func number(t *testing.T, file, name, value string) float64 {
	t.Helper()
	f, err := strconv.ParseFloat(value, 64)
	if err != nil || !decimal.MatchString(value) {
		t.Errorf("%s: %s=%q is not a plain number", file, name, value)
		return 0
	}
	return f
}

// svgSpace is the namespace every element of a drawing is in.
const svgSpace = "http://www.w3.org/2000/svg"

// readDrawing parses an SVG file and checks it against the rules.
func readDrawing(t *testing.T, file string) drawing {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	d := drawing{parts: map[string]box{}}
	dec := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		switch el := tok.(type) {
		case xml.Directive, xml.ProcInst:
			// A comment is fine, and the page leaves it out; these are not
			// shapes, and have no business in a drawing.
			t.Errorf("%s: a drawing has no <!DOCTYPE> and no <?…?>", file)
		case xml.EndElement:
			depth--
		case xml.CharData:
			if strings.TrimSpace(string(el)) != "" {
				t.Errorf("%s: text %q: a drawing holds shapes only", file, strings.TrimSpace(string(el)))
			}
		case xml.StartElement:
			depth++
			if el.Name.Space != svgSpace {
				t.Errorf("%s: <%s> is not an SVG element (namespace %q)", file, el.Name.Local, el.Name.Space)
			}
			attrs := map[string]string{}
			for _, a := range el.Attr {
				if a.Name.Space != "" {
					t.Errorf("%s: <%s> has %s:%s: attributes carry no namespace", file, el.Name.Local, a.Name.Space, a.Name.Local)
				}
				attrs[a.Name.Local] = a.Value
			}
			if depth == 1 {
				if el.Name.Local != "svg" {
					t.Fatalf("%s: the root is <%s>, not <svg>", file, el.Name.Local)
				}
				for name := range attrs {
					if !slices.Contains(rootAttributes, name) {
						t.Errorf("%s: <svg> has %s: only %v are allowed there", file, name, rootAttributes)
					}
				}
				vb := strings.Split(attrs["viewBox"], " ")
				if len(vb) != 4 || vb[0] != "0" || vb[1] != "0" {
					t.Fatalf("%s: viewBox=%q: it has to be \"0 0 width height\"", file, attrs["viewBox"])
				}
				d.width, d.height = number(t, file, "viewBox width", vb[2]), number(t, file, "viewBox height", vb[3])
				continue
			}
			if !slices.Contains(shapes, el.Name.Local) {
				t.Errorf("%s: <%s> is not allowed: only %v", file, el.Name.Local, shapes)
				continue
			}
			for name, value := range attrs {
				if !slices.Contains(attributes, name) {
					t.Errorf("%s: <%s> has %s: only %v are allowed (colours come from class)", file, el.Name.Local, name, attributes)
				}
				if name == "class" {
					for _, c := range strings.Fields(value) {
						if !slices.Contains(classes, c) {
							t.Errorf("%s: class %q is not one of %v", file, c, classes)
						}
					}
				}
			}
			id, ok := attrs["data-part"]
			if !ok {
				continue
			}
			if _, dup := d.parts[id]; dup {
				t.Errorf("%s: data-part %q is there twice", file, id)
			}
			var b box
			get := func(name string) float64 { return number(t, file, id+" "+name, attrs[name]) }
			switch {
			case attrs["data-box"] != "":
				f := strings.Split(attrs["data-box"], " ")
				if len(f) != 4 {
					t.Errorf("%s: %s: data-box=%q has to be \"x y width height\"", file, id, attrs["data-box"])
					continue
				}
				b = box{number(t, file, id, f[0]), number(t, file, id, f[1]), number(t, file, id, f[2]), number(t, file, id, f[3])}
			case el.Name.Local == "circle":
				r := get("r")
				b = box{get("cx") - r, get("cy") - r, 2 * r, 2 * r}
			case el.Name.Local == "ellipse":
				rx, ry := get("rx"), get("ry")
				b = box{get("cx") - rx, get("cy") - ry, 2 * rx, 2 * ry}
			case el.Name.Local == "rect":
				b = box{get("x"), get("y"), get("width"), get("height")}
			default:
				t.Errorf("%s: %s is a <%s>: a part is a circle, an ellipse or a rect, or says its place in data-box", file, id, el.Name.Local)
				continue
			}
			if b.w <= 0 || b.h <= 0 {
				t.Errorf("%s: %s has no size", file, id)
			}
			const slack = 0.5
			if b.x < -slack || b.y < -slack || b.x+b.w > d.width+slack || b.y+b.h > d.height+slack {
				t.Errorf("%s: %s (%v) is outside the drawing (%v by %v)", file, id, b, d.width, d.height)
			}
			d.parts[id] = b
		}
	}
	if d.width <= 0 || d.height <= 0 {
		t.Fatalf("%s: no size", file)
	}
	return d
}

// messages are the names the English catalog has.
func messages(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile("../locales/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// object reads an object of camera.json and holds it to its keys, spelled
// as they are here: the page reads them as they are written, where Go's
// decoder would take "Finger" for "finger" and a missing key for an empty
// value.
func object(t *testing.T, what string, raw json.RawMessage, required []string, optional ...string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Errorf("%s is not an object: %v", what, err)
		return map[string]json.RawMessage{}
	}
	for _, k := range required {
		if _, ok := m[k]; !ok {
			t.Errorf("%s: %q is missing", what, k)
		}
	}
	for k := range m {
		if !slices.Contains(required, k) && !slices.Contains(optional, k) {
			t.Errorf("%s: %q is not a key of it (keys are lower case: %v %v)", what, k, required, optional)
		}
	}
	return m
}

// list reads an array of camera.json.
func list(t *testing.T, what string, raw json.RawMessage) []json.RawMessage {
	t.Helper()
	var l []json.RawMessage
	if err := json.Unmarshal(raw, &l); err != nil || l == nil {
		t.Errorf("%s is not a list", what)
	}
	return l
}

// offset holds a tag to its two numbers.
func offset(t *testing.T, what string, raw json.RawMessage) {
	t.Helper()
	if raw == nil {
		return
	}
	var xy []*float64
	if err := json.Unmarshal(raw, &xy); err != nil || len(xy) != 2 || xy[0] == nil || xy[1] == nil {
		t.Errorf("%s has to be [x, y]", what)
	}
}

// filled holds the optional fields of an object that are there to a value
// of their kind: a word that is not empty, or a number. The page reads
// "" and null as they are, and drops a camera for them.
func filled(t *testing.T, what string, m map[string]json.RawMessage, words []string, numbers ...string) {
	t.Helper()
	for _, k := range words {
		raw, ok := m[k]
		if !ok {
			continue
		}
		var s *string
		if err := json.Unmarshal(raw, &s); err != nil || s == nil || *s == "" {
			t.Errorf("%s.%s: leave it out, or give it a value", what, k)
		}
	}
	for _, k := range numbers {
		raw, ok := m[k]
		if !ok {
			continue
		}
		var n *float64
		if err := json.Unmarshal(raw, &n); err != nil || n == nil {
			t.Errorf("%s.%s: leave it out, or give it a number", what, k)
		}
	}
}

// spelling holds a whole camera.json to the keys the page reads.
func spelling(t *testing.T, data []byte) {
	t.Helper()
	door := func(what string, raw json.RawMessage) {
		object(t, what, raw, []string{"view", "part", "from"})
	}
	top := object(t, "camera.json", data, []string{"id", "name", "chip", "support", "sources", "card", "battery", "chord", "power", "lamp", "usb"}, "prepare", "core")
	if raw, ok := top["prepare"]; ok {
		for i, p := range list(t, "prepare", raw) {
			what := fmt.Sprintf("prepare[%d]", i)
			control := object(t, what, p, []string{"view", "part", "name", "toward"}, "at", "tag", "finger", "moves", "turn")
			offset(t, what+".tag", control["tag"])
			filled(t, what, control, []string{"finger", "moves"}, "turn")
			if raw, ok := control["at"]; ok {
				object(t, what+".at", raw, []string{"view", "part"})
			}
		}
	}
	list(t, "sources", top["sources"])
	card := object(t, "card", top["card"], []string{"kind", "slots", "use", "door"}, "bay")
	for i, s := range list(t, "card.slots", card["slots"]) {
		what := fmt.Sprintf("card.slots[%d]", i)
		slot := object(t, what, s, []string{"label", "kind"}, "part", "tag")
		offset(t, what+".tag", slot["tag"])
		filled(t, what, slot, []string{"part"})
	}
	if raw, ok := card["bay"]; ok {
		bay := object(t, "card.bay", raw, []string{"view"}, "slide")
		offset(t, "card.bay.slide", bay["slide"])
	}
	door("card.door", card["door"])
	battery := object(t, "battery", top["battery"], []string{"name", "door"})
	door("battery.door", battery["door"])
	for i, b := range list(t, "chord", top["chord"]) {
		what := fmt.Sprintf("chord[%d]", i)
		button := object(t, what, b, []string{"view", "part", "finger"}, "label", "name", "tag")
		offset(t, what+".tag", button["tag"])
		filled(t, what, button, []string{"label", "name"})
	}
	power := object(t, "power", top["power"], []string{"view", "part"}, "lever", "toward", "finger", "moves", "turn", "at", "tag")
	offset(t, "power.tag", power["tag"])
	filled(t, "power", power, []string{"lever", "toward", "finger", "moves"}, "turn")
	if raw, ok := power["at"]; ok {
		object(t, "power.at", raw, []string{"view", "part"})
	}
	lamp := object(t, "lamp", top["lamp"], []string{"view", "part"}, "tag")
	offset(t, "lamp.tag", lamp["tag"])
	object(t, "usb", top["usb"], []string{"view", "part", "from"})
}

// PartMessage is the name of the message that names a button or a control.
func partMessage(name string) string {
	return "part" + strings.ToUpper(name[:1]) + name[1:]
}

// PrepMessage is the name of the message that says what to do with a
// control before the buttons are held.
func prepMessage(name string) string {
	return "prep" + strings.ToUpper(name[:1]) + name[1:]
}

func TestCameras(t *testing.T) {
	data, err := files.ReadFile("index.json")
	if err != nil {
		t.Fatal(err)
	}
	var idx index
	if err := json.Unmarshal(data, &idx); err != nil {
		t.Fatalf("index.json: %v", err)
	}
	if len(idx.Order) == 0 {
		t.Fatal("index.json lists no camera")
	}

	// Every folder is in the index, and the index names folders only.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() && !slices.Contains(idx.Order, e.Name()) && !slices.Contains(idx.Planned, e.Name()) {
			t.Errorf("the folder %s is not in index.json", e.Name())
		}
	}

	catalog := messages(t)
	directions := []Direction{Left, Right, Up, Down}
	seen := map[string]bool{}
	for _, dir := range idx.Order {
		t.Run(dir, func(t *testing.T) {
			data, err := files.ReadFile(path.Join(dir, "camera.json"))
			if err != nil {
				t.Fatal(err)
			}
			var c Camera
			dec := json.NewDecoder(bytes.NewReader(data))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&c); err != nil {
				t.Fatalf("camera.json: %v", err)
			}
			spelling(t, data)

			if c.ID == "" || c.Name == "" {
				t.Error("id and name are needed")
			}
			if dir != strings.ToLower(c.ID) {
				t.Errorf("the folder of %s is to be named %s", c.ID, strings.ToLower(c.ID))
			}
			if seen[c.ID] {
				t.Errorf("%s is there twice", c.ID)
			}
			seen[c.ID] = true
			if len(c.Sources) == 0 {
				t.Error("sources: say where the facts are from")
			}
			if !chip.MatchString(c.Chip) {
				t.Errorf("chip: %q is not a processor such as EXPEED 7", c.Chip)
			}
			if !slices.Contains([]string{SupportVerified, SupportUnverified, SupportUnknown}, c.Support) {
				t.Errorf("support: %q is not verified, unverified or unknown", c.Support)
			}

			// The drawings: the icon, and a view for each file there is.
			icon := readDrawing(t, path.Join(dir, "icon.svg"))
			if icon.width != 64 || icon.height != 48 {
				t.Errorf("icon.svg is %v by %v: it has to be 64 by 48", icon.width, icon.height)
			}
			views := map[string]drawing{}
			found, _ := filepath.Glob(filepath.Join(dir, "*.svg"))
			for _, file := range found {
				name := strings.TrimSuffix(filepath.Base(file), ".svg")
				if name != "icon" {
					views[name] = readDrawing(t, file)
				}
			}
			if _, ok := views["back"]; !ok {
				t.Error("back.svg is needed")
			}
			check := func(what string, r Ref) {
				t.Helper()
				v, ok := views[r.View]
				if !ok {
					t.Errorf("%s: there is no %s.svg", what, r.View)
					return
				}
				if _, ok := v.parts[r.Part]; !ok {
					t.Errorf("%s: %s.svg has no data-part=%q", what, r.View, r.Part)
				}
			}
			side := func(what string, d Direction, allowed ...Direction) {
				t.Helper()
				if len(allowed) == 0 {
					allowed = directions
				}
				if !slices.Contains(allowed, d) {
					t.Errorf("%s: %q is not one of %v", what, d, allowed)
				}
			}

			// The card.
			if c.Card.Kind != KindCFexpressB && c.Card.Kind != KindSD {
				t.Errorf("card.kind %q: cfb or sd", c.Card.Kind)
			}
			if len(c.Card.Slots) == 0 || len(c.Card.Slots) > 3 {
				t.Errorf("card.slots has %d slots: the drawing of them has room for one to three", len(c.Card.Slots))
			}
			for i, s := range c.Card.Slots {
				if !slices.Contains([]string{KindCFexpressB, KindSD, KindMicroSD}, s.Kind) {
					t.Errorf("card.slots[%d].kind %q: cfb, sd or microsd", i, s.Kind)
				}
			}
			if c.Card.Use < 0 || c.Card.Use >= len(c.Card.Slots) {
				t.Errorf("card.use %d is not one of the slots", c.Card.Use)
			} else if got := c.Card.Slots[c.Card.Use].Kind; got != c.Card.Kind {
				t.Errorf("card.use is a %s slot, and the card is %s", got, c.Card.Kind)
			}
			check("card.door", c.Card.Door.Ref)
			side("card.door.from", c.Card.Door.From)
			// The drawing of the slots: every slot is in it, and the card.
			if bay := c.Card.Bay; bay != nil {
				check("card.bay (the card)", Ref{bay.View, "card"})
				for i, s := range c.Card.Slots {
					if s.Part == "" {
						t.Errorf("card.slots[%d]: with a drawing of the slots, each slot says its part in it", i)
						continue
					}
					check(fmt.Sprintf("card.slots[%d]", i), Ref{bay.View, s.Part})
				}
			} else {
				for i, s := range c.Card.Slots {
					if s.Part != "" || s.Tag != nil {
						t.Errorf("card.slots[%d]: part and tag are for a camera with card.bay", i)
					}
				}
			}

			// The battery.
			if c.Battery.Name == "" {
				t.Error("battery.name is needed")
			}
			check("battery.door", c.Battery.Door.Ref)
			side("battery.door.from", c.Battery.Door.From)

			// The buttons.
			switch c.Support {
			case SupportVerified, SupportUnverified:
				if len(c.Chord) != 3 {
					t.Errorf("chord has %d buttons: a camera that is %s has three", len(c.Chord), c.Support)
				}
			case SupportUnknown:
				if len(c.Chord) != 0 && len(c.Chord) != 3 {
					t.Errorf("chord has %d buttons: three, or none", len(c.Chord))
				}
			default:
				t.Errorf("support %q: verified, unverified or unknown", c.Support)
			}
			held := map[Ref]bool{}
			for i, b := range c.Chord {
				what := fmt.Sprintf("chord[%d]", i)
				check(what, b.Ref)
				side(what+".finger", b.Finger)
				if held[b.Ref] {
					t.Errorf("%s: %v is there twice", what, b.Ref)
				}
				held[b.Ref] = true
				switch {
				case (b.Label == "") == (b.Name == ""):
					t.Errorf("%s: give label (what is printed on the button) or name (a message), one of them", what)
				case b.Name != "":
					if _, ok := catalog[partMessage(b.Name)]; !ok {
						t.Errorf("%s: name %q needs the message %s in locales/*.json", what, b.Name, partMessage(b.Name))
					}
				}
			}

			// What is set before the buttons are held.
			for i, p := range c.Prepare {
				what := fmt.Sprintf("prepare[%d]", i)
				check(what, p.Ref)
				side(what+".toward", p.Toward)
				if p.Finger != "" {
					side(what+".finger", p.Finger)
				}
				if p.Moves != "" {
					check(what+".moves", Ref{p.View, p.Moves})
					if p.Turn == 0 {
						t.Errorf("%s: moves needs turn, the degrees it turns by", what)
					}
				} else if p.Turn != 0 {
					t.Errorf("%s: turn is for a control with moves", what)
				}
				if p.At != nil {
					check(what+".at", *p.At)
					if p.At.View == p.View {
						t.Errorf("%s.at: it is where the control is on another view than its own", what)
					}
				}
				if len(c.Chord) == 0 {
					t.Errorf("%s: there is nothing to prepare for without the buttons", what)
				}
				if p.Name == "" {
					t.Errorf("%s: name is needed", what)
					continue
				}
				for _, key := range []string{partMessage(p.Name), prepMessage(p.Name)} {
					if _, ok := catalog[key]; !ok {
						t.Errorf("%s: name %q needs the message %s in locales/*.json", what, p.Name, key)
					}
				}
			}

			check("power", c.Power.Ref)
			if c.Power.Lever != "" {
				check("power.lever", Ref{c.Power.View, c.Power.Lever})
				side("power.toward", c.Power.Toward)
			} else if c.Power.Toward != "" {
				t.Error("power.toward is for a switch with a lever")
			}
			if c.Power.Finger != "" {
				side("power.finger", c.Power.Finger)
			}
			if c.Power.Moves != "" {
				check("power.moves", Ref{c.Power.View, c.Power.Moves})
				if c.Power.Turn == 0 {
					t.Error("power: moves needs turn, the degrees it turns by")
				}
			} else if c.Power.Turn != 0 {
				t.Error("power.turn is for a switch with moves")
			}
			if c.Power.At != nil {
				check("power.at", *c.Power.At)
				if c.Power.At.View == c.Power.View {
					t.Error("power.at: it is where the switch is on another view than its own")
				}
			}
			check("lamp", c.Lamp.Ref)
			check("usb", c.USB.Ref)
			side("usb.from", c.USB.From, Left, Right)
		})
	}
}

// chip is how a processor is written.
var chip = regexp.MustCompile(`^EXPEED [0-9]+$`)

// The cameras that are planned have a name, a processor and an icon, and
// nothing the app could try to set one up with.
func TestPlanned(t *testing.T) {
	data, err := files.ReadFile("index.json")
	if err != nil {
		t.Fatal(err)
	}
	var idx index
	if err := json.Unmarshal(data, &idx); err != nil {
		t.Fatalf("index.json: %v", err)
	}
	offered := IDs()
	seen := map[string]bool{}
	for _, dir := range idx.Planned {
		t.Run(dir, func(t *testing.T) {
			if slices.Contains(idx.Order, dir) {
				t.Fatal("it is among the cameras setup offers too")
			}
			data, err := files.ReadFile(path.Join(dir, "camera.json"))
			if err != nil {
				t.Fatal(err)
			}
			object(t, "camera.json", data, []string{"id", "name", "chip", "support", "sources"})
			var c Camera
			if err := json.Unmarshal(data, &c); err != nil {
				t.Fatalf("camera.json: %v", err)
			}
			if c.ID == "" || c.Name == "" || dir != strings.ToLower(c.ID) {
				t.Errorf("id %q and name %q are needed, and the folder is to be named after the id", c.ID, c.Name)
			}
			if seen[c.ID] || slices.Contains(offered, c.ID) {
				t.Errorf("%s is there twice", c.ID)
			}
			seen[c.ID] = true
			if c.Support != SupportPlanned {
				t.Errorf("support: %q is not planned", c.Support)
			}
			if !chip.MatchString(c.Chip) {
				t.Errorf("chip: %q is not a processor such as EXPEED 6", c.Chip)
			}
			if len(c.Sources) == 0 {
				t.Error("sources: say what the icon is drawn from")
			}
			icon := readDrawing(t, path.Join(dir, "icon.svg"))
			if icon.width != 64 || icon.height != 48 {
				t.Errorf("icon.svg is %v by %v: it has to be 64 by 48", icon.width, icon.height)
			}
			if found, _ := filepath.Glob(filepath.Join(dir, "*.svg")); len(found) != 1 {
				t.Errorf("a planned camera has its icon alone: %v", found)
			}
		})
	}
}

// TestLoad reads the cameras as the app does.
func TestLoad(t *testing.T) {
	all, err := read()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatal("no cameras")
	}
	if _, ok := Find(all[0].ID); !ok {
		t.Errorf("Find(%q) does not find it", all[0].ID)
	}
	if got := IDs(); len(got) != len(all) || got[0] != all[0].ID {
		t.Errorf("IDs() = %v", got)
	}
}

// ZFlashCore names its builds after names of its own: the camera a name
// means is found by it, and else by the camera's ID.
func TestByModel(t *testing.T) {
	for model, want := range map[string]string{
		// The names of the released builds, and the models' own, as
		// ZFlashCli lists the six it is made for.
		"M1": "ZR", "M2": "Z8", "M3": "Z6III", "M4": "ZF", "M5": "Z5II", "M7": "Z9",
		"ZR": "ZR", "Z8": "Z8", "Z6III": "Z6III", "Zf": "ZF", "Z5II": "Z5II", "Z9": "Z9",
		"m1": "ZR", "z6iii": "Z6III",
	} {
		if c, ok := ByModel(model); !ok || c.ID != want {
			t.Errorf("ByModel(%q) = %q %v, want %q", model, c.ID, ok, want)
		}
	}
	for _, model := range []string{"", "M6", "M8", "Z"} {
		if c, ok := ByModel(model); ok {
			t.Errorf("ByModel(%q) = %q, want none", model, c.ID)
		}
	}
	seen := map[string]string{}
	for _, c := range All() {
		if c.Core == "" {
			continue
		}
		if other, ok := seen[strings.ToLower(c.Core)]; ok {
			t.Errorf("%s and %s are both ZFlashCore's %q", other, c.ID, c.Core)
		}
		seen[strings.ToLower(c.Core)] = c.ID
		if other, ok := Find(c.Core); ok && other.ID != c.ID {
			t.Errorf("%s: ZFlashCore's name %q is the ID of another camera", c.ID, c.Core)
		}
	}
}

// The website names the cameras as the app does: under "Available now" the
// ones setup offers, which are the ones ZFlashCore has a build for, and
// under "Coming soon" the planned ones, each list in the app's order. A
// camera that moves here has to move there.
func TestWebsite(t *testing.T) {
	page, err := os.ReadFile("../server/site/index.html")
	if err != nil {
		t.Skip("the website is not beside the app: ", err)
	}
	data, err := files.ReadFile("index.json")
	if err != nil {
		t.Fatal(err)
	}
	var idx index
	if err := json.Unmarshal(data, &idx); err != nil {
		t.Fatalf("index.json: %v", err)
	}
	names := func(dirs []string) []string {
		var out []string
		for _, dir := range dirs {
			data, err := files.ReadFile(path.Join(dir, "camera.json"))
			if err != nil {
				t.Fatal(err)
			}
			var c Camera
			if err := json.Unmarshal(data, &c); err != nil {
				t.Fatalf("%s/camera.json: %v", dir, err)
			}
			out = append(out, c.Name)
		}
		return out
	}
	listed := func(label string) []string {
		_, rest, ok := strings.Cut(string(page), `aria-label="`+label+`">`)
		if !ok {
			t.Fatalf("the page has no list %q", label)
		}
		list, _, _ := strings.Cut(rest, "</ul>")
		var out []string
		for _, m := range regexp.MustCompile(`<span>([^<]+)</span>`).FindAllStringSubmatch(list, -1) {
			out = append(out, m[1])
		}
		return out
	}
	if got, want := listed("Cameras available now"), names(idx.Order); !slices.Equal(got, want) {
		t.Errorf("available now on the page: %v; setup offers %v", got, want)
	}
	if got, want := listed("Cameras coming soon"), names(idx.Planned); !slices.Equal(got, want) {
		t.Errorf("coming soon on the page: %v; planned are %v", got, want)
	}
}
