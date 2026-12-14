package ui

import (
	"cmp"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/lucasmb/pufflauncher/internal/theme"
)

// The carousel puts the games on a ring seen from outside, in perspective. carTarget is an
// unbounded slot number (±1 per step, so it never jumps at the wrap point); carPos eases
// towards it; sel is carTarget modulo the game count.

func (a *app) carousel() bool { return a.th.Layout == theme.Carousel }

// ringLabels reports whether the carousel names each sort group over its first box: a
// horizontal ring, so there is room above the boxes, holding several groups.
func (a *app) ringLabels() bool {
	return a.carousel() && a.th.Ring.Orientation == "horizontal" && a.groupStart(0)
}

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
	over  *face  // drawn on top at opacity overA: the pre-drawn 3D box fading over a turning one
	overA float32
	cam   *cam    // its own camera (a turning box, seen close up); nil = the ring's
	near  float64 // 1 in front, falling to 0 a place away: how much of the focus outline it gets
}

func (a *app) drawCarousel(dst *ebiten.Image) {
	n := len(a.shown)
	if n == 0 {
		return
	}
	th, ring := a.th, a.th.Ring
	wheel := ring.Orientation == "wheel"                // a flat spin wheel facing the viewer, hub off to the side
	vertical := ring.Orientation == "vertical" || wheel // sized and placed like the drum
	cx0, cx1 := a.content()
	top, bottom := a.gridTop(), a.gridBottom()
	clip := dst.SubImage(rect(cx0, top-a.px(4), cx1, bottom)).(*ebiten.Image)
	bw, bh := a.px(th.Shelf.BoxW), a.px(th.Shelf.BoxH)
	refl := math.Min(math.Max(ring.Reflection, 0), 1)
	if vertical {
		refl = 0 // no floor to mirror on
	}
	avail := bottom - top
	zk := 1 + 0.4*max(a.zoom(), 0) // library zoom: the theme's size at 0, 40% bigger at 100%
	var r float64
	if vertical {
		// box_width / box_height bound each item; the ring spans the height
		fit := (cx1 - cx0) * 0.9 / bw
		hk := math.Min(1, float64(a.h)/a.px(800))  // themes are made for ~800-tall windows: a shorter one (a phone) shrinks the items with it
		f := math.Min(math.Min(1, fit)*hk*zk, fit) // zoom grows it up to the column's width
		bw, bh = bw*f, bh*f
		r = math.Min(a.px(ring.Radius)*f, math.Max((avail-bh)/2, bh))
		if wheel { // a big, gently curved rim, with room on it for the zoomed front item
			r = math.Max(a.px(ring.Radius)*f, bh*th.Box.Zoom*1.1/(ring.Spacing*math.Pi/180))
		}
	} else {
		// fill the height (box_width / box_height set the shape), so it reads from the couch
		f := avail * 0.62 / (bh * (1.08 + 0.4*refl)) / th.Box.Zoom * zk // the front box grows by the box's zoom
		bw, bh = bw*f, bh*f
		r = a.px(ring.Radius) * bh / a.px(th.Shelf.BoxH)
	}
	step := ring.Spacing * math.Pi / 180
	a.carSlot = r * math.Sin(step)
	// where the ring's front sits on screen, and where the perspective converges
	c := cam{dist: r * 1.8}
	front := v3{(cx0 + cx1) / 2, top + (avail-bh*(1+0.4*refl))/2 + bh*0.54, 0}
	c.vx, c.vy = front.x, front.y
	side := 1.0 // wheel: the hub is right of the front item, or left
	if vertical {
		front.y = (top + bottom) / 2
		c.vy = front.y
		inset := 0.0
		if wheel { // the rim curves towards the hub: keep its top and bottom in the window
			inset = r * (1 - math.Cos(math.Asin(math.Min(1, avail/2/r))))
		}
		switch ring.Position {
		case "right":
			front.x = cx1 - a.px(th.Pad) - bw/2 - inset
			c.vx = cx1 // far items bend towards the edge, like an arcade wheel
		case "left":
			front.x = cx0 + a.px(th.Pad) + bw/2 + inset
			c.vx, side = cx0, -1
		}
	}

	base := int(math.Round(a.carPos))
	lo, hi := slots(n, int(88/ring.Spacing))
	for k := 1; k <= hi-lo; k++ { // as many again past each end of the ring: their art is in before they come round
		a.preload(a.gameAt(a.shown[mod(base+hi+k, n)]))
		a.preload(a.gameAt(a.shown[mod(base+lo-k, n)]))
	}
	var items []item
	for k := lo; k <= hi; k++ {
		ang := (float64(base+k) - a.carPos) * step
		if math.Abs(ang) > 88*math.Pi/180 {
			continue // edge-on or facing away
		}
		i := mod(base+k, n)
		g := a.gameAt(a.shown[i])
		sin, cos := math.Sincos(ang)
		// centre of the front face, the image's x and y directions, and "into the box"
		var ctr, ex, ey, in v3
		switch {
		case wheel:
			// on the rim, turned like a spoke; next items come up from below, so going down the
			// list turns it clockwise (anticlockwise with the hub on the left)
			ctr = front.add(v3{side * r * (1 - cos), r * sin, 0})
			ex, ey, in = v3{cos, -side * sin, 0}, v3{side * sin, cos, 0}, v3{0, 0, 1}
		case vertical:
			ctr = front.add(v3{0, r * sin, r * (1 - cos)})
			ex, ey, in = v3{1, 0, 0}, v3{0, cos, sin}, v3{0, -sin, cos}
		default:
			ctr = front.add(v3{r * sin, 0, r * (1 - cos)})
			if ring.Boxes == "flat" { // a row: the ones beside the zoomed front one make room for it, so the gaps can be tight
				ctr.x += math.Copysign(bw*(th.Box.Zoom-1)/2*math.Min(1, math.Abs(ang)/step), ang)
			}
			ex, ey, in = v3{cos, 0, sin}, v3{0, 1, 0}, v3{-sin, 0, cos}
		}
		near := math.Max(0, 1-math.Abs(ang)/step)
		bright := float32((1 - 0.55*(1-cos)/2) * (1 - ring.Dim*(1-near))) // darker further round the ring, and beside the front one
		b := a.artFor(g)
		turning := i == a.sel && a.flipT > 0
		img, solid := a.coverImg(g), ring.Boxes == "solid" && !isFolder(g) // folders stand as flat icons
		w, h := fitIn(img, bw, bh)                                         // the cover's own shape inside the theme's box
		box3d := ring.Art == "box3d"
		// fit keeps a 3D box's own shape inside the size of its kind of box, never past bw × bh
		fit := func(r float64) (float64, float64) {
			sw, sh := shelfSize(boxShape(r), bw, bh)
			k := min(sw/r, sh)
			return k * r, k
		}
		var pre *ebiten.Image
		switch {
		case box3d && turning:
			solid, pre = true, b.ring // a pre-drawn 3D box can't turn: build a real one from its art
		case box3d && b.ring != nil:
			// already drawn in 3D: face the camera, keep its own shape
			img, solid = b.ring, false
			if !wheel { // on a wheel it stays turned like a spoke
				ex, ey = v3{1, 0, 0}, v3{0, 1, 0}
			}
			s := img.Bounds()
			w, h = fit(float64(s.Dx()) / float64(s.Dy()))
		case (ring.Art == "disc" || ring.Art == "titlescreen") && b.ring != nil: // else its cover
			img, solid = b.ring, false
			w, h = fitIn(img, bw, bh)
		case ring.Art == "logo" || ring.Art == "marquee":
			img, solid = b.ring, false
			if img == nil {
				img = a.labelImg(g, b)
			}
			s := img.Bounds() // fit inside box_width × box_height, keeping its shape
			fit := math.Min(bw/float64(s.Dx()), bh/float64(s.Dy()))
			w, h = float64(s.Dx())*fit, float64(s.Dy())*fit
		}
		var sk skin
		var ratio float64
		if solid {
			sk, ratio = a.skinFor(g, turning)
			if box3d { // the art's own shape, as the pre-drawn boxes
				w, h = fit((sk.front.u1 - sk.front.u0) / (sk.front.v1 - sk.front.v0))
			}
		}
		pop := 1 + (th.Box.Zoom-1)*near // the one in front stands out
		w, h = w*pop, h*pop
		// onFloor moves the centre of a box hh tall down so it stands on the ring's floor
		onFloor := func(hh float64) v3 {
			if vertical || !box3d {
				return ctr
			}
			return ctr.add(ey.mul((bh*pop - hh) / 2))
		}
		it := item{i: i, k: base + k - int(math.Round(a.carTarget)), near: near}
		if pre != nil {
			// the pre-drawn box fades out as the turn starts and back in as it ends, so the
			// swap between it and the real box is never seen
			if k := float32(1 - a.flipT/0.35); k > 0 {
				s := pre.Bounds()
				pw, ph := fit(float64(s.Dx()) / float64(s.Dy()))
				pc := onFloor(ph * pop)
				hx, hy := v3{pw * pop / 2, 0, 0}, v3{0, ph * pop / 2, 0}
				f := whole(pre, pc.sub(hx).sub(hy), pc.add(hx).sub(hy), pc.sub(hx).add(hy), pc.add(hx).add(hy), bright)
				it.over, it.overA = &f, k
			}
		}
		ctr = onFloor(h)
		if solid {
			depth := min(w, h) * ratio // spine thickness follows the box's short side
			eye := c.pos()
			if turning {
				// seen close up, so its sides recede as a real box's would while it turns
				it.cam = &cam{vx: ctr.x, vy: ctr.y, dist: max(w, h) * 3.5}
				eye = it.cam.pos()
				a.turn(&ctr, &ex, &ey, &in, depth, max(w, h))
			}
			it.faces = solidFaces(sk, ctr, ex, ey, in, w, h, depth, eye, bright)
		} else {
			flipped := false
			if turning { // a flat card turns about its own plane
				fs, fc := math.Sincos(ease(a.flipT) * math.Pi)
				ex, flipped = ex.mul(fc).add(in.mul(fs)), fc < 0
			}
			hx, hy := ex.mul(w/2), ey.mul(h/2)
			tl, tr := ctr.sub(hx).sub(hy), ctr.add(hx).sub(hy)
			bl, br := ctr.sub(hx).add(hy), ctr.add(hx).add(hy)
			if flipped { // seen from behind: left and right swap so the back reads right
				it.faces = append(it.faces, whole(a.backImg(g), tr, tl, br, bl, bright))
			} else {
				it.faces = append(it.faces, whole(img, tl, tr, bl, br, bright))
			}
		}
		it.z = ctr.z
		if wheel { // all flat on the screen: draw the front one last
			it.z = 1 - cos
		}
		items = append(items, it)
	}
	slices.SortFunc(items, func(p, q item) int { return cmp.Compare(q.z, p.z) }) // far first

	if refl > 0 { // mirror images first, so every box stands in front of them
		floor := front.y + bh/2
		for _, it := range items {
			fs, ka, ic := it.faces, it.solidA(), it.camOr(c)
			if it.over != nil {
				fs = append(slices.Clone(fs), *it.over)
			}
			for fi, f := range fs {
				if f.bl.y < floor-0.5 { // only faces standing on the floor (not lids)
					continue
				}
				k := ka
				if fi == len(it.faces) { // the pre-drawn box's own reflection
					k = it.overA
				}
				drawReflection(clip, ic, f, floor, refl, k)
			}
		}
	}
	hits := make([]hitRect, 0, len(items))
	for _, it := range items {
		var x0, y0, x1, y1 float64
		ka, ic := it.solidA(), it.camOr(c)
		for _, f := range it.faces {
			x0, y0, x1, y1 = drawQuad(clip, ic, f, func(float64) float32 { return ka }) // the front face is last: its bounds are the hit area
		}
		if it.over != nil {
			drawQuad(clip, ic, *it.over, func(float64) float32 { return it.overA })
		}
		if ow := a.px(ring.Outline); ow > 0 && it.near > 0.5 && !isFolder(a.gameAt(a.shown[it.i])) {
			a.focusRing(clip, x0, y0, x1-x0, y1-y0, ow, (it.near-0.5)*2)
		}
		hits = append(hits, hitRect{i: it.i, k: it.k, x: x0, y: y0, w: x1 - x0, h: y1 - y0})
	}
	if a.ringLabels() { // each sort group's name over its first box, smaller further round the ring
		for _, h := range hits {
			if a.groupStart(h.i) {
				f := &text.GoTextFace{Source: a.font.Source, Size: math.Min(h.w*0.3, a.px(th.FontSize*2.4))}
				tw, lh := measure(a.keys[h.i], f)
				x, y := h.x+(h.w-tw)/2, max(h.y-lh-a.px(8), top) // a zoomed-in box pushes it down over its top, not out of view
				a.drawKeyAt(clip, a.keys[h.i], f, x, y)
			}
		}
	}
	slices.Reverse(hits) // nearest first, so clicks pick the box on top
	a.rects = append(a.rects, hits...)
}

