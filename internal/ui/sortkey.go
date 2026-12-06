package ui

import (
	"image/color"
	"math"
	"sort"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/lucasmb/pufflauncher/internal/theme"
)

// groupStart reports whether shown entry i is the first of its sort group (see sortKey), in a
// list with more than one group: groups are runs, so first and last differ only then. Never
// when the user hid the sort keys: then nothing marks the groups.
func (a *app) groupStart(i int) bool {
	if a.cfg != nil && a.cfg.HideSortKey {
		return false
	}
	ks := a.keys
	return i < len(ks) && (i == 0 || ks[i] != ks[i-1]) && ks[0] != ks[len(ks)-1]
}

// dividers reports whether a divider with its name stands before each sort group, like the
// year cards in a shop's bins: on shelves and grids, when the list has several groups.
func (a *app) dividers() bool {
	l := a.th.Layout
	return (l == theme.Spines || l == theme.Fronts || l == theme.Grid) && a.groupStart(0)
}

// divW is how wide a divider stands: a spine, on spine shelves and wherever a spine is at most
// half a box or tile wide; else a quarter of one.
func (a *app) divW() float64 {
	slot := a.stepX() - a.gap()
	if sw := a.px(a.box().SpineW); a.th.Layout == theme.Spines || sw <= slot/2 {
		return sw
	}
	return slot / 4
}

// slot is shown entry i's place on the shelves: i, or with dividers counted (see slotOf).
func (a *app) slot(i int) int {
	if a.dividers() && i < len(a.slotOf) {
		return a.slotOf[i]
	}
	return i
}

// nSlots is how many places the shelves fill, dividers included.
func (a *app) nSlots() int {
	if n := len(a.slotOf); a.dividers() && n > 0 {
		return a.slotOf[n-1] + 1
	}
	return len(a.shown)
}

// firstAt is the first shown entry at place p or after it.
func (a *app) firstAt(p int) int {
	if a.dividers() {
		return sort.SearchInts(a.slotOf, p)
	}
	return p
}

// moveSel is move on the shelves, where dividers take places: up and down pick the entry in
// that row nearest the same column.
func (a *app) moveSel(dx, dy int) int {
	n := len(a.shown)
	if !a.dividers() || dy == 0 || n == 0 {
		return move(a.sel, n, a.cols, dx, dy)
	}
	p := a.slotOf[a.sel] + dy*a.cols
	if p < 0 {
		return a.sel
	}
	row, j := p/a.cols, sort.SearchInts(a.slotOf, p)
	switch {
	case j < n && a.slotOf[j]/a.cols == row:
		return j
	case j > 0 && a.slotOf[j-1]/a.cols == row:
		return j - 1
	case j < n && dy > 0: // the row holds only a divider: on to the group it starts
		return j
	}
	return a.sel
}

// keyYellow is the sort groups' names, which have black borders to read on any background.
var keyYellow = color.RGBA{0xff, 0xd9, 0x00, 0xff}

// drawKey draws sort group name key in f, placed by geo.
func (a *app) drawKey(dst *ebiten.Image, key string, f *text.GoTextFace, geo ebiten.GeoM, alpha float32) {
	b := max(f.Size/14, a.px(1.2))
	draw := func(dx, dy float64, c color.Color) {
		op := &text.DrawOptions{}
		op.GeoM = geo
		op.GeoM.Translate(dx, dy)
		op.ColorScale.ScaleWithColor(c)
		op.ColorScale.ScaleAlpha(alpha)
		text.Draw(dst, key, f, op)
	}
	for k := range 8 {
		sin, cos := math.Sincos(float64(k) * math.Pi / 4)
		draw(b*cos, b*sin, black)
	}
	draw(0, 0, keyYellow)
	draw(a.px(0.9), 0, keyYellow) // a second pass a hair right: bolder
}

// drawKeyAt is drawKey with its top left at (x, y).
func (a *app) drawKeyAt(dst *ebiten.Image, key string, f *text.GoTextFace, x, y float64) {
	var geo ebiten.GeoM
	geo.Translate(x, y)
	a.drawKey(dst, key, f, geo, 1)
}

// drawDivider draws sort group key's name sideways, bottom to top, in the middle of the w×h
// place standing on base.
func (a *app) drawDivider(dst *ebiten.Image, x, base, w, h float64, key string) {
	f := &text.GoTextFace{Source: a.font.Source, Size: w}
	tw, lh := measure(key, f)
	if tw > h*0.94 { // the rest is room for the border
		f.Size *= h * 0.94 / tw
		tw, lh = measure(key, f)
	}
	var geo ebiten.GeoM
	geo.Rotate(-math.Pi / 2)
	geo.Translate(x+(w-lh)/2, base-(h-tw)/2)
	a.drawKey(dst, key, f, geo, 1)
}

func (a *app) keyTagSize(key string) (w, h float64) {
	tw, th := measure(key, a.font)
	return tw + a.px(6), th
}

// drawKeyTag marks where a sort group starts: its name at (x, y).
func (a *app) drawKeyTag(dst *ebiten.Image, x, y float64, key string) {
	a.drawKeyAt(dst, key, a.font, x+a.px(3), y)
}

// Moving into another sort group shows its name big over the games for a moment, like the
// letter beside a phone's contact list, then fades it.
const keyPopShow, keyPopFade = 0.7, 0.35

func (a *app) drawKeyPop(dst *ebiten.Image) {
	if a.sel >= len(a.keys) || !a.groupStart(0) || a.dividers() || a.ringLabels() { // one group only, or the groups are labelled in place
		return
	}
	if k := a.keys[a.sel]; k != a.keyShown {
		if a.keyShown != "" { // not when a list first shows
			a.keyAt = time.Now()
		}
		a.keyShown = k
	}
	t := time.Since(a.keyAt).Seconds()
	if t > keyPopShow+keyPopFade {
		return
	}
	alpha := min(1, 1-(t-keyPopShow)/keyPopFade)
	f := &text.GoTextFace{Source: a.font.Source, Size: a.px(a.th.FontSize * 3)}
	tw, th := measure(a.keyShown, f)
	cx0, cx1 := a.content()
	var geo ebiten.GeoM
	geo.Translate((cx0+cx1-tw)/2, (a.gridTop()+a.gridBottom()-th)/2)
	a.drawKey(dst, a.keyShown, f, geo, float32(alpha))
}
