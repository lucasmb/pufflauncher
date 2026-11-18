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
`layout must be grid, list, spines, fronts or carousel`). Fix it and reload.

## 3. The settings

Sizes are in pixels at 100% scaling (they grow with the display scale). Colors are `"#rrggbb"`, or
`"#rrggbbaa"` with transparency. File names are relative to the theme folder.

### Top level

```toml
name = "My Theme"   # for you; the settings list shows the folder name
library = ""        # another theme to start from (see Building on another theme)
layout = "grid"     # grid, list, spines, fronts or carousel (see Layouts)
font = ""           # a .ttf/.otf file in the theme folder; empty = built-in font. Used on every page
font_size = 16      # main text
small_size = 13     # labels, status line
caption_size = 21   # the selected game's name under shelves and the carousel
padding = 20        # space around the edges
```

### Layouts

| `layout`   | What it looks like                                                                      | Its section |
| ---------- | --------------------------------------------------------------------------------------- | ----------- |
| `grid`     | flat tiles with the game's name                                                         | `[grid]`    |
| `list`     | one game per row: a small cover, the name and where it is from                          | `font_size` |
| `spines`   | boxes on shelves showing their spines; the selected one slides out and turns to its cover | `[shelf]`   |
| `fronts`   | box fronts on shelves; the selected one lifts and grows                                 | `[shelf]`   |
| `carousel` | an endless ring of boxes (solid 3D or flat), logos or marquees, horizontal or vertical | `[carousel]` + `[shelf]` box size |

### Building on another theme

A theme has three views: the **systems** page where you pick a system, the **library** of that system's
games, and the **item** view (the info pane). `library = "<theme name>"` starts from another theme's settings.
That can be a built-in or a user theme. Anything this file sets wins. So a theme can keep its own colours,
font and background, and borrow the game layout of `carousel`:

```toml
library = "carousel"
font = "MyFont.ttf"
[colors]
accent = "#ff3c78"
[background]
image = "bg.jpg"
[systems]
layout = "strip"
```

Images and fonts are looked up in this theme's folder first, then in the library theme's. Only one level is
followed: a `library` set in the library theme is ignored.

### `[systems]`

The page where you pick a system. A system's subfolders (`snes/translations`…) are not here: they show as
folders inside its library.

```toml
[systems]
layout = "list"     # list:  rows, picture on the left, info on the right
                    # grid:  cards wrapping across the window
                    # strip: one row of cards, scrolling sideways around the selected one
show = ["image", "label", "count"]   # any of: image, label, maker, year, count, description
image = "systems/{system}.png"   # picture per system in the theme folder; {system} is the folder name (snes, psx…)
logo = false        # true: the system's logo from ScreenScraper (once downloaded) in place of image and label
item_width = 260    # card size in grid and strip
item_height = 200
gap = 20            # space between cards
cards = true        # grid and strip: false drops the cards, so pictures float and every entry
                    # but the selected one is dimmed (good for transparent controller pictures)
```

- `image`: the system's picture. Systems without one show their name. With `label` left out, the name is shown
  only for systems that have no picture, so logo images can stand alone.
- `maker`, `year`, `count`: a dim line under the name (cards) or at the right (list), in the order listed.
- `description`: the selected system's description, under the entries.

Every system has a built-in name, maker and first-release year. A theme can change them and add a
description:

```toml
[systems.info.snes]
label = "Super Famicom"
maker = "Nintendo"
year = 1990
description = "Nintendo's 16-bit console, home of Mode 7 racing and big RPGs."
```

### Window shapes: `[aspect]`

The window's shape picks one of `16:9`, `16:10`, `4:3` or `1:1` (the closest; tall windows count as 1:1).
A table for that shape is applied over the rest of the file. Any setting can go in it:

```toml
[aspect."4:3"]
font_size = 14
[aspect."4:3".pane]
position = "bottom"
size = 220
[aspect."1:1".systems]
layout = "list"
```

The theme reloads when you resize the window across shapes, or go fullscreen.

### `zoom`

```toml
zoom = 0.3   # 0..1, top of the file
```

