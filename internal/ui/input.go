package ui

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// nav is one frame of keyboard + gamepad input, mapped to UI actions.
type nav struct {
	up, down, left, right, pgUp, pgDn, home, end bool
	ok, back, del, menu                          bool
}

func readNav() nav {
	st := readStick()
	return nav{
		up:    held(ebiten.KeyArrowUp) || padHeld(ebiten.StandardGamepadButtonLeftTop) || st[0],
		down:  held(ebiten.KeyArrowDown) || padHeld(ebiten.StandardGamepadButtonLeftBottom) || st[1],
		left:  held(ebiten.KeyArrowLeft) || padHeld(ebiten.StandardGamepadButtonLeftLeft) || st[2],
		right: held(ebiten.KeyArrowRight) || padHeld(ebiten.StandardGamepadButtonLeftRight) || st[3],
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

// stickFrames counts the frames each left-stick direction (up, down, left, right) has
// been held, so the stick repeats like a held D-pad. readNav runs once per frame.
var stickFrames [4]int

// readStick returns which stick directions fire this frame, with key-repeat timing.
func readStick() (fire [4]bool) {
	var on [4]bool
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		if ebiten.IsStandardGamepadLayoutAvailable(id) {
			d := stickDirs(ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickHorizontal),
				ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickVertical))
			for i := range on {
				on[i] = on[i] || d[i]
			}
		}
	}
	for i := range on {
		if on[i] {
			stickFrames[i]++
		} else {
			stickFrames[i] = 0
		}
		fire[i] = on[i] && repeats(stickFrames[i])
	}
	return fire
}

// stickDirs maps a stick position (-1..1, +y down) to up, down, left, right. Past half
// way counts, so a resting stick's drift never moves the selection.
func stickDirs(x, y float64) [4]bool {
	const dead = 0.5
	return [4]bool{y < -dead, y > dead, x < -dead, x > dead}
}

// loadPadMappings adds controller mappings in SDL_GameControllerDB format, for pads
// Ebiten's built-in list doesn't know: <config>/gamecontrollerdb.txt, then
// $SDL_GAMECONTROLLERCONFIG (as Steam and SDL games use).
func loadPadMappings(confDir string) {
	p := filepath.Join(confDir, "gamecontrollerdb.txt")
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("controller mappings", "path", p, "err", err)
	}
	for src, m := range map[string]string{p: string(b), "SDL_GAMECONTROLLERCONFIG": os.Getenv("SDL_GAMECONTROLLERCONFIG")} {
		if m == "" {
			continue
		}
		if ok, err := ebiten.UpdateStandardGamepadLayoutMappings(m); err != nil || !ok {
			slog.Warn("controller mappings not applied", "from", src, "err", err)
		} else {
			slog.Info("controller mappings loaded", "from", src)
		}
	}
}

var padWarned = map[ebiten.GamepadID]bool{} // unmapped pads already told about, once per run

// watchPads logs each controller as it connects, and when one without a mapping presses
// a button (so its buttons do nothing) says how to add one. Mice and other devices that
// only look like pads never press one, so they stay quiet. Caller holds a.mu.
func (a *app) watchPads() {
	for _, id := range inpututil.AppendJustConnectedGamepadIDs(nil) {
		slog.Info("controller connected", "name", ebiten.GamepadName(id), "sdl_id", ebiten.GamepadSDLID(id),
			"mapped", ebiten.IsStandardGamepadLayoutAvailable(id))
	}
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		name := strings.ToLower(ebiten.GamepadName(id))
		if ebiten.IsStandardGamepadLayoutAvailable(id) || padWarned[id] || len(inpututil.AppendJustPressedGamepadButtons(id, nil)) == 0 ||
			strings.Contains(name, "mouse") || strings.Contains(name, "keyboard") || strings.Contains(name, "touch") {
			continue
		}
		padWarned[id] = true
		a.status = "Controller " + ebiten.GamepadName(id) + " has no button mapping: add its line from SDL_GameControllerDB to " +
			filepath.Join(filepath.Dir(a.cfg.Path()), "gamecontrollerdb.txt") + " (its id is in the log)"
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
