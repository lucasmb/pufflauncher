package ui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
)

// sorts are the library orders F6 cycles through, with their labels. Favorites always come first.
var sorts = []string{"", "year", "rating", "genre", "recent"}
var sortNames = map[string]string{"": "name", "year": "year released", "rating": "rating", "genre": "genre", "recent": "recently played"}

// needsInfo reports whether sort orders games by their scraped info.
func needsInfo(sort string) bool { return sort == "year" || sort == "rating" || sort == "genre" }

// score is g's rating out of 20: the player's own stars when set, else the scraped score; -1 if neither.
func score(g library.Game, in scrape.Info) float64 {
	if g.Stars > 0 {
		return g.Stars * 4
	}
	if s, err := strconv.ParseFloat(in.Score, 64); err == nil {
		return s
	}
	return -1
}

// firstGenre is the first of a game's genres ("Adventure / Point and Click, Puzzle" → "adventure").
func firstGenre(in scrape.Info) string {
	g, _, _ := strings.Cut(in.Genre, ",")
	g, _, _ = strings.Cut(g, "/")
	return strings.ToLower(strings.TrimSpace(g))
}

// flat reports whether system sys lists all its games in one library, whatever folder they
// are in: DOS and ScummVM games are folders themselves, found by their DOSBox config or
// ScummVM target, so their folders are not browsed. Consoles show folders as entries.
func flat(sys string) bool { return sys == library.DOS || sys == library.ScummVM || sys == favSys }

// favSys is the systems page's Favorites entry: every system's favorite games in one library.
const favSys = "favorites"

// inGroup reports whether g belongs in the library of sys's folder group.
func inGroup(g library.Game, sys, group string) bool {
	if sys == favSys {
		return g.Favorite && !g.Missing
	}
	return g.Sys() == sys && (g.Group == group || flat(sys)) && !g.Missing
}

// matches reports whether hay contains every word of q, ignoring case.
func matches(hay, q string) bool {
	hay = strings.ToLower(hay)
	for w := range strings.FieldsSeq(strings.ToLower(q)) {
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
// every word of q, favorites first, then in the order sort names; info is a game's scraped
// info for the sorts that need it (games without it go last). games are already sorted by
// name. Missing games (not found by the last scan) are left out.
func filter(games []library.Game, q, sys, group, sort string, info func(library.Game) scrape.Info) []int {
	var out []int
	for i, g := range games {
		if inGroup(g, sys, group) && matches(g.Name+" "+g.ID, q) {
			out = append(out, i)
		}
	}
	// last puts games missing a key (empty) after the rest, keeping name order among them
	last := func(a, b string, c int) int { return cmp.Or(cmp.Compare(boolInt(a == ""), boolInt(b == "")), c) }
	// by the name shown (the scraped title, which the file name often differs from): the name
	// order, and within every other order's groups
	slices.SortStableFunc(out, func(i, j int) int {
		return cmp.Compare(strings.ToLower(shownName(games[i], info(games[i]))), strings.ToLower(shownName(games[j], info(games[j]))))
	})
	switch sort {
	case "year":
		slices.SortStableFunc(out, func(i, j int) int {
			a, b := info(games[i]).Year, info(games[j]).Year
			return last(a, b, cmp.Compare(a, b))
		})
	case "rating": // best first
		slices.SortStableFunc(out, func(i, j int) int {
			return cmp.Compare(score(games[j], info(games[j])), score(games[i], info(games[i])))
		})
	case "genre":
		slices.SortStableFunc(out, func(i, j int) int {
			a, b := firstGenre(info(games[i])), firstGenre(info(games[j]))
			return last(a, b, cmp.Compare(a, b))
		})
	case "recent":
		slices.SortStableFunc(out, func(i, j int) int { return cmp.Compare(games[j].LastPlayed, games[i].LastPlayed) })
	}
	slices.SortStableFunc(out, func(i, j int) int { return cmp.Compare(boolInt(games[j].Favorite), boolInt(games[i].Favorite)) })
	return out
}

// sortKey is the group g falls in under sort, shown where a group starts: the first letter
// of its name ("#" for digits and symbols), its year, its stars, its genre or when it was last
// played. Favorites and folders, which come first whatever the order, are groups of their own.
func sortKey(g library.Game, in scrape.Info, sort string, now time.Time) string {
	switch {
	case isFolder(g):
		return "Folders"
	case g.Favorite:
		return "Favorites"
	}
	switch sort {
	case "":
		if r, _ := utf8.DecodeRuneInString(shownName(g, in)); unicode.IsLetter(r) {
			return string(unicode.ToUpper(r))
		}
		return "#"
	case "year":
		if len(in.Year) >= 4 {
			return in.Year[:4]
		}
		return cmp.Or(in.Year, "Year unknown")
	case "rating":
		s := score(g, in)
		if s < 0 {
			return "Unrated"
		}
		n := int(s/4 + 0.5) // out of 5, as the pane's stars
		if n == 1 {
			return "1 star"
		}
		return strconv.Itoa(n) + " stars"
	case "genre":
		if f := firstGenre(in); f != "" {
			return strings.ToUpper(f[:1]) + f[1:]
		}
		return "No genre"
	case "recent":
		switch d := now.Sub(time.Unix(g.LastPlayed, 0)); {
		case g.LastPlayed == 0:
			return "Never played"
		case d < 24*time.Hour:
			return "Today"
		case d < 7*24*time.Hour:
			return "This week"
		case d < 31*24*time.Hour:
			return "This month"
		}
		return "Earlier"
	}
	return ""
}

// shownName is the name a game is listed under: its scraped title, else its own (as app.title).
func shownName(g library.Game, in scrape.Info) string { return cmp.Or(in.Name, g.Name) }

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
