package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBuiltinsLoad(t *testing.T) {
	for _, n := range List(nil) {
		th, err := Load(n, nil, "")
		if err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		if th.FontSize == 0 || th.Shelf.BoxW == 0 {
			t.Fatalf("%s: defaults lost: %+v", n, th)
		}
	}
}

func TestUserTheme(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "mine"), 0o755)
	os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte("layout = \"fronts\"\n[colors]\naccent = \"#ff0000\"\n[shelf]\nbackground = \"wall.png\"\n"), 0o644)
	th, err := Load("mine", []string{d}, "")
	if err != nil {
		t.Fatal(err)
	}
	if th.Accent != (Color{0xff, 0, 0, 0xff}) || th.Layout != Fronts || th.TileW != 200 {
		t.Fatalf("got %+v", th)
	}
	os.WriteFile(filepath.Join(d, "mine", "wall.png"), []byte("w"), 0o644)
	if b, err := th.ReadFile(th.Shelf.Background); string(b) != "w" {
		t.Fatalf("asset %q %v", b, err)
	}
	if th.Back.Image != "wall.png" || th.Back.Fit != "cover" { // old [shelf] background still works
		t.Fatalf("background: %+v", th.Back)
	}
	os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte("[background]\nimage = \"bg.jpg\"\nfit = \"tile\"\ndim = 0.4\ngame_art = [\"fanart\"]\n"), 0o644)
	if th, err := Load("mine", []string{d}, ""); err != nil || th.Back.Image != "bg.jpg" || th.Back.Fit != "tile" || th.Back.GameArt[0] != "fanart" {
		t.Fatalf("background: %+v %v", th.Back, err)
	}
	for _, bad := range []string{"[background]\nfit = \"zoom\"\n", "[background]\ndim = 2\n"} {
		os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte(bad), 0o644)
		if _, err := Load("mine", []string{d}, ""); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte("[pane]\nposition = \"bottom\"\nsections = [\"media\", \"art\"]\n"), 0o644)
	if th, err := Load("mine", []string{d}, ""); err != nil || th.Pane.Position != PaneBottom || th.Pane.Size != 0.33 ||
		!slices.Equal(th.Pane.Sections, []string{"media", "art"}) || len(PaneSections) != 6 {
		t.Fatalf("pane: %+v %v", th.Pane, err)
	}
	os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte("[pane]\nsections = [\"clock\"]\n"), 0o644)
	if _, err := Load("mine", []string{d}, ""); err == nil {
		t.Fatal("bad pane section accepted")
	}
	os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte("layout = \"spiral\""), 0o644)
	if _, err := Load("mine", []string{d}, ""); err == nil {
		t.Fatal("bad layout accepted")
	}
}

func TestBadBox(t *testing.T) {
	d := t.TempDir()
	for i, b := range []string{"launch = \"spin\"", "zoom = 3", "launch_time = -1", "media = \"tape\""} {
		n := fmt.Sprint("bad", i)
		os.MkdirAll(filepath.Join(d, n), 0o755)
		os.WriteFile(filepath.Join(d, n, "theme.toml"), []byte("[box]\n"+b+"\n"), 0o644)
		if _, err := Load(n, []string{d}, ""); err == nil {
			t.Fatalf("%s accepted", b)
		}
	}
}

func TestPixelLaunch(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "pix"), 0o755)
	os.WriteFile(filepath.Join(d, "pix", "theme.toml"), []byte("[box]\nlaunch = \"pixel\"\n"), 0o644)
	if th, err := Load("pix", []string{d}, ""); err != nil || th.Box.Launch != "pixel" {
		t.Fatalf("pixel launch: %v", err)
	}
}

