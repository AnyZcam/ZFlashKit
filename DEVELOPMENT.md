# Developing ZFlashKit

The desktop app (macOS and Windows) that installs and reverts plugins on a
camera running ZFlashCore, and flashes its firmware. Built with
[MyGo](https://github.com/egoist/mygo): the window is a web page (React,
in `src/`) that calls Go services through a generated, typed client.

## Status

| | Interface in `internal/backend` | Today |
|---|---|---|
| The camera on USB | `Camera` | real: `internal/backend/zfccam`, which runs **ZFlashCli** (see below). Read, Install and Revert were run on a ZR with ZFlashCore 0.1.0 and ZFlashCli 0.1.0; the app is now written for ZFlashCli 0.2.0, which it has not run on a camera yet. Flash has never been run on a camera |
| The memory card in a reader (partition table, MBR, copy, unmount) | `CardReader` | written for macOS, Windows and Linux in the module `cardtool`, a repository of its own beside this one (`../cardtool`, see its README), which `internal/cardreader` puts into the app's words. The macOS and Windows parts passed against card images (macOS: `hdiutil` images; Windows 11: a VM, see below); neither has met a real card yet. In a development build the simulated card is the default |
| The server (ZFlashCore download, app updates) | `Server` | real: `internal/hub`, which asks the Worker of `server/` (see its README) for the signed list of ZFlashCore builds and for the image, and keeps what it checked. It ran against that Worker on this computer, from macOS and from Windows 11 in a VM. The Worker is on `dl.anyz.cam` since 2026-12-07, with no release and no list of builds published yet, so the app finds neither there. In a development build the simulated server is the default |

A development build (`npm run dev`, or a build made with `-debug`) starts
with its **simulator**, which has a window of its own (Develop › Show
Simulator) to insert a card and make the server fail. In that window the
camera is either **On USB** (the real one, the default) or **Simulated**,
with controls to plug it in, put it in a state of its plugin, and make its
next job go wrong; the card reader and the server are switched the same
way.

A release has no simulator, and pretends nothing: it talks to the camera
on USB, this computer's card reader and the real server. Started with
`ZFLASHKIT_CAMERA=sim` it has the simulator too, as for a demonstration.

## The camera on USB

The app does not speak the camera's protocol itself. It carries
**ZFlashCli** (zfc for short), the command-line client of ZFlashCore, as a
helper executable, and runs it once per question or job: zfc takes the
camera's serial port, runs its commands, prints JSON, and lets go. The
contract is ZFlashCli's `docs/GUIDE-PRODUCTION.md` and its own help. The app
needs ZFlashCli 0.2.0 or newer.

- `scripts/build-zfc.sh` builds ZFlashCli into `resources/<platform>/bin/`,
  from where MyGo ships and signs it, the way ZFlashCli builds its own
  releases (its version stamped in); `npm run build` runs it first. It
  leaves the commit it built and ZFlashCli's licence beside it. The outputs
  are not kept in git: **run `npm run zfc` once after cloning**, and again
  when ZFlashCli changes. `ZFLASHCLI_DIR` says where ZFlashCli is: a
  checkout, or a repository without one (a bare repository), of which
  `ZFLASHCLI_REF` names the commit to build (HEAD when not set). Without
  `ZFLASHCLI_DIR` it is looked for at `../../ZFlashCli`.
- `internal/zfcli` finds and runs zfc and decodes what it prints; it also
  finds the camera's serial port, by its USB identity (`1209:0001`), with
  `ioreg` on macOS and the system's device list on Windows. No other serial
  device is ever opened.
- `internal/backend/zfccam` is the camera in the app's words: connected
  while its port is there and it answered; a job is a run of zfc, followed
  from outside when the cable is lost, since the camera then goes on by
  itself. A command that got no answer is never run again: the camera is
  asked where it stands, and its state decides what the page says.
- `internal/saplugin` reads the header of a plugin file (.zplugin), to say
  what it is for before anything is sent. The format is
  `docs/SAPLUGIN-SCHEMA.md` of the zplugin-examples repository, whose
  `plugins/` folder is what `ZFLASHKIT_TEST_PLUGINS=/path/to/plugins go test
  ./internal/saplugin` reads: each file is whole, and is for the model and
  the firmware its name says (`zr-fenestra-c110.zplugin`).

ZFlashCli knows six cameras, each by its own name and by the name its
released ZFlashCore builds report: ZR (`M1`), Z8 (`M2`), Z6III (`M3`), Zf
(`M4`), Z5II (`M5`) and Z9 (`M7`). It says which model it found whichever
name the camera gave, and the app goes by that. `"core"` in a camera's
`camera.json` is the build name, for a camera a ZFlashCli does not name.

