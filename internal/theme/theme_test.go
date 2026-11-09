package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestBuiltinsLoad(t *testing.T) {
	for _, n := range List(nil) {
		th, err := Load(n, nil)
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
	th, err := Load("mine", []string{d})
	if err != nil {
		t.Fatal(err)
	}
	if th.Accent != (Color{0xff, 0, 0, 0xff}) || th.Layout != Fronts || th.TileW != 200 {
		t.Fatalf("got %+v", th)
	}
	if th.Asset(th.Shelf.Background) != filepath.Join(d, "mine", "wall.png") {
		t.Fatalf("asset path %q", th.Asset(th.Shelf.Background))
	}
	if th.Back.Image != "wall.png" || th.Back.Fit != "cover" { // old [shelf] background still works
		t.Fatalf("background: %+v", th.Back)
	}
	os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte("[background]\nimage = \"bg.jpg\"\nfit = \"tile\"\ndim = 0.4\ngame_art = [\"fanart\"]\n"), 0o644)
	if th, err := Load("mine", []string{d}); err != nil || th.Back.Image != "bg.jpg" || th.Back.Fit != "tile" || th.Back.GameArt[0] != "fanart" {
		t.Fatalf("background: %+v %v", th.Back, err)
	}
	for _, bad := range []string{"[background]\nfit = \"zoom\"\n", "[background]\ndim = 2\n"} {
		os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte(bad), 0o644)
		if _, err := Load("mine", []string{d}); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte("[pane]\nposition = \"bottom\"\nsections = [\"media\", \"art\"]\n"), 0o644)
	if th, err := Load("mine", []string{d}); err != nil || th.Pane.Position != PaneBottom || th.Pane.Size != 340 ||
		!slices.Equal(th.Pane.Sections, []string{"media", "art"}) || len(PaneSections) != 5 {
		t.Fatalf("pane: %+v %v", th.Pane, err)
	}
	os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte("[pane]\nsections = [\"clock\"]\n"), 0o644)
	if _, err := Load("mine", []string{d}); err == nil {
		t.Fatal("bad pane section accepted")
	}
	os.WriteFile(filepath.Join(d, "mine", "theme.toml"), []byte("layout = \"spiral\""), 0o644)
	if _, err := Load("mine", []string{d}); err == nil {
		t.Fatal("bad layout accepted")
	}
}

func TestBadBox(t *testing.T) {
	d := t.TempDir()
	for i, b := range []string{"launch = \"spin\"", "zoom = 3", "launch_time = -1", "media = \"tape\""} {
		n := fmt.Sprint("bad", i)
		os.MkdirAll(filepath.Join(d, n), 0o755)
		os.WriteFile(filepath.Join(d, n, "theme.toml"), []byte("[box]\n"+b+"\n"), 0o644)
		if _, err := Load(n, []string{d}); err == nil {
			t.Fatalf("%s accepted", b)
		}
	}
}

func TestPixelLaunch(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "pix"), 0o755)
	os.WriteFile(filepath.Join(d, "pix", "theme.toml"), []byte("[box]\nlaunch = \"pixel\"\n"), 0o644)
	if th, err := Load("pix", []string{d}); err != nil || th.Box.Launch != "pixel" {
		t.Fatalf("pixel launch: %v", err)
	}
}
