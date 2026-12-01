import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "ZFlashKit",
  // A placeholder: set the real reverse-DNS identifier before the first
  // release, and keep it (systems key the app's preferences on it).
  identifier: "com.example.zflashkit",
  version: "0.1.0",
  license: "GPL-3.0-only",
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
  macos: {
    infoPlist: {
      // What macOS shows when it asks whether the app may use the card.
      NSRemovableVolumesUsageDescription: "ZFlashKit copies ZFlashCore to the camera's memory card.",
    },
  },
});
