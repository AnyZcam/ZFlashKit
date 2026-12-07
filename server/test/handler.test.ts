// The Worker against a pretend GitHub, cache, clock and database.
import { describe, expect, test } from "bun:test";
import { handle, versionOf, type Deps, type Env } from "../src/handler";

const GH = "https://github.test";

/** A world for one test: what GitHub has, what is cached, what was counted. */
function world() {
  let now = Date.parse("2026-12-10T09:00:00Z");
  const files = new Map<string, { status: number; body: string | Uint8Array }>();
  const fetched: string[] = [];
  let down = false;
  const cached = new Map<string, { body: ArrayBuffer; headers: [string, string][]; until: number }>();
  const counted: [string, string][] = [];
  let countingFails = false;
  const pending: Promise<unknown>[] = [];

  const deps: Deps = {
    async fetch(url) {
      fetched.push(url);
      if (down) throw new Error("no route to host");
      const file = files.get(url);
      if (!file) return new Response("Not Found", { status: 404 });
      return new Response(file.body, { status: file.status });
    },
    cache: {
      async match(key) {
        const entry = cached.get(key);
        if (!entry || entry.until <= now) return undefined;
        return new Response(entry.body.slice(0), { status: 200, headers: entry.headers });
      },
      async put(key, response) {
        const age = /max-age=(\d+)/.exec(response.headers.get("Cache-Control") ?? "");
        if (!age) throw new Error("a copy that says not how long it is good for");
        cached.set(key, { body: await response.arrayBuffer(), headers: [...response.headers], until: now + Number(age[1]) * 1000 });
      },
    },
    now: () => new Date(now),
    waitUntil: (work) => void pending.push(work),
  };
  const env: Env = {
    GITHUB_OWNER: "AnyZcam",
    APP_REPO: "ZFlashKit",
    APP_SLUG: "zflashkit",
    APP_TAG_PREFIX: "v",
    CORE_REPO: "ZFlashCore",
    CATALOG_URL: "https://raw.test/AnyZcam/ZFlashKit/main/server/catalog/catalog.json",
    PLUGINS_URL: "https://github.com/AnyZcam/zplugin-examples/releases",
    SITE_HOME: "https://anyz.cam/",
    GITHUB_BASE: GH,
    COUNTS: {
      prepare: (query) => ({
        bind: (...values) => ({
          async run() {
            if (countingFails) throw new Error("D1 is not there");
            if (!query.includes("INSERT INTO downloads")) throw new Error("another query: " + query);
            counted.push([String(values[0]), String(values[1])]);
          },
        }),
      }),
    },
  };
  return {
    env,
    deps,
    files,
    fetched,
    counted,
    /** A request, answered, with everything that goes on after the answer done. */
    async get(path: string, method = "GET", host = "dl.anyz.cam") {
      const response = await handle(new Request("https://" + host + path, { method }), env, deps);
      await Promise.all(pending.splice(0));
      return response;
    },
    later(seconds: number) {
      now += seconds * 1000;
    },
    github(up: boolean) {
      down = !up;
    },
    counting(works: boolean) {
      countingFails = !works;
    },
  };
}

const latest = (name: string) => `${GH}/AnyZcam/ZFlashKit/releases/latest/download/${name}`;
const manifest = (version: string) => JSON.stringify({ version, url: `https://dl.anyz.cam/zflashkit/zflashkit-${version}-darwin-universal.tar.gz`, size: 1, signature: "x" });

