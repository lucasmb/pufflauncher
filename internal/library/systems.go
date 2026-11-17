package library

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// System is a game system and its folder in a game dir, named as in ES-DE (so an ES-DE
// ROMs folder works as is). Folder names, labels, extensions and cores come from ES-DE's
// es_systems.xml; ScreenScraper ids from its ScreenScraper.cpp.
type System struct {
	Name  string   // folder name in a game dir, e.g. "snes"
	Label string   // shown in the UI
	Exts  []string // ROM file extensions; nil for scummvm and dos, whose games are folders
	Cores []string // RetroArch cores (without "_libretro") that play it, best first
	SSID  int      // ScreenScraper system id; 0 = not on ScreenScraper
	Maker string   // who made it, for the systems page
	Year  int      // first release
}

// Systems are the systems pufflauncher knows, in the order the systems page lists them.
var Systems = []System{
	{ScummVM, "ScummVM", nil, []string{"scummvm"}, 123, "ScummVM", 2001},
	{DOS, "DOS (PC)", nil, []string{"dosbox_pure", "dosbox_core", "dosbox_svn"}, 135, "Microsoft", 1981},
	{"nes", "Nintendo Entertainment System", exts(".7z .fds .nes .unf .unif .zip"), []string{"mesen", "mesen2", "nestopia", "fceumm", "quicknes"}, 3, "Nintendo", 1983},
	{SNES, "Super Nintendo", exts(".7z .bin .bml .bs .bsx .dx2 .fig .gd3 .gd7 .mgd .sfc .smc .st .swc .zip"),
		[]string{"snes9x", "snes9x2010", "snes9x2005_plus", "bsnes", "bsnes_hd_beta", "bsnes_mercury_accuracy", "mednafen_supafaust", "mesen-s", "mesen2"}, 4, "Nintendo", 1990},
	{"n64", "Nintendo 64", exts(".7z .bin .d64 .n64 .ndd .u1 .v64 .z64 .zip"), []string{"mupen64plus_next", "parallel_n64"}, 14, "Nintendo", 1996},
	{"gb", "Nintendo Game Boy", exts(".7z .dmg .gb .gbx .zip"), []string{"gambatte", "sameboy", "gearboy", "tgbdual", "mgba", "vbam"}, 9, "Nintendo", 1989},
	{"gbc", "Nintendo Game Boy Color", exts(".7z .cgb .gbc .zip"), []string{"gambatte", "sameboy", "gearboy", "tgbdual", "mgba", "vbam"}, 10, "Nintendo", 1998},
	{"gba", "Nintendo Game Boy Advance", exts(".7z .agb .gba .zip"), []string{"mgba", "vbam", "vba_next", "gpsp"}, 12, "Nintendo", 2001},
	{"nds", "Nintendo DS", exts(".7z .bin .dsi .ids .nds .zip"), []string{"melondsds", "melonds", "desmume", "desmume2015"}, 15, "Nintendo", 2004},
	{"gc", "Nintendo GameCube", exts(".7z .ciso .dol .elf .gcm .gcz .iso .m3u .rvz .tgc .wbfs .wia .zip"), []string{"dolphin"}, 13, "Nintendo", 2001},
	{"wii", "Nintendo Wii", exts(".7z .ciso .dol .elf .gcm .gcz .iso .m3u .rvz .tgc .wad .wbfs .wia .zip"), []string{"dolphin"}, 16, "Nintendo", 2006},
	{"mastersystem", "Sega Master System", exts(".7z .bin .sms .zip"), []string{"genesis_plus_gx", "smsplus", "gearsystem", "picodrive"}, 2, "Sega", 1985},
	{"gamegear", "Sega Game Gear", exts(".7z .bin .gg .zip"), []string{"genesis_plus_gx", "gearsystem", "smsplus", "picodrive"}, 21, "Sega", 1990},
	{"megadrive", "Sega Mega Drive", exts(".7z .bin .gen .md .mdx .smd .zip"), []string{"genesis_plus_gx", "picodrive", "blastem", "clownmdemu"}, 1, "Sega", 1988},
	{"genesis", "Sega Genesis", exts(".7z .bin .gen .md .mdx .smd .zip"), []string{"genesis_plus_gx", "picodrive", "blastem", "clownmdemu"}, 1, "Sega", 1989},
	{"sega32x", "Sega 32X", exts(".32x .7z .bin .chd .cue .iso .m3u .zip"), []string{"picodrive"}, 19, "Sega", 1994},
	{"segacd", "Sega CD", exts(".7z .bin .chd .cue .iso .m3u .zip"), []string{"genesis_plus_gx", "picodrive"}, 20, "Sega", 1991},
	{"saturn", "Sega Saturn", exts(".7z .bin .ccd .chd .cue .iso .m3u .mds .toc .zip"), []string{"mednafen_saturn", "kronos", "yabasanshiro", "yabause"}, 22, "Sega", 1994},
	{"dreamcast", "Sega Dreamcast", exts(".7z .cdi .chd .cue .gdi .iso .m3u .zip"), []string{"flycast"}, 23, "Sega", 1998},
	{"psx", "Sony PlayStation", exts(".7z .bin .cbn .ccd .chd .cue .ecm .exe .img .iso .m3u .mdf .mds .pbp .toc .z .zip .znx"),
		[]string{"mednafen_psx_hw", "mednafen_psx", "pcsx_rearmed", "swanstation", "duckstation"}, 57, "Sony", 1994}, // duckstation: older libretro build some installs still have
	{"pcengine", "NEC PC Engine", exts(".7z .ccd .chd .cue .img .iso .m3u .pce .sgx .toc .zip"), []string{"mednafen_pce", "mednafen_pce_fast", "mednafen_supergrafx", "geargrafx"}, 31, "NEC", 1987},
	{"atari2600", "Atari 2600", exts(".7z .a26 .bin .zip"), []string{"stella", "stella2014", "stella2023"}, 26, "Atari", 1977},
}

