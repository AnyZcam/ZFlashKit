// The ZFlashKit server: what answers on dl.anyz.cam. It keeps nothing of
// its own but counts: the files are release files on GitHub, and it finds
// the one a request means, hands it over or sends the caller to it, and
// counts the download.
//
// On the website's address, anyz.cam, the files of site/ are served
// without it (wrangler.jsonc, "assets"). What comes to it there is what no
// file answers: the app's own page, which is the home page for now, and
// what is not there at all.
//
// Everything it needs from outside comes in through `deps`, so that the
// tests run it with a pretend GitHub, cache, clock and database.

/** The settings of the Worker: wrangler.jsonc gives them. */
export interface Env {
  /** Who owns the repositories on GitHub. */
  GITHUB_OWNER: string;
  /** The app's repository, whose releases hold its installers and updates. */
  APP_REPO: string;
  /** The app's name in its file names, as "zflashkit". */
  APP_SLUG: string;
  /** What stands before the version in the tag of an app release, as "v". */
  APP_TAG_PREFIX: string;
  /** ZFlashCore's repository, whose releases hold its images. */
  CORE_REPO: string;
  /** Where the signed list of ZFlashCore builds is. */
  CATALOG_URL: string;
  /** The page people get plugins from. */
  PLUGINS_URL: string;
  /**
   * The website's home page, as "https://anyz.cam/". The app's name in its
   * sidebar leads to /zflashkit on that address, which is this page for now.
   */
  SITE_HOME?: string;
  /** Where GitHub is: only tests and local runs say. */
  GITHUB_BASE?: string;
  /** The database the downloads are counted in. */
  COUNTS?: Database;
}

/** As much of a D1 database as the counting needs. */
export interface Database {
  prepare(query: string): { bind(...values: unknown[]): { run(): Promise<unknown> } };
}

/** As much of the Workers cache as the copies need. */
export interface Copies {
  match(key: string): Promise<Response | undefined>;
  put(key: string, response: Response): Promise<void>;
}

export interface Deps {
  fetch(url: string, init?: RequestInit): Promise<Response>;
  cache: Copies;
  now(): Date;
  /** Lets work go on after the answer was sent. */
  waitUntil(work: Promise<unknown>): void;
}

// How long a copy is kept: of what changes with a release, of the list of
// builds as a way out while GitHub cannot be reached, of an image, which
// never changes under its name.
const FIVE_MINUTES = 300;
const THIRTY_DAYS = 30 * 24 * 3600;
const A_YEAR = 365 * 24 * 3600;

// The most a file may weigh that the Worker hands over itself: an update
// manifest is a megabyte at most, an image of ZFlashCore sixteen.
const MAX_SMALL = 1 << 20;
const MAX_IMAGE = 16 << 20;

/** A part of a path: a plain name, and no way up. */
const PART = /^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}$/;
/** A version, as "0.2.1" or "1.0.0-beta.2". */
const VERSION = String.raw`\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?`;

export async function handle(request: Request, env: Env, deps: Deps): Promise<Response> {
  if (request.method !== "GET" && request.method !== "HEAD") {
    return text(405, "Method not allowed\n", { Allow: "GET, HEAD" });
  }
  const head = request.method === "HEAD";
  let path: string;
  let host: string;
  try {
    const url = new URL(request.url);
    path = decodeURIComponent(url.pathname);
    host = url.hostname;
  } catch {
    return notFound();
  }
  // The website's address: the app's page there is the home page for now.
  // The website's files never get here, and nothing else there is the
  // Worker's to answer: the downloads have their own address.
  if (env.SITE_HOME && host === siteHost(env.SITE_HOME)) {
    if (path === "/zflashkit" || path.startsWith("/zflashkit/")) return redirect(env.SITE_HOME);
    return notFound();
  }
  const parts = path.split("/").filter((p, i, all) => !(p === "" && (i === 0 || i === all.length - 1)));
  if (parts.some((p) => !PART.test(p) || p.includes(".."))) return notFound();

  const [first, second, third] = parts;
  if (parts.length === 1 && first === "plugins") {
    return redirect(env.PLUGINS_URL);
  }
  if (parts.length === 2 && first === "zflashkit") {
    return appFile(second!, env, deps, head);
  }
  if (parts.length === 3 && first === "zflashkit" && second === "latest") {
    return latestInstaller(third!, env, deps, head);
  }
  if (parts.length === 3 && first === "catalog" && second === "v1" && third === "catalog.json") {
    return copy("catalog/v1", env.CATALOG_URL, { keep: FIVE_MINUTES, fallback: true, max: MAX_SMALL, type: "application/json" }, deps, head);
  }
  if (parts.length === 3 && first === "cores") {
    const name = `cores/${second}/${third}`;
    const from = `${github(env)}/${env.GITHUB_OWNER}/${env.CORE_REPO}/releases/download/${second}/${third}`;
    const response = await copy(name, from, { keep: A_YEAR, forever: true, max: MAX_IMAGE, type: "application/octet-stream" }, deps, head);
    if (response.status === 200 && !head) count(name, env, deps);
    return response;
  }
  return notFound();
}

