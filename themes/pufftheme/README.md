# Pufftheme

A warm, quiet theme for pufflauncher. Controllers hang in a row on the systems page under a soft light, with
the maker, first-release year, game count and a short history underneath. Games turn on a carousel of 3D boxes
with their info on the right.

## Use it

In pufflauncher, open **Settings → Extra theme folders**, add the folder that *contains* `pufftheme/` (in this
repo: `themes/`), then pick **pufftheme** under **Theme**. Or copy the `pufftheme/` folder into your
themes folder (`~/.config/pufflauncher/themes/` on Linux).

## Folder layout

```
pufftheme/
├── theme.toml                 all settings; paths in it are relative to this folder
├── fonts/
│   ├── GoogleSansFlex.ttf     the theme font
│   └── OFL.txt                its license
├── backgrounds/
│   └── ambient.jpg            window background: near-black with a warm light behind the middle
├── images/
│   └── controllers/<system>.png   one picture per system folder name (snes.png, psx.png, dos.png…)
└── bezels/<system>.png        16:9 bezels per system, ready for when pufflauncher draws bezels (it doesn't yet)
```

To picture another system, drop `<folder name>.png` into `images/controllers/` (transparent PNGs look best).
Its history goes in `theme.toml` under `[systems.info.<folder name>]`.

## Credits

- Colours after the "Noir" scheme of [Atelier for ES-DE](https://github.com/gerrykeys/atelier-es-de) (MIT).
  No files from it are used.
- Controller pictures and bezels: system media from [ScreenScraper](https://www.screenscraper.fr), contributed by
  its community. ScummVM's picture is its ScreenScraper "photo", DOS's is a keyboard.
- Font: [Google Sans Flex](https://github.com/google/fonts/tree/main/ofl/googlesansflex), SIL Open Font License 1.1.
- `backgrounds/ambient.jpg` was made for this theme.
