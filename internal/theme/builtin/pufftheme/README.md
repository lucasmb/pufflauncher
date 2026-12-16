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
```

The systems page uses the built-in controller pictures (`controllers/{system}.png`, shared by every theme). To picture
another system, drop `controllers/<folder name>.png` into your copy of this folder (transparent PNGs look best).
Its history goes in `theme.toml` under `[systems.info.<folder name>]`.

## Credits

- Controller pictures: the built-in ones, from Wikimedia Commons (see `internal/theme/systems/CREDITS.md`).
- Font: [Google Sans Flex](https://github.com/google/fonts/tree/main/ofl/googlesansflex), SIL Open Font License 1.1.
- `backgrounds/ambient.jpg` was made for this theme.
