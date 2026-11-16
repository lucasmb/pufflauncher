package ui

import (
	"image"
	"testing"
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
