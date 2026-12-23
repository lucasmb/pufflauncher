package ui

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/art"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

// label names system sys in the UI.
func label(sys string) string { return library.SystemOf(sys).Label }

// refreshPresent finds the systems to list, by name: those with a folder in a game dir, the custom
// systems and any other system a custom game is in. Done on start, after scans and when settings
// change them, never per frame. Caller holds a.mu (or is Run).
func (a *app) refreshPresent() {
	a.present = library.Present(a.cfg.GameDirs)
	more := slices.Clone(a.cfg.CustomSystems)
	if a.lib != nil {
		for _, g := range a.lib.Games {
			if g.Source == library.FromCustom {
				more = append(more, g.Sys())
			}
		}
	}
	for _, s := range more {
		if !slices.Contains(a.present, s) {
			a.present = append(a.present, s)
		}
	}
	a.sortPresent()
}

// sortPresent puts the systems in order of their names as shown, which a theme may change. Caller holds a.mu.
func (a *app) sortPresent() {
	slices.SortStableFunc(a.present, func(x, y string) int {
		return strings.Compare(strings.ToLower(a.sysInfo(x).Label), strings.ToLower(a.sysInfo(y).Label))
	})
}

// pick is one entry of the systems page.
type pick struct {
	label  string
	count  int
	system string
}

// picks lists the systems page's entries, with their games counts.
func (a *app) picks() []pick {
	counts := map[string]int{}
	for _, g := range a.lib.Games {
		if !g.Missing {
			counts[g.Sys()]++
			if g.Favorite {
				counts[favSys]++
			}
		}
	}
	var ps []pick
	if counts[favSys] > 0 { // first, once a game is marked a favorite
		ps = append(ps, pick{a.sysInfo(favSys).Label, counts[favSys], favSys})
	}
	for _, s := range a.present {
		ps = append(ps, pick{a.sysInfo(s).Label, counts[s], s})
	}
	return ps
}

// sysInfo is system sys's label, maker, year and description: built in, then the theme's [systems.info].
func (a *app) sysInfo(sys string) theme.SysInfo {
	if sys == favSys {
		return theme.SysInfo{Label: tr("Favorites"), Description: trf("Your favorite games from every system (%s in a library marks one)", hint("favorite"))}
	}
	s, o := library.SystemOf(sys), a.th.Systems.Info[sys]
	return theme.SysInfo{Label: cmp.Or(o.Label, s.Label), Maker: cmp.Or(o.Maker, s.Maker), Year: cmp.Or(o.Year, s.Year), Description: o.Description}
}

// sysLayout is the systems page's layout.
func (a *app) sysLayout() string { return a.th.Systems.Layout }

// sysShows reports whether the theme's systems page shows part s (theme.SysShow).
func (a *app) sysShows(s string) bool { return slices.Contains(a.th.Systems.Show, s) }

// sysArea is the band the pick page's entries scroll in, between the title and the description.
func (a *app) sysArea() (top, bottom float64) {
	top = a.px(a.th.Pad + a.th.FontSize*3)
	bottom = a.statusTop() - a.px(a.th.Pad)
	if a.sysShows("description") {
		bottom -= a.px(a.th.FontSize * 1.4 * 3)
	}
	return top, max(bottom, top+a.px(a.th.FontSize*3))
}

// sysCols is how many entries of n sit in a row of the pick page.
func (a *app) sysCols(n int) int {
	switch a.sysLayout() {
	case "grid":
		cw, g := a.px(a.th.Systems.ItemW), a.px(a.th.Systems.Gap)
		return max(1, min(n, int((float64(a.w)-2*a.px(a.th.Pad)+g)/(cw+g))))
	case "strip":
		return max(n, 1)
	}
	return 1
}

