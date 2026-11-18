package ui

import (
	"fmt"
	"runtime"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/theme"
)

// DevHUD shows frame, CPU and memory figures in the top left corner, for development
// (pufflauncher -dev). Set it before New.
var DevHUD bool

// slowFrame is a frame that took longer than this: at 60 Hz, one that missed a refresh.
const slowFrame = 25 * time.Millisecond

// hud tracks frame times and, once a second, the figures it shows.
type hud struct {
	last         time.Time
	times        [120]time.Duration // the last frames' times, a ring
	n            int
	sec          time.Time // when the current second's figures started
	slow, frames int
	worst        time.Duration
	cpu          time.Duration // process CPU time at sec
	numGC        uint32
	lines        []string
}

func (h *hud) frame(a *app) {
	now := time.Now()
	if !h.last.IsZero() {
		d := now.Sub(h.last)
		h.times[h.n%len(h.times)] = d
		h.n++
		h.frames++
		h.worst = max(h.worst, d)
		if d > slowFrame {
			h.slow++
		}
	}
	h.last = now
	if h.sec.IsZero() {
		h.sec, h.cpu = now, cpuTime()
	}
	if el := now.Sub(h.sec); el >= time.Second {
		var m runtime.MemStats
		runtime.ReadMemStats(&m) // stops the world briefly: once a second only
		cpu := cpuTime()
		h.lines = []string{
			fmt.Sprintf("FPS %.0f  TPS %.0f", ebiten.ActualFPS(), ebiten.ActualTPS()),
			fmt.Sprintf("worst frame %.1f ms  slow (>%d ms) %d/%d", float64(h.worst.Microseconds())/1000, slowFrame.Milliseconds(), h.slow, h.frames),
			fmt.Sprintf("CPU %.0f%% of a core", 100*float64(cpu-h.cpu)/float64(el)),
			fmt.Sprintf("Go heap %d MB  from OS %d MB  GC %d/s", m.HeapAlloc>>20, m.Sys>>20, m.NumGC-h.numGC),
			fmt.Sprintf("art %d images, %d MB on GPU  goroutines %d", len(a.arts), a.artBytes>>20, runtime.NumGoroutine()),
		}
		h.sec, h.cpu, h.numGC, h.slow, h.frames, h.worst = now, cpu, m.NumGC, 0, 0, 0
	}
}

// draw shows the figures and a graph of the last frames' times, slow ones in red.
func (h *hud) draw(dst *ebiten.Image, a *app) {
	lineH := a.px(16)
	gw, gh := float64(len(h.times))*a.px(2), a.px(40)
	w, ht := max(a.px(380), gw)+a.px(16), float64(len(h.lines))*lineH+gh+a.px(20)
	vector.FillRect(dst, 0, 0, float32(w), float32(ht), dim(black, 0xc0), false)
	for i, l := range h.lines {
		a.drawText(dst, l, a.small, a.px(8), a.px(6)+float64(i)*lineH, white)
	}
	base := ht - a.px(8)
	ms := func(d time.Duration) float64 { return min(float64(d)/float64(50*time.Millisecond), 1) * gh } // 50 ms fills it
	vector.FillRect(dst, float32(a.px(8)), float32(base-ms(slowFrame)), float32(gw), float32(a.px(1)), dim(white, 0x50), false)
	for k := range len(h.times) {
		d := h.times[(h.n+k)%len(h.times)] // oldest first
		c := theme.Color{R: 0x60, G: 0xd0, B: 0x80, A: 0xff}
		if d > slowFrame {
			c = theme.Color{R: 0xff, G: 0x50, B: 0x50, A: 0xff}
		}
		bh := ms(d)
		vector.FillRect(dst, float32(a.px(8)+float64(k)*a.px(2)), float32(base-bh), float32(a.px(1.5)), float32(bh), c, false)
	}
}
