-- How often each file was downloaded, a day at a time. Nothing of who
-- downloaded it is kept.
CREATE TABLE IF NOT EXISTS downloads (
  day   TEXT    NOT NULL, -- as 2026-12-07, in UTC
  name  TEXT    NOT NULL, -- the file, as zflashkit-0.2.0.dmg or cores/v0.2.0/ZFlashCore-ZR.bin
  count INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (day, name)
);