// sysItem is where entry i of n on the pick page is drawn. Drawing and mouse hits both use
// it; lists and grids scroll so the selected entry stays in view, strips centre on it.
func (a *app) sysItem(i, n int) (x, y, w, h float64) {
	th := a.th.Systems
	top, bottom := a.sysArea()
	view := bottom - top
	// follow keeps the selected row in view: pick-page scrolling needs no state of its own
	follow := func(rowH float64, rows, selRow int) float64 {
		total := float64(rows) * rowH
		if total <= view {
			return top + (view-total)/2
		}
		return top - min(max(float64(selRow)*rowH+rowH/2-view/2, 0), total-view)
	}
	switch a.sysLayout() {
	case "grid":
		w, h = a.px(th.ItemW), a.px(th.ItemH)
		g, cols := a.px(th.Gap), a.sysCols(n)
		x0 := (float64(a.w) - float64(cols)*(w+g) + g) / 2
		y0 := follow(h+g, (n+cols-1)/cols, a.sysSel/cols)
		return x0 + float64(i%cols)*(w+g), y0 + float64(i/cols)*(h+g), w, h
	case "strip": // slides with sysPos; the entry in the middle grows by [box] zoom, pushing its neighbours aside
		w, h = a.px(th.ItemW), a.px(th.ItemH)
		if k := view / (h * max(a.th.Box.Zoom, 1)); k < 1 { // a short window (a phone): smaller, so the grown one keeps off the description
			w, h = w*k, h*k
		}
		d := a.sysOff(i, n)
		grow := (a.th.Box.Zoom - 1) * a.sysNear(i, n)
		x := float64(a.w)/2 + d*(w+a.px(th.Gap)) + math.Copysign(min(math.Abs(d), 1)*w*(a.th.Box.Zoom-1)/2, d)
		w, h = w*(1+grow), h*(1+grow)
		return x - w/2, top + (view-h)/2, w, h
	}
	h = a.px(a.th.FontSize * 2.6)
	w = math.Min(float64(a.w)-2*a.px(a.th.Pad), a.px(560))
	return (float64(a.w) - w) / 2, follow(h, n, a.sysSel) + float64(i)*h, w, h
}

// sysOff is how many places entry i of n is from the middle of the strip as it slides
// (sysPos), the short way round: the strip wraps like the selection does.
func (a *app) sysOff(i, n int) float64 {
	d := float64(i) - a.sysPos
	return d - float64(n)*math.Round(d/float64(max(n, 1)))
}

// sysNear is 1 for the entry in the middle of the strip, falling to 0 a place away.
func (a *app) sysNear(i, n int) float64 { return max(0, 1-math.Abs(a.sysOff(i, n))) }

// openGroup shows the library of a.system's group. Caller holds a.mu.
func (a *app) openGroup(group string) {
	a.group, a.opened, a.sel, a.scroll, a.scrollY, a.query, a.detail, a.drawer = group, true, 0, 0, 0, "", false, false
	a.searching = false
	a.refilter()
}

// leaveLibrary goes back from a folder to its system's library, onto that folder, or from a
// system's library to the systems page. Caller holds a.mu.
func (a *app) leaveLibrary() {
	a.flipOn, a.detail, a.drawer, a.searching = false, false, false, false
	if from := a.group; from != "" {
		a.group, a.query, a.scroll = "", "", 0
		a.refilter()
		a.sel = max(slices.IndexFunc(a.shown, func(gi int) bool { return a.gameAt(gi).ID == "folder:"+a.system+"/"+from }), 0)
		a.snapCarousel()
		a.ensureVisible()
		a.scrollY = a.scroll // back on the folder at once, not sliding there
		return
	}
	a.opened = false
	a.system, a.sysSel = "", max(slices.IndexFunc(a.picks(), func(p pick) bool { return p.system == a.system }), 0)
	a.syncTheme()
	a.refilter()
}

// switchSystem opens the library of the system d places on from the open one in the
// systems page's order, wrapping around. Caller holds a.mu.
func (a *app) switchSystem(d int) {
	ps := a.picks()
	if len(ps) < 2 {
		return
	}
	i := slices.IndexFunc(ps, func(p pick) bool { return p.system == a.system })
	a.sysSel = mod(i+d, len(ps)) // i is -1 if the open system went away: d=1 opens the first
	a.system, a.flipOn = ps[a.sysSel].system, false
	a.syncTheme()
	a.openGroup("")
	a.status = ps[a.sysSel].label
}

