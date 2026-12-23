package ui

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

// The selected entry stays fully in view on every layout, and entries never overlap.
func TestSysItem(t *testing.T) {
	for _, layout := range theme.SysLayouts {
		th := theme.Default()
		th.Systems.Layout = layout
		th.Box.Zoom = 1.45 // the strip's middle entry grows: still in view, its neighbours pushed aside
		a := &app{th: th, w: 1280, h: 800, scale: 1}
		const n = 25
		top, bottom := a.sysArea()
		for a.sysSel = range n {
			a.sysPos = float64(a.sysSel) // the strip settled on it
			x, y, w, h := a.sysItem(a.sysSel, n)
			if x < 0 || x+w > float64(a.w) || y < top-1 || y+h > bottom+1 {
				t.Fatalf("%s: entry %d at %v,%v %vx%v outside %v..%v", layout, a.sysSel, x, y, w, h, top, bottom)
			}
			nx, ny, _, _ := a.sysItem(a.sysSel+1, n)
			if nx < x+w-0.5 && ny < y+h-0.5 {
				t.Fatalf("%s: entry %d overlaps the next", layout, a.sysSel)
			}
		}
	}
}

// On a short window the strip's grown middle entry still fits between the title and the description.
func TestSysStripShort(t *testing.T) {
	th := theme.Default()
	th.Systems.Layout, th.Systems.Show, th.Box.Zoom = "strip", []string{"image", "label", "description"}, 1.35
	th.Systems.ItemH = 260
	a := &app{th: th, w: 1280, h: 420, scale: 1}
	top, bottom := a.sysArea()
	if _, y, _, h := a.sysItem(0, 5); y < top-1 || y+h > bottom+1 {
		t.Fatalf("middle entry %v..%v outside %v..%v", y, y+h, top, bottom)
	}
}

func TestSysLabelOverride(t *testing.T) {
	th := theme.Default()
	th.Systems.Info = map[string]theme.SysInfo{"snes": {Label: "Super Famicom"}}
	a := &app{th: th, lib: &library.Library{}, present: []string{"snes", "nes"}}
	if ps := a.picks(); ps[0].label != "Super Famicom" || ps[1].label != "Nintendo Entertainment System" {
		t.Fatalf("labels: %+v", ps)
	}
	if inf := a.sysInfo("snes"); inf.Maker != "Nintendo" || inf.Year != 1990 {
		t.Fatalf("built-in info lost: %+v", inf)
	}
}

func TestStatusLine(t *testing.T) {
	a := &app{status: "Sorted by name"}
	if got := a.statusLine("help"); got != "Sorted by name" {
		t.Fatalf("fresh message hidden: %q", got)
	}
	a.statusAt = a.statusAt.Add(-statusTime - 1)
	if got := a.statusLine("help"); got != "help" {
		t.Fatalf("old message stuck: %q", got)
	}
	a.busy.Store(true) // a scan or game is running: its message stays
	if got := a.statusLine("help"); got != "Sorted by name" {
		t.Fatalf("running message hidden: %q", got)
	}
}

// Systems are listed by the name shown, custom ones among the rest, whatever case they use.
func TestSortPresent(t *testing.T) {
	a := &app{th: theme.Default(), present: []string{"steam", "snes", "nes", "n64"}}
	a.sortPresent()
	want := []string{"n64", "nes", "snes", "steam"} // Nintendo 64, Nintendo Entertainment System, Super Nintendo, Valve Steam
	if !slices.Equal(a.present, want) {
		t.Fatalf("order %v, want %v", a.present, want)
	}
}

// A logo's uneven clear margins are cut off, so it is centred by what shows; an empty picture is left whole.
func TestTrimClear(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 60, 30))
	if got := trimClear(m).Bounds(); got != m.Bounds() {
		t.Fatalf("empty: %v", got)
	}
	m.Set(5, 20, color.White)
	m.Set(40, 28, color.White)
	if got := trimClear(m).Bounds(); got != image.Rect(5, 20, 41, 29) {
		t.Fatalf("trimmed to %v", got)
	}
}

// Dark logos get lighter on a dark theme; a red one, a white-on-black plate and a light theme stay as they are.
func TestLiftDark(t *testing.T) {
	th := theme.Default()
	logo := func(cs ...color.RGBA) *image.RGBA {
		m := image.NewRGBA(image.Rect(0, 0, len(cs), 1))
		for x, c := range cs {
			m.SetRGBA(x, 0, c)
		}
		return m
	}
	blk, red, wht := color.RGBA{0, 0, 0, 255}, color.RGBA{0xe6, 0, 0x12, 255}, color.RGBA{255, 255, 255, 255}
	m := logo(blk, red)
	liftDark(m, th.Text, th.Bg)
	if got := m.RGBAAt(0, 0); got.R < 128 || got.A != 255 {
		t.Errorf("black on a dark theme: %v, want lighter", got)
	}
	if got := m.RGBAAt(1, 0); got != red {
		t.Errorf("red: %v, want it kept", got)
	}
	m = logo(blk, blk, wht)
	if liftDark(m, th.Text, th.Bg); m.RGBAAt(0, 0) != blk {
		t.Errorf("plate under white letters: %v, want it kept", m.RGBAAt(0, 0))
	}
	m = logo(blk)
	if liftDark(m, th.Text, theme.Color{R: 240, G: 240, B: 240, A: 255}); m.RGBAAt(0, 0) != blk {
		t.Errorf("light theme: %v, want it kept", m.RGBAAt(0, 0))
	}
}

// The resume question's arrows pick by direction: right or down is Start over, left or up Continue.
func TestAskArrows(t *testing.T) {
	a := &app{ask: &resumeAsk{yes: true}}
	for _, c := range []struct {
		in  nav
		yes bool
	}{{nav{right: true}, false}, {nav{right: true}, false}, {nav{up: true}, true}, {nav{down: true}, false}, {nav{left: true}, true}} {
		if a.updateAsk(c.in); a.ask.yes != c.yes {
			t.Fatalf("%+v: yes = %v", c.in, a.ask.yes)
		}
	}
}
