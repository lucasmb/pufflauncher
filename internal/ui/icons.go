package ui

import (
	"bytes"
	_ "embed"
	"strings"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// PromptFont by Yukari "Shinmera" Hafner, https://shinmera.com/promptfont (SIL OFL 1.1, see promptfont/LICENSE.txt).
//
//go:embed promptfont/promptfont.ttf
var promptFont []byte

// padIcons are PromptFont's pictures of the gamepad buttons, as padNames.
var padIcons = []rune("⇓⇒⇐⇑↰↱↲↳⇷⇸↺↻↟↡↞↠⇹")

// keyIcons are its pictures of the keys; the others show their name.
var keyIcons = map[ebiten.Key]rune{
	ebiten.KeyEnter: '␮', ebiten.KeyNumpadEnter: '␮', ebiten.KeyEscape: '␯', ebiten.KeyTab: '␫', ebiten.KeyInsert: '␴',
	ebiten.KeyDelete: '␷', ebiten.KeyHome: '␵', ebiten.KeyEnd: '␸', ebiten.KeyPageUp: '␶', ebiten.KeyPageDown: '␹',
	ebiten.KeyArrowLeft: '⏴', ebiten.KeyArrowRight: '⏵', ebiten.KeyArrowUp: '⏶', ebiten.KeyArrowDown: '⏷',
	ebiten.KeyF1: '①', ebiten.KeyF2: '②', ebiten.KeyF3: '③', ebiten.KeyF4: '④', ebiten.KeyF5: '⑤', ebiten.KeyF6: '⑥',
	ebiten.KeyF7: '⑦', ebiten.KeyF8: '⑧', ebiten.KeyF9: '⑨', ebiten.KeyF10: '⑩', ebiten.KeyF11: '⑪', ebiten.KeyF12: '⑫',
}

// The d-pad's left and right, and up and down; the whole d-pad and the arrow keys.
const padLR, padUD, padAll, keyArrows = "↢", "↣", "⇎", "␤"

var isIcon = func() string {
	s := string(padIcons) + padLR + padUD + padAll + keyArrows + "♥" // a favorite's heart: theme fonts may lack it
	for _, r := range keyIcons {
		s += string(r)
	}
	return s
}()

var promptSrc = sync.OnceValue(func() *text.GoTextFaceSource {
	s, err := text.NewGoTextFaceSource(bytes.NewReader(promptFont))
	if err != nil {
		panic(err) // the embedded font
	}
	return s
})

// iconFaces caches iconFace by font and size: only ever used on the UI thread.
var iconFaces = map[fontSize]text.Face{}

type fontSize struct {
	src  *text.GoTextFaceSource
	size float64
}

// iconFace is f with the gamepad buttons and keys drawn from PromptFont, which reuses the code points
// of arrows and letters other fonts have: only the runes meant as buttons come from it.
func iconFace(f *text.GoTextFace) text.Face {
	key := fontSize{f.Source, f.Size}
	if m, ok := iconFaces[key]; ok {
		return m
	}
	l := text.NewLimitedFace(&text.GoTextFace{Source: promptSrc(), Size: f.Size * 1.5})
	for _, r := range isIcon {
		l.AddUnicodeRange(r, r)
	}
	own := *f // the caller's changes size later
	m, err := text.NewMultiFace(l, &own)
	if err != nil {
		return f // unreachable: both read left to right
	}
	iconFaces[key] = m
	return m
}

// measure is the size of s in f, button and key icons included.
func measure(s string, f text.Face) (w, h float64) {
	w, h = text.Measure(s, f, 0)
	if g, ok := f.(*text.GoTextFace); ok && strings.ContainsAny(s, isIcon) {
		w, _ = text.Measure(s, iconFace(g), 0)
	}
	return w, h
}

// drawIcon draws PromptFont's picture r in c, filling an s × s square centred on (cx, cy) as far as its shape lets it.
func drawIcon(dst *ebiten.Image, r rune, cx, cy, s float64, c interface{ RGBA() (r, g, b, a uint32) }) {
	for _, g := range text.AppendGlyphs(nil, string(r), &text.GoTextFace{Source: promptSrc(), Size: s}, nil) {
		if g.Image == nil {
			continue
		}
		w, h := fitIn(g.Image, s, s)
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale(w/float64(g.Image.Bounds().Dx()), h/float64(g.Image.Bounds().Dy()))
		op.GeoM.Translate(cx-w/2, cy-h/2)
		op.ColorScale.ScaleWithColor(c)
		dst.DrawImage(g.Image, op)
	}
}

func (a *app) drawText(dst *ebiten.Image, s string, f *text.GoTextFace, x, y float64, c interface{ RGBA() (r, g, b, a uint32) }) {
	op := &text.DrawOptions{}
	op.ColorScale.ScaleWithColor(c)
	if strings.ContainsAny(s, isIcon) {
		m := iconFace(f)
		op.GeoM.Translate(x, y+f.Metrics().HAscent-m.Metrics().HAscent) // the line stays where it is without buttons
		text.Draw(dst, s, m, op)
		return
	}
	op.GeoM.Translate(x, y)
	text.Draw(dst, s, f, op)
}