**The versions go together.** A ZFlashCore and a ZFlashCli are made for each
other when the first two numbers of their versions are the same (0.2.x with
0.2.y), and the app's own version carries the same two. On a camera whose
ZFlashCore is of another line the app reads and starts no job: the Overview
says which of the two is out of date. A development build of ZFlashCore,
which has no version, is taken as it is.

**A flash** goes: the images to the camera's card, the camera's check of
them, then the flash itself, in which the camera checks them once more,
writes, reads back, and discards its record of a plugin (which is about the
firmware that was there before). The app does not use ZFlashCli's
`flash --force`, which skips the check and keeps that record.

Environment variables, for development:

| | |
|---|---|
| `ZFLASHKIT_CAMERA=sim` | start on the simulated camera; a release, which has no simulator, gets one this way |
| `ZFLASHKIT_ZFC=/path/to/ZFlashCli` | run that ZFlashCli, not the one in the app |
| `ZFLASHKIT_CAMERA_PORT=/dev/cu.usbmodem…` | take that serial port for the camera's, without looking for it |
| `ZFLASHKIT_SERVER=http://127.0.0.1:8787` | ask that server, not `dl.anyz.cam`: a development build then starts on the real server |
| `ZFLASHKIT_CATALOG_KEY=t1:…` | take a list of ZFlashCore builds signed with that key: for a server on this computer only |

## The cameras

What the app knows about each camera model is data, not code: a folder per
camera in `cameras/`, with a `camera.json` (the card it boots from and the
slot that card goes in, the battery, the three buttons that start it in
firmware mode, the lamp, the power switch, the USB connector) and its line
drawings as SVG files. Setup draws every step from the folder of the camera
the user chose, and the Go side reads the same files for the list of models
and the card each one takes. `cameras/README.md` says how a folder is
written and how to add a camera; `go test ./cameras/` holds every folder to
those rules.

The facts are from Nikon's manuals (positions, slots, batteries) and from
`../docs/SAPP-ENTRY-MATRIX.md` (which slot boots, which buttons). The Z9 is
not in that document: its slot and its combination (both AF-ON buttons and
the shutter-release button, with the lock of the vertical-shooting controls
released first) are as the project's owner gave them. The Z50II's
combination is read from its firmware and was not tried on a camera.

## The card reader

In the Simulator window, Memory card › Card reader › **This computer**
hands the memory card step to the real reader. It then acts on the card
that is in this computer's reader, as setup says it does:

- it takes removable media for a card (never the system's own disk), and
  of several disks none, and reads which partition table the card has;
- many CFexpress readers show their card as a fixed disk, as a drive in an
  enclosure is shown. Such a disk (outside the computer, on USB or
  Thunderbolt, at most 4.2 TB, with no Mac file system or NTFS) is taken
  for the card when its reader or the card names itself as CFexpress (the
  USB product name or NVMe model, which macOS's I/O registry tells) or
  when it holds a Nikon camera's `DCIM` folders. Otherwise setup lists it
  under **Is This Your Memory Card?**, and nothing is written to it until
  the user clicks **Use This Card**; it is asked again once it is taken
  out. The Simulator's **Shown as a fixed disk** switch shows this;
- the camera's boot loader also refuses cards larger than 2 TiB (it
  numbers sectors with 32 bits), sectors larger than 2048 bytes (4Kn
  cards), and FAT32 with clusters over 1 MiB or fewer than 65,525
  clusters. Such a card is not written to: the card step says why, in
  plain words ("larger than 2 TB", "4K sectors", "format it in the
  camera"). The cluster layout comes from diskutil
  (`VolumeAllocationBlockSize`) and Windows' `GetDiskFreeSpaceW`;
- a **CFexpress 4.0** card may not start the camera either. A card in a
  reader on Thunderbolt or USB4 is on PCI Express itself, and its own Link
  Capabilities say the fastest generation it runs at: 4 (16 GT/s) for a
  CFexpress 4.0 card, 3 at most for a 2.0 one. cardtool reads it from the
  I/O registry on macOS (`IOPCIExpressLinkCapabilities` of the NVMe
  controller above the disk) and from `DEVPKEY_PciDevice_MaxLinkSpeed` on
  Windows. The card step then warns of it, and goes on (the Simulator's
  **CFexpress 4.0** switch). A USB reader hides the link: then only the
  lamp step's note says what such a card looks like (the lamp flashing
  about 5 seconds after the camera is switched on);
- the cameras read **FAT32 and exFAT**. A card with another file system,
  with none, with no partition table, or with partitions the app would
  have to guess among is not touched: an alert asks the user to format it
  themselves as FAT32 or exFAT, and **Check Again** reads the card anew;
- **Convert to MBR**, on the user's click, converts a GPT card as
  `GPT-TO-MBR-AGENT-PROMPT.md` (kept beside this repository, in
  `../docs`, and not in it) found a camera to need it: the card's
  FAT32 or exFAT partition becomes the one, bootable entry of the MBR
  (`80 FE FF FF 0C|07 FE FF FF`, start, size), and the GPT is removed, its
  two headers and two entry arrays zeroed. Only sectors of the partition
  tables are written: the file system and the files stay where they are.
  macOS asks for an administrator's password (through `authopen`, which
  hands the app that one device), Windows for consent (UAC, for a helper
  run of the app) where it does not let the app write the card itself.
  The sectors as they were are kept under the app's data directory, in
  `replaced-sectors/` (not by the Windows helper);
