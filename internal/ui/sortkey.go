package ui

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// groupStart reports whether shown entry i is the first of its sort group (see sortKey), in a
// list with more than one group: groups are runs, so first and last differ only then.
func (a *app) groupStart(i int) bool {
	ks := a.keys
	return i < len(ks) && (i == 0 || ks[i] != ks[i-1]) && ks[0] != ks[len(ks)-1]
}

func (a *app) keyTagSize(key string) (w, h float64) {
	tw, th := measure(key, a.small)
	return tw + a.px(14), th + a.px(8)
}

// drawKeyTag marks where a sort group starts: its name on a small accent tag at (x, y).
func (a *app) drawKeyTag(dst *ebiten.Image, x, y float64, key string) {
	w, h := a.keyTagSize(key)
	fillRound(dst, x, y, w, h, h/2, dim(a.th.Bg, 0xe0))
	strokeRound(dst, x, y, w, h, h/2, a.px(1.5), a.th.Accent)
	_, th := measure(key, a.small)
	a.drawText(dst, key, a.small, x+a.px(7), y+(h-th)/2, a.th.Accent)
}

// Moving into another sort group shows its name big over the games for a moment, like the
// letter beside a phone's contact list, then fades it.
const keyPopShow, keyPopFade = 0.7, 0.35

func (a *app) drawKeyPop(dst *ebiten.Image) {
	if a.sel >= len(a.keys) || !a.groupStart(0) { // one group only: nothing to tell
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
	h := th + a.px(36)
	w := max(tw+a.px(48), h) // a letter sits in a square
	cx0, cx1 := a.content()
	x, y := (cx0+cx1-w)/2, (a.gridTop()+a.gridBottom()-h)/2
	fillRound(dst, x, y, w, h, a.px(16), dim(a.th.Bg, uint8(0xe8*alpha)))
	strokeRound(dst, x, y, w, h, a.px(16), a.px(2), dim(a.th.Accent, uint8(0xff*alpha)))
	a.drawText(dst, a.keyShown, f, x+(w-tw)/2, y+(h-th)/2, dim(a.th.Text, uint8(0xff*alpha)))
}
