# Pufftheme

A warm, quiet theme for pufflauncher. Controllers hang in a row on the systems page under a soft light, with
the maker, first-release year, game count and a short history underneath. Games turn on a carousel of 3D boxes
with their info on the right.

## Use it

Built in: pick **pufftheme** under **Theme**. To change it, copy this folder into your themes folder
(`~/.config/pufflauncher/themes/` on Linux); a copy there wins over the built-in.

## Folder layout

```
pufftheme/
├── theme.toml                 all settings; paths in it are relative to this folder
├── fonts/
│   ├── GoogleSansFlex.ttf     the theme font
│   └── OFL.txt                its license
├── backgrounds/
│   └── ambient.jpg            window background: near-black with a warm light behind the middle
└── _bezels/<system>.png       16:9 bezels per system, ready for when pufflauncher draws bezels (it doesn't
                               yet); the leading _ keeps them out of the binary
```

The systems page uses the built-in controller pictures (`controllers/{system}.png`, shared by every theme). To picture
another system, drop `controllers/<folder name>.png` into your copy of this folder (transparent PNGs look best).
Its history goes in `theme.toml` under `[systems.info.<folder name>]`.

## Credits

- Controller pictures and bezels: system media from [ScreenScraper](https://www.screenscraper.fr), contributed by
  its community. ScummVM's picture is its ScreenScraper "photo", DOS's is a keyboard.
- Font: [Google Sans Flex](https://github.com/google/fonts/tree/main/ofl/googlesansflex), SIL Open Font License 1.1.
- `backgrounds/ambient.jpg` was made for this theme.
