package library

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMigrate(t *testing.T) {
	d := t.TempDir()
	old, dir := filepath.Join(d, "scummfront"), filepath.Join(d, "pufflauncher")
	os.MkdirAll(filepath.Join(old, "saves"), 0o755)
	migrate(old, dir)
	if _, err := os.Stat(filepath.Join(dir, "saves")); err != nil {
		t.Fatal("old dir not moved:", err)
	}
	os.MkdirAll(old, 0o755) // new dir exists now: old one must be left alone
	migrate(old, dir)
	if _, err := os.Stat(old); err != nil {
		t.Fatal("migrated over an existing dir")
	}
}

func TestScanLayout(t *testing.T) {
	root := t.TempDir()
	mk := func(p, body string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), []byte(body), 0o644)
	}
	mk("scummvm/Monkey Island.scummvm/monkey.scummvm", "scumm:monkey\n")
	mk("scummvm/Monkey Island.scummvm/MONKEY.000", "")
	mk("scummvm/Loom/loom.scummvm", "")
	mk("scummvm/Zak/Zak McKracken.scummvm", "")
	mk("scummvm/old.zip", "")                    // zips are no longer games
	mk("scummvm/Sam and Max.scummvm", "samnmax") // a file right in scummvm/ is named by itself
	mk("dos/Doom/Doom.bat", "DOOM.EXE")
	mk("scummvm/Broken Sword 2/Broken Sword 2.scummvm", "sword2:sword2")
	mk("scummvm/Broken Sword 2/BS2.sqsh", "")
	mk("dos/Dune 2/dune2.sqsh", "")
	mk("dos/Tyrian.sqsh", "")
	mk("snes/Super_Mario_World.sfc", "")
	mk("snes/readme.txt", "")
	flat := t.TempDir() // a game folder without the layout

	l := &Library{}
	skipped, err := l.Scan("", []string{root, flat})
	if err != nil || len(skipped) != 1 || skipped[0] != flat {
		t.Fatalf("skipped %v, err %v", skipped, err)
	}
	got := map[string]Game{}
	for _, g := range l.Games {
		got[g.Name] = g
	}
	if g := got["Monkey Island"]; g.GameID != "scumm:monkey" || g.Sys() != ScummVM || g.Path != filepath.Join(root, "scummvm/Monkey Island.scummvm") {
		t.Errorf("monkey: %+v", g)
	}
	if g := got["Loom"]; g.GameID != "loom" || g.Path != filepath.Join(root, "scummvm/Loom") {
		t.Errorf("empty .scummvm is named by its id: %+v", g)
	}
	if g := got["Zak"]; g.GameID != "" {
		t.Errorf("empty .scummvm with spaces should auto-detect: %+v", g)
	}
	if g := got["Doom"]; g.Sys() != DOS || g.Source != FromDir {
		t.Errorf("doom: %+v", g)
	}
	if g := got["Super Mario World"]; g.Sys() != SNES || g.Source != FromROM {
		t.Errorf("mario: %+v", g)
	}
	if g := got["Sam and Max"]; g.GameID != "samnmax" || g.Path != filepath.Join(root, "scummvm", "Sam and Max.scummvm") {
		t.Errorf("sam: %+v", g)
	}
	if g := got["Broken Sword 2"]; g.Source != FromArchive || g.GameID != "sword2:sword2" || g.Path != filepath.Join(root, "scummvm/Broken Sword 2/BS2.sqsh") {
		t.Errorf("sqsh in a .scummvm folder: %+v", g)
	}
	if g := got["Dune 2"]; g.Sys() != DOS || g.Source != FromArchive || g.Group != "" {
		t.Errorf("dos folder with a sqsh: %+v", g)
	}
	if g := got["Tyrian"]; g.Sys() != DOS || g.Source != FromArchive {
		t.Errorf("dos sqsh: %+v", g)
	}
	if len(l.Games) != 9 {
		t.Fatalf("want 9 games, got %+v", l.Games)
	}

	// Scanning one system leaves the others alone, even when their folder is gone, and
	// reports what it looks at.
	os.Rename(filepath.Join(root, "snes"), filepath.Join(root, "snes-away"))
	mk("dos/Keen/Keen.bat", "KEEN.EXE")
	var looked []string
	l.OnScan = func(p string) { looked = append(looked, filepath.Base(p)) }
	if _, err := l.ScanSystem("", []string{root}, DOS); err != nil || len(l.Games) != 10 {
		t.Fatalf("dos-only scan: %d games, err %v", len(l.Games), err)
	}
	for _, g := range l.Games {
		if g.Missing || (g.Name == "Super Mario World" && g.ID == "") {
			t.Errorf("dos-only scan touched %+v", g)
		}
	}
	if !slices.Contains(looked, "Keen") || slices.Contains(looked, "Loom") {
		t.Errorf("looked at %v", looked)
	}
	l.OnScan = nil
	os.Rename(filepath.Join(root, "snes-away"), filepath.Join(root, "snes"))
	os.RemoveAll(filepath.Join(root, "dos/Keen"))
	l.Scan("", []string{root})
	l.Games = slices.DeleteFunc(l.Games, func(g Game) bool { return g.Missing })

	// Favorites and play times survive a rescan.
	for i := range l.Games {
		l.Games[i].Favorite, l.Games[i].LastPlayed, l.Games[i].Stars = true, 42, 4
	}
	if _, err := l.Scan("", []string{root}); err != nil {
		t.Fatal(err)
	}
	for _, g := range l.Games {
		if !g.Favorite || g.LastPlayed != 42 || g.Stars != 4 {
			t.Errorf("lost user data on rescan: %+v", g)
		}
	}
}

