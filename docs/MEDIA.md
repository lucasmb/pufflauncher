# Media folders

pufflauncher keeps game media (box art, spines, manuals, videos, game info) the way ES-DE keeps its
`downloaded_media`. Each system has one folder per kind of media, and each file is named after the game's
own file. So ES-DE's media works in pufflauncher as it is, and pufflauncher's works in ES-DE.

```
<media folder>/
  psx/
    covers/Alien Trilogy (USA).png
    spines/Alien Trilogy (USA).png
    3dboxes/Alien Trilogy (USA).png
    videos/Alien Trilogy (USA).mp4
    info/Alien Trilogy (USA).json
    covers/RPG/Azure Dreams (USA).png      a game in ROMs/psx/RPG/ keeps its subfolder
    covers/Final Fantasy VIII (USA).m3u.png  a folder game ("…m3u/") keeps the folder's whole name
    system/logo.png                        the system's logo
  scummvm/
    covers/Day of the Tentacle.png         a game folder keeps its whole name
```

A game's name is its path inside its system folder, without the file's extension. This matches ES-DE's
`<path>` in `gamelist.xml`. Each version of a game ("(USA)", "(Europe)") has its own files, as in ES-DE.

| Kind                  | Folder           | In ES-DE too |
| --------------------- | ---------------- | ------------ |
| Cover                 | `covers`         | yes          |
| Box back              | `backcovers`     | yes          |
| 3D box                | `3dboxes`        | yes          |
| Disc / floppy         | `physicalmedia`  | yes          |
| Logo (wheel)          | `marquees`       | yes (ES-DE calls logos marquees) |
| Screenshot            | `screenshots`    | yes          |
| Title screen          | `titlescreens`   | yes          |
| Fan art               | `fanart`         | yes          |
| Mix image             | `miximages`      | yes          |
| Manual                | `manuals`        | yes          |
| Video                 | `videos`         | yes          |
| Spine                 | `spines`         | no           |
| Box texture           | `boxtextures`    | no           |
| Marquee (arcade top)  | `screenmarquees` | no           |
| Flyer                 | `flyers`         | no           |
| Bezel                 | `bezels`         | no           |
| Game info             | `info` (`.json`) | no: ES-DE keeps it in `gamelist.xml` |

ES-DE ignores folders it doesn't know, so pufflauncher's extra folders don't bother it.

**Where:**

- **Downloaded media** (`media_dir`): pufflauncher saves what it scrapes here. By default this is the cache's
  `art` folder (`~/.cache/pufflauncher/art/` on Linux).
- **Art folders** (`asset_dirs`): media you bring yourself, read-only. pufflauncher looks in them first, then in
  the downloaded media.

Both are under **Settings → Folders**. Don't add a media folder to **Game folders**: that list is for ROMs, and
a media folder there is scanned for games.

## Using ES-DE's media

ES-DE keeps its media in `ES-DE/downloaded_media`: `~/ES-DE/` on Linux, and `ES-DE/` on the device's storage
on Android. There are three ways to use it.

1. **Add it as an art folder** (the usual choice, and the one for Android). pufflauncher reads ES-DE's art,
   videos, manuals and descriptions in place and never writes there. It downloads only what ES-DE lacks
   (spines, for one) into its own media folder.
2. **Make ES-DE's folder the downloaded media folder.** Set `media_dir` to `…/ES-DE/downloaded_media`.
   Nothing is copied, and ES-DE can use what pufflauncher downloads. But pufflauncher then writes there:
   its spines, info and extras go beside ES-DE's media, and **Download all media again** replaces ES-DE's
   files with new downloads.
3. **Import it** from the command line, for example to make one tidy copy:
   ```
   pufflauncher import-esde -n ~/ES-DE           # see what it would do
   pufflauncher import-esde ~/ES-DE              # game info from gamelist.xml only
   pufflauncher import-esde -link ~/ES-DE        # and the media as symbolic links (Linux, macOS)
   pufflauncher import-esde -copy ~/ES-DE        # and the media as hard links where possible, else copies
   ```
   Files the media folder already has are kept.

**Game info:** ES-DE keeps descriptions, release dates, developers and ratings in
`ES-DE/gamelists/<system>/gamelist.xml`.
- **Read in place:** with ways 1 and 2, pufflauncher reads these files and fills in what its own info lacks. A gamelist is read once per run, so after scraping in ES-DE, restart pufflauncher to see the new info.
- **Imported:** `import-esde` writes the info as `info/<game>.json`, marked as already looked up. Scraping
  then doesn't ask ScreenScraper again for those games, so they don't get its age rating or release medium.
  Delete a game's `.json` file to have it scraped.
- **Not read:** gamelists kept in the ROM folders (ES-DE's *legacy gamelist location* setting).

**Symbolic links or copies?**

- **Linux and macOS:** symbolic links work, but way 1 is simpler and needs no link at all.
- **Android:** use way 1. Shared storage and SD cards (FAT, exFAT) can't hold symbolic links, and
  exFAT has no hard links either, so `-copy` would make real copies.

## Moving media from older versions

Older versions saved media in two other ways:
- **Flat:** loose files at the media folder's top: `dig.png`, `dig-spine.png`, `dig.json`, `dig-box3d.png`.
- **Per game:** `<system>/<game title>/cover.png`, `spine.png`, `info.json`, and the logo as
  `<system>/system-logo.png`.

Both are still read. To move them into the new layout:

```
pufflauncher migrate-media -n          # see what would move
pufflauncher migrate-media             # move the downloaded media folder's files
pufflauncher migrate-media ~/my-art    # or an art folder's
```

The app also does this on its own for the downloaded media folder when it starts, in the background, and
says how many files it moved.

- **Shared files:** one old file was shared by every version of a game. It now goes to each version's
  name, as a hard link where the disk has them, else as a copy. The dry run says how much copying that takes.
- **Nothing is overwritten:** media already in the new place wins, and the old file stays.
- **Leftovers:** files that match no game in the library stay where they are. Rescan first, so every game
  is known. Game folders left empty are removed.
