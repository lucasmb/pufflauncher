package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
		up:    repeating("up") || st[0],
		down:  repeating("down") || st[1],
		left:  repeating("left") || st[2],
		right: repeating("right") || st[3],
		pgUp:  held(ebiten.KeyPageUp),
		pgDn:  held(ebiten.KeyPageDown),
		home:  inpututil.IsKeyJustPressed(ebiten.KeyHome),
		end:   inpututil.IsKeyJustPressed(ebiten.KeyEnd),
		ok:    pressed("ok"),
		back:  pressed("back") || BackPressed.Swap(false),
		del:   inpututil.IsKeyJustPressed(ebiten.KeyDelete) || padPressed(ebiten.StandardGamepadButtonRightLeft),
		menu:  pressed("menu"),
	}
}

// action is something the player does with a key or gamepad button.
type action struct {
	name, label string
	keys        []ebiten.Key
	pad         []ebiten.StandardGamepadButton
}

type (
	keys = []ebiten.Key
	pads = []ebiten.StandardGamepadButton
)

// actions are the rebindable actions with their default controls, in settings order.
var actions = []action{
	{"up", n("Move up"), keys{ebiten.KeyArrowUp}, pads{ebiten.StandardGamepadButtonLeftTop}},
	{"down", n("Move down"), keys{ebiten.KeyArrowDown}, pads{ebiten.StandardGamepadButtonLeftBottom}},
	{"left", n("Move left"), keys{ebiten.KeyArrowLeft}, pads{ebiten.StandardGamepadButtonLeftLeft}},
	{"right", n("Move right"), keys{ebiten.KeyArrowRight}, pads{ebiten.StandardGamepadButtonLeftRight}},
	{"ok", n("Play / open"), keys{ebiten.KeyEnter, ebiten.KeyNumpadEnter}, pads{ebiten.StandardGamepadButtonRightBottom}},
	{"back", n("Back"), keys{ebiten.KeyEscape}, pads{ebiten.StandardGamepadButtonRightRight}},
	{"menu", n("Settings"), keys{ebiten.KeyTab}, pads{ebiten.StandardGamepadButtonCenterRight}},
	{"info", n("Full info (item view)"), keys{ebiten.KeyF1}, pads{ebiten.StandardGamepadButtonFrontBottomRight}},
	{"manual", n("Open manual"), keys{ebiten.KeyF2}, pads{ebiten.StandardGamepadButtonRightTop}},
	{"video", n("Open video"), keys{ebiten.KeyF3}, pads{ebiten.StandardGamepadButtonCenterLeft}},
	{"media", n("Browse media"), keys{ebiten.KeyInsert}, pads{ebiten.StandardGamepadButtonRightStick}},
	{"pause", n("Pause video preview"), keys{ebiten.KeyF8}, pads{ebiten.StandardGamepadButtonLeftStick}},
	{"flip", n("Flip box"), keys{ebiten.KeyF4}, pads{ebiten.StandardGamepadButtonRightLeft}},
	{"rescan", n("Rescan folders"), keys{ebiten.KeyF5}, nil},
	{"sort", n("Change sort"), keys{ebiten.KeyF6}, pads{ebiten.StandardGamepadButtonFrontTopLeft}},
	{"favorite", n("Favorite"), keys{ebiten.KeyF7}, pads{ebiten.StandardGamepadButtonFrontTopRight}},
	{"rate", n("Rate (your stars)"), keys{ebiten.KeyF9}, nil},
	{"prevsys", n("Previous system"), keys{ebiten.KeyF10}, nil},
	{"nextsys", n("Next system"), keys{ebiten.KeyF12}, pads{ebiten.StandardGamepadButtonFrontBottomLeft}},
	{"fullscreen", n("Fullscreen"), keys{ebiten.KeyF11}, nil},
}

// binds are the controls in use: actions with [controls] from config.toml over them.
var binds = defaultBinds()

func defaultBinds() map[string]action {
	m := map[string]action{}
	for _, a := range actions {
		m[a.name] = a
	}
	return m
}

// padNames name the standard gamepad buttons, in ebiten's order, as "Pad <name>" in config.toml.
var padNames = []string{"A", "B", "X", "Y", "L1", "R1", "L2", "R2", "Select", "Start", "L3", "R3", "Up", "Down", "Left", "Right", "Home"}

// names are a's controls as written in config.toml: "F1", "Pad R2".
func (a action) names() []string {
	var out []string
	for _, k := range a.keys {
		out = append(out, k.String())
	}
	for _, b := range a.pad {
		out = append(out, "Pad "+padNames[b])
	}
	return out
}

