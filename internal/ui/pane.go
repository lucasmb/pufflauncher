package ui

import (
	"image"
	"log/slog"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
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

// paneRect is where the theme's info pane goes; ok is false when the theme has none
// or the window is too small for it next to the shelf.
func (a *app) paneRect() (x, y, w, h float64, ok bool) {
	p, pad := a.th.Pane, a.px(a.th.Pad)
	size := a.px(p.Size)
	switch p.Position {
	case theme.PaneRight, theme.PaneLeft:
		if float64(a.w) < size*3 {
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

// content is the horizontal span left for the shelf or grid beside a side pane.
func (a *app) content() (x0, x1 float64) {
	x, _, w, _, ok := a.paneRect()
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
	g := a.lib.Games[a.shown[a.sel]]
	gi, in := a.infoFor(g), a.infoFor(g).info
	b := a.artFor(g)
	vector.FillRect(dst, float32(px0), float32(py0), float32(pw), float32(ph), dim(th.Panel, 0xe0), false)
	inset := a.px(14)
	x, y, w, bottom := px0+inset, py0+inset, pw-2*inset, py0+ph-inset
	lineH, smallH := a.px(th.FontSize*1.3), a.px(th.SmallSize*1.4)
	wide := pw > ph*1.2 // e.g. a bottom pane: art on the left, text beside it

	// art draws the cover, with the real spine beside it if there is one, at most maxW×maxH.
	art := func(maxW, maxH float64) (w, h float64) {
		cover := a.coverImg(g)
		cb := cover.Bounds() // the cover's own shape: the theme's box may be a logo-shaped slot
		ratio := float64(cb.Dy()) / float64(cb.Dx())
		ch := min(maxH, maxW*ratio)
		cw, sw, gap := ch/ratio, 0.0, a.px(8)
		if b.spine != nil {
			sw = ch * th.Shelf.SpineW / th.Shelf.BoxH
			if cw+sw+gap > maxW {
				sc := maxW / (cw + sw + gap)
				cw, sw, ch = cw*sc, sw*sc, ch*sc
			}
			drawFace(dst, b.spine, x, y, sw, ch, 1)
			sw += gap
		}
		drawFace(dst, cover, x+sw, y, cw, ch, 1)
		return sw + cw, ch
	}
	sections := th.Pane.Sections
	if wide && slices.Contains(sections, "art") {
		aw, _ := art(w/3, bottom-y)
		x, w = x+aw+inset, w-aw-inset
	}
	// line draws one line of text if it still fits in the pane.
	line := func(s string, f *text.GoTextFace, col theme.Color, h float64) {
		if y+h <= bottom {
			a.drawText(dst, s, f, x, y, col)
		}
		y += h
	}
	for _, sec := range sections {
		switch sec {
		case "art":
			if !wide {
				_, ah := art(w, min((bottom-y)*0.6, ph*0.42))
				y += ah + a.px(12)
			}
		case "title":
			for _, l := range wrap(g.Name, a.font, w, 2) {
				line(l, a.font, th.Text, lineH)
			}
			sub := sourceLabel(g)
			if in.Year != "" {
				sub += " · " + in.Year
			}
			line(sub, a.small, th.Accent, smallH*1.2)
		case "details":
			for _, kv := range [][2]string{{"Developer", in.Developer}, {"Publisher", in.Publisher}, {"Genre", in.Genre}} {
				if kv[1] != "" {
					for _, l := range wrap(kv[0]+": "+kv[1], a.small, w, 1) {
						line(l, a.small, th.Dim, smallH)
					}
				}
			}
			y += smallH * 0.4
		case "media":
			for _, m := range [][3]string{{gi.manual, "F2 / Y   Open manual", "No manual"},
				{gi.video, "F3 / Select   Play video preview", "No video preview"}} {
				if m[0] != "" {
					line(m[1], a.small, th.Text, smallH)
				} else {
					line(m[2], a.small, th.Dim, smallH)
				}
			}
			if b.spine == nil {
				line("No spine art", a.small, th.Dim, smallH)
			}
			y += smallH * 0.6
		case "description":
			for _, l := range wrap(in.Description, a.small, w, int((bottom-y)/smallH)) {
				line(l, a.small, th.Dim, smallH)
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
	g := a.lib.Games[a.shown[a.sel]]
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
