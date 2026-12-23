package ui

import (
	"cmp"
	"errors"
	"hash/fnv"
	"image"
	"io/fs"
	"log/slog"
	"math"
	"path/filepath"
	"slices"
	"sync"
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
	bg                 *ebiten.Image // background art, likewise (loadExtras), for themes with [background] game_art
	genCover, genSpine *ebiten.Image // generated fallback
	genLabel           *ebiten.Image // generated stand-in for a missing logo / marquee
	back, disc         *ebiten.Image // box back and disc art, loaded only for the selected game (loadExtras)
	tex, mix           *ebiten.Image // full box wrap (back | spine | front) and mix image, likewise
	shot               *ebiten.Image // screenshot, likewise: the info pane's art when there is no mix image
	logo               *ebiten.Image // logo, else marquee, likewise: the caption's and the pane title's (themes asking for it)
	genBack, genDisc   *ebiten.Image
	extrasAsked        bool
	neo                bool          // an fbneo set that is a Neo Geo cartridge, known with the extras
	extrasDone         bool          // the loadExtras result is in, found or not
	used               atomic.Uint64 // tick it was last asked for, so loads for boxes scrolled away are skipped
	bytes              int           // GPU memory held, for the cache budget
}

type artResult struct {
	gen          int
	id           string
	b            *boxArt
	stale        bool // scrolled out of view before its turn: nothing was loaded
	extras       bool // a loadExtras result, one of its parts: cover, spine and ring are not set
	done         bool // the loadExtras part the pane waits for (see boxArt.extrasDone)
	neo          bool
	cover, spine image.Image
	ring, bg     image.Image
	back, disc   image.Image
	tex, mix     image.Image
	shot, logo   image.Image
	big          image.Image // list layout: the selected game's cover at box size, for the pane (rows hold a small one)
}

func (b *boxArt) images() []*ebiten.Image {
	return []*ebiten.Image{b.cover, b.spine, b.ring, b.bg, b.genCover, b.genSpine, b.genLabel, b.back, b.disc, b.genBack, b.genDisc, b.tex, b.mix, b.shot, b.logo}
}

// thumbDir is where shrunk copies of big art are kept, see art.Thumb.
func (a *app) thumbDir() string { return filepath.Join(a.lib.CacheDir, "thumbs") }

func (a *app) artDirs() []string {
	// user art folders first, so they win over downloads
	return scrape.Dirs(a.cfg.AssetDirs, a.mediaDir())
}

// mediaDir is where downloaded media goes, see scrape.Dir.
func (a *app) mediaDir() string { return scrape.Dir(a.cfg, a.lib.CacheDir) }