func TestLibraryAndAspect(t *testing.T) {
	d := t.TempDir()
	write := func(name, body string) {
		os.MkdirAll(filepath.Join(d, name), 0o755)
		os.WriteFile(filepath.Join(d, name, "theme.toml"), []byte(body), 0o644)
	}
	write("lib", "layout = \"carousel\"\n[colors]\naccent = \"#00ff00\"\ntext = \"#0000ff\"\n[shelf]\nplank = \"plank.png\"\n")
	os.WriteFile(filepath.Join(d, "lib", "plank.png"), nil, 0o644)
	write("main", `library = "lib"
[colors]
accent = "#ff0000"
[systems]
layout = "grid"
[systems.info.snes]
description = "16 bits"
[aspect."4:3"]
[aspect."4:3".systems]
layout = "list"
item_width = 100
`)
	th, err := Load("main", []string{d}, "16:9")
	if err != nil {
		t.Fatal(err)
	}
	if th.Layout != Carousel || th.Accent != (Color{0xff, 0, 0, 0xff}) || th.Text != (Color{0, 0, 0xff, 0xff}) {
		t.Fatalf("cascade: layout %q accent %v text %v", th.Layout, th.Accent, th.Text)
	}
	if th.Systems.Layout != "grid" || th.Systems.Info["snes"].Description != "16 bits" || !th.Varies {
		t.Fatalf("systems: %+v varies %v", th.Systems, th.Varies)
	}
	os.WriteFile(filepath.Join(d, "lib", "plank.png"), []byte("p"), 0o644)
	if b, err := th.ReadFile(th.Shelf.Plank); string(b) != "p" {
		t.Fatalf("library asset %q %v", b, err)
	}
	if th, err := Load("main", []string{d}, "4:3"); err != nil || th.Systems.Layout != "list" || th.Systems.ItemW != 100 || th.Systems.ItemH != 200 {
		t.Fatalf("4:3 override: %+v %v", th.Systems, err)
	}
	for _, bad := range []string{"library = \"nope\"", "[aspect.\"21:9\"]", "[systems]\nlayout = \"spiral\"", "[systems]\nshow = [\"clock\"]"} {
		write("bad", bad)
		if _, err := Load("bad", []string{d}, ""); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestNearest(t *testing.T) {
	for _, c := range []struct {
		w, h int
		want string
	}{{1920, 1080, "16:9"}, {1280, 800, "16:10"}, {1024, 768, "4:3"}, {800, 800, "1:1"}, {600, 1000, "1:1"}, {0, 0, "16:9"}} {
		if got := Nearest(c.w, c.h); got != c.want {
			t.Errorf("%dx%d: %s, want %s", c.w, c.h, got, c.want)
		}
	}
}

// Pufftheme, Puffshelf and Puff Banner load at every window shape, and their files are read from the binary.
func TestFileThemes(t *testing.T) {
	for _, asp := range Aspects {
		th, err := Load("pufftheme", nil, asp)
		if err != nil {
			t.Fatalf("%s: %v", asp, err)
		}
		sh, err := Load("puffshelf", nil, asp)
		if err != nil || sh.Layout != Spines || len(sh.Shelf.Decor) != 4 {
			t.Fatalf("puffshelf %s: %v", asp, err)
		}
		if b, err := sh.ReadFile(sh.Shelf.Decor[0]); len(b) == 0 {
			t.Fatalf("puffshelf decor: %v", err)
		}
		// Puff Banner: Pufftheme's files, its band on top but none on a square window
		pb, err := Load("puffbanner", nil, asp)
		want := map[bool]string{true: PaneNone, false: PaneTop}[asp == "1:1"]
		if b, _ := pb.ReadFile(pb.Font); err != nil || pb.Pane.Position != want || len(pb.Pane.Columns) != 3 || len(b) == 0 {
			t.Fatalf("puffbanner %s: %v, pane %q", asp, err, pb.Pane.Position)
		}
		for _, p := range []string{th.Font, th.Back.Image, strings.ReplaceAll(th.Systems.Image, "{system}", "snes")} {
			if b, err := th.ReadFile(p); len(b) == 0 {
				t.Fatalf("%s %s: %v", asp, p, err)
			}
		}
		if _, err := th.ReadFile("_bezels/snes.png"); err == nil {
			t.Fatal("bezels are not drawn yet, so they must stay out of the binary")
		}
	}
}

// Lists and shelves show no game's art behind them; the rings do.
func TestGameArt(t *testing.T) {
	for name, n := range map[string]int{"list": 0, "showcase": 0, "retro-shelf": 0, "puffshelf": 0, "default": 2, "pufftheme": 2, "arcade-wheel": 2} {
		if th, err := Load(name, nil, ""); err != nil || len(th.Back.GameArt) != n {
			t.Errorf("%s: %v %v", name, th.Back.GameArt, err)
		}
	}
}

// Every theme reads the shared system pictures, and its own folder's file wins over them.
func TestSharedSystemImages(t *testing.T) {
	for _, name := range []string{"default", "pufftheme"} {
		th, err := Load(name, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{"logos/snes.png", "controllers/snes.png", "machines/snes.png", strings.ReplaceAll(th.Systems.Image, "{system}", "psx")} {
			if _, err := th.ReadFile(p); err != nil {
				t.Fatalf("%s: %s: %v", name, p, err)
			}
		}
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "mine", "logos"), 0o755)
	os.WriteFile(filepath.Join(dir, "mine", "theme.toml"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "mine", "logos", "snes.png"), []byte("own"), 0o644)
	th, err := Load("mine", []string{dir}, "")
	if b, _ := th.ReadFile("logos/snes.png"); err != nil || string(b) != "own" {
		t.Fatalf("theme's own logo: %q %v", b, err)
	}
}
