package ui

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/theme"
)

func roundRect(x, y, w, h, r float64) *vector.Path {
	r = math.Min(r, math.Min(w, h)/2)
	var p vector.Path
	x0, y0, x1, y1, rf := float32(x), float32(y), float32(x+w), float32(y+h), float32(r)
	p.MoveTo(x0+rf, y0)
	p.ArcTo(x1, y0, x1, y1, rf)
	p.ArcTo(x1, y1, x0, y1, rf)
	p.ArcTo(x0, y1, x0, y0, rf)
	p.ArcTo(x0, y0, x1, y0, rf)
	p.Close()
	return &p
}

func pathOpts(c theme.Color) *vector.DrawPathOptions {
	o := &vector.DrawPathOptions{AntiAlias: true}
	o.ColorScale.ScaleWithColor(c)
	return o
}

func fillRound(dst *ebiten.Image, x, y, w, h, r float64, c theme.Color) {
	vector.FillPath(dst, roundRect(x, y, w, h, r), nil, pathOpts(c))
}

func strokeRound(dst *ebiten.Image, x, y, w, h, r, width float64, c theme.Color) {
	vector.StrokePath(dst, roundRect(x, y, w, h, r), &vector.StrokeOptions{Width: float32(width)}, pathOpts(c))
}

// drawFolder draws a folder icon filling w × h at (x, y): a tab, then the body in front.
func drawFolder(dst *ebiten.Image, x, y, w, h float64, c theme.Color) {
	r := h * 0.08
	fillRound(dst, x, y, w*0.42, h*0.3, r, dim(c, 0xb0))
	fillRound(dst, x, y+h*0.14, w, h*0.86, r, c)
}

// stars draws five stars of size s from (x, y), filled up to frac (0..1); returns their width.
func stars(dst *ebiten.Image, x, y, s, frac float64, on, off theme.Color) float64 {
	var p vector.Path
	for i := range 5 {
		cx, cy := x+s/2+float64(i)*s*1.15, y+s/2
		for k := range 10 {
			r := s / 2
			if k%2 == 1 {
				r *= 0.42
			}
			a := -math.Pi/2 + float64(k)*math.Pi/5
			if px, py := float32(cx+r*math.Cos(a)), float32(cy+r*math.Sin(a)); k == 0 {
				p.MoveTo(px, py)
			} else {
				p.LineTo(px, py)
			}
		}
		p.Close()
	}
	w := s * (5*1.15 - 0.15)
	vector.FillPath(dst, &p, nil, pathOpts(off))
	lit := dst.SubImage(rect(x, y-1, x+w*frac, y+s+1)).(*ebiten.Image) // the lit part is the same stars, cut off at frac
	vector.FillPath(lit, &p, nil, pathOpts(on))
	return w
}
