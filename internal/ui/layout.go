package ui

import (
	"cmp"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

// hitRect is where item i was drawn last frame, for mouse picking.
type hitRect struct {
	i, k       int // k: carousel slots from the front, so a click can turn the ring that far
	x, y, w, h float64
}

func (a *app) shelf() bool { return a.th.Layout != theme.Grid && !a.list() }

func (a *app) list() bool { return a.th.Layout == theme.Rows }

// captionScale enlarges the theme's caption_size for the selected game's name, so it stands out.
const captionScale = 1.6

// Geometry, all in device pixels.
func (a *app) gridTop() float64 {
	if y, ok := a.paneBelow(); ok {
		return y + a.px(a.th.Pad)
	}
	return a.px(a.th.Pad*2 + a.th.FontSize*1.6) // under the search bar
}

// paneBelow is where a top pane ends, outside the item view; ok is false without one.
func (a *app) paneBelow() (float64, bool) {
	if a.th.Pane.Position != theme.PaneTop || a.detail {
		return 0, false
	}
	_, y, _, h, ok := a.sidePane()
	return y + h, ok
}

func (a *app) gridBottom() float64 {
	b := a.statusTop()
	if _, y, _, _, ok := a.sidePane(); ok && a.th.Pane.Position == theme.PaneBottom {
		b = y - a.px(a.th.Pad)/2
	}
	if a.shelf() && a.th.CaptionAs != "none" {
		b -= a.px(a.th.Caption*captionScale*1.6 + a.th.SmallSize*1.6) // caption with the selected game's name, on its plate
	}
	return b
}

// headroom is the space above a shelf's boxes, so the selected one can rise.
func (a *app) headroom() float64 {
	s := a.box()
	return a.px(s.Lift + 14*min(a.boxK, 1) + (a.th.Box.Zoom-1)*s.BoxH) // and room to grow by zoom
}

func (a *app) rowH() float64 {
	if a.list() { // zoom sizes the picture; the row still fits the name at the user's text size
		return a.px(max(a.th.FontSize/a.textK()*a.boxK*2.6, a.th.FontSize*1.8))
	}
	if !a.shelf() {
		return a.px(a.th.TileH*a.boxK + a.th.Gap)
	}
	s := a.box()
	return a.headroom() + a.px(a.boxTall()+s.PlankH+s.RowGap)
}

// boxTall is how tall a box on the shelves may be: the system's box, or on a landscape shelf
// holding Japanese releases as tall as that box is wide, as a Super Famicom box stands next
// to a SNES one, so their portrait boxes aren't shrunk to the landscape height.
func (a *app) boxTall() float64 {
	if s := a.box(); a.tall {
		return s.BoxW
	}
	return a.box().BoxH
}

// box is the theme's shelf box size, shaped like the system's boxes and grown by boxK.
func (a *app) box() theme.Shelf {
	s := a.th.Shelf
	switch library.BoxShape(a.system) {
	case "landscape": // the theme's portrait box laid on its side
		s.BoxW, s.BoxH = s.BoxH, s.BoxW
	case "square": // as big as the portrait box
		s.BoxW = math.Sqrt(s.BoxW * s.BoxH)
		s.BoxH = s.BoxW
	}
	s.BoxW, s.BoxH, s.SpineW = s.BoxW*a.boxK, s.BoxH*a.boxK, s.SpineW*a.boxK
	// Shrunk boxes (a phone) shrink the room around them too, or the gaps would outgrow the boxes.
	k := min(a.boxK, 1)
	s.Gap, s.Lift, s.PlankH, s.RowGap = s.Gap*k, s.Lift*k, s.PlankH*k, s.RowGap*k
	return s
}

// zoom is the library zoom in use, 0..1: the user's from settings, else the theme's.
func (a *app) zoom() float64 {
	if a.cfg != nil && a.cfg.Zoom >= 0 {
		return min(a.cfg.Zoom, 1)
	}
	return a.th.Zoom
}

// textK is the user's text size against the theme's (1 = the theme's).
func (a *app) textK() float64 {
	if a.cfg != nil && a.cfg.TextSize > 0 {
		return min(max(a.cfg.TextSize, 0.8), 2)
	}
	return 1
}

// scaleText sizes the theme's text by textK, apart from the library zoom (which sizes pictures).
func (a *app) scaleText() {
	k, b := a.textK(), a.thBase
	a.th.FontSize, a.th.SmallSize, a.th.Caption, a.th.Count.Size = b.FontSize*k, b.SmallSize*k, b.Caption*k, b.Count.Size*k
	a.th.Pane.TitleSz, a.th.Pane.TextSz = b.Pane.TitleSz*k, b.Pane.TextSz*k
}

// fitShelf grows shelf boxes (up to 2×) while the whole library still fits on screen, so a
// small collection fills the shelves instead of leaving them empty. Based on the library size,
// not the search results, so boxes don't jump while typing. Zoom then grows boxes and grid
// tiles from there towards the biggest that still puts three on a row (and a row in the view).
func (a *app) fitShelf() {
	old := a.boxK
	defer func() {
		if a.boxK != old {
			a.dropGenerated() // redraw generated boxes sharp at the new size
		}
	}()
	a.boxK = 1
	if a.carousel() {
		return
	}
	n, view := max(a.libTotal()+len(a.folders), 1), a.gridBottom()-a.gridTop() // folders stand on the shelves too
	if a.dividers() {
		n += a.nSlots() - len(a.shown) // and so do the sort groups' dividers
	}
	for i := 21; i <= 40 && a.shelf(); i++ { // 1.05× to 2× in 5% steps
		prev := a.boxK
		a.boxK = float64(i) / 20
		cols := a.colsWith(a.openExtra())
		if float64((n+cols-1)/cols)*a.rowH() > view {
			a.boxK = prev
			break
		}
	}
	z, minCols := a.zoom(), 3
	if !a.list() && (a.rowH() > view || a.colsWith(a.openExtra()) < 3) {
		// A small screen (a phone), or a wide pane: the theme's boxes don't fit a row, or
		// three to one, so they take the biggest size that does; zoom grows them from
		// there towards two to a row.
		for a.boxK > 0.2 && (a.rowH() > view || a.colsWith(a.openExtra()) < 3) {
			a.boxK -= 0.05
		}
		minCols = 2
	}
	if z <= 0 {
		return
	}
	if a.list() { // one column: zoom grows the rows' pictures, up to 3×
		a.boxK = 1 + 2*z
		return
	}
	lo, hi := a.boxK, a.boxK
	for a.boxK = lo + 0.05; a.boxK < 12 && a.colsWith(a.openExtra()) >= minCols && a.rowH() <= view; a.boxK += 0.05 {
		hi = a.boxK
	}
	a.boxK = lo + (hi-lo)*z
}

// stepX is the horizontal distance between closed items.
func (a *app) stepX() float64 {
	switch a.th.Layout {
	case theme.Spines:
		return a.px(a.box().SpineW + a.box().Gap)
	case theme.Fronts:
		return a.px(a.box().BoxW + a.box().Gap)
	}
	return a.px(a.th.TileW*a.boxK + a.th.Gap)
}

func (a *app) gap() float64 {
	if a.shelf() {
		return a.px(a.box().Gap)
	}
	return a.px(a.th.Gap)
}

// decorW is the room every shelf keeps for its decoration, with the gap beside it; 0 without decor.
func (a *app) decorW() float64 {
	if !a.shelf() || a.carousel() || len(a.th.Shelf.Decor) == 0 {
		return 0
	}
	return a.px(a.th.Shelf.DecorW*a.boxK) + a.gap()
}

func (a *app) computeCols() int { return a.colsWith(a.openExtra()) }

// colsWith is how many items fit a row that keeps reserve free: rows keep room for a spine
// turning open (openExtra), so the open box never pushes the row's ends off the shelf.
func (a *app) colsWith(reserve float64) int {
	if a.list() {
		return 1
	}
	x0, x1 := a.content()
	usable := x1 - x0 - a.px(a.th.Pad*2) - reserve + a.gap() - a.decorW()
	return max(int(usable/a.stepX()), 1)
}

// openExtra is how much wider than a spine a turning box can get, grown by the box's zoom.
func (a *app) openExtra() float64 {
	if a.th.Layout != theme.Spines {
		return 0
	}
	s := a.box()
	return a.px(math.Hypot(s.SpineW, s.BoxW)*a.th.Box.Zoom - s.SpineW)
}

func (a *app) visibleRows() int {
	return max(int((a.gridBottom()-a.gridTop())/a.rowH()), 1)
}

func (a *app) clampScroll(s float64) float64 {
	rows := (a.nSlots() + a.cols - 1) / a.cols
	maxS := math.Max(float64(rows)*a.rowH()-(a.gridBottom()-a.gridTop()), 0)
	return math.Min(math.Max(s, 0), maxS)
}

func (a *app) ensureVisible() {
	top := float64(a.slot(a.sel)/a.cols) * a.rowH()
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
	if a.scrollY += (a.scroll - a.scrollY) * 0.25; math.Abs(a.scroll-a.scrollY) < 0.5 {
		a.scrollY = a.scroll
	}
	want := 0.0 // the drawer slides in (1) or out (0)
	if a.drawer && a.opened {
		want = 1
	}
	if a.drawerT += (want - a.drawerT) * 0.25; math.Abs(want-a.drawerT) < 0.005 {
		a.drawerT = want
	}
	a.carPos += (a.carTarget - a.carPos) * 0.18
	if math.Abs(a.carTarget-a.carPos) < 0.001 {
		a.carPos = a.carTarget
	}
	if n := float64(a.sysN); n > 0 { // the systems ring and strip turn to sysSel the short way round
		d := float64(a.sysSel) - a.sysPos
		d -= n * math.Round(d/n)
		if a.sysPos += d * 0.18; math.Abs(d) < 0.001 {
			a.sysPos += d * 0.82
		}
	}
	id := ""
	if len(a.shown) > 0 {
		id = a.gameAt(a.shown[a.sel]).ID
	}
	if id != a.flipID { // a new box comes up front side first
		a.flipID, a.flipOn, a.flipT, a.flipAt = id, false, 0, time.Now()
	}
	if id != "" && time.Since(a.flipAt) > 150*time.Millisecond { // settled on it (held d-pad repeats are faster): get its art ready
		a.loadExtras(a.gameAt(a.shown[a.sel]))
	}
	target := 0.0
	if a.flipOn {
		target = 1
	}
	if a.flipT += (target - a.flipT) * 0.14; math.Abs(target-a.flipT) < 0.002 {
		a.flipT = target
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
			delete(a.openAsp, i)
			continue
		}
		a.open[i] = t
		if e, ok := a.openAsp[i]; ok {
			e[0] += (e[1] - e[0]) * 0.2
			a.openAsp[i] = e
		}
	}
}

