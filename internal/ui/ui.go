// Package ui is the Ebitengine frontend: a searchable, themeable game shelf.
package ui

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"image"
	"log/slog"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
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
	thBase      theme.Theme // th before the user's text size, see scaleText
	menu        menu
	quit        bool // set from the settings menu; Update ends the app

	mu       sync.Mutex // guards lib.Games and status; launches/scans run in goroutines
	lib      *library.Library
	status   string
	busy     atomic.Bool
	scraping atomic.Bool   // art downloads run alongside normal use
	playing  *library.Game // game being started/played; shows the launch screen

	system  string   // system (folder name) chosen; "" shows the systems page
	present []string // systems listed on the systems page, see refreshPresent
	group   string   // folder of system being browsed (snes/homebrew); "" = its main library
	opened  bool     // a library is open; false shows the pick page (systems, or system's groups)
	sysSel  int      // selected row on the pick page
	detail  bool     // the info pane fills the window (item view)
	// paneScroll is how many lines of the pane's text are scrolled away, up to paneMax (set as
	// it is drawn: the most any column overflows, paneOver holding each column's).
	paneScroll, paneMax int
	paneOver            []int
	// paneTouched: the pane was scrolled by hand since the game got focus, so it stops drifting
	// by itself; paneAuto is how many lines it had drifted, last drawn.
	paneTouched bool
	paneAuto    int
	selID       string    // the selected game, by ID (a refilter shifts indexes), since selAt: long
	selAt       time.Time // titles and the pane's text scroll after a moment on it (see marquee)

	aspect    string  // window shape the theme was loaded for, see theme.Nearest
	sort      string  // sorts entry, kept in cfg.Sort (see setSort)
	drawer    bool    // the theme's drawer pane is open (or opening), see theme.Pane.Drawer
	drawerT   float64 // 0..1 how far it has slid in
	sysN      int     // entries on the systems page, as last counted (picks walks every game: not per frame)
	query     string
	searching bool           // the search field is open (see searchOpen)
	shown     []int          // indexes into lib.Games after filtering, then into folders past its end (gameAt)
	folders   []library.Game // the open console library's subfolders, see refilter
	sel       int            // index into shown
	scroll    float64        // where the view is headed, in pixels from the top; see scrollY
	scrollY   float64        // where it is drawn: eases after scroll, so moving a row slides the shelves
	cols      int
	boxK      float64        // shelf box scale from fitShelf
	thName    string         // theme loaded, see themeName
	folderN   map[string]int // games per folder of the open system, see folderCount
	// carousel layout: see carousel.go
	carPos, carTarget float64
	sysPos            float64 // the systems page's ring, easing towards sysSel
	carSlot           float64 // screen distance between the front box and the next, for dragging
	lastSpin          uint64  // tick of the last key spin, and how many in a row: holding speeds up
	spinRun           uint64
	// mouse
	wheelX, wheelY float64
	cursor         [2]int
	hoverAt        time.Time     // when the mouse last moved over the shelves: a parked cursor stops hovering
	press          *press        // left button held down on the main view
	now            atomic.Uint64 // Update calls so far: the clock for art use
	artBytes       int           // GPU memory held by art (see artBudget)
	hud            hud           // DevHUD's figures
	keys           []string      // the sort group of each shown entry (see sortKey)
	slotOf         []int         // each shown entry's place on the shelves, counting a divider before every sort group (see slot)
	tall           bool          // landscape shelf with Japanese releases: rows leave room for their portrait boxes (see boxTall)
	keyShown       string        // the selection's group, as last drawn
	keyAt          time.Time     // when the selection moved into another group: its name pops up
	scale          float64
	touchK         float64   // how much MinHeight shrank the layout: touch targets grow back by it
	idleAt         time.Time // the last input, or a game's end: the screensaver starts idleTime after it
	idleTick       time.Time // the last Update: a long gap since is the app coming back from the background
	idleMouse      [2]int
	saver          bool // the screensaver is up (or looking for videos)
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
	infos           map[string]*gameInfo      // side pane data, reloaded with art
	saveFiles       func() []library.SaveFile // RetroArch's saves, listed the first time they are asked for; renewed with infos
	infoLoading     bool                      // loadInfos is reading the open system's info
	artCh           chan artResult
	ahead           bool                   // artFor is preloading: see artLoads
	extrasWant      atomic.Pointer[string] // the game loadExtras was last asked for: older asks are skipped
	artGen          int
	open            map[int]float64    // shown index -> how far its box is turned/lifted (0..1)
	openAsp         map[int][2]float64 // shown index of an open box -> its cover's width/height {drawn, target}, see coverAspect
	rects           []hitRect
	canvas          *ebiten.Image // offscreen target when post effects are on
	fx              *ebiten.Shader
	bgImg, plankImg *ebiten.Image
	paneImg         *ebiten.Image // the theme's [pane] image
	wood            *ebiten.Image // generated plank texture, and what it was drawn for (see woodImg)
	woodFor         woodKey
	lampImg         *ebiten.Image // see lamp
	wall            *ebiten.Image // the shelf wall with its lamp light, drawn once per size (see drawBackground)
	wallFor         [4]float64
	decorImgs       []*ebiten.Image          // the theme's shelf decorations, nil where a shelf is bare
	sysImgs         map[string]*ebiten.Image // systems page pictures by system; nil = theme has none
	sounds          map[string]*audio.Player // UI blips, see sound.go
	lastSel         selState                 // selection last frame, so moves play a blip
	lastStatus      string                   // status message on screen, and since when (see statusLine)
	statusAt        time.Time
	bgCur, bgPrev   *ebiten.Image // selected game's background art, and the one fading out
	bgFade          float64       // 0..1 progress of the cross-fade from bgPrev to bgCur
	// video preview: see preview.go
	focusID              string // game selected since focusAt
	focusAt              time.Time
	pv                   *preview
	pvPaused             bool       // the preview on screen is paused; a new selection plays again
	gal                  *gallery   // the media viewer, when open: see gallery.go
	ask                  *resumeAsk // continue from a save or start over, before a game starts: see resume.go
	artRect              [4]float64 // the pane's art frame (x, y, w, h) as last drawn; a click there opens the viewer
	searchRect, sortRect [4]float64 // the header's search button and sort pill as last drawn, for clicks
	// the selected box turned over (flipT 0 front .. 1 back), and the launch animation
	flipID     string // game the flip state belongs to; it resets when the selection moves
	flipOn     bool
	flipT      float64
	flipAt     time.Time // when flipID was selected
	launchAt   time.Time
	launchFrom hitRect       // where the box was on screen when its game was started
	pixBuf     *ebiten.Image // scratch for the "pixel" launch, kept between frames
}