describe("the app's update files", () => {
  test("what says which version is the latest comes from the latest release, and a copy is kept five minutes", async () => {
    const w = world();
    w.files.set(latest("update-darwin-universal.json"), { status: 200, body: manifest("0.2.1") });
    const first = await w.get("/zflashkit/update-darwin-universal.json");
    expect(first.status).toBe(200);
    expect(first.headers.get("Content-Type")).toBe("application/json");
    expect(first.headers.get("Cache-Control")).toBe("public, max-age=300");
    expect(JSON.parse(await first.text()).version).toBe("0.2.1");

    // A new release: the copy stands in for four minutes more, then no longer.
    w.files.set(latest("update-darwin-universal.json"), { status: 200, body: manifest("0.2.2") });
    w.later(240);
    expect(JSON.parse(await (await w.get("/zflashkit/update-darwin-universal.json")).text()).version).toBe("0.2.1");
    expect(w.fetched.length).toBe(1);
    w.later(61);
    expect(JSON.parse(await (await w.get("/zflashkit/update-darwin-universal.json")).text()).version).toBe("0.2.2");
    expect(w.fetched.length).toBe(2);
    // Checks for updates are not counted.
    expect(w.counted).toEqual([]);
  });

  test("the install scripts and the checksums are handed over the same way", async () => {
    const w = world();
    for (const name of ["install.sh", "install.ps1", "SHA256SUMS", "update-windows-amd64.json"]) {
      w.files.set(latest(name), { status: 200, body: "the " + name });
      const response = await w.get("/zflashkit/" + name);
      expect(response.status).toBe(200);
      expect(await response.text()).toBe("the " + name);
    }
  });

  test("an archive, a delta or an installer is counted, and the caller is sent to the release of its version", async () => {
    const w = world();
    const cases: [string, string][] = [
      ["zflashkit-0.2.1-darwin-universal.tar.gz", "v0.2.1"],
      ["zflashkit-0.2.1-windows-amd64.tar.gz", "v0.2.1"],
      ["zflashkit-0.2.0-to-0.2.1-darwin-universal.delta", "v0.2.1"],
      ["zflashkit-0.2.1.dmg", "v0.2.1"],
      ["zflashkit-0.2.1-arm64.dmg", "v0.2.1"],
      ["zflashkit-setup-0.2.1-amd64.exe", "v0.2.1"],
      ["zflashkit-1.0.0-beta.2-darwin-universal.tar.gz", "v1.0.0-beta.2"],
      ["zflashkit-1.0.0-beta.2.dmg", "v1.0.0-beta.2"],
      ["zflashkit-1.0.0-beta.2-amd64.dmg", "v1.0.0-beta.2"],
    ];
    for (const [name, tag] of cases) {
      const response = await w.get("/zflashkit/" + name);
      expect(response.status).toBe(302);
      expect(response.headers.get("Location")).toBe(`${GH}/AnyZcam/ZFlashKit/releases/download/${tag}/${name}`);
    }
    expect(w.counted).toEqual(cases.map(([name]) => ["2026-12-10", name]));
    // Nothing was fetched for them: GitHub hands the files over itself.
    expect(w.fetched).toEqual([]);
  });

  test("the newest installer, for the buttons of the website", async () => {
    const w = world();
    w.files.set(latest("update-darwin-universal.json"), { status: 200, body: manifest("0.3.0") });
    w.files.set(latest("update-windows-amd64.json"), { status: 200, body: manifest("0.3.0") });
    const mac = await w.get("/zflashkit/latest/mac");
    expect(mac.status).toBe(302);
    expect(mac.headers.get("Location")).toBe(`${GH}/AnyZcam/ZFlashKit/releases/download/v0.3.0/zflashkit-0.3.0.dmg`);
    const win = await w.get("/zflashkit/latest/win-x64");
    expect(win.headers.get("Location")).toBe(`${GH}/AnyZcam/ZFlashKit/releases/download/v0.3.0/zflashkit-setup-0.3.0-amd64.exe`);
    expect(w.counted).toEqual([
      ["2026-12-10", "zflashkit-0.3.0.dmg"],
      ["2026-12-10", "zflashkit-setup-0.3.0-amd64.exe"],
    ]);
    expect((await w.get("/zflashkit/latest/linux")).status).toBe(404);
  });

  test("no release yet, or one that says nothing of a version", async () => {
    const w = world();
    expect((await w.get("/zflashkit/latest/mac")).status).toBe(404);
    expect((await w.get("/zflashkit/update-darwin-universal.json")).status).toBe(404);
    w.files.set(latest("update-darwin-universal.json"), { status: 200, body: `{"version": "../../x"}` });
    w.later(1);
    expect((await w.get("/zflashkit/latest/mac")).status).toBe(502);
    const broken = world();
    broken.files.set(latest("update-darwin-universal.json"), { status: 200, body: "<html>" });
    expect((await broken.get("/zflashkit/latest/mac")).status).toBe(502);
    expect(w.counted).toEqual([]);
  });

  test("names that are no files of the app", async () => {
    const w = world();
    for (const name of ["other-0.2.1.dmg", "zflashkit.dmg", "zflashkit-0.2.dmg", "zflashkit-0.2.1.zip", "zflashkit-0.2.1-darwin-universal.tar.gz.sig", "update.json", "zflashkit-setup-0.2.1.exe"]) {
      expect((await w.get("/zflashkit/" + name)).status).toBe(404);
    }
    expect(w.counted).toEqual([]);
    expect(w.fetched).toEqual([]);
  });
});

