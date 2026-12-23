package library

import (
	"archive/zip"
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// System is a game system and its folder in a game dir, named as in ES-DE (so an ES-DE
// ROMs folder works as is). Folder names, labels, extensions and cores come from ES-DE's
// es_systems.xml; ScreenScraper ids from its ScreenScraper.cpp and ScreenScraper's systems list.
type System struct {
	Name  string   // folder name in a game dir, e.g. "snes"
	Label string   // shown in the UI
	Exts  []string // ROM file extensions; nil for scummvm and dos, whose games are folders
	Cores []string // RetroArch cores (without "_libretro") that play it, best first
	SSID  int      // ScreenScraper system id; 0 = not on ScreenScraper
	Maker string   // who made it, for the systems page
	Year  int      // first release
}

// Systems are the systems pufflauncher knows, in the order the systems page lists them: every
// ES-DE system, so its ROMs folder works as is.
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
	{"psp", "Sony PlayStation Portable", exts(".7z .chd .cso .elf .iso .pbp .prx .zip"), []string{"ppsspp"}, 61, "Sony", 2004},
	{"pcengine", "NEC PC Engine", exts(".7z .ccd .chd .cue .img .iso .m3u .pce .sgx .toc .zip"), []string{"mednafen_pce", "mednafen_pce_fast", "mednafen_supergrafx", "geargrafx"}, 31, "NEC", 1987},
	{"atari2600", "Atari 2600", exts(".7z .a26 .bin .zip"), []string{"stella", "stella2014", "stella2023"}, 26, "Atari", 1977},
	// The rest of ES-DE's systems, from its Android es_systems.xml (cores: its RetroArch
	// commands) and es_systems_sorting.xml (maker, year); no ScreenScraper id where it has no such system.
	{"3do", "3DO Interactive Multiplayer", exts(".7z .bin .chd .cue .iso .zip"), []string{"opera"}, 29, "Panasonic", 1993},
	{"adam", "Coleco Adam", exts(".1dd .7z .bin .col .cqi .cqm .d77 .d88 .ddp .dfi .dsk .hfe .imd .mfi .mfm .rom .td0 .wav .zip"), nil, 89, "Coleco", 1983},
	{"ags", "Adventure Game Studio Game Engine", exts(".7z .zip"), nil, 0, "Chris Jones", 1997},
	{"amiga", "Commodore Amiga", exts(".7z .adf .adz .ccd .chd .cue .dms .fdi .hdf .hdz .ipf .iso .lha .m3u .mds .nrg .rp9 .uae .zip"), []string{"puae", "puae2021"}, 64, "Commodore", 1985},
	{"amiga1200", "Commodore Amiga 1200", exts(".7z .adf .adz .ccd .chd .cue .dms .fdi .hdf .hdz .ipf .iso .lha .m3u .mds .nrg .rp9 .uae .zip"), []string{"puae", "puae2021"}, 111, "Commodore", 1992},
	{"amiga600", "Commodore Amiga 600", exts(".7z .adf .adz .ccd .chd .cue .dms .fdi .hdf .hdz .ipf .iso .lha .m3u .mds .nrg .rp9 .uae .zip"), []string{"puae", "puae2021"}, 64, "Commodore", 1992},
	{"amigacd32", "Commodore Amiga CD32", exts(".7z .adf .adz .ccd .chd .cue .dms .fdi .hdf .hdz .ipf .iso .lha .m3u .mds .nrg .rp9 .uae .zip"), []string{"puae", "puae2021"}, 130, "Commodore", 1993},
	{"amstradcpc", "Amstrad CPC", exts(".7z .cdt .cpr .dsk .kcr .m3u .sna .tap .tar .voc .zip"), []string{"cap32", "crocods"}, 65, "Amstrad", 1984},
	{"android", "Google Android", exts(".7z .zip"), nil, 63, "Google", 2008},
	{"androidapps", "Android Apps", exts(".app"), nil, 0, "Various", 0},
	{"androidgames", "Android Games", exts(".app"), nil, 0, "Various", 0},
	{"apple2", "Apple II", exts(".7z .do .dsk .nib .po .zip"), nil, 86, "Apple", 1977},
	{"apple2gs", "Apple IIGS", exts(".2mg .7z .zip"), nil, 217, "Apple", 1986},
	{"arcade", "Arcade", exts(".7z .cmd .neo .zip"), []string{"mamearcade", "mame2010", "mame2003_plus", "mame2003", "mame2000", "fbneo", "fbalpha2012", "geolith", "flycast", "dice"}, 75, "Arcade", 0},
	{"arcadia", "Emerson Arcadia 2001", exts(".7z .bin .tvc .zip"), []string{"amiarcadia"}, 94, "Emerson", 1982},
	{"archimedes", "Acorn Archimedes", exts(".1dd .360 .7z .adf .adl .adm .ads .apd .bbc .chd .cqi .cqm .d77 .d88 .dfi .dsd .dsk .hfe .ima .imd .img .ipf .jfd .mfi .mfm .msa .ssd .st .td0 .ufi .zip"), nil, 84, "Acorn Computers", 1987},
	{"arduboy", "Arduboy Miniature Game System", exts(".7z .arduboy .hex .zip"), []string{"arduous", "ardens"}, 263, "Kevin Bates", 2015},
	{"astrocde", "Bally Astrocade", exts(".7z .zip"), nil, 44, "Bally", 1978},
	{"atari5200", "Atari 5200", exts(".7z .a52 .atr .atx .bin .car .cas .cdm .com .rom .xex .xfd .zip"), []string{"a5200", "atari800"}, 40, "Atari", 1982},
	{"atari7800", "Atari 7800 ProSystem", exts(".7z .a78 .bin .zip"), []string{"prosystem"}, 41, "Atari", 1986},
	{"atari800", "Atari 800", exts(".7z .a52 .atr .atx .bin .car .cas .cdm .com .rom .xex .xfd .zip"), []string{"atari800"}, 43, "Atari", 1979},
	{"atarijaguar", "Atari Jaguar", exts(".7z .abs .bin .cdi .cof .cue .j64 .jag .prg .rom .zip"), []string{"virtualjaguar"}, 27, "Atari", 1993},
	{"atarijaguarcd", "Atari Jaguar CD", exts(".7z .zip"), nil, 171, "Atari", 1995},
	{"atarilynx", "Atari Lynx", exts(".7z .lnx .lyx .o .zip"), []string{"handy", "mednafen_lynx", "gearlynx", "holani"}, 28, "Atari", 1989},
	{"atarist", "Atari ST", exts(".7z .dim .ipf .m3u .msa .st .stx .zip"), []string{"hatari"}, 42, "Atari", 1985},
	{"atarixe", "Atari XE", exts(".7z .a52 .atr .atx .bin .car .cas .cdm .com .rom .xex .xfd .zip"), []string{"atari800"}, 43, "Atari", 1987},
	{"atomiswave", "Sammy Corporation Atomiswave", exts(".7z .bin .chd .dat .elf .lst .zip"), []string{"flycast"}, 53, "Sammy", 2003},
	{"bbcmicro", "Acorn Computers BBC Micro", exts(".7z .dsd .img .ssd .zip"), []string{"b2"}, 37, "Acorn Computers", 1981},
	{"c64", "Commodore 64", exts(".7z .bin .cmd .crt .d2m .d4m .d64 .d6z .d71 .d7z .d80 .d81 .d82 .d8z .g41 .g4z .g64 .g6z .gz .lnx .m3u .nbz .nib .p00 .prg .t64 .tap .vfl .vsf .x64 .x6z .zip"), []string{"vice_x64sc", "vice_x64", "vice_xscpu64", "vice_x128"}, 66, "Commodore", 1982},
	{"cdimono1", "Philips CD-i", exts(".chd .cue .iso"), []string{"same_cdi"}, 133, "Philips", 1991},
	{"cdtv", "Commodore CDTV", exts(".7z .adf .adz .ccd .chd .cue .dms .fdi .hdf .hdz .ipf .iso .lha .m3u .mds .nrg .rp9 .uae .zip"), []string{"puae", "puae2021"}, 129, "Commodore", 1991},
	{"chailove", "ChaiLove Game Engine", exts(".7z .chai .chailove .zip"), []string{"chailove"}, 0, "ChaiLove Team", 2017},
	{"channelf", "Fairchild Channel F", exts(".7z .bin .chf .zip"), []string{"freechaf"}, 80, "Fairchild", 1976},
	{"coco", "Tandy Color Computer", exts(".cas .ccc .dsk .rom"), nil, 144, "Tandy", 1980},
	{"colecovision", "Coleco ColecoVision", exts(".7z .bin .cas .col .cv .dsk .m3u .mx1 .mx2 .myv .ri .rom .sc .sg .zip"), []string{"bluemsx", "gearcoleco", "jollycv"}, 48, "Coleco", 1982},
	{"consolearcade", "Console Arcade Systems", exts(".7z .arcadedef .iso .ps3 .zip"), []string{"mamearcade", "flycast", "dolphin"}, 0, "Arcade", 1984},
	{"cps", "Capcom Play System", exts(".7z .zip"), []string{"mamearcade", "mame2010", "mame2003_plus", "mame2003", "mame2000", "fbneo", "fbalpha2012", "fbalpha2012_cps1", "fbalpha2012_cps2", "fbalpha2012_cps3"}, 6, "Capcom", 1988},
	{"cps1", "Capcom Play System I", exts(".7z .zip"), []string{"mamearcade", "mame2010", "mame2003_plus", "mame2003", "mame2000", "fbneo", "fbalpha2012", "fbalpha2012_cps1"}, 6, "Capcom", 1988},
	{"cps2", "Capcom Play System II", exts(".7z .zip"), []string{"mamearcade", "mame2010", "mame2003_plus", "mame2003", "mame2000", "fbneo", "fbalpha2012", "fbalpha2012_cps2"}, 7, "Capcom", 1993},
	{"cps3", "Capcom Play System III", exts(".7z .zip"), []string{"mamearcade", "mame2010", "mame2003_plus", "mame2003", "mame2000", "fbneo", "fbalpha2012", "fbalpha2012_cps3"}, 8, "Capcom", 1996},
	{"crvision", "VTech CreatiVision", exts(".7z .bin .rom .zip"), []string{"jollycv"}, 241, "VTech", 1982},
	{"daphne", "Daphne Arcade LaserDisc Emulator", exts(".7z .dirksimple .ogv .zip"), []string{"dirksimple"}, 49, "Matt Ownby", 2007},
	{"desktop", "Desktop Applications", exts(".7z .zip"), nil, 0, "Various", 0},
	{"doom", "Doom", exts(".idtech .iwad .pk4 .pwad .wad"), []string{"prboom", "boom3"}, 0, "id Software", 1993},
	{"dragon32", "Dragon Data Dragon 32", exts(".7z .cas .ccc .dsk .rom .zip"), nil, 91, "Dragon Data, Ltd.", 1982},
	{"easyrpg", "EasyRPG Game Engine", exts(".easyrpg .zip"), []string{"easyrpg"}, 231, "EasyRPG Team", 2007},
	{"electron", "Acorn Electron", exts(".1dd .7z .adf .adl .adm .ads .bbc .bin .cqi .cqm .csw .d77 .d88 .dfi .dsd .dsk .hfe .imd .img .mfi .mfm .rom .ssd .td0 .uef .wav .zip"), nil, 85, "Acorn Computers", 1983},
	{"emulators", "Emulators", exts(".app"), nil, 0, "Various", 0},
	{"epic", "Epic Games Store", exts(".app .epic .pcgame"), nil, 0, "Epic", 2018},
	{"famicom", "Nintendo Family Computer", exts(".3dsen .7z .fds .nes .unf .unif .zip"), []string{"mesen", "nestopia", "fceumm", "quicknes"}, 3, "Nintendo", 1983},
	{"fba", "FinalBurn Alpha", exts(".7z .iso .zip"), []string{"fbalpha2012", "fbalpha2012_neogeo", "fbalpha2012_cps1", "fbalpha2012_cps2", "fbalpha2012_cps3"}, 0, "Arcade", 2000},
	{"fbneo", "FinalBurn Neo", exts(".7z .zip"), []string{"fbneo"}, 75, "Arcade", 2002},
	{"fds", "Nintendo Famicom Disk System", exts(".7z .fds .nes .unf .unif .zip"), []string{"mesen", "nestopia", "fceumm"}, 106, "Nintendo", 1986},
	{"flash", "Adobe Flash", exts(".ruf .swf"), nil, 0, "Adobe", 1996},
	{"fm7", "Fujitsu FM-7", exts(".1dd .7z .cqi .cqm .d77 .d88 .dfi .dsk .hfe .imd .mfi .mfm .t77 .td0 .wav .zip"), nil, 97, "Fujitsu", 1982},
	{"fmtowns", "Fujitsu FM Towns", exts(".cdr .chd .cue .gdi .iso"), nil, 253, "Fujitsu", 1989},
	{"fpinball", "Future Pinball", exts(".7z .zip"), nil, 199, "Christopher Leathley", 2005},
	{"gamate", "Bit Corporation Gamate", exts(".7z .bin .zip"), nil, 266, "Bit Corporation", 1990},
	{"gameandwatch", "Nintendo Game and Watch", exts(".7z .mgw .zip"), []string{"mamemess", "gw"}, 52, "Nintendo", 1980},
	{"gamecom", "Tiger Electronics Game.com", exts(".7z .tgc .zip"), nil, 121, "Tiger", 1997},
	{"gmaster", "Hartung Game Master", exts(".7z .bin .zip"), nil, 103, "Hartung", 1990},
	{"gx4000", "Amstrad GX4000", exts(".7z .bin .cdt .cpr .dsk .kcr .m3u .sna .tap .tar .voc .zip"), []string{"cap32", "crocods"}, 87, "Amstrad", 1990},
	{"intellivision", "Mattel Electronics Intellivision", exts(".7z .bin .int .rom .zip"), []string{"freeintv"}, 115, "Mattel", 1979},
	{"j2me", "Java 2 Micro Edition (J2ME)", exts(".7z .jar .zip"), []string{"squirreljme"}, 302, "Oracle", 1998},
	{"kodi", "Kodi Home Theatre Software", exts(".7z .zip"), nil, 0, "XBMC Foundation", 2002},
	{"laserdisc", "LaserDisc Games", exts(".7z .dirksimple .ogv .zip"), []string{"dirksimple"}, 0, "Arcade", 1983},
	{"lcdgames", "LCD Handheld Games", exts(".7z .mgw .zip"), []string{"mamemess", "gw"}, 0, "Various", 0},
	{"lowresnx", "LowRes NX Fantasy Console", exts(".nx"), []string{"lowresnx"}, 244, "Timo Kloss", 2016},
	{"lutris", "Lutris Open Gaming Platform", exts(".7z .zip"), nil, 0, "Mathieu Comandon", 2010},
	{"lutro", "Lutro Game Engine", exts(".7z .lua .lutro .zip"), []string{"lutro"}, 206, "libretro", 2015},
	{"macintosh", "Apple Macintosh", exts(".dsk .img"), []string{"minivmac"}, 146, "Apple", 1984},
	{"mame", "Multiple Arcade Machine Emulator", exts(".7z .cmd .neo .zip"), []string{"mamearcade", "mame2010", "mame2003_plus", "mame2003", "mame2000", "fbneo", "fbalpha2012", "geolith", "flycast", "dice"}, 75, "MAME Team", 1997},
	{"mame-advmame", "AdvanceMAME", exts(".7z .zip"), nil, 0, "AdvanceMAME", 1998},
	{"mark3", "Sega Mark III", exts(".68k .7z .bin .bms .chd .col .cue .gen .gg .iso .m3u .md .mdx .rom .sg .sgd .smd .sms .zip"), []string{"genesis_plus_gx", "genesis_plus_gx_wide", "smsplus", "gearsystem", "picodrive"}, 2, "Sega", 1985},
	{"megacd", "Sega Mega-CD", exts(".68k .7z .bin .bms .chd .cue .gen .gg .iso .m3u .md .mdx .sg .sgd .smd .sms .zip"), []string{"genesis_plus_gx", "genesis_plus_gx_wide", "picodrive", "clownmdemu"}, 20, "Sega", 1993},
	{"megacdjp", "Sega Mega-CD", exts(".68k .7z .bin .bms .chd .cue .gen .gg .iso .m3u .md .mdx .sg .sgd .smd .sms .zip"), []string{"genesis_plus_gx", "genesis_plus_gx_wide", "picodrive", "clownmdemu"}, 20, "Sega", 1991},
	{"megadrivejp", "Sega Mega Drive", exts(".32x .68k .7z .bin .bms .chd .cue .gen .gg .iso .m3u .md .mdx .sg .sgd .smd .sms .zip"), []string{"genesis_plus_gx", "genesis_plus_gx_wide", "picodrive", "clownmdemu"}, 1, "Sega", 1988},
	{"megaduck", "Creatronic Mega Duck", exts(".7z .bin .zip"), []string{"sameduck"}, 90, "Creatronic", 1993},
	{"mess", "Multi Emulator Super System", exts(".7z .chd .zip"), []string{"mamemess"}, 0, "MESS Team", 1998},
	{"model2", "Sega Model 2", exts(".7z .zip"), []string{"mamearcade"}, 54, "Sega", 1993},
	{"model3", "Sega Model 3", exts(".7z .zip"), []string{"mamearcade"}, 55, "Sega", 1996},
	{"moto", "Thomson MO/TO Series", exts(".7z .fd .k7 .m5 .m7 .rom .sap .zip"), []string{"theodore"}, 141, "Thomson SA", 1984},
	{"msx", "MSX", exts(".7z .cas .col .di1 .di2 .dmk .dsk .fd1 .fd2 .m3u .mx1 .mx2 .ogv .ri .rom .sc .sg .wav .xsa .zip"), []string{"bluemsx", "fmsx"}, 113, "Microsoft", 1983},
	{"msx1", "MSX1", exts(".7z .cas .col .di1 .di2 .dmk .dsk .fd1 .fd2 .m3u .mx1 .mx2 .ogv .ri .rom .sc .sg .wav .xsa .zip"), []string{"bluemsx", "fmsx"}, 113, "Microsoft", 1983},
	{"msx2", "MSX2", exts(".7z .cas .col .di1 .di2 .dmk .dsk .fd1 .fd2 .m3u .mx1 .mx2 .ogv .ri .rom .sc .sg .wav .xsa .zip"), []string{"bluemsx", "fmsx"}, 116, "Microsoft", 1985},
	{"msxturbor", "MSX Turbo R", exts(".7z .cas .col .di1 .di2 .dmk .dsk .fd1 .fd2 .m3u .mx1 .mx2 .ogv .ri .rom .sc .sg .wav .xsa .zip"), []string{"bluemsx"}, 118, "Microsoft", 1991},
	{"mugen", "M.U.G.E.N Game Engine", exts(".7z .zip"), nil, 0, "Elecbyte", 1999},
	{"multivision", "Othello Multivision", exts(".7z .bin .gg .rom .sg .sms .zip"), []string{"gearsystem"}, 0, "Tsukuda Original", 1983},
	{"n3ds", "Nintendo 3DS", exts(".3ds .3dsx .7z .app .axf .cci .cxi .elf .z3dsx .zcci .zcxi .zip"), []string{"citra"}, 17, "Nintendo", 2011},
	{"n64dd", "Nintendo 64DD", exts(".7z .bin .d64 .n64 .ndd .u1 .v64 .z64 .zip"), []string{"mupen64plus_next", "parallel_n64"}, 122, "Nintendo", 1999},
	{"naomi", "Sega NAOMI", exts(".7z .bin .dat .elf .lst .zip"), []string{"flycast"}, 56, "Sega", 1998},
	{"naomi2", "Sega NAOMI 2", exts(".7z .bin .dat .elf .lst .zip"), []string{"flycast"}, 230, "Sega", 2000},
	{"naomigd", "Sega NAOMI GD-ROM", exts(".7z .bin .dat .elf .lst .zip"), []string{"flycast"}, 227, "Sega", 1998},
	{"neogeo", "SNK Neo Geo", exts(".7z .neo .zip"), []string{"fbneo", "geolith"}, 142, "SNK", 1990},
	{"neogeocd", "SNK Neo Geo CD", exts(".chd .cue"), []string{"neocd"}, 70, "SNK", 1994},
	{"neogeocdjp", "SNK Neo Geo CD", exts(".chd .cue"), []string{"neocd"}, 70, "SNK", 1994},
	{"ngage", "Nokia N-Gage", exts(".json"), nil, 30, "Nokia", 2003},
	{"ngp", "SNK Neo Geo Pocket", exts(".7z .ngc .ngp .ngpc .npc .zip"), []string{"mednafen_ngp", "race"}, 25, "SNK", 1998},
	{"ngpc", "SNK Neo Geo Pocket Color", exts(".7z .ngc .ngp .ngpc .npc .zip"), []string{"mednafen_ngp", "race"}, 82, "SNK", 1999},
	{"odyssey2", "Magnavox Odyssey 2", exts(".7z .bin .zip"), []string{"o2em"}, 104, "Magnavox", 1978},
	{"openbor", "OpenBOR Game Engine", exts(".openbor"), nil, 214, "Senile Team", 2003},
	{"oric", "Tangerine Computer Systems Oric", exts(".dsk .ort .tap .wav"), nil, 131, "Tangerine Computer Systems", 1982},
	{"palm", "Palm OS", exts(".7z .img .pqa .prc .zip"), []string{"mu"}, 219, "Palm", 1997},
	{"pc", "IBM PC", exts(".7z .bat .com .conf .cue .dosz .exe .img .iso .zip"), []string{"dosbox_pure", "dosbox_core", "dosbox_svn", "virtualxt"}, 135, "IBM", 1981},
	{"pc88", "NEC PC-8800 Series", exts(".88d .cmt .d88 .m3u .t88 .u88"), []string{"quasi88"}, 221, "NEC", 1981},
	{"pc98", "NEC PC-9800 Series", exts(".2hd .7z .88d .98d .cmd .d88 .d98 .dup .fdd .fdi .hdd .hdi .hdm .hdn .m3u .nhd .tfd .thd .xdf .zip"), []string{"np2kai", "nekop2"}, 208, "NEC", 1982},
	{"pcarcade", "PC Arcade Systems", exts(".desktop"), nil, 0, "Arcade", 2003},
	{"pcenginecd", "NEC PC Engine CD", exts(".7z .ccd .chd .cue .img .iso .m3u .pce .sgx .toc .zip"), []string{"mednafen_pce", "mednafen_pce_fast", "mednafen_supergrafx", "geargrafx"}, 114, "NEC", 1988},
	{"pcfx", "NEC PC-FX", exts(".7z .ccd .chd .cue .m3u .toc .zip cue"), []string{"mednafen_pcfx"}, 72, "NEC", 1994},
	{"pico8", "PICO-8 Fantasy Console", exts(".p8 .png"), []string{"fake08", "retro8"}, 234, "Lexaloffle", 2015},
	{"plus4", "Commodore Plus/4", exts(".7z .bin .cmd .crt .d2m .d4m .d64 .d6z .d71 .d7z .d80 .d81 .d82 .d8z .g41 .g4z .g64 .g6z .gz .lnx .m3u .nbz .nib .p00 .prg .t64 .tap .vfl .vsf .x64 .x6z .zip"), []string{"vice_xplus4"}, 99, "Commodore", 1984},
	{"pokemini", "Nintendo Pokémon Mini", exts(".7z .min .zip"), []string{"pokemini"}, 211, "Nintendo", 2001},
	{"ports", "Ports", exts(".exe .game .idtech .phd .psx"), []string{"ecwolf", "cannonball", "craft", "mrboom", "nxengine", "doukutsu_rs", "openlara", "superbroswar"}, 0, "Various", 0},
	{"ps2", "Sony PlayStation 2", exts(".bin .chd .ciso .cso .dump .elf .gz .img .iso .isz .m3u .mdf .ngr .nrg"), nil, 58, "Sony", 2000},
	{"ps3", "Sony PlayStation 3", exts(".iso .ps3"), nil, 59, "Sony", 2006},
	{"ps4", "Sony PlayStation 4", exts(".7z .zip"), nil, 60, "Sony", 2013},
	{"psvita", "Sony PlayStation Vita", exts(".psvita"), nil, 62, "Sony", 2011},
	{"pv1000", "Casio PV-1000", exts(".7z .bin .zip"), nil, 74, "Casio", 1983},
	{"quake", "Quake", exts(".idtech .pak .pk3"), []string{"tyrquake", "vitaquake2", "vitaquake2-rogue", "vitaquake2-xatrix", "vitaquake2-zaero"}, 0, "id Software", 1996},
	{"samcoupe", "MGT SAM Coupé", exts(".7z .dsk .mgt .sad .sbt .zip"), nil, 213, "MGT", 1989},
	{"satellaview", "Nintendo Satellaview", exts(".7z .bml .bs .fig .sfc .smc .st .swc .zip"), []string{"snes9x", "snes9x2010", "snes9x2005_plus", "bsnes", "bsnes_hd_beta", "bsnes-jg", "bsnes_mercury_accuracy", "mesen-s"}, 107, "Nintendo", 1995},
	{"saturnjp", "Sega Saturn", exts(".7z .bin .ccd .chd .cue .iso .m3u .mds .toc .zip"), []string{"mednafen_saturn", "yabasanshiro", "yabause"}, 22, "Sega", 1994},
	{"scv", "Epoch Super Cassette Vision", exts(".0 .7z .bin .zip"), nil, 67, "Epoch", 1984},
	{"sega32xjp", "Sega Super 32X", exts(".32x .68k .7z .bin .chd .cue .gen .iso .m3u .md .smd .sms .zip"), []string{"picodrive"}, 19, "Sega", 1994},
	{"sega32xna", "Sega Genesis 32X", exts(".32x .68k .7z .bin .chd .cue .gen .iso .m3u .md .smd .sms .zip"), []string{"picodrive"}, 19, "Sega", 1994},
	{"sfc", "Nintendo SFC (Super Famicom)", exts(".7z .bin .bml .bs .bsx .dx2 .fig .gd3 .gd7 .mgd .sfc .smc .st .swc .zip"), []string{"snes9x", "snes9x2010", "snes9x2005_plus", "bsnes", "bsnes_hd_beta", "bsnes-jg", "bsnes_mercury_accuracy", "mednafen_supafaust", "mesen-s"}, 4, "Nintendo", 1990},
	{"sg-1000", "Sega SG-1000", exts(".68k .7z .bin .bms .chd .cue .gen .gg .iso .m3u .md .mdx .ri .rom .sg .sgd .smd .sms .zip"), []string{"genesis_plus_gx", "genesis_plus_gx_wide", "gearsystem", "bluemsx"}, 109, "Sega", 1983},
	{"sgb", "Nintendo Super Game Boy", exts(".7z .gb .gbc .sgb .zip"), []string{"mesen-s", "sameboy", "mgba"}, 127, "Nintendo", 1994},
	{"snesna", "Nintendo SNES (Super Nintendo)", exts(".7z .bin .bml .bs .bsx .dx2 .fig .gd3 .gd7 .mgd .sfc .smc .st .swc .zip"), []string{"snes9x", "snes9x2010", "snes9x2005_plus", "bsnes", "bsnes_hd_beta", "bsnes-jg", "bsnes_mercury_accuracy", "mednafen_supafaust", "mesen-s"}, 4, "Nintendo", 1991},
	{"solarus", "Solarus Game Engine", exts(".7z .zip"), nil, 223, "Christopho", 2002},
	{"spectravideo", "Spectravideo", exts(".7z .cas .col .dsk .m3u .mx1 .mx2 .ri .rom .sc .sg .zip"), []string{"bluemsx"}, 218, "Spectravideo", 1983},
	{"steam", "Valve Steam", exts(".pcgame .steam"), nil, 0, "Valve", 2003},
	{"stv", "Sega Titan Video Game System", exts(".7z .zip"), []string{"mamearcade"}, 69, "Sega", 1994},
	{"sufami", "Bandai SuFami Turbo", exts(".7z .bml .bs .fig .sfc .smc .st .zip"), []string{"snes9x", "snes9x2010", "snes9x2005_plus", "bsnes", "bsnes_hd_beta", "bsnes-jg", "bsnes_mercury_accuracy"}, 108, "Bandai", 1996},
	{"supergrafx", "NEC SuperGrafx", exts(".7z .ccd .chd .cue .pce .rom .sgx .zip"), []string{"mednafen_supergrafx", "mednafen_pce", "geargrafx"}, 105, "NEC", 1989},
	{"supervision", "Watara Supervision", exts(".7z .bin .sv .zip"), []string{"potator"}, 207, "Watara", 1992},
	{"supracan", "Funtech Super A'Can", exts(".7z .bin .zip"), nil, 100, "Funtech", 1995},
	{"switch", "Nintendo Switch", exts(".nca .nro .nso .nsp .xci"), nil, 225, "Nintendo", 2017},
	{"symbian", "Symbian", exts(".json"), nil, 0, "Symbian Ltd.", 1997},
	{"tanodragon", "Tano Dragon", exts(".7z .cas .ccc .dsk .rom .zip"), nil, 91, "Tano", 1984},
	{"tg16", "NEC TurboGrafx-16", exts(".7z .ccd .chd .cue .img .iso .m3u .pce .rom .sgx .toc .zip"), []string{"mednafen_pce", "mednafen_pce_fast", "mednafen_supergrafx", "geargrafx"}, 31, "NEC", 1989},
	{"tg-cd", "NEC TurboGrafx-CD", exts(".7z .ccd .chd .cue .img .iso .m3u .pce .sgx .toc .zip"), []string{"mednafen_pce", "mednafen_pce_fast", "mednafen_supergrafx", "geargrafx"}, 114, "NEC", 1989},
	{"ti99", "Texas Instruments TI-99", exts(".7z .rpk .zip"), nil, 205, "Texas Instruments", 1981},
	{"tic80", "TIC-80 Fantasy Computer", exts(".tic"), []string{"tic80"}, 222, "Vadim Grigoruk", 2017},
	{"to8", "Thomson TO8", exts(".7z .fd .k7 .m5 .m7 .rom .sap .zip"), []string{"theodore"}, 141, "Thomson", 1986},
	{"triforce", "Namco-Sega-Nintendo Triforce", exts(".7z .ciso .dff .dol .elf .gcm .gcz .iso .json .m3u .rvz .tgc .wad .wbfs .wia .zip"), []string{"dolphin"}, 0, "Namco-Sega-Nintendo", 2002},
	{"trs-80", "Tandy TRS-80", exts(".7z .zip"), nil, 0, "Tandy", 1977},
	{"type-x", "Taito Type X", exts(".desktop"), nil, 112, "Arcade", 2004},
	{"uzebox", "Uzebox Open Source Console", exts(".7z .uze .zip"), []string{"uzem"}, 216, "Belogic Software", 2008},
	{"vectrex", "GCE Vectrex", exts(".7z .bin .gam .vc .vec .zip"), []string{"vecx"}, 102, "GCE", 1982},
	{"vic20", "Commodore VIC-20", exts(".7z .bin .cmd .crt .d2m .d4m .d64 .d6z .d71 .d7z .d80 .d81 .d82 .d8z .g41 .g4z .g64 .g6z .gz .lnx .m3u .nbz .nib .p00 .prg .t64 .tap .vfl .vsf .x64 .x6z .zip"), []string{"vice_xvic"}, 73, "Commodore", 1980},
	{"videopac", "Philips Videopac G7000", exts(".7z .bin .zip"), []string{"o2em"}, 104, "Philips", 1978},
	{"vircon32", "Vircon32 Virtual Console", exts(".7z .v32 .zip"), []string{"vircon32"}, 272, "Carra", 2021},
	{"virtualboy", "Nintendo Virtual Boy", exts(".7z .bin .vb .vboy .zip"), []string{"mednafen_vb"}, 11, "Nintendo", 1995},
	{"vpinball", "Visual Pinball", exts(".vpinball .vpt .vpx"), nil, 198, "Visual Pinball Team", 2000},
	{"vsmile", "VTech V.Smile", exts(".7z .bin .zip"), nil, 120, "VTech", 2004},
	{"wasm4", "WASM-4 Fantasy Console", exts(".7z .wasm .zip"), []string{"wasm4"}, 262, "Bruno Garcia", 2022},
	{"wiiu", "Nintendo Wii U", exts(".elf .rpx .tmd .wua .wud .wuhb .wux"), nil, 18, "Nintendo", 2012},
	{"windows", "Microsoft Windows", exts(".desktop .epic .gog .pcgame .steam"), nil, 138, "Microsoft", 1985},
	{"windows3x", "Microsoft Windows 3.x", exts(".7z .bat .dosz .zip"), []string{"dosbox_pure"}, 136, "Microsoft", 1990},
	{"windows9x", "Microsoft Windows 9x", exts(".7z .bat .dosz .zip"), []string{"dosbox_pure"}, 137, "Microsoft", 1995},
	{"wonderswan", "Bandai WonderSwan", exts(".7z .pc2 .ws .zip"), []string{"mednafen_wswan"}, 45, "Bandai", 1999},
	{"wonderswancolor", "Bandai WonderSwan Color", exts(".7z .pc2 .ws .wsc .zip"), []string{"mednafen_wswan"}, 46, "Bandai", 2000},
	{"x1", "Sharp X1", exts(".2d .2hd .7z .88d .cmd .d88 .dup .dx1 .hdm .tap .tfd .xdf .zip"), []string{"x1"}, 220, "Sharp", 1982},
	{"x68000", "Sharp X68000", exts(".2hd .7z .88d .cmd .d88 .dim .dup .hdf .hdm .img .m3u .xdf .zip"), []string{"px68k"}, 79, "Sharp", 1987},
	{"xbox", "Microsoft Xbox", exts(".iso .xiso"), nil, 32, "Microsoft", 2001},
	{"xbox360", "Microsoft Xbox 360", exts(". .iso .xex .zar"), nil, 33, "Microsoft", 2005},
	{"xboxone", "Microsoft Xbox One", exts(".7z .zip"), nil, 34, "Microsoft", 2013},
	{"zmachine", "Infocom Z-machine", exts(".dat .z1 .z2 .z3 .z4 .z5 .z6 .z7 .z8 .zblorb .zlb"), []string{"mojozork"}, 215, "Infocom", 1979},
	{"zx81", "Sinclair ZX81", exts(".7z .p .tzx .zip"), []string{"81"}, 77, "Sinclair", 1981},
	{"zxnext", "Sinclair ZX Spectrum Next", exts(".7z .zip"), nil, 0, "Sinclair", 2017},
	{"zxspectrum", "Sinclair ZX Spectrum", exts(".7z .dsk .gz .img .mgt .rzx .scl .sh .sna .szx .tap .trd .tzx .udi .z80 .zip"), []string{"fuse"}, 76, "Sinclair", 1982},
}

