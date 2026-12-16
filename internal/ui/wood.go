package ui

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/theme"
)

// lipShare is the part of a plank's height that is its top surface, seen a little from above;
// the rest is its front edge. Boxes stand at the back of the top surface.
const lipShare = 0.36

// woodKey is what the generated plank texture was drawn for.
type woodKey struct {
	w, h      int
	scale     float64
	face, top theme.Color
}

// noise2 is smooth value noise, 0..1.
func noise2(x, y float64) float64 {
	hash := func(ix, iy int) float64 {
		h := uint32(ix)*374761393 + uint32(iy)*668265263
		h = (h ^ h>>13) * 1274126177
		return float64((h^h>>16)&0xffff) / 0xffff
	}
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := ease(x-x0), ease(y-y0)
	ix, iy := int(x0), int(y0)
	a := hash(ix, iy) + (hash(ix+1, iy)-hash(ix, iy))*fx
	b := hash(ix, iy+1) + (hash(ix+1, iy+1)-hash(ix, iy+1))*fx
	return a + (b-a)*fy
}

// woodImage draws a w×h shelf board: long wandering grain, joints between boards, a lighter
// top surface (top colour) over the front edge (face colour), which darkens towards its underside.
func woodImage(w, h int, scale float64, face, top theme.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	lip := int(float64(h) * lipShare)
	for y := range h {
		v := float64(y) / scale
		c, k0 := top, 1.0
		switch {
		case y >= h-max(int(scale), 1): // underside
			c, k0 = face, 0.55
		case y >= lip && y < lip+max(int(scale*1.5), 1): // the rounded front corner catches the light
			k0 = 1.18
		case y >= lip:
			c, k0 = face, 1.08-0.34*float64(y-lip)/float64(h-lip)
		}
		for x := range w {
			u := float64(x) / scale
			streak := noise2(u*0.006, v*0.45)
			k := k0 * (0.8 + 0.28*streak + 0.1*noise2(u*0.05, v*2.2))
			if _, f := math.Modf(v*0.42 + noise2(u*0.003, v*0.1)*5 + streak*0.6); f < 0.14 {
				k *= 0.84 // a grain line
			}
			cell := math.Floor(u / 640) // one joint per 640px of board, somewhere in its middle
			if math.Abs(u-(cell+0.3+0.4*noise2(cell, 7))*640) < 0.8 {
				k *= 0.6
			}
			f := func(c uint8) uint8 { return uint8(min(float64(c)*k, 255)) }
			img.SetRGBA(x, y, color.RGBA{R: f(c.R), G: f(c.G), B: f(c.B), A: c.A})
		}
	}
	return img
}

// woodImg is the plank texture for the theme's plank colours at this size, made once.
func (a *app) woodImg(w, h int) *ebiten.Image {
	k := woodKey{w, h, a.scale, a.th.Plank, a.th.PlankEdge}
	if a.wood == nil || a.woodFor != k {
		if a.wood != nil {
			a.wood.Deallocate()
		}
		a.wood, a.woodFor = ebiten.NewImageFromImage(woodImage(w, h, a.scale, k.face, lerp(k.face, k.top, 0.75))), k
	}
	return a.wood
}

var white = theme.Color{R: 255, G: 255, B: 255, A: 255}

// bevel shades the w×h face at (x, y) like a box with rounded edges: light catches its left
// and top, its right and bottom fall away. k (0..1) is the strength.
func (a *app) bevel(dst *ebiten.Image, x, y, w, h, k float64) {
	e := math.Min(a.px(2), w/8)
	if e < 0.5 {
		return
	}
	bar := func(x, y, w, h float64, c theme.Color, alpha float64) {
		vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), dim(c, uint8(alpha*k)), false)
	}
	bar(x, y, 3*e, h, white, 0x16)
	bar(x, y, e, h, white, 0x34)
	bar(x+w-3*e, y, 3*e, h, black, 0x2c)
	bar(x+w-e, y, e, h, black, 0x58)
	bar(x, y, w, e, white, 0x30)
	bar(x, y+h-e, w, e, black, 0x48)
}

// gloss is light caught on a glossy box face at (x, y, w×h): a soft sheet over its top left and
// a brighter diagonal streak, k 0..1 strong.
func (a *app) gloss(dst *ebiten.Image, x, y, w, h, k float64) {
	if k <= 0 || w < 2 || h < 2 {
		return
	}
	poly := func(alpha float64, pts ...[2]float64) {
		var p vector.Path
		for i, q := range pts {
			if i == 0 {
				p.MoveTo(float32(q[0]), float32(q[1]))
			} else {
				p.LineTo(float32(q[0]), float32(q[1]))
			}
		}
		p.Close()
		vector.FillPath(dst, &p, nil, pathOpts(dim(white, uint8(alpha*k))))
	}
	poly(0x1c, [2]float64{x, y}, [2]float64{x + w*0.8, y}, [2]float64{x, y + h*0.6})
	poly(0x30, [2]float64{x + w*0.42, y}, [2]float64{x + w*0.58, y}, [2]float64{x, y + h*0.44}, [2]float64{x, y + h*0.32})
}

// glow is a soft halo of colour c round the w×h rect at (x, y); k (0..1) is its strength.
func (a *app) glow(dst *ebiten.Image, x, y, w, h, k float64, c theme.Color) {
	for i := 5; i >= 1 && k > 0.02; i-- { // stacked, so it is strongest next to the box
		d := a.px(float64(i) * 3)
		fillRound(dst, x-d, y-d, w+2*d, h+2*d, d+a.px(3), dim(c, uint8(30*k)))
	}
}

const lampSize = 64

// lamp is a soft round patch of white light, fading to nothing at its edge; drawn big and
// tinted, it is the glow on the wall.
func (a *app) lamp() *ebiten.Image {
	if a.lampImg == nil {
		img := image.NewRGBA(image.Rect(0, 0, lampSize, lampSize))
		for y := range lampSize {
			for x := range lampSize {
				d := math.Hypot(float64(x)-lampSize/2+0.5, float64(y)-lampSize/2+0.5) / (lampSize / 2)
				v := uint8(255 * ease(max(1-d, 0)))
				img.SetRGBA(x, y, color.RGBA{v, v, v, v})
			}
		}
		a.lampImg = ebiten.NewImageFromImage(img)
	}
	return a.lampImg
}
