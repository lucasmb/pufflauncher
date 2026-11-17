package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/lucasmb/pufflauncher/internal/config"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

func TestFitShelf(t *testing.T) {
	th, err := theme.Load("retro-shelf", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	a := &app{th: th, w: 1280, h: 800, scale: 1, lib: &library.Library{}, system: library.ScummVM, opened: true}
	for _, c := range []struct {
		games int
		grow  bool
	}{{3, true}, {500, false}} {
		a.lib.Games = make([]library.Game, c.games)
		a.fitShelf()
		if grew := a.boxK > 1; grew != c.grow || a.boxK > 2 {
			t.Fatalf("%d games: boxK %v", c.games, a.boxK)
		}
		// the raised, zoomed box on the first row stays inside the view
		if top := a.gridTop() + a.headroom() - a.px(a.th.Shelf.Lift) - (a.th.Box.Zoom-1)*a.px(a.box().BoxH); top < a.gridTop()-a.px(4) {
			t.Fatalf("%d games: selected box top %v above view %v", c.games, top, a.gridTop())
		}
		if c.grow { // every game still on screen
			cols := a.computeCols()
			if rows := (c.games + cols - 1) / cols; float64(rows)*a.rowH() > a.gridBottom()-a.gridTop() {
				t.Fatalf("%d games overflow at boxK %v", c.games, a.boxK)
			}
		}
	}
}

// Full zoom puts three games on a row (or one row in the view, for tall narrow spines).
func TestZoom(t *testing.T) {
	for _, name := range []string{"default", "showcase", "retro-shelf"} {
		th, _ := theme.Load(name, nil, "")
		a := &app{th: th, w: 1280, h: 800, scale: 1, lib: &library.Library{Games: make([]library.Game, 500)},
			system: library.ScummVM, opened: true, cfg: &config.Config{Zoom: 1}}
		a.fitShelf()
		cols, fits := a.computeCols(), a.rowH() <= a.gridBottom()-a.gridTop()
		if a.boxK <= 1 || cols < 3 || !fits || (cols > 3 && name != "retro-shelf") {
			t.Fatalf("%s: boxK %v cols %d fits %v", name, a.boxK, cols, fits)
		}
		a.cfg.Zoom = -1 // the theme's own: none
		if a.fitShelf(); a.boxK != 1 {
			t.Fatalf("%s: boxK %v without zoom", name, a.boxK)
		}
	}
}

// The list layout keeps one column; zoom grows its rows (and text) up to 3×.
func TestListZoom(t *testing.T) {
	th, err := theme.Load("list", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	a := &app{th: th, w: 1280, h: 800, scale: 1, lib: &library.Library{Games: make([]library.Game, 50)},
		system: library.ScummVM, opened: true, cfg: &config.Config{Zoom: 0}}
	a.fitShelf()
	small := a.rowH()
	a.cfg.Zoom = 1
	a.fitShelf()
	if a.computeCols() != 1 || a.shelf() || a.boxK != 3 || a.rowH() != 3*small {
		t.Fatalf("cols %d shelf %v boxK %v rowH %v (was %v)", a.computeCols(), a.shelf(), a.boxK, a.rowH(), small)
	}
}

// Sideways spines (SNES) stand up with their left edge at the bottom; upright ones are kept.
func TestUpright(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 1)) // a 3×1 strip: red, green, blue
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	img.Set(2, 0, color.RGBA{0, 0, 255, 255})
	up := upright(img)
	if b := up.Bounds(); b.Dx() != 1 || b.Dy() != 3 {
		t.Fatalf("size %v", up.Bounds())
	}
	if r, _, _, _ := up.At(0, 2).RGBA(); r>>8 != 255 { // left end now at the bottom
		t.Fatal("not turned anticlockwise")
	}
	if tall := image.NewRGBA(image.Rect(0, 0, 1, 3)); upright(tall) != image.Image(tall) {
		t.Fatal("upright spine turned")
	}
}

// Shelves with decorations keep room for one, so fewer boxes fit on a shelf.
func TestDecorRoom(t *testing.T) {
	th, _ := theme.Load("retro-shelf", nil, "")
	a := &app{th: th, w: 1280, h: 800, scale: 1, boxK: 1, lib: &library.Library{}}
	bare := a.computeCols()
	a.th.Shelf.Decor = []string{"plant.png"}
	if with := a.computeCols(); with >= bare || a.decorW() <= 0 {
		t.Fatalf("cols %d with decor, %d without", with, bare)
	}
}

// The generated board is the same every time, and its top surface is lighter than its front edge.
func TestWoodImage(t *testing.T) {
	face, top := theme.Color{R: 100, G: 60, B: 30, A: 255}, theme.Color{R: 200, G: 140, B: 80, A: 255}
	a, b := woodImage(300, 30, 1, face, top), woodImage(300, 30, 1, face, top)
	if string(a.Pix) != string(b.Pix) {
		t.Fatal("not deterministic")
	}
	sum := func(y int) (n int) {
		for x := range 300 {
			n += int(a.RGBAAt(x, y).R)
		}
		return n
	}
	if sum(3) <= sum(20) || sum(20) <= sum(29) {
		t.Fatalf("rows not shaded top to bottom: %d %d %d", sum(3), sum(20), sum(29))
	}
}

func TestRegions(t *testing.T) {
	for name, want := range map[string]string{
		"ActRaiser (USA)":                   "us",
		"Alcahest (Japan)":                  "jp",
		"Super Mario World (USA, Europe)":   "us eu",
		"Tetris (World) (Rev 1)":            "un",
		"Indiana Jones (CD/DOS/English)":    "",
		"Zelda (E) [!]":                     "eu",
		"Day of the Tentacle":               "",
		"Wario Land (Japan, USA) (Japan) ":  "jp us",
		"Probotector (Germany) (En,De)":     "de",
		"Rayman (Europe) (En,Fr,De,Es,It)":  "eu",
		"Unreleased (Proto) (Unknown, USA)": "us",
	} {
		if got := strings.Join(regions(name), " "); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

// A pane size of 1 or less is a share of the window; a system with its own theme uses it.
func TestPaneShareAndSystemTheme(t *testing.T) {
	th := theme.Default()
	th.Pane.Size = 0.25
	a := &app{th: th, w: 1600, h: 900, scale: 1, cfg: &config.Config{Theme: "default", SystemThemes: map[string]string{"psx": "showcase"}}}
	if _, _, w, _, ok := a.sidePane(); !ok || w != 400 {
		t.Fatalf("pane width %v ok %v", w, ok)
	}
	if a.themeName() != "default" {
		t.Fatal(a.themeName())
	}
	if a.system = "psx"; a.themeName() != "showcase" {
		t.Fatal(a.themeName())
	}
}