func exts(s string) []string { return strings.Fields(s) }

// media is what each system's games ship on: "cartridge" or "cd" (DVDs, GD-ROMs and UMDs
// too). Systems left out (DOS, ScummVM, the PC Engine's HuCards and CDs) vary from game to game.
var media = map[string]string{
	"nes": "cartridge", SNES: "cartridge", "n64": "cartridge", "gb": "cartridge", "gbc": "cartridge",
	"gba": "cartridge", "nds": "cartridge", "mastersystem": "cartridge", "gamegear": "cartridge",
	"megadrive": "cartridge", "genesis": "cartridge", "sega32x": "cartridge", "atari2600": "cartridge",
	"segacd": "cd", "saturn": "cd", "dreamcast": "cd", "psx": "cd", "psp": "cd", "gc": "cd", "wii": "cd",
	"atarilynx": "cartridge", "atari5200": "cartridge", "atari7800": "cartridge", "colecovision": "cartridge",
	"ngp": "cartridge", "ngpc": "cartridge", "virtualboy": "cartridge", "wonderswan": "cartridge",
	"wonderswancolor": "cartridge", "sg-1000": "cartridge", "pokemini": "cartridge",
	"neogeo": "cartridge", "n3ds": "cartridge", "switch": "cartridge", "psvita": "cartridge",
	"pcenginecd": "cd", "neogeocd": "cd", "3do": "cd", "pcfx": "cd", "ps2": "cd", "ps3": "cd", "wiiu": "cd",
}

