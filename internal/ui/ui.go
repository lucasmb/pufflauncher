// Package ui is the Ebitengine frontend: a searchable, themeable game shelf.
package ui

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"image"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/lucasmb/pufflauncher/internal/art"
	"github.com/lucasmb/pufflauncher/internal/config"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
	"github.com/lucasmb/pufflauncher/internal/scummvm"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

type app struct {
	cfg         *config.Config
	binOverride string // -scummvm flag; wins over cfg.ScummVM, never saved
	th          theme.Theme
	menu        menu
	quit        bool // set from the settings menu; Update ends the app

	mu       sync.Mutex // guards lib.Games and status; launches/scans run in goroutines
	lib      *library.Library
	status   string
	busy     atomic.Bool
	scraping atomic.Bool   // art downloads run alongside normal use
	playing  *library.Game // game being started/played; shows the launch screen

	query  string
	shown  []int // indexes into lib.Games after filtering
	sel    int   // index into shown
	scroll float64
	cols   int
	boxK   float64 // shelf box scale from fitShelf
	// carousel layout: see carousel.go
	carPos, carTarget float64
	carSlot           float64 // screen distance between the front box and the next, for dragging
	lastSpin          uint64  // tick of the last key spin, and how many in a row: holding speeds up
	spinRun           uint64
	// mouse
	wheelX, wheelY float64
	cursor         [2]int
	press          *press        // left button held down on the main view
	now            atomic.Uint64 // Update calls so far: the clock for art use
	artBytes       int           // GPU memory held by art (see artBudget)
	scale          float64
	w, h           int
	runes          []rune
	lastClk        time.Time
	lastIdx        int

	font, small *text.GoTextFace
	countFace   *text.GoTextFace       // the games total, sized by the theme
	titleFace   *text.GoTextFace       // the info pane's game name
	paneFace    *text.GoTextFace       // the info pane's text
	captionFace *text.GoTextFace       // the selected game's name under shelves
	fontSrc     *text.GoTextFaceSource // built-in font, used when a theme has none

	// theme rendering state
	arts            map[string]*boxArt
	infos           map[string]*gameInfo // side pane data, reloaded with art
	artCh           chan artResult
	artGen          int
	open            map[int]float64 // shown index -> how far its box is turned/lifted (0..1)
	rects           []hitRect
	canvas          *ebiten.Image // offscreen target when post effects are on
	fx              *ebiten.Shader
	bgImg, plankImg *ebiten.Image
	bgCur, bgPrev   *ebiten.Image // selected game's background art, and the one fading out
	bgFade          float64       // 0..1 progress of the cross-fade from bgPrev to bgCur
	// video preview: see preview.go
	focusID string // game selected since focusAt
	focusAt time.Time
	pv      *preview
	// the selected box turned over (flipT 0 front .. 1 back), and the launch animation
	flipID     string // game the flip state belongs to; it resets when the selection moves
	flipOn     bool
	flipT      float64
	flipAt     time.Time // when flipID was selected
	launchAt   time.Time
	launchFrom hitRect // where the box was on screen when its game was started
}

// Run opens the window and blocks until it is closed.
func Run(lib *library.Library, cfg *config.Config, binOverride string) error {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		return err
	}
	fx, err := ebiten.NewShader(postFXSrc)
	if err != nil {
		return fmt.Errorf("effects shader: %w", err)
	}
	a := &app{cfg: cfg, binOverride: binOverride, lib: lib, scale: 1, cols: 1, boxK: 1, lastIdx: -1,
		fontSrc: src, fx: fx, artCh: make(chan artResult, 64), arts: map[string]*boxArt{}}
	a.applyTheme()
	a.refilter()
	if len(lib.Games) == 0 {
		a.status = "No games yet: press Tab to open settings and add your game folders"
	}
	ebiten.SetFullscreen(cfg.Fullscreen)
	ebiten.SetWindowTitle("pufflauncher")
	if err := a.applyIcon(); err != nil {
		slog.Warn("window icon", "path", cfg.Icon, "err", err)
		a.status = "Window icon: " + err.Error()
	}
	ebiten.SetWindowSize(1280, 800)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetRunnableOnUnfocused(false) // no CPU/GPU use while ScummVM has focus
	return ebiten.RunGame(a)
}

func (a *app) Layout(ow, oh int) (int, int) {
	a.scale = ebiten.Monitor().DeviceScaleFactor()
	a.w, a.h = int(float64(ow)*a.scale), int(float64(oh)*a.scale)
	return a.w, a.h
}

