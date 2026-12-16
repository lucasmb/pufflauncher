package library

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/lucasmb/pufflauncher/internal/config"
)

func TestCommandArgs(t *testing.T) {
	l := &Library{ConfDir: t.TempDir()}
	o := LaunchOpts{Extra: []string{"--fullscreen"}}

	g := &Game{ID: "dig", Source: FromTarget, Path: "dig-es", Args: []string{"--aspect-ratio"}}
	cmd, _, err := l.Command("scummvm", g, o)
	if err != nil || !reflect.DeepEqual(cmd.Args[1:], []string{"--fullscreen", "--aspect-ratio", "dig-es"}) {
		t.Fatalf("target: %v %v", cmd.Args, err)
	}

	g = &Game{ID: "monsters", Source: FromDir, Path: "/games/m", GameID: "hollywood:hollywood"}
	cmd, _, err = l.Command("scummvm", g, o)
	want := []string{"--path=/games/m", "--savepath=" + filepath.Join(l.ConfDir, "saves", "monsters"), "--fullscreen", "hollywood:hollywood"}
	if err != nil || !reflect.DeepEqual(cmd.Args[1:], want) {
		t.Fatalf("dir: %v %v", cmd.Args, err)
	}
}

func TestArtKey(t *testing.T) {
	for name, want := range map[string]string{
		"The Dig (Spanish)": "dig", "Dig, The": "dig", "Phantasmagoria2": "phantasmagoria-2",
		"The Curse of Monkey Island (Windows/English)": "curse-of-monkey-island",
	} {
		if got := ArtKey(Game{Name: name}); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}

func TestSystemArtKey(t *testing.T) {
	if got := ArtKey(Game{Name: "Aladdin", System: SNES}); got != "snes-aladdin" {
		t.Fatal(got)
	}
}

func TestOtherSystemCommands(t *testing.T) {
	l := &Library{ConfDir: t.TempDir()}
	rom := &Game{Source: FromROM, Path: "/r/Mario.sfc", System: SNES}
	cmd, _, err := l.Command("", rom, LaunchOpts{RetroArch: "retroarch", Core: "snes9x.so", Extra: []string{"--fullscreen"}})
	if want := []string{"retroarch", "-L", "snes9x.so", "--fullscreen", "/r/Mario.sfc"}; err != nil || !reflect.DeepEqual(cmd.Args, want) {
		t.Fatalf("snes core: %v %v", cmd.Args, err)
	}
	cmd, _, err = l.Command("", rom, LaunchOpts{Program: "snes9x-gtk", Extra: []string{"--fullscreen"}})
	if want := []string{"snes9x-gtk", "/r/Mario.sfc"}; err != nil || !reflect.DeepEqual(cmd.Args, want) {
		t.Fatalf("snes standalone: %v %v", cmd.Args, err)
	}

	dos := filepath.Join(t.TempDir(), "Aladdin.bat")
	os.Mkdir(dos, 0o755)
	os.WriteFile(filepath.Join(dos, "GAME.EXE"), nil, 0o644)
	g := &Game{Source: FromDir, Path: dos, System: DOS}
	if _, _, err = l.Command("", g, LaunchOpts{Program: "dosbox"}); err == nil {
		t.Fatal("an .exe alone should ask for a .bat")
	}
	os.WriteFile(filepath.Join(dos, "SETUP.BAT"), nil, 0o644)
	cmd, _, err = l.Command("", g, LaunchOpts{Program: "dosbox"})
	if want := []string{"dosbox", "SETUP.BAT", "-exit"}; err != nil || !reflect.DeepEqual(cmd.Args, want) || cmd.Dir != dos {
		t.Fatalf("only .bat: %v %v", cmd, err)
	}
	os.WriteFile(filepath.Join(dos, "aladdin.bat"), nil, 0o644) // named like the folder: that one
	cmd, _, err = l.Command("", g, LaunchOpts{RetroArch: "retroarch", Core: "dosbox_pure.so"})
	if want := []string{"retroarch", "-L", "dosbox_pure.so", filepath.Join(dos, "aladdin.bat")}; err != nil || !reflect.DeepEqual(cmd.Args, want) {
		t.Fatalf("dos core: %v %v", cmd, err)
	}
	os.WriteFile(filepath.Join(dos, "other.conf"), nil, 0o644)
	os.WriteFile(filepath.Join(dos, "DOSBOX.CONF"), nil, 0o644)
	cmd, _, err = l.Command("", g, LaunchOpts{Program: "dosbox", Extra: []string{"--fullscreen"}})
	if want := []string{"dosbox", "-conf", "DOSBOX.CONF", "-fullscreen"}; err != nil || !reflect.DeepEqual(cmd.Args, want) {
		t.Fatalf("dos conf: %v %v", cmd.Args, err)
	}
	zip := &Game{Source: FromROM, Path: "/d/Doom.zip", System: DOS}
	if _, _, err = l.Command("", zip, LaunchOpts{Program: "dosbox"}); err == nil {
		t.Fatal("zipped DOS game must need the DOSBox Pure core")
	}
}

func TestOpts(t *testing.T) {
	c, _, _ := config.Load(t.TempDir())
	c.RetroArch = "/ra"
	c.Emulators["snes"] = "/cores/bsnes_libretro.so"
	if o, err := Opts(c, SNES, ""); err != nil || o.Core != "/cores/bsnes_libretro.so" || o.RetroArch != "/ra" {
		t.Fatalf("core path: %+v %v", o, err)
	}
	c.Emulators["snes"] = Standalone
	if _, err := Opts(c, SNES, ""); err == nil {
		t.Fatal("standalone without a program should explain itself")
	}
	c.Programs["snes"] = "/bin/snes9x-gtk"
	if o, err := Opts(c, SNES, ""); err != nil || o.Program != "/bin/snes9x-gtk" || o.Core != "" {
		t.Fatalf("standalone: %+v %v", o, err)
	}
	c.Programs["dos"] = "/bin/dosbox-x"
	if o, err := Opts(c, DOS, ""); err != nil || o.Program != "/bin/dosbox-x" { // auto is standalone for DOS
		t.Fatalf("dos: %+v %v", o, err)
	}
	c.GameEmulators["zelda"] = "/cores/snes9x_libretro.so" // its own, over the system's
	if o, err := Opts(c, SNES, "zelda"); err != nil || o.Core != "/cores/snes9x_libretro.so" {
		t.Fatalf("own emulator: %+v %v", o, err)
	}
	if o, err := Opts(c, SNES, "mario"); err != nil || o.Program != "/bin/snes9x-gtk" {
		t.Fatalf("another game: %+v %v", o, err)
	}
}

func TestNeoGeo(t *testing.T) {
	for name, c := range map[string]struct {
		files []string
		want  bool
	}{
		"mslug":   {[]string{"201-c1.c1", "201-M1.M1", "201-p1.p1"}, true},
		"neotris": {[]string{"000-lo.lo", "tris-c1.bin"}, true},
		"ddcrew":  {[]string{"epr-14127.c1", "epr-14128.c2"}, false}, // Sega chips named by their place on the board
		"ikari":   {[]string{"1.4p", "p10.3h"}, false},
	} {
		p := filepath.Join(t.TempDir(), name+".zip")
		f, _ := os.Create(p)
		z := zip.NewWriter(f)
		for _, n := range c.files {
			z.Create(n)
		}
		z.Close()
		f.Close()
		if NeoGeo(p) != c.want {
			t.Errorf("%s: want %v", name, c.want)
		}
	}
	if NeoGeo("missing.zip") {
		t.Error("a missing file is no Neo Geo set")
	}
}

// With a CoreRunner every system plays a core by name: the choice if it is a name, else the first.
func TestOptsCoreRunner(t *testing.T) {
	CoreRunner = "runner"
	defer func() { CoreRunner = "" }()
	c, _, _ := config.Load(t.TempDir())
	c.Emulators["snes"], c.Emulators["gb"], c.Emulators["dos"] = "/cores/bsnes_libretro.so", "sameboy", Standalone
	for sys, core := range map[string]string{SNES: "snes9x", "gb": "sameboy", DOS: "dosbox_pure"} {
		if o, err := Opts(c, sys, ""); err != nil || o.Core != core || o.RetroArch != "runner" || o.Program != "" {
			t.Errorf("%s: %+v %v", sys, o, err)
		}
	}
	if _, err := Opts(c, "nosuch", ""); err == nil {
		t.Error("a system with no cores should explain itself")
	}
	c.Emulators["n64"] = "Rosalie's Mupen GUI" // a desktop app, from a config copied from a PC
	if o, err := Opts(c, "n64", ""); err != nil || o.Core != "mupen64plus_next" {
		t.Errorf("desktop app name on a host: %+v %v", o, err)
	}
	HostApps = func(sys string) []string { return []string{"App"} }
	defer func() { HostApps = nil }()
	if o, err := Opts(c, "wii", ""); err != nil || o.Program != "App" || o.Core != "" { // auto: the installed app, not a core it can't see
		t.Fatalf("wii auto: %+v %v", o, err)
	}
	if o, err := Opts(c, "gba", ""); err != nil || o.Core != "mgba" { // no known apps: auto stays a core
		t.Fatalf("gba auto: %+v %v", o, err)
	}
	c.Emulators["psx"] = "App"
	o, err := Opts(c, "psx", "")
	if err != nil || o.Program != "App" || o.Core != "" || o.RetroArch != "" {
		t.Fatalf("app: %+v %v", o, err)
	}
	l := &Library{}
	for _, g := range []Game{{System: "psx", Source: FromROM, Path: "/r/psx/a.pbp"}, {System: ScummVM, Source: FromDir, Path: "/r/s/sky", GameID: "sky"}} {
		cmd, _, err := l.Command("", &g, o)
		if want := []string{"App", map[bool]string{true: "sky", false: g.Path}[g.System == ScummVM]}; err != nil || !reflect.DeepEqual(cmd.Args, want) {
			t.Errorf("%s: %v %v", g.System, cmd.Args, err)
		}
	}
	if _, _, err := l.Command("", &Game{System: ScummVM, Source: FromDir, Path: "/r/s/x"}, o); err == nil {
		t.Error("a ScummVM game without an id should explain itself")
	}
}

func TestRetroArchCommand(t *testing.T) {
	game := t.TempDir()
	os.Mkdir(filepath.Join(game, "sub"), 0o755)
	os.WriteFile(filepath.Join(game, "MONKEY.000"), nil, 0o644)
	l := &Library{ConfDir: t.TempDir(), CacheDir: t.TempDir()}
	o := LaunchOpts{Extra: []string{"--fullscreen"}, RetroArch: "retroarch", Core: "core.so"}

	cmd, _, err := l.Command("", &Game{ID: "m", Source: FromDir, Path: game, Args: []string{"--aspect-ratio"}}, o)
	if want := []string{"-L", "core.so", "--fullscreen", filepath.Join(game, "MONKEY.000")}; err != nil || !reflect.DeepEqual(cmd.Args[1:], want) {
		t.Fatalf("dir: %v %v", cmd.Args, err)
	}

	cmd, _, err = l.Command("", &Game{ID: "d", Source: FromTarget, Path: "dig-es"}, o)
	hook := filepath.Join(l.CacheDir, "retroarch", "dig-es.scummvm")
	if b, _ := os.ReadFile(hook); err != nil || string(b) != "dig-es" || cmd.Args[len(cmd.Args)-1] != hook {
		t.Fatalf("target: %v %v %q", cmd.Args, err, b)
	}
}

// The media and box shape tables name real systems, so a typo can't silently fall back.
func TestSystemTablesNameSystems(t *testing.T) {
	for _, m := range []map[string]string{media, boxShapes} {
		for sys := range m {
			if SystemOf(sys).Exts == nil {
				t.Errorf("%q is not a known console", sys)
			}
		}
	}
	if Medium("megadrive") != "cartridge" || Medium("psx") != "cd" || Medium(DOS) != "" || BoxShape(SNES) != "landscape" || BoxShape("gb") != "portrait" {
		t.Error("table lookups")
	}
}

// A .scummvm file right in scummvm/ plays from that folder, and the core gets the file itself,
// not the folder's first .scummvm file (another game's).
func TestCommandRootScummVMFile(t *testing.T) {
	l := &Library{ConfDir: t.TempDir()}
	sv := t.TempDir()
	os.WriteFile(filepath.Join(sv, "A.scummvm"), []byte("samnmax"), 0o644)
	sky := filepath.Join(sv, "Sky.scummvm")
	os.WriteFile(sky, []byte("sky"), 0o644)
	g := &Game{ID: "sky", Source: FromDir, Path: sky, GameID: "sky"}
	cmd, _, err := l.Command("scummvm", g, LaunchOpts{})
	if err != nil || cmd.Args[1] != "--path="+sv {
		t.Fatalf("scummvm: %v %v", cmd.Args, err)
	}
	cmd, _, err = l.Command("", g, LaunchOpts{RetroArch: "retroarch", Core: "scummvm.so"})
	if want := []string{"retroarch", "-L", "scummvm.so", sky}; err != nil || !reflect.DeepEqual(cmd.Args, want) {
		t.Fatalf("core: %v %v", cmd.Args, err)
	}
}

// A DOS image is extracted into the config dir by game, so its saves outlive a cleared cache,
// and a copy older versions extracted to the cache (with its saves) is moved there.
func TestDOSImageExtractsToConfig(t *testing.T) {
	if _, err := exec.LookPath("mksquashfs"); err != nil {
		t.Skip("no mksquashfs")
	}
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "game.bat"), []byte("GAME.EXE"), 0o644)
	img := filepath.Join(t.TempDir(), "Game.sqsh")
	if out, err := exec.Command("mksquashfs", src, img, "-noappend", "-quiet").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	l := &Library{ConfDir: t.TempDir(), CacheDir: t.TempDir()}
	g := &Game{ID: "game", Source: FromArchive, Path: img, System: DOS}

	cached, err := l.extracted(img, "", nil) // what older versions did for DOS images too
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(cached, "SAVE.000"), []byte("x"), 0o644)
	cmd, _, err := l.Command("", g, LaunchOpts{Program: "dosbox"})
	want := filepath.Join(l.ConfDir, "dos", "game")
	if err != nil || cmd.Dir != want {
		t.Fatalf("dir %q, want %q: %v", cmd.Dir, want, err)
	}
	if _, err := os.Stat(filepath.Join(want, "SAVE.000")); err != nil {
		t.Fatal("the old copy's save was not carried over:", err)
	}
}

