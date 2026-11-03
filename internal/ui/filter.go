package ui

import (
	"strings"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// filter returns indexes of games whose name or id contains every word of q.
func filter(games []library.Game, q string) []int {
	words := strings.Fields(strings.ToLower(q))
	var out []int
	for i, g := range games {
		hay := strings.ToLower(g.Name + " " + g.ID)
		ok := true
		for _, w := range words {
			if !strings.Contains(hay, w) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, i)
		}
	}
	return out
}

// move returns the selection after moving by (dx, dy) in a grid of n items with cols columns.
func move(sel, n, cols, dx, dy int) int {
	if n == 0 {
		return 0
	}
	s := sel + dx + dy*cols
	if s < 0 {
		if dy < 0 {
			return sel % cols // up from the first row: stay in column
		}
		return 0
	}
	if s >= n {
		if dy > 0 && sel/cols < (n-1)/cols {
			return n - 1 // down into a short last row
		}
		if dy > 0 {
			return sel
		}
		return n - 1
	}
	return s
}