// Run opens the window and blocks until it is closed.
func Run(lib *library.Library, cfg *config.Config, binOverride string) error {
	g, err := New(lib, cfg, binOverride)
	if err != nil {
		return err
	}
	return ebiten.RunGame(g)
}

// New builds the game without running it (mobile hands it to ebiten's mobile.SetGame).
func New(lib *library.Library, cfg *config.Config, binOverride string) (ebiten.Game, error) {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		return nil, err
	}
	fx, err := ebiten.NewShader(postFXSrc)
	if err != nil {
		return nil, fmt.Errorf("effects shader: %w", err)
	}
	a := &app{cfg: cfg, binOverride: binOverride, lib: lib, scale: 1, cols: 1, boxK: 1, lastIdx: -1,
		fontSrc: src, fx: fx, artCh: make(chan artResult, 64), arts: map[string]*boxArt{}}
	loadPadMappings(filepath.Dir(cfg.Path()))
	if err := applyControls(cfg.Controls); err != nil {
		slog.Warn("controls", "err", err)
		a.status = err.Error()
	}
	setLanguage(cfg.Language, filepath.Dir(cfg.Path()))
	if slices.Contains(sorts, cfg.Sort) {
		a.sort = cfg.Sort
	}
	a.aspect = theme.Nearest(1280, 800) // the window size set below
	a.applyTheme()
	a.refreshPresent()
	a.refilter()
	a.migrateMedia()
	if len(lib.Games) == 0 {
		a.status = trf("No games yet: press %s to open settings and add your game folders", hint("menu"))
		if TouchBar {
			a.status = tr("No games yet: tap Menu to add your game folders")
		}
	}
	if len(lib.Games) == 0 && len(cfg.GameDirs) == 0 { // nothing set up yet: open on the Get started page
		a.openMenu()
		a.menu.page = 1
		a.menu.sel = firstRow(a.menuRows())
	}
	ebiten.SetFullscreen(cfg.Fullscreen)
	ebiten.SetWindowTitle("pufflauncher")
	if err := a.applyIcon(); err != nil {
		slog.Warn("window icon", "path", cfg.Icon, "err", err)
		a.status = trf("Window icon: %s", err)
	}
	ebiten.SetWindowSize(1280, 800)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetRunnableOnUnfocused(false) // no CPU/GPU use while ScummVM has focus
	return a, nil
}

// RenderScale draws at this fraction of the screen's pixels, which ebiten then stretches to
// fit: for GPUs too slow to fill every pixel of a dense screen each frame. Set it before New.
var RenderScale = 1.0

// MinHeight, when set, lays out as if the window were at least this tall, shrinking text,
// panes and boxes on short screens (a landscape phone is about 400 tall). Set it before New.
var MinHeight float64

