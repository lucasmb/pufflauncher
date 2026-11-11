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

// flat reports whether system sys lists all its games in one library, whatever folder they
// are in: DOS and ScummVM games are folders themselves, found by their DOSBox config or
// ScummVM target, so their folders are not browsed. Consoles show folders as entries.
func flat(sys string) bool { return sys == library.DOS || sys == library.ScummVM }

// inGroup reports whether g belongs in the library of sys's folder group.
func inGroup(g library.Game, sys, group string) bool {
	return g.Sys() == sys && (g.Group == group || flat(sys)) && !g.Missing
}

// matches reports whether hay contains every word of q, ignoring case.
func matches(hay, q string) bool {
	hay = strings.ToLower(hay)
	for _, w := range strings.Fields(strings.ToLower(q)) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// fromFolder marks the entries that stand for a console's subfolder (see folders).
const fromFolder library.Source = "folder"

func isFolder(g library.Game) bool { return g.Source == fromFolder }

// folders are the subfolders of console sys's library, as entries opening them, by name.
func folders(games []library.Game, sys string) []library.Game {
	var out []library.Game
	for _, g := range games {
		if g.Sys() == sys && g.Group != "" && !g.Missing && !slices.ContainsFunc(out, func(f library.Game) bool { return f.Group == g.Group }) {
			out = append(out, library.Game{ID: "folder:" + sys + "/" + g.Group, Name: g.Group, System: sys, Group: g.Group, Source: fromFolder})
		}
	}
	slices.SortFunc(out, func(a, b library.Game) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// filter returns indexes of the games of system sys's group whose name or id contains
// every word of q, in the order sort names. games are already sorted by name. Missing
// games (not found by the last scan) are left out.
func filter(games []library.Game, q, sys, group, sort string) []int {
	var out []int
	for i, g := range games {
		if inGroup(g, sys, group) && matches(g.Name+" "+g.ID, q) {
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