How big the games are in the library: 0 is the sizes the theme sets, 1 grows boxes or grid tiles until three
fit on a row (tall, narrow spines stop when one shelf fills the view). The user's own **Settings → Appearance →
Library zoom** (or Ctrl+wheel in a library) wins over the theme's; Delete on that row hands it back to the
theme. In the list layout zoom grows the text instead, up to 3× `font_size`. The carousel layout has no rows and ignores it.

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
plank = "#5a3a22"          # shelf board: wood grain is drawn in this colour...
plank_edge = "#8a5e3a"     # ...and its lit top surface in this one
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
box_height = 210     # the portrait box (Mega Drive, DVD case, big-box PC). On shelves, systems whose
                     # boxes are another shape get a box as big in that shape: SNES and N64 the
                     # same box on its side, PlayStation, Saturn, Sega CD and Dreamcast a square of
                     # the same area. 3D boxes (carousel art = "box3d") keep their own shape
spine_width = 34     # spines layout
gap = 8              # space between boxes
plank_height = 22
lift = 18            # how far the selected box rises
row_gap = 18         # empty wall between one shelf's board and the boxes below it
plank = ""           # optional picture for the board, stretched along it, in place of the drawn wood
decor = []           # pictures standing on the shelves, one per shelf in turn ("" = a bare shelf)
decor_width = 110    # room each shelf keeps for its decoration
```

No art is pulled out of shape: a cover keeps its proportions inside `box_width` × `box_height`, and spine art
is stretched at most a quarter to fill its slot; a thinner spine (a CD jewel case) stands in the middle of the
slot, with the dark edge of its case either side. For a system of thin cases, give it its own theme with a
smaller `spine_width` (Settings → Appearance → Theme for the open system).

Spines come from the downloaded spine art, or are generated with the game's name. ScreenScraper keeps the
spines of landscape boxes (SNES, N64…) sideways; they are stood up so their text reads bottom to top.

The selected box glows in the `accent` colour and lights the board under it; the other boxes are dimmed a
little, and the one under the mouse rises. Each box casts a soft shadow on the board in front of it, which
fades as the box lifts. Rows fill the shelf and are centred on it; in the spines layout, a row whose
selected box turns to face you slides along only as far as it must to keep that box on the shelf.

**Decorations.** `decor` puts a plant, a figure or a stack of magazines on the shelves, so a long bookcase
doesn't look like a wall of spines. Every shelf keeps `decor_width` free for one: the first shelf at its left
end, the next at its right, and so on. The pictures are used in turn, one per shelf, and an empty name leaves
that shelf's space bare. Use transparent PNGs; each one is fitted to `decor_width` and stands on the board.

```toml
[shelf]
decor = ["decor/plant.png", "", "decor/robot.png"]   # plant, bare, robot, plant, bare, robot…
decor_width = 120
```

The `themes/puffshelf` folder in the repo is a complete example.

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

The info panel for the selected game. F1, R2 on a gamepad, or a click on the pane opens it full screen (the
item view), with the same sections and bigger text. You can keep moving through the games there. Esc, F1 or
another click closes it. This works with `position = "none"` too.

```toml
[pane]
position = "right"   # right, left, bottom or none
size = 340           # width for right/left, height for bottom; 1 or less is a share of the window (0.33)
sections = ["system", "art", "title", "details", "media", "description"]   # any of these, in this order; leave one out to hide it
title_size = 24      # the game's name
text_size = 15       # everything else in the pane

fill = true          # right/left: the pane runs the window's full height, flush with its edge, with no
                     # border (search bar and status line stay beside it); bottom: full width.
                     # false: a floating card, where radius and border apply
radius = 16          # corner rounding; 0 = square
border = 0           # outline width; 0 = none
border_color = "#f2a93b60"   # unset = a faint accent
shadow = 0.6         # 0..1 soft shadow around the pane (filled: along its inner edge); 0 = none
image = "pane.png"   # a picture stretched over the pane in place of the panel colour (set border = 0 and
                     # draw the frame, corners and transparency in the picture itself)
system_image = "logos/{system}.png"   # the system section's picture; unset = [systems] image
system_logo = false  # true: the system section shows the system's logo from ScreenScraper instead, once
                     # Settings → Download missing media has fetched it (ScreenScraper must be a provider)

