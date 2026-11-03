package ui

import (
	"hash/fnv"
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/art"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

// boxArt is one game's images. Real art loads in the background; until then, or when
// there is none, generated art is drawn instead.
type boxArt struct {
	cover, spine       *ebiten.Image // real art, nil if none
	box3d              *ebiten.Image // ScreenScraper 3D box, loaded only for carousel themes that use it
	bg                 *ebiten.Image // background art, loaded only for themes with [background] game_art
	genCover, genSpine *ebiten.Image // generated fallback
}

type artResult struct {
	gen          int
	id           string
	cover, spine image.Image
	box3d, bg    image.Image
}

var artSem = make(chan struct{}, 4) // limit concurrent decodes

// artFor returns g's images, starting a background load the first time. Caller holds a.mu.
func (a *app) artFor(g library.Game) *boxArt {
	if b := a.arts[g.ID]; b != nil {
		return b
	}
	b := &boxArt{}
	a.arts[g.ID] = b
	// user art folders first, so they win over downloads
	dirs := append(append([]string(nil), a.cfg.AssetDirs...), scrape.Dir(a.lib.CacheDir))
	gen, maxH := a.artGen, int(a.px(a.th.Shelf.BoxH)*1.5)
	want3d := a.th.Layout == theme.Carousel && a.th.Ring.Art == "box3d"
	bgKinds, bgH := a.th.Back.GameArt, a.h
	go func() {
		artSem <- struct{}{}
		defer func() { <-artSem }()
		c, s := art.Find(g, dirs)
		r := artResult{gen: gen, id: g.ID}
		if c != "" {
			r.cover, _ = art.Decode(c, maxH) // unreadable art falls back to generated
		}
		if s != "" {
			r.spine, _ = art.Decode(s, maxH)
		}
		if want3d {
			for _, d := range dirs {
				if p := scrape.Media(d, g, "box3d"); p != "" {
					r.box3d, _ = art.Decode(p, maxH)
					break
				}
			}
		}
		for _, k := range bgKinds { // the first kind of art this game has
			p := ""
			if k == "cover" {
				p = c
			} else {
				for _, d := range dirs {
					if p = scrape.Media(d, g, k); p != "" {
						break
					}
				}
			}
			if p != "" {
				r.bg, _ = art.Decode(p, bgH)
				break
			}
		}
		if r.cover != nil || r.spine != nil || r.box3d != nil || r.bg != nil {
			a.artCh <- r
		}
	}()
	return b
}

// drainArt uploads decoded images to the GPU, a few per frame. Caller holds a.mu.
func (a *app) drainArt() {
	for range 8 {
		select {
		case r := <-a.artCh:
			b := a.arts[r.id]
			if r.gen != a.artGen || b == nil {
				continue // theme or art folders changed since the load started
			}
			if r.cover != nil {
				b.cover = ebiten.NewImageFromImage(r.cover)
			}
			if r.spine != nil {
				b.spine = ebiten.NewImageFromImage(r.spine)
			}
			if r.box3d != nil {
				b.box3d = ebiten.NewImageFromImage(r.box3d)
			}
			if r.bg != nil {
				b.bg = ebiten.NewImageFromImage(r.bg)
			}
		default:
			return
		}
	}
}

// resetArt drops all images so they are reloaded at the current theme's size.
func (a *app) resetArt() {
	for _, b := range a.arts {
		for _, img := range []*ebiten.Image{b.cover, b.spine, b.box3d, b.bg, b.genCover, b.genSpine} {
			if img != nil {
				img.Deallocate()
			}
		}
	}
	a.arts = map[string]*boxArt{}
	a.bgCur, a.bgPrev = nil, nil
	a.infos = map[string]*gameInfo{}
	a.artGen++
}

func (a *app) coverImg(g library.Game) *ebiten.Image {
	b := a.artFor(g)
	if b.cover != nil {
		return b.cover
	}
	if b.genCover == nil {
		b.genCover = a.makeCover(g)
	}
	return b.genCover
}

func (a *app) spineImg(g library.Game) *ebiten.Image {
	b := a.artFor(g)
	if b.spine != nil {
		return b.spine
	}
	if b.genSpine == nil {
		b.genSpine = a.makeSpine(g)
	}
	return b.genSpine
}

// gameColor picks a stable, muted color per game so generated boxes are distinguishable.
func gameColor(name string, v float64) theme.Color {
	h := fnv.New32a()
	h.Write([]byte(name))
	hue := float64(h.Sum32()%360) / 60
	s := 0.5
	x := v * s * (1 - math.Abs(math.Mod(hue, 2)-1))
	c, m := v*s, v*(1-s)
	var r, g, b float64
	switch int(hue) {
	case 0:
		r, g = c, x
	case 1:
		r, g = x, c
	case 2:
		g, b = c, x
	case 3:
		g, b = x, c
	case 4:
		r, b = x, c
	default:
		r, b = c, x
	}
	return theme.Color{R: uint8((r + m) * 255), G: uint8((g + m) * 255), B: uint8((b + m) * 255), A: 255}
}

func (a *app) makeCover(g library.Game) *ebiten.Image {
	w, h := a.px(a.th.Shelf.BoxW), a.px(a.th.Shelf.BoxH)
	img := ebiten.NewImage(int(w), int(h))
	img.Fill(gameColor(g.Name, 0.42))
	band := a.px(26)
	vector.FillRect(img, 0, 0, float32(w), float32(band), gameColor(g.Name, 0.22), false)
	vector.FillRect(img, 0, float32(h-band), float32(w), float32(band), gameColor(g.Name, 0.22), false)
	vector.StrokeRect(img, float32(a.px(6)), float32(band+a.px(6)), float32(w-a.px(12)), float32(h-2*band-a.px(12)), float32(a.px(1.5)), dim(a.th.Text, 0x60), false)
	a.drawText(img, sourceLabel(g), a.small, a.px(8), a.px(6), a.th.Dim)
	lineH := a.px(a.th.FontSize * 1.25)
	lines := wrap(g.Name, a.font, w-a.px(24), 5)
	y := (h - float64(len(lines))*lineH) / 2
	for i, l := range lines {
		lw, _ := measure(l, a.font)
		a.drawText(img, l, a.font, (w-lw)/2, y+float64(i)*lineH, a.th.Text)
	}
	return img
}

func (a *app) makeSpine(g library.Game) *ebiten.Image {
	w, h := a.px(a.th.Shelf.SpineW), a.px(a.th.Shelf.BoxH)
	img := ebiten.NewImage(int(w), int(h))
	img.Fill(gameColor(g.Name, 0.36))
	band := a.px(22)
	vector.FillRect(img, 0, 0, float32(w), float32(band), a.th.Accent, false)
	vector.FillRect(img, 0, float32(h-a.px(10)), float32(w), float32(a.px(10)), gameColor(g.Name, 0.2), false)
	// Title reads bottom-to-top, like most box spines.
	title := wrap(g.Name, a.small, h-band-a.px(20), 1)
	if len(title) == 0 {
		return img
	}
	tw, th := measure(title[0], a.small)
	op := &text.DrawOptions{}
	op.GeoM.Rotate(-math.Pi / 2)
	op.GeoM.Translate((w-th)/2, band+a.px(10)+(h-band-a.px(20)+tw)/2)
	op.ColorScale.ScaleWithColor(a.th.Text)
	text.Draw(img, title[0], a.small, op)
	return img
}
