package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

// hitRect is where item i was drawn last frame, for mouse picking.
type hitRect struct {
	i, k       int // k: carousel slots from the front, so a click can turn the ring that far
	x, y, w, h float64
}

func (a *app) shelf() bool { return a.th.Layout != theme.Grid }

// Geometry, all in device pixels.
func (a *app) gridTop() float64 { return a.px(a.th.Pad*2 + a.th.FontSize*1.6) }
func (a *app) gridBottom() float64 {
	b := a.statusTop()
	if _, y, _, _, ok := a.paneRect(); ok && a.th.Pane.Position == theme.PaneBottom {
		b = y - a.px(a.th.Pad)/2
	}
	if a.shelf() {
		b -= a.px(a.th.FontSize * 2.4) // caption with the selected game's name
	}
	return b
}

// headroom is the space above a shelf's boxes, so the selected one can rise.
func (a *app) headroom() float64 { return a.px(a.th.Shelf.Lift + 14) }

func (a *app) rowH() float64 {
	if !a.shelf() {
		return a.px(a.th.TileH + a.th.Gap)
	}
	return a.headroom() + a.px(a.th.Shelf.BoxH+a.th.Shelf.PlankH+18)
}

// stepX is the horizontal distance between closed items.
func (a *app) stepX() float64 {
	switch a.th.Layout {
	case theme.Spines:
		return a.px(a.th.Shelf.SpineW + a.th.Shelf.Gap)
	case theme.Fronts:
		return a.px(a.th.Shelf.BoxW + a.th.Shelf.Gap)
	}
	return a.px(a.th.TileW + a.th.Gap)
}

// openExtra is how much wider than a spine a turning box can get.
func (a *app) openExtra() float64 {
	if a.th.Layout != theme.Spines {
		return 0
	}
	s := a.th.Shelf
	return a.px(math.Hypot(s.SpineW, s.BoxW) - s.SpineW)
}

func (a *app) gap() float64 {
	if a.shelf() {
		return a.px(a.th.Shelf.Gap)
	}
	return a.px(a.th.Gap)
}

func (a *app) computeCols() int {
	x0, x1 := a.content()
	usable := x1 - x0 - a.px(a.th.Pad*2) - a.openExtra() + a.gap()
	return max(int(usable/a.stepX()), 1)
}

func (a *app) visibleRows() int {
	return max(int((a.gridBottom()-a.gridTop())/a.rowH()), 1)
}

func (a *app) clampScroll(s float64) float64 {
	rows := (len(a.shown) + a.cols - 1) / a.cols
	maxS := math.Max(float64(rows)*a.rowH()-(a.gridBottom()-a.gridTop()), 0)
	return math.Min(math.Max(s, 0), maxS)
}

func (a *app) ensureVisible() {
	top := float64(a.sel/a.cols) * a.rowH()
	view := a.gridBottom() - a.gridTop()
	if top < a.scroll {
		a.scroll = top
	} else if top+a.rowH() > a.scroll+view {
		a.scroll = top + a.rowH() - view
	}
	a.scroll = a.clampScroll(a.scroll)
}

// hit returns what is under the cursor, or nil.
func (a *app) hit(cx, cy int) *hitRect {
	x, y := float64(cx), float64(cy)
	for i, r := range a.rects {
		if x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h {
			return &a.rects[i]
		}
	}
	return nil
}

// animate eases the selected box open and the others closed. Caller holds a.mu.
func (a *app) animate() {
	if a.bgFade = math.Min(a.bgFade+0.06, 1); a.bgFade == 1 {
		a.bgPrev = nil
	}
	a.carPos += (a.carTarget - a.carPos) * 0.18
	if math.Abs(a.carTarget-a.carPos) < 0.001 {
		a.carPos = a.carTarget
	}
	if a.open == nil {
		a.open = map[int]float64{}
	}
	if len(a.shown) > 0 {
		if _, ok := a.open[a.sel]; !ok {
			a.open[a.sel] = 0
		}
	}
	for i, t := range a.open {
		target := 0.0
		if i == a.sel {
			target = 1
		}
		t += (target - t) * 0.22
		if target == 0 && t < 0.005 {
			delete(a.open, i)
			continue
		}
		a.open[i] = t
	}
}

