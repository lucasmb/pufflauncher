package ui

import (
	"fmt"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"image"
	"log/slog"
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
}

// infoFor returns g's scraped info, reading it from disk the first time. Caller holds a.mu.
func (a *app) infoFor(g library.Game) *gameInfo {
	if gi := a.infos[g.ID]; gi != nil {
		return gi
	}
	dir := scrape.Dir(a.lib.CacheDir)
	gi := &gameInfo{info: scrape.LoadInfo(dir, g), manual: scrape.Media(dir, g, "manual"), video: scrape.Media(dir, g, "video")}
	a.infos[g.ID] = gi
	return gi
}

// statusTop is where the status line starts; panes and shelves end above it.
func (a *app) statusTop() float64 { return float64(a.h) - a.px(a.th.SmallSize*2.2) }

// paneRect is where the info pane is drawn: the whole view in the item view, else sidePane.
func (a *app) paneRect() (x, y, w, h float64, ok bool) {
	if a.detail {
		pad := a.px(a.th.Pad)
		return pad, a.gridTop(), float64(a.w) - 2*pad, a.statusTop() - a.gridTop(), true
	}
	return a.sidePane()
}

// sidePane is where the theme puts the info pane beside the games, which lay out around it;
// ok is false when the theme has none or the window is too small for it next to the shelf.
func (a *app) sidePane() (x, y, w, h float64, ok bool) {
	p, pad := a.th.Pane, a.px(a.th.Pad)
	size := a.px(p.Size)
	if p.Size <= 1 { // a share of the window
		if size = p.Size * float64(a.w); p.Position == theme.PaneBottom {
			size = p.Size * float64(a.h)
		}
	}
	switch p.Position {
	case theme.PaneRight, theme.PaneLeft:
		if float64(a.w) < size*2.5 {
			return 0, 0, 0, 0, false
		}
		x = pad
		if p.Position == theme.PaneRight {
			x = float64(a.w) - pad - size
		}
		return x, a.gridTop(), size, a.statusTop() - a.gridTop(), true
	case theme.PaneBottom:
		if a.statusTop()-a.gridTop() < size*2.5 {
			return 0, 0, 0, 0, false
		}
		return pad, a.statusTop() - size, float64(a.w) - 2*pad, size, true
	}
	return 0, 0, 0, 0, false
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
	case !ok || a.th.Pane.Position == theme.PaneBottom:
		return 0, float64(a.w)
	case a.th.Pane.Position == theme.PaneLeft:
		return x + w, float64(a.w)
	}
	return 0, x
}