// Medium is what sys's games ship on, "cartridge" or "cd"; "" when it varies by game.
func Medium(sys string) string { return media[sys] }

// NeoGeo reports whether ROM set path is a Neo Geo cartridge's, by the files in its zip: the
// console's own (000-lo.lo, in sets that carry the BIOS), or a C1 and an M1 chip.
// shortcut: .7z sets are not read; add a 7z reader when someone keeps Neo Geo sets in them.
func NeoGeo(path string) bool {
	z, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer z.Close()
	var c1, m1 bool
	for _, f := range z.File {
		n := strings.ToLower(f.Name)
		if n == "000-lo.lo" {
			return true
		}
		c1, m1 = c1 || strings.HasSuffix(n, ".c1"), m1 || strings.HasSuffix(n, ".m1")
	}
	return c1 && m1
}

// boxShapes are the systems whose boxes are not the usual portrait case: SNES and N64 boxes
// are wider than tall, CD jewel cases square.
var boxShapes = map[string]string{
	SNES: "landscape", "n64": "landscape",
	"psx": "square", "segacd": "square", "saturn": "square", "dreamcast": "square",
	"pcenginecd": "square", "neogeocd": "square",
}

// BoxShape is the shape of sys's game boxes: "landscape", "square" or "portrait".
func BoxShape(sys string) string {
	if s, ok := boxShapes[sys]; ok {
		return s
	}
	return "portrait"
}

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
