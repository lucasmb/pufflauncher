# Roadmap

Ideas, not commitments. Each one notes what it would touch in the current code.

## Near-term features

- **Extract cache limit.** Add an LRU size cap, set in settings. It only matters on macOS, Windows, or Linux
  without squashfuse. Touches `library.extracted`.
- **Live scraper tests.** Run ScreenScraper and SteamGridDB once with real keys and fix any response quirks.
- **More art providers.** IGDB and TheGamesDB plug in behind the existing `scrape.Provider` interface.
- **Per-game settings in the UI.** Extra ScummVM args (`--aspect-ratio`, a renderer), a custom name, and
  hiding a game. The fields already exist in the `Game` model, so only menu rows are needed.
- **Sorting and grouping.** By name, recently played, or engine. Needs a `LastPlayed` field and a launch counter.
- **Theme extras.** Custom fonts, a background music loop, and sound effects on move and launch. Ebitengine's
  audio package is already a dependency. A Lua hook for animated themes could come later.
- **Packaging.** CI already builds, tests and releases on Linux, macOS and Windows. Still to do: package the
  Linux build as an AppImage and the macOS build as a signed `.app`, and smoke test the UI on the runners.
- **ISO / CUE images.** ScummVM can't read ISOs, so they would be extracted (or loop-mounted on Linux),
  the same way zips are handled.
- **Keychain storage** for scraper passwords instead of the 0600 config file.

## Expanding beyond ScummVM: DOSBox and ROMs

The core already does most of what a multi-emulator frontend needs: library, images, mount/extract, art,
themes and the shelf. What's ScummVM-specific is the `scummvm` package and the detect step in
`library.Command`. The clean way to expand:

1. **A `Runner` interface** in place of the direct `scummvm` calls:
   `Detect(dir) ([]Match, error)` and `Command(game, dir, saves, extra) *exec.Cmd`. ScummVM becomes the first
   runner. Each `Game` gets a `Runner` field (`scummvm`, `dosbox`, `retroarch:<core>`).
2. **Per-system folders in config:** `[[systems]] name="dos" runner="dosbox" dirs=[…] exts=[…]`. The scraper
   then knows which system ID to ask for.

### DOSBox (DOSBox Staging / DOSBox-X)

- Detecting DOS games is hard; there's no `--detect`. Options:
  - a per-game `dosbox.conf` or a `.bat` in the folder;
  - an executable-name heuristic;
  - an eXoDOS-style metadata pack.
  Start with "folder + chosen exe, saved in library.json".
- Launch: `dosbox -conf game.conf -c "mount c <dir>" -c "c:" -c "<exe>" -fullscreen`. Saves are written inside
  `C:`, so with read-only `.sqsh` images we'd need an overlay. DOSBox Staging supports an `overlay` mount type
  (check this). Without that, use extract-to-cache plus a writable copy.
- `.sqsh` fits DOS games well: thousands of small files, and they compress well.
- Art: libretro-thumbnails has a `DOS` playlist, and ScreenScraper has a DOS system (look up the system ID).

### ROMs (RetroArch, or standalone emulators)

- Launch: `retroarch -L <core> <rom> --fullscreen`. Cores and paths differ per OS, so they're set per system
  in config.
- RetroArch reads zip and 7z ROMs itself. Don't extract those; pass the file straight through.
- Detection is by file extension per system. A CRC/hash lookup against ScreenScraper improves matches
  (its API accepts `crc`/`md5`).
- Art: libretro-thumbnails covers almost every system with the same naming rules we already handle.
- `.sqsh` is less useful here: single-file ROMs are already compressed. It's still good for CD-based systems
  (PS1, Saturn) with many tracks.

## Android research (ES-DE-style)

Short version: the shelf, themes, scrapers and pure-Go `.sqsh` reader would carry over through
`ebitenmobile`. Launching games and mounting images would not. Open questions to answer before any code:

1. **Launching ScummVM.** You can't run another app's binary; it has to be an Android intent.
   - Which activity and extras does ScummVM for Android accept? ES-DE and Daijishō launch ScummVM, so check
     their find-rules/launcher configs for the exact intent.
   - Can ScummVM start a game from a folder path, or only from an already-added target?
   - Can it read that path at all under scoped storage?
2. **Images.** No FUSE without root, so `.sqsh` must be extracted. The extracted files must be somewhere
   ScummVM can read: shared storage via "All files access" (Play Store policy risk) or a SAF tree.
   Is the space saving still worth it if every game must be extracted on the phone anyway? Maybe on Android,
   `.sqsh` is just a transfer/backup format.
3. **How ES-DE does it.** ES-DE uses `es_find_rules.xml` / `es_systems.xml` with `%ACTIVITY%`, `%ACTION%` and
   `%EXTRA_*%` launch tags. Reading those files would answer question 1 for ScummVM, DOSBox (Magic DOSBox,
   DOSBox Turbo) and RetroArch at once.
4. **Port shape if the answers are yes:**
   - an `ebitenmobile bind` AAR plus a small Kotlin shell for intents, the SAF folder picker and permissions;
   - a `launch_android.go` that calls into Kotlin instead of `os/exec`;
   - touch input on the shelf (tap to select, swipe to scroll).
   `mount` and `pack` stay desktop-only.
5. **Alternative.** Leave the Android launching to ES-DE or Daijishō. Ship only `pack`, plus a
   "sync box art" export in the format ES-DE expects.
