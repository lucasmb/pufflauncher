# pufflauncher

[![CI](https://github.com/lucasmb/pufflauncher/actions/workflows/ci.yml/badge.svg)](https://github.com/lucasmb/pufflauncher/actions/workflows/ci.yml)
[![Release](https://github.com/lucasmb/pufflauncher/actions/workflows/release.yml/badge.svg)](https://github.com/lucasmb/pufflauncher/releases/latest)

A fast, themeable frontend for ScummVM, written in Go with Ebitengine. It runs on Linux, macOS and Windows.

- Runs three kinds of games: ScummVM's own configured targets, plain game folders, and compressed images
  (`.sqsh` / `.squashfs` / `.zip`).
- Two modes in one window: a desktop window, and fullscreen couch mode with a gamepad.
- Themes are data folders (`theme.toml` + images). Two are built in: **Retro Shelf** (wooden shelves of box
  spines) and **Showcase** (front covers with a CRT scanline look).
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
bin/pufflauncher scrape [provider]   # download missing box art, manuals, videos and game info
bin/pufflauncher pack [-comp zstd|xz|gzip] [-o DIR] [-f] <folder|game.zip>...
bin/pufflauncher version             # print the version
make help                            # test, race, vet, fmt-check, check, cross, pack, scrape, clean, bump
```

**Keys:** arrows / D-pad move, Enter / A launches, type to search, Tab / Start opens settings, F11 toggles
fullscreen. F2 / Y opens the selected game's manual and F3 / Select plays its video preview in the system
viewer. The pane on the right shows the selected game's cover, spine, info, and which media it has.

**Scraping:** in settings, order the providers (←→ on a provider moves it), pick "Scrape with" (all in order,
or one), and turn on spines, manuals (PDF) and video previews. Manuals, videos and game info come from
ScreenScraper only. Media is saved once per game, not per version: "Monkey Island (English)" and
"(Spanish)" share one cover, manual and video.

**ScreenScraper logins:** its API wants two logins on every request. The _developer ID_ identifies the app
and is the same for every user; request one for pufflauncher on the screenscraper.fr forum and build it in
with `make build SS_DEVID=… SS_DEVPASSWORD=…` (or set `PUFFLAUNCHER_SS_DEVID` / `PUFFLAUNCHER_SS_DEVPASSWORD`).
Each user then just enters their own screenscraper.fr user and password in settings, which raises their
daily quota.

**Log:** events (scans, launches, scrapes, errors) go to `pufflauncher.log` in the cache dir
(`~/.cache/pufflauncher/` on Linux). `PUFFLAUNCHER_LOG=debug` also logs every web request. Everything is saved in the cache's `art` folder (`~/.cache/pufflauncher/art/` on Linux), named by
the game's title without its version: `dig.png`, `dig-spine.png`, `dig-manual.pdf`, `dig-video.mp4`, `dig.json`.

**Themes:** copy a folder from `internal/theme/builtin/` to `~/.config/pufflauncher/themes/<name>/` and edit
its `theme.toml`. Besides colors, fonts, images and the shelf layout (`grid`, `spines` or `fronts`), the
`[pane]` section places the info pane (`right`, `left`, `bottom` or `none`), sets its `size`, and picks which
`sections` it shows, in order: `art`, `title`, `details`, `media`, `description`.

**Icon:** the `icon` setting (or "Window icon" in settings) sets the window/taskbar icon on Linux and
Windows. `make cross ICON=icon.png` also embeds it in the Windows `.exe`. In settings, Enter on **+ Add folder…** opens the system folder dialog, and **E** lets you type
the path instead (Tab completes it).

**Files:**

- `config.toml` lives in the user config dir (`~/.config/pufflauncher/` on Linux). It is written with mode 0600
  because it holds scraper passwords.
- The library, saves and extracted images go under the same config and cache dirs.
- `PUFFLAUNCHER_HOME` overrides both dirs.

## Requirements

- **ScummVM.** Found through the config's `scummvm` setting, then `PATH`, then the standard macOS and Windows
  install paths.
- **Linux, optional:**
  - `squashfuse` + `fusermount3` mount `.sqsh` images instantly. Without them, images are extracted to the
    cache on first launch.
  - `kdialog` or `zenity` provide the folder dialog. Without them, you type paths.
- **Packing:** `mksquashfs` (squashfs-tools).

## Building

You need Go 1.27 or newer and git. Then `make build` gives `bin/pufflauncher`, and `make check` runs
gofmt, vet and the tests (what CI runs).

| OS                    | Extra packages                                                                                                                                                   |
| --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Linux (Debian/Ubuntu) | `sudo apt install gcc pkg-config libgl1-mesa-dev libxcursor-dev libxi-dev libxinerama-dev libxrandr-dev libxxf86vm-dev libasound2-dev squashfs-tools squashfuse` |
| Linux (Arch)          | `sudo pacman -S gcc pkgconf mesa libxcursor libxi libxinerama libxrandr libxxf86vm alsa-lib squashfs-tools squashfuse`                                           |
| macOS                 | `brew install squashfs` (only for `pack` and its tests)                                                                                                          |
| Windows               | nothing. Without `mksquashfs`, the `.sqsh` tests are skipped                                                                                                     |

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

The first release is `v0.1.0`. The workflow then pushes the tag, builds on Linux, Windows and macOS, and
publishes a GitHub release with the binaries, `SHA256SUMS` and generated notes. With squash merges only the
PR title counts, so give the PR title the right prefix.

The flow is: work on `dev` (or a feature branch), where CI builds and tests every push and PR, then merge into `main`.

To tag by hand, run `make bump` (auto), or `make bump PART=minor` to force the level. Add `PUSH=1` to push
the tag. If HEAD is already tagged, `bump` prints that tag and does nothing, so re-runs are safe.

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
- ScreenScraper and SteamGridDB are only tested against fake servers, not the live APIs.
- CI builds and runs the tests natively on Linux, macOS and Windows, but the UI isn't tested by hand on macOS or Windows yet.

See [ROADMAP.md](ROADMAP.md) for planned features, DOSBox and ROM support, and the Android research notes.
