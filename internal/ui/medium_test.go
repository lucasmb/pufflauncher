package ui

import (
	"image"
	"strings"
	"testing"

	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

func TestMediumOf(t *testing.T) {
	for _, c := range []struct{ name, support, year, want string }{
		{"Indiana Jones and the Fate of Atlantis (CD/DOS/English)", "cd-disquette", "1992", "cd"},
		{"The Secret of Monkey Island (Amiga CD32)", "", "", "cd"},
		{"Maniac Mansion (NES/English)", "", "1990", "cartridge"},
		{"Loom (FM-Towns/Japanese)", "", "1991", "cd"},
		{"Zak McKracken (Amiga/English)", "", "", "floppy"},
		{"Monkey Island 2 (DOS/English)", "cd-disquette", "1991", "floppy"}, // either: the year decides
		{"The Dig", "", "1995", "cd"},
		{"Discworld", "", "", "cd"}, // "disk" must be a whole word
		{"Some Console Port", "cartouche", "1995", "cartridge"},
		{"Some Floppy Game", "disquette", "1996", "floppy"},
	} {
		if got := mediumOf(c.name, c.support, c.year); got != c.want {
			t.Errorf("%s (%s): got %s, want %s", c.name, c.year, got, c.want)
		}
	}
}

// Boxes are told apart by their cover's proportions, and only ever shrink from the theme's size.
func TestBoxShape(t *testing.T) {
	for _, c := range []struct {
		w, h  int
		shape string
		sh    float64
	}{{150, 212, "portrait", 212}, {142, 125, "square", 150}, {284, 200, "landscape", 150 * 150 / 212.0}} {
		s := boxShape(aspect(image.Rect(0, 0, c.w, c.h)))
		if w, h := shelfSize(s, 150, 212); s != c.shape || w != 150 || h != c.sh {
			t.Errorf("%dx%d: %s %vx%v, want %s 150x%v", c.w, c.h, s, w, h, c.shape, c.sh)
		}
	}
}

// Every console picture's rows line up, its slot is one run of a colour on its row, and every
// letter has a colour.
func TestConsoleArt(t *testing.T) {
	for sys, art := range pixelSystems {
		checkArt(t, sys, art, true)
	}
	checkArt(t, "generic", consoleArt, false)
}

func checkArt(t *testing.T, name string, art pixelArt, colors bool) {
	for i, row := range art.rows {
		if len(row) != len(art.rows[0]) {
			t.Fatalf("%s row %d is %d wide", name, i, len(row))
		}
		for _, c := range []byte(row) {
			if _, ok := art.colors[c]; colors && c != '.' && !ok {
				t.Fatalf("%s: no colour for %q", name, c)
			}
		}
	}
	s := art.rows[art.row]
	if slot := s[art.c0 : art.c1+1]; strings.Trim(slot, slot[:1]) != "" || s[art.c0-1] == s[art.c0] || s[art.c1+1] == s[art.c1] {
		t.Fatalf("%s slot %q in %q", name, slot, s)
	}
}

// SNK's games among fbneo's go in as cartridges: Neo Geo sets, and what scraping says is SNK's.
func TestMediumSNK(t *testing.T) {
	a := &app{th: theme.Theme{Box: theme.Box{Media: "auto"}}, arts: map[string]*boxArt{"mslug": {neo: true}, "ikari": {}, "1942": {}},
		infos: map[string]*gameInfo{"mslug": {}, "ikari": {info: scrape.Info{Publisher: "SNK", Support: "pcb", Year: "1986"}}, "1942": {info: scrape.Info{Publisher: "Capcom", Year: "1984"}}}}
	for id, cart := range map[string]bool{"mslug": true, "ikari": true, "1942": false} {
		if m := a.mediumFor(library.Game{ID: id, Name: id, System: "fbneo"}); (m == "cartridge") != cart {
			t.Errorf("%s: %s", id, m)
		}
	}
}
