package ui

import (
	"image"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

// What a game shipped on, read from the version tags in its name, which ScummVM's detection
// fills in ("Indiana Jones and the Fate of Atlantis (CD/DOS/English)", "Maniac Mansion (NES)"),
// checked in this order so "Amiga CD32" is a CD.
var (
	cdTags     = regexp.MustCompile(`(?i)\b(cd|cd-?rom|cd32|cdtv|talkie|dvd|fm-?towns|sega ?cd|mega-?cd|pc-?engine|turbografx|3do)\b`)
	cartTags   = regexp.MustCompile(`(?i)\b(cartridge|nes|snes|famicom|genesis|mega ?drive|game ?boy|gba|n64|master ?system)\b`)
	floppyTags = regexp.MustCompile(`(?i)\b(floppy|disk|amiga|atari ?st|c64|commodore|apple ?ii|apple2|amstrad|cpc|msx|zx|pc-?98)\b`)
)

// mediumOf guesses "cd", "floppy" or "cartridge" from a game's name, then ScreenScraper's
// support type (French: "cd", "disquette", "cartouche"; "cd-disquette" means either, which
// is what it says for DOS games), then the release year. Name tags go first: they describe
// this very version, while ScreenScraper may have matched another one.
func mediumOf(name, support, year string) string {
	switch {
	case cdTags.MatchString(name):
		return "cd"
	case cartTags.MatchString(name):
		return "cartridge"
	case floppyTags.MatchString(name):
		return "floppy"
	}
	var found []string
	for _, k := range [][2]string{{"cd", "cd"}, {"dvd", "cd"}, {"disquette", "floppy"}, {"cartouche", "cartridge"}} {
		if strings.Contains(support, k[0]) && !slices.Contains(found, k[1]) {
			found = append(found, k[1])
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	if y, err := strconv.Atoi(year); err == nil && y < 1994 { // CD-ROM games were the exception before then
		return "floppy"
	}
	return "cd"
}

// mediumFor is the medium the theme's launch animation inserts for g. Caller holds a.mu.
func (a *app) mediumFor(g library.Game) string {
	if m := a.th.Box.Media; m != "auto" {
		return m
	}
	if m := library.Medium(g.Sys()); m != "" {
		return m
	}
	in := a.infoFor(g).info
	if g.Sys() == "fbneo" && (a.artFor(g).neo || in.Publisher == "SNK" || in.Developer == "SNK") {
		return "cartridge"
	}
	return mediumOf(g.Name, in.Support, in.Year)
}

// boxShape tells what case a cover came in from its proportions: "portrait" (DVD case,
// Mega Drive, big-box PC), "square" (CD jewel case) or "landscape" (SNES, N64).
func boxShape(aspect float64) string {
	switch {
	case aspect > 1.25:
		return "landscape"
	case aspect > 0.9:
		return "square"
	}
	return "portrait"
}

// shelfSize is how big a box of that shape stands on a shelf: portrait boxes fill the theme's
// box, the others keep its width and are shorter, so no box grows past the theme's size.
func shelfSize(shape string, bw, bh float64) (w, h float64) {
	switch shape {
	case "landscape":
		return bw, min(bw*bw/bh, bh) // the portrait box laid on its side, fitted to the width
	case "square":
		return bw, min(bw, bh)
	}
	return bw, bh
}

// aspect is b's width over its height.
func aspect(b image.Rectangle) float64 { return float64(b.Dx()) / float64(max(b.Dy(), 1)) }

var mediumLabels = map[string]string{"cd": n("CD"), "floppy": n("Floppy disk"), "cartridge": n("Cartridge")}

var (
	silver = theme.Color{R: 0xc8, G: 0xcc, B: 0xd4, A: 0xff}
	paper  = theme.Color{R: 0xee, G: 0xea, B: 0xdd, A: 0xff}
	ink    = theme.Color{R: 0x20, G: 0x20, B: 0x24, A: 0xff}
)

// makeMedium draws a stand-in for a game with no disc art: a CD, a 3.5" floppy or a cartridge.
func (a *app) makeMedium(g library.Game, kind string) *ebiten.Image {
	bw := a.px(a.box().BoxW)
	switch kind {
	case "floppy":
		d := bw * 0.8
		img := ebiten.NewImage(int(d), int(d))
		img.Fill(gameColor(g.Name, 0.22))
		f := func(x, y, w, h float64, c theme.Color) {
			vector.FillRect(img, float32(d*x), float32(d*y), float32(d*w), float32(d*h), c, false)
		}
		f(0.22, 0, 0.56, 0.36, silver) // metal shutter
		f(0.56, 0.05, 0.12, 0.26, ink) // its window
		f(0.1, 0.45, 0.8, 0.55, paper) // label
		f(0.06, 0.88, 0.06, 0.06, ink) // write-protect hole
		a.drawLabel(img, g.Name, d*0.14, d*0.5, d*0.72, 3)
		return img
	case "cartridge":
		w, h := bw*0.7, bw*0.8
		img := ebiten.NewImage(int(w), int(h))
		img.Fill(theme.Color{R: 0x6a, G: 0x6c, B: 0x72, A: 0xff})
		for i := range 5 { // grip ridges on top
			vector.FillRect(img, float32(w*0.15), float32(h*(0.04+0.04*float64(i))), float32(w*0.7), float32(a.px(1.5)), dim(black, 0x60), false)
		}
		vector.FillRect(img, float32(w*0.1), float32(h*0.28), float32(w*0.8), float32(h*0.5), gameColor(g.Name, 0.5), false) // label
		a.drawLabel(img, g.Name, w*0.14, h*0.32, w*0.72, 3)
		vector.FillRect(img, float32(w*0.08), float32(h*0.88), float32(w*0.84), float32(h*0.12), ink, false)
		for x := w * 0.1; x < w*0.9; x += a.px(4) { // gold contacts, which go in first
			vector.FillRect(img, float32(x), float32(h*0.9), float32(a.px(2)), float32(h*0.1), theme.Color{R: 0xd4, G: 0xaf, B: 0x37, A: 0xff}, false)
		}
		return img
	}
	d := bw * 0.9
	img := ebiten.NewImage(int(d), int(d))
	r := float32(d / 2)
	vector.FillCircle(img, r, r, r, silver, true)
	vector.FillCircle(img, r, r, r*0.92, gameColor(g.Name, 0.55), true)
	vector.FillCircle(img, r, r, r*0.3, theme.Color{R: 0xd8, G: 0xdc, B: 0xe4, A: 0xff}, true)
	vector.FillCircle(img, r, r, r*0.1, theme.Color{R: 0x10, G: 0x10, B: 0x14, A: 0xff}, true) // the hole
	if l := wrap(g.Name, a.small, d*0.6, 1); len(l) > 0 {
		lw, _ := measure(l[0], a.small)
		a.drawText(img, l[0], a.small, (d-lw)/2, d*0.22, a.th.Text)
	}
	return img
}

// drawLabel writes name in dark ink, as on a sticker, at most lines lines wide w.
func (a *app) drawLabel(img *ebiten.Image, name string, x, y, w float64, lines int) {
	for i, l := range wrap(name, a.small, w, lines) {
		a.drawText(img, l, a.small, x, y+float64(i)*a.px(a.th.SmallSize*1.2), ink)
	}
}
