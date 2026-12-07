# Cameras

Everything ZFlashKit knows about a camera model lives here, one folder per
camera. Nothing about a model is written in the app's code: the Go side
(package `cameras`) and the page (`src/cameras.ts`) both read these files.

```
cameras/
  index.json        the folders, in the order setup offers the cameras
                    ("order"), and those of the planned cameras ("planned")
  z8/
    camera.json     the facts: card, slot, battery, buttons, lamp, USB
    icon.svg        the small picture in "Choose Your Camera"
    back.svg        the camera from behind (always needed)
    top.svg         from above
    front.svg       from the lens side (only if camera.json points at it)
```

To add a camera: copy a folder, name it after the camera's ID in lower
case, change its files, and add the folder to `index.json`. Then:

```bash
go test ./cameras/        # holds every folder to the rules below
npm run dev:web           # then open http://localhost:5173/gallery.html
```

The gallery shows every camera in every drawing of setup. `?camera=Z8`
shows one camera, `?still` holds the animations still, `?parts` outlines
the parts of each view, `?lang=ja` changes the language.

## Planned cameras

"Choose Your Camera" groups the cameras by their image processor (`chip`),
in the order the groups first appear in `index.json`. Under each processor
it also shows the cameras ZFlashKit does not work with yet, greyed out, with
a tip that says so: they are there to be seen and cannot be chosen. Such a
camera is a folder with two files, listed under `"planned"` in
`index.json`:

```jsonc
// z6ii/camera.json
{
  "id": "Z6II",
  "name": "Z6II",
  "chip": "EXPEED 6",
  "support": "planned",
  "sources": ["Z6II Reference Manual p. 1: the camera from the front, for the icon"]
}
```

and its `icon.svg`, drawn as every icon is (see the end of this file).
Nothing else of the app knows these cameras. To make one a camera setup
offers, give its folder everything below and move it from `"planned"` to
`"order"`.

## camera.json

```jsonc
{
  "id": "Z8",              // what the app knows it by, and what its patch files name
  "name": "Z8",            // as Nikon writes it ("Zf" for the ID "ZF")
  "core": "M2",            // optional: the name ZFlashCore's released builds
                           // for this camera report (M1 ZR, M2 Z8, M3 Z6III,
                           // M4 Zf, M5 Z5II, M7 Z9: ZFlashCli's table)
  "chip": "EXPEED 7",      // its image processor: the group it is shown in
  "support": "verified",   // verified: started this way on a real camera
                           // unverified: read from the firmware, not tried
                           // unknown: the button combination is not known
  "sources": ["Z8 Reference Guide p. 36-41, 81-85", "SAPP-ENTRY-MATRIX.md"],

  "card": {
    "kind": "cfb",         // the card ZFlashCore boots from: cfb or sd
    "slots": [             // the slots behind the cover, in the order they
                           // sit there (cfb, sd or microsd); label "" for
                           // a slot with no number; part: the slot in the
                           // drawing of the slots
      { "label": "1", "kind": "cfb", "part": "slot-1" },
      { "label": "2", "kind": "sd", "part": "slot-2" }
    ],
    "use": 0,              // which of them the card goes in
    "door": { "view": "back", "part": "card-door", "from": "right" },
    "bay": { "view": "slots" }   // the drawing of the slots, cover open
  },
  "battery": {
    "name": "EN-EL15c",
    "door": { "view": "back", "part": "battery-door", "from": "down" }
  },

  "prepare": [             // optional: controls to set BEFORE the buttons
                           // are held, in order (this is the Z9's lock)
    { "view": "lock", "part": "vertical-lock", "name": "verticalLock", "toward": "up",
      "finger": "right", "moves": "vertical-lock-ring", "turn": -38,
      "at": { "view": "back", "part": "vertical-lock-place" } }
  ],
  "chord": [               // the three buttons held while switching on,
                           // or [] when support is "unknown"
    { "view": "top",  "part": "iso",     "label": "ISO",    "finger": "up" },
    { "view": "back", "part": "af-on",   "label": "AF-ON",  "finger": "right" },
    { "view": "top-switch", "part": "shutter", "name": "shutter", "finger": "down" }
  ],
  "power": { "view": "top-switch", "part": "power", "lever": "power-lever",
             "toward": "right", "moves": "power", "turn": 41,
             "at": { "view": "back", "part": "switch-place" } },
  "lamp":  { "view": "back", "part": "lamp" },
  "usb":   { "view": "back", "part": "usb", "from": "left" }
}
```