// coverAspect is the width/height open box i is drawn with, easing towards its cover's to:
// when the real art arrives in another shape than the stand-in (a portrait Super Famicom
// cover on a landscape SNES shelf), the box reshapes instead of jumping. A box starts at its
// own shape. Caller holds a.mu.
func (a *app) coverAspect(i int, to float64) float64 {
	if a.openAsp == nil {
		a.openAsp = map[int][2]float64{}
	}
	e, ok := a.openAsp[i]
	if !ok {
		e[0] = to
	}
	e[1] = to
	a.openAsp[i] = e
	return e[0]
}

// fitShape is the biggest box of shape r (width/height) that fits maxW × maxH.
func fitShape(r, maxW, maxH float64) (w, h float64) {
	w = min(maxW, maxH*r)
	return w, w / max(r, 1e-6)
}

func ease(t float64) float64 { return t * t * (3 - 2*t) }

func (a *app) Draw(screen *ebiten.Image) {
	a.mu.Lock()
	defer a.mu.Unlock()
	th := a.th
	a.font.Size, a.small.Size = a.px(th.FontSize), a.px(th.SmallSize)
	a.countFace.Size = a.px(cmp.Or(th.Count.Size, th.SmallSize))
	k := 1.0
	if a.detail {
		k = 1.25 // the item view has room for bigger text
	}
	a.titleFace.Size, a.paneFace.Size, a.captionFace.Size = a.px(th.Pane.TitleSz*k), a.px(th.Pane.TextSz*k), a.px(th.Caption*captionScale)
	a.fitShelf()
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
	switch {
	case !a.opened:
		a.drawSystems(canvas)
	case a.detail: // the pane, drawn below, fills the window
	case a.carousel():
		a.drawCarousel(canvas)
	case a.shelf():
		a.drawShelves(canvas)
	case a.list():
		a.drawList(canvas)
	default:
		a.drawGrid(canvas)
	}
	if a.opened {
		a.drawChrome(canvas)
		a.drawPane(canvas)
		if !a.detail {
			a.drawKeyPop(canvas)
		}
	}
	if a.gal != nil {
		a.drawGallery(canvas)
	}
	if a.ask != nil {
		a.drawAsk(canvas)
	}
	if a.playing != nil {
		a.drawLaunch(canvas, *a.playing)
	}
	if fx {
		a.drawFX(screen, canvas)
	}
	if a.menu.open {
		a.drawMenu(screen)
	}
	a.drawBar(screen)
	if DevHUD {
		a.hud.frame(a)
		a.hud.draw(screen, a)
	}
}

// overArt reports whether a game's art is behind everything: text drawn straight on the
// background then needs a plate, as the theme's colours are made for its own background.
func (a *app) overArt() bool { return a.bgCur != nil || a.bgPrev != nil }

func (a *app) drawBackground(dst *ebiten.Image) {
	th, bg := a.th, a.th.Back
	switch {
	case a.bgImg != nil:
		drawFit(dst, a.bgImg, bg.Fit, 1)
	case a.shelf():
		dst.DrawImage(a.wallImg(), nil)
	default:
		dst.Fill(th.Bg)
	}
	img := a.bgCur // kept until the new game's art is in, so moving on doesn't flash
	if !a.opened {
		img = nil // the systems page has no game
	} else if len(bg.GameArt) > 0 && len(a.shown) > 0 {
		if b := a.artFor(a.gameAt(a.shown[a.sel])); b.extrasDone || b.bg != nil { // sent ahead of the rest
			img = b.bg
		}
	}
	if img != a.bgCur {
		a.bgPrev, a.bgCur, a.bgFade = a.bgCur, img, 0 // cross-fade to the new game's art
	}
	t := float32(ease(a.bgFade))
	if a.bgPrev != nil {
		drawFit(dst, a.bgPrev, "cover", 1-t)
	}
	if a.bgCur != nil {
		drawFit(dst, a.bgCur, "cover", t)
	}
	if bg.Dim > 0 && (a.bgImg != nil && a.opened || a.overArt()) { // the systems page shows the theme's picture as it is
		vector.FillRect(dst, 0, 0, float32(a.w), float32(a.h), dim(black, uint8(255*bg.Dim)), false)
	}
	if !a.opened { // no game art to look at: a soft light in the theme's accent behind the systems
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale(float64(a.w)*1.3/lampSize, float64(a.h)*1.3/lampSize)
		op.GeoM.Translate(-float64(a.w)*0.15, -float64(a.h)*0.1)
		op.ColorScale.ScaleWithColor(dim(th.Accent, 50))
		dst.DrawImage(a.lamp(), op)
	}
}