func TestScanKeepsIDsAndMissingGames(t *testing.T) {
	root := t.TempDir()
	mk := func(p string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), nil, 0o644)
	}
	mk("dos/Dig/DIG.BAT")
	l := &Library{}
	if _, err := l.Scan("", []string{root}); err != nil {
		t.Fatal(err)
	}
	old := l.Find("dig")
	if old == nil {
		t.Fatalf("no dig: %+v", l.Games)
	}
	old.Favorite = true

	// "-Dig" is listed before "Dig" and also slugs to "dig": it must not take the old
	// game's ID, which names its save folder.
	mk("dos/-Dig/DIG.BAT")
	if _, err := l.Scan("", []string{root}); err != nil {
		t.Fatal(err)
	}
	if g := l.Find("dig"); g == nil || g.Path != filepath.Join(root, "dos/Dig") || !g.Favorite {
		t.Fatalf("old game lost its ID: %+v", l.Games)
	}
	if g := l.Find("dig-2"); g == nil || g.Path != filepath.Join(root, "dos/-Dig") {
		t.Fatalf("new game: %+v", l.Games)
	}

	// Games under an unplugged folder are hidden, not forgotten.
	if _, err := l.Scan("", nil); err != nil {
		t.Fatal(err)
	}
	if g := l.Find("dig"); g == nil || !g.Missing || !g.Favorite || len(l.Games) != 2 {
		t.Fatalf("missing game dropped: %+v", l.Games)
	}
	if _, err := l.Scan("", []string{root}); err != nil {
		t.Fatal(err)
	}
	if g := l.Find("dig"); g == nil || g.Missing || !g.Favorite || g.Added == 0 {
		t.Fatalf("game didn't come back as it was: %+v", g)
	}
	// Long gone: forgotten.
	for i := range l.Games {
		l.Games[i].Seen = 1
	}
	l.Scan("", nil)
	if len(l.Games) != 0 {
		t.Fatalf("games past forgetAfter kept: %+v", l.Games)
	}
}

