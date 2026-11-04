package ui

import "testing"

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
