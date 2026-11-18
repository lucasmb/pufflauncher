package ui

import (
	"math"
	"os/exec"
	"strings"
	"sync/atomic"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// BackPressed is set by a host shell for a Back button outside the game's input (a system
// button or gesture); readNav treats it as the "back" action.
var BackPressed atomic.Bool

// Ebiten doesn't turn touches into mouse events, so the UI reads the pointer through these.
// With the first finger: a tap is a left click (pressed on lift, released the frame after, so
// a drag never clicks), holding still is a right click, and dragging scrolls like the wheel
// (see wheelSteps). pollTouch runs once at the start of each Update.
var touch struct {
	id                ebiten.TouchID
	down              bool
	x, y              int // where the last touch started: the cursor, after a touch
	frames            int
	moved, long       bool
	pressed, released bool // this frame
	releaseNext       bool
	longNow           bool // the long press fired this frame
	dragX, dragY      int  // finger movement this frame, for scrolling
	lastX, lastY      int
	used              bool // the finger, not the mouse, was used last
	mouse             [2]int
	pinchD            float64 // distance between two fingers last frame; 0 = no pinch
	pinch             float64 // how much the fingers spread this frame (negative: closer)
	pinchEnd          bool    // the pinch ended this frame
}

const longPressFrames = 30 // half a second at 60 TPS

func pollTouch(slop int) {
	t := &touch
	t.pressed, t.released, t.longNow, t.dragX, t.dragY = false, t.releaseNext, false, 0, 0
	t.releaseNext, t.pinch, t.pinchEnd = false, 0, false
	if ids := ebiten.AppendTouchIDs(nil); len(ids) >= 2 { // two fingers pinch: never a tap or a scroll
		x0, y0 := ebiten.TouchPosition(ids[0])
		x1, y1 := ebiten.TouchPosition(ids[1])
		d := math.Hypot(float64(x1-x0), float64(y1-y0))
		if t.pinchD > 0 {
			t.pinch = d - t.pinchD
		}
		t.pinchD, t.moved = d, true
		return
	}
	if t.pinchD > 0 {
		t.pinchD, t.pinchEnd = 0, true
		if t.down { // the finger left on screen goes on from here, not from before the pinch
			t.lastX, t.lastY = ebiten.TouchPosition(t.id)
		}
	}
	if mx, my := ebiten.CursorPosition(); [2]int{mx, my} != t.mouse {
		t.mouse, t.used = [2]int{mx, my}, false
	}
	if !t.down {
		if ids := inpututil.AppendJustPressedTouchIDs(nil); len(ids) > 0 {
			t.id, t.down, t.used, t.frames, t.moved, t.long = ids[0], true, true, 0, false, false
			t.x, t.y = ebiten.TouchPosition(t.id)
			t.lastX, t.lastY = t.x, t.y
		}
		return
	}
	if inpututil.IsTouchJustReleased(t.id) {
		t.down = false
		if !t.moved && !t.long {
			t.pressed, t.releaseNext = true, true
		}
		return
	}
	x, y := ebiten.TouchPosition(t.id)
	t.dragX, t.dragY, t.lastX, t.lastY = x-t.lastX, y-t.lastY, x, y
	t.frames++
	if !t.moved && (abs(x-t.x) > slop || abs(y-t.y) > slop) {
		t.moved = true
		t.dragX, t.dragY = x-t.x, y-t.y // the movement before the slop counts too
	}
	if !t.moved {
		t.dragX, t.dragY = 0, 0
	}
	if !t.moved && !t.long && t.frames >= longPressFrames {
		t.long, t.longNow = true, true
	}
}

// cursorPos is the mouse cursor, or where the finger last touched.
func cursorPos() (int, int) {
	if touch.used {
		return touch.x, touch.y
	}
	return ebiten.CursorPosition()
}

func leftJustPressed() bool {
	return touch.pressed || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
}

func leftJustReleased() bool {
	return touch.released || inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft)
}

func rightJustPressed() bool {
	return touch.longNow || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)
}