// wallImg is the shelf wall: its gradient, and the lamp over the shelves. It changes only
// with the window, the room the pane leaves and the theme, so it is painted once for those
// and copied each frame: one full-window layer a frame instead of two, which counts on a
// phone's GPU. Caller holds a.mu.
func (a *app) wallImg() *ebiten.Image {
	th := a.th
	x0, x1 := a.content()
	key := [4]float64{float64(a.w), float64(a.h), x0, x1}
	if a.wall != nil && a.wallFor == key {
		return a.wall
	}
	if a.wall != nil {
		a.wall.Deallocate()
	}
	a.wall, a.wallFor = ebiten.NewImage(max(a.w, 1), max(a.h, 1)), key
	const bands = 48
	bh := float64(a.h) / bands
	for i := range bands {
		vector.FillRect(a.wall, 0, float32(float64(i)*bh), float32(a.w), float32(bh+1), lerp(th.WallTop, th.Wall, float64(i)/(bands-1)), false)
	}
	if g := th.Effects.Glow; g > 0 { // a lamp over the shelves
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale((x1-x0)*1.3/lampSize, float64(a.h)*1.5/lampSize)
		op.GeoM.Translate(x0-(x1-x0)*0.15, -float64(a.h)*0.55)
		op.ColorScale.ScaleWithColor(dim(th.Accent, uint8(90*g)))
		a.wall.DrawImage(a.lamp(), op)
	}
	return a.wall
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

// drawHeader draws the library's top line at y: on the right the sort (a click turns it
// round), count (if not "") and a round search button; on the left the search field while
// searching (or always, see Config.SearchBar), else the system's name. With a top pane only
// the field and the right side show, over the games' top edge. Sets searchRect and sortRect.
func (a *app) drawHeader(dst *ebiten.Image, y float64, topPane bool, count string, countCol theme.Color) {
	th := a.th
	pad, h, in := a.px(th.Pad), a.px(th.FontSize*1.6), a.px(12)
	cx0, cx1 := a.content()
	mid := func(f *text.GoTextFace) float64 { _, lh := measure("Ag", f); return y + (h-lh)/2 } // text centred in the line
	// the search button
	bx := cx1 - pad - h
	a.searchRect = [4]float64{bx, y, h, h}
	open := a.searchOpen()
	if open {
		fillRound(dst, bx, y, h, h, h/2, th.Accent)
		magnifier(dst, bx+h/2, y+h/2, h*0.22, a.px(2), th.Panel)
	} else {
		fillRound(dst, bx, y, h, h, h/2, th.Panel)
		strokeRound(dst, bx, y, h, h, h/2, a.px(1), dim(th.Accent, 0x80))
		magnifier(dst, bx+h/2, y+h/2, h*0.22, a.px(2), th.Text)
	}
	// the sort and count pill
	label := tr(sortShort[a.sort])
	lw, _ := measure(label, a.small)
	aw := h * 0.32 // the arrow
	cwid, _ := measure(count, a.countFace)
	w := in + aw + a.px(6) + lw + in
	if count != "" {
		w += cwid + in
	}
	px := bx - a.px(8) - w
	a.sortRect = [4]float64{px, y, w, h}
	fillRound(dst, px, y, w, h, h/2, th.Panel)
	sortArrow(dst, px+in+aw/2, y+h/2, aw, sortUp(a.sort, a.cfg != nil && a.cfg.SortReverse), th.Accent)
	a.drawText(dst, label, a.small, px+in+aw+a.px(6), mid(a.small), th.Text)
	if count != "" {
		x := px + in + aw + a.px(6) + lw + in
		vector.FillRect(dst, float32(x-in/2), float32(y+h*0.25), float32(a.px(1)), float32(h*0.5), dim(th.Dim, 0x80), false)
		a.drawText(dst, count, a.countFace, x, mid(a.countFace), countCol)
	}
	// the search field, or the system's name
	x0, x1 := cx0+pad, px-a.px(8)
	x1 = max(x1, x0+h+in) // big text in a narrow window: squeezed, never turned inside out
	where := strings.TrimSuffix(a.sysInfo(a.system).Label+" › "+a.group, " › ")
	switch {
	case open:
		fillRound(dst, x0, y, x1-x0, h, h/2, th.Panel)
		strokeRound(dst, x0, y, x1-x0, h, h/2, a.px(1.5), dim(th.Accent, 0xc0))
		magnifier(dst, x0+h/2, y+h/2, h*0.2, a.px(1.6), th.Dim)
		q, col := a.query, th.Text
		if q == "" {
			q, col = trf("Search %s…", where), th.Dim
		}
		tx := x0 + h
		a.drawText(dst.SubImage(rect(tx, y, x1-in, y+h)).(*ebiten.Image), q, a.font, tx, mid(a.font), col)
		if qw, _ := measure(a.query, a.font); (time.Now().UnixMilli()/500)%2 == 0 && tx+qw < x1-in { // the caret, blinking
			vector.FillRect(dst, float32(tx+qw), float32(y+h*0.22), float32(a.px(1.5)), float32(h*0.56), th.Accent, false)
		}
	case !topPane:
		tw, _ := measure(where, a.font)
		tw = min(tw, x1-x0-2*in)
		fillRound(dst, x0, y, tw+2*in, h, h/2, th.Panel)
		a.drawText(dst.SubImage(rect(x0+in, y, x0+in+tw, y+h)).(*ebiten.Image), where, a.font, x0+in, mid(a.font), th.Text)
	}
}

// sortShort names each sort in the header, next to its arrow.
var sortShort = map[string]string{"": n("Name"), "year": n("Year"), "rating": n("Rating"), "genre": n("Genre"), "recent": n("Played")}

// searchOpen reports whether the search field shows: kept up in settings, opened, or holding a search.
func (a *app) searchOpen() bool {
	return a.searching || a.query != "" || a.cfg != nil && a.cfg.SearchBar
}

// openSearch shows the search field (on a host without a keyboard, its own text box), or
// closes an empty one. Caller holds a.mu.
func (a *app) openSearch() {
	switch {
	case TextInput != nil:
		a.search()
	case a.searching && a.query == "":
		a.searching = false
	default:
		a.searching = true
	}
}

// magnifier draws a search icon: a ring of radius r centred at (x, y) with its handle, lines w wide.
func magnifier(dst *ebiten.Image, x, y, r, w float64, c theme.Color) {
	ox, oy := x-r*0.25, y-r*0.25
	vector.StrokeCircle(dst, float32(ox), float32(oy), float32(r), float32(w), c, true)
	d := r * math.Sqrt2 / 2
	vector.StrokeLine(dst, float32(ox+d), float32(oy+d), float32(ox+d+r*0.75), float32(oy+d+r*0.75), float32(w*1.2), c, true)
}

// sortArrow draws a triangle s wide centred at (x, y), pointing up (values going up) or down.
func sortArrow(dst *ebiten.Image, x, y, s float64, up bool, c theme.Color) {
	t := s * 0.45 // half its height
	if !up {
		t = -t
	}
	var p vector.Path
	p.MoveTo(float32(x), float32(y-t))
	p.LineTo(float32(x+s/2), float32(y+t))
	p.LineTo(float32(x-s/2), float32(y+t))
	p.Close()
	vector.FillPath(dst, &p, nil, pathOpts(c))
}

// drawChrome draws the header (see drawHeader), the selected-game caption and the status line.
func (a *app) drawChrome(dst *ebiten.Image) {
	th := a.th
	pad := a.px(th.Pad)
	cx0, cx1 := a.content() // a full-height pane takes the window's side: the bars stay beside it
	barY, topPane := pad, false
	if y, ok := a.paneBelow(); ok { // a top pane: the header sits over the games' top edge
		barY, topPane = y+pad/2, true
	}
	count := strings.NewReplacer("{shown}", strconv.Itoa(a.shownGames()), "{total}", strconv.Itoa(a.libTotal())).Replace(th.Count.Format)
	cw, ch := measure(count, a.countFace)
	countCol, where := cmp.Or(th.CountCol, th.Dim), th.Count.Position
	if where == "caption" && (!a.shelf() || th.CaptionAs == "none") {
		where = "search" // grid has no caption
	}
	if where != "search" {
		count = ""
	}
	a.drawHeader(dst, barY, topPane, count, countCol)

	if a.shelf() && !a.detail && len(a.shown) > 0 && th.CaptionAs != "none" {
		g := a.gameAt(a.shown[a.sel])
		capSz := th.Caption * captionScale
		y := a.gridBottom() + a.px(capSz*0.3)
		x0, x1 := a.content()
		name, nw, shift := a.fitLine(a.title(g), a.captionFace, x1-x0-4*pad, true)
		if b := a.artFor(g); th.CaptionAs == "logo" && !isFolder(g) && (b.logo != nil || !b.extrasDone) {
			name = "" // its logo once loaded, not the name flashing first
			if b.logo != nil {
				lw, lh := fitIn(b.logo, (x1-x0)*0.6, a.px(capSz*1.9))
				drawFace(dst, b.logo, x0+(x1-x0-lw)/2, y+a.px(capSz*1.25)-lh, lw, lh, 1) // standing just above the source label
			}
		}
		if name != "" {
			_, nh := measure(name, a.captionFace)
			nx := x0 + (x1-x0-nw)/2
			// a plate keeps the name readable on any background image
			px, py := a.px(capSz*0.7), a.px(capSz*0.18)
			fillRound(dst, nx-px, y-py, nw+2*px, nh+2*py, (nh+2*py)/2, th.Panel)
			strokeRound(dst, nx-px, y-py, nw+2*px, nh+2*py, (nh+2*py)/2, a.px(1.5), dim(th.Accent, 0xb0))
			c := dst.SubImage(rect(nx-px/2, y-py, nx+nw+px/2, y+nh+py)).(*ebiten.Image) // a long name scrolls inside its plate
			a.drawText(c, name, a.captionFace, nx+shift, y, th.Text)
			a.drawText(c, name, a.captionFace, nx+shift+a.px(0.9), y, th.Text) // a second pass a hair right: bolder
		}
		lw, _ := measure(sourceLabel(g), a.small)
		a.drawText(dst, sourceLabel(g), a.small, x0+(x1-x0-lw)/2, y+a.px(capSz*1.35), th.Accent)
		if where == "caption" {
			a.drawText(dst, count, a.countFace, x1-pad-cw, y, countCol)
		}
	}

	tips := []tip{{hint("ok"), tr("double-click"), tr("play")}, {moves(), tr("wheel"), tr("move")}, {hint("back"), "", tr("clear search / back")}}
	if th.Box.Flip {
		tips = append(tips, tip{hint("flip"), tr("middle-click"), tr("flip box")})
	}
	st := a.statusLine(helpLine(append(tips, tip{hint("info"), tr("click info"), tr("full info")}, tip{hint("prevsys", "nextsys"), "", tr("system")},
		tip{hint("sort"), "", tr("sort")}, tip{hint("favorite"), "", tr("favorite")}, tip{hint("menu"), tr("right-click"), tr("settings")},
		tip{hint("manual"), "", tr("manual")}, tip{hint("video"), "", tr("video")}, tip{hint("pause"), "", tr("pause preview")},
		tip{hint("rescan"), "", tr("rescan folders")}, tip{hint("fullscreen"), "", tr("fullscreen")})...))
	stY, stW := float64(a.h)-a.px(th.SmallSize*1.7), cx1-cx0-2*pad-a.barWidth()
	if a.overArt() {
		top := stY - a.px(th.SmallSize*0.3)
		vector.FillRect(dst, float32(cx0), float32(top), float32(cx1-cx0), float32(float64(a.h)-top), th.Panel, false)
	}
	if where == "status" {
		a.drawText(dst, count, a.countFace, cx0+pad+stW-cw, stY+a.px(th.SmallSize)*1.2-ch, countCol) // bottom-aligned with the status text
		stW -= cw + a.px(16)
	}
	if w, _ := measure(st, a.small); w > stW { // wrap would also squash the hint line's spacing, so only when needed
		st = strings.Join(wrap(st, a.small, stW, 1), "")
	}
	a.drawText(dst, st, a.small, cx0+pad, stY, th.Dim)
}

func (a *app) drawGrid(dst *ebiten.Image) {
	th := a.th
	cx0, cx1 := a.content()
	clip := dst.SubImage(rect(cx0, a.gridTop()-a.px(4), cx1, a.gridBottom())).(*ebiten.Image)
	tw, tht := a.px(th.TileW*a.boxK), a.px(th.TileH*a.boxK)
	used := float64(a.cols)*a.stepX() - a.gap()
	left := cx0 + (cx1-cx0-used)/2
	row, rx := -1, 0.0
	place := func(p int, w float64) (x, y float64) { // place p (see slot), w wide, after the ones before it on its row
		if p/a.cols != row {
			row, rx = p/a.cols, left
		}
		x, rx = rx, rx+w+a.gap()
		return x, a.gridTop() + float64(row)*a.rowH() - a.scrollY
	}
	for i, gi := range a.shown {
		if a.dividers() && a.groupStart(i) {
			if x, y := place(a.slot(i)-1, a.divW()); y+tht >= a.gridTop() && y <= a.gridBottom() {
				a.drawDivider(clip, x, y+tht, a.divW(), tht, a.keys[i])
			}
		}
		x, y := place(a.slot(i), tw)
		if y+tht < a.gridTop() || y > a.gridBottom() {
			continue
		}
		a.rects = append(a.rects, hitRect{i: i, x: x, y: y, w: tw, h: tht})
		g := a.gameAt(gi)
		bg := th.Tile
		if i == a.sel {
			bg = th.TileSel
		}
		vector.FillRect(clip, float32(x), float32(y), float32(tw), float32(tht), bg, false)
		if i == a.sel {
			vector.StrokeRect(clip, float32(x), float32(y), float32(tw), float32(tht), float32(a.px(3)), th.Accent, false)
		}
		lineH := a.px(th.FontSize * 1.3)
		for li, line := range wrap(a.title(g), a.font, tw-a.px(20), 3) {
			a.drawText(clip, line, a.font, x+a.px(10), y+a.px(12)+float64(li)*lineH, th.Text)
		}
		a.drawText(clip, sourceLabel(g), a.small, x+a.px(10), y+tht-a.px(th.SmallSize*1.8), th.Dim)
		if isFolder(g) { // a big folder filling the tile's free space under the name
			fs := min(tht*0.45, tw*0.4)
			drawFolder(clip, x+tw-a.px(12)-fs*1.25, y+tht-a.px(12)-fs, fs*1.25, fs, th.Accent)
		}
	}
}

// drawList draws one entry per row: its cover (or a folder), its name and, at the right,
// where it is from (a folder: how many games it holds).
func (a *app) drawList(dst *ebiten.Image) {
	th := a.th
	cx0, cx1 := a.content()
	clip := dst.SubImage(rect(cx0, a.gridTop()-a.px(4), cx1, a.gridBottom())).(*ebiten.Image)
	x, w, rh := cx0+a.px(th.Pad), cx1-cx0-a.px(th.Pad*2), a.rowH()
	h, r, in := rh-a.px(4), a.px(8), a.px(6)
	for i, gi := range a.shown {
		y := a.gridTop() + float64(i)*rh - a.scrollY
		if y+rh < a.gridTop() || y > a.gridBottom() {
			if view := a.gridBottom() - a.gridTop(); y+rh >= a.gridTop()-view && y <= a.gridBottom()+view {
				a.preload(a.gameAt(gi)) // a screen ahead either way: its art is in by the time it scrolls in
			}
			continue
		}
		a.rects = append(a.rects, hitRect{i: i, x: x, y: y, w: w, h: h})
		g := a.gameAt(gi)
		if i == a.sel {
			fillRound(clip, x, y, w, h, r, th.TileSel)
			strokeRound(clip, x, y, w, h, r, a.px(2), th.Accent)
		} else {
			if a.overArt() {
				fillRound(clip, x, y, w, h, r, th.Panel)
			}
			if i%2 == 1 {
				fillRound(clip, x, y, w, h, r, dim(th.Tile, 0x90)) // zebra rows keep long lists readable
			}
		}
		side := h - 2*in // the picture's square
		if isFolder(g) {
			drawFolder(clip, x+in, y+in+side*0.1, side, side*0.8, th.Accent)
		} else if img := a.coverImg(g); img != nil {
			iw, ih := fitIn(img, side, side)
			drawFace(clip, img, x+in+(side-iw)/2, y+in+(side-ih)/2, iw, ih, 1)
		}
		label := sourceLabel(g)
		if isFolder(g) {
			label = trf("%d games", a.folderCount(g.Group))
		}
		lw, lh := measure(label, a.small)
		a.drawText(clip, label, a.small, x+w-a.px(12)-lw, y+(h-lh)/2, th.Dim)
		if a.groupStart(i) { // before the label
			kw, kh := a.keyTagSize(a.keys[i])
			a.drawKeyTag(clip, x+w-a.px(24)-lw-kw, y+(h-kh)/2, a.keys[i])
			lw += kw + a.px(12)
		}
		tx := x + in + side + a.px(12)
		if line, nw, shift := a.fitLine(a.title(g), a.font, x+w-a.px(28)-lw-tx, i == a.sel); line != "" {
			_, nh := measure(line, a.font)
			a.drawText(clip.SubImage(rect(tx, y, tx+nw, y+h)).(*ebiten.Image), line, a.font, tx+shift, y+(h-nh)/2, th.Text)
		}
	}
}

func (a *app) drawShelves(dst *ebiten.Image) {
	th, s := a.th, a.box()
	cx0, cx1 := a.content()
	clip := dst.SubImage(rect(cx0, a.gridTop()-a.px(4), cx1, a.gridBottom())).(*ebiten.Image)
	bw, bh, sw := a.px(s.BoxW), a.px(a.boxTall()), a.px(s.SpineW) // bh: the room boxes have, see boxTall
	closed := float64(a.cols)*a.stepX() - a.gap() + a.decorW()    // a full row with every box closed
	dw := a.decorW() - a.gap()
	rows := (a.nSlots() + a.cols - 1) / a.cols
	// Keep drawing empty planks to the bottom of the view, so it reads as a bookcase.
	shelves := max(rows, int(math.Ceil((a.gridBottom()-a.gridTop()+a.scrollY)/a.rowH())))
	hx, hy := -1.0, -1.0 // the mouse, while it is in use: the box under it stirs
	if time.Since(a.hoverAt) < 3*time.Second {
		cx, cy := cursorPos()
		hx, hy = float64(cx), float64(cy)
	}
	pulse := 0.85 + 0.15*math.Sin(float64(time.Now().UnixMilli())/450) // the selected box's glow breathes

	for row := range shelves {
		top := a.gridTop() + float64(row)*a.rowH() - a.scrollY
		if top+a.rowH() < a.gridTop() || top > a.gridBottom() {
			if view := a.gridBottom() - a.gridTop(); top+a.rowH() >= a.gridTop()-view && top <= a.gridBottom()+view {
				for i := a.firstAt(row * a.cols); i < len(a.shown) && a.slot(i) < (row+1)*a.cols; i++ {
					a.preload(a.gameAt(a.shown[i])) // a screen ahead either way, as in the list
				}
			}
			continue
		}
		base := top + a.headroom() + bh // where boxes stand
		a.drawPlank(clip, base, row%2 == 1)
		closed, dw := closed, dw
		var decor *ebiten.Image
		if len(a.decorImgs) > 0 {
			decor = a.decorImgs[row%len(a.decorImgs)]
		}
		if dw > 0 && decor == nil { // a bare shelf keeps no empty slot: its boxes stand in the middle
			closed, dw = closed-a.decorW(), 0
		}
		left := cx0 + (cx1-cx0-closed)/2
		x, dx := left, left+closed-dw // the decoration stands at the left end of even shelves, the right of odd ones
		if dw > 0 && row%2 == 0 {
			dx, x = left, left+dw+a.gap()
		}

		// Lay out the row; the open box is drawn last so it sits on top.
		type placed struct {
			i      int
			x, t   float64
			theta  float64
			cover  *ebiten.Image
			cw, ch float64 // the cover fitted to the slot in its own shape: a portrait box on a landscape shelf takes only its width
		}
		var items, cards []placed // cards: the sort groups' dividers, standing before their first box
		opening := 0.0            // how much wider than closed the row's boxes are, turning open
		for p, i := row*a.cols, a.firstAt(row*a.cols); p < (row+1)*a.cols && i < len(a.shown); p++ {
			if a.slot(i) != p { // the divider of entry i's group, narrower than a box's place
				cards = append(cards, placed{i: i, x: x})
				x += a.divW() + a.gap()
				opening += a.divW() - (a.stepX() - a.gap())
				continue
			}
			t := ease(a.open[i])
			cover := a.coverImg(a.gameAt(a.shown[i]))
			r := aspect(cover.Bounds())
			if _, ok := a.open[i]; ok {
				r = a.coverAspect(i, r)
			}
			p := placed{i: i, x: x, t: t, cover: cover}
			p.cw, p.ch = fitShape(r, bw, bh)
			w := bw // fronts keep the slot, so they line up in columns
			if th.Layout == theme.Spines {
				p.theta = t * math.Pi / 2
				w = sw*math.Cos(p.theta) + p.cw*math.Sin(p.theta)
			}
			items = append(items, p)
			x += w + a.gap()
			opening += w - (a.stepX() - a.gap())
			i++
		}
		// A spine turning open widens its row by up to the room every row keeps for it
		// (openExtra): the row stays centred, both ends moving out by half, so they stay on the shelf.
		shift := -opening / 2
		for k := range items {
			items[k].x += shift
		}
		for _, c := range cards { // as tall as a box
			a.drawDivider(clip, c.x+shift, base, a.divW(), a.px(s.BoxH), a.keys[c.i])
		}
		if dw > 0 {
			if row%2 == 1 {
				dx += opening
			}
			a.drawDecor(clip, decor, dx+shift, base, dw, bh+a.headroom()*0.6)
		}
		if th.Layout == theme.Fronts && th.Box.Depth > 0 { // outer boxes first: a box's side is behind its neighbour nearer the middle
			mid := (cx0 + cx1) / 2
			slices.SortStableFunc(items, func(p, q placed) int {
				return cmp.Compare(math.Abs(q.x+bw/2-mid), math.Abs(p.x+bw/2-mid))
			})
		}
		for k := range items {
			if items[k].i == a.sel && k != len(items)-1 {
				items = append(items[:k:k], append(items[k+1:], items[k])...)
				break
			}
		}
		for _, p := range items {
			g, cover := a.gameAt(a.shown[p.i]), p.cover
			slot := bw           // the room the row keeps for a box
			bw, bh := p.cw, p.ch // the cover's own shape (eased while it changes), never stretched
			if th.Layout == theme.Spines {
				sc := 1 + (th.Box.Zoom-1)*p.t
				ws := sw * math.Cos(p.theta) * sc
				wf := bw * math.Sin(p.theta) * sc
				h := bh * sc
				x := p.x - (ws+wf)*(sc-1)/sc/2 // grow around its middle
				y := base - h - a.px(s.Lift)*p.t
				rest := 0.88 // closed spines sit back a little, so the selected box stands out
				if hx >= p.x && hx < p.x+sw+a.gap() && hy >= base-bh && hy < base && p.t < 0.02 {
					y, rest = y-a.px(6), 1
				}
				a.shadow(clip, x, base, ws+wf, p.t)
				if !isFolder(g) { // the glow fills the box's rect, which shows through a folder's icon
					a.glow(clip, x, y, ws+wf, h, p.t*pulse, th.Accent)
				}
				turning := p.i == a.sel && a.flipT > 0
				if ws > 0.5 && !turning {
					drawSpine(clip, a.spineImg(g), x, y, ws, h, sw*sc, rest+(1-rest)*p.t-0.45*math.Sin(p.theta))
					a.bevel(clip, x, y, ws, h, 1)
					a.gloss(clip, x, y, ws, h, th.Box.Gloss*(0.6+0.4*math.Cos(p.theta)))
				}
				switch {
				case turning: // a real box turning over, in place of the 2D turn
					a.drawTurning(clip, g, x+(ws+wf-bw*sc)/2, y, bw*sc, h, 1)
				case wf > 0.5:
					drawFace(clip, cover, x+ws, y, wf, h, 0.55+0.45*math.Sin(p.theta))
					if !isFolder(g) { // a folder's picture is see-through: no box edges round it
						a.bevel(clip, x+ws, y, wf, h, 1)
						a.gloss(clip, x+ws, y, wf, h, th.Box.Gloss*math.Sin(p.theta))
					}
				}
				a.rects = append(a.rects, hitRect{i: p.i, x: x, y: y, w: math.Max(ws+wf, sw), h: base - y})
				continue
			}
			// Fronts: the selected box rises and grows a little, others are dimmed.
			sc := 1 + (th.Box.Zoom-1)*p.t
			w, h := bw*sc, bh*sc
			bx := p.x + (slot-w)/2 // in the middle of its room
			by := base - h - a.px(s.Lift)*p.t
			rest := 0.78
			if hx >= p.x && hx < p.x+slot+a.gap() && hy >= base-bh && hy < base && p.t < 0.02 {
				by, rest = by-a.px(6), 1
			}
			a.shadow(clip, bx, base, w, p.t)
			if !isFolder(g) { // the glow fills the box's rect, which shows through a folder's icon
				a.glow(clip, bx, by, w, h, p.t*pulse, th.Accent)
			}
			bright := rest + (1-rest)*p.t
			switch {
			case p.i == a.sel && a.flipT > 0:
				a.drawTurning(clip, g, bx, by, w, h, float32(bright))
			case isFolder(g): // a folder stands as its flat, see-through icon, not in a box
				drawFace(clip, cover, bx, by, w, h, bright)
			case th.Box.Depth > 0: // a solid box, its side turned to the middle of the shelf
				sk, _ := a.skinFor(g, false)
				c := cam{vx: (cx0 + cx1) / 2, vy: base - bh/2, dist: a.px(420)} // close, so the sides show
				ctr := v3{bx + w/2, by + h/2, 0}                                // the front, in its slot; the box goes back from it
				for _, f := range solidFaces(sk, ctr, v3{1, 0, 0}, v3{0, 1, 0}, v3{0, 0, 1}, w, h, w*th.Box.Depth, c.pos(), float32(bright)) {
					drawQuad(clip, c, f, nil)
				}
				a.gloss(clip, bx, by, w, h, th.Box.Gloss)
			default:
				drawFace(clip, cover, bx, by, w, h, bright)
				a.bevel(clip, bx, by, w, h, 1)
				a.gloss(clip, bx, by, w, h, th.Box.Gloss)
			}
			if p.t > 0.02 && !isFolder(g) && (p.i != a.sel || a.flipT == 0 || a.flipT == 1) { // no flat outline round a box mid-turn, or round a folder's empty corners
				vector.StrokeRect(clip, float32(bx), float32(by), float32(w), float32(h), float32(a.px(3)), dim(th.Accent, uint8(255*p.t)), true)
			}
			a.rects = append(a.rects, hitRect{i: p.i, x: bx, y: by, w: w, h: base - by})
		}
	}
}

// drawDecor stands img (nil: nothing) on the shelf at base, fitted in w × maxH and centred.
func (a *app) drawDecor(dst, img *ebiten.Image, x, base, w, maxH float64) {
	if img == nil {
		return
	}
	iw, ih := fitIn(img, w, maxH)
	a.shadow(dst, x+(w-iw)/2, base, iw, 0)
	drawFace(dst, img, x+(w-iw)/2, base-ih, iw, ih, 1)
}

// drawPlank draws a shelf board whose top surface is at y; flip mirrors its grain, so
// neighbouring shelves are not the same board.
func (a *app) drawPlank(dst *ebiten.Image, y float64, flip bool) {
	th := a.th
	x0, x1 := a.content()
	x0, x1 = x0+a.px(th.Pad), x1-a.px(th.Pad)
	ph := a.px(a.box().PlankH)
	drawFade(dst, x0, y-a.px(10), x1-x0, a.px(10), black, 0.25, true, false) // the board's shadow on the wall behind
	if a.plankImg != nil {
		b := a.plankImg.Bounds()
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale((x1-x0)/float64(b.Dx()), ph/float64(b.Dy()))
		op.GeoM.Translate(x0, y)
		op.Filter = ebiten.FilterLinear
		dst.DrawImage(a.plankImg, op)
	} else if w := int(x1 - x0); w > 0 && int(ph) > 0 {
		op := &ebiten.DrawImageOptions{}
		if flip {
			op.GeoM.Scale(-1, 1)
			op.GeoM.Translate(float64(w), 0)
		}
		op.GeoM.Translate(x0, y)
		dst.DrawImage(a.woodImg(w, int(ph)), op)
	}
	drawFade(dst, x0, y+ph, x1-x0, a.px(18), black, 0.45, false, false) // and under it
}

// shadow is the soft dark patch a box w wide standing at base casts on the board in front of
// it, a little wider than the box; it fades as the box lifts.
func (a *app) shadow(dst *ebiten.Image, x, base, w, t float64) {
	spread := a.px(4)
	drawFade(dst, x-spread, base, w+2*spread, a.px(a.box().PlankH)*lipShare*1.6, black, 0.55*(1-0.7*t), false, true)
	drawFade(dst, x-2*spread, base, w+4*spread, a.px(a.box().PlankH)*lipShare, a.th.Accent, 0.3*t, false, true) // its light on the board
}

// spineStretch is how far spine art may be pulled out of shape to fill its slot; past that it
// keeps its shape and the rest of the slot shows as the dark edge of its case.
const spineStretch = 1.25

// drawSpine draws spine art in the w×h slot at (x, y). full is the slot's width seen face on
// (w is narrower while the box turns): the art is fitted to full×h, then squeezed with the turn.
func drawSpine(dst, img *ebiten.Image, x, y, w, h, full, bright float64) {
	b := img.Bounds()
	sx, sy := full/float64(b.Dx()), h/float64(b.Dy())
	if sx > sy*spineStretch {
		sx = sy * spineStretch
	} else if sy > sx*spineStretch {
		sy = sx * spineStretch
	}
	iw, ih := float64(b.Dx())*sx*w/full, float64(b.Dy())*sy
	if iw < w-1 || ih < h-1 {
		vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), lerp(black, caseEdge, bright), false)
	}
	drawFace(dst, img, x+(w-iw)/2, y+(h-ih)/2, iw, ih, bright)
}

