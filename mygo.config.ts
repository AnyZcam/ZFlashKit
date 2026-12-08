import { defineConfig } from "mygo-cli";

// The key installed apps take updates from: the public half of the pair
// `mygo keygen` makes, whose secret half signs each release. Until it is
// set, builds have no update of their own, and the app sends its user to
// the download page instead. A build that tries an update out takes a key
// and a feed of its own from the environment.
const updateKey = process.env.ZFLASHKIT_UPDATE_KEY || "G+VqWJgw1pFNDL641JF/QwgOWhVoYCMB6WlEm0U37XU=";
const updateFeed = process.env.ZFLASHKIT_UPDATE_URL || "https://dl.anyz.cam/zflashkit";

export default defineConfig({
  name: "ZFlashKit",
  // What the app's files are named after: kept once a version is out.
  slug: "zflashkit",
  // The app's name to the systems, after its address anyz.cam: kept once a
  // version is out. macOS keys the app's permissions on it, and Windows the
  // installed app, which a later installer and install.ps1 find by it.
  identifier: "cam.anyz.zflashkit",
  // Who makes the app: what Windows shows beside it in Settings > Apps.
  publisher: "AnyZcam",
  // The first two numbers are those of the ZFlashCli the app carries and of
  // the ZFlashCore it works with.
  version: "0.2.2",
  license: "CC-BY-NC-SA-4.0",
  // The app's Go package, out of the root so the repository's front page
  // stays short.
  main: "./cmd/zflashkit",
  // `mygo dev` runs devCommand and loads devUrl; `mygo build` runs
  // buildCommand and embeds frontendDist into the app.
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  // The catalogs of the app's messages, a JSON file per language; the CLI
  // writes locales/catalog_gen.go and src/locales.ts from them.
  i18n: { dir: "locales", source: "en" },
  // Updates come from the app's own address: the files `mygo build` writes
  // are release files on GitHub, which the server of server/ hands out.
  ...(updateKey ? { updates: { publicKey: updateKey, url: updateFeed } } : {}),
  macos: {
    infoPlist: {
      // What macOS shows when it asks whether the app may use the card.
      NSRemovableVolumesUsageDescription: "ZFlashKit copies ZFlashCore to the camera's memory card.",
    },
  },
});