// RunCommand runs a game's command and waits for it to end. A host that can't run processes
// replaces it.
var RunCommand = func(cmd *exec.Cmd) error { return cmd.Run() }

// TouchBar shows touch buttons for what otherwise needs a keyboard or gamepad. Set it before New.
var TouchBar bool

type barButton struct {
	label string
	do    func(a *app)
}

func (a *app) barButtons() []barButton {
	set := barButton{"Settings", (*app).openMenu}
	if a.menu.open {
		set = barButton{"Close", (*app).closeMenu}
	}
	bs := []barButton{
		{"Back", func(*app) { BackPressed.Store(true) }},
		{"Rescan", func(a *app) {
			if a.menu.open {
				a.closeMenu()
			}
			a.rescan("")
		}},
		set,
	}
	if TextInput != nil && a.opened && !a.menu.open { // no keyboard to type a search on
		bs = append([]barButton{{"Search", (*app).search}}, bs...)
	}
	return bs
}

// search asks the host's text box for the search. Caller holds a.mu.
func (a *app) search() {
	q := a.query
	go func() {
		q, ok, err := TextInput("Search", q, false)
		a.mu.Lock()
		defer a.mu.Unlock()
		switch {
		case err != nil:
			a.status = "Search: " + err.Error()
		case ok && a.opened:
			a.query, a.sel, a.scroll, a.scrollY = strings.TrimSpace(q), 0, 0, 0
			a.refilter()
		}
	}()
}

// barRects lays the buttons out right to left from the bottom-right corner, finger-sized.
func (a *app) barRects(bs []barButton) [][4]float64 {
	k := max(a.touchK, 1) // finger-sized even when MinHeight shrinks the rest
	h, gap, pad := a.px(44*k), a.px(8*k), a.px(12)
	x, y := float64(a.w)-pad, float64(a.h)-pad-h
	out := make([][4]float64, len(bs))
	for i := len(bs) - 1; i >= 0; i-- {
		tw, _ := measure(bs[i].label, a.font)
		w := tw + a.px(32*k)
		x -= w
		out[i] = [4]float64{x, y, w, h}
		x -= gap
	}
	return out
}

// updateBar runs the bar button under a tap and reports whether it took the tap, which
// then doesn't also click what is under the bar. Caller holds a.mu.
func (a *app) updateBar() bool {
	if !TouchBar || !leftJustPressed() || a.busy.Load() {
		return false
	}
	cx, cy := cursorPos()
	x, y := float64(cx), float64(cy)
	bs := a.barButtons()
	for i, r := range a.barRects(bs) {
		if x >= r[0] && x < r[0]+r[2] && y >= r[1] && y < r[1]+r[3] {
			touch.pressed, touch.releaseNext = false, false
			bs[i].do(a)
			return true
		}
	}
	return false
}

// barWidth is how much of the bottom right the touch bar takes, 0 without it.
// barTop is where the touch bar starts, or the window's bottom without one.
func (a *app) barTop() float64 {
	if !TouchBar {
		return float64(a.h)
	}
	return a.barRects(a.barButtons())[0][1] - a.px(8)
}

func (a *app) barWidth() float64 {
	if !TouchBar {
		return 0
	}
	rs := a.barRects(a.barButtons())
	return float64(a.w) - rs[0][0]
}

func (a *app) drawBar(dst *ebiten.Image) {
	if !TouchBar {
		return
	}
	bs := a.barButtons()
	for i, r := range a.barRects(bs) {
		fillRound(dst, r[0], r[1], r[2], r[3], r[3]/2, dim(black, 0xc0))
		strokeRound(dst, r[0], r[1], r[2], r[3], r[3]/2, a.px(1.5), dim(a.th.Accent, 0xc0))
		tw, th := measure(bs[i].label, a.font)
		a.drawText(dst, bs[i].label, a.font, r[0]+(r[2]-tw)/2, r[1]+(r[3]-th)/2, a.th.Text)
	}
}
