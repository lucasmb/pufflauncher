package ui

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lucasmb/pufflauncher/internal/config"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

func TestFilter(t *testing.T) {
	gs := []library.Game{{ID: "comi", Name: "The Curse of Monkey Island"}, {ID: "dig", Name: "The Dig", LastPlayed: 5},
		{ID: "monsters", Name: "Hollywood Monsters", Favorite: true, LastPlayed: 9}, {ID: "mario", Name: "Mario", System: library.SNES},
		{ID: "mario-es", Name: "Mario (ES)", System: library.SNES, Group: "translations"}, {ID: "gone", Name: "Gone", Missing: true}}
	if got := filter(gs, "monkey CURSE", library.ScummVM, "", "", noInfo); !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("got %v", got)
	}
	if got := filter(gs, "", library.ScummVM, "", "", noInfo); !reflect.DeepEqual(got, []int{2, 0, 1}) {
		t.Fatalf("empty query should match the system's games, favorites first, got %v", got)
	}
	if got := filter(gs, "", library.SNES, "", "", noInfo); !reflect.DeepEqual(got, []int{3}) {
		t.Fatalf("snes: got %v", got)
	}
	if got := filter(gs, "", library.SNES, "translations", "", noInfo); !reflect.DeepEqual(got, []int{4}) {
		t.Fatalf("snes translations: got %v", got)
	}
	// year, your stars over the scraped score, genre; games without info last; favorites still first
	infos := map[string]scrape.Info{"comi": {Year: "1997", Score: "17", Genre: "Adventure / Point and Click"}, "dig": {Year: "1995", Genre: "Action"}}
	info := func(g library.Game) scrape.Info { return infos[g.ID] }
	gs[1].Stars = 5 // 20 out of 20
	for sort, want := range map[string][]int{"year": {2, 1, 0}, "rating": {2, 1, 0}, "genre": {2, 1, 0}} {
		if got := filter(gs, "", library.ScummVM, "", sort, info); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", sort, got, want)
		}
	}
	gs[2].Favorite = false
	for sort, want := range map[string][]int{"year": {1, 0, 2}, "rating": {1, 0, 2}, "genre": {1, 0, 2}} {
		if got := filter(gs, "", library.ScummVM, "", sort, info); !reflect.DeepEqual(got, want) {
			t.Errorf("%s, no favorite: got %v, want %v", sort, got, want)
		}
	}
	gs[2].Favorite = true
	if got := filter(gs, "", library.ScummVM, "", "recent", noInfo); !reflect.DeepEqual(got, []int{2, 1, 0}) {
		t.Fatalf("recent first: got %v", got)
	}
}

func noInfo(library.Game) scrape.Info { return scrape.Info{} }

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

// A console lists its subfolders first, as entries that open them; back returns onto the
// folder. DOS lists the games of every folder.
func TestFolders(t *testing.T) {
	games := []library.Game{
		{ID: "a", Name: "Aladdin", System: "snes"},
		{ID: "b", Name: "Bomberman", System: "snes", Group: "hacks"},
		{ID: "c", Name: "Chrono", System: "snes", Group: "translations"},
		{ID: "d", Name: "Doom", System: library.DOS, Group: "shareware"},
	}
	a := &app{cfg: &config.Config{}, lib: &library.Library{Games: games}, system: "snes", opened: true, scale: 1, w: 1280, h: 800, th: theme.Default(), cols: 1, infos: infosRead(games)}
	a.refilter()
	var names []string
	for _, gi := range a.shown {
		names = append(names, a.gameAt(gi).Name)
	}
	if !slices.Equal(names, []string{"hacks", "translations", "Aladdin"}) || !isFolder(a.gameAt(a.shown[1])) || a.shownGames() != 1 || a.libTotal() != 1 {
		t.Fatalf("snes library: %v", names)
	}
	a.sel = 1
	a.launch() // on a folder: opens it
	if a.group != "translations" || len(a.shown) != 1 || a.gameAt(a.shown[0]).Name != "Chrono" {
		t.Fatalf("opened %q: %v", a.group, a.shown)
	}
	a.leaveLibrary()
	if a.group != "" || !a.opened || a.sel != 1 {
		t.Fatalf("back: group %q opened %v sel %d", a.group, a.opened, a.sel)
	}
	a.leaveLibrary()
	if a.opened || a.system != "" {
		t.Fatal("back from a library goes to the systems page")
	}
	a.system, a.opened = library.DOS, true
	a.refilter()
	if len(a.shown) != 1 || a.gameAt(a.shown[0]).Name != "Doom" {
		t.Fatalf("dos: %v", a.shown)
	}
}

// F9 steps half a star at a time, 0 → 0.5 → … → 5 → 0.
func TestNextRating(t *testing.T) {
	s, got := 0.0, []float64{}
	for range 11 {
		s = nextRating(s)
		got = append(got, s)
	}
	if want := []float64{0.5, 1, 1.5, 2, 2.5, 3, 3.5, 4, 4.5, 5, 0}; !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
	if nextRating(3) != 3.5 { // whole stars saved by older versions carry on
		t.Fatal("from 3")
	}
}

