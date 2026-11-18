package ui

import (
	"image"
	"image/color"
	"math"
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

// On a landscape phone (2400×1080 at 2.75×) the theme's boxes don't fit a row: zoom still
// changes their size, and every size fits a row in the view with three or more to it.
func TestZoomSmallScreen(t *testing.T) {
	for _, name := range []string{"default", "showcase", "retro-shelf"} {
		for _, sys := range []string{library.ScummVM, library.SNES, "psx"} { // portrait, landscape and square boxes
			th, _ := theme.Load(name, nil, "")
			prev := 0.0
			for _, z := range []float64{0, 0.5, 1} {
				a := &app{th: th, w: 2400, h: 1080, scale: 2.75, lib: &library.Library{Games: make([]library.Game, 30)},
					system: sys, opened: true, cfg: &config.Config{Zoom: z}}
				a.fitShelf()
				if a.boxK <= prev || a.rowH() > a.gridBottom()-a.gridTop() || a.colsWith(a.openExtra()) < 3 {
					t.Fatalf("%s %s zoom %v: boxK %v (was %v) cols %d rowH %v", name, sys, z, a.boxK, prev, a.computeCols(), a.rowH())
				}
				prev = a.boxK
			}
		}
	}
}

// SNES boxes are the theme's box on its side and PlayStation's square, all about the same size.
func TestBoxShapes(t *testing.T) {
	th, _ := theme.Load("showcase", nil, "")
	at := func(sys string) theme.Shelf { return (&app{th: th, boxK: 1, system: sys}).box() }
	p, l, q := at(library.ScummVM), at(library.SNES), at("psx")
	if l.BoxW != p.BoxH || l.BoxH != p.BoxW || math.Abs(q.BoxW*q.BoxH-p.BoxW*p.BoxH) > 1e-6 || q.BoxW != q.BoxH {
		t.Errorf("portrait %vx%v, landscape %vx%v, square %vx%v", p.BoxW, p.BoxH, l.BoxW, l.BoxH, q.BoxW, q.BoxH)
	}
}

// A row widened by an open box slides back only as far as it overflows, keeping the open box in view.
func TestRowShift(t *testing.T) {
	for _, c := range []struct{ end, ox0, ox1, want float64 }{
		{900, 100, 300, 0},      // still fits: stays put
		{1100, 800, 1000, -100}, // overflows by 100: slides back 100
		{1100, 100, 300, -100},  // open box at the left: the right end still comes back
		{1300, 900, 1300, -300}, // open box at the right end: it comes fully into view
		{1400, 20, 1200, -20},   // wider than the shelf: the open box's left edge wins
	} {
		if got := rowShift(0, 1000, c.end, c.ox0, c.ox1); got != c.want {
			t.Errorf("end %v box %v-%v: shift %v, want %v", c.end, c.ox0, c.ox1, got, c.want)
		}
	}
}

// A portrait cover on a landscape shelf (a Super Famicom box among SNES ones) takes only its
// own width, at the shelf's height; a wide one keeps the slot's width.
func TestFitShape(t *testing.T) {
	if w, h := fitShape(0.7, 226, 160); math.Abs(w-112) > 1e-9 || h != 160 {
		t.Errorf("portrait: %vx%v", w, h)
	}
	if w, h := fitShape(2, 226, 160); w != 226 || h != 113 {
		t.Errorf("landscape: %vx%v", w, h)
	}
}

// An open box starts in its cover's shape, eases to a new one when other art arrives, and
// forgets it once closed; the drawn scroll eases after the target.
func TestEasedShapeAndScroll(t *testing.T) {
	a := &app{lib: &library.Library{Games: []library.Game{{ID: "sfc"}, {ID: "next"}}}, shown: []int{0, 1}}
	if r := a.coverAspect(0, 1.4); r != 1.4 {
		t.Fatalf("first shape %v, want its own", r)
	}
	a.coverAspect(0, 0.7) // the real, portrait art came in
	a.scroll = 200
	a.animate()
	if r := a.openAsp[0][0]; r >= 1.4 || r <= 0.7 {
		t.Fatalf("one tick in: shape %v, want between", r)
	}
	if a.scrollY <= 0 || a.scrollY >= 200 {
		t.Fatalf("one tick in: scroll %v, want between", a.scrollY)
	}
	for range 100 {
		a.animate()
	}
	if r := a.openAsp[0][0]; math.Abs(r-0.7) > 0.01 || a.scrollY != 200 {
		t.Fatalf("settled: shape %v, scroll %v", r, a.scrollY)
	}
	a.sel = 1 // the next game is selected: the box closes
	for range 100 {
		a.animate()
	}
	if _, ok := a.openAsp[0]; ok || a.open[0] != 0 {
		t.Fatalf("closed box kept its shape: %v %v", a.openAsp, a.open)
	}
}