func ease(t float64) float64 { return t * t * (3 - 2*t) }

func (a *app) Draw(screen *ebiten.Image) {
	a.mu.Lock()
	defer a.mu.Unlock()
	th := a.th
	a.font.Size, a.small.Size = a.px(th.FontSize), a.px(th.SmallSize)
	a.cols = a.computeCols()

	canvas := screen
	fx := th.Effects.Vignette > 0 || th.Effects.Scanlines > 0
	if fx {
		if a.canvas == nil || a.canvas.Bounds().Dx() != a.w || a.canvas.Bounds().Dy() != a.h {
			if a.canvas != nil {
				a.canvas.Deallocate()
			}
			a.canvas = ebiten.NewImage(a.w, a.h)
		}
		canvas = a.canvas
	}

	a.drawBackground(canvas)
	a.rects = a.rects[:0]
	if a.carousel() {
		a.drawCarousel(canvas)
	} else if a.shelf() {
		a.drawShelves(canvas)
	} else {
		a.drawGrid(canvas)
	}
	a.drawChrome(canvas)
	a.drawPane(canvas)
	if a.playing != nil {
		a.drawLaunch(canvas, *a.playing)
	}
	if fx {
		a.drawFX(screen, canvas)
	}
	if a.menu.open {
		a.drawMenu(screen)
	}
}

func (a *app) drawBackground(dst *ebiten.Image) {
	th, bg := a.th, a.th.Back
	switch {
	case a.bgImg != nil:
		drawFit(dst, a.bgImg, bg.Fit, 1)
	case a.shelf():
		const bands = 48
		bh := float64(a.h) / bands
		for i := range bands {
			vector.FillRect(dst, 0, float32(float64(i)*bh), float32(a.w), float32(bh+1), lerp(th.WallTop, th.Wall, float64(i)/(bands-1)), false)
		}
	default:
		dst.Fill(th.Bg)
	}
	if len(bg.GameArt) > 0 && len(a.shown) > 0 {
		if img := a.artFor(a.lib.Games[a.shown[a.sel]]).bg; img != a.bgCur {
			a.bgPrev, a.bgCur, a.bgFade = a.bgCur, img, 0 // cross-fade to the new game's art
		}
	}
	t := float32(ease(a.bgFade))
	if a.bgPrev != nil {
		drawFit(dst, a.bgPrev, "cover", 1-t)
	}
	if a.bgCur != nil {
		drawFit(dst, a.bgCur, "cover", t)
	}
	if bg.Dim > 0 && (a.bgImg != nil || a.bgCur != nil || a.bgPrev != nil) {
		vector.FillRect(dst, 0, 0, float32(a.w), float32(a.h), dim(black, uint8(255*bg.Dim)), false)
	}
}

// drawFit draws img over all of dst at opacity alpha, filling it as fit says (theme.BackFits).
func drawFit(dst, img *ebiten.Image, fit string, alpha float32) {
	w, h := float64(dst.Bounds().Dx()), float64(dst.Bounds().Dy())
	b := img.Bounds()
	iw, ih := float64(b.Dx()), float64(b.Dy())
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.ColorScale.ScaleAlpha(alpha)
	sx, sy := math.Max(w/iw, h/ih), 0.0 // cover
	switch fit {
	case "tile":
		for y := 0.0; y < h; y += ih {
			for x := 0.0; x < w; x += iw {
				op.GeoM.Reset()
				op.GeoM.Translate(x, y)
				dst.DrawImage(img, op)
			}
		}
		return
	case "stretch":
		sx, sy = w/iw, h/ih
	case "contain":
		sx = math.Min(w/iw, h/ih)
	case "center":
		sx = 1
	}
	if sy == 0 {
		sy = sx
	}
	op.GeoM.Scale(sx, sy)
	op.GeoM.Translate((w-iw*sx)/2, (h-ih*sy)/2)
	dst.DrawImage(img, op)
}

