package library

import (
	"os"
	"path/filepath"
	"reflect"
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
	if o, err := Opts(c, SNES); err != nil || o.Core != "/cores/bsnes_libretro.so" || o.RetroArch != "/ra" {
		t.Fatalf("core path: %+v %v", o, err)
	}
	c.Emulators["snes"] = Standalone
	if _, err := Opts(c, SNES); err == nil {
		t.Fatal("standalone without a program should explain itself")
	}
	c.Programs["snes"] = "/bin/snes9x-gtk"
	if o, err := Opts(c, SNES); err != nil || o.Program != "/bin/snes9x-gtk" || o.Core != "" {
		t.Fatalf("standalone: %+v %v", o, err)
	}
	c.Programs["dos"] = "/bin/dosbox-x"
	if o, err := Opts(c, DOS); err != nil || o.Program != "/bin/dosbox-x" { // auto is standalone for DOS
		t.Fatalf("dos: %+v %v", o, err)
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