var caseEdge = theme.Color{R: 0x26, G: 0x26, B: 0x2b, A: 0xff}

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
// The theme's [box] launch animates it first: the box flies from where it was to the middle,
// then ("open") its case swings open and its CD or floppy slides up into a drive, or its
// cartridge down into a pixel-art console.
func (a *app) drawLaunch(dst *ebiten.Image, g library.Game) {
	th := a.th
	t := 1.0
	if th.Box.Launch != "none" && th.Box.LaunchTime > 0 {
		t = math.Min(time.Since(a.launchAt).Seconds()/th.Box.LaunchTime, 1)
	}
	if th.Box.Launch == "pixel" { // choppy, at 12 frames a second like old sprite animation
		f := 12 * th.Box.LaunchTime
		t = math.Floor(t*f) / math.Max(f, 1)
	}
	phase := func(from, to float64) float64 { return ease(math.Min(math.Max((t-from)/(to-from), 0), 1)) }
	vector.FillRect(dst, 0, 0, float32(a.w), float32(a.h), dim(th.Bg, uint8(0xf0*phase(0, 0.25))), false)

	cover := a.coverImg(g)
	cb := cover.Bounds() // the cover's own shape: the theme's box may be a logo-shaped slot
	// a cartridge goes down into a console below the case
	cart := th.Box.Launch == "open" && a.mediumFor(g) == "cartridge"
	h := float64(a.h) * 0.55
	if cart {
		h = float64(a.h) * 0.42 // room below for the console
	}
	w := math.Min(h*float64(cb.Dx())/float64(cb.Dy()), float64(a.w)*0.8)
	h = w * float64(cb.Dy()) / float64(cb.Dx())
	x, y := (float64(a.w)-w)/2, float64(a.h)*0.12
	if th.Box.Launch == "open" && !cart {
		y = float64(a.h) * 0.24 // room above for the drive
	}
	fly := phase(0, 0.3)
	if th.Box.Launch == "zoom" || th.Box.Launch == "pixel" {
		fly = phase(0, 0.8)
	}
	if f := a.launchFrom; f.w > 0 && th.Box.Launch != "none" { // from the box's place on the shelf
		x, y = f.x+(x-f.x)*fly, f.y+(y-f.y)*fly
		w, h = f.w+(w-f.w)*fly, f.h+(h-f.h)*fly
	}
	vector.FillRect(dst, float32(x+a.px(10)), float32(y+a.px(14)), float32(w), float32(h), dim(black, uint8(0x70*fly)), false) // drop shadow
	low := 0.0
	switch th.Box.Launch {
	case "pixel":
		a.drawPixelated(dst, cover, x, y, w, h, t)
	case "open":
		low = a.drawInsert(dst, g, cover, x, y, w, h, cart, phase, t)
	default:
		drawFace(dst, cover, x, y, w, h, 1)
	}
	line := max(y+h*1.1, low) + a.px(th.Caption*0.8) // below the box, its door swung towards the viewer, and the console
	name := wrap(a.title(g), a.captionFace, float64(a.w)-a.px(th.Pad*4), 1)
	if len(name) > 0 {
		nw, _ := measure(name[0], a.captionFace)
		a.drawText(dst, name[0], a.captionFace, (float64(a.w)-nw)/2, line, th.Text)
	}
	st := a.status
	sw, _ := measure(st, a.small)
	a.drawText(dst, st, a.small, (float64(a.w)-sw)/2, line+a.px(th.Caption*1.6), th.Accent)
}