func (a *app) Layout(ow, oh int) (int, int) {
	dsf := ebiten.Monitor().DeviceScaleFactor()
	a.scale, a.touchK = dsf, 1
	if MinHeight > 0 && float64(oh) < MinHeight {
		a.scale = dsf * float64(oh) / MinHeight
		a.touchK = MinHeight / float64(oh)
	}
	a.scale *= RenderScale
	a.w, a.h = int(float64(ow)*a.scale), int(float64(oh)*a.scale)
	return a.w, a.h
}

func (a *app) px(v float64) float64 { return v * a.scale }

// statusTime is how long a message stays in the status line before the key help returns.
const statusTime = 6 * time.Second

// statusLine is the status message, or help once the message has been up for statusTime and
// no scan, download or game is running. Caller holds a.mu.
func (a *app) statusLine(help string) string {
	if a.status != a.lastStatus {
		a.lastStatus, a.statusAt = a.status, time.Now()
	}
	if a.status == "" || (time.Since(a.statusAt) > statusTime && !a.busy.Load() && !a.scraping.Load()) {
		return help
	}
	return a.status
}

func (a *app) setStatus(s string) {
	a.mu.Lock()
	a.status = s
	a.mu.Unlock()
}

// gameAt is entry gi of a.shown: a game, or past the end of lib.Games, a folder entry.
func (a *app) gameAt(gi int) library.Game {
	if gi < len(a.lib.Games) {
		return a.lib.Games[gi]
	}
	if k := gi - len(a.lib.Games); k < len(a.folders) {
		return a.folders[k]
	}
	return library.Game{} // shortcut: only between a library change and its refilter
}

func (a *app) refilter() {
	a.loadInfos() // every game's scraped title, and what sorting by year, rating or genre needs
	info := func(g library.Game) scrape.Info {
		if gi := a.infos[g.ID]; gi != nil {
			return gi.info
		}
		return scrape.Info{} // still loading: sorted last for now
	}
	by := a.sort
	if a.cfg != nil && a.cfg.SortReverse {
		by = "-" + by
	}
	a.shown = filter(a.lib.Games, a.query, a.system, a.group, by, info)
	a.folders = nil
	if a.group == "" && !flat(a.system) { // a console's subfolders come first, as entries
		a.folders = folders(a.lib.Games, a.system)
		var fs []int
		for k, f := range a.folders {
			if matches(f.Name, a.query) {
				fs = append(fs, len(a.lib.Games)+k)
			}
		}
		a.shown = append(fs, a.shown...)
	}
	now := time.Now()
	a.keys, a.slotOf = a.keys[:0], a.slotOf[:0]
	for i, gi := range a.shown {
		g := a.gameAt(gi)
		a.keys = append(a.keys, sortKey(g, info(g), a.sort, now))
		p := i
		if i > 0 {
			p = a.slotOf[i-1] + 1
		}
		if i == 0 || a.keys[i] != a.keys[i-1] {
			p++ // the group's divider
		}
		a.slotOf = append(a.slotOf, p)
	}
	a.tall = library.BoxShape(a.system) == "landscape" && slices.ContainsFunc(a.lib.Games, func(g library.Game) bool {
		return g.Sys() == a.system && japanese(g)
	})
	a.keyShown = "" // a new list: no pop-up until the selection moves
	a.sel = min(a.sel, max(len(a.shown)-1, 0))
	clear(a.open) // indexes changed
	clear(a.folderN)
	a.snapCarousel()
}

// setSort orders the library by s (one of sorts), kept for next time. Caller holds a.mu.
func (a *app) setSort(s string) {
	a.sort, a.cfg.Sort = s, s
	a.reorder()
	a.status = trf("Sorted by %s", a.sortLabel())
}

// sortLabel names the library's order and its way round: "year released, newest first".
func (a *app) sortLabel() string {
	return tr(sortNames[a.sort]) + ", " + tr(sortWays[a.sort][boolInt(a.cfg != nil && a.cfg.SortReverse)])
}

// reorder refilters after a sort or favorite change, keeping the same game selected.
func (a *app) reorder() {
	id := ""
	if len(a.shown) > 0 {
		id = a.gameAt(a.shown[a.sel]).ID
	}
	a.refilter()
	for i, gi := range a.shown {
		if a.gameAt(gi).ID == id {
			a.sel = i
		}
	}
	a.snapCarousel()
	a.ensureVisible()
}