// updateSystems handles input on the pick page: Enter or a click opens the row, Esc goes
// from a group page back to the systems. Caller holds a.mu.
func (a *app) updateSystems(in nav) {
	ps := a.picks()
	n := len(ps)
	a.sysN = n
	if n == 0 { // no system folders yet: only settings make sense
		if in.back || in.ok || rightJustPressed() {
			a.openMenu()
		}
		return
	}
	a.sysSel = min(a.sysSel, n-1)
	wx, wy := a.wheelSteps()
	ring := a.sysLayout() == "carousel"
	switch {
	case a.sysLayout() == "grid" && (in.up || in.down || in.left || in.right):
		a.sysSel = move(a.sysSel, n, a.sysCols(n), b2i(in.right)-b2i(in.left), b2i(in.down)-b2i(in.up))
	case in.up || in.left || wx+wy < 0:
		a.sysSel = (a.sysSel + n - 1) % n
	case in.down || in.right || wx+wy > 0:
		a.sysSel = (a.sysSel + 1) % n
	}
	moved := a.cursorMoved()
	top, bottom := a.sysArea()
	_, last, _, lastH := a.sysItem(n-1, n)
	cx, cy := cursorPos()
	hover := -1
	for i := range ps {
		x, y, w, h := a.sysItem(i, n)
		if fx, fy := float64(cx), float64(cy); !ring && fx >= x && fx < x+w && fy >= y && fy < y+h {
			hover = i
		}
	}
	if h := a.hit(cx, cy); ring && h != nil { // where the ring's entries were drawn
		hover = h.i
	}
	// hover selects only when nothing scrolls: a scrolling page would move another entry under the cursor
	if _, y0, _, _ := a.sysItem(0, n); hover >= 0 && moved && a.sysLayout() != "strip" && !ring && y0 >= top-1 && last+lastH <= bottom+1 {
		a.sysSel = hover
	}
	click := hover >= 0 && leftJustPressed()
	if click && ring && hover != a.sysSel { // a click on the ring turns that one to the front; one on the front opens it
		click = false
	}
	if hover >= 0 && leftJustPressed() {
		a.sysSel = hover
	}
	switch {
	case rightJustPressed():
		a.openMenu()
	case pressed("favorite") && ps[0].system == favSys: // straight to the favorites
		a.sysSel = 0
		fallthrough
	case in.ok || click:
		a.system = ps[a.sysSel].system
		a.syncTheme()
		a.openGroup("")
	}
}

// shownGames is how many of the entries shown are games, not folders.
func (a *app) shownGames() int {
	n := 0
	for _, gi := range a.shown { // counted in place: this runs every frame
		if gi < len(a.lib.Games) {
			n++
		}
	}
	return n
}

// folderCount is how many games folder group of the open system holds, counted once per refilter.
func (a *app) folderCount(group string) int {
	n, ok := a.folderN[group]
	if !ok {
		for _, g := range a.lib.Games {
			if inGroup(g, a.system, group) {
				n++
			}
		}
		if a.folderN == nil {
			a.folderN = map[string]int{}
		}
		a.folderN[group] = n
	}
	return n
}

// themeName is the theme for what is on screen: the open system's own, else the main one.
func (a *app) themeName() string { return cmp.Or(a.cfg.SystemThemes[a.system], a.cfg.Theme) }

// syncTheme switches theme when the system on screen wants another one. Caller holds a.mu.
func (a *app) syncTheme() {
	if a.themeName() != a.thName {
		a.applyTheme()
	}
}

