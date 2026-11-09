# Making a theme

A theme is a folder with a `theme.toml` file, plus any images or fonts it uses. You don't have to recompile
anything. Every setting is optional: anything you leave out keeps the default shown below. So a theme can be
as small as one line (`layout = "carousel"`).

## 1. Start from a built-in theme

```sh
mkdir -p ~/.config/pufflauncher/themes
cp -r internal/theme/builtin/carousel ~/.config/pufflauncher/themes/my-theme
```

Without the source code, just create the folder and an empty `theme.toml`.

Where themes are found:

| OS      | Theme folder                                               |
| ------- | ---------------------------------------------------------- |
| Linux   | `~/.config/pufflauncher/themes/<name>/`                    |
| macOS   | `~/Library/Application Support/pufflauncher/themes/<name>/` |
| Windows | `%AppData%\pufflauncher\themes\<name>\`                    |

Folders added under **Settings → Extra theme folders** are searched too. A theme whose folder name matches a
built-in (`retro-shelf`, `showcase`, `carousel`, `arcade-wheel`) replaces it. `default` can't be replaced.

## 2. Pick it and preview it

Open settings (Tab, Start on a gamepad, or right-click), go to **Theme**, and use ←/→ or click to cycle
to your folder name. The theme loads right away behind the menu. After you edit `theme.toml`, cycle away
and back to reload it. If the file has a mistake, the status line says what is wrong (for example
`layout must be grid, spines, fronts or carousel`). Fix it and reload.

## 3. The settings

Sizes are in pixels at 100% scaling (they grow with the display scale). Colors are `"#rrggbb"`, or
`"#rrggbbaa"` with transparency. File names are relative to the theme folder.

### Top level

```toml
name = "My Theme"   # for you; the settings list shows the folder name
layout = "grid"     # grid, spines, fronts or carousel (see Layouts)
font = ""           # a .ttf/.otf file in the theme folder; empty = built-in font
font_size = 16      # main text
small_size = 13     # labels, status line
caption_size = 21   # the selected game's name under shelves and the carousel
padding = 20        # space around the edges
```

### Layouts

| `layout`   | What it looks like                                                                      | Its section |
| ---------- | --------------------------------------------------------------------------------------- | ----------- |
| `grid`     | flat tiles with the game's name                                                         | `[grid]`    |
| `spines`   | boxes on shelves showing their spines; the selected one slides out and turns to its cover | `[shelf]`   |
| `fronts`   | box fronts on shelves; the selected one lifts and grows                                 | `[shelf]`   |
| `carousel` | an endless ring of boxes (solid 3D or flat), logos or marquees, horizontal or vertical | `[carousel]` + `[shelf]` box size |

### `[colors]`

```toml
[colors]
background = "#16171d"     # window background (grid and carousel without a picture)
panel = "#20222b"          # search bar, info pane, settings
tile = "#2b2e3a"           # grid tiles
tile_selected = "#3a3f52"  # selected grid tile, selected settings row
text = "#eeeef2"
text_dim = "#9a9dab"       # secondary text, hints
accent = "#f2a93b"         # highlights, selection bar, source label
wall_top = "#16171d"       # shelf and carousel layouts: background gradient, top...
wall_bottom = "#16171d"    # ...to bottom
plank = "#5a3a22"          # shelf board
plank_edge = "#8a5e3a"     # its top edge
```

### `[grid]`

```toml
[grid]
tile_width = 200
tile_height = 150
gap = 16
```

### `[shelf]`: also sets the box size for `fronts` and `carousel`

```toml
[shelf]
box_width = 150      # cover size; the carousel scales it to fill the window, keeping this shape
box_height = 210
spine_width = 34     # spines layout
gap = 4              # space between boxes
plank_height = 22
lift = 18            # how far the selected box rises
plank = ""           # optional picture for the board, stretched along it
```

### `[carousel]`

```toml
[carousel]
spacing = 22       # degrees between boxes on the ring (5..90): smaller packs more in
radius = 600       # ring size: bigger is flatter and wider
reflection = 0.3   # 0..1 mirror image under the boxes; 0 turns it off
art = "box3d"      # box3d:   ScreenScraper's rendered 3D box when the game has one, else the cover
                   # cover:   always the cover
                   # logo:    the game's logo (ScreenScraper "wheel"); games without one show their name
                   # marquee: the game's marquee banner; same fallback
boxes = "solid"    # solid: covers are drawn as real boxes, with the spine on the side facing you
                   #        (thickness = the [shelf] spine_width : box_width ratio)
                   # flat:  covers are thin cards
orientation = "horizontal"  # horizontal: the ring turns left/right, with a mirror floor
                            # vertical: a wheel turning top to bottom (no reflection)
position = "center"         # vertical only: center, left or right of the window. At the
                            # side, far items bend towards that edge, like an arcade wheel
```

Logos and marquees are fitted inside `box_width` × `box_height`, keeping their shape. So for a wheel
of logos, set a wide slot, such as `box_width = 380` and `box_height = 140`. Each kind of art
has to be downloaded first (**Settings → What to download**: 3D box, Logo, Marquee).

The built-in **Arcade Wheel** theme is a complete example: logos on a vertical wheel at the right edge, the
selected game's cover and info in a left pane, and its fan art behind everything.

Big libraries are fine: only the boxes on screen are drawn, art loads in the background, and the art of
games you spun past long ago is dropped to keep GPU memory under about 256 MB (it reloads if they come
back). Holding an arrow key spins faster the longer you hold it.

The 3D boxes are downloaded when **Settings → What to download → 3D box (ScreenScraper)** is on (it is by
default).

### `[background]`

What is drawn behind the games. There are three layers, bottom to top: the theme's picture, the selected
game's own art, and the `dim` layer. Without a picture, the `[colors]` background (or the wall gradient in
shelf and carousel layouts) shows.

```toml
[background]
image = "bg.jpg"   # picture in the theme folder (png, jpg or webp)
fit = "cover"      # cover:   fill the window, cropping the edges (default)
                   # contain: show the whole picture, with bands if the shape differs
                   # stretch: fill exactly, distorting the picture
                   # tile:    repeat at its own size (textures, patterns)
                   # center:  its own size, centered