/** The host of the website's home page, or "" for an address that is none. */
function siteHost(home: string): string {
  try {
    return new URL(home).hostname;
  } catch {
    return "";
  }
}

function github(env: Env): string {
  return (env.GITHUB_BASE || "https://github.com").replace(/\/+$/, "");
}

/** The files of the app's latest release that say what the latest is. */
function isFeedFile(name: string): boolean {
  return /^update-[a-z0-9]+(?:-[a-z0-9]+)*\.json$/.test(name) || name === "install.sh" || name === "install.ps1" || name === "SHA256SUMS";
}

/**
 * The version of the release an app file belongs to, from its name: an
 * update archive, a delta (which is of the version it leads to), a disk
 * image or a Windows installer. Null for a name that is none of them.
 */
export function versionOf(name: string, slug: string): string | null {
  if (!name.startsWith(slug + "-")) return null;
  const rest = name.slice(slug.length + 1);
  const target = String.raw`(?:darwin|windows|linux)-[a-z0-9]+`;
  const shapes = [
    new RegExp(`^(${VERSION})-${target}\\.tar\\.gz$`),
    new RegExp(`^${VERSION}-to-(${VERSION})-${target}\\.delta$`),
    // A disk image of one architecture says which; the one of both does
    // not. The first shape goes first, or "-arm64" reads as part of a
    // version, as "-beta" is.
    new RegExp(`^(${VERSION})-(?:arm64|amd64)\\.dmg$`),
    new RegExp(`^(${VERSION})\\.dmg$`),
    new RegExp(`^setup-(${VERSION})-[a-z0-9]+\\.exe$`),
  ];
  for (const shape of shapes) {
    const m = shape.exec(rest);
    if (m) return m[1]!;
  }
  return null;
}

function releaseFile(env: Env, version: string, name: string): string {
  return `${github(env)}/${env.GITHUB_OWNER}/${env.APP_REPO}/releases/download/${env.APP_TAG_PREFIX}${version}/${name}`;
}

async function appFile(name: string, env: Env, deps: Deps, head: boolean): Promise<Response> {
  if (isFeedFile(name)) {
    const from = `${github(env)}/${env.GITHUB_OWNER}/${env.APP_REPO}/releases/latest/download/${name}`;
    const type = name.endsWith(".json") ? "application/json" : "text/plain; charset=utf-8";
    return copy(`zflashkit/${name}`, from, { keep: FIVE_MINUTES, max: MAX_SMALL, type }, deps, head);
  }
  const version = versionOf(name, env.APP_SLUG);
  if (!version) return notFound();
  if (!head) count(name, env, deps);
  return redirect(releaseFile(env, version, name));
}

/** The installer of the newest version, for the buttons of the website. */
async function latestInstaller(platform: string, env: Env, deps: Deps, head: boolean): Promise<Response> {
  const kinds: Record<string, { target: string; file: (version: string) => string }> = {
    mac: { target: "darwin-universal", file: (v) => `${env.APP_SLUG}-${v}.dmg` },
    "win-x64": { target: "windows-amd64", file: (v) => `${env.APP_SLUG}-setup-${v}-amd64.exe` },
  };
  const kind = kinds[platform];
  if (!kind) return notFound();
  const manifest = await appFile(`update-${kind.target}.json`, env, deps, false);
  if (manifest.status !== 200) return text(manifest.status === 404 ? 404 : 502, "No release yet\n");
  let version = "";
  try {
    version = String(((await manifest.json()) as { version?: unknown }).version ?? "");
  } catch {
    // Not a manifest: said below.
  }
  if (!new RegExp(`^${VERSION}$`).test(version)) return text(502, "The release does not say its version\n");
  const name = kind.file(version);
  if (!head) count(name, env, deps);
  return redirect(releaseFile(env, version, name));
}