func TestSNESGroups(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{"snes/Mario.sfc", "snes/translations/Zelda (ES).sfc", "snes/homebrew/deep/x/Demo.smc",
		"snes/bios/bios.sfc", "snes/BIOS/x/b.smc", "dos/BIOS/run.bat"} { // BIOS folders are not games

		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), nil, 0o644)
	}
	l := &Library{}
	l.Scan("", []string{root})
	got := map[string]string{}
	for _, g := range l.Games {
		got[g.Name] = g.Group
	}
	if want := map[string]string{"Mario": "", "Zelda (ES)": "translations", "Demo": "homebrew"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestReload(t *testing.T) {
	conf := t.TempDir()
	a, _ := Load(conf, "")
	a.Games = []Game{{ID: "x"}}
	if err := a.Save(); err != nil {
		t.Fatal(err)
	}
	if changed, _ := a.Reload(); changed {
		t.Fatal("own save counted as a change")
	}
	b, _ := Load(conf, "")
	b.Games = append(b.Games, Game{ID: "y"})
	time.Sleep(10 * time.Millisecond) // mtime must move
	b.Save()
	if changed, err := a.Reload(); !changed || err != nil || len(a.Games) != 2 {
		t.Fatalf("other process's save not picked up: %v %v %+v", changed, err, a.Games)
	}
}

func TestScanESDE(t *testing.T) {
	root := t.TempDir()
	mk := func(p, body string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), []byte(body), 0o644)
	}
	// psx: a .cue and its .bin are one game; an .m3u covers its discs; "Game.m3u/" is a game.
	mk("psx/Crash (USA).cue", "FILE \"Crash (USA).bin\" BINARY\n")
	mk("psx/Crash (USA).bin", "")
	mk("psx/FF7.m3u", "FF7 (Disc 1).chd\nFF7 (Disc 2).chd\n")
	mk("psx/FF7 (Disc 1).chd", "")
	mk("psx/FF7 (Disc 2).chd", "")
	mk("psx/Legend.m3u/Legend.m3u", "Legend (Disc 1).chd\n")
	mk("psx/Legend.m3u/Legend (Disc 1).chd", "")
	mk("psx/Hacks/Crash Hack.chd", "") // a group on a non-SNES system
	mk("psx/notes.txt", "")
	// dos: game folders, a folder of game folders (a group) and a zipped game.
	mk("dos/Doom/Doom.bat", "DOOM.EXE")
	mk("dos/DOSPACK/ALADDIN/aladdin.bat", "")
	mk("dos/DOSPACK/DOSGAMES.BAT", "") // a game pack with a menu of its own is still a group
	mk("dos/DOSPACK/ALIEN/alien.bat", "")
	mk("dos/Exe/GAME.EXE", "") // no .bat or .conf: not a game
	mk("dos/Keen.zip", "")
	// scummvm: the .scummvm file is right in the game folder; one deeper down is not looked for.
	mk("scummvm/sky.scummvm/sky.scummvm", "sky")
	mk("scummvm/sky.scummvm/other.svm", "other")
	mk("scummvm/sky.scummvm/SKY.DNR", "")
	mk("scummvm/Pack/Queen/queen.scummvm", "queen")
	mk("scummvm/Bass.svm", "sky")

	l := &Library{}
	if _, err := l.Scan("", []string{root}); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, g := range l.Games {
		got[g.Sys()+":"+g.Group+":"+filepath.ToSlash(strings.TrimPrefix(g.Path, root+string(filepath.Separator)))] = g.GameID
	}
	want := map[string]string{
		"psx::psx/Crash (USA).cue": "", "psx::psx/FF7.m3u": "", "psx::psx/Legend.m3u/Legend.m3u": "",
		"psx:Hacks:psx/Hacks/Crash Hack.chd": "",
		"dos::dos/Doom":                      "", "dos:DOSPACK:dos/DOSPACK/ALADDIN": "", "dos:DOSPACK:dos/DOSPACK/ALIEN": "", "dos::dos/Keen.zip": "",
		"scummvm::scummvm/sky.scummvm": "sky", "scummvm::scummvm/Bass.svm": "sky",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
	if p := Present([]string{root, t.TempDir()}); !reflect.DeepEqual(p, []string{ScummVM, DOS, "psx"}) {
		t.Fatalf("present %v", p)
	}
}

func TestScanFollowsMovedGame(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "dos/Doom"), 0o755)
	os.WriteFile(filepath.Join(root, "dos/Doom/DOOM.BAT"), nil, 0o644)
	l := &Library{}
	l.Scan("", []string{root})
	l.Games[0].Favorite = true
	id := l.Games[0].ID

	os.MkdirAll(filepath.Join(root, "dos/Shooters"), 0o755) // moved into a group folder
	os.Rename(filepath.Join(root, "dos/Doom"), filepath.Join(root, "dos/Shooters/Doom"))
	if _, err := l.Scan("", []string{root}); err != nil {
		t.Fatal(err)
	}
	if len(l.Games) != 1 || l.Games[0].ID != id || !l.Games[0].Favorite || l.Games[0].Missing || l.Games[0].Group != "Shooters" {
		t.Fatalf("moved game lost its ID or data: %+v", l.Games)
	}
}

// .scummvm files right in scummvm/ share that folder: each must still keep its own ID on a
// rescan, and a library from before they had their own paths is carried over by game id.
func TestScanRootScummVMFilesKeepIDs(t *testing.T) {
	root := t.TempDir()
	sv := filepath.Join(root, "scummvm")
	os.MkdirAll(sv, 0o755)
	os.WriteFile(filepath.Join(sv, "Sam and Max.scummvm"), []byte("samnmax"), 0o644)
	os.WriteFile(filepath.Join(sv, "Sky.scummvm"), []byte("sky"), 0o644)
	ids := func(l *Library) map[string]string {
		m := map[string]string{}
		for _, g := range l.Games {
			if !g.Missing {
				m[g.Name] = g.ID
			}
		}
		return m
	}
	l := &Library{}
	l.Scan("", []string{root})
	first := ids(l)
	l.Scan("", []string{root})
	if got := ids(l); !reflect.DeepEqual(got, first) || got["Sky"] == got["Sam and Max"] {
		t.Fatalf("rescan: %v, first %v", got, first)
	}

	// The old layout, as broken scans left it: both games with the folder as path and one ID.
	l.Games = []Game{
		{ID: "sky", Name: "Sam and Max", Source: FromDir, Path: sv, GameID: "samnmax", System: ScummVM, Favorite: true, Seen: 1},
		{ID: "sky", Name: "Sky", Source: FromDir, Path: sv, GameID: "sky", System: ScummVM, Seen: 1},
	}
	l.Scan("", []string{root})
	got := map[string]Game{}
	for _, g := range l.Games {
		got[g.Name] = g
	}
	if len(l.Games) != 2 || got["Sky"].ID != "sky" || got["Sam and Max"].ID != "sam-and-max" || !got["Sam and Max"].Favorite {
		t.Fatalf("legacy: %+v", l.Games)
	}
}