// libTotal is how many games the library being browsed has.
func (a *app) libTotal() int {
	n := 0
	for _, g := range a.lib.Games {
		if inGroup(g, a.system, a.group) {
			n++
		}
	}
	return n
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// dayNames and monthNames are the clock's, translated where shown (time.Format is English only).
var (
	dayNames   = [...]string{n("Sun"), n("Mon"), n("Tue"), n("Wed"), n("Thu"), n("Fri"), n("Sat")}
	monthNames = [...]string{n("Jan"), n("Feb"), n("Mar"), n("Apr"), n("May"), n("Jun"), n("Jul"), n("Aug"), n("Sep"), n("Oct"), n("Nov"), n("Dec")}
)

func (a *app) drawSystems(dst *ebiten.Image) {
	th := a.th
	ps := a.picks()
	title := tr("Choose a system")
	if len(ps) == 0 {
		title = tr("No system folders found")
	}
	tw, _ := measure(title, a.font)
	a.drawText(dst, title, a.font, (float64(a.w)-tw)/2, a.px(th.Pad+th.FontSize*0.8), th.Accent)
	now := time.Now()
	clock := fmt.Sprintf("%s %d %s   %s", tr(dayNames[now.Weekday()]), now.Day(), tr(monthNames[now.Month()-1]), now.Format("15:04"))
	cw, _ := measure(clock, a.font)
	a.drawText(dst, clock, a.font, float64(a.w)-a.px(th.Pad)-cw, a.px(th.Pad+th.FontSize*0.8), th.Text)
	layout := a.sysLayout()
	if layout == "carousel" {
		a.drawSysRing(dst, ps)
	}
	for i, p := range ps {
		if layout == "carousel" {
			break // drawn above
		}
		x, y, w, h := a.sysItem(i, len(ps))
		if x+w < 0 || x > float64(a.w) || y+h < 0 || y > float64(a.h) {
			continue
		}
		sel := i == a.sysSel
		// meta is the dim line: maker, year and games count, in the theme's order
		var meta []string
		for _, s := range th.Systems.Show {
			inf := a.sysInfo(p.system)
			switch {
			case s == "count":
				meta = append(meta, trf("%d games", p.count))
			case s == "maker" && inf.Maker != "":
				meta = append(meta, inf.Maker)
			case s == "year" && inf.Year > 0:
				meta = append(meta, fmt.Sprint(inf.Year))
			}
		}
		var img *ebiten.Image
		lbl := p.label
		if a.sysShows("image") {
			var named bool
			if img, named = a.sysPicture(p.system, th.Systems.Image, th.Systems.Logo); named {
				lbl = ""
			}
		}
		if !a.sysShows("label") && img != nil {
			lbl = ""
		}
		if layout == "list" {
			h -= a.px(6)
			bg := th.Panel
			if sel {
				bg = th.TileSel
			}
			vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), bg, false)
			if sel {
				vector.FillRect(dst, float32(x), float32(y), float32(a.px(3)), float32(h), th.Accent, false)
			}
			tx := x + a.px(20)
			if img != nil {
				iw, ih := fitIn(img, h*2, h-a.px(8))
				drawFace(dst, img, tx, y+(h-ih)/2, iw, ih, 1)
				tx += h*2 + a.px(12)
			}
			ty := y + (h-a.px(th.FontSize)*1.3)/2
			a.drawText(dst, lbl, a.font, tx, ty, th.Text)
			c := strings.Join(meta, "  ·  ")
			cw, _ := measure(c, a.small)
			a.drawText(dst, c, a.small, x+w-a.px(20)-cw, ty+a.px(th.FontSize-th.SmallSize)/2, th.Dim)
			continue
		}
		// grid and strip: a card with the picture on top and the text under it; without
		// cards the entries float, and all but the selected one are dimmed
		bright, txt := 1.0, th.Text
		if th.Systems.Cards {
			bg := dim(th.Panel, 0xe0)
			if sel {
				bg = th.TileSel
			}
			r := a.px(12)
			fillRound(dst, x, y, w, h, r, bg)
			if sel {
				strokeRound(dst, x, y, w, h, r, a.px(2), th.Accent)
			}
		} else if !sel {
			bright, txt = 0.35, th.Dim
		}
		if layout == "strip" && !th.Systems.Cards { // brightens as it slides into the middle, not at once
			bright = 0.35 + 0.65*a.sysNear(i, len(ps))
		}
		inset, lineH, smallH := a.px(12), a.px(th.FontSize*1.3), a.px(th.SmallSize*1.4)
		textH := smallH * float64(min(len(meta), 1))
		if lbl != "" {
			textH += lineH
		}
		if img != nil {
			iw, ih := fitIn(img, w-2*inset, h-2*inset-textH)
			drawFace(dst, img, x+(w-iw)/2, y+inset+(h-2*inset-textH-ih)/2, iw, ih, bright)
		}
		ty := y + h - inset - textH
		if img == nil {
			ty = y + (h-textH)/2
		}
		for _, l := range wrap(lbl, a.font, w-2*inset, 1) {
			lw, _ := measure(l, a.font)
			a.drawText(dst, l, a.font, x+(w-lw)/2, ty, txt)
			ty += lineH
		}
		if len(meta) > 0 {
			c := strings.Join(meta, " · ")
			cw, _ := measure(c, a.small)
			a.drawText(dst, c, a.small, x+(w-min(cw, w))/2, ty, th.Dim)
		}
	}
	if a.sysShows("description") && a.sysSel < len(ps) {
		_, y := a.sysArea()
		y += a.px(th.FontSize * 0.4)
		dw := math.Min(float64(a.w)-2*a.px(th.Pad), a.px(900))
		for _, l := range wrap(a.sysInfo(ps[a.sysSel].system).Description, a.font, dw, 3) {
			lw, _ := measure(l, a.font)
			a.drawText(dst, l, a.font, (float64(a.w)-lw)/2, y, th.Dim)
			y += a.px(th.FontSize * 1.4)
		}
	}
	help := helpLine(tip{moves(), tr("wheel"), tr("choose")}, tip{hint("ok"), tr("click"), tr("open")}, tip{hint("menu"), tr("right-click"), tr("settings")},
		tip{hint("rescan"), "", tr("rescan folders")}, tip{hint("fullscreen"), "", tr("fullscreen")})
	if len(ps) == 0 {
		help = trf("Put games in system folders (scummvm/, dos/, snes/, psx/… as in ES-DE) inside a game folder, then add it in settings: %s", hint("menu"))
	}
	st := a.statusLine(help)
	if w := float64(a.w) - 2*a.px(th.Pad) - a.barWidth(); a.barWidth() > 0 {
		st = strings.Join(wrap(st, a.small, w, 1), "")
	}
	a.drawText(dst, st, a.small, a.px(th.Pad), float64(a.h)-a.px(th.SmallSize*1.7), th.Dim)
}

