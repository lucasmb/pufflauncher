package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// press is a left-button press on the main view; in the carousel, dragging it spins the ring.
type press struct {
	x, y  int
	t0    float64 // carTarget when the press started
	moved bool    // dragged past the threshold: not a click any more
}

// updateMouse handles the main view: the wheel moves the selection (a row per notch, or a
// box in the carousel), a click selects, a double-click plays, dragging spins the
// carousel, and the right button opens settings. Caller holds a.mu.
func (a *app) updateMouse() {
	n := len(a.shown)
	if x, y := a.wheelSteps(); y != 0 && ebiten.IsKeyPressed(ebiten.KeyControl) { // Ctrl+wheel zooms
		a.cfg.Zoom = min(max(a.zoom()-float64(y)*0.1, 0), 1)
		a.status = fmt.Sprintf("Zoom %.0f%%", a.cfg.Zoom*100)
		if err := a.cfg.Save(); err != nil {
			a.status = "Could not save settings: " + err.Error()
		}
	} else if n > 0 && (x != 0 || y != 0) {
		if a.carousel() {
			a.spin(x + y)
		} else {
			for range abs(y) {
				a.sel = move(a.sel, n, a.cols, 0, sign(y))
			}
			for range abs(x) {
				a.sel = move(a.sel, n, a.cols, sign(x), 0)
			}
			a.ensureVisible()
		}
	}
	if a.cursorMoved() {
		a.hoverAt = time.Now()
	}
	cx, cy := ebiten.CursorPosition()
	switch {
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft):
		a.press = &press{x: cx, y: cy, t0: a.carTarget}
		if !a.carousel() {
			a.click(cx, cy)
		}
	case a.press != nil && inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft):
		if a.carousel() {
			if a.press.moved {
				a.carTarget = math.Round(a.carTarget) // settle on the nearest box
			} else {
				a.click(cx, cy)
			}
		}
		a.press = nil
	case a.press != nil && a.carousel() && n > 0 && a.carSlot > 0:
		dx := float64(cx - a.press.x)
		if a.th.Ring.Orientation == "vertical" {
			dx = float64(cy - a.press.y)
		}
		if a.press.moved || math.Abs(dx) > a.px(8) {
			a.press.moved = true
			a.carTarget = a.press.t0 - dx/a.carSlot // the ring follows the pointer
			a.carPos = a.carTarget
			a.sel = mod(int(math.Round(a.carTarget)), n)
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		a.openMenu()
	}
}

// click selects the box under (x, y), turning the carousel to it; a second click on the same
// box soon after plays it.
func (a *app) click(x, y int) {
	r := a.hit(x, y)
	if r == nil {
		return
	}
	i := r.i
	if i == a.lastIdx && time.Since(a.lastClk) < 400*time.Millisecond {
		a.launch()
	}
	if a.carousel() {
		a.spin(r.k)
	} else {
		a.sel = i
	}
	a.lastIdx, a.lastClk = i, time.Now()
}

func sign(v int) int {
	if v < 0 {
		return -1
	}
	return 1
}

func abs(v int) int { return v * sign(v) }
