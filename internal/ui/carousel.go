package ui

import (
	"cmp"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/lucasmb/pufflauncher/internal/theme"
)

// The carousel puts the games on a ring seen from outside, in perspective. carTarget is an
// unbounded slot number (±1 per step, so it never jumps at the wrap point); carPos eases
// towards it; sel is carTarget modulo the game count.

func (a *app) carousel() bool { return a.th.Layout == theme.Carousel }

// spin turns the carousel by d slots and selects the game that lands in front.
func (a *app) spin(d int) {
	if n := len(a.shown); n > 0 {
		a.carTarget += float64(d)
		a.sel = mod(int(math.Round(a.carTarget)), n)
	}
}

// snapCarousel puts the selected game in front without animating (new filter, theme, Home/End).
func (a *app) snapCarousel() { a.carTarget, a.carPos = float64(a.sel), float64(a.sel) }

func mod(i, n int) int { return (i%n + n) % n }

// slots is the range of ring positions around the front one to draw, for n games and at
// most maxK on each side; it never holds more than n positions, so no game shows twice.
func slots(n, maxK int) (lo, hi int) {
	if n == 0 {
		return 0, -1
	}
	return -min(maxK, (n-1)/2), min(maxK, n/2)
}

// v3 is a point in the carousel's space: x, y in screen pixels on the front plane, z the
// depth behind it.
type v3 struct{ x, y, z float64 }

func (p v3) add(q v3) v3          { return v3{p.x + q.x, p.y + q.y, p.z + q.z} }
func (p v3) sub(q v3) v3          { return v3{p.x - q.x, p.y - q.y, p.z - q.z} }
func (p v3) mul(s float64) v3     { return v3{p.x * s, p.y * s, p.z * s} }
func (p v3) dot(q v3) float64     { return p.x*q.x + p.y*q.y + p.z*q.z }
func lerp3(p, q v3, t float64) v3 { return p.add(q.sub(p).mul(t)) }

// cam projects in perspective towards the vanishing point (vx, vy) from dist in front.
type cam struct{ vx, vy, dist float64 }

func (c cam) proj(p v3) (x, y float64) {
	k := c.dist / (c.dist + p.z)
	return c.vx + (p.x-c.vx)*k, c.vy + (p.y-c.vy)*k
}

func (c cam) pos() v3 { return v3{c.vx, c.vy, -c.dist} }

// face is a textured quad: its corners in the image's own order (top-left, top-right,
// bottom-left, bottom-right) and the part of img on it, in pixels (v0 > v1 flips it).
type face struct {
	img            *ebiten.Image
	tl, tr, bl, br v3
	u0, v0, u1, v1 float64
	shade          float32
}

// whole maps all of img onto the quad.
func whole(img *ebiten.Image, tl, tr, bl, br v3, shade float32) face {
	b := img.Bounds()
	return face{img, tl, tr, bl, br, float64(b.Min.X), float64(b.Min.Y), float64(b.Max.X), float64(b.Max.Y), shade}
}

// drawQuad draws f in perspective, cut into a grid that is projected point by point so the
// texture doesn't kink. alpha(v), v going 0..1 down the quad, sets the opacity (nil = opaque).
// Returns the screen bounds.
func drawQuad(dst *ebiten.Image, c cam, f face, alpha func(v float64) float32) (minX, minY, maxX, maxY float64) {
	const n = 8
	vs := make([]ebiten.Vertex, 0, (n+1)*(n+1))
	is := make([]uint16, 0, n*n*6)
	minX, minY, maxX, maxY = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for j := 0; j <= n; j++ {
		v := float64(j) / n
		a := float32(1)
		if alpha != nil {
			a = alpha(v)
		}
		for i := 0; i <= n; i++ {
			u := float64(i) / n
			x, y := c.proj(lerp3(lerp3(f.tl, f.tr, u), lerp3(f.bl, f.br, u), v))
			minX, maxX = math.Min(minX, x), math.Max(maxX, x)
			minY, maxY = math.Min(minY, y), math.Max(maxY, y)
			vs = append(vs, ebiten.Vertex{DstX: float32(x), DstY: float32(y),
				SrcX: float32(f.u0 + (f.u1-f.u0)*u), SrcY: float32(f.v0 + (f.v1-f.v0)*v),
				ColorR: f.shade, ColorG: f.shade, ColorB: f.shade, ColorA: a})
		}
	}
	for j := range uint16(n) {
		for i := range uint16(n) {
			p := j*(n+1) + i
			is = append(is, p, p+1, p+n+1, p+1, p+n+2, p+n+1)
		}
	}
	dst.DrawTriangles(vs, is, f.img, &ebiten.DrawTrianglesOptions{Filter: ebiten.FilterLinear})
	return minX, minY, maxX, maxY
}