describe("the list of ZFlashCore builds", () => {
  test("is handed over, kept five minutes, and an older copy stands in while GitHub cannot be reached", async () => {
    const w = world();
    w.files.set(w.env.CATALOG_URL, { status: 200, body: `{"payload":"one"}` });
    const first = await w.get("/catalog/v1/catalog.json");
    expect(first.status).toBe(200);
    expect(first.headers.get("Content-Type")).toBe("application/json");
    expect(await first.text()).toBe(`{"payload":"one"}`);

    w.github(false);
    w.later(200);
    expect(await (await w.get("/catalog/v1/catalog.json")).text()).toBe(`{"payload":"one"}`);
    // The copy of five minutes is gone, and GitHub is: the older copy.
    w.later(3600);
    const stale = await w.get("/catalog/v1/catalog.json");
    expect(stale.status).toBe(200);
    expect(await stale.text()).toBe(`{"payload":"one"}`);
    expect(stale.headers.get("X-ZFlashKit-Copy")).toBe("older");
    expect(stale.headers.get("Cache-Control")).toBe("no-store");

    // GitHub is back, with a newer list.
    w.github(true);
    w.files.set(w.env.CATALOG_URL, { status: 200, body: `{"payload":"two"}` });
    expect(await (await w.get("/catalog/v1/catalog.json")).text()).toBe(`{"payload":"two"}`);
    // The list is not counted: it is not a download of anything.
    expect(w.counted).toEqual([]);
  });

  test("GitHub answers with an error: the older copy too, and nothing without one", async () => {
    const w = world();
    w.files.set(w.env.CATALOG_URL, { status: 500, body: "oops" });
    expect((await w.get("/catalog/v1/catalog.json")).status).toBe(502);
    w.files.set(w.env.CATALOG_URL, { status: 200, body: `{"payload":"one"}` });
    expect((await w.get("/catalog/v1/catalog.json")).status).toBe(200);
    w.files.set(w.env.CATALOG_URL, { status: 503, body: "busy" });
    w.later(301);
    const stale = await w.get("/catalog/v1/catalog.json");
    expect(await stale.text()).toBe(`{"payload":"one"}`);
    expect(stale.headers.get("X-ZFlashKit-Copy")).toBe("older");
    const never = world();
    never.github(false);
    expect((await never.get("/catalog/v1/catalog.json")).status).toBe(502);
  });

  test("only the one address", async () => {
    const w = world();
    for (const path of ["/catalog/v1/other.json", "/catalog/v2/catalog.json", "/catalog/catalog.json", "/catalog/v1/catalog.json/x"]) {
      expect((await w.get(path)).status).toBe(404);
    }
  });
});