// drawPixelated is the "pixel" launch: on its way to the middle the box breaks up into ever
// bigger pixels, like an 8-bit sprite, then snaps back sharp; a block bar fills below it.
func (a *app) drawPixelated(dst, cover *ebiten.Image, x, y, w, h, t float64) {
	cb := cover.Bounds()
	if a.pixBuf == nil || a.pixBuf.Bounds().Size() != cb.Size() { // reused: a new image every frame leaks GPU memory
		if a.pixBuf != nil {
			a.pixBuf.Deallocate()
		}
		a.pixBuf = ebiten.NewImage(cb.Dx(), cb.Dy())
	}
	// block size in screen pixels: 1, up to an eighth of the box at t=0.6, back to 1
	blk := math.Max(1, w/8*math.Sin(math.Pi*math.Min(t/0.9, 1)))
	sw, sh := math.Max(1, math.Ceil(w/blk)), math.Max(1, math.Ceil(h/blk))
	a.pixBuf.Clear()
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(sw/float64(cb.Dx()), sh/float64(cb.Dy()))
	a.pixBuf.DrawImage(cover, op)
	small := a.pixBuf.SubImage(image.Rect(0, 0, int(sw), int(sh))).(*ebiten.Image)
	op = &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
	op.GeoM.Scale(w/sw, h/sh)
	op.GeoM.Translate(x, y)
	dst.DrawImage(small, op)

	// loading bar of 10 blocks under the box
	const n = 10
	bs := a.px(10)
	bx, by := x+(w-n*bs*1.4)/2, y+h+a.px(8)
	for i := range n {
		c := dim(a.th.Dim, 0x60)
		if float64(i) < t*n {
			c = a.th.Accent
		}
		vector.FillRect(dst, float32(bx+float64(i)*bs*1.4), float32(by), float32(bs), float32(bs), c, false)
	}
}