- `view` and `part` point at an element of that view's SVG file that carries
  `data-part="<part>"`.
- `from` and `finger` are the side of the drawing something arrives from:
  `left`, `right`, `up` or `down`. A card door with `"from": "right"` opens
  to the right of the drawing; a battery with `"from": "down"` is pushed up
  into the camera from below; `usb.from` (`left` or `right`) is the side the
  cable leaves on.
- A button has either `label`, the letters printed on it (the same in every
  language: "ISO button"), or `name` for a button marked with a symbol. A
  name `shutter` is said by the message `partShutter` in `locales/*.json`,
  so a new name needs that message in all twelve catalogs.
- `card.bay` is the drawing of the card slots with their cover open
  (`slots.svg`): an enlarged drawing in its own units, seen STRAIGHT from
  the side the card goes in from (the grip side for a cover on the side,
  from below for slots in the battery chamber), so that the slots lie flat
  in it: upright slits drawn upright, each where it really is relative to
  the other and to the opening, as the manual shows them. Say in the file's
  comment which way the camera lies. It holds a part for every slot
  (`slots[].part`), drawn hollow as an empty slot, and the card, always
  `data-part="card"`, drawn end on in the slot it goes in. Step 3 shows the
  drawing beside the camera, lights that slot, writes each slot's name
  beside it (`slots[].tag` moves the name, x and y from the middle of the
  slot: put it where the camera itself marks the number, if it does; a name
  to the left ends there, one to the right starts there, and one straight
  above or below, x 0, is centred on its slot), and shows the card arriving
  in its slot from larger, as if from the viewer. A chamber that holds the
  battery too is drawn as the manual's own drawing of the slots has it:
  with the battery out if it hides a slot, its well drawn empty. (A drawing from another side can give
  `bay.slide`, x and y in its own units: the card then moves across the
  drawing by that much instead, and should be written before the surface it
  goes in behind.) A camera without `bay` gets a plain list of its slots.
- `power` is the power switch, which the last finger of step 4 works. With
  `lever` (the part a finger pushes: the tab of a collar round the
  shutter-release button) and `toward`, the finger swipes the lever to
  that side; without them it presses the switch. `finger` is the side that
  finger comes from (`up` if left out). `moves` and `turn` make the switch
  turn as it is pushed, as for `prepare` below: on the Z9 the collar turns
  with OFF and ON printed on it, until ON stands at the dash on the body.
- A control that is too small to read on a view of the whole camera gets
  an enlarged drawing: a further SVG file, drawn larger than life in its
  own units, with a circle round it. Its viewBox sets how large it stands
  beside the camera (130 against a camera 149 wide is a good size). Give
  `at`: a part of an ordinary view that marks where the control is (a
  `ghost` strip on the edge if it is round a corner or on another side),
  to which step 4 joins the drawing with a dashed line. A drawing named
  after the side it shows and what is on it (`top-switch.svg`) stands and
  is captioned as that side; one named freely (`lock.svg`) stands right
  after the view its control is on. Draw the
  marks the camera prints (L, OFF, ON) as shapes, a little larger than
  they are: they are what the user looks for.
