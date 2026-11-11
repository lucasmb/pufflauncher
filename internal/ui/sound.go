package ui

import (
	"encoding/binary"
	"math"
	"sync"

	"github.com/hajimehoshi/ebiten/v2/audio"
)

// UI sounds are generated, not loaded: a short soft square-wave blip, like an 80s chip or a
// PS1 menu cursor. The audio device is only opened once a sound plays, so with sounds off
// (config mute) a machine without one never touches it: an audio error stops the app.

const sampleRate = 48000

var audioCtx = sync.OnceValue(func() *audio.Context { return audio.NewContext(sampleRate) })

// blip renders a tick sliding from freq down a fifth, in 16-bit stereo PCM.
func blip(freq, vol float64) []byte {
	n := sampleRate * 55 / 1000
	buf := make([]byte, n*4)
	phase := 0.0
	for i := range n {
		t := float64(i) / sampleRate
		phase += freq * (1 - 0.33*min(t/0.04, 1)) / sampleRate
		sq := 1.0
		if math.Mod(phase, 1) >= 0.5 {
			sq = -1
		}
		env := min(t/0.002, 1) * math.Exp(-t*70) // 2 ms attack so it doesn't click, then a quick fade
		v := uint16(int16(sq * env * vol * math.MaxInt16))
		binary.LittleEndian.PutUint16(buf[i*4:], v)
		binary.LittleEndian.PutUint16(buf[i*4+2:], v)
	}
	return buf
}

var blips = sync.OnceValue(func() map[string][]byte {
	return map[string][]byte{"game": blip(1320, 0.07), "system": blip(880, 0.08)}
})

// sound plays UI sound name ("game" or "system") unless sounds are off. Caller holds a.mu.
func (a *app) sound(name string) {
	if a.cfg.Mute {
		return
	}
	p := a.sounds[name]
	if p == nil {
		p = audioCtx().NewPlayerFromBytes(blips()[name])
		if a.sounds == nil {
			a.sounds = map[string]*audio.Player{}
		}
		a.sounds[name] = p
	}
	p.SetPosition(0) // a held key restarts it rather than piling up copies
	p.Play()
}

// moveSound plays a blip when the selection moved since the last frame, within the same page.
// Caller holds a.mu.
func (a *app) moveSound() {
	cur := selState{a.opened, a.system, a.group, a.sel, a.sysSel}
	prev := a.lastSel
	a.lastSel = cur
	switch {
	case cur.opened != prev.opened || cur.system != prev.system || cur.group != prev.group:
	case cur.opened && cur.sel != prev.sel:
		a.sound("game")
	case !cur.opened && cur.sysSel != prev.sysSel:
		a.sound("system")
	}
}

type selState struct {
	opened        bool
	system, group string
	sel, sysSel   int
}
