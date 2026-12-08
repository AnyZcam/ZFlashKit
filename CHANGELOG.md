# Changelog

What each version of ZFlashKit brings. The section of a version is what
the app shows when it offers that version as an update.

## 0.2.2

- Says when the camera can't start from a card: one larger than 2 TB, one
  with 4K sectors, or one formatted as the camera doesn't read it. Nothing
  is written to such a card.
- Warns of CFexpress 4.0 cards, which the camera may not start from. It can
  tell them when the card reader is on Thunderbolt or USB4; otherwise the
  last step says what such a card looks like.

## 0.2.1

- Finds CFexpress cards in card readers that show the card as a drive, as
  many CFexpress readers do. When ZFlashKit can't tell whether such a disk
  is your card, it asks you before writing anything to it.
- ZFlashCore 0.2.1 for every camera.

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
