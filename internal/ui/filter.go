package ui

import (
	"cmp"
	"slices"
	"strings"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// sorts are the library orders F6 cycles through, with their labels.
var sorts = []string{"", "favorites", "recent"}
var sortNames = map[string]string{"": "name", "favorites": "favorites first", "recent": "recently played"}

// filter returns indexes of the games of system sys's group whose name or id contains
// every word of q, in the order sort names. games are already sorted by name. Missing
// games (not found by the last scan) are left out.
func filter(games []library.Game, q, sys, group, sort string) []int {
	words := strings.Fields(strings.ToLower(q))
	var out []int
	for i, g := range games {
		if g.Sys() != sys || g.Group != group || g.Missing {
			continue
		}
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
	switch sort {
	case "favorites":
		slices.SortStableFunc(out, func(i, j int) int {
			return cmp.Compare(boolInt(games[j].Favorite), boolInt(games[i].Favorite))
		})
	case "recent":
		slices.SortStableFunc(out, func(i, j int) int { return cmp.Compare(games[j].LastPlayed, games[i].LastPlayed) })
	}
	return out
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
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