// A known emulator app is found on PATH, gets its own arguments, and is auto for systems no
// core plays; a typed path to it gets them too; PS Vita games pass their title id.
func TestOptsApps(t *testing.T) {
	bin := t.TempDir()
	for _, n := range []string{"dolphin-emu", "pcsx2-qt"} {
		os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\n"), 0o755)
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir()) // no flatpaks
	c, _, _ := config.Load(t.TempDir())
	c.Emulators["gc"] = "Dolphin"
	if o, err := Opts(c, "gc", ""); err != nil || o.Program != filepath.Join(bin, "dolphin-emu") || !reflect.DeepEqual(o.Args, []string{"-b", "-e"}) {
		t.Fatalf("dolphin: %+v %v", o, err)
	}
	if o, err := Opts(c, "ps2", ""); err != nil || o.Program != filepath.Join(bin, "pcsx2-qt") || o.Args[0] != "-batch" { // auto: no core plays PS2
		t.Fatalf("ps2 auto: %+v %v", o, err)
	}
	if _, err := Opts(c, "switch", ""); err == nil {
		t.Fatal("no Switch emulator installed should explain itself")
	}
	c.Emulators["gc"], c.Programs["gc"] = Standalone, "/opt/dolphin-emu"
	o, err := Opts(c, "gc", "")
	if err != nil || !reflect.DeepEqual(o.Args, []string{"-b", "-e"}) {
		t.Fatalf("typed path: %+v %v", o, err)
	}
	l := &Library{}
	cmd, _, err := l.Command("", &Game{System: "gc", Source: FromROM, Path: "/r/gc/z.rvz"}, o)
	if want := []string{"/opt/dolphin-emu", "-b", "-e", "/r/gc/z.rvz"}; err != nil || !reflect.DeepEqual(cmd.Args, want) {
		t.Fatalf("gc command: %v %v", cmd.Args, err)
	}
	vita := filepath.Join(t.TempDir(), "Game.psvita")
	os.WriteFile(vita, []byte("PCSE00000\n"), 0o644)
	cmd, _, err = l.Command("", &Game{System: "psvita", Source: FromROM, Path: vita}, LaunchOpts{Program: "vita3k", Args: []string{"-r"}})
	if want := []string{"vita3k", "-r", "PCSE00000"}; err != nil || !reflect.DeepEqual(cmd.Args, want) {
		t.Fatalf("vita: %v %v", cmd.Args, err)
	}
}

func TestCustomCommand(t *testing.T) {
	l := &Library{}
	g := &Game{Name: "Hades", Source: FromCustom, Command: "steam steam://rungameid/1145360", Dir: "/games"}
	cmd, _, err := l.Command("", g, LaunchOpts{})
	if err != nil || cmd.Args[len(cmd.Args)-1] != g.Command || cmd.Dir != "/games" {
		t.Fatalf("%v %q %q", err, cmd.Args, cmd.Dir)
	}
	if _, _, err := l.Command("", &Game{Name: "x", Source: FromCustom}, LaunchOpts{}); err == nil {
		t.Fatal("no command: no error")
	}
}

func TestAppArgsAppImage(t *testing.T) {
	if got := appArgs("psvita", "/x/Vita3K-x86_64.AppImage"); !slices.Equal(got, []string{"-r"}) {
		t.Fatalf("vita3k: %q", got)
	}
	if got := appArgs("n64", "/x/Squares-x86_64.AppImage"); got != nil {
		t.Fatalf("matched inside a name: %q", got)
	}
	if got := appArgs("gc", "/usr/bin/dolphin-emu"); !slices.Equal(got, []string{"-b", "-e"}) {
		t.Fatalf("dolphin: %q", got)
	}
}