// loadExtras starts loading g's back, disc, box texture, mix and background art, which only the
// selected game shows (flipped over, in the info pane, behind the games, or when it starts).
// Caller holds a.mu.
func (a *app) loadExtras(g library.Game) {
	b := a.artFor(g)
	if b.extrasAsked {
		return
	}
	b.extrasAsked = true
	dirs, gen, maxH, thumbs := a.artDirs(), a.artGen, a.artH(), a.thumbDir()
	bgKinds, bgH, list := a.th.Back.GameArt, a.h, a.list()
	a.extrasWant.Store(&g.ID)
	go func() {
		extrasSem <- struct{}{}
		defer func() { <-extrasSem }()
		// moved on to another game while this one waited: skip it, it reloads if selected again
		moved := func() bool { return *a.extrasWant.Load() != g.ID }
		send := func(r artResult) { r.gen, r.id, r.b, r.extras = gen, g.ID, b, true; a.artCh <- r }
		if moved() {
			send(artResult{stale: true})
			return
		}
		kinds := func(r *artResult, ks []struct {
			kind string
			img  *image.Image
		}) {
			for _, k := range ks {
				for _, d := range dirs {
					if *k.img != nil { // the logo was found: no marquee
						break
					}
					if p := scrape.Media(d, g, k.kind); p != "" {
						*k.img, _ = art.Thumb(p, maxH, thumbs) // unreadable art falls back to generated
						break
					}
				}
			}
		}
		// what is on screen as soon as the game is selected comes first, each part sent when ready
		var first artResult
		if list {
			if c, _ := art.Find(g, dirs); c != "" {
				first.big, _ = art.Thumb(c, maxH, thumbs)
			}
		}
		for _, k := range bgKinds { // the first kind of art this game has
			p := ""
			if k == "cover" {
				p, _ = art.Find(g, dirs)
			}
			for _, d := range dirs {
				if p != "" || k == "cover" {
					break
				}
				p = scrape.Media(d, g, k)
			}
			if p != "" {
				first.bg, _ = art.Thumb(p, bgH, thumbs)
			}
			if first.bg != nil { // unreadable art: try the next kind
				break
			}
		}
		if first.big != nil || first.bg != nil {
			send(first)
		}
		pane := artResult{done: true, neo: g.Sys() == "fbneo" && library.NeoGeo(g.Path)}
		kinds(&pane, []struct {
			kind string
			img  *image.Image
		}{{"mix", &pane.mix}, {"screenshot", &pane.shot}, {"logo", &pane.logo}, {"marquee", &pane.logo}})
		send(pane) // even with nothing found: the pane waits for it before showing the cover
		if moved() {
			send(artResult{stale: true})
			return
		}
		var rest artResult // shown only once the box turns round or the game starts
		kinds(&rest, []struct {
			kind string
			img  *image.Image
		}{{"back", &rest.back}, {"disc", &rest.disc}, {"texture", &rest.tex}})
		send(rest)
	}()
}

// artLoads runs the covers' loads on 4 workers (a limit on concurrent decodes). Games on
// screen go before the ones preloaded a screen ahead, and the newest first in each: on
// opening a big system, or after a fast scroll, what is shown now isn't left waiting behind
// dozens of loads for games further along.
var artLoads = &loadQueue{workers: 4}

type loadQueue struct {
	mu         sync.Mutex
	cond       *sync.Cond
	now, ahead []func()
	workers    int
	started    bool
}

func (q *loadQueue) push(now bool, job func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.started {
		q.started, q.cond = true, sync.NewCond(&q.mu)
		for range q.workers {
			go q.work()
		}
	}
	if now {
		q.now = append(q.now, job)
	} else {
		q.ahead = append(q.ahead, job)
	}
	q.cond.Signal()
}

// pop is the next job: the newest on-screen one, else the newest preload. Caller holds q.mu.
func (q *loadQueue) pop() func() {
	for _, l := range []*[]func(){&q.now, &q.ahead} {
		if n := len(*l); n > 0 {
			job := (*l)[n-1]
			*l = (*l)[:n-1]
			return job
		}
	}
	return nil
}

func (q *loadQueue) work() {
	for {
		q.mu.Lock()
		job := q.pop()
		for job == nil {
			q.cond.Wait()
			job = q.pop()
		}
		q.mu.Unlock()
		job()
	}
}