// applyTheme loads cfg.Theme with its font and images. Errors fall back to the
// default theme and show in the status line. Caller holds a.mu (or is Run).
func (a *app) applyTheme() {
	a.thName = a.themeName()
	th, err := theme.Load(a.thName, a.cfg.ThemeSearchDirs(), a.aspect)
	if err != nil {
		slog.Warn("theme", "name", a.thName, "err", err)
		a.status = err.Error()
	}
	src := a.fontSrc
	if th.Font != "" {
		if b, ferr := th.ReadFile(th.Font); ferr != nil {
			a.status = trf("theme font: %s", ferr)
		} else if s, ferr := text.NewGoTextFaceSource(bytes.NewReader(b)); ferr != nil {
			a.status = trf("theme font: %s", ferr)
		} else {
			src = s
		}
	}
	if art := a.cfg.GameArt[a.thName]; th.Layout == theme.Carousel && slices.Contains(theme.RingArts, art) {
		th.Ring.Art = art // the user's pick in settings (Game art)
	}
	if a.cfg.NoLaunchAnim {
		th.Box.Launch = "none" // still covers the library with the game's box while it starts
	}
	a.th, a.thBase = th, th
	a.scaleText()
	th = a.th
	a.font = &text.GoTextFace{Source: src, Size: a.px(th.FontSize)}
	a.small = &text.GoTextFace{Source: src, Size: a.px(th.SmallSize)}
	a.countFace = &text.GoTextFace{Source: src}
	a.titleFace = &text.GoTextFace{Source: src}
	a.paneFace = &text.GoTextFace{Source: src}
	a.captionFace = &text.GoTextFace{Source: src}
	for _, img := range []*ebiten.Image{a.bgImg, a.plankImg, a.paneImg} {
		if img != nil {
			img.Deallocate()
		}
	}
	for _, img := range append(slices.Collect(maps.Values(a.sysImgs)), a.decorImgs...) {
		if img != nil {
			img.Deallocate()
		}
	}
	a.decorImgs = nil
	for _, p := range th.Shelf.Decor {
		a.decorImgs = append(a.decorImgs, a.themeImage(p))
	}
	a.sysImgs = nil
	a.bgImg, a.plankImg, a.paneImg = a.themeImage(th.Back.Image), a.themeImage(th.Shelf.Plank), a.themeImage(th.Pane.Image)
	a.resetArt()
	a.scroll, a.scrollY = 0, 0
	a.wallFor = [4]float64{} // repaint the wall in the new theme's colours
	a.flipID = ""            // a new theme may not flip: start front side up
	a.sortPresent()          // a theme may rename systems
	a.snapCarousel()
}

func (a *app) themeImage(p string) *ebiten.Image {
	if p == "" {
		return nil
	}
	b, err := a.th.ReadFile(p)
	if err != nil {
		a.status = trf("theme image %s: %s", p, err)
		return nil
	}
	img, err := art.DecodeReader(bytes.NewReader(b), 2160)
	if err != nil {
		a.status = trf("theme image: %s", err)
		return nil
	}
	return ebiten.NewImageFromImage(img)
}

