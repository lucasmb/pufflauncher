package ui

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/theme"
)

var (
	regionTag = regexp.MustCompile(`\(([^)]*)\)`)
	// regionOf maps the tags ROM sets put in names ("(USA, Europe)", old "(U)") to a flag.
	regionOf = map[string]string{
		"usa": "usa", "u": "usa", "us": "usa",
		"japan": "japan", "j": "japan", "jp": "japan",
		"europe": "europe", "e": "europe", "eu": "europe",
		"world": "world", "w": "world",
	}
)

// regions are the places a game's name says it was released in, in the order named: any of
// "usa", "japan", "europe" and "world".
// shortcut: only these four have a flag; add single countries (Germany, Brazil…) here and in drawFlag if wanted.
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

// drawFlag draws region's flag (see regions) in the w×h rect at (x, y).
func drawFlag(dst *ebiten.Image, region string, x, y, w, h float64) {
	rgb := func(r, g, b uint8) theme.Color { return theme.Color{R: r, G: g, B: b, A: 255} }
	box := func(x, y, w, h float64, c theme.Color) {
		vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), c, false)
	}
	cx, cy := float32(x+w/2), float32(y+h/2)
	switch region {
	case "japan":
		box(x, y, w, h, white)
		vector.FillCircle(dst, cx, cy, float32(h*0.3), rgb(0xbc, 0x00, 0x2d), true)
	case "usa":
		box(x, y, w, h, white)
		for i := 0; i < 7; i += 2 {
			box(x, y+h*float64(i)/7, w, h/7, rgb(0xb2, 0x22, 0x34))
		}
		box(x, y, w*0.45, h*4/7, rgb(0x3c, 0x3b, 0x6e))
	case "europe":
		box(x, y, w, h, rgb(0x00, 0x33, 0x99))
		for i := range 12 {
			s, c := math.Sincos(float64(i) * math.Pi / 6)
			vector.FillCircle(dst, cx+float32(h*0.32*c), cy+float32(h*0.32*s), float32(h*0.055), rgb(0xff, 0xcc, 0x00), true)
		}
	case "world": // a globe
		box(x, y, w, h, rgb(0x1d, 0x4e, 0x89))
		line, r, lw := rgb(0xcf, 0xe8, 0xff), float32(h*0.36), float32(max(h*0.07, 1))
		vector.StrokeCircle(dst, cx, cy, r, lw, line, true)
		vector.StrokeLine(dst, cx-r, cy, cx+r, cy, lw, line, true)
		vector.StrokeLine(dst, cx, cy-r, cx, cy+r, lw, line, true)
	default:
		return
	}
	vector.StrokeRect(dst, float32(x), float32(y), float32(w), float32(h), 1, dim(black, 0x60), false)
}