describe("the images of ZFlashCore", () => {
  const image = new Uint8Array(300_000).fill(7);
  const at = `${GH}/AnyZcam/ZFlashCore/releases/download/v0.2.0/ZFlashCore-ZR.bin`;

  test("come from the release of their tag, are counted, and are kept", async () => {
    const w = world();
    w.files.set(at, { status: 200, body: image });
    const first = await w.get("/cores/v0.2.0/ZFlashCore-ZR.bin");
    expect(first.status).toBe(200);
    expect(first.headers.get("Content-Length")).toBe("300000");
    expect(first.headers.get("Cache-Control")).toBe("public, max-age=31536000, immutable");
    expect(first.headers.get("Content-Type")).toBe("application/octet-stream");
    expect(new Uint8Array(await first.arrayBuffer())).toEqual(image);

    w.github(false);
    w.later(40 * 24 * 3600);
    const again = await w.get("/cores/v0.2.0/ZFlashCore-ZR.bin");
    expect(again.status).toBe(200);
    expect((await again.arrayBuffer()).byteLength).toBe(300_000);
    expect(w.fetched).toEqual([at]);
    expect(w.counted).toEqual([
      ["2026-12-10", "cores/v0.2.0/ZFlashCore-ZR.bin"],
      ["2027-01-19", "cores/v0.2.0/ZFlashCore-ZR.bin"],
    ]);
  });

  test("an image that is not there is not counted, and an image too big is none", async () => {
    const w = world();
    expect((await w.get("/cores/v0.2.0/ZFlashCore-ZR.bin")).status).toBe(404);
    w.files.set(at, { status: 200, body: new Uint8Array((16 << 20) + 1) });
    expect((await w.get("/cores/v0.2.0/ZFlashCore-ZR.bin")).status).toBe(502);
    w.files.set(at, { status: 200, body: "" });
    expect((await w.get("/cores/v0.2.0/ZFlashCore-ZR.bin")).status).toBe(502);
    expect(w.counted).toEqual([]);
  });

  test("a download is not failed for its count", async () => {
    const w = world();
    w.files.set(at, { status: 200, body: image });
    w.counting(false);
    expect((await w.get("/cores/v0.2.0/ZFlashCore-ZR.bin")).status).toBe(200);
    expect((await w.get("/zflashkit/zflashkit-0.2.1.dmg")).status).toBe(302);
    // And a Worker without a database hands files over all the same.
    delete w.env.COUNTS;
    expect((await w.get("/cores/v0.2.0/ZFlashCore-ZR.bin")).status).toBe(200);
  });

  test("a question about a file is not a download", async () => {
    const w = world();
    w.files.set(at, { status: 200, body: image });
    const head = await w.get("/cores/v0.2.0/ZFlashCore-ZR.bin", "HEAD");
    expect(head.status).toBe(200);
    expect(head.headers.get("Content-Length")).toBe("300000");
    expect((await head.arrayBuffer()).byteLength).toBe(0);
    expect((await w.get("/zflashkit/zflashkit-0.2.1.dmg", "HEAD")).status).toBe(302);
    expect(w.counted).toEqual([]);
  });
});

