package ui

import (
	"bytes"
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"image"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/art"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

// gameInfo is what the side pane shows besides art: scraped info and downloaded media paths.
type gameInfo struct {
	info          scrape.Info
	manual, video string
	saves         []library.Save
}

// infoFor returns g's scraped info, reading it from disk the first time. Caller holds a.mu.
func (a *app) infoFor(g library.Game) *gameInfo {
	if gi := a.infos[g.ID]; gi != nil {
		return gi
	}
	gi := loadInfo(a.mediaDir(), a.artDirs(), g)
	gi.saves = a.lib.Saves(g, a.saveFiles())
	a.infos[g.ID] = gi
	return gi
}

// loadInfo reads g's info from the download folder dir, and finds its manual and video there
// or in an art folder. An ES-DE downloaded_media folder among them gives the info ES-DE
// scraped when there is none of ours.
func loadInfo(dir string, artDirs []string, g library.Game) *gameInfo {
	gi := &gameInfo{info: scrape.LoadInfo(dir, g)}
	for _, d := range artDirs {
		gi.manual = cmp.Or(gi.manual, scrape.Media(d, g, "manual"))
		gi.video = cmp.Or(gi.video, scrape.Media(d, g, "video"))
		if in, ok := scrape.GamelistInfo(d, g); ok { // an ES-DE folder: its gamelist.xml fills what ours lacks
			i := &gi.info
			i.Name, i.Description, i.Year, i.Developer = cmp.Or(i.Name, in.Name), cmp.Or(i.Description, in.Description), cmp.Or(i.Year, in.Year), cmp.Or(i.Developer, in.Developer)
			i.Publisher, i.Genre, i.Players, i.Score = cmp.Or(i.Publisher, in.Publisher), cmp.Or(i.Genre, in.Genre), cmp.Or(i.Players, in.Players), cmp.Or(i.Score, in.Score)
		}
	}
	return gi
}

// loadInfos reads, in the background, the info of the open system's games that isn't loaded
// yet, for their scraped titles, then sorts again when the sort needs it (year, rating or
// genre): reading them all over a network share would stall the window. Caller holds a.mu.
func (a *app) loadInfos() {
	var todo []library.Game
	for _, g := range a.lib.Games {
		if inGroup(g, a.system, g.Group) && a.infos[g.ID] == nil {
			todo = append(todo, g)
		}
	}
	if len(todo) == 0 || a.infoLoading {
		return
	}
	a.infoLoading = true
	if needsInfo(a.sort) {
		a.status = trf("Reading info of %d games to sort them…", len(todo))
	}
	dir, dirs, lib, saveFiles := a.mediaDir(), a.artDirs(), a.lib, a.saveFiles
	go func() {
		got := map[string]*gameInfo{}
		for _, g := range todo {
			got[g.ID] = loadInfo(dir, dirs, g)
			got[g.ID].saves = lib.Saves(g, saveFiles())
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.infoLoading = false
		if a.infos == nil {
			a.infos = map[string]*gameInfo{}
		}
		for id, gi := range got {
			if a.infos[id] == nil {
				a.infos[id] = gi
			}
		}
		defer a.loadInfos() // another system opened meanwhile: its games' next
		a.infosIn()
		if needsInfo(a.sort) {
			a.status = trf("Sorted by %s", a.sortLabel())
		}
	}()
}

// infosIn reorders the library once its games' info is in: every order uses the scraped
// titles. A library just opened stays on its first entry, not on the game first by file name.
// Caller holds a.mu.
func (a *app) infosIn() {
	first := a.sel == 0
	a.reorder()
	if first {
		a.sel, a.scroll = 0, 0
		a.snapCarousel()
		a.ensureVisible()
	}
}

// statusTop is where the status line starts; panes and shelves end above it.
func (a *app) statusTop() float64 { return float64(a.h) - a.px(a.th.SmallSize*2.2) }

// paneRect is where the info pane is drawn: the whole view in the item view, else sidePane.
func (a *app) paneRect() (x, y, w, h float64, ok bool) {
	if a.detail {
		pad := a.px(a.th.Pad)
		return pad, a.gridTop(), float64(a.w) - 2*pad, min(a.statusTop(), a.barTop()) - a.gridTop(), true
	}
	if a.th.Pane.Drawer { // slid in from its edge by drawerT, over the games
		x, y, w, h, ok = a.sidePane()
		if !ok || a.drawerT < 0.01 {
			return 0, 0, 0, 0, false
		}
		off := (1 - ease(a.drawerT)) * (w + a.px(a.th.Pad))
		if a.th.Pane.Position == theme.PaneLeft {
			off = -off
		}
		return x + off, y, w, h, true
	}
	return a.sidePane()
}

// sidePane is where the theme puts the info pane beside the games, which lay out around it;
// ok is false when the theme has none or the window is too small for it next to the shelf.
func (a *app) sidePane() (x, y, w, h float64, ok bool) {
	p, pad := a.th.Pane, a.px(a.th.Pad)
	size := a.px(p.Size)
	if p.Size <= 1 { // a share of the window
		if size = p.Size * float64(a.w); p.Position == theme.PaneBottom || p.Position == theme.PaneTop {
			size = p.Size * float64(a.h)
		}
	}
	switch p.Position {
	case theme.PaneRight, theme.PaneLeft:
		if !p.Drawer && (p.Size > 1 && float64(a.w) < size*2.5 || float64(a.w)-size < a.px(360)) { // too narrow for games beside it (a drawer goes over them)
			return 0, 0, 0, 0, false
		}
		if p.Fill { // edge to edge, top to bottom
			if p.Position == theme.PaneRight {
				x = float64(a.w) - size
			}
			return x, 0, size, float64(a.h), true // the touch bar stands on it: drawPane keeps the text above it
		}
		x = pad
		if p.Position == theme.PaneRight {
			x = float64(a.w) - pad - size
		}
		return x, a.gridTop(), size, min(a.statusTop(), a.barTop()) - a.gridTop(), true
	case theme.PaneBottom:
		if a.statusTop()-a.gridTop() < size*2 { // 2, not 2.5: the default third of the height still fits
			return 0, 0, 0, 0, false
		}
		if p.Fill {
			return 0, a.statusTop() - size, float64(a.w), size, true // above the status line, which keeps the key help
		}
		return pad, a.statusTop() - size, float64(a.w) - 2*pad, size, true
	case theme.PaneTop:
		if a.statusTop() < size*2 {
			return 0, 0, 0, 0, false
		}
		if p.Fill {
			return 0, 0, float64(a.w), size, true
		}
		return pad, pad, float64(a.w) - 2*pad, size, true
	}
	return 0, 0, 0, 0, false
}

// inRect reports whether point x, y is inside r (x, y, w, h).
func inRect(r [4]float64, x, y int) bool {
	fx, fy := float64(x), float64(y)
	return fx >= r[0] && fx < r[0]+r[2] && fy >= r[1] && fy < r[1]+r[3]
}

// inPane reports whether window point x, y is on the info pane.
func (a *app) inPane(x, y int) bool {
	px, py, pw, ph, ok := a.paneRect()
	fx, fy := float64(x), float64(y)
	return ok && fx >= px && fx < px+pw && fy >= py && fy < py+ph
}

// content is the horizontal span left for the shelf or grid beside a side pane.
func (a *app) content() (x0, x1 float64) {
	x, _, w, _, ok := a.sidePane()
	switch {
	case !ok || a.th.Pane.Drawer || a.th.Pane.Position == theme.PaneBottom || a.th.Pane.Position == theme.PaneTop:
		return 0, float64(a.w)
	case a.th.Pane.Position == theme.PaneLeft:
		return x + w, float64(a.w)
	}
	return 0, x
}

// edgeShadow darkens the window just outside a filled pane's inner edge, fading away from
// it, as if the pane stood above the games: k is its strength, 0..1.
func (a *app) edgeShadow(dst *ebiten.Image, x, y, w, h, k float64) {
	const bands = 14
	step := a.px(2)
	for i := range bands {
		c := dim(black, uint8(110*k*math.Pow(1-float64(i)/bands, 2)))
		d := float64(i) * step
		switch {
		case a.th.Pane.Position == theme.PaneTop: // the shadow falls below it
			vector.FillRect(dst, float32(x), float32(y+h+d), float32(w), float32(step), c, false)
		case y > 0: // a bottom pane: the shadow rises above it
			vector.FillRect(dst, float32(x), float32(y-d-step), float32(w), float32(step), c, false)
		case x > 0: // right: the shadow falls to its left
			vector.FillRect(dst, float32(x-d-step), float32(y), float32(step), float32(h), c, false)
		default:
			vector.FillRect(dst, float32(x+w+d), float32(y), float32(step), float32(h), c, false)
		}
	}
}

// maxSaves is how many of a game's saves and save states the pane lists, newest first.
const maxSaves = 8

// drawPane shows the selected game's info, laid out by the theme's pane sections.
func (a *app) drawPane(dst *ebiten.Image) {
	a.paneMax, a.paneAuto, a.artRect = 0, 0, [4]float64{} // until text that doesn't fit, or the art, is drawn
	px0, py0, pw, ph, ok := a.paneRect()
	if !ok || len(a.shown) == 0 {
		return
	}
	th := a.th
	g := a.gameAt(a.shown[a.sel])
	gi := a.infoFor(g)
	in := gi.info
	b := a.artFor(g)
	f := a.paneFace
	radius, filled := a.px(th.Pane.Radius), th.Pane.Fill && !a.detail
	if filled {
		radius = 0
		a.edgeShadow(dst, px0, py0, pw, ph, th.Pane.Shadow)
	}
	for i := 6.0; i >= 1 && th.Pane.Shadow > 0 && !filled; i-- { // soft shadow: stacked sheets, each wider and so fainter at its rim
		o := a.px(i * 3)
		fillRound(dst, px0-o, py0-o+a.px(6), pw+2*o, ph+2*o, radius+o, dim(black, uint8(38*th.Pane.Shadow)))
	}
	if a.paneImg != nil {
		drawFace(dst, a.paneImg, px0, py0, pw, ph, 1)
	} else {
		alpha := uint8(0xf0)
		if filled {
			alpha = 0xff // it covers the games: what is under it would show through as ghosts
		}
		fillRound(dst, px0, py0, pw, ph, radius, dim(th.Panel, alpha))
	}
	if bw := th.Pane.Border; bw > 0 && !filled {
		strokeRound(dst, px0, py0, pw, ph, radius, a.px(bw), cmp.Or(th.Pane.BorderColor, dim(th.Accent, 0x60)))
	}
	inset := a.px(18)
	if filled {
		inset = a.px(26) // more air in a pane that meets the window's edges
	}
	x, y, w, bottom := px0+inset, py0+inset, pw-2*inset, min(py0+ph-inset, a.barTop())
	// from the faces, not the theme's sizes: the item view draws them bigger
	titleH, textH, headH := a.titleFace.Size*1.22, a.paneFace.Size*1.6, a.px(th.SmallSize*2.4)
	iconS := a.paneFace.Size * 1.15 // the pictures before headings and detail rows
	cols := th.Pane.Columns
	wide := pw > ph*1.2 && len(cols) == 0 // e.g. a bottom pane: art on the left, text beside it

	// art fills a fixed frame, so the text below doesn't jump as the cover, mix image and video
	// take turns: the video once it plays, else the mix image, else the cover with its spine.
	art := func(fx, fy, fw, fh float64) {
		pa := th.Pane.Art
		a.artRect = [4]float64{fx, fy, fw, fh}
		if pa.Bg.A > 0 { // unset: no frame, the picture floats on the pane
			fillRound(dst, fx, fy, fw, fh, a.px(pa.Radius), pa.Bg)
		}
		if pa.Border > 0 { // drawn last, over the picture's edge
			defer strokeRound(dst, fx, fy, fw, fh, a.px(pa.Radius), a.px(pa.Border), cmp.Or(pa.BorderColor, dim(th.Accent, 0x60)))
		}
		fit := func(img *ebiten.Image, maxW, maxH float64) (float64, float64) {
			ib := img.Bounds()
			k := min(maxW/float64(ib.Dx()), maxH/float64(ib.Dy()))
			return float64(ib.Dx()) * k, float64(ib.Dy()) * k
		}
		pad := a.px(3) // a thin margin: the picture fills the frame
		show := func(img *ebiten.Image) {
			iw, ih := fit(img, fw-2*pad, fh-2*pad)
			if pa.Fit == "cover" { // fill the frame edge to edge; what sticks out is cut off
				k := max(fw/iw, fh/ih)
				iw, ih = iw*k, ih*k
			}
			drawFace(dst.SubImage(rect(fx, fy, fx+fw, fy+fh)).(*ebiten.Image), img, fx+(fw-iw)/2, fy+(fh-ih)/2, iw, ih, 1)
		}
		switch v := a.previewImg(g.ID); {
		case v != nil:
			show(v)
			if a.pvPaused { // two bars, bottom left
				s := a.px(16)
				bx, by := fx+pad+a.px(8), fy+fh-pad-a.px(8)-s
				fillRound(dst, bx-a.px(6), by-a.px(6), s+a.px(12), s+a.px(12), a.px(6), dim(black, 0xa0))
				vector.FillRect(dst, float32(bx), float32(by), float32(s*0.35), float32(s), th.Text, false)
				vector.FillRect(dst, float32(bx+s*0.65), float32(by), float32(s*0.35), float32(s), th.Text, false)
			}
			return
		case b.mix != nil:
			show(b.mix)
			return
		case b.shot != nil:
			show(b.shot)
			return
		case !b.extrasDone && !isFolder(g):
			return // its mix image or screenshot may still be loading: an empty frame, not a flash of the cover
		}
		cover := a.coverImg(g)
		cw, ch := fit(cover, fw-2*pad, fh-2*pad)
		sw, gap := 0.0, a.px(6)
		if b.spine != nil {
			sw = ch * aspect(b.spine.Bounds()) // its own shape, not the theme's slot
			if k := (fw - 2*pad) / (cw + sw + gap); k < 1 {
				cw, ch, sw = cw*k, ch*k, sw*k
			}
		}
		left := fx + (fw-cw-sw-gap*min(sw, 1))/2
		top := fy + (fh-ch)/2
		if b.spine != nil {
			drawFace(dst, b.spine, left, top, sw, ch, 1)
			left += sw + gap
		}
		drawFace(dst, cover, left, top, cw, ch, 1)
	}
	if len(cols) == 0 {
		cols = [][]string{th.Pane.Sections}
	}
	wide = wide && slices.Contains(cols[0], "art")
	if wide {
		aw := w * 0.36
		art(x, y, aw, bottom-y)
		x, w = x+aw+inset, w-aw-inset
	}
	// What comes after a column's art scrolls, by paneScroll lines up to that column's own
	// overflow (measured last frame), drawn on a clip of the room left below the art.
	if len(a.paneOver) != len(cols) {
		a.paneOver = make([]int, len(cols))
	}
	whole, x0, top, colW := dst, x, y, (w-inset*float64(len(cols)-1))/float64(len(cols))
	var scrolling bool
	clipTop := top
	fits := func(h float64) bool { return scrolling || y+h <= bottom }
	// heading starts a section with its picture, a small accent label and a hairline after it.
	heading := func(icon rune, label string) {
		y += a.px(6) // air between sections
		if !fits(headH) {
			y = bottom
			return
		}
		mid := y + a.px(th.SmallSize*0.7)
		drawIcon(dst, icon, x+iconS/2, mid, iconS, th.Accent)
		lx := x + iconS + a.px(8)
		a.drawText(dst, label, a.small, lx, y, th.Accent)
		lw, _ := measure(label, a.small)
		vector.FillRect(dst, float32(lx+lw+a.px(10)), float32(mid), float32(x+w-lx-lw-a.px(10)), float32(a.px(1)), dim(th.Accent, 0x40), false)
		y += headH - a.px(6)
	}
	// pill draws a rounded chip at (cx, y) and returns its width.
	pill := func(cx float64, label string, lit bool) float64 {
		tw, _ := measure(label, a.small)
		pw, phh := tw+a.px(18), a.px(th.SmallSize*1.75)
		col := th.Dim
		if lit {
			col = th.Text
			fillRound(dst, cx, y, pw, phh, phh/2, dim(th.Accent, 0x60))
		}
		strokeRound(dst, cx, y, pw, phh, phh/2, a.px(1), dim(col, 0x90))
		a.drawText(dst, label, a.small, cx+a.px(9), y+(phh-a.px(th.SmallSize*1.2))/2, col)
		return pw
	}
	for ci, sections := range cols {
		x, y, w, dst, scrolling, clipTop = x0+float64(ci)*(colW+inset), top, colW, whole, false, top
		if ci > 0 { // a hairline between columns
			vector.FillRect(dst, float32(x-inset/2), float32(top), float32(a.px(1)), float32(bottom-top), dim(th.Accent, 0x40), false)
		}
		from, off := slices.Index(sections, "art")+1, float64(min(a.paneScroll, a.paneOver[ci]))*textH
		if !a.paneTouched { // left alone, what doesn't fit drifts slowly into view
			off = marquee(float64(a.paneOver[ci])*textH, a.px(th.Pane.TextSz*0.6), 3, a.focusSecs())
			a.paneAuto = max(a.paneAuto, int(off/textH))
		}
		if wide {
			from = 0 // the art is beside the text
		} else if from > 0 && from < len(sections) && sections[from] == "title" {
			from++ // the name and its chips stay put: only what follows them scrolls
		}
	sectionLoop:
		for si, sec := range sections {
			if si == from {
				scrolling, clipTop = true, y
				dst = whole.SubImage(rect(x-a.px(4), y, x+w+a.px(4), bottom)).(*ebiten.Image)
				y -= off
			}
			if y >= bottom && !scrolling {
				break
			}
			if isFolder(g) && sec != "art" && sec != "title" { // a folder has no details, media or story
				continue
			}
			switch sec {
			case "system": // which system this is: its picture, name, maker and year, and how many games
				sys := cmp.Or(a.system, g.Sys())
				if sys == favSys { // the game's own system
					sys = g.Sys()
				}
				si := a.sysInfo(sys)
				img, logo := a.sysPicture(sys, cmp.Or(th.Pane.SysImage, th.Systems.Image), th.Pane.SysLogo)
				hh, pillH := f.Size*2.8, a.px(th.SmallSize*1.75)
				if logo {
					hh = f.Size * 4.4 // the logo is the name: give it room to read
				}
				if !fits(hh) {
					continue
				}
				tx := x
				count := trf("%d games", a.libTotal())
				cw, _ := measure(count, a.small)
				cw += a.px(18)
				if img != nil {
					iw, ih := fitIn(img, hh*2.2, hh)
					if logo { // wide logos: up to half the header, beside the maker and year
						iw, ih = fitIn(img, w*0.5, hh)
					}
					drawFace(dst, img, x, y+(hh-ih)/2, iw, ih, 1)
					tx += iw + a.px(14)
				}
				if l := wrap(si.Label, f, x+w-tx-cw-a.px(10), 1); len(l) > 0 && !logo {
					a.drawText(dst, l[0], f, tx, y+hh/2-f.Size*1.45, th.Text)
				}
				sub := si.Maker
				if si.Year > 0 {
					sub = strings.TrimPrefix(sub+"  ·  "+strconv.Itoa(si.Year), "  ·  ")
				}
				subY := y + hh/2 + a.px(3)
				if logo {
					subY = y + (hh-a.px(th.SmallSize*1.2))/2
				}
				for _, t := range []string{sub, strconv.Itoa(si.Year)} { // clear of the count, as the name: the year alone, or nothing, beats "…"
					if tw, _ := measure(t, a.small); tw <= x+w-tx-cw-a.px(10) && t != "0" {
						a.drawText(dst, t, a.small, tx, subY, th.Dim)
						break
					}
				}
				top := y
				y += (hh - pillH) / 2
				pill(x+w-cw, count, false)
				y = top + hh + a.px(10)
				vector.FillRect(dst, float32(x), float32(y), float32(w), float32(a.px(1)), dim(th.Accent, 0x40), false)
				y += a.px(14)
			case "art":
				if !wide {
					ar := 0.75 // full width for 4:3 video and screenshots
					if th.Pane.Art.Height >= 1 {
						ar = 1 // a column of its own (puffbanner): as tall as wide
					}
					fh := min(w*ar, (bottom-y)*th.Pane.Art.Height)
					if room := bottom - y - textH*7; fh > room { // a short pane (a phone): smaller art, down to half, so the text has room to read
						fh = max(room, fh/2)
					}
					art(x, y, w, fh)
					y += fh + a.px(16)
				}
			case "title":
				hx := 0.0 // a favorite's heart stands left of its name
				if g.Favorite {
					hx = a.titleFace.Size * 1.1
				}
				lines := 3
				if scrolling {
					lines = math.MaxInt // all of it: the pane's text scrolls
				}
				name := wrap(a.title(g), a.titleFace, w-hx, lines)
				if th.Pane.TitleLogo && !isFolder(g) && (b.logo != nil || !b.extrasDone) { // the logo, centred; room kept for it while it loads
					if lh := titleH * 2.4; b.logo != nil && fits(lh) {
						iw, ih := fitIn(b.logo, w, lh)
						drawFace(dst, b.logo, x+(w-iw)/2, y+(lh-ih)/2, iw, ih, 1)
					}
					name, y = nil, y+titleH*2.4+a.px(8)
				}
				for i, l := range name {
					if fits(titleH) {
						if i == 0 && g.Favorite {
							hs := a.titleFace.Size * 0.8
							drawHeart(dst, x, y+(titleH-hs)/2-a.px(2), hs, heartColor)
						}
						a.drawText(dst, l, a.titleFace, x+hx, y, th.Text)
					}
					y += titleH
				}
				sub := []string{strings.TrimPrefix(sourceLabel(g), fav(g))} // the heart is by the name
				if isFolder(g) {
					sub = append(sub, trf("%d games", a.folderCount(g.Group)))
				} else {
					for _, s := range []string{in.Year, tr(mediumLabels[a.mediumFor(g)])} {
						if s != "" {
							sub = append(sub, s)
						}
					}
				}
				if fits(textH) {
					cx := x
					for i, s := range sub { // chips: where it is from first, lit
						cx += pill(cx, s, i == 0) + a.px(6)
					}
					fh := a.px(th.Pane.TextSz * 1.05) // where the game is from, as flags at the right
					fx := x + w
					for _, r := range slices.Backward(regions(g.Name)) {
						fx -= fh * 1.5
						drawFlag(dst, r, fx, y+a.px(2), fh*1.5, fh)
						fx -= a.px(6)
					}
				}
				y += textH + a.px(8)
				// your own stars when you rated it (F9), else the scraped score as stars (it is out
				// of 20); the scraped score as a number, and the age rating, beside them
				sc, err := strconv.ParseFloat(in.Score, 64)
				if (g.Stars > 0 || err == nil || in.Rating != "") && fits(textH) {
					cx, s := x, a.px(th.Pane.TextSz*1.05)
					if g.Stars > 0 || err == nil {
						frac, on := min(sc/20, 1), th.Accent
						if g.Stars > 0 {
							frac, on = g.Stars/5, th.Text // yours: bright, so it reads apart from the scraped one
						}
						cx += stars(dst, cx, y+a.px(2), s, frac, on, dim(th.Text, 0x30)) + a.px(8)
					}
					var parts []string
					if g.Stars > 0 {
						parts = append(parts, tr("yours"))
					}
					if err == nil {
						parts = append(parts, fmt.Sprintf("%.1f", sc/2))
					}
					label := strings.Join(parts, " · ")
					if label != "" {
						a.drawText(dst, label, f, cx, y, th.Dim)
						lw, _ := measure(label, f)
						cx += lw + a.px(14)
					}
					if in.Rating != "" {
						pill(cx, in.Rating, true)
					}
					y += textH + a.px(6)
				}
				y += a.px(6)
			case "details":
				rows := [][2]string{{tr("Genre"), in.Genre}, {tr("Players"), in.Players}, {tr("Developer"), in.Developer}, {tr("Publisher"), in.Publisher}, {tr("Path"), gamePath(g)}}
				icons := []rune{'🕹', '🗣', '🖥', '⚑', '🖴'}
				lw, any := 0.0, false
				for _, r := range rows {
					if tw, _ := measure(r[0], f); r[1] != "" {
						lw, any = max(lw, tw), true
					}
				}
				lx := x + iconS + a.px(12) // labels after the pictures
				lw += iconS + a.px(12)
				if any {
					heading('🛈', tr("DETAILS"))
				}
				for ri, r := range rows {
					if r[1] == "" {
						continue
					}
					lines := wrap(r[1], f, w-lw-a.px(14), 2)
					if r[0] == tr("Path") { // one line, cut on the left: the game's own folder is the end
						lines = []string{fitLeft(r[1], f, w-lw-a.px(14))}
					}
					for i, l := range lines {
						if fits(textH) {
							if i == 0 {
								drawIcon(dst, icons[ri], x+iconS/2, y+textH*0.4, iconS, dim(th.Dim, 0xe0))
								a.drawText(dst, r[0], f, lx, y, th.Dim)
							}
							a.drawText(dst, l, f, x+lw+a.px(14), y, th.Text)
						}
						y += textH
					}
				}
				if any {
					y += a.px(8)
				}
				if len(gi.saves) == 0 {
					continue
				}
				heading('💾', tr("SAVES"))
				for i, s := range gi.saves {
					if !fits(textH) {
						break
					}
					if i == maxSaves {
						a.drawText(dst, trf("…and %d more", len(gi.saves)-i), f, x, y, th.Dim)
						y += textH
						break
					}
					name, icon := trf("Save (%s)", s.Ext), '🖬'
					if s.State != "" {
						name, icon = trf("Save state %s", s.State), '⟲'
					}
					at := when(s.Time)
					tw, _ := measure(at, f)
					drawIcon(dst, icon, x+iconS/2, y+textH*0.4, iconS, dim(th.Dim, 0xe0))
					if l := wrap(name, f, w-tw-iconS-a.px(26), 1); len(l) > 0 {
						a.drawText(dst, l[0], f, x+iconS+a.px(12), y, th.Text)
					}
					a.drawText(dst, at, f, x+w-tw, y, th.Dim)
					y += textH
				}
				y += a.px(8)
			case "media":
				heading('🖼', tr("MEDIA"))
				cx, gap, rowH := x, a.px(6), a.px(th.SmallSize*1.75)
				for _, m := range []struct {
					label string
					have  bool
				}{{strings.TrimSpace(hint("manual") + " " + tr("Manual")), gi.manual != ""}, {strings.TrimSpace(hint("video") + " " + tr("Video")), gi.video != ""}, {tr("Spine"), b.spine != nil}, {tr("Box back"), b.back != nil}, {tr("Mix"), b.mix != nil}} {
					tw, _ := measure(m.label, a.small)
					if cx > x && cx+tw+a.px(18) > x+w { // next row
						cx, y = x, y+rowH+gap
					}
					if !fits(rowH) {
						break
					}
					cx += pill(cx, m.label, m.have) + gap
				}
				y += rowH + a.px(14)
			case "description":
				if in.Description == "" {
					continue
				}
				heading('🖹', tr("ABOUT"))
				for _, l := range wrap(in.Description, f, w, math.MaxInt) {
					if !fits(textH) {
						break sectionLoop
					}
					if y+textH > clipTop && y < bottom { // drawn only where it shows
						a.drawText(dst, l, f, x, y, dim(th.Text, 0xd0))
					}
					y += textH
				}
			}
		}
		a.paneOver[ci] = 0
		if scrolling {
			a.paneOver[ci] = max(int(math.Ceil((y+off-bottom)/textH)), 0)
			if y > bottom+1 { // more below: the only hint, on a phone, that it scrolls
				mw, _ := measure("…", f)
				a.drawText(whole, "…", f, x+w-mw, bottom, th.Accent) // in the inset under the text
			}
		}
		a.paneMax = max(a.paneMax, a.paneOver[ci])
	}
	a.paneScroll = min(a.paneScroll, a.paneMax)
}

// scrollPane scrolls the pane's text by d lines, within what was last drawn.
func (a *app) scrollPane(d int) {
	if !a.paneTouched { // by hand from now on, from where it had drifted to
		a.paneTouched, a.paneScroll = true, a.paneAuto
	}
	a.paneScroll = min(max(a.paneScroll+d, 0), a.paneMax)
}

// openMedia opens the selected game's manual or video ("manual"/"video") in the
// system viewer. Caller holds a.mu.
func (a *app) openMedia(kind string) {
	if len(a.shown) == 0 {
		return
	}
	g := a.gameAt(a.shown[a.sel])
	gi := a.infoFor(g)
	p := map[string]string{"manual": gi.manual, "video": gi.video}[kind]
	if p == "" {
		a.status = trf(map[string]string{"manual": n("No manual for %s — turn it on in settings (%s) and download missing media"), "video": n("No video for %s — turn it on in settings (%s) and download missing media")}[kind], g.Name, hint("menu"))
		return
	}
	if ebiten.IsFullscreen() {
		ebiten.SetFullscreen(false) // or the viewer opens hidden behind the window
	}
	a.status = tr(map[string]string{"manual": n("Opening manual…"), "video": n("Opening video…")}[kind])
	go func() {
		slog.Info("open media", "kind", kind, "path", p)
		if err := OpenMedia(kind, p); err != nil {
			slog.Warn("open media", "path", p, "err", err)
			a.setStatus(trf("Could not open %s: %s", tr(kind), err))
		}
	}()
}

// OpenMedia opens a manual or video ("manual"/"video") in the system viewer. A host without
// a desktop opener (Android) replaces it.
var OpenMedia = func(kind, path string) error {
	args := openArgs(runtime.GOOS, path)
	if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(err.Error() + " " + string(out)))
	}
	return nil
}

