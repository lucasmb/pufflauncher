package ui

import (
	"cmp"
	"hash/fnv"
	"image"
	"math"
	"slices"
	"sync/atomic"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/art"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

// boxArt is one game's images. Real art loads in the background; until then, or when
// there is none, generated art is drawn instead. Only recently drawn games keep theirs:
// see evictArt.
type boxArt struct {
	cover, spine       *ebiten.Image // real art, nil if none
	ring               *ebiten.Image // the carousel's own art kind (3D box, logo, marquee), if the theme wants one
	bg                 *ebiten.Image // background art, loaded only for themes with [background] game_art
	genCover, genSpine *ebiten.Image // generated fallback
	genLabel           *ebiten.Image // generated stand-in for a missing logo / marquee
	used               atomic.Uint64 // tick it was last asked for, so loads for boxes scrolled away are skipped
	bytes              int           // GPU memory held, for the cache budget
}

type artResult struct {
	gen          int
	id           string
	b            *boxArt
	stale        bool // scrolled out of view before its turn: nothing was loaded
	cover, spine image.Image
	ring, bg     image.Image
}

var artSem = make(chan struct{}, 4) // limit concurrent decodes

// artBudget is the GPU memory art may hold; past it, the games drawn longest ago lose theirs
// (they reload if they come back). A cover is ~1 MB, a background ~8 MB.
const artBudget = 256 << 20

// artFor returns g's images, starting a background load the first time. Caller holds a.mu.
func (a *app) artFor(g library.Game) *boxArt {
	if b := a.arts[g.ID]; b != nil {
		b.used.Store(a.now.Load())
		return b
	}
	b := &boxArt{}
	b.used.Store(a.now.Load())
	a.arts[g.ID] = b
	// user art folders first, so they win over downloads
	dirs := append(append([]string(nil), a.cfg.AssetDirs...), scrape.Dir(a.lib.CacheDir))
	gen, maxH := a.artGen, int(a.px(a.th.Shelf.BoxH)*1.5)
	ringKind := ""
	if a.th.Layout == theme.Carousel && a.th.Ring.Art != "cover" {
		ringKind = a.th.Ring.Art
	}
	bgKinds, bgH := a.th.Back.GameArt, a.h
	go func() {
		artSem <- struct{}{}
		defer func() { <-artSem }()
		r := artResult{gen: gen, id: g.ID, b: b}
		if a.now.Load()-b.used.Load() > 30 { // spun past while waiting: don't decode, reload if it comes back
			r.stale = true
			a.artCh <- r
			return
		}
		c, s := art.Find(g, dirs)
		if c != "" {
			r.cover, _ = art.Decode(c, maxH) // unreadable art falls back to generated
		}
		if s != "" {
			r.spine, _ = art.Decode(s, maxH)
		}
		if ringKind != "" {
			for _, d := range dirs {
				if p := scrape.Media(d, g, ringKind); p != "" {
					r.ring, _ = art.Decode(p, maxH)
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
		if r.cover != nil || r.spine != nil || r.ring != nil || r.bg != nil {
			a.artCh <- r
		}
	}()
	return b
}

// upload puts img on the GPU and counts it against the budget.
func (a *app) upload(b *boxArt, img image.Image) *ebiten.Image {
	if img == nil {
		return nil
	}
	e := ebiten.NewImageFromImage(img)
	sz := img.Bounds().Size()
	b.bytes += sz.X * sz.Y * 4
	a.artBytes += sz.X * sz.Y * 4
	return e
}

// drainArt uploads decoded images to the GPU, a few per frame. Caller holds a.mu.
func (a *app) drainArt() {
	for range 8 {
		select {
		case r := <-a.artCh:
			b := a.arts[r.id]
			if r.gen != a.artGen || b != r.b {
				continue // theme or art folders changed, or the entry was evicted, since the load started
			}
			if r.stale {
				a.dropArt(r.id) // load again when it is drawn next
				continue
			}
			b.cover, b.spine = a.upload(b, r.cover), a.upload(b, r.spine)
			b.ring, b.bg = a.upload(b, r.ring), a.upload(b, r.bg)
		default:
			a.evictArt()
			return
		}
	}
	a.evictArt()
}

// evictArt frees the art of the games drawn longest ago while art is over budget, so
// spinning through a big library doesn't fill the GPU. Caller holds a.mu.
func (a *app) evictArt() {
	if a.artBytes <= artBudget {
		return
	}
	type entry struct {
		id   string
		used uint64
	}
	var old []entry
	now := a.now.Load()
	for id, b := range a.arts {
		if u := b.used.Load(); u+2 < now && b.bytes > 0 { // not on screen right now
			old = append(old, entry{id, u})
		}
	}
	slices.SortFunc(old, func(x, y entry) int { return cmp.Compare(x.used, y.used) })
	for _, e := range old {
		if a.artBytes <= artBudget*3/4 { // free a chunk at once, not one image per frame
			break
		}
		a.dropArt(e.id)
	}
}

// dropArt frees one game's images and forgets it. Caller holds a.mu.
func (a *app) dropArt(id string) {
	b := a.arts[id]
	if b == nil {
		return
	}
	for _, img := range []*ebiten.Image{b.cover, b.spine, b.ring, b.bg, b.genCover, b.genSpine, b.genLabel} {
		if img != nil {
			if img == a.bgCur || img == a.bgPrev {
				return // still fading on screen; try again later
			}
		}
	}
	for _, img := range []*ebiten.Image{b.cover, b.spine, b.ring, b.bg, b.genCover, b.genSpine, b.genLabel} {
		if img != nil {
			img.Deallocate()
		}
	}
	a.artBytes -= b.bytes
	delete(a.arts, id)
}

// resetArt drops all images so they are reloaded at the current theme's size.
func (a *app) resetArt() {
	for _, b := range a.arts {
		for _, img := range []*ebiten.Image{b.cover, b.spine, b.ring, b.bg, b.genCover, b.genSpine, b.genLabel} {
			if img != nil {
				img.Deallocate()
			}
		}
	}
	a.arts = map[string]*boxArt{}
	a.artBytes = 0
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
		a.countGen(b, b.genCover)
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
		a.countGen(b, b.genSpine)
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

// countGen counts a generated image against the art budget.
func (a *app) countGen(b *boxArt, img *ebiten.Image) {
	sz := img.Bounds().Size()
	b.bytes += sz.X * sz.Y * 4
	a.artBytes += sz.X * sz.Y * 4
}

// labelImg is the stand-in for a game with no logo or marquee: its name, big, on a clear background.
func (a *app) labelImg(g library.Game, b *boxArt) *ebiten.Image {
	if b.genLabel != nil {
		return b.genLabel
	}
	w, h := a.px(a.th.Shelf.BoxW), a.px(a.th.Shelf.BoxH)
	img := ebiten.NewImage(int(w), int(h))
	lineH := a.px(a.th.FontSize * 1.3)
	lines := wrap(g.Name, a.font, w-a.px(16), max(int(h/lineH), 1))
	y := (h - float64(len(lines))*lineH) / 2
	for i, l := range lines {
		lw, _ := measure(l, a.font)
		x := (w - lw) / 2
		a.drawText(img, l, a.font, x+a.px(2), y+float64(i)*lineH+a.px(2), black) // shadow keeps it readable on any background
		a.drawText(img, l, a.font, x, y+float64(i)*lineH, a.th.Text)
	}
	b.genLabel = img
	a.countGen(b, img)
	return img
}
