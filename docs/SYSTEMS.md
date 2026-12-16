# Systems and supported files

Put each system's games in a folder named after it, inside one of your game folders (**Settings → Folders**).
The names are ES-DE's, so an ES-DE `ROMs/` folder works as it is:

```
Games/
├── snes/
│   ├── Super Metroid.sfc
│   ├── translations/          a subfolder: shown as a folder in the SNES library
│   │   │   └── Tengai Makyou Zero (T-En).sfc
├── psx/
│   └── Final Fantasy VII.m3u/  a folder named like a ROM is one game (played with the file of that name inside)
├── dos/
└── scummvm/
```

## Consoles

A console's library lists its games, with its subfolders first, drawn as folders. Opening a folder shows the
games in it, and Back returns to the folder in the system's library. Only the first level of folders is
used: a ROM deeper down belongs to its top folder. Disc files that a `.cue`, `.gdi` or `.m3u` next to them
points at are listed only once, through that file.

| System | Folder | Files | RetroArch cores (best first) |
| ------ | ------ | ----- | ---------------------------- |
| Nintendo Entertainment System | `nes/` | `.7z` `.fds` `.nes` `.unf` `.unif` `.zip` | mesen, mesen2, nestopia, fceumm, quicknes |
| Super Nintendo | `snes/` | `.7z` `.bin` `.bml` `.bs` `.bsx` `.dx2` `.fig` `.gd3` `.gd7` `.mgd` `.sfc` `.smc` `.st` `.swc` `.zip` | snes9x, snes9x2010, snes9x2005_plus, bsnes, bsnes_hd_beta, bsnes_mercury_accuracy, mednafen_supafaust, mesen-s, mesen2 |
| Nintendo 64 | `n64/` | `.7z` `.bin` `.d64` `.n64` `.ndd` `.u1` `.v64` `.z64` `.zip` | mupen64plus_next, parallel_n64 |
| Nintendo Game Boy | `gb/` | `.7z` `.dmg` `.gb` `.gbx` `.zip` | gambatte, sameboy, gearboy, tgbdual, mgba, vbam |
| Nintendo Game Boy Color | `gbc/` | `.7z` `.cgb` `.gbc` `.zip` | gambatte, sameboy, gearboy, tgbdual, mgba, vbam |
| Nintendo Game Boy Advance | `gba/` | `.7z` `.agb` `.gba` `.zip` | mgba, vbam, vba_next, gpsp |
| Nintendo DS | `nds/` | `.7z` `.bin` `.dsi` `.ids` `.nds` `.zip` | melondsds, melonds, desmume, desmume2015 |
| Nintendo GameCube | `gc/` | `.7z` `.ciso` `.dol` `.elf` `.gcm` `.gcz` `.iso` `.m3u` `.rvz` `.tgc` `.wbfs` `.wia` `.zip` | dolphin |
| Nintendo Wii | `wii/` | `.7z` `.ciso` `.dol` `.elf` `.gcm` `.gcz` `.iso` `.m3u` `.rvz` `.tgc` `.wad` `.wbfs` `.wia` `.zip` | dolphin |
| Sega Master System | `mastersystem/` | `.7z` `.bin` `.sms` `.zip` | genesis_plus_gx, smsplus, gearsystem, picodrive |
| Sega Game Gear | `gamegear/` | `.7z` `.bin` `.gg` `.zip` | genesis_plus_gx, gearsystem, smsplus, picodrive |
| Sega Mega Drive | `megadrive/` | `.7z` `.bin` `.gen` `.md` `.mdx` `.smd` `.zip` | genesis_plus_gx, picodrive, blastem, clownmdemu |
| Sega Genesis | `genesis/` | `.7z` `.bin` `.gen` `.md` `.mdx` `.smd` `.zip` | genesis_plus_gx, picodrive, blastem, clownmdemu |
| Sega 32X | `sega32x/` | `.32x` `.7z` `.bin` `.chd` `.cue` `.iso` `.m3u` `.zip` | picodrive |
| Sega CD | `segacd/` | `.7z` `.bin` `.chd` `.cue` `.iso` `.m3u` `.zip` | genesis_plus_gx, picodrive |
| Sega Saturn | `saturn/` | `.7z` `.bin` `.ccd` `.chd` `.cue` `.iso` `.m3u` `.mds` `.toc` `.zip` | mednafen_saturn, kronos, yabasanshiro, yabause |
| Sega Dreamcast | `dreamcast/` | `.7z` `.cdi` `.chd` `.cue` `.gdi` `.iso` `.m3u` `.zip` | flycast |
| Sony PlayStation | `psx/` | `.7z` `.bin` `.cbn` `.ccd` `.chd` `.cue` `.ecm` `.exe` `.img` `.iso` `.m3u` `.mdf` `.mds` `.pbp` `.toc` `.z` `.zip` `.znx` | mednafen_psx_hw, mednafen_psx, pcsx_rearmed, swanstation, duckstation |
| NEC PC Engine | `pcengine/` | `.7z` `.ccd` `.chd` `.cue` `.img` `.iso` `.m3u` `.pce` `.sgx` `.toc` `.zip` | mednafen_pce, mednafen_pce_fast, mednafen_supergrafx, geargrafx |
| Atari 2600 | `atari2600/` | `.7z` `.a26` `.bin` `.zip` | stella, stella2014, stella2023 |

## Media and boxes

What a system's games came on picks the medium the info pane shows and the one the "open" launch slides
into the drive, and the shape of its boxes sets their size on shelves.

| Medium | Systems |
| ------ | ------- |
| Cartridge | NES, SNES, N64, Game Boy, Game Boy Color, Game Boy Advance, DS, Master System, Game Gear, Mega Drive, Genesis, 32X, Atari 2600 |
| CD (also DVD, GD-ROM, UMD) | PlayStation, PSP, Sega CD, Saturn, Dreamcast, GameCube, Wii |
| Each game's own | DOS, ScummVM, PC Engine: read from the game's name, then its scraped info (see [THEMES.md](THEMES.md)) |

| Box | Systems |
| --- | ------- |
| Landscape: the theme's box on its side | SNES, N64 |
| Square, as big as the theme's box | PlayStation, Sega CD, Saturn, Dreamcast |
| Portrait: the theme's box | the rest |

## DOS and ScummVM

These games are folders, not single files. Each system lists all its games in one library, whichever
subfolder they are in.

| System | Folder | A game is | RetroArch cores (best first) |
| ------ | ------ | --------- | ---------------------------- |
| DOS (PC) | `dos/` | a folder with a `.bat` or `.conf` (DOSBox config) right in it; or a `.zip` / `.dosz` file. A folder holding several game folders (a game pack) is looked into, one level deep | dosbox_pure, dosbox_core, dosbox_svn |
| ScummVM | `scummvm/` | a folder with a `.scummvm` (or `.svm`) file in it whose text is the game id, as ES-DE recommends; a `.sqsh` image; any folder `scummvm --detect` recognizes; and every game already added in ScummVM itself (`scummvm.ini`) | scummvm |

Each system plays with its standalone program (DOSBox, ScummVM, …), a RetroArch core, or a known emulator app
(Dolphin, PCSX2, Flycast, PPSSPP, Eden, Ryujinx, Vita3K…, see the README), picked under **Settings → Emulators**.