// extrasSem limits the selected game's extras apart from artLoads, so they don't queue behind
// the preloads of games further along.
var extrasSem = make(chan struct{}, 2)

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
	dirs := a.artDirs()
	gen, maxH, list := a.artGen, a.artH(), a.list()
	if list { // the list draws a small square per row: decoding box-sized art made scrolling slow on phones
		maxH = int(a.px(a.thBase.FontSize * 3 * 2.6)) // rowH at full zoom (boxK 3): zooming doesn't reload art
	}
	ringKind := ""
	if a.th.Layout == theme.Carousel && a.th.Ring.Art != "cover" {
		ringKind = a.th.Ring.Art
	}
	thumbs := a.thumbDir()
	artLoads.push(!a.ahead, func() {
		r := artResult{gen: gen, id: g.ID, b: b}
		if a.now.Load()-b.used.Load() > 10 { // spun past while waiting (on screen or a screen ahead is re-marked every frame): don't decode, reload if it comes back
			r.stale = true
			a.artCh <- r
			return
		}
		c, s := art.Find(g, dirs)
		if c != "" {
			r.cover, _ = art.Thumb(c, maxH, thumbs) // unreadable art falls back to generated
		}
		if s != "" && !list { // the list draws no spines
			if img, err := art.Thumb(s, maxH, thumbs); err == nil {
				r.spine = upright(img)
			}
		}
		if ringKind != "" {
			for _, d := range dirs {
				if p := scrape.Media(d, g, ringKind); p != "" {
					r.ring, _ = art.Thumb(p, maxH, thumbs)
					break
				}
			}
		}
		if r.cover != nil || r.spine != nil || r.ring != nil {
			a.artCh <- r
		}
	})
	return b
}

// artH is how tall game pictures are decoded: a box's height with room for zoom, or on a
// flat row (Puff Row), which sizes its games to the view, the view's height, so the zoomed
// front one is never stretched.
func (a *app) artH() int {
	h := a.px(a.th.Shelf.BoxH) * 1.5 * a.boxK
	if r := a.th.Ring; a.carousel() && r.Boxes == "flat" && r.Orientation == "horizontal" {
		h = max(h, a.gridBottom()-a.gridTop())
	}
	return int(h)
}

// preload starts loading g's art before it is drawn, so it is in when g scrolls into view. Caller holds a.mu.
func (a *app) preload(g library.Game) {
	if !isFolder(g) {
		a.ahead = true // its load waits for the games on screen
		a.artFor(g)
		a.ahead = false
	}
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
			if r.extras {
				if r.stale { // skipped for a newer selection: load again when selected again
					b.extrasAsked = false
					continue
				}
				set := func(dst **ebiten.Image, img image.Image) { // a reload after a skip keeps what came in
					if img != nil && *dst == nil {
						*dst = a.upload(b, img)
					}
				}
				set(&b.back, r.back)
				set(&b.disc, r.disc)
				set(&b.tex, r.tex)
				set(&b.mix, r.mix)
				set(&b.shot, r.shot)
				set(&b.logo, r.logo)
				set(&b.bg, r.bg)
				if r.big != nil {
					if b.cover != nil {
						sz := b.cover.Bounds().Size()
						b.bytes -= sz.X * sz.Y * 4
						a.artBytes -= sz.X * sz.Y * 4
						b.cover.Deallocate()
					}
					b.cover = a.upload(b, r.big)
				}
				if !r.done {
					continue
				}
				if b.neo = r.neo; r.neo && b.genDisc != nil { // drawn as something else before this was known
					sz := b.genDisc.Bounds().Size()
					b.bytes -= sz.X * sz.Y * 4
					a.artBytes -= sz.X * sz.Y * 4
					b.genDisc.Deallocate()
					b.genDisc = nil
				}
				b.extrasDone = true
				continue
			}
			if r.stale {
				a.dropArt(r.id) // load again when it is drawn next
				continue
			}
			if b.cover == nil { // else the list's big cover (loadExtras) came in first
				b.cover = a.upload(b, r.cover)
			}
			b.spine = a.upload(b, r.spine)
			b.ring = a.upload(b, r.ring)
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
	for _, img := range b.images() {
		if img != nil {
			if img == a.bgCur || img == a.bgPrev {
				return // still fading on screen; try again later
			}
		}
	}
	for _, img := range b.images() {
		if img != nil {
			img.Deallocate()
		}
	}
	a.artBytes -= b.bytes
	delete(a.arts, id)
}

