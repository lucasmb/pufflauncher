package ui

import (
	"log/slog"
	"math"
	"math/rand/v2"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
)

// Screensaver, when a host sets it, plays the video files full screen, one after another
// (silent if mute), until any input, and returns then. It starts after idleTime without
// input, so an OLED screen never holds a still picture, and the shelf shows off its games.
var Screensaver func(paths []string, mute bool)

const idleTime = time.Minute

// idle tracks input and starts the screensaver once there has been none for idleTime.
// Caller holds a.mu.
func (a *app) idle() {
	now := time.Now()
	away := now.Sub(a.idleTick) > time.Second // no frames for a while: the app was in the background (a game, the home screen)
	a.idleTick = now
	if Screensaver == nil || a.saver {
		return
	}
	if away || a.busy.Load() || a.active() { // a game running counts as use
		a.idleAt = time.Now()
		return
	}
	if time.Since(a.idleAt) < idleTime {
		return
	}
	a.saver = true
	games, dirs, mute := make([]library.Game, 0, 200), a.artDirs(), a.cfg.Mute
	for range min(200, len(a.lib.Games)) {
		games = append(games, a.lib.Games[rand.IntN(len(a.lib.Games))])
	}
	go func() {
		if vs := saverVideos(games, dirs, 20); len(vs) > 0 {
			slog.Info("screensaver", "videos", len(vs))
			Screensaver(vs, mute)
		}
		a.mu.Lock()
		a.saver, a.idleAt = false, time.Now() // none found: try other games in a minute
		a.mu.Unlock()
	}()
}

// saverVideos is up to n videos of games, in their order, from the art folders dirs.
func saverVideos(games []library.Game, dirs []string, n int) (out []string) {
	seen := map[string]bool{}
	for _, g := range games {
		for _, d := range dirs {
			if v := scrape.Media(d, g, "video"); v != "" {
				if !seen[v] {
					seen[v], out = true, append(out, v)
				}
				break
			}
		}
		if len(out) == n {
			break
		}
	}
	return out
}

// active reports any input this frame: a key, a pad button or stick, a touch, the mouse.
func (a *app) active() bool {
	mx, my := ebiten.CursorPosition()
	wx, wy := ebiten.Wheel()
	moved := [2]int{mx, my} != a.idleMouse
	a.idleMouse = [2]int{mx, my}
	if moved || wx != 0 || wy != 0 || len(inpututil.AppendPressedKeys(nil)) > 0 || len(ebiten.AppendTouchIDs(nil)) > 0 {
		return true
	}
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		for b := range ebiten.GamepadButtonCount(id) {
			if ebiten.IsGamepadButtonPressed(id, ebiten.GamepadButton(b)) {
				return true
			}
		}
		if ebiten.IsStandardGamepadLayoutAvailable(id) { // raw axes may rest away from 0 (triggers at -1)
			for ax := range ebiten.StandardGamepadAxisMax + 1 {
				if math.Abs(ebiten.StandardGamepadAxisValue(id, ax)) > 0.5 {
					return true
				}
			}
		}
	}
	return false
}
