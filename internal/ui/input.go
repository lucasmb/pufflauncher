package ui

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// nav is one frame of keyboard + gamepad input, mapped to UI actions.
type nav struct {
	up, down, left, right, pgUp, pgDn, home, end bool
	ok, back, del, menu                          bool
}

func readNav() nav {
	return nav{
		up:    held(ebiten.KeyArrowUp) || padHeld(ebiten.StandardGamepadButtonLeftTop),
		down:  held(ebiten.KeyArrowDown) || padHeld(ebiten.StandardGamepadButtonLeftBottom),
		left:  held(ebiten.KeyArrowLeft) || padHeld(ebiten.StandardGamepadButtonLeftLeft),
		right: held(ebiten.KeyArrowRight) || padHeld(ebiten.StandardGamepadButtonLeftRight),
		pgUp:  held(ebiten.KeyPageUp),
		pgDn:  held(ebiten.KeyPageDown),
		home:  inpututil.IsKeyJustPressed(ebiten.KeyHome),
		end:   inpututil.IsKeyJustPressed(ebiten.KeyEnd),
		ok: inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) ||
			padPressed(ebiten.StandardGamepadButtonRightBottom),
		back: inpututil.IsKeyJustPressed(ebiten.KeyEscape) || padPressed(ebiten.StandardGamepadButtonRightRight),
		del:  inpututil.IsKeyJustPressed(ebiten.KeyDelete) || padPressed(ebiten.StandardGamepadButtonRightLeft),
		menu: inpututil.IsKeyJustPressed(ebiten.KeyTab) || padPressed(ebiten.StandardGamepadButtonCenterRight),
	}
}

// wheelSteps turns wheel movement into whole notches, +1 being down / right. Touchpads send
// fractions of a notch, so the rest carries over to the next frame.
func (a *app) wheelSteps() (x, y int) {
	wx, wy := ebiten.Wheel()
	a.wheelX, a.wheelY = a.wheelX+wx, a.wheelY-wy
	x, y = int(a.wheelX), int(a.wheelY) // toward zero
	a.wheelX -= float64(x)
	a.wheelY -= float64(y)
	return x, y
}

// cursorMoved reports whether the mouse moved since the last call, so hovering only
// takes over the selection when the mouse is actually being used.
func (a *app) cursorMoved() bool {
	x, y := ebiten.CursorPosition()
	moved := x != a.cursor[0] || y != a.cursor[1]
	a.cursor = [2]int{x, y}
	return moved
}

// held reports a key press, auto-repeating while held.
func held(k ebiten.Key) bool { return repeats(inpututil.KeyPressDuration(k)) }

func repeats(d int) bool { return d == 1 || (d > 24 && d%4 == 0) }

func padHeld(b ebiten.StandardGamepadButton) bool {
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		if repeats(inpututil.StandardGamepadButtonPressDuration(id, b)) {
			return true
		}
	}
	return false
}

func padPressed(b ebiten.StandardGamepadButton) bool {
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		if inpututil.IsStandardGamepadButtonJustPressed(id, b) {
			return true
		}
	}
	return false
}
