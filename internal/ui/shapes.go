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

// drawFolder draws a folder icon filling w × h at (x, y): the back with its tab, a sheet of
// paper peeking out, then the front flap (its top lit) over the lower part, from folderFront down.
func drawFolder(dst *ebiten.Image, x, y, w, h float64, c theme.Color) {
	r := h * 0.07
	back, light := lerp(c, black, 0.3), lerp(c, white, 0.3)
	fillRound(dst, x+w*0.04, y+h*0.06, w*0.96, h*0.94, r, dim(black, 0x50)) // drop shadow
	fillRound(dst, x, y, w*0.4, h*0.2, r, back)
	fillRound(dst, x, y+h*0.1, w*0.96, h*0.86, r, back)
	fillRound(dst, x+w*0.07, y+h*0.17, w*0.82, h*0.4, r*0.6, lerp(white, c, 0.12))
	fillRound(dst, x, y+h*folderFront, w*0.96, h*(0.96-folderFront), r, c)
	fillRound(dst, x+r, y+h*folderFront, w*0.96-2*r, h*0.035, h*0.0175, light)
}

// drawHeart draws a heart filling the s × s square at (x, y): two lobes and a point.
func drawHeart(dst *ebiten.Image, x, y, s float64, c theme.Color) {
	var p vector.Path
	p.MoveTo(float32(x+s/2), float32(y+s*0.95))
	p.CubicTo(float32(x-s*0.15), float32(y+s*0.45), float32(x+s*0.1), float32(y-s*0.1), float32(x+s/2), float32(y+s*0.25))
	p.CubicTo(float32(x+s*0.9), float32(y-s*0.1), float32(x+s*1.15), float32(y+s*0.45), float32(x+s/2), float32(y+s*0.95))
	p.Close()
	vector.FillPath(dst, &p, nil, pathOpts(c))
}

// folderFront is where drawFolder's front flap starts, as a share of its height.
const folderFront = 0.3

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
	n := frac * 5                                                                                        // stars lit: the whole ones, then a share of the next, gaps skipped
	lit := dst.SubImage(rect(x, y-1, x+math.Floor(n)*s*1.15+(n-math.Floor(n))*s, y+s+1)).(*ebiten.Image) // the lit part is the same stars, cut off there
	vector.FillPath(lit, &p, nil, pathOpts(on))
	return w
}
