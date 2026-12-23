# pufflauncher

[![CI](https://github.com/lucasmb/pufflauncher/actions/workflows/ci.yml/badge.svg)](https://github.com/lucasmb/pufflauncher/actions/workflows/ci.yml)
[![Release](https://github.com/lucasmb/pufflauncher/actions/workflows/release.yml/badge.svg)](https://github.com/lucasmb/pufflauncher/releases/latest)

A fast, themeable frontend for ScummVM, DOS and console games, written in Go with Ebitengine. It runs on Linux, macOS and Windows.

- Runs ScummVM games (ScummVM's configured targets, game folders and `.sqsh` / `.squashfs` images), DOS games,
  and console ROMs (NES, SNES, N64, Game Boy, GBA, DS, GameCube, Wii, Master System, Mega Drive/Genesis, 32X,
  Sega CD, Saturn, Dreamcast, PlayStation, PC Engine, Atari 2600). A systems page comes first, listing only the
  systems that have a folder, then that system's library.
- Game folders use the same layout as an [ES-DE](https://es-de.org) ROMs folder, so an existing one works as is:
  one subfolder per system, named as in ES-DE, with the same file extensions.

  ```
  ~/ROMs/
    scummvm/   a folder per game (or a .sqsh image) with a .scummvm file right in it, named and holding
               the game id: scummvm/sky.scummvm/sky.scummvm says "sky" (an empty one is named by its id).
               A .scummvm file in a subfolder of a game folder is not looked for
    dos/       a folder per game with a .bat named like the game that runs it (dos/Tyrian.bat/Tyrian.bat
               says "TYRIAN.EXE"), or a dosbox.conf whose [autoexec] does. An .exe alone is not enough.
               .zip / .dosz games play with the DOSBox Pure core. A folder of game folders is looked
               into, and its games are listed with the rest
    snes/ psx/ nes/ …  ROMs and disc images. A .cue or .m3u hides the discs it lists, and a folder named
               like a ROM ("Game.m3u/") is one game, as in ES-DE
  ```

  In a console folder, each subfolder (`snes/Translations`, `snes/Homebrew`) shows in that system's library as
  a folder, before the games: open it to see its games, and Back returns to the library. Every system's
  folder name and supported files are in **[docs/SYSTEMS.md](docs/SYSTEMS.md)**.

  A game a scan can't find (drive unplugged, ScummVM not found) is hidden, not forgotten: its favorite, play
  times and save folder come back when it is found again. After 90 days unseen it is dropped.

  Zipped ScummVM games are no longer scanned: unpacking them made every launch slow. Convert them once with
  `pufflauncher pack game.zip`.
- Two modes in one window: a desktop window, and fullscreen couch mode with a gamepad.
- Themes are data folders (`theme.toml` + images). These are built in: **Retro Shelf** (wooden shelves of box
  spines), **Showcase** (front covers with a CRT scanline look), **Arcade Wheel** (game logos
  on a spin wheel at the right edge that turns clockwise, over the game's fan art), **List**, **Pufftheme** (an
  endless ring of solid 3D boxes with a mirror floor over the game's fan art, or ScreenScraper's 3D box art
  when you have it, the game's logo under it and a ring of system logos on the systems page), **Puff Banner**
  (Pufftheme under a full-width band with the game's story, logo, details and video), **Puffshelf** (Retro
  Shelf with decorations on the shelves) and **Puff Row** (a sliding row of consoles, then a row of big game
  pictures, the front one zoomed and outlined; Enter or a click slides its info in from the right, and again
  plays it). Carousel themes let you pick each game's picture in settings (**Game art**: cover, 3D box,
  cartridge / disc, title logo, title screen).
- Box art comes from local files, libretro-thumbnails, ScreenScraper and SteamGridDB.
- `pack` converts game folders and zips into small `.sqsh` images. Saving space and running small images is
  the point of the project.

## Install

Download the binary for your OS from the [latest release](https://github.com/lucasmb/pufflauncher/releases/latest):

| OS                    | File                             |
| --------------------- | -------------------------------- |
| Linux (x86-64)        | `pufflauncher-linux-amd64`       |
| Windows (x86-64)      | `pufflauncher-windows-amd64.exe` |
| macOS (Apple Silicon) | `pufflauncher-macos-arm64`       |
| macOS (Intel)         | `pufflauncher-macos-amd64`       |

Check the download against `SHA256SUMS`. On Linux and macOS, run `chmod +x` on it. macOS blocks unsigned
binaries the first time: right-click → Open, or run `xattr -d com.apple.quarantine pufflauncher-macos-*`.
Then install [ScummVM](https://www.scummvm.org/downloads/) (see [Requirements](#requirements)).

`pufflauncher version` prints the version you have.

Upgrading from the old name (**scummfront**): the first run moves `~/.config/scummfront` and
`~/.cache/scummfront` to the new `pufflauncher` dirs, so your library, saves and art carry over. The
environment variables are renamed too: `SCUMMFRONT_*` → `PUFFLAUNCHER_*`.

## Usage

```sh
make build                           # bin/pufflauncher
bin/pufflauncher                     # open the UI
bin/pufflauncher add ~/Games         # add a game folder, then scan it
bin/pufflauncher scan                # rescan all game folders
bin/pufflauncher list                # print the library
bin/pufflauncher run <id>            # launch from the terminal (-extract: skip squashfuse)
bin/pufflauncher scrape [-system snes] [-game ID] [-force] [provider]  # download missing media (-force: everything again, replacing it)
bin/pufflauncher pack [-comp zstd|xz|gzip] [-o DIR] [-f] <folder|game.zip>...
bin/pufflauncher version             # print the version
make help                            # test, race, vet, fmt-check, check, cross, pack, scrape, clean, bump
```

**Keys:** arrows / D-pad move, Enter / A launches, type to search, Esc clears the search, then goes up out of a
folder, then back to the systems page, Tab / Start opens settings, F11 toggles fullscreen. F6 / L1 (or **Settings → Sort games
by**) changes the order: by name (the scraped title when there is one), year released, rating, genre, recently played;
it is kept for next time. Each group is marked where it starts
(a letter, a year, a number of stars, a genre, or when you last played): in yellow with a black border, on shelves
and in the grid sideways before its first box, on the carousel over its first box, and in the list at the right. Moving into another group in the list or arcade wheel shows its name big for a
moment (**Settings → Show sort groups** turns these marks off). F7 / R1 marks the selected game as a
favorite (♥; favorites always come first, and the systems page gets a **Favorites** entry with every system's
favorites; F7 there opens it), and F9 gives it your own rating in half stars, 0.5 to 5 (rating sorts by them before the scraped score). F10 / F12 (or L2 on a pad) switch to the previous / next system without leaving the library. F4 / X (or middle-click) turns the selected box over to show its back. F2 / Y opens the selected game's manual and F3 / Select plays its video preview in the system
viewer. F1 / R2 (or a click on the pane) shows the selected game's info full screen. The pane on the right
shows the selected game's cover, spine, info, and which media it has.

These are the defaults. **Settings → Controls** rebinds any of them: pick an action, press Enter, then press the
new key or gamepad button. A key taken from another action is removed there. Bindings are saved under
`[controls]` in `config.toml` (`info = ["F1", "Pad R2"]`).

**Mouse:** the wheel moves the selection (a row at a time; in the carousel, a box). Click selects, and a
double-click plays. Drag the carousel to spin it. Right-click opens settings. In settings, hover and the
wheel move between rows, a click changes a setting (on `‹ value ›`, the side you click picks the direction),
✕ removes a folder, right-click goes back a page, and a click outside the panel saves and closes.

**Settings** (Tab / Start / right-click) open on a short list of sections: Appearance, Controls, Folders, Emulators,
Custom games, and Media and scraping. Enter opens one, Esc goes back to the list, Tab saves and closes from
anywhere. On a first start (no games and no game folders yet) they open on *Get started*: language, game
folders, and the RetroArch and ScummVM programs with what was found on its own; *Done* looks for games. It is
listed only until game folders are set, as the other sections hold the same settings.
Appearance → *Launch animation* turns off the box animation before a game starts (`no_launch_animation`).
*Continue from the latest save state* (`resume`: `ask`, `always` or `off`; desktop only) asks, when a game's newest
save is a RetroArch save state (or a ScummVM save), whether to continue from it or start over; `always` continues
without asking. A state older than the game's own save is never offered, as loading it would bring the old save back.
RetroArch for Android can't be told to load a state, so there the setting is hidden. *Media and scraping* downloads media, or rescans for games, for every system or just one ("System ‹ … ›"),
with the scraper settings below. Scraping only ever fetches what is still missing, and a game is not asked
again for media no provider had (only "Download all media again" does); `pufflauncher scrape -system snes`
does the same from a terminal.

**Scraping:** in settings, order the providers (←→ on a provider moves it), pick the "Provider" (all in order,
or one), and turn on what to download: spines, manuals (PDF), video previews, and each of ScreenScraper's
extra images. Manuals, videos, game info and the extras come from ScreenScraper only. Media is saved once
per game, not per version: "Monkey Island (English)" and "(Spanish)" share one cover, manual and video.

**ScreenScraper extras:** every image kind ScreenScraper has can be turned on or off in settings ("What to
download"), or in `config.toml` as `extras = ["box3d", "logo", …]`. Only the 3D box is on by default.

| Setting                 | `extras` name | ScreenScraper media type     | Saved as            |
| ----------------------- | ------------- | ---------------------------- | ------------------- |
| 3D box                  | `box3d`       | `box-3D`                     | `dig-box3d.png`     |
| Box back                | `back`        | `box-2D-back`                | `dig-back.png`      |
| Box texture (full wrap) | `texture`     | `box-texture`                | `dig-texture.png`   |
| Disc / floppy           | `disc`        | `support-2D`, `support-texture` | `dig-disc.png`   |
| Logo (wheel)            | `logo`        | `wheel-hd`, `wheel`          | `dig-logo.png`      |
| Marquee                 | `marquee`     | `screenmarquee`, `marquee`   | `dig-marquee.png`   |
| Screenshot              | `screenshot`  | `ss`                         | `dig-screenshot.png` |
| Title screen            | `titlescreen` | `sstitle`                    | `dig-titlescreen.png` |
| Fan art                 | `fanart`      | `fanart`                     | `dig-fanart.png`    |
| Mix image               | `mix`         | `mixrbv2`, `mixrbv1`         | `dig-mix.png`       |
| Flyer                   | `flyer`       | `flyer`                      | `dig-flyer.png`     |
| Bezel 16:9              | `bezel`       | `bezel-16-9`                 | `dig-bezel.png`     |

When a kind lists several types, the first one the game has wins. A kind the game doesn't have is remembered
(in `dig.json`), so it isn't asked for again. Big images are requested at most 1600 px wide. To see which
types the live API returns for your games, run with `PUFFLAUNCHER_LOG=debug`: each lookup logs them.

**ScreenScraper logins:** every request carries two logins.

- The _developer ID_ (`devid` + `devpassword`) identifies the app and is the same for every user. Request one
  for pufflauncher on the [screenscraper.fr](https://www.screenscraper.fr) forum: present the
  software (what it is, a link to this repo) in the API section and ask for developer credentials. Their
  terms only allow the API in free software. Put the ID in `.env` (see below) or pass it to `make build
  SS_DEVID=… SS_DEVPASSWORD=…`. At run time, `PUFFLAUNCHER_SS_DEVID` / `PUFFLAUNCHER_SS_DEVPASSWORD` override it.
- The _user login_ (`ssid` + `sspassword`) is each user's own screenscraper.fr account, entered in
  settings. It is optional, but registered users get a bigger daily quota (more with a donation), more threads,
  and keep access when the API is closed to anonymous users at busy times.

pufflauncher keeps to ScreenScraper's rules: one request at a time, at least 1.2 s apart, the app name
(`softname=pufflauncher`) on every call, and a retry after a pause when told to slow down (HTTP 429). It
stops asking ScreenScraper for the rest of the run, with a message saying why, when the API answers:

| Code | Meaning                                           |
| ---- | ------------------------------------------------- |
| 401  | API closed to non-members (server busy): log in or try later |
| 403  | developer ID rejected                             |
| 426  | this app version is blocked: update               |
| 430  | daily quota used up                               |
| 431  | too many unknown games today                      |

The API is documented at [screenscraper.fr/webapi2.php](https://www.screenscraper.fr/webapi2.php).

**Log:** events (scans, launches, scrapes, errors) go to `pufflauncher.log` in the cache dir
(`~/.cache/pufflauncher/` on Linux, `~/Library/Caches/pufflauncher/` on macOS, `%LocalAppData%\pufflauncher\` on
Windows); past 5 MB it is kept as `pufflauncher.log.1` and a new one starts. `PUFFLAUNCHER_LOG=debug` also logs
every web request, and the frame rate every 2 seconds. Everything is saved in Settings → Folders → Downloaded media (`media_dir`), by default the cache's `art`
folder (`~/.cache/pufflauncher/art/` on Linux), laid out as ES-DE lays out its `downloaded_media`: a folder
per system and kind, each file named after the game's file (`psx/covers/Alien Trilogy (USA).png`,
`psx/spines/…`, `psx/videos/…mp4`, `psx/info/…json`). ES-DE's media folder can be used as it is, with no copying,
and its `gamelist.xml` descriptions are read too. Media from older versions is moved into the new layout when the
app starts (`pufflauncher migrate-media` does it by hand). See **[docs/MEDIA.md](docs/MEDIA.md)** for the
layout, using ES-DE's media (`pufflauncher import-esde`), and moving old media.

**Languages:** English and Spanish are built in (Settings → Appearance → Language). To add yours, copy
`internal/ui/lang/es.toml` to `~/.config/pufflauncher/lang/<code>.toml` and translate it: see
**[docs/TRANSLATING.md](docs/TRANSLATING.md)**.

**Themes:** see **[docs/THEMES.md](docs/THEMES.md)** for how to make one, with every setting. In short: copy a folder from `internal/theme/builtin/` to `~/.config/pufflauncher/themes/<name>/` and edit
its `theme.toml`. Besides colors, fonts, images and the layout (`grid`, `spines`, `fronts` or `carousel`), the
`[pane]` section places the info pane (`right`, `left`, `bottom` or `none`), sets its `size`, and picks which
`sections` it shows, in order: `art`, `title`, `details` (with the game's saves and save states), `media`, `description`.
A `[background]` section sets a picture behind everything (`image`, `fit` = cover/contain/stretch/tile/center,
`dim`), and can show the selected game's own fan art or screenshot behind the shelf (`game_art`), cross-fading as you move.

The `carousel` layout puts every game on a ring seen in perspective, and it wraps around, so there is no first
or last game. ←/→ (or ↑/↓, the D-pad, the mouse wheel) turn it one box, PgUp/PgDn five, and a click turns the
clicked box to the front. Its `[carousel]` section sets `spacing` (degrees between boxes), `radius` (bigger is
flatter), `reflection` (0..1, the mirror floor) and `art`. With `art = "box3d"`, games with a ScreenScraper 3D box
show it facing you, and the rest show their cover turned with the ring. `art = "cover"` always uses covers,
and `art = "logo"` / `"marquee"` show those instead. `boxes = "solid"` draws covers as real boxes with the
spine on the side. `orientation = "vertical"` with `position = "right"` makes an arcade-style wheel. The
carousel stays smooth with hundreds of games: only visible boxes are drawn, and art for games far behind is
freed past ~256 MB of GPU memory.

**Icon:** the window/taskbar icon is pufflauncher's own (on X11 and Windows); the `icon` setting (or "Window
icon" in settings) picks another. `make cross` puts it in the Windows `.exe` too (`ICON=other.png` for another).
On Linux, `make appimage` builds `dist/pufflauncher-linux-x86_64.AppImage`, which carries the icon and a menu
entry for docks and menus: a plain Linux binary has no icon of its own. macOS shows no icon yet (there is no
`.app` bundle). In settings, Enter on **+ Add folder…** opens the system folder dialog, and **E** lets you type
the path instead (Tab completes it).

**Files:**

- `config.toml` lives in the user config dir (`~/.config/pufflauncher/` on Linux). It is written with mode 0600
  because it holds scraper passwords.
- The library, saves and extracted images go under the same config and cache dirs.
- `PUFFLAUNCHER_HOME` overrides both dirs.

## Requirements

- **ScummVM.** Found through the config's `scummvm` setting, then `PATH`, then the standard macOS and Windows
  install paths.
- **An emulator per system.** In settings → Emulators, each system you have gets *Run all games with*:
  - **auto**: standalone ScummVM and DOSBox, and for consoles the first RetroArch core installed in the order
    ES-DE prefers (snes9x for SNES, mednafen_psx_hw for PlayStation…)
  - **standalone program**: its path below, run as `<program> <game file>` (with the right arguments when it
    is one of the emulator apps below)
  - **any installed RetroArch core** for that system
  - **an installed emulator app**, found on `PATH` or as a Linux flatpak, started the way ES-DE starts it:
    Dolphin (GameCube, Wii), PCSX2 or Play! (PS2), Rosalie's Mupen GUI, simple64, Mupen64Plus or ares (N64),
    Flycast or Redream (Dreamcast), PPSSPP (PSP), Eden or Ryujinx (Switch), Vita3K (PS Vita). Auto picks the
    first one for systems with no RetroArch core installed (PS2, Switch and PS Vita have none). On macOS and
    Windows, set the standalone program's path instead. A PS Vita game is a `.psvita` file holding the title
    id of a game installed in Vita3K.
  - **on Android**, the installed apps among DuckStation, PPSSPP, ScummVM, Dolphin (and MMJR/MMJR2),
    NetherSX2/AetherSX2, ARMSX2, EmuCoreX, Play!, M64Plus FZ, Mupen64Plus AE, Flycast, Redream, Kenji-NX
    (Switch), Vita3K, EmuCoreV and Super3 (Sega Model 3). Give each app access to its system's folder once, in its
    own settings (NetherSX2 is given the file's path and needs none).

  One game can have its own: select it, open settings → Emulators, and set *Run this game with* at the top.

  In `config.toml` this is `[emulators]` (`snes = "bsnes"`, `psx = "standalone"`), `[game_emulators]` (by game
  id, as `pufflauncher list` shows it) and `[programs]`
  (`psx = "/usr/bin/duckstation-qt"`). Older `runner`, `retroarch_core`, `snes_core` and `dosbox` settings
  are moved there on the next start. DOSBox (Staging, DOSBox-X or plain) is found on `PATH`.
- **ScummVM under its RetroArch core:** ScummVM is still needed to scan folders and look inside archives.
  - your `scummvm.ini` targets launch only if they also exist in the core's own `scummvm.ini`
  - per-game args and save folders don't apply; the core keeps its own saves
- **Controllers:** pads are read through evdev on Linux (your user needs read access to `/dev/input/event*`;
  desktop distros grant it for joysticks), XInput/DirectInput on Windows, and IOKit on macOS. The D-pad and the
  left stick move, A plays, B goes back, Start opens settings. A pad with no known mapping says so when you
  press a button: add its line from [SDL_GameControllerDB](https://github.com/mdqinc/SDL_GameControllerDB) to
  `gamecontrollerdb.txt` in the config dir, or set `SDL_GAMECONTROLLERCONFIG`.
- **Linux, optional:**
  - `squashfuse` + `fusermount3` mount `.sqsh` images instantly. Without them, images are extracted to the
    cache on first launch. DOS images are always extracted, into `<config>/dos/<game id>`, since DOS games
    save into their own folder.
  - `kdialog` or `zenity` provide the folder dialog. Without them, you type paths.
- **Packing:** `mksquashfs` (squashfs-tools).

**Programs (RetroArch, ScummVM, DOSBox, standalone emulators):** each shows what was found on its own
(`auto: …`). Enter opens a file dialog to pick another, E types the path (Tab completes it), Delete goes back
to auto. An AppImage works as it is: picked, it is made runnable (`chmod +x`); and auto-detection finds
AppImages named after the program (`RetroArch-Linux-x86_64.AppImage`, `Dolphin_Emu-….AppImage`) in
`~/Applications`, `~/AppImages`, `~/.local/bin` and `~/bin`, as well as programs on `PATH` and flatpaks
(`org.libretro.RetroArch`). On macOS, picking an `.app` uses the program inside it.

**Custom games** (settings → Custom games) are games pufflauncher can't scan for, each started by a command
of its own:

- *+ Add system…* makes a system with no folder, such as `steam`; it shows on the systems page. A name ES-DE
  knows (steam) gets its label ("Valve Steam").
- Pick a *System* (a custom one or any other), then *+ Add a game…*. Each game has a *Command*, run by the
  shell (`steam steam://rungameid/1145360`, `~/Games/Celeste/Celeste`, `flatpak run …`), a *Start in folder*,
  and a *Pictures folder* holding its pictures named by kind: `cover.png`, `fanart.jpg`, `screenshot.png`,
  `logo.png`, `marquee.png`, `video.mp4`…
- They are kept in `library.json` (with favorites and play times) and scans leave them as they are; custom
  systems are `custom_systems` in `config.toml`. Not on Android, which runs no shell commands.

## Building

You need Go 1.27 or newer and git. Then `make build` gives `bin/pufflauncher`, and `make check` runs
gofmt, vet and the tests (what CI runs).

App secrets go in a `.env` file at the repo root. It is git-ignored, and the Makefile reads it:

```sh
cp .env.example .env   # then fill in SS_DEVID and SS_DEVPASSWORD
make build             # bakes them in; same for make run / make cross
```

| OS                    | Extra packages                                                                                                                                                   |
| --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Linux (Debian/Ubuntu) | `sudo apt install gcc pkg-config libgl1-mesa-dev libxcursor-dev libxi-dev libxinerama-dev libxrandr-dev libxxf86vm-dev libasound2-dev squashfs-tools squashfuse` |
| Linux (Arch)          | `sudo pacman -S gcc pkgconf mesa libxcursor libxi libxinerama libxrandr libxxf86vm alsa-lib squashfs-tools squashfuse`                                           |
| macOS                 | `brew install squashfs` (only for `pack` and its tests)                                                                                                          |
| Windows               | nothing. Without `mksquashfs`, the `.sqsh` tests are skipped                                                                                                     |

**Developing:** `make dev` runs the app with `-dev localhost:6060`: the debug log goes to the terminal as
well as the log file, and an overlay in the top left corner shows the frame rate, the worst frame and how many
were slow (over 25 ms) each second, a graph of the last 120 frame times (slow ones red), CPU use (100% = one
core), Go memory, and the art held on the GPU. While it runs, `make profile` records 20 seconds of CPU use
and opens it in the browser; the rest of Go's profiles (heap, goroutines…) are at
`http://localhost:6060/debug/pprof/`. `DEV_ADDR=…` picks another address.

Linux builds need cgo for the window and GL libraries. The Windows and macOS binaries build without cgo, so
`make cross` builds all of them from a Linux machine.

## Releases and versioning

Versions are git tags in the form `vX.Y.Z`. Builds get their version from `git describe` (`make build`), or
from the release tag in CI. A build from an untagged checkout prints something like `v0.3.1-4-gabc123`.

**Every merge into `main` is a release.** The [Release workflow](.github/workflows/release.yml) runs
`tools/bump`. It picks the next version from the commit messages since the last tag
([conventional commits](https://www.conventionalcommits.org/)):

| Commit message                                       | Bump  | Example         |
| ---------------------------------------------------- | ----- | --------------- |
| `type!: …`, or a `BREAKING CHANGE:` line in the body | major | v1.4.2 → v2.0.0 |
| `feat: …` / `feat(scope): …`                         | minor | v1.4.2 → v1.5.0 |
| anything else (`fix:`, `chore:`, a merge commit…)    | patch | v1.4.2 → v1.4.3 |

The first release is `v0.1.0`. The workflow then pushes the tag, builds on Linux and macOS (Windows release
builds are off for now; `make cross` still makes one), and publishes a GitHub release with the binaries,
`SHA256SUMS` and generated notes.

What counts is the PR title (squash merge) or the commit messages (normal merge). A PR titled
`feat: sounds and game folders` gives a minor bump; commits like `- Better themes` give only a patch.
Run `make next-version` before merging to see what the release will be.

The flow is: work on `dev` (or a feature branch), where CI builds and tests every push and PR, then merge into `main`.

**Releasing a specific version or commit by hand.** A pushed `vX.Y.Z` tag releases the commit it points to:

```sh
make bump PART=minor              # tag HEAD with the next minor version and push it
git tag v0.4.0 <commit> && git push origin v0.4.0   # or pick the version and commit yourself
```

Never keep tags only on your machine: the versions on GitHub are the real ones. To make local tags match
GitHub (drops local-only tags): `git fetch --prune --prune-tags --force origin`.

**Why `dev` shows an older version.** `git describe` only sees tags on the commit's own history, and release
tags sit on the merge commits in `main`. Merge `main` back into `dev` after a release (`git merge origin/main`)
and local builds show the new version.

**Secrets:** to build the ScreenScraper developer ID into release binaries, set the repository secrets
`SS_DEVID` and `SS_DEVPASSWORD`. Without them, releases build fine and users set the env vars instead.

## Architecture

```
cmd/pufflauncher      CLI subcommands; no args opens the UI
internal/config       config.toml: theme, fullscreen flags, game/art/theme folders, scraper keys
internal/library      Game model, folder scan, library.json, launch (mount / extract / detect)
internal/scummvm      find binary; parse --list-targets-json and --detect; build launch commands
internal/archive      .sqsh/.zip as fs.FS (pure Go) + safe extract (zip-slip guarded)
internal/mount        Linux squashfuse mount; stub elsewhere (build tags)
internal/pack         mksquashfs wrapper (zstd-19 default, 1M blocks), never touches the source
internal/art          find local art (art folders, or cover/box/folder.* next to the game), decode + downscale
internal/scrape       Provider interface: libretro, ScreenScraper, SteamGridDB; validated atomic downloads
internal/theme        theme.toml loader, colours, layouts, embedded built-in themes
internal/ui           Ebitengine app: shelf/grid layout, async art, Kage post-FX, settings menu, input
tools/bump            release version bump + tag (run by CI on merges into main)
```

How a launch works:

1. The UI calls `library.Command`, which picks one of three paths:
   - **Target:** `scummvm <target>`.
   - **Folder:** `scummvm --path=DIR --savepath=SAVES <gameid>`.
   - **Archive:** squashfuse-mount the image, or extract it once to a cache keyed by path, size and mtime.
     Then `scummvm --detect --recursive` finds the game inside, and it launches like a folder.
2. If **Play games fullscreen** is on, the frontend goes fullscreen and shows a "now playing" screen.
   ScummVM gets `--fullscreen`.
3. When ScummVM exits, the image is unmounted and you're back on the shelf in couch mode.

Saves always go to a per-game save dir and are never written inside an image.

## Decisions and why

| Decision                                     | Why                                                                                                      | Rejected                                                                                                                                  |
| -------------------------------------------- | -------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| Go + Ebitengine                              | One binary per OS, no cgo on Windows/macOS, gamepad support built in, GPU shaders for themes             | Wails/Tauri (WebKitGTK on Linux), Fyne (weak couch mode), Qt bindings (heavy to ship), LÖVE/raylib (no archive libraries; more glue code) |
| Our own widgets, not ebitenui                | The shelf is custom drawing anyway, and the menu is a short list of rows                                 | ebitenui                                                                                                                                  |
| ScummVM as a separate process                | Its CLI already detects and launches games; we don't link the engine                                     | libretro core                                                                                                                             |
| squashfuse mount on Linux, extract elsewhere | Mounting is instant and uses no disk. macOS and Windows have no FUSE by default                          | Always extracting                                                                                                                         |
| Only sqsh/zip                                | ScummVM can't read 7z/rar itself, and squashfs gives random access with zstd. Convert others with `pack` | 7z, rar, lz4 (the Go squashfs reader can't read lz4)                                                                                      |
| Themes as data (TOML + images)               | Users can make themes without recompiling                                                                | Lua scripting (a possible later hook)                                                                                                     |
| Folder dialog via OS helpers                 | Native on Windows/macOS. On Linux, kdialog/zenity are separate processes, so we never link GTK           | sqweek/dialog (links GTK), in-app file browser                                                                                            |
| Credentials in a 0600 config                 | Simple. Redacted from errors and logs                                                                    | OS keychain (later)                                                                                                                       |

## Known limits

- The extract cache has no size limit (`shortcut:` comment in `library/launch.go`).
- A DOS image replaced by a new version is not extracted again, so its saves stay: delete `<config>/dos/<game id>`
  to play the new one (`shortcut:` comment in `library/launch.go`).
- ScreenScraper and SteamGridDB are only tested against fake servers, not the live APIs. The extra media type
  names (`box-3D`, `mixrbv2`, `support-2D`…) come from ScreenScraper's docs and other scrapers (ES-DE). Check
  them with a real developer ID and `PUFFLAUNCHER_LOG=debug`.
- CI builds and runs the tests natively on Linux, macOS and Windows, but the UI isn't tested by hand on macOS or Windows yet.
- A custom game counts as played while its command runs. `steam steam://rungameid/…` hands the game to Steam and
  returns at once, so pufflauncher is back (fullscreen, in couch mode) while the game starts. On Windows the
  command runs through `cmd /C`, and a command holding quotes may break (`shortcut:` comment in `library/launch.go`).

See [ROADMAP.md](ROADMAP.md) for planned features, DOSBox and ROM support, and the Android research notes.

Gamepad button and key icons: [PromptFont](https://shinmera.com/promptfont) by Yukari "Shinmera" Hafner, SIL Open Font
License 1.1 (`internal/ui/promptfont/LICENSE.txt`).

## License

pufflauncher is free software: you can redistribute it and/or modify it under the terms of the GNU General Public
License as published by the Free Software Foundation, either version 3 of the License, or (at your option) any later
version. See [LICENSE](LICENSE); the licenses of the Go modules built into it are in
[THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt) (`make notices` regenerates it after a dependency changes).

Bundled art and fonts keep their own licenses: the system pictures are listed with theirs in
`internal/theme/systems/CREDITS.md`, and the fonts carry the SIL Open Font License next to them. The list of
systems comes from [ES-DE](https://gitlab.com/es-de/emulationstation-de) (MIT, `internal/library/ES-DE_LICENSE.txt`). pufflauncher is not
affiliated with Nintendo, Sony, Sega or any other console maker; their names and logos are trademarks of their
owners, used only to say which system is which. No games or BIOS files are included.