// drawChrome draws the search bar, the selected-game caption and the status line.
func (a *app) drawChrome(dst *ebiten.Image) {
	th := a.th
	pad := a.px(th.Pad)
	vector.FillRect(dst, float32(pad), float32(pad), float32(float64(a.w)-2*pad), float32(a.px(th.FontSize*1.6)), th.Panel, false)
	q, col := a.query, th.Text
	if q == "" {
		q, col = "Type to search…", th.Dim
	} else if (time.Now().UnixMilli()/500)%2 == 0 {
		q += "|"
	}
	a.drawText(dst, q, a.font, pad+a.px(10), pad+a.px(th.FontSize*0.3), col)
	count := fmt.Sprintf("%d / %d", len(a.shown), len(a.lib.Games))
	cw, _ := measure(count, a.small)
	a.drawText(dst, count, a.small, float64(a.w)-pad-a.px(10)-cw, pad+a.px(th.FontSize*0.45), th.Dim)

	if a.shelf() && len(a.shown) > 0 {
		g := a.lib.Games[a.shown[a.sel]]
		y := a.gridBottom() + a.px(th.FontSize*0.5)
		x0, x1 := a.content()
		name := wrap(g.Name, a.font, x1-x0-2*pad, 1)
		if len(name) > 0 {
			nw, _ := measure(name[0], a.font)
			a.drawText(dst, name[0], a.font, x0+(x1-x0-nw)/2, y, th.Text)
		}
		lw, _ := measure(sourceLabel(g), a.small)
		a.drawText(dst, sourceLabel(g), a.small, x0+(x1-x0-lw)/2, y+a.px(th.FontSize*1.3), th.Accent)
	}

	st := a.status
	if st == "" {
		st = "Enter/double-click: play   Arrows/wheel: move   Esc: clear search   Tab/right-click: settings   F2: manual   F3: video   F5: rescan   F11: fullscreen"
	}
	a.drawText(dst, st, a.small, pad, float64(a.h)-a.px(th.SmallSize*1.7), th.Dim)
}

func (a *app) drawGrid(dst *ebiten.Image) {
	th := a.th
	cx0, cx1 := a.content()
	clip := dst.SubImage(rect(cx0, a.gridTop()-a.px(4), cx1, a.gridBottom())).(*ebiten.Image)
	tw, tht := a.px(th.TileW), a.px(th.TileH)
	used := float64(a.cols)*a.stepX() - a.gap()
	left := cx0 + (cx1-cx0-used)/2
	for i, gi := range a.shown {
		x := left + float64(i%a.cols)*a.stepX()
		y := a.gridTop() + float64(i/a.cols)*a.rowH() - a.scroll
		if y+tht < a.gridTop() || y > a.gridBottom() {
			continue
		}
		a.rects = append(a.rects, hitRect{i: i, x: x, y: y, w: tw, h: tht})
		g := a.lib.Games[gi]
		bg := th.Tile
		if i == a.sel {
			bg = th.TileSel
		}
		vector.FillRect(clip, float32(x), float32(y), float32(tw), float32(tht), bg, false)
		if i == a.sel {
			vector.StrokeRect(clip, float32(x), float32(y), float32(tw), float32(tht), float32(a.px(3)), th.Accent, false)
		}
		lineH := a.px(th.FontSize * 1.3)
		for li, line := range wrap(g.Name, a.font, tw-a.px(20), 3) {
			a.drawText(clip, line, a.font, x+a.px(10), y+a.px(12)+float64(li)*lineH, th.Text)
		}
		a.drawText(clip, sourceLabel(g), a.small, x+a.px(10), y+tht-a.px(th.SmallSize*1.8), th.Dim)
	}
}