// item is one game on the ring, ready to draw.
type item struct {
	i, k  int
	z     float64
	faces []face // front face last
}

func (a *app) drawCarousel(dst *ebiten.Image) {
	n := len(a.shown)
	if n == 0 {
		return
	}
	th, ring := a.th, a.th.Ring
	vertical := ring.Orientation == "vertical"
	cx0, cx1 := a.content()
	top, bottom := a.gridTop(), a.gridBottom()
	clip := dst.SubImage(rect(cx0, top-a.px(4), cx1, bottom)).(*ebiten.Image)
	bw, bh := a.px(th.Shelf.BoxW), a.px(th.Shelf.BoxH)
	refl := math.Min(math.Max(ring.Reflection, 0), 1)
	if vertical {
		refl = 0 // no floor to mirror on
	}
	avail := bottom - top
	var r float64
	if vertical {
		// box_width / box_height bound each item; the ring spans the height
		f := math.Min(1, (cx1-cx0)*0.9/bw)
		bw, bh = bw*f, bh*f
		r = math.Min(a.px(ring.Radius)*f, math.Max((avail-bh)/2, bh))
	} else {
		// fill the height (box_width / box_height set the shape), so it reads from the couch
		f := avail * 0.62 / (bh * (1.08 + 0.4*refl))
		bw, bh = bw*f, bh*f
		r = a.px(ring.Radius) * bh / a.px(th.Shelf.BoxH)
	}
	step := ring.Spacing * math.Pi / 180
	a.carSlot = r * math.Sin(step)
	// where the ring's front sits on screen, and where the perspective converges
	c := cam{dist: r * 1.8}
	front := v3{(cx0 + cx1) / 2, top + (avail-bh*(1+0.4*refl))/2 + bh*0.54, 0}
	c.vx, c.vy = front.x, front.y
	if vertical {
		front.y = (top + bottom) / 2
		c.vy = front.y
		switch ring.Position {
		case "right":
			front.x = cx1 - a.px(th.Pad) - bw/2
			c.vx = cx1 // far items bend towards the edge, like an arcade wheel
		case "left":
			front.x = cx0 + a.px(th.Pad) + bw/2
			c.vx = cx0
		}
	}
	depth := bw * th.Shelf.SpineW / th.Shelf.BoxW

	base := int(math.Round(a.carPos))
	lo, hi := slots(n, int(88/ring.Spacing))
	var items []item
	for k := lo; k <= hi; k++ {
		ang := (float64(base+k) - a.carPos) * step
		if math.Abs(ang) > 88*math.Pi/180 {
			continue // edge-on or facing away
		}
		i := mod(base+k, n)
		g := a.lib.Games[a.shown[i]]
		sin, cos := math.Sincos(ang)
		// centre of the front face, the image's x and y directions, and "into the box"
		var ctr, ex, ey, in v3
		if vertical {
			ctr = front.add(v3{0, r * sin, r * (1 - cos)})
			ex, ey, in = v3{1, 0, 0}, v3{0, cos, sin}, v3{0, -sin, cos}
		} else {
			ctr = front.add(v3{r * sin, 0, r * (1 - cos)})
			ex, ey, in = v3{cos, 0, sin}, v3{0, 1, 0}, v3{-sin, 0, cos}
		}
		bright := float32(1 - 0.55*ctr.z/(2*r))
		b := a.artFor(g)
		img, w, h, solid := a.coverImg(g), bw, bh, ring.Boxes == "solid"
		switch {
		case ring.Art == "box3d" && b.ring != nil:
			// already drawn in 3D: face the camera, keep its own shape
			img, solid = b.ring, false
			ex, ey = v3{1, 0, 0}, v3{0, 1, 0}
			s := img.Bounds()
			w = bh * float64(s.Dx()) / float64(s.Dy())
		case ring.Art == "logo" || ring.Art == "marquee":
			img, solid = b.ring, false
			if img == nil {
				img = a.labelImg(g, b)
			}
			s := img.Bounds() // fit inside box_width × box_height, keeping its shape
			fit := math.Min(bw/float64(s.Dx()), bh/float64(s.Dy()))
			w, h = float64(s.Dx())*fit, float64(s.Dy())*fit
		}
		if vertical { // the one in front stands out a little
			pop := 1 + 0.15*math.Max(0, 1-math.Abs(ang)/step)
			w, h = w*pop, h*pop
		}
		hx, hy := ex.mul(w/2), ey.mul(h/2)
		tl, tr := ctr.sub(hx).sub(hy), ctr.add(hx).sub(hy)
		bl, br := ctr.sub(hx).add(hy), ctr.add(hx).add(hy)
		it := item{i: i, k: base + k - int(math.Round(a.carTarget)), z: ctr.z}
		if solid {
			d := in.mul(depth)
			eye := c.pos()
			spine := a.spineImg(g)
			cv := img.Bounds()
			edge := float64(cv.Dy()) * 0.03 // the cover's top / bottom rows, stretched over the lids
			if ex.mul(-1).dot(eye.sub(tl)) > 0 {
				it.faces = append(it.faces, whole(spine, tl.add(d), tl, bl.add(d), bl, bright*0.62))
			}
			if ex.dot(eye.sub(tr)) > 0 {
				it.faces = append(it.faces, whole(spine, tr, tr.add(d), br, br.add(d), bright*0.62))
			}
			if ey.mul(-1).dot(eye.sub(tl)) > 0 {
				it.faces = append(it.faces, face{img, tl.add(d), tr.add(d), tl, tr,
					float64(cv.Min.X), float64(cv.Min.Y), float64(cv.Max.X), float64(cv.Min.Y) + edge, bright * 0.78})
			}
			if ey.dot(eye.sub(bl)) > 0 {
				it.faces = append(it.faces, face{img, bl, br, bl.add(d), br.add(d),
					float64(cv.Min.X), float64(cv.Max.Y) - edge, float64(cv.Max.X), float64(cv.Max.Y), bright * 0.5})
			}
		}
		it.faces = append(it.faces, whole(img, tl, tr, bl, br, bright))
		items = append(items, it)
	}
	slices.SortFunc(items, func(p, q item) int { return cmp.Compare(q.z, p.z) }) // far first

	if refl > 0 { // mirror images first, so every box stands in front of them
		floor := front.y + bh/2
		for _, it := range items {
			for _, f := range it.faces {
				if f.bl.y < floor-0.5 { // only faces standing on the floor (not lids)
					continue
				}
				m := func(p v3) v3 { return v3{p.x, 2*floor - p.y, p.z} }
				// the bottom 40% of the face, upside down below the floor, fading out
				mf := f
				mf.tl, mf.tr = f.bl, f.br
				mf.bl, mf.br = m(lerp3(f.bl, f.tl, 0.4)), m(lerp3(f.br, f.tr, 0.4))
				mf.v0, mf.v1 = f.v1, f.v1-(f.v1-f.v0)*0.4
				drawQuad(clip, c, mf, func(v float64) float32 { return float32(refl * (1 - v)) })
			}
		}
	}
	hits := make([]hitRect, 0, len(items))
	for _, it := range items {
		var x0, y0, x1, y1 float64
		for _, f := range it.faces {
			x0, y0, x1, y1 = drawQuad(clip, c, f, nil) // the front face is last: its bounds are the hit area
		}
		hits = append(hits, hitRect{i: it.i, k: it.k, x: x0, y: y0, w: x1 - x0, h: y1 - y0})
	}
	slices.Reverse(hits) // nearest first, so clicks pick the box on top
	a.rects = append(a.rects, hits...)
}

// updateCarousel turns the ring: ←/→ (and ↑/↓) one box, faster when held, PgUp/PgDn five (the mouse is in
// mouse.go). It wraps around, so there is no first or last box. Home/End jump to the ends of the list.
func (a *app) updateCarousel(in nav) {
	// a held key speeds up: +1 box per step for every second held, up to 6, so big
	// libraries don't take half a minute to go round
	if in.right || in.down || in.left || in.up {
		if a.now.Load()-a.lastSpin > 8 { // a fresh press, not a repeat
			a.spinRun = 0
		}
		a.spinRun++
		a.lastSpin = a.now.Load()
	}
	step := int(min(1+a.spinRun/15, 6))
	switch {
	case in.right, in.down:
		a.spin(step)
	case in.left, in.up:
		a.spin(-step)
	case in.pgDn:
		a.spin(5)
	case in.pgUp:
		a.spin(-5)
	case in.home:
		a.sel = 0
		a.snapCarousel()
	case in.end:
		a.sel = max(len(a.shown)-1, 0)
		a.snapCarousel()
	}
}
