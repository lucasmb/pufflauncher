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
	for _, name := range []string{"grid", "showcase", "retro-shelf"} {
		th, _ := theme.Load(name, nil, "")
		if name == "grid" { // no built-in is a grid any more: the default theme laid out as one
			th, _ = theme.Load("default", nil, "")
			th.Layout = theme.Grid
		}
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

// Boxes grown to fill the shelves still fit once the sort groups' dividers stand on them too
// (narrow spines grow; showcase's bigger boxes leave no room to).
func TestFitShelfDividers(t *testing.T) {
	for _, name := range []string{"showcase", "retro-shelf"} {
		th, _ := theme.Load(name, nil, "")
		th.Pane.Size = 0.33 // the room this was sized for, not the theme's current pane
		var games []library.Game
		for i := range 8 { // a divider before every game
			n := string(rune('A'+i)) + "x"
			games = append(games, library.Game{ID: n, Name: n, System: "snes"})
		}
		a := &app{th: th, w: 1280, h: 800, scale: 1, lib: &library.Library{Games: games}, system: "snes", opened: true, cfg: &config.Config{Zoom: -1}}
		a.mu.Lock() // as Update holds it: refilter starts the info reader, which takes it
		a.refilter()
		a.mu.Unlock()
		a.fitShelf()
		a.cols = a.computeCols()
		rows := (a.nSlots() + a.cols - 1) / a.cols
		if fits := float64(rows)*a.rowH() <= a.gridBottom()-a.gridTop(); a.boxK > 1 && !fits || name == "retro-shelf" && a.boxK <= 1 || a.nSlots() != 16 {
			t.Fatalf("%s: boxK %v, %d places in %d rows of %v, view %v", name, a.boxK, a.nSlots(), rows, a.rowH(), a.gridBottom()-a.gridTop())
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
	// Text size is apart from zoom: bigger text keeps the rows (pictures) until the name needs more room.
	a.thBase, a.cfg.Zoom, a.cfg.TextSize = th, 0, 1.4
	a.scaleText()
	a.fitShelf()
	if a.th.FontSize != th.FontSize*1.4 || a.rowH() != small {
		t.Fatalf("text 1.4: font %v rowH %v (was %v)", a.th.FontSize, a.rowH(), small)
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
	if a.th.Pane.Size = 0.45; !func() bool { _, _, w, _, ok := a.sidePane(); return ok && w == 720 }() { // past the old 40% limit
		t.Fatal("no 45% pane")
	}
	a.th.Pane.Size = 0.25
	if a.themeName() != "default" {
		t.Fatal(a.themeName())
	}
	if a.system = "psx"; a.themeName() != "showcase" {
		t.Fatal(a.themeName())
	}
}

// On a landscape phone (2400×1080 at 2.75×) the theme's boxes don't fit a row: at zoom 0 they
// take the biggest size that fits one in the view, three or more to it, with the room around them
// shrunk alike; zoom grows them from there towards two to a row.
func TestZoomSmallScreen(t *testing.T) {
	for _, name := range []string{"grid", "showcase", "retro-shelf"} {
		for _, sys := range []string{library.ScummVM, library.SNES, "psx"} { // portrait, landscape and square boxes
			th, _ := theme.Load(name, nil, "")
			if name == "grid" {
				th, _ = theme.Load("default", nil, "")
				th.Layout = theme.Grid
			}
			prev := 0.0
			for _, z := range []float64{0, 0.5, 1} {
				a := &app{th: th, w: 2400, h: 1080, scale: 2.75, lib: &library.Library{Games: make([]library.Game, 30)},
					system: sys, opened: true, cfg: &config.Config{Zoom: z}}
				a.fitShelf()
				minCols := 2
				if z == 0 {
					minCols = 3
				}
				if a.boxK < prev || z == 0 && a.boxK >= 1 || a.rowH() > a.gridBottom()-a.gridTop() ||
					a.colsWith(a.openExtra()) < minCols || a.box().RowGap != th.Shelf.RowGap*min(a.boxK, 1) { // the room between shelves shrinks with the boxes
					t.Fatalf("%s %s zoom %v: boxK %v (was %v) cols %d rowH %v", name, sys, z, a.boxK, prev, a.computeCols(), a.rowH())
				}
				prev = a.boxK
			}
		}
	}
}

// On a landscape phone whose 45% pane leaves room for fewer than three boxes, zoom still grows them.
func TestZoomPhone(t *testing.T) {
	th, _ := theme.Load("showcase", nil, "")
	k := func(z float64) float64 {
		a := &app{th: th, w: 921, h: 518, scale: 1.08, lib: &library.Library{Games: make([]library.Game, 500)},
			system: library.SNES, opened: true, cfg: &config.Config{Zoom: z}}
		a.fitShelf()
		return a.boxK
	}
	if k0, k1 := k(0), k(1); k1 <= k0 {
		t.Fatalf("boxK %v at zoom 0, %v at zoom 1", k0, k1)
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

// A long title waits, glides to its end, waits there and starts over; one that fits stays put.
func TestMarquee(t *testing.T) {
	for _, c := range []struct{ t, want float64 }{{0, 0}, {1, 0}, {3, 50}, {5, 100}, {5.9, 100}, {6.5, 0}} {
		if got := marquee(100, 50, 2, c.t); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("t %v: %v, want %v", c.t, got, c.want)
		}
	}
	if marquee(0, 50, 2, 3) != 0 {
		t.Error("text that fits moved")
	}
}

// A landscape box's wrap lies on its side (SNES, 1090×680: a portrait front) and is not used
// for its landscape cover; an upright one is, portrait or landscape.
func TestTexUpright(t *testing.T) {
	if texUpright(image.Rect(0, 0, 1090, 680), 1.4) || !texUpright(image.Rect(0, 0, 1090, 680), 0.7) ||
		!texUpright(image.Rect(0, 0, 2400, 600), 1.4) {
		t.Fatal("wrong orientation")
	}
}
