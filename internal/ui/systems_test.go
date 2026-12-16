package ui

import (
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