// drawInsert is the "open" launch: the case at (x, y, w×h) swings open, then its CD or floppy
// rises out towards the viewer and tilts away into the slot of a drive above it, like pushing
// it into a front-loading drive; a cartridge (cart) instead goes down, contacts first, into a
// pixel-art console below the case. Returns the console's bottom edge (0 for a drive).
func (a *app) drawInsert(dst *ebiten.Image, g library.Game, cover *ebiten.Image, x, y, w, h float64, cart bool, phase func(from, to float64) float64, t float64) (low float64) {
	th := a.th
	disc := a.discImg(g)
	db := disc.Bounds()
	k := math.Min(w*0.86/float64(db.Dx()), h*0.8/float64(db.Dy()))
	dw, dh := float64(db.Dx())*k, float64(db.Dy())*k
	in := phase(0.3, 0.55)

	var slot, slotW float64
	if cart { // the console, fading in below the case, leaving room under it for the game's name
		top := y + h + a.px(28)
		slot, slotW, low = a.drawConsole(dst, g.Sys(), x+w/2, top, dw*1.25, float64(a.h)-top-a.px(th.Caption*4), in, t >= 1)
	} else { // the drive, fading in above the case
		slot = y - a.px(46)
		bw, bh := dw*1.5, a.px(40)
		bx := x + (w-bw)/2
		fillRound(dst, bx, slot-bh/2, bw, bh, a.px(8), dim(th.Panel, uint8(0xff*in)))
		strokeRound(dst, bx, slot-bh/2, bw, bh, a.px(8), a.px(1), dim(th.Accent, uint8(0x70*in)))
		fillRound(dst, bx+(bw-dw*1.2)/2, slot-a.px(3), dw*1.2, a.px(6), a.px(3), dim(black, uint8(0xff*in)))
		led := dim(th.Dim, uint8(0x80*in))
		if t >= 1 { // drive light: it's in
			led = th.Accent
		}
		vector.FillCircle(dst, float32(bx+bw-a.px(16)), float32(slot), float32(a.px(4)), led, true)
	}

	// inside of the case
	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), dim(th.Panel, 0xff), false)
	vector.StrokeRect(dst, float32(x+a.px(4)), float32(y+a.px(4)), float32(w-a.px(8)), float32(h-a.px(8)), float32(a.px(2)), dim(black, 0x60), false)
	rest := v3{x + w/2, y + h/2, 0} // the medium's centre while it lies in the case
	if t < 0.6 {
		drawFace(dst, disc, rest.x-dw/2, rest.y-dh/2, dw, dh, 1)
	}
	// the cover is a door hinged on the left edge, swinging towards the viewer
	ang := phase(0.3, 0.6) * 0.62 * math.Pi
	c := cam{vx: x + w/2, vy: y + h/2, dist: w * 3}
	hx, hz := w*math.Cos(ang), -w*math.Sin(ang)
	shade := float32(1 - 0.5*math.Sin(ang))
	if hx < 0 { // past square: its inside faces us
		shade = 0.3
	}
	drawQuad(dst, c, whole(cover, v3{x, y, 0}, v3{x + hx, y, hz}, v3{x, y + h, 0}, v3{x + hx, y + h, hz}, shade), nil)
	if t < 0.6 {
		return low
	}
	if cart {
		// out of the case and a little towards the viewer, down to just above the slot...
		lift, push := phase(0.6, 0.82), phase(0.82, 1)
		sc := 1 + 0.12*lift
		if fit := slotW * 0.9 / dw; fit < sc { // a narrow slot (a tall handheld squeezed in): shrink to it on the way
			sc += (fit - sc) * lift
		}
		mw, mh := dw*sc, dh*sc
		bottom := rest.y + dh/2 + (slot-a.px(6)-(rest.y+dh/2))*lift
		// ...then straight down into it, contacts first, until a quarter of it shows
		bottom += (slot + mh*0.75 - bottom) * push
		above := dst.SubImage(rect(0, 0, float64(a.w), slot)).(*ebiten.Image) // what is past the slot is inside the console
		drawFace(above, disc, rest.x-mw/2, bottom-mh, mw, mh, 1-0.3*push)
		return low
	}
	// out of the case, up to just under the slot, and a little towards the viewer...
	lift, push := phase(0.6, 0.82), phase(0.82, 1)
	sc := 1 + 0.12*lift
	mw, mh := dw*sc, dh*sc
	bottom := rest.y + dh/2 + (slot+a.px(10)+mh-(rest.y+dh/2))*lift
	// ...then in: its top tips away and it slides up until its bottom edge is in the slot
	tilt := push * 0.6
	bottom += (slot - bottom) * push
	top := v3{rest.x, bottom - mh*math.Cos(tilt), mh * math.Sin(tilt)}
	below := dst.SubImage(rect(0, slot, float64(a.w), float64(a.h))).(*ebiten.Image) // what is past the slot is inside the drive
	mc := cam{vx: rest.x, vy: slot, dist: mw * 3}
	drawQuad(below, mc, whole(disc, top.add(v3{-mw / 2, 0, 0}), top.add(v3{mw / 2, 0, 0}),
		v3{rest.x - mw/2, bottom, 0}, v3{rest.x + mw/2, bottom, 0}, float32(1-0.3*push)), nil)
	return 0
}