func (a *app) drawShelves(dst *ebiten.Image) {
	th, s := a.th, a.th.Shelf
	cx0, cx1 := a.content()
	clip := dst.SubImage(rect(cx0, a.gridTop()-a.px(4), cx1, a.gridBottom())).(*ebiten.Image)
	bw, bh, sw := a.px(s.BoxW), a.px(s.BoxH), a.px(s.SpineW)
	capacity := float64(a.cols)*a.stepX() - a.gap() + a.openExtra()
	left := cx0 + (cx1-cx0-capacity)/2
	rows := (len(a.shown) + a.cols - 1) / a.cols
	// Keep drawing empty planks to the bottom of the view, so it reads as a bookcase.
	shelves := max(rows, int(math.Ceil((a.gridBottom()-a.gridTop()+a.scroll)/a.rowH())))

	for row := range shelves {
		top := a.gridTop() + float64(row)*a.rowH() - a.scroll
		if top+a.rowH() < a.gridTop() || top > a.gridBottom() {
			continue
		}
		base := top + a.headroom() + bh // where boxes stand
		a.drawPlank(clip, base)

		// Lay out the row; the open box is drawn last so it sits on top.
		type placed struct {
			i     int
			x, t  float64
			theta float64
		}
		var items []placed
		x := left
		for i := row * a.cols; i < min((row+1)*a.cols, len(a.shown)); i++ {
			t := ease(a.open[i])
			p := placed{i: i, x: x, t: t}
			w := bw
			if th.Layout == theme.Spines {
				p.theta = t * math.Pi / 2
				w = sw*math.Cos(p.theta) + bw*math.Sin(p.theta)
			}
			items = append(items, p)
			x += w + a.gap()
		}
		for k := range items {
			if items[k].i == a.sel && k != len(items)-1 {
				items = append(items[:k:k], append(items[k+1:], items[k])...)
				break
			}
		}
		for _, p := range items {
			g := a.lib.Games[a.shown[p.i]]
			y := base - bh - a.px(s.Lift)*p.t
			if th.Layout == theme.Spines {
				ws := sw * math.Cos(p.theta)
				wf := bw * math.Sin(p.theta)
				a.shadow(clip, p.x, base, ws+wf, p.t)
				if ws > 0.5 {
					drawFace(clip, a.spineImg(g), p.x, y, ws, bh, 1-0.45*math.Sin(p.theta))
				}
				if wf > 0.5 {
					drawFace(clip, a.coverImg(g), p.x+ws, y, wf, bh, 0.55+0.45*math.Sin(p.theta))
				}
				a.rects = append(a.rects, hitRect{i: p.i, x: p.x, y: y, w: math.Max(ws+wf, sw), h: bh})
				continue
			}
			// Fronts: the selected box rises and grows a little, others are dimmed.
			sc := 1 + 0.06*p.t
			w, h := bw*sc, bh*sc
			bx := p.x - (w-bw)/2
			by := base - h - a.px(s.Lift)*p.t
			a.shadow(clip, bx, base, w, p.t)
			drawFace(clip, a.coverImg(g), bx, by, w, h, 0.78+0.22*p.t)
			if p.t > 0.02 {
				vector.StrokeRect(clip, float32(bx), float32(by), float32(w), float32(h), float32(a.px(3)), dim(th.Accent, uint8(255*p.t)), true)
			}
			a.rects = append(a.rects, hitRect{i: p.i, x: bx, y: by, w: w, h: h})
		}
	}
}