- it copies ZFlashCore to the root of the card as the one file a camera
  starts from, then unmounts the card. A camera starts from the file named
  `SAPPLED*.BIN`, of which there must be exactly one: the file keeps its
  name when it has such a name (a release is `SAPPLED-ZFLASHCORE-M1.BIN`)
  and is named `SAPPLED.BIN` otherwise, and other such files on the card
  are moved aside, to `PARK.BIN`, `PARK1.BIN` and so on, never deleted.
  With the simulated server, "ZFlashCore" is a 1 MB placeholder.

`ZFLASHKIT_CARD_DEVICE=disk7` (macOS) or a drive number (Windows) makes the
reader take that disk for the card whatever it is: for development, on a
disk image. The reader has a command of its own, `cardtool`, to try all
of this without the app, on a card or on an image of one in a file; its
tests, and those that create and attach their own disk images, are in
`../cardtool`.

What the conversion does that the document does not say, or says
otherwise:

- the document was tried with FAT32 only. For exFAT the entry's type is
  0x07, as the cameras write it when they format a card; that is not
  tried on a camera yet;
- beside the card's one FAT32 or exFAT partition, the EFI system
  partition Disk Utility adds to larger cards and the reserved partition
  Windows adds are let be: the MBR does not name them. The document stops
  at any second partition; this case is not tried on a camera either;
- the backup GPT, at the end of the card, is zeroed first, then the first
  sector and the primary GPT in one write, so that a card pulled out in
  between never holds both tables. A conversion that was interrupted
  there is finished by the next one;
- a card that has an MBR already is never written, also one whose first
  entry is not marked bootable, as the cameras leave it.

Known limits:

- a card that has an MBR is used as it is, and never written. What is
  left of a GPT behind it (the "MBR entry added, GPT kept" card of the
  document, which a camera starts from and may call damaged) shows only
  in the card's own sectors, which macOS gives to root alone and Windows
  to administrators: the app does not ask for a password just to look,
  and where it can read them (a disk image) it says so in the log and
  goes on. Removing such a leftover is not built;
- a USB stick is removable media too: with nothing else in a reader, it is
  taken for the card. The card's row names the disk and its size;
- cards with sectors of 4096 bytes are not converted yet;
- on Windows, a reader on Thunderbolt (an NVMe drive there) is taken only
  when it names itself as CFexpress: it is not offered otherwise, as an
  internal NVMe drive looks the same. The fixed-disk rules were tried with
  unit tests only, without a real CFexpress reader;
- a Windows app installed for one user that asks for an administrator's
  consent can be replaced by another program of that user's beforehand,
  which a per-machine install avoids.

Tried on macOS with disk images (`ZFLASHKIT_DISK_TESTS=1`, and the app
itself with `ZFLASHKIT_CARD_DEVICE`): cards with an MBR get the file and
are unmounted; cards with a GPT and FAT32 or exFAT are converted, are
read again by macOS as MBR cards, keep their files and pass `fsck`; Mac
file systems and cards without a partition table get the format alert.
A disk image belongs to the user, so the administrator's password
(`authopen`) is first asked for by a real card. macOS keeps a file's
attributes in a second file on FAT and exFAT (`._name`): the reader
removes the one of the file it copied.

Tried on Windows 11 (26H2, x64) in a QEMU VM, with card images attached
as removable USB media: a card with an MBR and FAT32 or exFAT gets the
file and is unmounted; a card with a GPT and FAT32 or exFAT is converted
after the consent prompt (declining it leaves the card as it was), still
mounts, keeps its files and passes chkdsk; cards with NTFS, ext4 or no
partition table get the format alert and keep their sectors; the helper
refuses the system's disk, a drive that is not there and a partition it
was not shown. Windows writes a disk signature of its own into an MBR
that has none (bytes 0x1B8 to 0x1BB), as it does to any such card. Not
tried there: a standard user (the prompt then asks for an
administrator's password), a write-protected card, real readers.

A card whose reader does not say what it is counts as the camera's
first-slot card.

Also open: the button names of setup's firmware-mode step are
(`[BUTTON A]`…).

## Updates and releases

The app updates itself with MyGo's signed updater: the notice in the
sidebar opens a sheet with the version's release notes (its section of
`CHANGELOG.md`) and "Install and Restart". It never restarts while a job
runs on the camera or a memory card is written. Where the app cannot
replace itself (a development build, an app built without an update key),
the sheet opens the download page instead. "Check for updates on startup"
in Settings turns the check off.

