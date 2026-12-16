package ui

import (
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestControls(t *testing.T) {
	defer func() { binds, onPad = defaultBinds(), false }()
	if err := applyControls(map[string][]string{"info": {"I", "Pad Y"}}); err != nil {
		t.Fatal(err)
	}
	if got := binds["info"].names(); !slices.Equal(got, []string{"I", "Pad Y"}) || hint("info") != "I" || len(padIcons) != len(padNames) {
		t.Fatalf("info: %v %q", got, hint("info"))
	}
	const menuHint = "Enter: open   Delete: clear   ←→: cycle   Esc/right-click: back"
	if got := legend(menuHint); got != "␮: open   ␷: clear   ⏴⏵: cycle   ␯/right-click: back" {
		t.Fatalf("menu hint: %q", got)
	}
	if s := "every Nintendo Entertainment System game"; legend(s) != s {
		t.Fatalf("not a key: %q", legend(s))
	}
	line := func() string {
		return helpLine(tip{hint("ok"), "double-click", "play"}, tip{hint("prevsys", "nextsys"), "", "system"}, tip{hint("rescan"), "", "rescan"})
	}
	if got := line(); got != "␮/double-click: play   ⑩/⑫: system   ⑤: rescan" {
		t.Fatalf("help line: %q", got)
	}
	onPad = true
	if got := legend(menuHint); got != "⇓: open   ⇐: clear   ↢: cycle   ⇒: back" {
		t.Fatalf("gamepad menu hint: %q", got)
	}
	if got := line(); got != "⇓: play   ↲: system" || hint("info") != "⇑" { // rescan has no button
		t.Fatalf("gamepad help line: %q", got)
	}
	onPad = false
	if err := applyControls(map[string][]string{"info": {"Nope"}, "dance": {"F1"}}); err == nil || binds["info"].keys[0] != ebiten.KeyF1 {
		t.Fatalf("bad names: %v, info %v", err, binds["info"].names())
	}

	// F6 moves from sort to info; sort keeps its pad button
	binds = defaultBinds()
	changed, err := rebind("info", ebiten.KeyF6, 0, false)
	if err != nil || !slices.Equal(binds["info"].names(), []string{"F6", "Pad R2"}) || !slices.Equal(binds["sort"].names(), []string{"Pad L1"}) {
		t.Fatalf("steal: %v %v %v", err, binds["info"].names(), binds["sort"].names())
	}
	slices.Sort(changed)
	if !slices.Equal(changed, []string{"info", "sort"}) {
		t.Fatalf("changed %v", changed)
	}
	// a reflex press while rebinding must not take the only key or button from Back or Play,
	// and letters type into the search
	for _, c := range []struct {
		k     ebiten.Key
		b     ebiten.StandardGamepadButton
		isPad bool
	}{{k: ebiten.KeyEscape}, {b: ebiten.StandardGamepadButtonRightBottom, isPad: true}, {k: ebiten.KeyI}} {
		if _, err := rebind("flip", c.k, c.b, c.isPad); err == nil {
			t.Fatalf("took %v / pad %v", c.k, c.b)
		}
	}
	if binds["back"].keys[0] != ebiten.KeyEscape || binds["ok"].pad[0] != ebiten.StandardGamepadButtonRightBottom {
		t.Fatal("essential control lost")
	}
	// rescan has only F5: taking it would leave rescan with nothing
	if _, err := rebind("info", ebiten.KeyF5, 0, false); err == nil || binds["rescan"].keys[0] != ebiten.KeyF5 || binds["info"].keys[0] != ebiten.KeyF6 {
		t.Fatalf("only control taken: %v", err)
	}
}