// Every ES-DE system folder is known once, so an ES-DE ROMs folder is picked up as is.
func TestESDESystems(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Systems {
		if seen[s.Name] {
			t.Fatalf("%s listed twice", s.Name)
		}
		seen[s.Name] = true
	}
	root := t.TempDir()
	for _, d := range []string{"ngpc", "pcenginecd", "atarilynx", "ps2", "lynx"} { // lynx: not an ES-DE name
		os.Mkdir(filepath.Join(root, d), 0o755)
	}
	got := Present([]string{root})
	if slices.Sort(got); strings.Join(got, " ") != "atarilynx ngpc pcenginecd ps2" {
		t.Fatalf("present: %s", got)
	}
}

// Media is named as ES-DE names it: the ROM's path in its system folder, without the extension.
func TestMediaName(t *testing.T) {
	for _, c := range []struct {
		g          Game
		path, name string
	}{
		{Game{System: "psx", Source: FromROM, Path: "/sd/ROMS/psx/Alien Trilogy (USA).chd"}, "Alien Trilogy (USA).chd", "Alien Trilogy (USA)"},
		{Game{System: "psx", Source: FromROM, Path: "/sd/ROMS/psx/FF8.m3u/FF8.m3u"}, "FF8.m3u", "FF8.m3u"},
		{Game{System: "psx", Source: FromROM, Path: "/sd/ROMS/psx/RPG/Azure Dreams.chd"}, "RPG/Azure Dreams.chd", "RPG/Azure Dreams"},
		{Game{System: ScummVM, Source: FromDir, Path: "/g/scummvm/Day of the Tentacle"}, "Day of the Tentacle", "Day of the Tentacle"},
		{Game{System: ScummVM, Source: FromDir, Path: "/g/scummvm/sky.scummvm"}, "sky.scummvm", "sky"},
		{Game{System: ScummVM, Source: FromTarget, Path: "monkey"}, "monkey", "monkey"},
		{Game{System: DOS, Source: FromArchive, Path: "/g/dos/Doom.sqsh"}, "Doom.sqsh", "Doom"},
		{Game{System: "snes", Source: FromROM, Path: "/elsewhere/Zelda.sfc"}, "Zelda.sfc", "Zelda"},
	} {
		if p, n := SystemPath(c.g), MediaName(c.g); p != c.path || n != c.name {
			t.Errorf("%s: %q %q, want %q %q", c.g.Path, p, n, c.path, c.name)
		}
	}
	g := Game{System: "psx", Source: FromROM, Path: "/sd/ROMS/psx/RPG/Azure Dreams.chd"}
	if got := MediaFile("/m", g, "cover"); got != filepath.FromSlash("/m/psx/covers/RPG/Azure Dreams") {
		t.Errorf("file %s", got)
	}
}

func TestScanKeepsCustomGames(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "snes"), 0o755)
	os.WriteFile(filepath.Join(root, "snes", "Hades.sfc"), nil, 0o644) // a ROM named like one: must not take it over
	l := &Library{}
	steam := l.AddCustom("steam", "Hades")
	steam.Command = "steam steam://rungameid/1145360"
	snes := l.AddCustom(SNES, "Hades")
	if steam.ID == snes.ID {
		t.Fatalf("same id %q", steam.ID)
	}
	want := slices.Clone(l.Games)
	for _, only := range []string{"", SNES, "steam"} {
		if _, err := l.ScanSystem("", []string{root}, only); err != nil {
			t.Fatal(err)
		}
		for _, w := range want {
			if g := l.Find(w.ID); g == nil || !reflect.DeepEqual(*g, w) {
				t.Errorf("scan %q: %+v became %+v", only, w, g)
			}
		}
		if len(l.Games) != 3 {
			t.Errorf("scan %q: %d games", only, len(l.Games))
		}
	}
}