// pixelArt is a console drawn in big pixels for a cartridge to go into: its rows, one letter a
// pixel ('.' none), its slot (row and first and last column) and its colours by letter, 'l'
// being the power light, lit once the game is in. Without colours it takes the theme's.
type pixelArt struct {
	rows        []string
	row, c0, c1 int
	colors      map[byte]theme.Color
}

func rgb(c uint32) theme.Color {
	return theme.Color{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xff}
}

// consoleArt is the stand-in for systems without their own picture: a top-loader in the
// theme's colours. o outline, b body, d its darker front lip, - the slot, r buttons.
var consoleArt = pixelArt{rows: []string{
	"...oooooooooooooooooo...",
	"..obbb------------bbbo..",
	".obbbbbbbbbbbbbbbbbbbbo.",
	"obbbbbbbbbbbbbbbbbbbbbbo",
	"obrrbbbbbbbbbbbbbbbblbbo",
	"obbbbbbbbbbbbbbbbbbbbbbo",
	"oddddddddddddddddddddddo",
	".oooooooooooooooooooooo.",
}, row: 1, c0: 6, c1: 17}

// gameBoy is the original Game Boy seen from the front, its cartridge going in at the top: k
// the screen's bezel, s and g the green screen, x the D-pad, r A and B, p Select and Start,
// n the speaker.
var gameBoy = []string{
	"oo------------oo",
	"obbbbbbbbbbbbbbo",
	"obkkkkkkkkkkkkbo",
	"obkkssssssssskbo",
	"obkksssggsssskbo",
	"obklssggggssskbo",
	"obkksgggggggskbo",
	"obkkssssssssskbo",
	"obkkgggggggggkbo",
	"obkkkkkkkkkkkkbo",
	"obbbbbbbbbbbbbbo",
	"obbbbbbbbbbbbbbo",
	"obbbxbbbbbbbbrro",
	"obbxxxbbbbbrrrro",
	"obbbxbbbbbbrrbbo",
	"obbbbbbbbbbbbbbo",
	"obbbbbppbppbbbbo",
	"obbbbbbbbbbbbbbo",
	"obbbbbbbbbbnbnbo",
	"obbbbbbbbbnbnbbo",
	"oddddddddddddddo",
	".oooooooooooooo.",
}