// migrateMedia moves the media folder's media out of older versions' layouts, in the
// background, holding scraping off meanwhile (see scrape.Migrate). Caller holds a.mu.
func (a *app) migrateMedia() {
	if !a.scraping.CompareAndSwap(false, true) {
		return
	}
	dir, games := a.mediaDir(), slices.Clone(a.lib.Games)
	go func() {
		defer a.scraping.Store(false)
		r, err := scrape.Migrate(dir, games, false)
		if err != nil && !errors.Is(err, fs.ErrNotExist) { // no media folder yet: nothing to move
			slog.Warn("migrate media", "dir", dir, "err", err)
		}
		if r.Moved == 0 {
			return
		}
		slog.Info("media migrated", "dir", dir, "moved", r.Moved, "shared", r.Shared, "bytes", r.Bytes, "kept", r.Kept)
		a.mu.Lock()
		defer a.mu.Unlock()
		a.resetArt()
		a.status = trf("Moved %d media files into the <system>/<kind>/ folders of %s", r.Moved, dir)
	}()
}

// resetArt drops all images so they are reloaded at the current theme's size.
func (a *app) resetArt() {
	for _, b := range a.arts {
		for _, img := range b.images() {
			if img != nil {
				img.Deallocate()
			}
		}
	}
	a.arts = map[string]*boxArt{}
	a.artBytes = 0
	a.bgCur, a.bgPrev = nil, nil
	a.infos = map[string]*gameInfo{}
	a.saveFiles = sync.OnceValue(library.SaveFiles)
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

// backImg is g's box back, or a generated one with its description. Caller holds a.mu.
func (a *app) backImg(g library.Game) *ebiten.Image {
	b := a.artFor(g)
	a.loadExtras(g)
	if b.back != nil {
		return b.back
	}
	if b.genBack == nil {
		b.genBack = a.makeBack(g)
		a.countGen(b, b.genBack)
	}
	return b.genBack
}

// discImg is g's disc / floppy / cartridge art, or a generated one. Caller holds a.mu.
func (a *app) discImg(g library.Game) *ebiten.Image {
	b := a.artFor(g)
	a.loadExtras(g)
	if b.disc != nil && a.th.Box.Media == "auto" { // scraped art shows the real medium; a theme's choice is drawn
		return b.disc
	}
	if b.genDisc == nil {
		b.genDisc = a.makeMedium(g, a.mediumFor(g))
		a.countGen(b, b.genDisc)
	}
	return b.genDisc
}

func (a *app) makeBack(g library.Game) *ebiten.Image {
	w, h := a.px(a.box().BoxW), a.px(a.box().BoxH)
	img := ebiten.NewImage(int(w), int(h))
	img.Fill(gameColor(g.Name, 0.26))
	in := a.px(8)
	y := in
	for _, l := range wrap(g.Name, a.small, w-2*in, 2) {
		a.drawText(img, l, a.small, in, y, a.th.Text)
		y += a.px(a.th.SmallSize * 1.3)
	}
	y += a.px(4)
	lineH := a.px(a.th.SmallSize * 1.15)
	desc := a.infoFor(g).info.Description
	for _, l := range wrap(desc, a.small, w-2*in, max(int((h-y-a.px(40))/lineH), 0)) {
		a.drawText(img, l, a.small, in, y, a.th.Dim)
		y += lineH
	}
	// a barcode in the corner, like a real box back
	for i, x := 0, w-in-a.px(46); x < w-in; i, x = i+1, x+a.px(2) {
		if (i*7+len(g.Name))%3 != 0 {
			vector.FillRect(img, float32(x), float32(h-in-a.px(22)), float32(a.px(1)), float32(a.px(22)), a.th.Text, false)
		}
	}
	return img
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
	// Never smaller than the theme's size: the text is theme-sized, and a box shrunk to fit a
	// small screen would cut every word. Drawing scales it to the box.
	k := max(1, 1/a.boxK)
	w, h := a.px(a.box().BoxW*k), a.px(a.box().BoxH*k)
	img := ebiten.NewImage(int(w), int(h))
	if isFolder(g) { // a folder icon with the folder's name on it
		fw := w * 0.9
		fh := fw * 0.78
		fy := (h - fh) / 2
		drawFolder(img, (w-fw)/2, fy, fw, fh, a.th.Accent)
		lineH := a.px(a.th.FontSize * 1.25)
		lines := wrap(g.Name, a.font, fw*0.96-a.px(20), 3)
		ty := fy + fh*folderFront + (fh*(0.96-folderFront)-float64(len(lines))*lineH)/2
		for i, l := range lines {
			lw, _ := measure(l, a.font)
			a.drawText(img, l, a.font, (w-fw*0.04-lw)/2, ty+float64(i)*lineH, a.th.Bg)
		}
		return img
	}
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
	w, h := a.px(a.box().SpineW), a.px(a.box().BoxH)
	img := ebiten.NewImage(int(w), int(h))
	body, dark := gameColor(g.Name, 0.4), gameColor(g.Name, 0.22)
	if isFolder(g) { // a folder's spine is in the accent colour, its icon on the top cap
		body, dark = lerp(a.th.Accent, black, 0.45), lerp(a.th.Accent, black, 0.65)
	}
	img.Fill(body)
	// dark caps top and bottom, ruled off like a printed spine, with a maker's mark on the top one
	top, foot, rule := w*1.1, w*0.5, a.px(1.5)
	line := dim(a.th.Text, 0x70)
	vector.FillRect(img, 0, 0, float32(w), float32(top), dark, false)
	vector.FillRect(img, 0, float32(h-foot), float32(w), float32(foot), dark, false)
	vector.FillRect(img, 0, float32(top), float32(w), float32(rule), line, false)
	vector.FillRect(img, 0, float32(h-foot-rule), float32(w), float32(rule), line, false)
	if isFolder(g) {
		drawFolder(img, w*0.14, top*0.22, w*0.72, top*0.56, a.th.Accent)
	} else {
		vector.FillCircle(img, float32(w/2), float32(top/2), float32(w*0.2), a.th.Accent, true)
	}
	// Title reads bottom-to-top, like most box spines, on up to two lines side by side.
	f := &text.GoTextFace{Source: a.font.Source, Size: min(a.font.Size, w*0.36)}
	room := h - top - foot - a.px(16)
	lines := wrap(g.Name, f, room, 2)
	lh := f.Size * 1.15
	for i, l := range lines {
		tw, _ := measure(l, f)
		op := &text.DrawOptions{}
		op.GeoM.Rotate(-math.Pi / 2)
		op.GeoM.Translate((w-lh*float64(len(lines)))/2+lh*float64(i), top+a.px(8)+(room+tw)/2)
		op.ColorScale.ScaleWithColor(a.th.Text)
		text.Draw(img, l, f, op)
	}
	return img
}

// upright turns a sideways spine picture (wider than tall, as ScreenScraper has them for
// landscape boxes like the SNES's) a quarter turn anticlockwise, so it stands in a shelf
// slot with its text reading bottom to top instead of being squashed sideways.
func upright(img image.Image) image.Image {
	b := img.Bounds()
	if b.Dx() <= b.Dy() {
		return img
	}
	out := image.NewRGBA(image.Rect(0, 0, b.Dy(), b.Dx()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(y-b.Min.Y, b.Max.X-1-x, img.At(x, y))
		}
	}
	return out
}

// dropGenerated frees generated covers and spines, so they are redrawn at a new box size.
func (a *app) dropGenerated() {
	for _, b := range a.arts {
		for _, img := range []**ebiten.Image{&b.genCover, &b.genSpine, &b.genBack, &b.genDisc} {
			if *img != nil {
				sz := (*img).Bounds().Size()
				b.bytes -= sz.X * sz.Y * 4
				a.artBytes -= sz.X * sz.Y * 4
				(*img).Deallocate()
				*img = nil
			}
		}
	}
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
