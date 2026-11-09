package ui

import (
	"reflect"
	"testing"

	"github.com/lucasmb/pufflauncher/internal/library"
)

func TestFilter(t *testing.T) {
	gs := []library.Game{{ID: "comi", Name: "The Curse of Monkey Island"}, {ID: "dig", Name: "The Dig", LastPlayed: 5},
		{ID: "monsters", Name: "Hollywood Monsters", Favorite: true, LastPlayed: 9}, {ID: "mario", Name: "Mario", System: library.SNES},
		{ID: "mario-es", Name: "Mario (ES)", System: library.SNES, Group: "translations"}, {ID: "gone", Name: "Gone", Missing: true}}
	if got := filter(gs, "monkey CURSE", library.ScummVM, "", ""); !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("got %v", got)
	}
	if got := filter(gs, "", library.ScummVM, "", ""); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatalf("empty query should match the system's games, got %v", got)
	}
	if got := filter(gs, "", library.SNES, "", ""); !reflect.DeepEqual(got, []int{3}) {
		t.Fatalf("snes: got %v", got)
	}
	if got := filter(gs, "", library.SNES, "translations", ""); !reflect.DeepEqual(got, []int{4}) {
		t.Fatalf("snes translations: got %v", got)
	}
	if got := filter(gs, "", library.ScummVM, "", "favorites"); !reflect.DeepEqual(got, []int{2, 0, 1}) {
		t.Fatalf("favorites first: got %v", got)
	}
	if got := filter(gs, "", library.ScummVM, "", "recent"); !reflect.DeepEqual(got, []int{2, 1, 0}) {
		t.Fatalf("recent first: got %v", got)
	}
}

func TestMove(t *testing.T) {
	// 7 items, 3 cols:  0 1 2 / 3 4 5 / 6
	cases := []struct{ sel, dx, dy, want int }{
		{4, 1, 0, 5}, {0, -1, 0, 0}, {1, 0, -1, 1}, {4, 0, 1, 6}, {5, 0, 1, 6}, {6, 0, 1, 6}, {6, 1, 0, 6}, {3, 0, -1, 0},
	}
	for _, c := range cases {
		if got := move(c.sel, 7, 3, c.dx, c.dy); got != c.want {
			t.Errorf("move(%d,%d,%d) = %d, want %d", c.sel, c.dx, c.dy, got, c.want)
		}
	}
}