// pixelSystems are the consoles drawn for a system's cartridges.
var pixelSystems = map[string]pixelArt{
	"gb": {rows: gameBoy, row: 0, c0: 2, c1: 13, colors: map[byte]theme.Color{
		'o': rgb(0x3c3a40), 'b': rgb(0xc8c4bc), 'd': rgb(0xa6a29a), '-': rgb(0x18181c), 'k': rgb(0x5c5a6e),
		's': rgb(0x9bbc0f), 'g': rgb(0x306230), 'x': rgb(0x2a2a2e), 'r': rgb(0x9c2a5a), 'p': rgb(0x7c7a80),
		'n': rgb(0x8e8a82), 'l': rgb(0x3a1010)}},
	"gbc": {rows: gameBoy, row: 0, c0: 2, c1: 13, colors: map[byte]theme.Color{ // in grape purple, with a colour screen
		'o': rgb(0x2c1e44), 'b': rgb(0x6b4fa0), 'd': rgb(0x54398a), '-': rgb(0x141018), 'k': rgb(0x2a2a32),
		's': rgb(0xe8e0c8), 'g': rgb(0x4a7cd8), 'x': rgb(0x1c1c22), 'r': rgb(0x2c2c34), 'p': rgb(0x2c2c34),
		'n': rgb(0x4e3880), 'l': rgb(0x3a1010)}},
	// the Super Nintendo / Super Famicom from the front: p its power and reset switches, x the
	// controller ports, 1-4 the four-colour logo
	"snes": {rows: []string{
		"....oooooooooooooooooooo....",
		"..obbddd------------dddbbo..",
		".obppbddddddddddddddddbppbo.",
		"obbbbbbbbbbbbbbbbbbbbbbbbbbo",
		"obblbbbbbbbbbbbbbbbbb1234bbo",
		"obbbbbbbbbbbbbbbbbbbbbbbbbbo",
		"oddddxxddddxxddddddddddddddo",
		"oddddddddddddddddddddddddddo",
		".oooooooooooooooooooooooooo.",
	}, row: 1, c0: 8, c1: 19, colors: map[byte]theme.Color{
		'o': rgb(0x4a4850), 'b': rgb(0xcdcad3), 'd': rgb(0xa3a0ab), '-': rgb(0x2a2a30), 'p': rgb(0x7a6aa0),
		'x': rgb(0x3a3840), '1': rgb(0xd8302f), '2': rgb(0xf2c12e), '3': rgb(0x3fa34d), '4': rgb(0x2f5fbf),
		'l': rgb(0x3a1010)}},
}

// drawConsole draws system sys's pixelArt (else consoleArt) centred on its slot at cx, its top
// at y, the slot about slotW wide and the whole at most maxH tall, at opacity in; on lights
// its power light. Returns the slot's line, the slot's width and the console's bottom.
func (a *app) drawConsole(dst *ebiten.Image, sys string, cx, y, slotW, maxH, in float64, on bool) (slot, slotPx, bottom float64) {
	art, ok := pixelSystems[sys]
	if !ok {
		art = consoleArt
	}
	cols, lit := art.colors, rgb(0xff3a30)
	if cols == nil {
		cols, lit = map[byte]theme.Color{'o': black, 'b': a.th.Dim, 'd': a.th.Tile, '-': black, 'r': a.th.Accent, 'l': a.th.Tile}, a.th.Accent
	}
	n := float64(art.c1 - art.c0 + 1)
	p := math.Max(1, math.Floor(math.Min(slotW/n, maxH/float64(len(art.rows))))) // whole pixels, so the blocks meet without seams while it fades in
	x0, y0 := math.Round(cx-float64(art.c0+art.c1+1)/2*p), math.Round(y)
	for r, row := range art.rows {
		for c := range len(row) {
			col, ok := cols[row[c]]
			if row[c] == 'l' && on {
				col = lit
			}
			if ok {
				vector.FillRect(dst, float32(x0+float64(c)*p), float32(y0+float64(r)*p), float32(p), float32(p), dim(col, uint8(0xff*in)), false)
			}
		}
	}
	return y0 + (float64(art.row)+0.5)*p, n * p, y0 + float64(len(art.rows))*p
}