// shownKeys and shownPad are a's controls as the UI shows them: icons, or the names of keys without one.
func (a action) shownKeys() (out []string) {
	for _, k := range a.keys {
		s := k.String()
		if r, ok := keyIcons[k]; ok {
			s = string(r)
		}
		out = append(out, s)
	}
	return slices.Compact(out) // both Enters look the same
}

func (a action) shownPad() (out []string) {
	for _, b := range a.pad {
		out = append(out, string(padIcons[b]))
	}
	return out
}

// onPad: the legends show gamepad buttons, not keys. See watchPads.
var onPad bool

// hint is how the legends show the controls of the named actions; "" when the gamepad (or
// the keyboard, whichever they are for) has none.
func hint(names ...string) string {
	var out []string
	for _, n := range names {
		if onPad {
			out = append(out, binds[n].shownPad()...)
		} else {
			out = append(out, binds[n].shownKeys()...)
		}
	}
	return strings.Join(out, "/")
}

// moves is how the legends show moving around.
func moves() string {
	if onPad {
		return padAll
	}
	return keyArrows
}

// tip is an entry of a help line: its controls, the mouse's way ("" = none) and what it does.
type tip struct{ ctl, mouse, does string }

// helpLine joins the tips that the gamepad, or else the keyboard and mouse, can do.
func helpLine(tips ...tip) string {
	var out []string
	for _, t := range tips {
		how := t.ctl
		if t.mouse != "" && !onPad {
			how = strings.TrimPrefix(how+"/"+t.mouse, "/")
		}
		if how != "" {
			out = append(out, how+": "+t.does)
		}
	}
	return strings.Join(out, "   ")
}

// hintKeys are the keys settings hints name: whole words, as a hint may hold "Nintendo Entertainment System".
var hintKeys = regexp.MustCompile(`\b(Enter|Esc|Tab|Delete|Del)\b|←→|↑↓`)

// legend puts the icons of the gamepad's buttons, or the keyboard's keys, in place of the keys
// named in a settings hint.
func legend(s string) string {
	del, lr, ud := string(keyIcons[ebiten.KeyDelete]), "⏴⏵", "⏶⏷"
	if onPad {
		del, lr, ud = string(padIcons[ebiten.StandardGamepadButtonRightLeft]), padLR, padUD // Delete's is fixed, see readNav
		s = strings.NewReplacer("/"+tr("right-click"), "", " "+tr("or click the bar"), "", tr("E: type the path")+"   ", "").Replace(s)
	}
	icons := map[string]string{"Enter": hint("ok"), "Esc": hint("back"), "Tab": hint("menu"), "Delete": del, "Del": del, "←→": lr, "↑↓": ud}
	return hintKeys.ReplaceAllStringFunc(s, func(k string) string { return icons[k] })
}

// applyControls sets binds from config.toml's [controls] (action -> names); an unknown action
// or name is reported, and that action keeps its defaults.
func applyControls(c map[string][]string) error {
	binds = defaultBinds()
	var errs []error
	for name, ns := range c {
		a, ok := binds[name]
		if !ok {
			errs = append(errs, fmt.Errorf("controls: unknown action %q", name))
			continue
		}
		a.keys, a.pad = nil, nil
		bad := false
		for _, n := range ns {
			if p, ok := strings.CutPrefix(n, "Pad "); ok {
				if i := slices.Index(padNames, p); i >= 0 {
					a.pad = append(a.pad, ebiten.StandardGamepadButton(i))
					continue
				}
			} else {
				var k ebiten.Key
				if k.UnmarshalText([]byte(n)) == nil {
					a.keys = append(a.keys, k)
					continue
				}
			}
			errs = append(errs, fmt.Errorf("controls: %s: unknown key or button %q", name, n))
			bad = true
		}
		if !bad && len(a.keys)+len(a.pad) > 0 {
			binds[name] = a
		}
	}
	return errors.Join(errs...)
}

// essential actions keep a key and a button each, so neither a keyboard nor a pad user is
// ever locked out of moving, playing, going back or reaching settings.
var essential = []string{"up", "down", "left", "right", "ok", "back", "menu"}

// typing reports whether k types into the search, so it can't be bound.
func typing(k ebiten.Key) bool {
	return k >= ebiten.KeyA && k <= ebiten.KeyZ || k >= ebiten.KeyDigit0 && k <= ebiten.KeyDigit9 ||
		k == ebiten.KeySpace || k == ebiten.KeyBackspace
}