// openArgs is the command that opens path in its default app.
func openArgs(goos, path string) []string {
	switch goos {
	case "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler", path} // no cmd.exe quoting pitfalls
	case "darwin":
		return []string{"open", path}
	}
	return []string{"xdg-open", path}
}

// appIcon is pufflauncher's own icon (assets/AppIcons), the window's unless config names another.
//
//go:embed icon.png
var appIcon []byte

// applyIcon sets the window icon from config; empty restores the app's own.
func (a *app) applyIcon() error {
	if a.cfg.Icon == "" {
		img, err := art.DecodeReader(bytes.NewReader(appIcon), 256)
		if err == nil {
			ebiten.SetWindowIcon([]image.Image{img})
		}
		return err
	}
	img, err := art.Decode(a.cfg.Icon, 256)
	if err != nil {
		return err
	}
	ebiten.SetWindowIcon([]image.Image{img})
	return nil
}

// gamePath is where g is on disk, with the home folder as ~, or its ScummVM target.
func gamePath(g library.Game) string {
	if g.Source == library.FromTarget {
		return trf("ScummVM target %s", g.Path)
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" && strings.HasPrefix(g.Path, h+string(filepath.Separator)) {
		return "~" + g.Path[len(h):]
	}
	return g.Path
}

// fitLeft drops runes from the start of s, behind a "…", until it fits in w.
func fitLeft(s string, f text.Face, w float64) string {
	r := []rune(s)
	for l := s; ; l = "…" + string(r) {
		if tw, _ := text.Measure(l, f, 0); tw <= w || len(r) <= 1 {
			return l
		}
		r = r[1:]
	}
}