[pane.art]           # the frame of the art section: the game's picture and its video
height = 0.4         # share of the pane's height it may take (above 0, up to 1)
fit = "contain"      # contain: the whole picture; cover: fill the frame, cropped (videos, mix images and screenshots)
radius = 10
border = 0           # outline width
border_color = "#f2a93b60"
background = "#000000b0"   # behind the picture; unset = a dark veil
```

- `system`: the system being browsed: its picture (if the theme has one), name, maker and year, and how many
  games it has.
- `art`: a fixed frame showing the game's mix image (turn on "Mix image" in settings), else its cover and
  spine. Once a game stays selected for 4 seconds, its downloaded video plays here instead, with its sound (unless Settings → Sounds is off), if
  `ffmpeg` and `ffprobe` are installed. F8 (pad: left stick click) pauses and resumes it. The frame keeps its
  size, so the text below never jumps.
- `title`: name; source, year and medium, and flags for where the game is from, read from its name
  ("(USA)", "(Japan)", "(Europe)", "(World)"); the score as a bar out of 20 and the age rating.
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
depth = 0            # fronts layout: boxes are solid, this deep (a share of their width, 0..0.5),
                     # each side turned towards the middle of the shelf; 0 = flat covers
gloss = 0            # 0..1 light caught on glossy box fronts and spines (shelf layouts)
launch = "open"      # when its game starts: open (the case swings open and the disc slides into a slot),
                     # zoom (the box flies to the middle), pixel (it flies there breaking up into big
                     # pixels like an 8-bit sprite, at 12 frames a second, with a block loading bar) or none
launch_time = 1.6    # seconds, 0..5; the game starts once it is done
media = "auto"       # what "open" slides into the drive: auto, cd, floppy or cartridge
```

With `media = "auto"` a console's games get its medium (see [SYSTEMS.md](SYSTEMS.md#media-and-boxes)). On DOS,
ScummVM and the PC Engine, which vary, each game gets its own: the version tags in its name decide first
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
glow = 0.0        # 0..1 soft lamp light in the accent colour on the wall behind shelves (no background picture)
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

## 5. A complete user theme: `themes/pufftheme`

The repo ships one theme the way a user would make it: a plain folder outside the app, not built in. Point
**Settings → Extra theme folders** at the repo's `themes/` folder (or copy `pufftheme/` into your themes
folder) and pick **pufftheme**. It is a good template, as it uses most of the settings above.

Its folder shows a tidy way to lay out a theme. pufflauncher only reads the paths `theme.toml` names, so the
folder names are a convention, not a rule:

```
pufftheme/
├── theme.toml
├── README.md                  credits and licences for everything in the folder
├── fonts/                     .ttf / .otf files, with their licence (font = "fonts/GoogleSansFlex.ttf")
├── backgrounds/               window backgrounds ([background] image = "backgrounds/ambient.jpg")
├── images/
│   └── controllers/<system>.png   systems page pictures ([systems] image = "images/controllers/{system}.png")
└── bezels/<system>.png        16:9 bezels per system; kept for later, pufflauncher doesn't draw bezels yet
```

What it uses:

- `[systems]`: a `strip` without cards (`cards = false`), with maker, year, count and a description per system
  from `[systems.info.<name>]`.
- `[aspect."4:3"]` moves the info pane to the bottom; `[aspect."1:1"]` switches the systems page to a grid of cards.
- The library is a `carousel` of 3D boxes. Its count sits beside the selected game's name.

**Getting system pictures from ScreenScraper.** Each system on ScreenScraper has media of its own:
`controller`, `photo`, `wheel` (logo), `background`, `bezel-16-9`, `bezel-4-3` and more. The
`systemesListe.php` API call lists them with a download URL per region (it needs a developer id and your
login, as the game scraper does). pufftheme took `controller` (ScummVM has none, so it uses `photo`) and
`bezel-16-9`, preferring the `us`, then `wor`, `eu` and `jp` regions. Save each one as
`<system folder name>.png` (`megadrive.png`, `genesis.png`: both are system 1 on ScreenScraper).

## Tips

- Keep `dim` at 0.5 or more for busy pictures. The search bar and names are drawn straight over them.
- For tiling textures (wood, paper, carpet), use a seamless image with `fit = "tile"`.
- Big pictures are fine: they are scaled down when loaded. A 1920×1080 or 2560×1440 JPG is plenty.
- To share a theme, zip its folder. Others unzip it into their themes folder.
