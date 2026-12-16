package ui

import (
	"fmt"
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/art"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
)

// The media viewer shows the selected game's downloaded media over the whole window, one at
// a time: its video (playing), cover, spine and every extra image. Manuals (PDF) are left out.
// It opens from the pane's art (a click or tap) or the "media" action.

type gallery struct {
	id      string // the game it shows
	items   []galItem
	i       int
	img     *ebiten.Image // items[i], once loaded; nil for the video or while loading
	pending image.Image   // decoded off the main thread, uploaded by Draw
}

type galItem struct{ kind, label, path string }

// mediaItems lists g's downloaded media, the video first. It looks on disk (cached listings).
func (a *app) mediaItems(g library.Game) []galItem {
	var out []galItem
	if v := a.infoFor(g).video; v != "" {
		out = append(out, galItem{"video", n("Video"), v})
	}
	dirs := a.artDirs()
	cover, spine := art.Find(g, dirs)
	if cover != "" {
		out = append(out, galItem{"cover", n("Cover"), cover})
	}
	if spine != "" {
		out = append(out, galItem{"spine", n("Spine"), spine})
	}
	for _, e := range scrape.Extras {
		for _, d := range dirs {
			if p := scrape.Media(d, g, e.Name); p != "" {
				out = append(out, galItem{e.Name, e.Label, p})
				break
			}
		}
	}
	return out
}

// openGallery opens the viewer on the selected game. Caller holds a.mu.
func (a *app) openGallery() {
	if len(a.shown) == 0 || isFolder(a.gameAt(a.shown[a.sel])) {
		return
	}
	g := a.gameAt(a.shown[a.sel])
	items := a.mediaItems(g)
	if len(items) == 0 {
		a.status = trf("No downloaded media for %s — download it in settings (%s)", g.Name, hint("menu"))
		return
	}
	a.gal = &gallery{id: g.ID, items: items}
	a.showGal(0)
}

// showGal moves the viewer to item i (wrapping), loading its image in the background.
func (a *app) showGal(i int) {
	gl := a.gal
	gl.i = mod(i, len(gl.items))
	if gl.img != nil {
		gl.img.Deallocate()
	}
	gl.img, gl.pending = nil, nil
	it := gl.items[gl.i]
	if it.kind == "video" {
		return // updatePreview plays it
	}
	maxH, thumbs, want := a.h, a.thumbDir(), gl.i
	go func() {
		img, err := art.Thumb(it.path, maxH, thumbs)
		if err == nil && it.kind == "spine" {
			img = upright(img)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.gal == gl && gl.i == want && img != nil {
			gl.pending = img
		} else if err != nil && a.gal == gl {
			a.status = trf("Could not read %s: %s", it.path, err)
		}
	}()
}

func (a *app) closeGallery() {
	if a.gal.img != nil {
		a.gal.img.Deallocate()
	}
	a.gal = nil
}

// galVideo reports whether the viewer is open on a video.
func (a *app) galVideo() bool { return a.gal != nil && a.gal.items[a.gal.i].kind == "video" }

// updateGallery: left/right, the wheel, a swipe or a tap on either side step through the
// media; back, ok, the media key or a tap in the middle close it. Caller holds a.mu.
func (a *app) updateGallery(in nav) {
	step := b2i(in.right) - b2i(in.left)
	if x, y := a.wheelSteps(); x+y != 0 {
		step = sign(x + y)
	}
	if !touch.down && touch.moved && inpututil.IsTouchJustReleased(touch.id) {
		if dx := touch.lastX - touch.x; abs(dx) > int(a.px(40)) {
			step = -sign(dx) // swipe left: the next one
		}
	}
	if leftJustPressed() {
		switch x, _ := cursorPos(); {
		case x < a.w/3:
			step = -1
		case x > a.w*2/3:
			step = 1
		default:
			in.back = true
		}
	}
	switch {
	case in.back || in.ok || pressed("media"):
		a.closeGallery()
	case step != 0:
		a.showGal(a.gal.i + step)
	case pressed("pause") && a.pv != nil:
		a.pvPaused = !a.pvPaused
		a.pv.pause(a.pvPaused)
	}
}

func (a *app) drawGallery(dst *ebiten.Image) {
	gl, th := a.gal, a.th
	vector.FillRect(dst, 0, 0, float32(a.w), float32(a.h), dim(black, 0xe8), false)
	if gl.pending != nil {
		gl.img, gl.pending = ebiten.NewImageFromImage(gl.pending), nil
	}
	img := gl.img
	if gl.items[gl.i].kind == "video" {
		img = a.previewImg(gl.id)
	}
	pad, foot := a.px(24), a.px(th.SmallSize*3)
	if img != nil {
		b := img.Bounds()
		k := min((float64(a.w)-2*pad)/float64(b.Dx()), (float64(a.h)-2*pad-foot)/float64(b.Dy()))
		w, h := float64(b.Dx())*k, float64(b.Dy())*k
		drawFace(dst, img, (float64(a.w)-w)/2, pad+(float64(a.h)-2*pad-foot-h)/2, w, h, 1)
	} else {
		msg := tr("Loading…")
		if gl.items[gl.i].kind == "video" && !haveFFmpeg() {
			msg = tr("No ffmpeg to play the video here")
			if h := hint("video"); h != "" {
				msg = trf("No ffmpeg to play the video here: %s opens it", h)
			}
		}
		tw, _ := measure(msg, a.small)
		a.drawText(dst, msg, a.small, (float64(a.w)-tw)/2, float64(a.h)/2, th.Dim)
	}
	label := fmt.Sprintf("‹  %s  ·  %d / %d  ›", tr(gl.items[gl.i].label), gl.i+1, len(gl.items))
	tw, _ := measure(label, a.font)
	a.drawText(dst, label, a.font, (float64(a.w)-tw)/2, float64(a.h)-foot, white)
}
