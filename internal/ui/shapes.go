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
	drawRound(dst, x, y, w, h, r, 0, c)
}

func strokeRound(dst *ebiten.Image, x, y, w, h, r, width float64, c theme.Color) {
	drawRound(dst, x, y, w, h, r, width, c)
}

// rounds caches rounded rectangles drawn in white, by size (stroke width 0 is a fill): filling
// antialiased paths every frame is slow on phone GPUs, drawing an image is cheap and batches.
var rounds = map[[4]float32]*ebiten.Image{}

func drawRound(dst *ebiten.Image, x, y, w, h, r, width float64, c theme.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	q := func(v float64) float32 { return float32(math.Round(v*2) / 2) } // half-pixel sizes
	k := [4]float32{q(w), q(h), q(r), q(width)}
	pad := math.Ceil(width) // a stroke spills half its width outside the rectangle
	img := rounds[k]
	if img == nil {
		if len(rounds) >= 512 { // sizes animating (zoom, tweens) would grow it without end
			for _, i := range rounds {
				i.Deallocate()
			}
			clear(rounds)
		}
		fw, fh := float64(k[0]), float64(k[1])
		img = ebiten.NewImage(int(math.Ceil(fw+2*pad)), int(math.Ceil(fh+2*pad)))
		p, o := roundRect(pad, pad, fw, fh, float64(k[2])), pathOpts(white)
		if width > 0 {
			vector.StrokePath(img, p, &vector.StrokeOptions{Width: k[3]}, o)
		} else {
			vector.FillPath(img, p, nil, o)
		}
		rounds[k] = img
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x-pad, y-pad)
	op.ColorScale.ScaleWithColor(c)
	dst.DrawImage(img, op)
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

// heartColor is a favorite's heart.
var heartColor = theme.Color{R: 0xe8, G: 0x3b, B: 0x5a, A: 0xff}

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

// fades are white gradients (tinted when drawn), opaque at the top fading to clear at the bottom, with soft or
// square ends; drawn stretched (see drawFade), so one small image makes every soft shadow.
var fades [2]*ebiten.Image

func fadeImg(soft bool) *ebiten.Image {
	i := boolInt(soft)
	if fades[i] == nil {
		const w, h = 64, 32
		pix := make([]byte, w*h*4)
		for y := range h {
			v := 1 - (float64(y)+0.5)/h
			v *= v // falls off quickly from the edge it hugs, like a real contact shadow
			for x := range w {
				e := 1.0
				if soft {
					e = min(math.Min(float64(x)+0.5, w-float64(x)-0.5)/(w*0.25), 1)
					e = e * e * (3 - 2*e)
				}
				v := byte(255 * v * e)
				copy(pix[(y*w+x)*4:], []byte{v, v, v, v}) // white, premultiplied
			}
		}
		fades[i] = ebiten.NewImage(w, h)
		fades[i].WritePixels(pix)
	}
	return fades[i]
}

// drawFade shades w × h at (x, y) with c at up to alpha, strongest along the top edge (up: the
// bottom edge), fading out away from it; soft also fades out the two ends.
func drawFade(dst *ebiten.Image, x, y, w, h float64, c theme.Color, alpha float64, up, soft bool) {
	if w <= 0 || h <= 0 || alpha <= 0 {
		return
	}
	img := fadeImg(soft)
	b := img.Bounds()
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(w/float64(b.Dx()), h/float64(b.Dy()))
	if up {
		op.GeoM.Scale(1, -1)
		op.GeoM.Translate(0, h)
	}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(c)
	op.ColorScale.ScaleAlpha(float32(alpha))
	dst.DrawImage(img, op)
}
