// The website's files, as they are in site/: what the page refers to is
// there, nothing is loaded from another site, no file stands in the way of
// what the Worker answers, and no picture carries more than the picture.
import { describe, expect, test } from "bun:test";
import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";

const SITE = join(import.meta.dir, "..", "site");

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? files(path) : [relative(SITE, path)];
  });
}

/** The values of an attribute of a tag, wherever the tag stands in the page. */
function values(html: string, tag: string, attribute: string): string[] {
  const out: string[] = [];
  for (const [whole] of html.matchAll(new RegExp(`<${tag}\\b[^>]*>`, "g"))) {
    const value = new RegExp(`\\b${attribute}="([^"]*)"`).exec(whole);
    if (value) out.push(value[1]!);
  }
  return out;
}

describe("the website", () => {
  const html = readFileSync(join(SITE, "index.html"), "utf8");

  test("what the page refers to is there, and nothing comes from another site", () => {
    const loaded = [
      ...values(html, "img", "src"),
      ...values(html, "source", "srcset"),
      ...values(html, "script", "src"),
      ...values(html, "link", "href").filter((href) => href !== "https://anyz.cam/"), // its own address, which loads nothing
    ];
    expect(loaded.length).toBeGreaterThan(5);
    for (const path of loaded) {
      expect(path).not.toMatch(/^(?:[a-z]+:)?\/\//);
      expect(existsSync(join(SITE, path))).toBe(true);
    }
    expect(html).not.toMatch(/<script\b/);
    expect(readFileSync(join(SITE, "site.css"), "utf8")).not.toMatch(/url\(|@import/);
  });

  test("what the page links to is on it, or an address of its own kind", () => {
    const ids = new Set([...html.matchAll(/\bid="([^"]+)"/g)].map((m) => m[1]));
    for (const href of values(html, "a", "href")) {
      if (href.startsWith("#")) expect(ids.has(href.slice(1))).toBe(true);
      else if (href !== "/") expect(href).toMatch(/^https:\/\/(?:dl\.anyz\.cam|github\.com\/AnyZcam)\//);
    }
  });

  test("no file stands where the Worker answers", () => {
    for (const path of files(SITE)) {
      expect(path.split("/")[0]).not.toMatch(/^(?:zflashkit|catalog|cores|plugins)$/);
    }
  });

  test("a picture carries the picture and nothing more", () => {
    const plain = new Set(["IHDR", "PLTE", "IDAT", "IEND", "tRNS", "sRGB", "gAMA", "cHRM", "pHYs"]);
    const pictures = files(SITE).filter((path) => path.endsWith(".png"));
    expect(pictures.length).toBeGreaterThan(5);
    for (const path of pictures) {
      const data = readFileSync(join(SITE, path));
      for (let at = 8; at < data.length; ) {
        const length = data.readUInt32BE(at);
        const kind = data.toString("latin1", at + 4, at + 8);
        expect(`${path}: ${plain.has(kind) ? "plain" : kind}`).toBe(`${path}: plain`);
        at += 12 + length;
      }
    }
  });
});