The update key's public half is `updateKey` in `mygo.config.ts`; builds
without one have no update of their own. The update files are release
files of this repository on GitHub, handed out by the server of `server/`
at `https://dl.anyz.cam/zflashkit`.

`scripts/release.sh` builds a release (macOS universal and Windows x64):
it builds ZFlashCli, runs `mygo build` with the key, and puts
`scripts/mac/Allow ZFlashKit to Open.command` into the Mac disk image. The
Mac app is signed ad hoc, so macOS does not open it as downloaded: that
script takes the download mark off the copy in Applications. An app that
updates itself needs none of it. The Windows installer is made with NSIS:
the script stops when `makensis` is not there, where a plain build would
leave the installer out. With `-publish` the script uploads everything to
a draft release, the update files last; publishing the draft is what makes
installed apps see it.

The update, the installer `scripts/release.sh` makes, and `install.ps1`
ran on Windows 11 in a VM, and the update on macOS, each against the
Worker on this computer; none has run against the real address yet, which
has no release to hand out.

To try an update without the real server, see `server/README.md`: a
development app pointed at a server on this computer (`ZFLASHKIT_SERVER`)
takes its own updates from there too, still checked against the key it was
built with. A build made with `-debug` counts as a development build
unless it is started with `MYGO_ENV=production`.

## Develop

This folder is the repository. The documents the app was written from
(what the cameras need of a card, and how they start from one) are kept
beside it, in `../docs`, outside version control.

Needs Go 1.27.3+ (an older Go downloads it by itself) and
[Bun](https://bun.sh), which `npm install` also brings as a dev dependency.

The card reader is the module `cardtool`, which `go.mod` takes from
`../cardtool`: that repository has to lie beside this one to build the app.
ZFlashCli is built from its repository (see "The camera on USB").

```sh
npm install        # or: bun install
npm run zfc        # ZFlashCli, into resources/: once, and when it changes
                   # (ZFLASHCLI_DIR=/path/to/ZFlashCli.git npm run zfc)
npm run dev        # the app, with live reload
npm run build      # packaged apps in build/, for this machine
npx mygo build -platform darwin/universal,windows/amd64,windows/arm64
```

The Windows installer needs NSIS (`makensis`) on a Mac; without it the
build makes `ZFlashKit.exe` only. Windows needs the WebView2 Runtime, which
Windows 11 includes.

## Layout

```
cmd/zflashkit/     the app's Go package:
  main.go          wiring: the backends, the services, the windows, the menu
  app.go           service App: version, appearance, language, updates
  camera.go        service Camera: the link, the camera's state, firmware jobs
  awake_*.go       keeps the computer awake while a job runs
  setup.go         service Setup: the camera model and the memory card step
  log.go           service Log: the session's log
  simulator.go     service Simulator and its window
cameras/           the camera models: a folder each (facts and drawings), see its README
internal/backend/  the interfaces; sim/, their simulator; zfccam/, the camera on USB
internal/zfcli/    runs ZFlashCli, decodes what it prints, finds the camera's port
internal/saplugin/ reads the header of a plugin file
internal/catalog/  the signed list of ZFlashCore builds: its format, signing, checking
internal/hub/      the real server as the app reaches it: the list, the checked download, what is kept
internal/vers/     version numbers and their lines
cmd/zfpub/         the tool that keeps and signs the list of ZFlashCore builds
server/            the Cloudflare Worker on dl.anyz.cam, and the published list (see its README)
internal/cardreader/ the real card reader: the module cardtool (../cardtool), in the app's words
scripts/           build-zfc.sh, which builds ZFlashCli into resources/; release.sh, which
                   builds a release; mac/, what goes into the Mac disk image
locales/           the messages, a JSON catalog per language (12)
src/               the page: App.tsx (shell), SetupFlow.tsx, Operation.tsx,
                   pages.tsx, illustrations.tsx (the drawings of setup),
                   cameras.ts (reads cameras/), style.css (the design's tokens)
gallery.html       every camera in every drawing, for whoever draws one:
                   `npm run dev:web`, then /gallery.html (not part of the app)
```

`src/mygo.ts`, `src/locales.ts` and `locales/catalog_gen.go` are generated
by `mygo dev`, `mygo build` and `mygo generate`.

## Driving the app from a script

With the `e2e` build tag the app takes MyGo's automation plugin, which a
test runner or an agent drives through a socket (`eval` in the page,
screenshots):

```sh
GOFLAGS=-tags=e2e MYGO_AUTOMATION=$HOME/Library/Caches/zflashkit-e2e.sock npm run dev
```