func (a *app) Update() error {
	if a.quit {
		return ebiten.Termination
	}
	if pressed("fullscreen") {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.moveSound()
	defer a.trackSel()
	pollTouch(int(a.px(12 * max(a.touchK, 1))))
	a.watchPads()
	if r := theme.Nearest(a.w, a.h); r != a.aspect && a.w > 0 {
		a.aspect = r
		if a.th.Varies {
			a.applyTheme()
		}
	}
	a.drainArt()
	a.animate()
	a.updatePreview()
	if a.now.Add(1)%120 == 0 { // PUFFLAUNCHER_LOG=debug: watch speed and memory on big libraries
		slog.Debug("perf", "tps", int(ebiten.ActualTPS()), "fps", int(ebiten.ActualFPS()), "art", len(a.arts), "artMB", a.artBytes>>20)
	}
	a.idle()
	if a.busy.Load() {
		return nil // a game is starting or running; ignore input
	}
	if a.updateBar() {
		return nil
	}
	if a.now.Load()%60 == 0 { // about once a second
		a.syncLib()
	}
	if a.ask != nil {
		a.updateAsk(readNav())
		return nil
	}
	if a.menu.open {
		a.updateMenu()
		return nil
	}
	in := readNav()
	if a.gal != nil {
		a.updateGallery(in)
		return nil
	}
	if in.menu {
		a.openMenu()
		return nil
	}
	if pressed("rescan") {
		a.rescan("")
	}
	if !a.opened {
		a.updateSystems(in)
		return nil
	}
	if cx, cy := cursorPos(); leftJustPressed() && !a.detail && !a.inPane(cx, cy) { // the header's search button and sort pill (an open drawer covers them)
		switch {
		case inRect(a.searchRect, cx, cy):
			a.openSearch()
			return nil
		case inRect(a.sortRect, cx, cy):
			a.cfg.SortReverse = !a.cfg.SortReverse
			a.setSort(a.sort)
			if err := a.cfg.Save(); err != nil {
				a.status = trf("Could not save settings: %s", err)
			}
			return nil
		}
	}
	_, _, _, _, hasPane := a.paneRect()
	if cx, cy := cursorPos(); pressed("media") || hasPane && leftJustPressed() && inRect(a.artRect, cx, cy) {
		a.openGallery()
		return nil
	}
	if pressed("info") ||
		(hasPane && leftJustPressed() && a.inPane(cursorPos())) {
		a.detail, a.paneScroll = !a.detail && len(a.shown) > 0, 0
		return nil
	}
	if a.detail && (in.up || in.down) { // the item view scrolls its text; left/right change game
		a.scrollPane(b2i(in.down) - b2i(in.up))
		in.up, in.down = false, false
	}
	if in.back && a.detail {
		a.detail = false
		return nil
	}
	if in.back && a.drawer {
		a.drawer = false
		return nil
	}
	if in.back && a.query == "" && !a.searching {
		a.leaveLibrary()
		return nil
	}
	if d := b2i(pressed("nextsys")) - b2i(pressed("prevsys")); d != 0 {
		a.switchSystem(d)
		return nil
	}
	if pressed("sort") {
		a.setSort(cycle(sorts, a.sort, 1))
		if err := a.cfg.Save(); err != nil {
			a.status = trf("Could not save settings: %s", err)
		}
	}
	if fav, rate := pressed("favorite"), pressed("rate"); fav || rate {
		a.syncLib()                                                // first, so the save can't undo a terminal scan
		if len(a.shown) > 0 && a.shown[a.sel] < len(a.lib.Games) { // folders can't be favorites or rated
			g := &a.lib.Games[a.shown[a.sel]]
			if fav {
				g.Favorite = !g.Favorite
				a.status = trf(map[bool]string{true: n("Added to favorites: %s"), false: n("Removed from favorites: %s")}[g.Favorite], g.Name)
			} else {
				g.Stars = nextRating(g.Stars)
				a.status = trf("Your rating for %s: %g / 5 stars", g.Name, g.Stars)
				if g.Stars == 0 {
					a.status = trf("Your rating for %s: not rated", g.Name)
				}
			}
			a.reorder()
			if err := a.lib.Save(); err != nil {
				a.status = trf("Could not save the library: %s", err)
			}
		}
	}

	// Search: typing filters immediately.
	a.runes = ebiten.AppendInputChars(a.runes[:0])
	changed := false
	if len(a.runes) > 0 {
		a.query += string(a.runes)
		a.searching, changed = true, true // stays open when the search is deleted again
	}
	if held(ebiten.KeyBackspace) && a.query != "" {
		r := []rune(a.query)
		a.query = string(r[:len(r)-1])
		changed = true
	}
	if in.back && (a.query != "" || a.searching) { // clears the search and closes its field
		a.query, a.searching = "", false
		changed = true
	}
	if changed {
		a.sel, a.scroll, a.scrollY = 0, 0, 0 // another list: no slide from the old one
		a.refilter()
	}

	n := len(a.shown)
	old := a.sel
	switch {
	case a.carousel():
		a.updateCarousel(in)
	case in.right:
		a.sel = a.moveSel(1, 0)
	case in.left:
		a.sel = a.moveSel(-1, 0)
	case in.down:
		a.sel = a.moveSel(0, 1)
	case in.up:
		a.sel = a.moveSel(0, -1)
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
		a.paneScroll = 0
	}

	if a.detail { // the item view covers the boxes, so clicks would hit hidden ones
		_, y := a.wheelSteps()
		a.scrollPane(y)
	} else {
		a.updateMouse()
	}
	if in.ok {
		a.pick()
	}
	if pressed("manual") {
		a.openMedia("manual")
	}
	if pressed("video") {
		a.openMedia("video")
	}
	if pressed("pause") && a.pv != nil {
		a.pvPaused = !a.pvPaused
		a.pv.pause(a.pvPaused)
	}
	if pressed("flip") && a.th.Box.Flip && n > 0 && !isFolder(a.gameAt(a.shown[a.sel])) {
		a.flipOn = !a.flipOn
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonMiddle) && a.th.Box.Flip && n > 0 && !isFolder(a.gameAt(a.shown[a.sel])) {
		if r := a.hit(cursorPos()); r != nil && r.i == a.sel {
			a.flipOn = !a.flipOn
		}
	}
	return nil
}

// launch starts the selected game in the background. Caller holds a.mu.
// pick is Enter on the selected game: with a drawer theme the first one opens the drawer and
// the next plays it; else it plays (or opens a folder) at once. Caller holds a.mu.
func (a *app) pick() {
	if a.th.Pane.Drawer && !a.drawer && len(a.shown) > 0 && !isFolder(a.gameAt(a.shown[a.sel])) {
		a.drawer = true
		return
	}
	a.launch()
}

func (a *app) launch() {
	if len(a.shown) == 0 {
		return
	}
	if f := a.gameAt(a.shown[a.sel]); isFolder(f) {
		a.openGroup(f.Group)
		return
	}
	g := a.lib.Games[a.shown[a.sel]] // copy: Command fills GameID/Name, written back when done
	var o library.LaunchOpts
	var bin string
	if g.Source != library.FromCustom { // a custom game runs its own command
		var err error
		if o, err = library.Opts(a.cfg, g.Sys(), g.ID); err != nil {
			a.status = trf("%s (set it in settings: %s)", err, hint("menu"))
			return
		}
		bin, err = a.bin()
		if err != nil && g.Sys() == library.ScummVM && o.Core == "" && o.Program == "" { // RetroArch needs scummvm only to detect games in archives
			a.status = trf("%s (set it in settings: %s)", err, hint("menu"))
			return
		}
	}
	if s := library.Resume(g, o, a.lib.Saves(g, a.saveFiles())); s != nil {
		switch a.cfg.Resume {
		case "always":
			o.Resume = s
		case "off":
		default:
			a.ask = &resumeAsk{g: g, o: o, bin: bin, save: *s, yes: true, at: time.Now()}
			return
		}
	}
	a.start(g, o, bin)
}

// start plays g as o says. Caller holds a.mu.
func (a *app) start(g library.Game, o library.LaunchOpts, bin string) {
	if !a.busy.CompareAndSwap(false, true) {
		return
	}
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
	a.status = trf("Starting %s…", g.Name)
	if o.Resume != nil {
		a.status = trf("Continuing %s…", g.Name)
	}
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
		o.Extra, o.Progress = extra, func(n string) { a.setStatus(trf("Preparing %s", n)) }
		cmd, cleanup, err := a.lib.Command(bin, &g, o)
		if err == nil {
			g.LastPlayed = time.Now().Unix()
			time.Sleep(time.Until(animEnd)) // let the box animation finish before the game window covers it
			a.setStatus(trf("Playing %s", g.Name))
			slog.Info("launch", "game", g.Name, "cmd", cmd.Args)
			start := time.Now()
			err = RunCommand(cmd)
			cleanup()
			slog.Info("game exited", "game", g.Name, "played", time.Since(start).Round(time.Second), "err", err)
		} else {
			slog.Error("launch failed", "game", g.Name, "err", err)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.playing = nil
		a.syncLib()                          // a terminal scan may have run while the game was played
		if p := a.lib.Find(g.ID); p != nil { // what the launch learned; the rest may be newer on disk
			p.LastPlayed, p.GameID, p.Name = g.LastPlayed, g.GameID, g.Name
			delete(a.infos, g.ID) // it may have new saves
			a.saveFiles = sync.OnceValue(library.SaveFiles)
			a.reorder() // "recently played" order moves it up
		}
		if serr := a.lib.Save(); err == nil {
			err = serr
		}
		a.status = ""
		if err != nil {
			a.status = trf("Error: %s", err)
		}
	}()
}

// syncLib picks up library.json changes made by another process, such as a
// `pufflauncher scan` in a terminal, so the window never saves its old list over them.
// Caller holds a.mu.
func (a *app) syncLib() {
	changed, err := a.lib.Reload()
	if err != nil {
		slog.Warn("reload library", "err", err)
		return
	}
	if changed {
		slog.Info("library.json changed on disk: reloaded", "games", len(a.lib.Games))
		a.reorder()
	}
}

// fetchSysLogos downloads the logos systems lack into media folder dir (see
// scrape.SystemLogos) and drops the cached ones, so the new ones show. Not on the UI thread.
func (a *app) fetchSysLogos(providers []scrape.Provider, systems []string, dir string) (int, error) {
	n, err := scrape.SystemLogos(context.Background(), providers, systems, dir)
	if n > 0 {
		a.mu.Lock()
		for k, img := range a.sysImgs {
			if strings.HasPrefix(k, logoKey) {
				if img != nil {
					img.Deallocate()
				}
				delete(a.sysImgs, k)
			}
		}
		a.mu.Unlock()
	}
	return n, err
}

// scrapeSystems downloads the missing logos of system sys ("" = all) in the background,
// without looking any game up. Caller holds a.mu.
func (a *app) scrapeSystems(sys string) {
	providers := scrape.Providers(a.cfg.Scrapers, a.lib.CacheDir)
	if !slices.ContainsFunc(providers, func(p scrape.Provider) bool { return p.Name() == "screenscraper" }) {
		a.status = trf("System logos come from ScreenScraper: %s", cmp.Or(tr(scrape.NotReady(a.cfg.Scrapers, "screenscraper")), tr("pick it, or all, as the provider")))
		return
	}
	if !a.scraping.CompareAndSwap(false, true) {
		return
	}
	systems := []string{sys}
	if sys == "" {
		systems = slices.Clone(a.present)
	}
	what, dir := cmp.Or(label(sys), tr("all systems")), a.mediaDir()
	a.status = trf("Looking for missing system logos (%s)…", what)
	go func() {
		defer a.scraping.Store(false)
		n, err := a.fetchSysLogos(providers, systems, dir)
		msg := trf("Downloaded %d system logos (%s)", n, what)
		if err != nil {
			msg += ": " + err.Error()
		}
		a.setStatus(msg)
	}()
}

// scrapeArt downloads missing art, manuals, videos and info in the background, with
// the providers chosen in settings, for the games of system sys ("" = all), or only game
// one when it is set; force downloads everything again, replacing what was downloaded
// before. Boxes and the side pane update as media arrives. Caller holds a.mu.
func (a *app) scrapeArt(sys string, one *library.Game, force bool) {
	providers := scrape.Providers(a.cfg.Scrapers, a.lib.CacheDir)
	if len(providers) == 0 {
		a.status = trf("Can't scrape with %s: %s", a.cfg.Scrapers.Use, tr(scrape.NotReady(a.cfg.Scrapers, a.cfg.Scrapers.Use)))
		return
	}
	if !a.scraping.CompareAndSwap(false, true) {
		return
	}
	var games []library.Game
	for _, g := range a.lib.Games {
		if (sys == "" || g.Sys() == sys) && (one == nil || g.ID == one.ID) {
			games = append(games, g)
		}
	}
	artDirs := append([]string(nil), a.cfg.AssetDirs...)
	want := scrape.Want(a.cfg.Scrapers)
	what := cmp.Or(label(sys), tr("all systems"))
	if one != nil {
		what = one.Name
	}
	a.status = trf(map[bool]string{false: n("Looking for missing media (%s)…"), true: n("Downloading all media again (%s)…")}[force], what)
	slog.Info("scrape started", "providers", a.cfg.Scrapers.Order, "use", a.cfg.Scrapers.Use, "want", want)
	systems := []string{sys}
	if sys == "" {
		systems = slices.Clone(a.present)
	}
	dir := a.mediaDir()
	go func() {
		defer a.scraping.Store(false)
		_, lastErr := a.fetchSysLogos(providers, systems, dir)
		found := scrape.Missing(context.Background(), games, artDirs, dir, providers, want, force,
			func(done, total int, g library.Game) {
				a.setStatus(trf("Media %d/%d: looking up %s (%s)…", done+1, total, g.Name, filepath.Base(g.Path)))
			},
			func(done, total int, g library.Game, err error) {
				a.mu.Lock()
				defer a.mu.Unlock()
				if err != nil {
					lastErr = err
				}
				a.status = trf("Media %d/%d: %s", done, total, g.Name)
				for _, o := range a.lib.Games { // reload art and info of every game sharing its media
					if o.Sys() == g.Sys() && library.MediaName(o) == library.MediaName(g) {
						a.dropArt(o.ID) // frees its images; they reload with the new media
						delete(a.infos, o.ID)
					}
				}
			})
		slog.Info("scrape done", "found", found)
		a.setStatus(trf("Scrape: found media for %d games", found))
		if lastErr != nil {
			a.setStatus(trf("Scrape: found media for %d games (last error: %v)", found, lastErr))
		}
	}()
}

// rescan runs Library.ScanSystem on a copy so the UI keeps drawing, showing each path as it
// is looked at; sys "" scans every system. Caller holds a.mu.
func (a *app) rescan(sys string) {
	bin, binErr := a.bin() // without ScummVM, DOS and SNES games still scan
	if !a.busy.CompareAndSwap(false, true) {
		return
	}
	roots := append([]string(nil), a.cfg.GameDirs...)
	tmp := *a.lib
	tmp.Games = append([]library.Game(nil), a.lib.Games...)
	a.status = trf("Scanning %s…", cmp.Or(label(sys), tr("all systems")))
	tmp.OnScan = func(p string) { a.setStatus(trf("Scanning: %s", p)) }
	go func() {
		defer a.busy.Store(false)
		skipped, err := tmp.ScanSystem(bin, roots, sys)
		tmp.OnScan = nil
		a.mu.Lock()
		defer a.mu.Unlock()
		if err == nil {
			// Favorites and ratings set while the scan ran are in a.lib, not in its copy.
			byID := map[string]*library.Game{}
			for i := range a.lib.Games {
				byID[a.lib.Games[i].ID] = &a.lib.Games[i]
			}
			for i, g := range tmp.Games {
				if p := byID[g.ID]; p != nil {
					tmp.Games[i].Favorite, tmp.Games[i].Stars = p.Favorite, p.Stars
				}
			}
			// so are custom games added, changed or removed in settings meanwhile: the scan never touches them
			custom := func(g library.Game) bool { return g.Source == library.FromCustom }
			tmp.Games = slices.DeleteFunc(tmp.Games, custom)
			for _, g := range a.lib.Games {
				if custom(g) {
					tmp.Games = append(tmp.Games, g)
				}
			}
			err = tmp.Save()
		}
		if err != nil {
			slog.Error("scan failed", "err", err)
			a.status = trf("Scan failed: %s", err)
			return
		}
		slog.Info("scan", "games", len(tmp.Games), "dirs", roots)
		a.lib.Games = tmp.Games
		a.refreshPresent()
		a.refilter()
		a.status = trf("Found %d games", len(a.lib.Games))
		if len(skipped) > 0 {
			a.status += " · " + trf("%s has no scummvm/, dos/ or snes/ folder: move its games into one", skipped[0])
		}
		if binErr != nil {
			a.status += " · " + tr("ScummVM not found, so only .scummvm folders were found for it")
		}
	}()
}

func (a *app) bin() (string, error) { return scummvm.Find(cmp.Or(a.binOverride, a.cfg.ScummVM)) }

func rect(x0, y0, x1, y1 float64) image.Rectangle {
	return image.Rect(int(x0), int(y0), int(x1), int(y1))
}

// trackSel notes when another game got selected. Caller holds a.mu.
func (a *app) trackSel() {
	if !a.opened || a.sel >= len(a.shown) {
		return
	}
	if id := a.gameAt(a.shown[a.sel]).ID; id != a.selID {
		a.selID, a.selAt, a.paneTouched = id, time.Now(), false
	}
}

// focusSecs is how long the selected game has been selected, in seconds.
func (a *app) focusSecs() float64 { return time.Since(a.selAt).Seconds() }

// marquee is how far text overflowing its room by over has scrolled t seconds after it got
// focus: it waits, glides to its end at speed, waits there, and starts over.
func marquee(over, speed, wait, t float64) float64 {
	if over <= 0 || speed <= 0 {
		return 0
	}
	t = math.Mod(t, 2*wait+over/speed)
	return min(max((t-wait)*speed, 0), over)
}

// title is g's scraped name once its info is loaded, else its file name. Only the cache: it
// is asked for every game drawn, and reading info off a network share would stall the frame.
func (a *app) title(g library.Game) string {
	if gi := a.infos[g.ID]; gi != nil && gi.info.Name != "" {
		return gi.info.Name
	}
	return g.Name
}

// fitLine fits s on one line w wide in f: whole when it fits; else, when focused, all of it,
// shifted left by the marquee, for the caller to draw on a clip lw wide; else cut short with "…".
func (a *app) fitLine(s string, f text.Face, w float64, focused bool) (line string, lw, shift float64) {
	if tw, _ := measure(s, f); tw <= w {
		return s, tw, 0
	} else if focused {
		return s, w, -marquee(tw-w, a.px(40), 1.5, a.focusSecs())
	}
	l := wrap(s, f, w, 1)
	if len(l) == 0 {
		return "", 0, 0
	}
	lw, _ = measure(l[0], f)
	return l[0], lw, 0
}

// dim returns c with alpha a (premultiplied, as ebiten expects).
func dim(c theme.Color, a uint8) theme.Color {
	k := float64(a) / 255
	return theme.Color{R: uint8(float64(c.R) * k), G: uint8(float64(c.G) * k), B: uint8(float64(c.B) * k), A: a}
}

func sourceLabel(g library.Game) string {
	switch g.Source {
	case library.FromTarget:
		return fav(g) + "ScummVM"
	case library.FromArchive, library.FromROM:
		return fav(g) + strings.ToUpper(strings.TrimPrefix(filepath.Ext(g.Path), "."))
	}
	return fav(g) + tr("Folder")
}

// nextRating is the rating after s: half a star more, and after 5 back to not rated (0).
func nextRating(s float64) float64 {
	if s >= 5 {
		return 0
	}
	return math.Floor(s*2)/2 + 0.5
}

func fav(g library.Game) string {
	if g.Favorite {
		return "♥ "
	}
	return ""
}

// wrap splits s into at most maxLines lines no wider than w, ending in "…" if cut.
func wrap(s string, f text.Face, w float64, maxLines int) []string {
	if maxLines <= 0 {
		return nil
	}
	var lines []string
	cur := ""
	fits := func(t string) bool { tw, _ := measure(t, f); return tw <= w }
	for word := range strings.FieldsSeq(s) {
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