// drawPlank draws a shelf board whose top surface is at y.
func (a *app) drawPlank(dst *ebiten.Image, y float64) {
	th := a.th
	x0, x1 := a.content()
	x0, x1 = x0+a.px(th.Pad), x1-a.px(th.Pad)
	ph := a.px(th.Shelf.PlankH)
	// shadow cast on the wall behind the boxes
	vector.FillRect(dst, float32(x0), float32(y-a.px(8)), float32(x1-x0), float32(a.px(8)), dim(black, 0x30), false)
	if a.plankImg != nil {
		b := a.plankImg.Bounds()
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale((x1-x0)/float64(b.Dx()), ph/float64(b.Dy()))
		op.GeoM.Translate(x0, y)
		op.Filter = ebiten.FilterLinear
		dst.DrawImage(a.plankImg, op)
	} else {
		vector.FillRect(dst, float32(x0), float32(y), float32(x1-x0), float32(ph), th.Plank, false)
		vector.FillRect(dst, float32(x0), float32(y), float32(x1-x0), float32(a.px(3)), th.PlankEdge, false)
		for k, f := range []float64{0.35, 0.55, 0.8} { // wood grain
			vector.StrokeLine(dst, float32(x0), float32(y+ph*f), float32(x1), float32(y+ph*f+float64(k%2)*a.px(1)), float32(a.px(1)), dim(black, 0x22), true)
		}
	}
	// soft shadow under the board
	for k := range 4 {
		vector.FillRect(dst, float32(x0), float32(y+ph+float64(k)*a.px(3)), float32(x1-x0), float32(a.px(3)), dim(black, uint8(0x50-k*0x12)), false)
	}
}

// shadow is the dark patch a box casts on the plank; it fades as the box lifts.
func (a *app) shadow(dst *ebiten.Image, x, base, w, t float64) {
	alpha := uint8(0x60 * (1 - 0.5*t))
	vector.FillRect(dst, float32(x+a.px(2)), float32(base), float32(w), float32(a.px(5)), dim(black, alpha), false)
}

// drawFace draws img stretched into the w×h rectangle at (x, y), dimmed by bright (0..1).
func drawFace(dst, img *ebiten.Image, x, y, w, h, bright float64) {
	b := img.Bounds()
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(w/float64(b.Dx()), h/float64(b.Dy()))
	op.GeoM.Translate(x, y)
	op.ColorScale.Scale(float32(bright), float32(bright), float32(bright), 1)
	op.Filter = ebiten.FilterLinear
	dst.DrawImage(img, op)
}

func lerp(a, b theme.Color, t float64) theme.Color {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return theme.Color{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: f(a.A, b.A)}
}

var black = theme.Color{A: 255}

// drawLaunch covers the shelf with the game's box while ScummVM starts and runs,
// so the hand-over to the fullscreen game (and back) has no flash of the shelf UI.
func (a *app) drawLaunch(dst *ebiten.Image, g library.Game) {
	th := a.th
	vector.FillRect(dst, 0, 0, float32(a.w), float32(a.h), dim(th.Bg, 0xf0), false)
	cover := a.coverImg(g)
	h := float64(a.h) * 0.55
	w := h * th.Shelf.BoxW / th.Shelf.BoxH
	x, y := (float64(a.w)-w)/2, float64(a.h)*0.14
	vector.FillRect(dst, float32(x+a.px(10)), float32(y+a.px(14)), float32(w), float32(h), dim(black, 0x70), false) // drop shadow
	drawFace(dst, cover, x, y, w, h, 1)
	line := y + h + a.px(th.FontSize*1.6)
	name := wrap(g.Name, a.font, float64(a.w)-a.px(th.Pad*4), 1)
	if len(name) > 0 {
		nw, _ := measure(name[0], a.font)
		a.drawText(dst, name[0], a.font, (float64(a.w)-nw)/2, line, th.Text)
	}
	st := a.status
	sw, _ := measure(st, a.small)
	a.drawText(dst, st, a.small, (float64(a.w)-sw)/2, line+a.px(th.FontSize*1.8), th.Accent)
}
