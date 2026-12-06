package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/lucasmb/pufflauncher/internal/config"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

func TestCompleteDir(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "games"), 0o755)
	os.Mkdir(filepath.Join(d, "gamescube"), 0o755)
	os.WriteFile(filepath.Join(d, "gamesfile"), nil, 0o644)
	if got := completeDir(filepath.Join(d, "ga")); got != filepath.Join(d, "games") {
		t.Fatalf("common prefix: got %q", got)
	}
	if got := completeDir(filepath.Join(d, "gamesc")); got != filepath.Join(d, "gamescube")+string(filepath.Separator) {
		t.Fatalf("unique match: got %q", got)
	}
}

func TestMenuFolders(t *testing.T) {
	cfg, _, _ := config.Load(t.TempDir())
	a := &app{cfg: cfg}
	a.menu.page = 3 // Folders
	find := func(label string) row {
		for _, r := range a.menuRows() {
			if r.label == label {
				return r
			}
		}
		t.Fatalf("no row %q", label)
		return row{}
	}
	dir := t.TempDir()
	if err := find("+ Add folder…").commit(dir); err != nil { // first one is Game folders
		t.Fatal(err)
	}
	if len(cfg.GameDirs) != 1 || !a.menu.dirsChanged {
		t.Fatalf("add: %v %v", cfg.GameDirs, a.menu.dirsChanged)
	}
	if err := find("+ Add folder…").commit("/does/not/exist"); err == nil {
		t.Fatal("missing folder accepted")
	}
	find(dir).del()
	if len(cfg.GameDirs) != 0 {
		t.Fatalf("remove: %v", cfg.GameDirs)
	}
}

func TestMenuThemeSwitch(t *testing.T) {
	cfg, _, _ := config.Load(t.TempDir())
	src, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	a := &app{cfg: cfg, fontSrc: src, arts: map[string]*boxArt{}, scale: 1}
	a.applyTheme()
	a.menu.page = 1 // Appearance
	seen := map[string]bool{}
	for range theme.List(cfg.ThemeSearchDirs()) {
		for _, r := range a.menuRows() {
			if r.label == "Theme" {
				r.step(1)
			}
		}
		if a.th.Layout == "" || a.status != "" {
			t.Fatalf("theme %q: layout %q status %q", cfg.Theme, a.th.Layout, a.status)
		}
		seen[a.th.Layout] = true
	}
	if !seen[theme.Rows] || !seen[theme.Spines] || !seen[theme.Fronts] || cfg.Theme != "default" {
		t.Fatalf("cycled layouts %v, ended on %q", seen, cfg.Theme)
	}
}

func TestPickerArgs(t *testing.T) {
	has := func(names ...string) func(string) bool {
		return func(p string) bool {
			return slices.Contains(names, p)
		}
	}
	both := has("kdialog", "zenity")
	if got := pickerArgs("linux", "KDE", "t", both); got[0] != "kdialog" {
		t.Fatalf("KDE should prefer kdialog, got %v", got)
	}
	if got := pickerArgs("linux", "GNOME", "t", both); got[0] != "zenity" {
		t.Fatalf("GNOME should prefer zenity, got %v", got)
	}
	if got := pickerArgs("linux", "GNOME", "t", has("kdialog")); got[0] != "kdialog" {
		t.Fatalf("falls back to whatever is installed, got %v", got)
	}
	if got := pickerArgs("linux", "", "t", has()); got != nil {
		t.Fatalf("nothing installed should be nil, got %v", got)
	}
	if got := pickerArgs("darwin", "", "t", has()); got[0] != "osascript" {
		t.Fatalf("mac: %v", got)
	}
	if got := pickerArgs("windows", "", "t", has()); got[0] != "powershell" {
		t.Fatalf("windows: %v", got)
	}
}

func TestWrapNoRoom(t *testing.T) {
	if got := wrap("a long description", nil, 100, 0); got != nil {
		t.Fatalf("got %v", got)
	}
}

func TestCycle(t *testing.T) {
	opts := []string{"", "standalone", "snes9x"}
	if got := cycle(opts, "", 1); got != "standalone" {
		t.Fatal(got)
	}
	if got := cycle(opts, "snes9x", 1); got != "" {
		t.Fatal("should wrap to auto:", got)
	}
	if got := cycle(opts, "/typed/core.so", -1); got != "snes9x" {
		t.Fatal("unknown value restarts at auto:", got)
	}
	if coreName("/c/bsnes_libretro.so") != "bsnes" {
		t.Fatal(coreName("/c/bsnes_libretro.so"))
	}
}

