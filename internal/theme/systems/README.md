# Built-in system pictures

Every theme can name these: `logos/<system>.png`, `controllers/<system>.png` and `machines/<system>.png`, by
system folder name. The default `[systems] image` is `machines/{system}.png`; `logo = true` falls back to
`logos/`. A file at the same path in a theme's own folder wins.

The pictures are public domain or freely licensed files from Wikimedia Commons, most of them photos by Evan Amos.
`go run ./tools/sysart` makes them from the list in `tools/sysart/picks.txt` and writes [CREDITS.md](CREDITS.md)
with each one's author and license. Systems with no free picture have none: the systems page shows their name,
and the logo ScreenScraper has for them once **Download missing system logos** has run.