// drawSysRing draws the systems page as the library's carousel: each system's logo (else its
// picture, else its name) on a ring, all centred on one line whatever their heights, each with its
// mirror image under it, turning to the selected one the short way round. Its hit rects go in a.rects for the mouse.
func (a *app) drawSysRing(dst *ebiten.Image, ps []pick) {
	th, ring, n := a.th, a.th.Ring, len(ps)
	top, bottom := a.sysArea()
	refl := min(max(ring.Reflection, 0), 1)
	bw, bh := a.px(th.Systems.ItemW), a.px(th.Systems.ItemH)
	if k := (bottom - top) / (bh * th.Box.Zoom * (1 + 0.4*refl)); k < 1 { // the front one, grown, and its mirror image fit
		bw, bh = bw*k, bh*k
	}
	step := ring.Spacing * math.Pi / 180
	r := bw * 1.1 / math.Sin(step) // neighbours a little more than a logo's width apart
	a.carSlot = r * math.Sin(step) // for dragging it round
	mid := top + (bottom-top-bh*th.Box.Zoom*0.4*refl)/2
	c := cam{vx: float64(a.w) / 2, vy: mid, dist: r * 1.8} // looking straight at the line: it stays level further round
	type entry struct {
		i      int
		z      float64
		f      face
		bright float64
	}
	var es []entry
	base := int(math.Round(a.sysPos))
	lo, hi := slots(n, int(88/ring.Spacing))
	for k := lo; k <= hi; k++ {
		ang := (float64(base+k) - a.sysPos) * step
		if math.Abs(ang) > 88*math.Pi/180 {
			continue // edge-on or facing away
		}
		i := mod(base+k, n)
		sin, cos := math.Sincos(ang)
		pop := 1 + (th.Box.Zoom-1)*math.Max(0, 1-math.Abs(ang)/step) // the one in front stands out
		ctr := v3{c.vx + r*sin, mid, r * (1 - cos)}
		bright := 1 - 0.55*(1-cos)/2 // darker further round
		e := entry{i: i, z: ctr.z, bright: bright}
		if img := a.ringImage(ps[i]); img != nil {
			w, h := fitIn(img, bw*pop, bh*pop)
			ex, ey := v3{cos, 0, sin}.mul(w/2), v3{0, h / 2, 0}
			l, r := ctr.sub(ex), ctr.add(ex)
			e.f = whole(img, l.sub(ey), r.sub(ey), l.add(ey), r.add(ey), float32(bright))
		} else { // no picture: its name, a flat label at its place
			e.f.tl = ctr
		}
		es = append(es, e)
	}
	slices.SortFunc(es, func(p, q entry) int { return cmp.Compare(q.z, p.z) }) // far first
	for _, e := range es {
		if e.f.img != nil && refl > 0 {
			drawReflection(dst, c, e.f, e.f.bl.y, refl, 1)
		}
	}
	for _, e := range es {
		if e.f.img == nil {
			lbl := wrap(ps[e.i].label, a.captionFace, bw, 1)
			x, y := c.proj(e.f.tl)
			if len(lbl) > 0 {
				lw, lh := measure(lbl[0], a.captionFace)
				a.drawText(dst, lbl[0], a.captionFace, x-lw/2, y-lh/2, lerp(th.Bg, th.Text, e.bright))
				a.rects = append(a.rects, hitRect{i: e.i, x: x - lw/2, y: y - lh/2, w: lw, h: lh})
			}
			continue
		}
		x0, y0, x1, y1 := drawQuad(dst, c, e.f, nil)
		a.rects = append(a.rects, hitRect{i: e.i, x: x0, y: y0, w: x1 - x0, h: y1 - y0})
	}
	slices.Reverse(a.rects) // nearest first, so clicks pick the one on top
}

