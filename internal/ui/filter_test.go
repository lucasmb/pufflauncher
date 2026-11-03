package ui

import (
	"reflect"
	"testing"

	"github.com/lucasmb/pufflauncher/internal/library"
)

func TestFilter(t *testing.T) {
	gs := []library.Game{{ID: "comi", Name: "The Curse of Monkey Island"}, {ID: "dig", Name: "The Dig"}, {ID: "monsters", Name: "Hollywood Monsters"}}
	if got := filter(gs, "monkey CURSE"); !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("got %v", got)
	}
	if got := filter(gs, ""); len(got) != 3 {
		t.Fatalf("empty query should match all, got %v", got)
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