func (a *app) px(v float64) float64 { return v * a.scale }

func (a *app) setStatus(s string) {
	a.mu.Lock()
	a.status = s
	a.mu.Unlock()
}

func (a *app) refilter() {
	a.shown = filter(a.lib.Games, a.query)
	a.sel = min(a.sel, max(len(a.shown)-1, 0))
	clear(a.open) // indexes changed
	a.snapCarousel()
}

// applyTheme loads cfg.Theme with its font and images. Errors fall back to the
// default theme and show in the status line. Caller holds a.mu (or is Run).
func (a *app) applyTheme() {
	th, err := theme.Load(a.cfg.Theme, a.cfg.ThemeSearchDirs())
	if err != nil {
		slog.Warn("theme", "name", a.cfg.Theme, "err", err)
		a.status = err.Error()
	}
	src := a.fontSrc
	if p := th.Asset(th.Font); p != "" {
		if b, ferr := os.ReadFile(p); ferr != nil {
			a.status = "theme font: " + ferr.Error()
		} else if s, ferr := text.NewGoTextFaceSource(bytes.NewReader(b)); ferr != nil {
			a.status = "theme font: " + ferr.Error()
		} else {
			src = s
		}
	}
	a.th = th
	a.font = &text.GoTextFace{Source: src, Size: a.px(th.FontSize)}
	a.small = &text.GoTextFace{Source: src, Size: a.px(th.SmallSize)}
	a.countFace = &text.GoTextFace{Source: src}
	a.titleFace = &text.GoTextFace{Source: src}
	a.paneFace = &text.GoTextFace{Source: src}
	a.captionFace = &text.GoTextFace{Source: src}
	for _, img := range []*ebiten.Image{a.bgImg, a.plankImg} {
		if img != nil {
			img.Deallocate()
		}
	}
	a.bgImg, a.plankImg = a.themeImage(th.Back.Image), a.themeImage(th.Shelf.Plank)
	a.resetArt()
	a.scroll = 0
	a.flipID = "" // a new theme may not flip: start front side up
	a.snapCarousel()
}

func (a *app) themeImage(p string) *ebiten.Image {
	if p = a.th.Asset(p); p == "" {
		return nil
	}
	img, err := art.Decode(p, 2160)
	if err != nil {
		a.status = "theme image: " + err.Error()
		return nil
	}
	return ebiten.NewImageFromImage(img)
}

