# Changelog

What each version of ZFlashKit brings. The section of a version is what
the app shows when it offers that version as an update.

## 0.2.0

- Works with ZFlashCli 0.2.0 and ZFlashCore 0.2, on the ZR, Z8, Z6III, Zf,
  Z5II and Z9.
- ZFlashCore and ZFlashKit have to be of the same version line (0.2): the
  camera's page says which of the two is out of date.
- Flash checks the images, writes them, and clears the camera's record of a
  plugin. It takes unpacked firmware only.
- ZFlashCore is downloaded from the ZFlashKit server, checked against the
  server's signed list, and kept for the next card.
- ZFlashKit can update itself.
- Settings: check for updates on startup.
- A disclaimer to agree to when the app is first started.