dim = 0.4          # 0..1 darkening over the pictures, so text and boxes stand out
game_art = []      # show the selected game's art behind everything; the first kind it has wins:
                   # "fanart", "screenshot", "titlescreen", "mix", "marquee", "box3d", "cover", …
```

`game_art` cross-fades as the selection moves. It uses images that were downloaded, or that you put in your
art folders as `<game>-fanart.png`, `<game>-screenshot.jpg` and so on. To download them, turn the kinds on in
**Settings → What to download** (Fan art, Screenshot…), then run **Download missing media**. A good start is
`game_art = ["fanart", "screenshot"]` with `dim = 0.7`.

Older themes set the picture as `background` under `[shelf]`. That is still read when `[background] image`
is not set.

### `[pane]`

The info panel for the selected game.

```toml
[pane]
position = "right"   # right, left, bottom or none
size = 340           # width for right/left, height for bottom
sections = ["art", "title", "details", "media", "description"]   # any of these, in this order; leave one out to hide it
title_size = 24      # the game's name
text_size = 15       # everything else in the pane
```

- `art`: a fixed frame showing the game's mix image (turn on "Mix image" in settings), else its cover and
  spine. Once a game stays selected for 4 seconds, its downloaded video plays here instead, muted, if
  `ffmpeg` and `ffprobe` are installed. The frame keeps its size, so the text below never jumps.
- `title`: name; source, year and medium; the score as a bar out of 20 and the age rating.
- `details`: genre, players, developer and publisher, whichever are known.
- `media`: a chip per kind of media (manual, video, spine, box back, mix), lit when the game has it.
- `description`: the synopsis, as much as fits.

### `[count]`

The games total.

```toml
[count]
format = "{shown} / {total}"   # {shown}: games matching the search, {total}: all games; "" hides it
position = "search"            # search (right of the search bar), status (right of the status line)
                               # or caption (beside the selected game's name; shelf and carousel layouts)
size = 0                       # font size; 0 uses small_size
```

Its colour is `count` under `[colors]` (unset: `text_dim`).

### `[box]`

What the selected box does.

```toml
[box]
flip = true          # F4, X (gamepad) or middle-click turns it over to show its back
zoom = 1.06          # its size next to the others, 1..2
launch = "open"      # when its game starts: open (the case swings open and the disc slides into a slot),
                     # zoom (the box flies to the middle), pixel (it flies there breaking up into big
                     # pixels like an 8-bit sprite, at 12 frames a second, with a block loading bar) or none
launch_time = 1.6    # seconds, 0..5; the game starts once it is done
media = "auto"       # what "open" slides into the drive: auto, cd, floppy or cartridge
```

With `media = "auto"` each game gets its own medium: the version tags in its name decide first
("CD", "Talkie", "FM-Towns", "Sega CD" → CD; "NES", "Mega Drive" → cartridge; "Floppy", "Amiga",
"Atari ST" → floppy), then ScreenScraper's support type when it names one medium, then its scraped year (before 1994 → floppy), else CD. Its scraped disc art is
used when it has some. The info pane shows the result under "Medium". A fixed `cd`, `floppy` or
`cartridge` draws that one for every game.

The back is the game's "Box back" image and the disc its "Disc / floppy" image (turn them on in
**Settings → What to download**, or put `<game>-back.png` / `<game>-disc.png` in an art folder).
Games without them get a generated back (name and description) and disc.

A turning box is drawn as a real 3D box. With "Box texture (full wrap)" downloaded, its front, spine and
back all come from that one image, so they match; otherwise from the cover, spine and back images. On
the carousel with `art = "box3d"`, the pre-drawn 3D box is swapped for a real one while it turns.

### `[effects]`

```toml
[effects]
vignette = 0.0    # 0..1 darkened corners
scanlines = 0.0   # 0..1 CRT line strength
```

## 4. Example: a full theme with a picture

```
~/.config/pufflauncher/themes/arcade/
├── theme.toml
├── bg.jpg
└── PressStart2P.ttf
```

```toml
name = "Arcade"
layout = "carousel"
font = "PressStart2P.ttf"
font_size = 12
small_size = 10

[colors]
text = "#fff6d5"
text_dim = "#c9a96b"
accent = "#ff3c78"
panel = "#0b0614d9"

[shelf]
box_width = 160
box_height = 224

[carousel]
spacing = 26
radius = 520
reflection = 0.4

[background]
image = "bg.jpg"
fit = "cover"
dim = 0.55
game_art = ["fanart"]   # games with fan art show it over bg.jpg

[effects]
vignette = 0.6
scanlines = 0.15

[pane]
position = "bottom"
size = 160
sections = ["title", "details", "description"]
```

## Tips

- Keep `dim` at 0.5 or more for busy pictures. The search bar and names are drawn straight over them.
- For tiling textures (wood, paper, carpet), use a seamless image with `fit = "tile"`.
- Big pictures are fine: they are scaled down when loaded. A 1920×1080 or 2560×1440 JPG is plenty.
- To share a theme, zip its folder. Others unzip it into their themes folder.
