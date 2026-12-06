package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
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
	if touch.pinch != 0 || touch.pinchEnd { // spreading two fingers zooms in, saved when they lift
		a.zoomBy(touch.pinch/a.px(300), touch.pinchEnd)
	}
	if x, y := a.wheelSteps(); y != 0 && a.paneMax > 0 && a.inPane(cursorPos()) { // over the pane, or a drag from it: its text
		a.scrollPane(y)
	} else if y != 0 && ebiten.IsKeyPressed(ebiten.KeyControl) { // Ctrl+wheel zooms
		a.zoomBy(-float64(y)*0.1, true)
	} else if n > 0 && (x != 0 || y != 0) {
		if a.carousel() {
			a.spin(x + y)
		} else {
			for range abs(y) {
				a.sel = a.moveSel(0, sign(y))
			}
			for range abs(x) {
				a.sel = a.moveSel(sign(x), 0)
			}
			a.ensureVisible()
		}
	}
	if a.cursorMoved() {
		a.hoverAt = time.Now()
	}
	cx, cy := cursorPos()
	switch {
	case leftJustPressed():
		a.press = &press{x: cx, y: cy, t0: a.carTarget}
		if !a.carousel() {
			a.click(cx, cy)
		}
	case a.press != nil && leftJustReleased():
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
		if a.th.Ring.Orientation != "horizontal" { // vertical drum or spin wheel: drag up and down
			dx = float64(cy - a.press.y)
		}
		if a.press.moved || math.Abs(dx) > a.px(8) {
			a.press.moved = true
			a.carTarget = a.press.t0 - dx/a.carSlot // the ring follows the pointer
			a.carPos = a.carTarget
			a.sel = mod(int(math.Round(a.carTarget)), n)
		}
	}
	if rightJustPressed() {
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
	if a.th.Pane.Drawer && !isFolder(a.gameAt(a.shown[i])) { // a click opens the drawer on the game; one more on it plays it
		if i == a.sel && a.drawer {
			a.launch()
		}
		a.drawer = true
		if a.carousel() {
			a.spin(r.k)
		} else {
			a.sel = i
		}
		return
	}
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

// zoomBy changes the library zoom by d (of 0..1), saving the settings if save is set.
func (a *app) zoomBy(d float64, save bool) {
	a.cfg.Zoom = min(max(a.zoom()+d, 0), 1)
	a.status = fmt.Sprintf("Zoom %.0f%%", a.cfg.Zoom*100)
	if !save {
		return
	}
	if err := a.cfg.Save(); err != nil {
		a.status = "Could not save settings: " + err.Error()
	}
}
