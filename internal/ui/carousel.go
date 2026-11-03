package ui

import (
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

func (a *app) drawCarousel(dst *ebiten.Image) {
	n := len(a.shown)
	if n == 0 {
		return
	}
	th, ring := a.th, a.th.Ring
	cx0, cx1 := a.content()
	top, bottom := a.gridTop(), a.gridBottom()
	clip := dst.SubImage(rect(cx0, top-a.px(4), cx1, bottom)).(*ebiten.Image)
	bw, bh := a.px(th.Shelf.BoxW), a.px(th.Shelf.BoxH)
	refl := math.Min(math.Max(ring.Reflection, 0), 1)
	avail := bottom - top
	// fill the height (box_width / box_height set the shape), so it reads from the couch
	f := avail * 0.62 / (bh * (1.08 + 0.4*refl))
	bw, bh = bw*f, bh*f
	r := a.px(ring.Radius) * bh / a.px(th.Shelf.BoxH)
	dist := r * 1.8 // camera distance from the front of the ring
	step := ring.Spacing * math.Pi / 180
	mid := top + (avail-bh*(1+0.4*refl))/2 + bh*0.54 // eye height: the front box's centre
	cx := (cx0 + cx1) / 2

	type item struct {
		i, k   int
		z      float64
		x0, z0 float64 // the box face runs from (x0, z0) to (x1, z1) on the floor plan
		x1, z1 float64
		img    *ebiten.Image
	}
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
		x, z := r*math.Sin(ang), r*(1-math.Cos(ang))
		it := item{i: i, k: base + k - int(math.Round(a.carTarget)), z: z}
		if b := a.artFor(g); ring.Art == "box3d" && b.box3d != nil {
			// already drawn in 3D: face the camera, keep its own shape
			it.img = b.box3d
			s := it.img.Bounds()
			hw := bh * float64(s.Dx()) / float64(s.Dy()) / 2
			it.x0, it.z0, it.x1, it.z1 = x-hw, z, x+hw, z
		} else {
			// a flat cover turns with the ring, tangent to it
			it.img = a.coverImg(g)
			c, s := math.Cos(ang)*bw/2, math.Sin(ang)*bw/2
			it.x0, it.z0, it.x1, it.z1 = x-c, z-s, x+c, z+s
		}
		items = append(items, it)
	}
	slices.SortFunc(items, func(p, q item) int { return int(math.Copysign(1, q.z-p.z)) }) // far first

	hits := make([]hitRect, 0, len(items))
	for _, it := range items {
		bright := 1 - 0.55*it.z/(2*r)
		x0, y0, x1, y1 := drawPanel(clip, it.img, cx, mid, dist, bh/2, it.x0, it.z0, it.x1, it.z1, bright, refl)
		hits = append(hits, hitRect{i: it.i, k: it.k, x: x0, y: y0, w: x1 - x0, h: y1 - y0})
	}
	slices.Reverse(hits) // nearest first, so clicks pick the box on top
	a.rects = append(a.rects, hits...)
}

// drawPanel draws img as an upright panel standing between floor-plan points (x0, z0) and
// (x1, z1) (z is depth away from the front), hh tall each way from eye height, in perspective.
// It is cut into vertical strips, each projected on its own, so the texture doesn't kink.
// refl > 0 adds a mirror image below that fades out. Returns the panel's screen bounds.
func drawPanel(dst, img *ebiten.Image, cx, mid, dist, hh, x0, z0, x1, z1, bright, refl float64) (minX, minY, maxX, maxY float64) {
	const strips = 12
	b := img.Bounds()
	iw, ih := float64(b.Dx()), float64(b.Dy())
	var vs []ebiten.Vertex
	var is []uint16
	minX, minY, maxX, maxY = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	shade := float32(bright)
	quad := func(base uint16) {
		for s := uint16(0); s < strips; s++ {
			p := base + s*2
			is = append(is, p, p+1, p+2, p+1, p+3, p+2)
		}
	}
	for pass := range 2 {
		if pass == 1 && refl <= 0 {
			break
		}
		start := uint16(len(vs))
		for s := 0; s <= strips; s++ {
			u := float64(s) / strips
			x, z := x0+(x1-x0)*u, z0+(z1-z0)*u
			k := dist / (dist + z)
			sx := cx + x*k
			yt, yb := mid-hh*k, mid+hh*k
			srcX := float32(float64(b.Min.X) + iw*u)
			if pass == 0 {
				minX, maxX = math.Min(minX, sx), math.Max(maxX, sx)
				minY, maxY = math.Min(minY, yt), math.Max(maxY, yb)
				vs = append(vs,
					ebiten.Vertex{DstX: float32(sx), DstY: float32(yt), SrcX: srcX, SrcY: float32(b.Min.Y), ColorR: shade, ColorG: shade, ColorB: shade, ColorA: 1},
					ebiten.Vertex{DstX: float32(sx), DstY: float32(yb), SrcX: srcX, SrcY: float32(b.Max.Y), ColorR: shade, ColorG: shade, ColorB: shade, ColorA: 1})
				continue
			}
			// mirror: the bottom 40% of the image, upside down, fading to nothing
			gap := hh * k * 0.03
			vs = append(vs,
				ebiten.Vertex{DstX: float32(sx), DstY: float32(yb + gap), SrcX: srcX, SrcY: float32(b.Max.Y), ColorR: shade, ColorG: shade, ColorB: shade, ColorA: float32(refl)},
				ebiten.Vertex{DstX: float32(sx), DstY: float32(yb + gap + (yb-yt)*0.4), SrcX: srcX, SrcY: float32(float64(b.Max.Y) - ih*0.4), ColorR: shade, ColorG: shade, ColorB: shade, ColorA: 0})
		}
		quad(start)
	}
	dst.DrawTriangles(vs, is, img, &ebiten.DrawTrianglesOptions{Filter: ebiten.FilterLinear})
	return
}

// updateCarousel turns the ring: ←/→ (and ↑/↓) one box, PgUp/PgDn five, the mouse wheel by
// notches. It wraps around, so there is no first or last box. Home/End jump to the ends of the list.
func (a *app) updateCarousel(in nav) {
	switch {
	case in.right, in.down:
		a.spin(1)
	case in.left, in.up:
		a.spin(-1)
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
	_, wy := ebiten.Wheel()
	a.wheelAcc += wy
	for ; a.wheelAcc >= 1; a.wheelAcc-- { // touchpads send fractions of a notch
		a.spin(-1)
	}
	for ; a.wheelAcc <= -1; a.wheelAcc++ {
		a.spin(1)
	}
}
