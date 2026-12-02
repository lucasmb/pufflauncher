package ui

import (
	"bytes"
	"embed"
	"image/png"
	"regexp"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/library"
)

var (
	regionTag = regexp.MustCompile(`\(([^)]*)\)`)
	// regionOf maps the tags ROM sets put in names ("(USA, Europe)", old "(U)") to a flag
	// in flags/ (ISO country codes; "un", the United Nations flag, stands for World).
	// No two-letter codes that are also language tags ("(En,Fr,De)").
	regionOf = map[string]string{
		"usa": "us", "u": "us", "us": "us",
		"japan": "jp", "j": "jp", "jp": "jp",
		"europe": "eu", "e": "eu", "eu": "eu",
		"world": "un", "w": "un",
		"germany": "de", "g": "de",
		"france": "fr", "f": "fr",
		"spain": "es", "s": "es",
		"italy": "it", "i": "it",
		"brazil": "br", "b": "br", "br": "br",
		"korea": "kr", "k": "kr", "kr": "kr",
		"uk": "gb", "united kingdom": "gb",
		"australia": "au", "a": "au", "au": "au",
		"netherlands": "nl", "holland": "nl", "h": "nl",
		"sweden": "se", "sw": "se", "se": "se",
		"china": "cn", "ch": "cn", "cn": "cn",
	}
)

// Flag pictures from flagcdn.com (public domain).
//
//go:embed flags/*.png
var flagFiles embed.FS

var flagImgs = map[string]*ebiten.Image{}

// regions are the flags (see regionOf) of the places a game's name says it was released in,
// in the order named.
func regions(name string) []string {
	var out []string
	for _, m := range regionTag.FindAllStringSubmatch(name, -1) {
		for _, t := range strings.Split(m[1], ",") {
			if r := regionOf[strings.ToLower(strings.TrimSpace(t))]; r != "" && !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	return out
}

// japanese reports whether g is a Japanese release, from its name's tags or a Japan folder:
// its box may be portrait where the rest of the world's is landscape (Super Famicom, N64).
func japanese(g library.Game) bool {
	return slices.Equal(regions(g.Name), []string{"jp"}) || strings.EqualFold(g.Group, "japan")
}

// drawFlag draws flag region (see regions) stretched over the w×h rect at (x, y), outlined.
func drawFlag(dst *ebiten.Image, region string, x, y, w, h float64) {
	img, ok := flagImgs[region]
	if !ok {
		if b, err := flagFiles.ReadFile("flags/" + region + ".png"); err == nil {
			if m, err := png.Decode(bytes.NewReader(b)); err == nil {
				img = ebiten.NewImageFromImage(m)
			}
		}
		flagImgs[region] = img
	}
	if img == nil {
		return
	}
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(w/float64(img.Bounds().Dx()), h/float64(img.Bounds().Dy()))
	op.GeoM.Translate(x, y)
	dst.DrawImage(img, op)
	vector.StrokeRect(dst, float32(x), float32(y), float32(w), float32(h), 1, dim(black, 0x60), false)
}