interface CopyOptions {
  /** How long a copy stands in for the file, in seconds. */
  keep: number;
  /** Keep a second copy to hand over while the file cannot be fetched. */
  fallback?: boolean;
  /** The file never changes under its name. */
  forever?: boolean;
  /** The most bytes the file may have. */
  max: number;
  type: string;
}

/**
 * Hands over a file from elsewhere: a copy of it while there is one, and
 * else the file, of which a copy is kept.
 */
async function copy(name: string, from: string, options: CopyOptions, deps: Deps, head: boolean): Promise<Response> {
  const key = "https://copies.zflashkit.invalid/" + name;
  const kept = await deps.cache.match(key).catch(() => undefined);
  if (kept) return head ? bodiless(kept) : kept;

  let response: Response;
  try {
    response = await deps.fetch(from, { redirect: "follow", headers: { "User-Agent": "zflashkit-dl" } });
  } catch {
    return (await older(key, options, deps, head)) ?? text(502, "The file cannot be fetched\n");
  }
  if (response.status === 404) return notFound();
  if (response.status !== 200) {
    return (await older(key, options, deps, head)) ?? text(502, "The file cannot be fetched\n");
  }
  const body = await response.arrayBuffer();
  if (body.byteLength === 0 || body.byteLength > options.max) return text(502, "The file is not what it should be\n");

  const headers = {
    "Content-Type": options.type,
    "Content-Length": String(body.byteLength),
    "Cache-Control": `public, max-age=${options.keep}${options.forever ? ", immutable" : ""}`,
    "X-Content-Type-Options": "nosniff",
  };
  const answer = new Response(body, { status: 200, headers });
  deps.waitUntil(deps.cache.put(key, answer.clone()).catch(() => {}));
  if (options.fallback) {
    const spare = new Response(body, { status: 200, headers: { ...headers, "Cache-Control": `public, max-age=${THIRTY_DAYS}` } });
    deps.waitUntil(deps.cache.put(key + "?older", spare).catch(() => {}));
  }
  return head ? bodiless(answer) : answer;
}

/** The copy kept for when a file cannot be fetched, if there is one. */
async function older(key: string, options: CopyOptions, deps: Deps, head: boolean): Promise<Response | undefined> {
  if (!options.fallback) return undefined;
  const spare = await deps.cache.match(key + "?older").catch(() => undefined);
  if (!spare) return undefined;
  const headers = new Headers(spare.headers);
  // It is not known how old it is: nobody is to keep it.
  headers.set("Cache-Control", "no-store");
  headers.set("X-ZFlashKit-Copy", "older");
  return new Response(head ? null : spare.body, { status: 200, headers });
}

/**
 * Counts a download, once the answer is on its way. Nothing of who asked is
 * kept: the day and the file's name. A count that fails is let go.
 */
function count(name: string, env: Env, deps: Deps): void {
  const db = env.COUNTS;
  if (!db) return;
  const day = deps.now().toISOString().slice(0, 10);
  const work = (async () => {
    try {
      await db
        .prepare("INSERT INTO downloads (day, name, count) VALUES (?1, ?2, 1) ON CONFLICT (day, name) DO UPDATE SET count = count + 1")
        .bind(day, name)
        .run();
    } catch {
      // A download is not failed for its count.
    }
  })();
  deps.waitUntil(work);
}

function bodiless(response: Response): Response {
  return new Response(null, { status: response.status, headers: response.headers });
}

function redirect(to: string): Response {
  return new Response(null, { status: 302, headers: { Location: to, "Cache-Control": "no-store" } });
}

function text(status: number, body: string, headers: Record<string, string> = {}): Response {
  return new Response(body, { status, headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store", ...headers } });
}

function notFound(): Response {
  return text(404, "Not found\n");
}