// rebind gives action name key k (or pad button b, when isPad) in place of its keys (or
// buttons), taking it from any other action. It refuses keys that type into the search, and
// moves that would leave an action with no control at all, or an essential one without a
// key (or button). Returns the actions changed.
func rebind(name string, k ebiten.Key, b ebiten.StandardGamepadButton, isPad bool) ([]string, error) {
	next := maps.Clone(binds)
	a := next[name]
	ctl, kind := k.String(), tr("key")
	if isPad {
		ctl, kind = "Pad "+padNames[b], tr("button")
	} else if typing(k) || ctl == "" {
		return nil, errors.New(trf("%q types into the search: pick another key", ctl))
	}
	if isPad {
		a.pad = pads{b}
	} else {
		a.keys = keys{k}
	}
	next[name] = a
	changed := []string{name}
	for n, o := range next {
		if n == name {
			continue
		}
		ok, op := len(o.keys), len(o.pad)
		o.keys = slices.DeleteFunc(slices.Clone(o.keys), func(x ebiten.Key) bool { return !isPad && x == k })
		o.pad = slices.DeleteFunc(slices.Clone(o.pad), func(x ebiten.StandardGamepadButton) bool { return isPad && x == b })
		if len(o.keys) == ok && len(o.pad) == op {
			continue
		}
		if len(o.keys)+len(o.pad) == 0 || slices.Contains(essential, n) && (len(o.keys) == 0 || len(o.pad) == 0) {
			return nil, errors.New(trf("%s is the only %s for %s: give it another first", ctl, kind, tr(o.label)))
		}
		next[n] = o
		changed = append(changed, n)
	}
	binds = next
	return changed, nil
}

// pressed reports whether action name's key or button went down this frame.
func pressed(name string) bool {
	a := binds[name]
	return slices.ContainsFunc(a.keys, inpututil.IsKeyJustPressed) || slices.ContainsFunc(a.pad, padPressed)
}

// repeating is pressed, auto-repeating while held (for moving).
func repeating(name string) bool {
	a := binds[name]
	return slices.ContainsFunc(a.keys, held) || slices.ContainsFunc(a.pad, padHeld)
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
// only look like pads never press one, so they stay quiet. The legends are for the gamepad
// while one is connected, and always on handhelds. Caller holds a.mu.
func (a *app) watchPads() {
	onPad = TouchBar
	for _, id := range inpututil.AppendJustConnectedGamepadIDs(nil) {
		slog.Info("controller connected", "name", ebiten.GamepadName(id), "sdl_id", ebiten.GamepadSDLID(id),
			"mapped", ebiten.IsStandardGamepadLayoutAvailable(id))
	}
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		name := strings.ToLower(ebiten.GamepadName(id))
		if strings.Contains(name, "mouse") || strings.Contains(name, "keyboard") || strings.Contains(name, "touch") {
			continue
		}
		if ebiten.IsStandardGamepadLayoutAvailable(id) {
			onPad = true
			continue
		}
		if padWarned[id] || len(inpututil.AppendJustPressedGamepadButtons(id, nil)) == 0 {
			continue
		}
		padWarned[id] = true
		a.status = trf("Controller %s has no button mapping: add its line from SDL_GameControllerDB to %s (its id is in the log)",
			ebiten.GamepadName(id), filepath.Join(filepath.Dir(a.cfg.Path()), "gamecontrollerdb.txt"))
	}
}

// wheelSteps turns wheel movement into whole notches, +1 being down / right. Touchpads send
// fractions of a notch, so the rest carries over to the next frame.
func (a *app) wheelSteps() (x, y int) {
	wx, wy := ebiten.Wheel()
	if touch.moved && (touch.dragX != 0 || touch.dragY != 0) { // a finger drag scrolls by what it moves over
		pane := !a.menu.open && a.opened && a.paneMax > 0 && a.inPane(cursorPos())
		ring := a.opened && !a.menu.open && a.carousel() && !pane // up and down over the pane scroll its text, even over a sideways ring
		sysRing := !a.opened && !a.menu.open && a.sysLayout() == "carousel"
		d := a.px(60)
		switch {
		case a.menu.open:
			d = a.menuGeom().lineH
		case pane: // the pane's text, a line at a time
			d = a.px(a.th.Pane.TextSz * 1.5)
		case (ring || sysRing) && a.carSlot > 0:
			d = a.carSlot
		case a.opened && !ring:
			d = a.rowH()
		}
		if ring && a.th.Ring.Orientation == "horizontal" || sysRing {
			wx -= float64(touch.dragX) / d
		} else {
			wy += float64(touch.dragY) / d
		}
	}
	a.wheelX, a.wheelY = a.wheelX+wx, a.wheelY-wy
	x, y = int(a.wheelX), int(a.wheelY) // toward zero
	a.wheelX -= float64(x)
	a.wheelY -= float64(y)
	return x, y
}

// cursorMoved reports whether the mouse moved since the last call, so hovering only
// takes over the selection when the mouse is actually being used.
func (a *app) cursorMoved() bool {
	x, y := cursorPos()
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
