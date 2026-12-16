package ui

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// skin is the art on a 3D box: for each face, the image and the part of it to use.
type skin struct{ front, spine, back face }

// part is the columns x0..x1 of img, full height.
func part(img *ebiten.Image, x0, x1 float64) face {
	b := img.Bounds()
	return face{img: img, u0: x0, v0: float64(b.Min.Y), u1: x1, v1: float64(b.Max.Y)}
}

func all(img *ebiten.Image) face {
	b := img.Bounds()
	return part(img, float64(b.Min.X), float64(b.Max.X))
}

// on places the face's art on the quad tl, tr, bl, br.
func (f face) on(tl, tr, bl, br v3, shade float32) face {
	f.tl, f.tr, f.bl, f.br, f.shade = tl, tr, bl, br, shade
	return f
}

// texSpine is the spine's share of a box texture's width. ScreenScraper's textures are
// back | spine | front at full height (checked on Fate of Atlantis: ~6%).
// shortcut: one ratio for every box; detect the spine's edges if thick big-box spines look cut.
const texSpine = 0.06

// skinFor is g's art for a 3D box, and its depth as a share of its width. The full box
// texture is used when the game has one (loaded only for the selected game); otherwise its
// cover, spine and back. withBack is false for boxes that never turn round, so they don't
// load or generate a back. Caller holds a.mu.
func (a *app) skinFor(g library.Game, withBack bool) (skin, float64) {
	b := a.artFor(g)
	if t := b.tex; t != nil && texUpright(t.Bounds(), aspect(a.coverImg(g).Bounds())) {
		tb := t.Bounds()
		x0, w := float64(tb.Min.X), float64(tb.Dx())
		s := w * texSpine
		fw := (w - s) / 2
		return skin{front: part(t, x0+fw+s, x0+w), spine: part(t, x0+fw, x0+fw+s), back: part(t, x0, x0+fw)}, s / fw
	}
	sk := skin{front: all(a.coverImg(g)), spine: all(a.spineImg(g))}
	sk.back = sk.front
	if withBack {
		sk.back = all(a.backImg(g))
	}
	return sk, a.th.Shelf.SpineW / a.th.Shelf.BoxW
}

// texUpright reports whether a box texture tb's front stands the way its cover does (cover
// is the cover's width/height). ScreenScraper lays a landscape box's wrap (SNES) on its side,
// faces turned and a flap along the bottom: mapped as upright it puts sideways art on the box.
// shortcut: such wraps fall back to cover, spine and back; turn and crop them if they're wanted.
func texUpright(tb image.Rectangle, cover float64) bool {
	front := float64(tb.Dx()) * (1 - texSpine) / 2 / float64(max(tb.Dy(), 1))
	return front < 1 == (cover < 1)
}

// solidFaces are the visible faces of a box seen from eye, nearest last: ctr is the middle
// of its front, ex / ey the front's x / y directions, in points into the box.
func solidFaces(s skin, ctr, ex, ey, in v3, w, h, depth float64, eye v3, bright float32) []face {
	hx, hy, d := ex.mul(w/2), ey.mul(h/2), in.mul(depth)
	tl, tr := ctr.sub(hx).sub(hy), ctr.add(hx).sub(hy)
	bl, br := ctr.sub(hx).add(hy), ctr.add(hx).add(hy)
	sees := func(normal, p v3) bool { return normal.dot(eye.sub(p)) > 0 }
	// lit shades a face by how much it turns to a light above-left of the viewer, so a box
	// darkens and brightens as it turns instead of looking like flat cards
	lit := func(normal v3) float32 {
		return bright * float32(min(1, (0.42+0.58*max(0, normal.dot(light)))/litRest))
	}
	var fs []face
	if sees(ex.mul(-1), tl) {
		fs = append(fs, s.spine.on(tl.add(d), tl, bl.add(d), bl, lit(ex.mul(-1))))
	}
	if sees(ex, tr) {
		fs = append(fs, s.spine.on(tr, tr.add(d), br, br.add(d), lit(ex)))
	}
	edge := (s.front.v1 - s.front.v0) * 0.03 // the front's top / bottom rows, stretched over the lids
	if sees(ey.mul(-1), tl) {
		top := s.front
		top.v1 = top.v0 + edge
		fs = append(fs, top.on(tl.add(d), tr.add(d), tl, tr, lit(ey.mul(-1))))
	}
	if sees(ey, bl) {
		bot := s.front
		bot.v0 = bot.v1 - edge
		fs = append(fs, bot.on(bl, br, bl.add(d), br.add(d), lit(ey)))
	}
	if sees(in, tl.add(d)) { // from behind: left and right swap so the back reads right
		return append(fs, s.back.on(tr.add(d), tl.add(d), br.add(d), bl.add(d), lit(in)))
	}
	return append(fs, s.front.on(tl, tr, bl, br, lit(in.mul(-1))))
}

// light is the direction towards the light: up, left and towards the viewer (unit length).
var light = func() v3 { l := v3{-0.35, -0.45, -1}; return l.mul(1 / math.Sqrt(l.dot(l))) }()

// litRest is a front face's light at rest: dividing by it keeps resting boxes at full brightness.
var litRest = 0.42 + 0.58*v3{0, 0, -1}.dot(light)

// turn rotates a box's axes by the selected box's flip, about its middle; ctr is the middle
// of its front before and after, size its longest side. Mid-turn it comes towards the viewer
// and leans back a little, like a box taken off a shelf. Reports whether the back faces the viewer.
func (a *app) turn(ctr, ex, ey, in *v3, depth, size float64) bool {
	e := ease(a.flipT)
	fs, fc := math.Sincos(e * math.Pi)
	mid := ctr.add(in.mul(depth / 2))
	*ex, *in = ex.mul(fc).add(in.mul(fs)), in.mul(fc).sub(ex.mul(fs))
	lift := math.Sin(e * math.Pi)
	ts, tc := math.Sincos(0.22 * lift)
	*ey, *in = ey.mul(tc).add(in.mul(ts)), in.mul(tc).sub(ey.mul(ts))
	mid.z -= size * 0.3 * lift
	*ctr = mid.sub(in.mul(depth / 2))
	return fc < 0
}

// drawTurning draws the selected shelf box as a real box turning over, in the w×h rect at (x, y).
func (a *app) drawTurning(dst *ebiten.Image, g library.Game, x, y, w, h float64, bright float32) {
	sk, ratio := a.skinFor(g, true)
	ctr, ex, ey, in := v3{x + w/2, y + h/2, 0}, v3{1, 0, 0}, v3{0, 1, 0}, v3{0, 0, 1}
	depth := w * ratio
	a.turn(&ctr, &ex, &ey, &in, depth, max(w, h))
	c := cam{vx: x + w/2, vy: y + h/2, dist: w * 4}
	for _, f := range solidFaces(sk, ctr, ex, ey, in, w, h, depth, c.pos(), bright) {
		drawQuad(dst, c, f, nil)
	}
}