func TestMenuPages(t *testing.T) {
	cfg, _, _ := config.Load(t.TempDir())
	a := &app{cfg: cfg, present: []string{library.SNES}}
	a.openMenu()
	var titles []string
	for _, r := range a.menuRows()[1:] {
		if r.value == "›" {
			titles = append(titles, r.label)
		}
	}
	if !slices.Contains(titles, "Media and scraping") || len(titles) != 5 {
		t.Fatalf("pages %v", titles)
	}
	open := func(title string) {
		for _, r := range a.menuRows() {
			if r.label == title {
				r.ok()
				return
			}
		}
		t.Fatalf("no page %q", title)
	}
	open("Emulators")
	rows := a.menuRows()
	if rows[a.menu.sel].header {
		t.Fatal("entered a page on a heading")
	}
	var run row
	for _, r := range rows {
		if r.label == "Run all games with" {
			run = r
		}
	}
	run.step(1)
	if cfg.Emulators[library.SNES] != library.Standalone {
		t.Fatalf("snes emulator %q", cfg.Emulators[library.SNES])
	}
	a.menu.game = &library.Game{ID: "zelda", Name: "Zelda", System: library.SNES} // a game selected: its own row, first
	for _, want := range []string{library.Standalone, ""} {
		r := a.menuRows()[1]
		if r.label != "Run this game with" {
			t.Fatalf("row %q", r.label)
		}
		r.step(map[bool]int{true: 1, false: -1}[want != ""])
		if v, set := cfg.GameEmulators["zelda"]; v != want || set != (want != "") {
			t.Fatalf("game emulator %q, want %q", v, want)
		}
	}
	page := a.menu.page
	a.menuBack()
	if a.menu.page != 0 || !a.menu.open || a.menuRows()[a.menu.sel].label != "Emulators" || page == 0 {
		t.Fatalf("back: page %d sel %d open %v", a.menu.page, a.menu.sel, a.menu.open)
	}
}

func TestStickDirs(t *testing.T) {
	if d := stickDirs(0.3, -0.2); d != [4]bool{} {
		t.Fatal("drift moved:", d)
	}
	if d := stickDirs(-0.9, 0.8); d != [4]bool{false, true, true, false} {
		t.Fatal(d)
	}
}

func TestFitLeft(t *testing.T) {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	f := &text.GoTextFace{Source: src, Size: 12}
	long := "/home/someone/ROMs/scummvm/sky.scummvm"
	w, _ := text.Measure("…scummvm/sky.scummvm", f, 0)
	if got := fitLeft(long, f, w); got != "…scummvm/sky.scummvm" {
		t.Fatalf("got %q", got)
	}
	if got := fitLeft("short", f, 1000); got != "short" {
		t.Fatalf("got %q", got)
	}
}

// Without a keyboard (Android) a settings row is edited in the host's text box: OK saves the
// trimmed text, Cancel keeps the old value.
func TestStartEditTextBox(t *testing.T) {
	defer func() { TextInput = nil }()
	for _, c := range []struct {
		ok   bool
		want string
	}{{true, "new"}, {false, "old"}} {
		got := make(chan struct{})
		TextInput = func(title, value string, secret bool) (string, bool, error) {
			defer close(got)
			if title != "Name" || value != "old" || !secret {
				t.Errorf("asked %q %q %v", title, value, secret)
			}
			return " new ", c.ok, nil
		}
		v := "old"
		a := &app{}
		a.mu.Lock()
		a.startEdit(row{label: "Name", edit: &v, secret: true}, v)
		picking := a.menu.picking
		a.mu.Unlock()
		<-got
		for a.mu.Lock(); a.menu.picking; a.mu.Lock() { // the box's goroutine saves under the lock, then clears it
			a.mu.Unlock()
			time.Sleep(time.Millisecond)
		}
		if !picking || v != c.want || a.menu.editing {
			t.Fatalf("ok %v: picking %v value %q editing %v", c.ok, picking, v, a.menu.editing)
		}
		a.mu.Unlock()
	}
}

// The touch bar's one Menu button opens the whole menu, rescan included, and closes it.
func TestTouchMenu(t *testing.T) {
	cfg, _, _ := config.Load(t.TempDir())
	a := &app{cfg: cfg, lib: &library.Library{}}
	bs := a.barButtons()
	if len(bs) != 2 || bs[0].label != "Back" || bs[1].label != "Menu" {
		t.Fatalf("bar: %+v", bs)
	}
	bs[1].do(a)
	if !a.menu.open || !slices.ContainsFunc(a.menuRows(), func(r row) bool { return r.label == "Rescan all systems" && r.ok != nil }) {
		t.Fatal("no full menu")
	}
	if a.barButtons()[1].do(a); a.menu.open {
		t.Fatal("Menu did not close it")
	}
}