// fitIn scales img to fit inside maxW × maxH, keeping its shape.
func fitIn(img *ebiten.Image, maxW, maxH float64) (w, h float64) {
	b := img.Bounds()
	k := max(min(maxW/float64(b.Dx()), maxH/float64(b.Dy())), 0)
	return float64(b.Dx()) * k, float64(b.Dy()) * k
}

// sysPicture is what stands for system sys: with logo its logo, which is its name too (named), else its
// picture at the theme's path pattern, else its logo all the same, else the built-in machine; nil if it has none.
func (a *app) sysPicture(sys, pattern string, logo bool) (img *ebiten.Image, named bool) {
	if sys == favSys {
		return a.favImage(), false
	}
	l := a.sysLogo(sys)
	if logo && l != nil {
		return l, true
	}
	return cmp.Or(a.sysImageOf(sys, pattern), l, a.sysImageOf(sys, "machines/{system}.png")), false
}

// favImage is the Favorites entry's picture: a heart, with room around it or it would outsize the consoles.
func (a *app) favImage() *ebiten.Image {
	return a.madeImage("made:heart", func() *ebiten.Image {
		img := ebiten.NewImage(340, 340)
		drawIcon(img, '♥', 170, 170, 240, heartColor)
		return img
	})
}

// ringImage is entry p's picture on the ring, which writes no names: one that isn't a logo gets its name under it.
func (a *app) ringImage(p pick) *ebiten.Image {
	pic, named := a.sysPicture(p.system, a.th.Systems.Image, a.th.Systems.Logo)
	if pic == nil || named {
		return pic
	}
	return a.madeImage("made:"+p.system+":"+p.label, func() *ebiten.Image {
		f := &text.GoTextFace{Source: a.font.Source, Size: 60}
		lw, lh := measure(p.label, f)
		pw, ph := fitIn(pic, 480, 280)
		w := max(pw, lw)
		img := ebiten.NewImage(int(math.Ceil(w)), int(math.Ceil(ph+lh)))
		drawFace(img, pic, (w-pw)/2, 0, pw, ph, 1)
		a.drawText(img, p.label, f, (w-lw)/2, ph, a.th.Text)
		return img
	})
}

// madeImage keeps the picture draw makes with the systems' others, until the theme changes.
func (a *app) madeImage(key string, draw func() *ebiten.Image) *ebiten.Image {
	if img := a.sysImgs[key]; img != nil {
		return img
	}
	img := draw()
	if a.sysImgs == nil {
		a.sysImgs = map[string]*ebiten.Image{}
	}
	a.sysImgs[key] = img
	return img
}

// sysImageOf is system sys's picture from the theme, at path pattern ([systems] image, the pane's system_image), or nil. Loaded once per theme.
// shortcut: decoded on the UI thread on first draw; fine for a few dozen small pictures, move to the art loader if themes ship big ones.
func (a *app) sysImageOf(sys, pattern string) *ebiten.Image {
	key := strings.ReplaceAll(pattern, "{system}", sys)
	return a.onceImage(key, func() ([]byte, error) { return a.th.ReadFile(key) })
}