func (a *app) Update() error {
	if a.quit {
		return ebiten.Termination
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.drainArt()
	a.animate()
	a.updatePreview()
	if a.now.Add(1)%120 == 0 { // PUFFLAUNCHER_LOG=debug: watch speed and memory on big libraries
		slog.Debug("perf", "tps", int(ebiten.ActualTPS()), "fps", int(ebiten.ActualFPS()), "art", len(a.arts), "artMB", a.artBytes>>20)
	}
	if a.busy.Load() {
		return nil // a game is starting or running; ignore input
	}
	if a.menu.open {
		a.updateMenu()
		return nil
	}
	in := readNav()
	if in.menu {
		a.openMenu()
		return nil
	}

	// Search: typing filters immediately.
	a.runes = ebiten.AppendInputChars(a.runes[:0])
	changed := false
	if len(a.runes) > 0 {
		a.query += string(a.runes)
		changed = true
	}
	if held(ebiten.KeyBackspace) && a.query != "" {
		r := []rune(a.query)
		a.query = string(r[:len(r)-1])
		changed = true
	}
	if in.back && a.query != "" {
		a.query = ""
		changed = true
	}
	if changed {
		a.sel, a.scroll = 0, 0
		a.refilter()
	}

	n := len(a.shown)
	old := a.sel
	switch {
	case a.carousel():
		a.updateCarousel(in)
	case in.right:
		a.sel = move(a.sel, n, a.cols, 1, 0)
	case in.left:
		a.sel = move(a.sel, n, a.cols, -1, 0)
	case in.down:
		a.sel = move(a.sel, n, a.cols, 0, 1)
	case in.up:
		a.sel = move(a.sel, n, a.cols, 0, -1)
	case in.pgDn:
		a.sel = min(a.sel+a.cols*a.visibleRows(), max(n-1, 0))
	case in.pgUp:
		a.sel = max(a.sel-a.cols*a.visibleRows(), 0)
	case in.home:
		a.sel = 0
	case in.end:
		a.sel = max(n-1, 0)
	}
	if a.sel != old {
		a.ensureVisible()
	}

	a.updateMouse()
	if in.ok {
		a.launch()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF2) || padPressed(ebiten.StandardGamepadButtonRightTop) {
		a.openMedia("manual")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF3) || padPressed(ebiten.StandardGamepadButtonCenterLeft) {
		a.openMedia("video")
	}
	if (inpututil.IsKeyJustPressed(ebiten.KeyF4) || padPressed(ebiten.StandardGamepadButtonRightLeft)) && a.th.Box.Flip && n > 0 {
		a.flipOn = !a.flipOn
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonMiddle) && a.th.Box.Flip {
		if r := a.hit(ebiten.CursorPosition()); r != nil && r.i == a.sel {
			a.flipOn = !a.flipOn
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF5) {
		a.rescan()
	}
	return nil
}

// launch starts the selected game in the background. Caller holds a.mu.
func (a *app) launch() {
	if len(a.shown) == 0 {
		return
	}
	o, err := launchOpts(a.cfg)
	if err != nil {
		a.status = err.Error() + " (set it in settings: Tab)"
		return
	}
	bin, err := a.bin()
	if err != nil && o.Core == "" { // RetroArch needs scummvm only to detect games in archives
		a.status = err.Error() + " (set it in settings: Tab)"
		return
	}
	if !a.busy.CompareAndSwap(false, true) {
		return
	}
	idx := a.shown[a.sel]
	g := a.lib.Games[idx] // copy: Command fills GameID/Name, written back when done
	a.launchAt, a.launchFrom = time.Now(), hitRect{}
	for _, r := range a.rects {
		if r.i == a.sel {
			a.launchFrom = r
			break
		}
	}
	animEnd := a.launchAt
	if a.th.Box.Launch != "none" {
		animEnd = animEnd.Add(time.Duration(a.th.Box.LaunchTime * float64(time.Second)))
	}
	a.status = "Starting " + g.Name + "…"
	var extra []string
	if a.cfg.PlayFullscreen {
		if !ebiten.IsFullscreen() {
			a.launchFrom = hitRect{} // the window is about to change size: the box's old place means nothing
		}
		// Couch mode: go fullscreen first, so the switch to fullscreen ScummVM and the
		// return after quitting both land on a fullscreen screen with no desktop in between.
		ebiten.SetFullscreen(true)
		extra = []string{"--fullscreen"}
	}
	shown := g
	a.playing = &shown
	go func() {
		defer a.busy.Store(false)
		o.Extra, o.Progress = extra, func(n string) { a.setStatus("Preparing " + n) }
		cmd, cleanup, err := a.lib.Command(bin, &g, o)
		if err == nil {
			time.Sleep(time.Until(animEnd)) // let the box animation finish before the game window covers it
			a.setStatus("Playing " + g.Name)
			slog.Info("launch", "game", g.Name, "cmd", cmd.Args)
			start := time.Now()
			err = cmd.Run()
			cleanup()
			slog.Info("game exited", "game", g.Name, "played", time.Since(start).Round(time.Second), "err", err)
		} else {
			slog.Error("launch failed", "game", g.Name, "err", err)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.playing = nil
		if idx < len(a.lib.Games) && a.lib.Games[idx].ID == g.ID {
			a.lib.Games[idx] = g
		}
		if serr := a.lib.Save(); err == nil {
			err = serr
		}
		a.status = ""
		if err != nil {
			a.status = "Error: " + err.Error()
		}
	}()
}

// scrapeArt downloads missing art, manuals, videos and info in the background, with
// the providers chosen in settings; boxes and the side pane update as media arrives.
// Caller holds a.mu.
func (a *app) scrapeArt() {
	providers := scrape.Providers(a.cfg.Scrapers, a.lib.CacheDir)
	if len(providers) == 0 {
		a.status = "Can't scrape with " + a.cfg.Scrapers.Use + ": " + scrape.NotReady(a.cfg.Scrapers, a.cfg.Scrapers.Use)
		return
	}
	if !a.scraping.CompareAndSwap(false, true) {
		return
	}
	games := append([]library.Game(nil), a.lib.Games...)
	artDirs := append([]string(nil), a.cfg.AssetDirs...)
	want := scrape.Want(a.cfg.Scrapers)
	a.status = "Looking for media…"
	slog.Info("scrape started", "providers", a.cfg.Scrapers.Order, "use", a.cfg.Scrapers.Use, "want", want)
	go func() {
		defer a.scraping.Store(false)
		var lastErr error
		found := scrape.Missing(context.Background(), games, artDirs, a.lib.CacheDir, providers, want,
			func(done, total int, g library.Game, err error) {
				a.mu.Lock()
				defer a.mu.Unlock()
				if err != nil {
					lastErr = err
				}
				a.status = fmt.Sprintf("Media %d/%d: %s", done, total, g.Name)
				key := library.ArtKey(g.Name)
				for _, o := range a.lib.Games { // reload art and info for every version of this game
					if library.ArtKey(o.Name) == key {
						a.dropArt(o.ID) // frees its images; they reload with the new media
						delete(a.infos, o.ID)
					}
				}
			})
		slog.Info("scrape done", "found", found)
		a.setStatus(fmt.Sprintf("Scrape: found media for %d games", found))
		if lastErr != nil {
			a.setStatus(fmt.Sprintf("Scrape: found media for %d games (last error: %v)", found, lastErr))
		}
	}()
}

// rescan runs Library.Scan on a copy so the UI keeps drawing. Caller holds a.mu.
func (a *app) rescan() {
	o, err := launchOpts(a.cfg)
	if err != nil {
		a.status = err.Error() + " (set it in settings: Tab)"
		return
	}
	bin, err := a.bin()
	if err != nil && o.Core == "" { // RetroArch needs scummvm only to detect games in archives
		a.status = err.Error() + " (set it in settings: Tab)"
		return
	}
	if !a.busy.CompareAndSwap(false, true) {
		return
	}
	roots := append([]string(nil), a.cfg.GameDirs...)
	tmp := *a.lib
	tmp.Games = append([]library.Game(nil), a.lib.Games...)
	a.status = "Scanning…"
	go func() {
		defer a.busy.Store(false)
		err := tmp.Scan(bin, roots)
		if err == nil {
			err = tmp.Save()
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if err != nil {
			slog.Error("scan failed", "err", err)
			a.status = "Scan failed: " + err.Error()
			return
		}
		slog.Info("scan", "games", len(tmp.Games), "dirs", roots)
		a.lib.Games = tmp.Games
		a.refilter()
		a.status = fmt.Sprintf("Found %d games", len(a.lib.Games))
	}()
}

// launchOpts finds RetroArch and its ScummVM core when settings choose them.
func launchOpts(c *config.Config) (o library.LaunchOpts, err error) {
	if c.Runner == "retroarch" {
		o.RetroArch, o.Core, err = scummvm.FindRetroArch(c.RetroArch, c.RetroArchCore)
	}
	return o, err
}

func (a *app) bin() (string, error) { return scummvm.Find(cmp.Or(a.binOverride, a.cfg.ScummVM)) }

func rect(x0, y0, x1, y1 float64) image.Rectangle {
	return image.Rect(int(x0), int(y0), int(x1), int(y1))
}

func measure(s string, f text.Face) (w, h float64) { return text.Measure(s, f, 0) }

// dim returns c with alpha a (premultiplied, as ebiten expects).
func dim(c theme.Color, a uint8) theme.Color {
	k := float64(a) / 255
	return theme.Color{R: uint8(float64(c.R) * k), G: uint8(float64(c.G) * k), B: uint8(float64(c.B) * k), A: a}
}

func sourceLabel(g library.Game) string {
	switch g.Source {
	case library.FromTarget:
		return "ScummVM"
	case library.FromArchive:
		return strings.ToUpper(strings.TrimPrefix(extOf(g.Path), "."))
	}
	return "Folder"
}

func extOf(p string) string {
	if i := strings.LastIndexByte(p, '.'); i >= 0 {
		return p[i:]
	}
	return ""
}

func (a *app) drawText(dst *ebiten.Image, s string, f *text.GoTextFace, x, y float64, c interface{ RGBA() (r, g, b, a uint32) }) {
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(c)
	text.Draw(dst, s, f, op)
}

// wrap splits s into at most maxLines lines no wider than w, ending in "…" if cut.
func wrap(s string, f text.Face, w float64, maxLines int) []string {
	if maxLines <= 0 {
		return nil
	}
	var lines []string
	cur := ""
	fits := func(t string) bool { tw, _ := text.Measure(t, f, 0); return tw <= w }
	for _, word := range strings.Fields(s) {
		next := strings.TrimSpace(cur + " " + word)
		if fits(next) || cur == "" {
			cur = next
			continue
		}
		lines = append(lines, cur)
		cur = word
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] += "…"
	}
	for i, l := range lines { // a single long word can still overflow
		for !fits(l) && len([]rune(l)) > 1 {
			r := []rune(strings.TrimSuffix(l, "…"))
			l = string(r[:len(r)-1]) + "…"
		}
		lines[i] = l
	}
	return lines
}
