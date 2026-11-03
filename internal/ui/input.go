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