// focusRing draws the accent outline ow wide around the front game's x, y, w, h, with a soft
// glow outside it, at strength k (0..1) so it fades in as the game turns to the front.
func (a *app) focusRing(dst *ebiten.Image, x, y, w, h, ow, k float64) {
	r := a.px(3)                // nearly square: crisp, as the pictures' own corners
	for g := 3.0; g >= 1; g-- { // the glow: a tight halo, fainter going out
		e := ow * (g + 0.5)
		strokeRound(dst, x-e, y-e, w+2*e, h+2*e, r+e, ow, dim(a.th.Accent, uint8(k*float64(48-12*g))))
	}
	strokeRound(dst, x-ow/2, y-ow/2, w+ow, h+ow, r, ow, dim(a.th.Accent, uint8(255*k)))
}

// drawReflection mirrors face f, standing on the floor line, below it: its bottom 40% upside
// down, fading out from refl·k opacity.
func drawReflection(dst *ebiten.Image, c cam, f face, floor, refl float64, k float32) {
	m := func(p v3) v3 { return v3{p.x, 2*floor - p.y, p.z} }
	mf := f
	mf.tl, mf.tr = f.bl, f.br
	mf.bl, mf.br = m(lerp3(f.bl, f.tl, 0.4)), m(lerp3(f.br, f.tr, 0.4))
	mf.v0, mf.v1 = f.v1, f.v1-(f.v1-f.v0)*0.4
	drawQuad(dst, c, mf, func(v float64) float32 { return float32(refl*(1-v)) * k })
}

// solidA is the opacity of the item's own faces: a turning box fades out in the second half
// of the pre-drawn box fading in, as that one doesn't cover all of it.
func (it item) solidA() float32 {
	if it.over == nil {
		return 1
	}
	return min(1, 2*(1-it.overA))
}

func (it item) camOr(c cam) cam {
	if it.cam != nil {
		return *it.cam
	}
	return c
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