// Under every order each group is one run, so a group's tag shows once, where it starts.
func TestSortKeysContiguous(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	names := []string{"Zelda", "aladdin", "Axelay", "1942", "007 Racing", "Écran", "Bomberman", "batman", "[BIOS] x", "Chrono"}
	years := []string{"1993", "", "1991-04-01", "1984", "2000", "1993-12", "", "1990", "", "1995"}
	scores := []string{"16", "", "12.5", "9", "", "17", "3", "15", "", "19"}
	genres := []string{"Action / RPG", "Platform", "Shooter", "", "Shooter, Racing", "action", "Puzzle", "Platform", "", "RPG"}
	var gs []library.Game
	infos := map[string]scrape.Info{}
	for i, n := range names {
		id := strconv.Itoa(i)
		gs = append(gs, library.Game{ID: id, Name: n, Favorite: i == 4 || i == 7, Stars: float64(i%3) * 2, LastPlayed: now.Unix() - int64(i*i*i)*3600})
		infos[id] = scrape.Info{Year: years[i], Score: scores[i], Genre: genres[i]}
	}
	gs[2].LastPlayed = 0
	slices.SortFunc(gs, func(a, b library.Game) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	info := func(g library.Game) scrape.Info { return infos[g.ID] }
	for _, sort := range sorts {
		var keys []string
		for _, i := range filter(gs, "", library.ScummVM, "", sort, info) {
			k := sortKey(gs[i], info(gs[i]), sort, now)
			if n := len(keys); n > 0 && keys[n-1] != k && slices.Contains(keys, k) {
				t.Errorf("sort %q: group %q starts twice: %v then %q", sort, k, keys, k)
			}
			keys = append(keys, k)
		}
		if keys[0] != "Favorites" || slices.Contains(keys, "") {
			t.Errorf("sort %q: %v", sort, keys)
		}
	}
	if k := sortKey(library.Game{Name: "1942"}, scrape.Info{}, "", now); k != "#" {
		t.Errorf("digits: %q", k)
	}
}

// Sorted by name on a shelf, a divider stands before each letter, and up/down stay in column.
func TestDividerSlots(t *testing.T) {
	var games []library.Game
	for _, n := range []string{"Aa", "Ab", "Ac", "Ba", "Bb", "Ca (Japan)"} {
		games = append(games, library.Game{ID: n, Name: n, System: "snes"})
	}
	th := theme.Default()
	th.Layout = theme.Spines
	a := &app{cfg: &config.Config{}, lib: &library.Library{Games: games}, system: "snes", opened: true, scale: 1, w: 1280, h: 800, th: th, cols: 4, infos: infosRead(games)}
	a.refilter()
	// places, 4 to a row:  |A Aa Ab Ac / |B Ba Bb |C / Ca
	if !slices.Equal(a.slotOf, []int{1, 2, 3, 5, 6, 8}) || a.nSlots() != 9 || a.firstAt(4) != 3 || !a.tall {
		t.Fatalf("slots %v n %d tall %v", a.slotOf, a.nSlots(), a.tall)
	}
	for _, c := range []struct{ sel, dy, want int }{{0, 1, 3}, {2, 1, 4}, {3, -1, 0}, {4, 1, 5}, {5, -1, 3}, {5, 1, 5}, {1, -1, 1}} {
		if a.sel = c.sel; a.moveSel(0, c.dy) != c.want {
			t.Errorf("from %d by %d: %d, want %d", c.sel, c.dy, a.moveSel(0, c.dy), c.want)
		}
	}
	a.th.Layout = theme.Grid
	if !a.dividers() || a.nSlots() != 9 {
		t.Fatal("a grid stands dividers too")
	}
	for _, l := range []string{theme.Rows, theme.Carousel} { // no dividers: places are indexes
		if a.th.Layout = l; a.dividers() || a.slot(5) != 5 || a.nSlots() != 6 {
			t.Fatalf("%s has no dividers", l)
		}
	}
}

// The name order is the order of the names shown: scraped titles, not file names; a group's
// letter is its title's. Favorites gathers every system's favorites.
func TestSortByTitle(t *testing.T) {
	gs := []library.Game{{ID: "a", Name: "aaa (USA)", System: library.SNES}, {ID: "b", Name: "bbb (USA)", System: library.SNES},
		{ID: "c", Name: "Zelda", System: library.SNES, Favorite: true}, {ID: "d", Name: "Doom", System: library.DOS, Favorite: true}}
	titles := map[string]string{"a": "Zombies", "b": "Aladdin"}
	info := func(g library.Game) scrape.Info { return scrape.Info{Name: titles[g.ID]} }
	if got := filter(gs, "", library.SNES, "", "", info); !reflect.DeepEqual(got, []int{2, 1, 0}) {
		t.Fatalf("by title: %v", got)
	}
	if k := sortKey(gs[0], info(gs[0]), "", time.Now()); k != "Z" {
		t.Fatalf("group of %q: %q", titles["a"], k)
	}
	years := map[string]string{"a": "1993", "b": "1993"}
	yinfo := func(g library.Game) scrape.Info { return scrape.Info{Name: titles[g.ID], Year: years[g.ID]} }
	if got := filter(gs, "", library.SNES, "", "year", yinfo); !reflect.DeepEqual(got, []int{2, 1, 0}) {
		t.Fatalf("same year, by title: %v", got)
	}
	// a library opened before its titles were read: by file name, on its first entry ("aaa (USA)");
	// once they are in, it is still on its first entry, now Aladdin, not following aaa to Zombies
	plain := slices.Clone(gs)
	plain[2].Favorite = false
	a0 := &app{lib: &library.Library{Games: plain}, system: library.SNES, opened: true, th: theme.Default(), w: 1280, h: 800, scale: 1, cols: 1, boxK: 1,
		infos: map[string]*gameInfo{"a": {}, "b": {}, "c": {}}}
	a0.refilter()
	for id, n := range titles {
		a0.infos[id] = &gameInfo{info: scrape.Info{Name: n}}
	}
	if a0.infosIn(); a0.sel != 0 || a0.gameAt(a0.shown[0]).ID != "b" {
		t.Fatalf("after titles came in: sel %d on %v", a0.sel, a0.gameAt(a0.shown[a0.sel]).ID)
	}
	if got := filter(gs, "", favSys, "", "", info); !reflect.DeepEqual(got, []int{3, 2}) {
		t.Fatalf("favorites: %v", got)
	}
	a := &app{th: theme.Default(), lib: &library.Library{Games: gs}, present: []string{library.SNES}}
	if ps := a.picks(); len(ps) != 2 || ps[0].system != favSys || ps[0].count != 2 {
		t.Fatalf("systems page: %+v", ps)
	}
}

// A drawer pane is away until opened, then slides in over the games, which keep the window.
func TestDrawer(t *testing.T) {
	th := theme.Default()
	th.Pane.Drawer = true
	a := &app{th: th, w: 1280, h: 800, scale: 1, opened: true, cfg: &config.Config{}}
	if _, _, _, _, ok := a.paneRect(); ok {
		t.Fatal("drawer shown before it was opened")
	}
	a.drawer = true
	for range 60 {
		a.animate()
	}
	x, _, w, _, ok := a.paneRect()
	if x0, x1 := a.content(); !ok || x+w > float64(a.w)+0.5 || x0 != 0 || x1 != float64(a.w) {
		t.Fatalf("open drawer at %v+%v (%v), games %v..%v", x, w, ok, x0, x1)
	}
}

// infosRead is every game's info as already read, so refilter starts no background reader
// that would reorder the list while a test looks at it.
func infosRead(games []library.Game) map[string]*gameInfo {
	m := map[string]*gameInfo{}
	for _, g := range games {
		m[g.ID] = &gameInfo{}
	}
	return m
}

// Reversed, a sort flips its own order only: favorites stay first, games without the sort's
// value stay last, and games of the same value stay A–Z.
func TestSortReverse(t *testing.T) {
	gs := []library.Game{{ID: "a", Name: "A", System: library.SNES}, {ID: "b", Name: "B", System: library.SNES},
		{ID: "c", Name: "C", System: library.SNES}, {ID: "d", Name: "D", System: library.SNES},
		{ID: "e", Name: "E", System: library.SNES, Favorite: true}}
	years := map[string]string{"a": "1995", "b": "1990", "c": "1995", "e": "1980"}
	info := func(g library.Game) scrape.Info { return scrape.Info{Year: years[g.ID]} }
	for _, c := range []struct {
		sort string
		want []int
	}{
		{"year", []int{4, 1, 0, 2, 3}}, {"-year", []int{4, 0, 2, 1, 3}}, {"-", []int{4, 3, 2, 1, 0}},
	} {
		if got := filter(gs, "", library.SNES, "", c.sort, info); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %v, want %v", c.sort, got, c.want)
		}
	}
	gs[0].Stars, gs[1].Stars = 4, 2 // c and d unrated
	if got := filter(gs, "", library.SNES, "", "-rating", info); !reflect.DeepEqual(got, []int{4, 1, 0, 2, 3}) {
		t.Errorf("-rating: %v", got)
	}
	gs[2].LastPlayed, gs[3].LastPlayed = 100, 200 // a and b never played
	if got := filter(gs, "", library.SNES, "", "-recent", info); !reflect.DeepEqual(got, []int{4, 2, 3, 0, 1}) {
		t.Errorf("-recent: %v", got)
	}
}
