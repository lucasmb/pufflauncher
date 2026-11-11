package ui

import (
	"testing"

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
