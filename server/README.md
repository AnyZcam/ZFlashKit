# The ZFlashKit server

What answers on `dl.anyz.cam`: one Cloudflare Worker, on the free plan. It
keeps nothing of its own but counts. The files are release files on GitHub;
the Worker finds the one a request means, hands it over or sends the caller
to it, and counts the download.

The app only ever talks to this address. Where the files are kept is the
Worker's business, and can change without an app update.

## What it answers

| Request | Answer |
|---|---|
| `/zflashkit/update-<target>.json`, `install.sh`, `install.ps1`, `SHA256SUMS` | The file of the app's latest release, a copy of which is kept five minutes |
| `/zflashkit/<archive, delta or installer of a version>` | Counted, then a redirect to that version's release |
| `/zflashkit/latest/mac`, `/zflashkit/latest/win-x64` | Counted, then a redirect to the newest installer |
| `/catalog/v1/catalog.json` | The signed list of ZFlashCore builds, kept five minutes; an older copy while GitHub cannot be reached |
| `/cores/<tag>/<file>` | Counted, then the release file of ZFlashCore's release `<tag>`; a copy is kept, as it never changes |
| `/plugins` | A redirect to the page plugins are published on |
| Anything else | 404; anything but GET and HEAD, 405 |

Where the files are is in `wrangler.jsonc`: the owner and the repositories
on GitHub, the address of the list, the page of the plugins.

## What it counts

One number per day and file name, in a D1 database: `migrations/` has the
one table. Nothing of who asked is kept: no address, no browser, no
country. Checks for updates and fetches of the list are not counted. A
count that fails never fails a download.

```sh
npm run counts     # the totals per file
```

## The list of ZFlashCore builds

`catalog/payload.json` is the list as it is read and edited, and
`catalog/catalog.json` the signed list the Worker hands out. `zfpub`, in
`../cmd/zfpub`, keeps both:

```sh
go run ./cmd/zfpub core -camera ZR -version 0.2.0 -path cores/v0.2.0/NAME IMAGE
go run ./cmd/zfpub list
go run ./cmd/zfpub sign -key /path/to/catalog.key     # publishes: numbers the list and signs it
go run ./cmd/zfpub verify -pub c1:… -base https://dl.anyz.cam
```

(from the repository's root). A build is live once its image is a file of
ZFlashCore's release `<tag>`, and the signed list that names it is pushed.
The app takes a list only from a key built into it
(`../internal/hub/keys.go`), and never an older one than it has seen; it
takes an image only when it is the file the list describes.

`zfpub keygen -id c1 -out FILE` makes the key. Its private half signs the
list and stays with whoever publishes; its public half goes into the app.

## Develop

The Worker's logic is `src/handler.ts`, which gets everything from outside
passed in; `test/` runs it against a pretend GitHub, cache, clock and
database.

```sh
npm install
npm test           # bun test
npm run typecheck
```

To run it on this computer against files of your own in place of GitHub:

```sh
# a folder laid out as GitHub's addresses are:
#   OWNER/ZFlashKit/releases/latest/download/update-darwin-universal.json
#   OWNER/ZFlashCore/releases/download/v0.2.0/NAME
python3 -m http.server 8799 --bind 127.0.0.1 --directory /path/to/that/folder

wrangler d1 migrations apply zflashkit-counts --local
wrangler dev --local --port 8787 \
  --var GITHUB_BASE:http://127.0.0.1:8799 \
  --var CATALOG_URL:http://127.0.0.1:8799/catalog/catalog.json
```

and point a development app at it, with the public half of the key the
list was signed with:

```sh
ZFLASHKIT_SERVER=http://127.0.0.1:8787 ZFLASHKIT_CATALOG_KEY=t1:… npm run dev
```

The app takes a key from the environment only for a server on this
computer.

## Deploy

```sh
wrangler d1 create zflashkit-counts      # once: its id goes into wrangler.jsonc
wrangler d1 migrations apply zflashkit-counts --remote
wrangler deploy
```

The Worker answers on `dl.anyz.cam` only, as a custom domain of the zone,
and not on a `workers.dev` address, where the cache it keeps its copies in
does not work.
