package ui

import (
	"fmt"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// label names system sys in the UI.
func label(sys string) string { return library.SystemOf(sys).Label }

// refreshPresent finds the systems to list: those with a folder in a game dir, plus
// ScummVM when it has scummvm.ini targets. Done on start, after scans and when settings
// close, never per frame. Caller holds a.mu (or is Run).
func (a *app) refreshPresent() {
	a.present = library.Present(a.cfg.GameDirs)
	if !slices.Contains(a.present, library.ScummVM) && slices.ContainsFunc(a.lib.Games, func(g library.Game) bool {
		return g.Source == library.FromTarget && !g.Missing
	}) {
		a.present = append([]string{library.ScummVM}, a.present...)
	}
}

// pick is one row of the pick page: a system (no system chosen yet), or one of the
// chosen system's groups ("" being its main library).
type pick struct {
	label         string
	count         int
	system, group string
}

// picks lists the pick page's rows: the systems, or, once one is chosen, its main library
// and its folders (snes/translations, snes/homebrew…).
func (a *app) picks() []pick {
	counts := map[[2]string]int{}
	var groups []string
	for _, g := range a.lib.Games {
		if g.Missing {
			continue
		}
		counts[[2]string{g.Sys(), g.Group}]++
		counts[[2]string{g.Sys(), "*"}]++ // all groups, for the systems page
		if g.Sys() == a.system && g.Group != "" && !slices.Contains(groups, g.Group) {
			groups = append(groups, g.Group)
		}
	}
	var ps []pick
	if a.system == "" {
		for _, s := range a.present {
			ps = append(ps, pick{label(s), counts[[2]string{s, "*"}], s, ""})
		}
		return ps
	}
	slices.Sort(groups)
	if n := counts[[2]string{a.system, ""}]; n > 0 { // dos/ may hold only a game pack folder
		ps = append(ps, pick{"Main library", n, a.system, ""})
	}
	for _, g := range groups {
		ps = append(ps, pick{g + "/", counts[[2]string{a.system, g}], a.system, g})
	}
	return ps
}

// hasGroups reports whether system sys has games in folders, so it opens on its group page.
func (a *app) hasGroups(sys string) bool {
	return slices.ContainsFunc(a.lib.Games, func(g library.Game) bool { return g.Sys() == sys && g.Group != "" && !g.Missing })
}

// sysRow is where row i of n on the pick page is drawn.
func (a *app) sysRow(i, n int) (x, y, w, h float64) {
	h = a.px(a.th.FontSize * 2.6)
	w = math.Min(float64(a.w)-2*a.px(a.th.Pad), a.px(560))
	top := math.Max((float64(a.h)-float64(n)*h)/2, a.px(a.th.FontSize*4))
	return (float64(a.w) - w) / 2, top + float64(i)*h, w, h
}

// openGroup shows the library of a.system's group. Caller holds a.mu.
func (a *app) openGroup(group string) {
	a.group, a.opened, a.sel, a.scroll, a.query = group, true, 0, 0, ""
	a.refilter()
}

// leaveLibrary goes back from a library to its group page, or to the systems page when
// the system has no folders. Caller holds a.mu.
func (a *app) leaveLibrary() {
	a.opened, a.flipOn = false, false
	if a.hasGroups(a.system) {
		a.sysSel = max(slices.IndexFunc(a.picks(), func(p pick) bool { return p.group == a.group }), 0)
	} else {
		a.system, a.sysSel = "", max(slices.Index(a.present, a.system), 0)
	}
	a.refilter()
}

// updateSystems handles input on the pick page: Enter or a click opens the row, Esc goes
// from a group page back to the systems. Caller holds a.mu.
func (a *app) updateSystems(in nav) {
	ps := a.picks()
	n := len(ps)
	if n == 0 { // no system folders yet: only settings make sense
		if in.back || in.ok || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
			a.openMenu()
		}
		return
	}
	a.sysSel = min(a.sysSel, n-1)
	_, wy := a.wheelSteps()
	switch {
	case in.up || in.left || wy < 0:
		a.sysSel = (a.sysSel + n - 1) % n
	case in.down || in.right || wy > 0:
		a.sysSel = (a.sysSel + 1) % n
	}
	moved := a.cursorMoved()
	cx, cy := ebiten.CursorPosition()
	hover := -1
	for i := range ps {
		x, y, w, h := a.sysRow(i, n)
		if fx, fy := float64(cx), float64(cy); fx >= x && fx < x+w && fy >= y && fy < y+h {
			hover = i
		}
	}
	if hover >= 0 && moved {
		a.sysSel = hover
	}
	click := hover >= 0 && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	if click {
		a.sysSel = hover
	}
	switch {
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight):
		a.openMenu()
	case in.back && a.system != "":
		a.system, a.sysSel = "", max(slices.Index(a.present, a.system), 0)
	case in.ok || click:
		p := ps[a.sysSel]
		if a.system == "" {
			a.system = p.system
			if a.hasGroups(p.system) {
				a.sysSel = 0
				return
			}
		}
		a.openGroup(p.group)
	}
}

// libTotal is how many games the library being browsed has.
func (a *app) libTotal() int {
	n := 0
	for _, g := range a.lib.Games {
		if g.Sys() == a.system && g.Group == a.group && !g.Missing {
			n++
		}
	}
	return n
}

func (a *app) drawSystems(dst *ebiten.Image) {
	th := a.th
	ps := a.picks()
	title := "Choose a system"
	if a.system != "" {
		title = label(a.system)
	}
	if len(ps) == 0 {
		title = "No system folders found"
	}
	tw, _ := measure(title, a.font)
	_, y0, _, _ := a.sysRow(0, len(ps))
	a.drawText(dst, title, a.font, (float64(a.w)-tw)/2, y0-a.px(th.FontSize*2.2), th.Accent)
	for i, p := range ps {
		x, y, w, h := a.sysRow(i, len(ps))
		h -= a.px(6)
		bg := th.Panel
		if i == a.sysSel {
			bg = th.TileSel
		}
		vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), bg, false)
		if i == a.sysSel {
			vector.FillRect(dst, float32(x), float32(y), float32(a.px(3)), float32(h), th.Accent, false)
		}
		ty := y + (h-a.px(th.FontSize)*1.3)/2
		a.drawText(dst, p.label, a.font, x+a.px(20), ty, th.Text)
		c := fmt.Sprintf("%d games", p.count)
		cw, _ := measure(c, a.font)
		a.drawText(dst, c, a.font, x+w-a.px(20)-cw, ty, th.Dim)
	}
	st := a.status
	if st == "" {
		back := ""
		if a.system != "" {
			back = "Esc: systems   "
		}
		st = "↑↓/wheel: choose   Enter/click: open   " + back + "Tab/right-click: settings   F5: rescan folders   F11: fullscreen"
	}
	if len(ps) == 0 && a.status == "" {
		st = "Put games in system folders (scummvm/, dos/, snes/, psx/… as in ES-DE) inside a game folder, then add it in settings: Tab"
	}
	a.drawText(dst, st, a.small, a.px(th.Pad), float64(a.h)-a.px(th.SmallSize*1.7), th.Dim)
}