// sysLogo is system sys's logo downloaded from ScreenScraper, else the built-in one, or nil.
func (a *app) sysLogo(sys string) *ebiten.Image {
	return a.onceImage(logoKey+sys, func() ([]byte, error) {
		if b, err := os.ReadFile(scrape.Logo(a.mediaDir(), sys)); err == nil {
			return b, nil
		}
		return a.th.ReadFile("logos/" + sys + ".png")
	})
}

// logoKey prefixes downloaded system logos in sysImgs, so a scrape can drop just those.
const logoKey = "logo:"

// onceImage decodes the picture read returns (missing: nil) the first time key is asked for, less its
// clear margins: ScreenScraper's logos have uneven ones, which would set them off centre.
func (a *app) onceImage(key string, read func() ([]byte, error)) *ebiten.Image {
	if img, ok := a.sysImgs[key]; ok {
		return img
	}
	var img *ebiten.Image
	b, err := read()
	switch {
	case errors.Is(err, fs.ErrNotExist): // themes may picture only some systems
	case err != nil:
		a.status = trf("theme image: %s", err)
	default:
		if m, err := art.DecodeReader(bytes.NewReader(b), 1024); err != nil {
			a.status = trf("theme image: %s", err)
		} else {
			if strings.HasPrefix(key, logoKey) {
				liftDark(m, a.th.Text, a.th.Bg)
			}
			img = ebiten.NewImageFromImage(trimClear(m))
		}
	}
	if a.sysImgs == nil {
		a.sysImgs = map[string]*ebiten.Image{}
	}
	a.sysImgs[key] = img
	return img
}

// liftDark lightens, in place, the parts of logo m too dark to see on a dark theme, towards its text
// colour: logos made for white paper have black letters. A light background leaves them as they are, and
// so does a logo with white in it: its dark parts are the plate its white letters stand on (3DO, MSX).
func liftDark(m image.Image, text, bg theme.Color) {
	p, ok := m.(*image.RGBA)
	if !ok || text.A == 0 || luma(unpm(bg)) > 0.5 {
		return
	}
	px := func(i int) (c [3]float64, al float64) { // RGBA is premultiplied
		al = float64(p.Pix[i+3]) / 255
		return [3]float64{float64(p.Pix[i]) / 255 / al, float64(p.Pix[i+1]) / 255 / al, float64(p.Pix[i+2]) / 255 / al}, al
	}
	var seen, white int
	for i := 0; i+3 < len(p.Pix); i += 4 {
		if p.Pix[i+3] > 128 {
			c, _ := px(i)
			seen++
			if min(c[0], c[1], c[2]) > 0.85 {
				white++
			}
		}
	}
	if white*25 > seen { // over 4% white
		return
	}
	const floor = 0.6 // the least brightness a logo's part keeps
	tc := unpm(text)
	ty := luma(tc)
	for i := 0; i+3 < len(p.Pix); i += 4 {
		if p.Pix[i+3] == 0 {
			continue
		}
		c, al := px(i)
		y := max(luma(c), 0.7*max(c[0], c[1], c[2])) // a strong colour looks brighter than its luma
		if y >= floor || y >= ty {
			continue
		}
		t := (floor - y) / (ty - y)
		for k := range 3 {
			p.Pix[i+k] = uint8(min(255, 255*al*(c[k]+(tc[k]-c[k])*t)))
		}
	}
}

// unpm is c's colour without its premultiplied alpha, 0..1 a channel.
func unpm(c theme.Color) [3]float64 {
	a := max(float64(c.A), 1)
	return [3]float64{float64(c.R) / a, float64(c.G) / a, float64(c.B) / a}
}

func luma(c [3]float64) float64 { return 0.299*c[0] + 0.587*c[1] + 0.114*c[2] }

// trimClear is m without the clear rows and columns around its picture.
func trimClear(m image.Image) image.Image {
	p, ok := m.(*image.RGBA)
	if !ok {
		return m
	}
	b := p.Bounds()
	r := image.Rectangle{Min: b.Max, Max: b.Min}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if p.Pix[p.PixOffset(x, y)+3] > 16 { // fainter is a scaled edge or a stray pixel
				r.Min.X, r.Min.Y, r.Max.X, r.Max.Y = min(r.Min.X, x), min(r.Min.Y, y), max(r.Max.X, x+1), max(r.Max.Y, y+1)
			}
		}
	}
	if r.Empty() {
		return m
	}
	return p.SubImage(r)
}