- `prepare` is for a camera that needs something set first, such as the
  Z9, whose lower AF-ON button does nothing until the lock of the
  vertical-shooting controls is released. Step 4 lights the control, moves
  it with a finger that comes from `finger`, and shows its sign (an arrow
  in a ring, pointing `toward` the side it is moved to) in the legend. A
  control that turns names in `moves` the part that turns with it (a ring
  with its marks, whose box is centred on the middle it turns about) and in
  `turn` the degrees, clockwise if positive; without `finger`, an arrow
  beside the control shows the way. A name `verticalLock` needs two
  messages in every catalog: `partVerticalLock` names the control, and
  `prepVerticalLock` is the sentence that tells the user what to do, which
  step 4 says before the sentence about the buttons.
- `tag` moves a mark, `[x, y]` in the units of the figure. On a button it
  is where the number goes, from the middle of the button; on `power`, where
  "ON" goes, from the middle of the switch; on `lamp` it shifts the caption
  from its usual place under the camera; on a control of `prepare`, where
  its sign goes, from the middle of the control. Leave it out first, look
  at the gallery, add it where marks collide.

## Drawings

Every drawing is a small SVG file drawn in **millimetres**: `viewBox="0 0
W H"` where W and H are the size of the camera seen from that side, with
whatever sticks out (eyecup, dials, the lens mount where the manual's top
view shows it). The app scales the views to fit and keeps their lines the
same weight at any size.

- `back`: as the photographer holds it: monitor facing you, grip on the right.
- `top`: looking down on it from behind: the back of the camera at the
  bottom of the drawing, the lens mount at the top, grip on the right.
- `front`: from the lens side, so the grip is on the left.

The style is a plain line drawing: the outline, the monitor, the viewfinder,
the dials and buttons that make the model recognisable, about 15 to 35
shapes a view. Proportions and positions follow the drawings in Nikon's
manual; detail does not.

Rules (the tests enforce them):

- Elements: `g`, `path`, `rect`, `circle`, `ellipse`, `line`, `polyline`,
  `polygon`. No text, no `transform`, no `style`, no colours. The `<svg>`
  element itself may carry `fill`, `stroke` and `stroke-width` so the file
  looks right in a viewer; the app ignores them.
- Colours come from `class`:
  - `body`: a solid piece of the camera (filled, so it hides what is behind);
  - `glass`: the monitor, the viewfinder window, the front of a lens;
  - `thin`: a finer line, for small detail;
  - `faint`: a grey line, for seams and things of no importance;
  - `solid`: a small filled mark;
  - `ghost`: not drawn at all: marks a place the app needs that cannot be
    seen from this side, such as a door on the bottom in the back view.
  A shape with no class is an outline with nothing inside.
- A file holds shapes and comments, nothing else: no `<!DOCTYPE>`, no
  `<?…?>`, no other namespace. Numbers are plain decimals, and the numbers
  of `viewBox` and `data-box` are separated by single spaces.
- `camera.json` has exactly the keys shown above, in lower case.
- Shapes are painted in the order they are written: later ones cover earlier.
- A part is a `circle`, `ellipse` or `rect` with `data-part`, or any element
  with `data-part` and `data-box="x y width height"`. Parts stay inside the
  viewBox.

Parts every camera needs, wherever they are:

| part | what | how the app uses it |
|---|---|---|
| the card door | the cover of the card slots; a strip along the edge it opens on | step 3 draws the cover swung open from the `from` edge of this part |
| the battery door | the cover of the battery chamber, a strip along its edge | step 3 pushes the battery in at the middle of this part |
| the buttons of `chord` | each as its own shape | step 4 fills them and brings a finger to each |
| the controls of `prepare` | each as its own shape | step 4 fills them and draws an arrow beside each |
| the power switch | the whole switch, and its lever as a part inside it | step 4 swipes a finger across the lever (or presses the switch) and lights it at "ON" |
| the lamp | the lamp ZFlashCore blinks (the memory card access lamp) | steps 4 and 5 blink it |
| the USB connector | a strip on the edge the cable leaves from | step 6 plugs the cable in there |

`icon.svg` is drawn on `viewBox="0 0 64 48"`: the front of the camera in
five to seven shapes, so the models can be told apart at a glance. Its
shapes are `body` (filled with the colour of the button it sits on), plain
outlines, and `solid` for a small filled mark.