func exts(s string) []string { return strings.Fields(s) }

// SystemOf returns the system named name; an unknown name gets a bare entry labelled by it.
func SystemOf(name string) System {
	for _, s := range Systems {
		if s.Name == name {
			return s
		}
	}
	return System{Name: name, Label: name}
}

// Present lists the systems that have a folder in at least one of roots, in Systems order.
func Present(roots []string) []string {
	var out []string
	for _, s := range Systems {
		for _, r := range roots {
			if isDir(filepath.Join(r, s.Name)) {
				out = append(out, s.Name)
				break
			}
		}
	}
	return out
}

// scanROMs finds the games of ROM system s under dir. Like ES-DE: a ROM in a subfolder is
// in a group named by its first folder; a folder named like a ROM ("Game.m3u/") is one game,
// played with the file of the same name inside it; and disc files that a .cue, .gdi or .m3u
// next to them points at are not listed again.
func scanROMs(s System, dir string, note func(string)) []Game {
	type hit struct{ file, at string } // the game's file, and the folder it is listed in
	var hits []hit
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		note(p)
		switch {
		case err != nil: // unreadable dirs are skipped, not fatal
		case d.IsDir() && p != dir && isBIOS(d.Name()):
			return filepath.SkipDir
		case d.IsDir() && p != dir && hasExt(p, s.Exts):
			if inner := filepath.Join(p, d.Name()); isFile(inner) {
				hits = append(hits, hit{inner, filepath.Dir(p)})
			}
			return filepath.SkipDir
		case !d.IsDir() && hasExt(p, s.Exts):
			hits = append(hits, hit{p, filepath.Dir(p)})
		}
		return nil
	})
	listed := map[string]bool{}
	for _, h := range hits {
		for _, r := range discRefs(h.file) {
			listed[filepath.Join(filepath.Dir(h.file), r)] = true
		}
	}
	var games []Game
	for _, h := range hits {
		if listed[h.file] {
			continue
		}
		group := "" // snes/homebrew/x/y.sfc is in "homebrew"
		if rel, err := filepath.Rel(dir, h.at); err == nil && rel != "." {
			group, _, _ = strings.Cut(filepath.ToSlash(rel), "/")
		}
		games = append(games, Game{Name: fileTitle(h.file), Source: FromROM, Path: h.file, System: s.Name, Group: group})
	}
	return games
}

var cueFile = regexp.MustCompile(`(?i)^\s*FILE\s+(?:"([^"]+)"|(\S+))`)

// discRefs returns the file names a .cue, .gdi or .m3u playlist points at; nil for other files.
func discRefs(p string) []string {
	ext := strings.ToLower(filepath.Ext(p))
	if ext != ".cue" && ext != ".gdi" && ext != ".m3u" {
		return nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	var refs []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch ext {
		case ".cue":
			if m := cueFile.FindStringSubmatch(line); m != nil {
				refs = append(refs, m[1]+m[2])
			}
		case ".m3u":
			if line != "" && !strings.HasPrefix(line, "#") {
				refs = append(refs, line)
			}
		case ".gdi": // "1 0 4 2352 track01.bin 0"; the first line is the track count
			if f := strings.Fields(line); len(f) >= 5 {
				refs = append(refs, strings.Trim(f[4], `"`))
			}
		}
	}
	return refs
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}