// drawPane shows the selected game's info, laid out by the theme's pane sections.
func (a *app) drawPane(dst *ebiten.Image) {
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
	radius := a.px(14)
	fillRound(dst, px0+a.px(6), py0+a.px(8), pw, ph, radius, dim(black, 0x70)) // soft drop shadow
	fillRound(dst, px0, py0, pw, ph, radius, dim(th.Panel, 0xf0))
	strokeRound(dst, px0, py0, pw, ph, radius, a.px(1), dim(th.Accent, 0x60))
	inset := a.px(18)
	x, y, w, bottom := px0+inset, py0+inset, pw-2*inset, py0+ph-inset
	titleH, textH, headH := a.px(th.Pane.TitleSz*1.22), a.px(th.Pane.TextSz*1.5), a.px(th.SmallSize*1.6)
	wide := pw > ph*1.2 // e.g. a bottom pane: art on the left, text beside it

	// art fills a fixed frame, so the text below doesn't jump as the cover, mix image and video
	// take turns: the video once it plays, else the mix image, else the cover with its spine.
	art := func(fx, fy, fw, fh float64) {
		fillRound(dst, fx, fy, fw, fh, a.px(10), dim(black, 0x70))
		fit := func(img *ebiten.Image, maxW, maxH float64) (float64, float64) {
			ib := img.Bounds()
			k := min(maxW/float64(ib.Dx()), maxH/float64(ib.Dy()))
			return float64(ib.Dx()) * k, float64(ib.Dy()) * k
		}
		pad := a.px(8)
		show := func(img *ebiten.Image) {
			iw, ih := fit(img, fw-2*pad, fh-2*pad)
			drawFace(dst, img, fx+(fw-iw)/2, fy+(fh-ih)/2, iw, ih, 1)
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
	sections := th.Pane.Sections
	if wide && slices.Contains(sections, "art") {
		aw := w * 0.36
		art(x, y, aw, bottom-y)
		x, w = x+aw+inset, w-aw-inset
	}
	fits := func(h float64) bool { return y+h <= bottom }
	// heading starts a section with a small accent label and a hairline after it.
	heading := func(label string) {
		if !fits(headH) {
			y = bottom
			return
		}
		a.drawText(dst, label, a.small, x, y, th.Accent)
		lw, _ := measure(label, a.small)
		ly := y + a.px(th.SmallSize*0.7)
		vector.FillRect(dst, float32(x+lw+a.px(10)), float32(ly), float32(w-lw-a.px(10)), float32(a.px(1)), dim(th.Accent, 0x40), false)
		y += headH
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
	for _, sec := range sections {
		if y >= bottom {
			break
		}
		if isFolder(g) && sec != "art" && sec != "title" { // a folder has no details, media or story
			continue
		}
		switch sec {
		case "art":
			if !wide {
				fh := min(w*0.72, (bottom-y)*0.4)
				art(x, y, w, fh)
				y += fh + a.px(16)
			}
		case "title":
			for _, l := range wrap(g.Name, a.titleFace, w, 2) {
				if fits(titleH) {
					a.drawText(dst, l, a.titleFace, x, y, th.Text)
				}
				y += titleH
			}
			sub := []string{sourceLabel(g)}
			if isFolder(g) {
				sub = append(sub, fmt.Sprintf("%d games", a.folderCount(g.Group)))
			} else {
				for _, s := range []string{in.Year, mediumLabels[a.mediumFor(g)]} {
					if s != "" {
						sub = append(sub, s)
					}
				}
			}
			if fits(textH) {
				a.drawText(dst, strings.Join(sub, "  ·  "), f, x, y, th.Accent)
				fh := a.px(th.Pane.TextSz * 1.05) // where the game is from, as flags at the right
				fx := x + w
				for _, r := range slices.Backward(regions(g.Name)) {
					fx -= fh * 1.5
					drawFlag(dst, r, fx, y+a.px(2), fh*1.5, fh)
					fx -= a.px(6)
				}
			}
			y += textH + a.px(4)
			// the score as five stars (it is out of 20), and the age rating beside them
			if sc, err := strconv.ParseFloat(in.Score, 64); (err == nil || in.Rating != "") && fits(textH) {
				cx := x
				if err == nil {
					s := a.px(th.Pane.TextSz * 1.05)
					cx += stars(dst, cx, y+a.px(2), s, min(sc/20, 1), th.Accent, dim(th.Text, 0x30)) + a.px(8)
					label := fmt.Sprintf("%.1f", sc/2)
					a.drawText(dst, label, f, cx, y, th.Text)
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
			rows := [][2]string{{"Genre", in.Genre}, {"Players", in.Players}, {"Developer", in.Developer}, {"Publisher", in.Publisher}, {"Path", gamePath(g)}}
			lw, any := 0.0, false
			for _, r := range rows {
				if tw, _ := measure(r[0], f); r[1] != "" {
					lw, any = max(lw, tw), true
				}
			}
			if !any {
				continue
			}
			heading("DETAILS")
			for _, r := range rows {
				if r[1] == "" {
					continue
				}
				lines := wrap(r[1], f, w-lw-a.px(14), 2)
				if r[0] == "Path" { // one line, cut on the left: the game's own folder is the end
					lines = []string{fitLeft(r[1], f, w-lw-a.px(14))}
				}
				for i, l := range lines {
					if fits(textH) {
						if i == 0 {
							a.drawText(dst, r[0], f, x, y, th.Dim)
						}
						a.drawText(dst, l, f, x+lw+a.px(14), y, th.Text)
					}
					y += textH
				}
			}
			y += a.px(8)
		case "media":
			heading("MEDIA")
			cx, gap, rowH := x, a.px(6), a.px(th.SmallSize*1.75)
			for _, m := range []struct {
				label string
				have  bool
			}{{hint("manual") + " Manual", gi.manual != ""}, {hint("video") + " Video", gi.video != ""}, {"Spine", b.spine != nil}, {"Box back", b.back != nil}, {"Mix", b.mix != nil}} {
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
			heading("ABOUT")
			for _, l := range wrap(in.Description, f, w, int((bottom-y)/textH)) {
				a.drawText(dst, l, f, x, y, dim(th.Text, 0xd0))
				y += textH
			}
		}
	}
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
		a.status = "No " + kind + " for " + g.Name + " — turn it on in settings (Tab) and download missing media"
		return
	}
	if ebiten.IsFullscreen() {
		ebiten.SetFullscreen(false) // or the viewer opens hidden behind the window
	}
	args := openArgs(runtime.GOOS, p)
	a.status = "Opening " + kind + "…"
	go func() {
		slog.Info("open media", "kind", kind, "path", p)
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			slog.Warn("open media", "path", p, "err", err, "output", string(out))
			a.setStatus("Could not open " + kind + ": " + strings.TrimSpace(err.Error()+" "+string(out)))
		}
	}()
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

// applyIcon sets the window icon from config; empty restores the default.
func (a *app) applyIcon() error {
	if a.cfg.Icon == "" {
		ebiten.SetWindowIcon(nil)
		return nil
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
		return "ScummVM target " + g.Path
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