describe("the website's address", () => {
  test("the app's page there is the home page for now", async () => {
    const w = world();
    for (const path of ["/zflashkit", "/zflashkit/", "/zflashkit/download"]) {
      const response = await w.get(path, "GET", "anyz.cam");
      expect(response.status).toBe(302);
      expect(response.headers.get("Location")).toBe("https://anyz.cam/");
      // For now: nobody is to remember it.
      expect(response.headers.get("Cache-Control")).toBe("no-store");
    }
    expect((await w.get("/zflashkit", "HEAD", "anyz.cam")).status).toBe(302);
    // Nothing else there is the Worker's, the download files least of all.
    w.files.set(latest("SHA256SUMS"), { status: 200, body: "sums" });
    for (const path of ["/", "/zflashkitten", "/plugins", "/catalog/v1/catalog.json"]) {
      expect((await w.get(path, "GET", "anyz.cam")).status).toBe(404);
    }
    expect(w.fetched).toEqual([]);
    expect(w.counted).toEqual([]);
  });

  test("the download address goes on as it was", async () => {
    const w = world();
    w.files.set(latest("SHA256SUMS"), { status: 200, body: "sums" });
    expect((await w.get("/zflashkit")).status).toBe(404);
    expect((await w.get("/zflashkit/SHA256SUMS")).status).toBe(200);
  });

  test("a Worker that is told no website answers as before", async () => {
    const w = world();
    delete w.env.SITE_HOME;
    expect((await w.get("/zflashkit", "GET", "anyz.cam")).status).toBe(404);
    expect((await w.get("/plugins", "GET", "anyz.cam")).status).toBe(302);
  });
});

describe("everything else", () => {
  test("plugins are a link to their release page", async () => {
    const w = world();
    for (const path of ["/plugins", "/plugins/"]) {
      const response = await w.get(path);
      expect(response.status).toBe(302);
      expect(response.headers.get("Location")).toBe("https://github.com/AnyZcam/zplugin-examples/releases");
    }
    expect((await w.get("/plugins/zr-fenestra-c110.zplugin")).status).toBe(404);
    expect(w.counted).toEqual([]);
  });

  test("paths that lead elsewhere are not followed", async () => {
    const w = world();
    const paths = [
      "/",
      "/zflashkit",
      "/cores",
      "/cores/v0.2.0",
      "/cores/v0.2.0/a/b",
      "/cores/../ZFlashKit/releases",
      "/cores/..%2F..%2Fother/x.bin",
      "/cores/v0.2.0/..%2Fx.bin",
      "/cores/v0.2.0/a%00.bin",
      "/cores/v0.2.0/a b.bin",
      "/cores/%/x",
      "/cores/.hidden/x.bin",
      "/zflashkit/..%2Fupdate-darwin-universal.json",
      "/robots.txt",
      "/admin",
    ];
    for (const path of paths) {
      const response = await w.get(path);
      expect([path, response.status]).toEqual([path, 404]);
    }
    expect(w.fetched).toEqual([]);
    expect(w.counted).toEqual([]);
  });

  test("it only reads", async () => {
    const w = world();
    for (const method of ["POST", "PUT", "DELETE", "PATCH"]) {
      const response = await w.get("/zflashkit/zflashkit-0.2.1.dmg", method);
      expect(response.status).toBe(405);
      expect(response.headers.get("Allow")).toBe("GET, HEAD");
    }
    expect(w.counted).toEqual([]);
  });
});

test("the version a file name carries", () => {
  const cases: [string, string | null][] = [
    ["zflashkit-0.2.1-darwin-universal.tar.gz", "0.2.1"],
    ["zflashkit-0.2.1-linux-arm64.tar.gz", "0.2.1"],
    ["zflashkit-0.1.9-to-0.2.1-windows-amd64.delta", "0.2.1"],
    ["zflashkit-0.2.1.dmg", "0.2.1"],
    ["zflashkit-setup-10.20.30-arm64.exe", "10.20.30"],
    ["zflashkit-0.2.1-rc.1-darwin-universal.tar.gz", "0.2.1-rc.1"],
    ["zflashkit-0.2.1-darwin.tar.gz", null],
    ["zflashkit-0.2.1-plan9-amd64.tar.gz", null],
    ["zflashkit-to-0.2.1-darwin-universal.delta", null],
    ["zflashkitx-0.2.1.dmg", null],
    ["ZFlashKit-0.2.1.dmg", null],
  ];
  for (const [name, want] of cases) expect([name, versionOf(name, "zflashkit")]).toEqual([name, want]);
});
