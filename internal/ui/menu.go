package ui

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/config"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/scrape"
	"github.com/lucasmb/pufflauncher/internal/scummvm"
	"github.com/lucasmb/pufflauncher/internal/theme"
)

// row is one line of the settings menu. Rows are rebuilt every frame from the config,
// so the menu always shows the current state.
type row struct {
	label, value string
	header       bool
	ok           func()             // Enter / A
	step         func(dir int)      // Left/Right: cycle a value
	del          func()             // Delete / X: remove a folder
	edit         *string            // Enter edits this text value
	secret       bool               // mask the value
	isDir        bool               // edit value is a folder path (Tab completes)
	commit       func(string) error // validates and stores an edit; nil = store as-is
	hint         string             // replaces the default key hint for this row
	slide        func(float64)      // a slider: drawn as a bar filled to frac; a click on it sets 0..1
	frac         float64
}

// Version is the build's version, shown in settings; main sets it.
var Version = "dev"

type menu struct {
	open        bool
	sel         int
	scroll      float64
	editing     bool
	picking     bool // native folder dialog is open
	buf, err    string
	editRow     row
	dirsChanged bool                // game folders changed: rescan on close
	page        int                 // open settings page, 1-based; 0 = the list of pages
	scrapeSys   string              // system "Download missing media" is for; "" = all
	confirm     string              // label of the row waiting for a second Enter; "" = none
	game        *library.Game       // the game selected when the menu opened; nil = none (or a folder)
	cores       map[string][]string // installed RetroArch cores per system, see coresOf
	apps        map[string][]string // installed standalone emulators per system, see appsOf
	capture     string              // action waiting for its new key or button; "" = none
}

// page is one settings page: the top list shows their titles.
type page struct {
	title string
	rows  []row
}

// menuRows are the rows on screen: the list of pages, or the open page's rows.
func (a *app) menuRows() []row {
	pages := a.menuPages()
	m := &a.menu
	if m.page == 0 || m.page > len(pages) {
		m.page = 0
		rows := []row{{label: "Sections", header: true}}
		for i, p := range pages {
			rows = append(rows, row{label: p.title, value: "›", ok: func() {
				m.page, m.sel, m.scroll = i+1, firstRow(pages[i].rows), 0
			}})
		}
		return append(rows,
			row{label: "", header: true},
			row{label: "Rescan all systems", ok: func() { a.closeMenu(); a.rescan("") }, hint: "Enter: find added and removed games · downloads nothing"},
			row{label: "Close", ok: a.closeMenu, hint: "Enter: save settings and close (also Esc / Tab)"},
			row{label: "Quit pufflauncher", ok: func() { a.closeMenu(); a.quit = true }},
			row{label: "pufflauncher " + Version, header: true})
	}
	return pages[m.page-1].rows
}

// menuBack leaves an open page for the page list, or closes the menu from the list.
func (a *app) menuBack() {
	m := &a.menu
	if m.page == 0 {
		a.closeMenu()
		return
	}
	m.sel, m.page, m.scroll = m.page, 0, 0 // the list row of the page left
}

// firstRow is the first row that isn't a heading.
func firstRow(rows []row) int {
	for i, r := range rows {
		if !r.header {
			return i
		}
	}
	return 0
}

func (a *app) menuPages() []page {
	c := a.cfg
	themes := theme.List(c.ThemeSearchDirs())
	cur := 0
	for i, t := range themes {
		if t == c.Theme {
			cur = i
		}
	}
	onOff := map[bool]string{true: "On", false: "Off"}
	rows := []row{
		{label: "Appearance", header: true},
		{label: "Theme", value: "‹ " + c.Theme + " ›", step: func(d int) {
			c.Theme = themes[(cur+d+len(themes))%len(themes)]
			a.applyTheme() // live preview behind the menu
		}},
	}
	if sys := a.system; sys != "" { // while a system is open: its own theme
		opts := append([]string{""}, themes...)
		own := c.SystemThemes[sys]
		rows = append(rows, row{label: "Theme for " + a.sysInfo(sys).Label, value: "‹ " + cmp.Or(own, "same as above") + " ›",
			hint: "←→: give this system its own theme, kept for next time", step: func(d int) {
				if c.SystemThemes == nil {
					c.SystemThemes = map[string]string{}
				}
				if c.SystemThemes[sys] = cycle(opts, own, d); c.SystemThemes[sys] == "" {
					delete(c.SystemThemes, sys)
				}
				a.applyTheme()
			}})
	}
	if a.th.Layout == theme.Carousel { // themes that show one picture per game: which one
		name := a.thName
		rows = append(rows, row{label: "Game art (" + name + ")", value: "‹ " + artNames[a.th.Ring.Art] + " ›",
			hint: "←→: the picture each game shows · turns its download on (Download missing media fetches it); a game without one shows its cover",
			step: func(d int) {
				if c.GameArt == nil {
					c.GameArt = map[string]string{}
				}
				art := cycle(theme.RingArts, a.th.Ring.Art, d)
				c.GameArt[name] = art
				if art != "cover" && !slices.Contains(c.Scrapers.Extras, art) { // nothing to show until it is downloaded
					c.Scrapers.Extras = append(c.Scrapers.Extras, art)
				}
				a.applyTheme()
				if art != "cover" {
					a.status = artNames[art] + " pictures are downloaded by Download missing media; until then games show their cover"
				}
			}})
	}
	rows = append(rows,
		row{label: "Sort games by", value: "‹ " + sortNames[a.sort] + " ›", hint: "←→: the library's order (also " + hint("sort") + " in a library) · favorites come first",
			step: func(d int) { a.setSort(cycle(sorts, a.sort, d)) }},
		row{label: "Show sort groups", value: onOff[!c.HideSortKey], hint: "Enter: mark where each letter, year, genre… starts",
			ok: func() { c.HideSortKey = !c.HideSortKey }})
	zoomVal := fmt.Sprintf("%.0f%%", a.zoom()*100)
	if c.Zoom < 0 {
		zoomVal += " (theme)"
	}
	setZoom := func(z float64) { c.Zoom = min(max(z, 0), 1) }
	setText := func(k float64) { c.TextSize = min(max(k, 0.8), 2); a.scaleText() }
	rows = append(rows, []row{
		{label: "Library zoom", value: zoomVal, frac: a.zoom(), slide: setZoom,
			hint: "←→ or click the bar: bigger or smaller games (100% = three to a row) · Ctrl+wheel in a library · Delete: the theme's own",
			step: func(d int) { setZoom(math.Round(a.zoom()*10+float64(d)) / 10) },
			del:  func() { c.Zoom = -1 }},
		{label: "Text size", value: fmt.Sprintf("%.0f%%", a.textK()*100), frac: (a.textK() - 0.8) / 1.2, slide: func(f float64) { setText(0.8 + 1.2*f) },
			hint: "←→ or click the bar: bigger or smaller text, apart from the zoom · Delete: the theme's own",
			step: func(d int) { setText(math.Round(a.textK()*20+float64(d)) / 20) },
			del:  func() { c.TextSize = 0; a.scaleText() }},
		{label: "Start fullscreen", value: onOff[c.Fullscreen], ok: func() {
			c.Fullscreen = !c.Fullscreen
			ebiten.SetFullscreen(c.Fullscreen)
		}},
		{label: "Play games fullscreen (couch mode)", value: onOff[c.PlayFullscreen], ok: func() {
			c.PlayFullscreen = !c.PlayFullscreen
		}},
		{label: "Sounds (menu blips, video sound)", value: onOff[!c.Mute], ok: func() {
			c.Mute = !c.Mute
			a.stopPreview() // restarts with or without its sound
		}},
		{label: "Window icon (PNG/JPG)", value: cmp.Or(c.Icon, "pufflauncher"), edit: &c.Icon,
			hint: "Enter: type an image path (empty = default icon)", commit: func(s string) error {
				old := c.Icon
				c.Icon = s
				if err := a.applyIcon(); err != nil {
					c.Icon = old
					return err
				}
				return nil
			}},
	}...)
	pages := []page{{"Appearance", rows}, {"Controls", a.controlRows()}}

	rows = a.dirRows("Game folders (each holds scummvm/, dos/, snes/, psx/… as in ES-DE)", &c.GameDirs, true)
	rows = append(rows, a.dirRows("Art folders (covers, spines)", &c.AssetDirs, false)...)
	rows = append(rows, a.dirRows("Extra theme folders", &c.ThemeDirs, false)...)
	var media string
	rows = append(rows, row{label: "Downloaded media", header: true},
		row{label: cmp.Or(c.MediaDir, "art/ in the cache folder"), value: map[bool]string{true: "default", false: "✕"}[c.MediaDir == ""], edit: &media, isDir: true,
			hint: "Enter: pick the folder new downloads go to (existing files are not moved)   Delete: back to the cache folder",
			del:  func() { c.MediaDir = "" },
			commit: func(s string) error {
				abs, err := config.CleanDir(s)
				if err == nil {
					c.MediaDir = abs
				}
				return err
			}})

	pages = append(pages, page{"Folders", rows})
	pages = append(pages, page{"Emulators", a.emulatorRows()})

	rows = []row{
		{label: "Scrapers, in the order they are tried", header: true},
	}
	sc := &c.Scrapers
	for i, n := range sc.Order {
		value := "‹ move ›"
		if why := scrape.NotReady(*sc, n); why != "" {
			value = why + "  ‹ move ›"
		}
		rows = append(rows, row{label: fmt.Sprintf("%d. %s", i+1, n), value: value,
			hint: "←→: move this provider earlier / later in the order",
			step: func(d int) {
				if j := i + d; j >= 0 && j < len(sc.Order) {
					sc.Order[i], sc.Order[j] = sc.Order[j], sc.Order[i]
					a.menu.sel += d // keep the cursor on the moved provider
				}
			}})
	}
	uses := append([]string{""}, sc.Order...)
	useIdx := max(slices.Index(uses, sc.Use), 0)
	rows = append(rows,
		row{label: "Provider logins and keys", header: true},
		row{label: "ScreenScraper user", value: c.Scrapers.ScreenScraperUser, edit: &c.Scrapers.ScreenScraperUser},
		row{label: "ScreenScraper password", value: mask(c.Scrapers.ScreenScraperPassword), edit: &c.Scrapers.ScreenScraperPassword, secret: true},
		row{label: "SteamGridDB API key", value: mask(c.Scrapers.SteamGridDBKey), edit: &c.Scrapers.SteamGridDBKey, secret: true},
		row{label: "What to download", header: true},
		row{label: "Box spines", value: onOff[sc.Spines], ok: func() { sc.Spines = !sc.Spines }},
		row{label: "Manuals (PDF)", value: onOff[sc.Manuals], ok: func() { sc.Manuals = !sc.Manuals }},
		row{label: "Video previews", value: onOff[sc.Videos], ok: func() { sc.Videos = !sc.Videos }},
	)
	for _, e := range scrape.Extras {
		on := slices.Contains(sc.Extras, e.Name)
		rows = append(rows, row{label: e.Label + " (ScreenScraper)", value: onOff[on], ok: func() {
			if on {
				sc.Extras = slices.DeleteFunc(sc.Extras, func(n string) bool { return n == e.Name })
			} else {
				sc.Extras = append(sc.Extras, e.Name)
			}
		}})
	}
	settings := rows // shown under the downloads, so all of scraping is on one page

	sys, m := a.menu.scrapeSys, &a.menu
	targets := append([]string{""}, a.present...)
	n := 0
	var games []library.Game
	if a.lib != nil {
		games = a.lib.Games
	}
	for _, g := range games {
		if (sys == "" || g.Sys() == sys) && !g.Missing {
			n++
		}
	}
	// twice: the first Enter only asks, as it spends quota and replaces media
	confirmed := func(label string, run func()) func() {
		return func() {
			if m.confirm != label {
				m.confirm = label
				return
			}
			m.confirm = ""
			a.closeMenu()
			run()
		}
	}
	again := fmt.Sprintf("Download all media again for %s (%d games)", cmp.Or(label(sys), "all systems"), n)
	rows = []row{
		{label: "Which games", header: true},
		{label: "System", value: "‹ " + cmp.Or(label(sys), "all systems") + " ›",
			hint: "←→: download media and rescan for every system, or just one",
			step: func(d int) { a.menu.scrapeSys, m.confirm = cycle(targets, sys, d), "" }},
		{label: "Provider", value: "‹ " + cmp.Or(sc.Use, "all, in order") + " ›",
			hint: "←→: scrape with one provider, or all in the order below (the first that has a picture wins)",
			step: func(d int) { sc.Use, m.confirm = uses[(useIdx+d+len(uses))%len(uses)], "" }},
		{label: "Media (online)", header: true},
		{label: "Download missing box art and media", ok: func() { a.closeMenu(); a.scrapeArt(sys, nil, false) },
			hint: "Enter: look up only what is still missing · never re-downloads · does not rescan"},
		{label: again, value: map[bool]string{true: "Enter again to start"}[m.confirm == again], ok: confirmed(again, func() { a.scrapeArt(sys, nil, true) }),
			hint: "Enter twice: look every game up again and replace its downloaded media (your own art folders stay) · uses your daily quota"},
		{label: "Download missing system logos", ok: func() { a.closeMenu(); a.scrapeSystems(sys) },
			hint: "Enter: get ScreenScraper's logos for the systems page, without looking up any game (media downloads get them too)"},
	}
	if g := m.game; g != nil {
		one := "Download all media again for " + g.Name
		rows = append(rows, row{label: one, value: map[bool]string{true: "Enter again to start"}[m.confirm == one],
			ok:   confirmed(one, func() { a.scrapeArt(g.Sys(), g, true) }),
			hint: "Enter twice: look up the selected game again and replace its downloaded media, for all its versions"})
	}
	rows = append(rows,
		row{label: "Games (on disk)", header: true},
		row{label: "Rescan " + cmp.Or(label(sys), "all systems"), ok: func() { a.closeMenu(); a.rescan(sys) },
			hint: "Enter: find added and removed games of the system picked above · downloads nothing"})
	pages = append(pages, page{"Media and scraping", append(rows, settings...)})
	return pages
}

// emulatorRows is the Emulators page: the selected game's own emulator, then for each system on the systems page, what plays it
// (auto, its standalone program, or an installed RetroArch core) and that program's path.
func (a *app) emulatorRows() []row {
	c := a.cfg
	host := library.CoreRunner != ""       // the host starts RetroArch: no paths or standalone programs to set
	options := func(sys string) []string { // what can play sys; "" first
		opts := []string{""}
		if !host {
			opts = append(opts, library.Standalone)
		}
		for _, p := range a.coresOf(sys) {
			opts = append(opts, coreName(p))
		}
		return append(opts, a.appsOf(sys)...)
	}
	var rows []row
	if g := a.menu.game; g != nil {
		sys, own := g.Sys(), c.GameEmulators[g.ID]
		name := "same as all " + label(sys) + " games"
		if own != "" {
			name = emulatorName(own, sys, a.coresOf(sys), a.appsOf(sys), c.Programs[sys] != "")
		}
		rows = append(rows, row{label: a.title(*g), header: true},
			row{label: "Run this game with", value: "‹ " + name + " ›", hint: strings.Replace(emulatorHint(host), "auto", "same as all games", 1) + " · only this game",
				step: func(d int) {
					if v := cycle(options(sys), own, d); v != "" {
						c.GameEmulators[g.ID] = v
					} else {
						delete(c.GameEmulators, g.ID)
					}
				}})
	}
	if !host {
		rows = append(rows, row{label: "RetroArch", header: true},
			row{label: "RetroArch path", value: cmp.Or(c.RetroArch, "auto"), edit: &c.RetroArch, commit: fileCheck(&c.RetroArch)})
	}
	for _, sys := range a.present {
		cores, apps, cur := a.coresOf(sys), a.appsOf(sys), c.Emulators[sys]
		rows = append(rows,
			row{label: label(sys), header: true},
			row{label: "Run all games with", value: "‹ " + emulatorName(cur, sys, cores, apps, c.Programs[sys] != "") + " ›",
				hint: emulatorHint(host) + " · applies to every " + label(sys) + " game",
				step: func(d int) { c.Emulators[sys] = cycle(options(sys), cur, d) }})
		if host {
			continue
		}
		if sys == library.ScummVM {
			auto := "auto"
			if p, err := scummvm.Find(""); err == nil {
				auto = "auto: " + p
			}
			rows = append(rows, row{label: "Standalone program (also scans games)", value: cmp.Or(c.ScummVM, auto), edit: &c.ScummVM, commit: fileCheck(&c.ScummVM)})
			continue
		}
		prog := c.Programs[sys]
		rows = append(rows, row{label: "Standalone program", value: cmp.Or(prog, map[bool]string{true: "auto: dosbox", false: "none"}[sys == library.DOS]),
			edit: &prog, hint: "Enter: type the emulator's path; it is run as <program> <game file>", commit: func(v string) error {
				if err := fileCheck(&prog)(v); err != nil {
					return err
				}
				c.Programs[sys] = prog
				return nil
			}})
	}
	if len(a.present) == 0 {
		rows = append(rows, row{label: "No system folders found in your game folders yet", header: true})
	}
	return rows
}

// coresOf lists the RetroArch cores installed for sys, looked up once per menu opening.
func (a *app) coresOf(sys string) []string {
	if a.menu.cores == nil {
		a.menu.cores = map[string][]string{}
	}
	cs, ok := a.menu.cores[sys]
	if !ok {
		cs = scummvm.InstalledCores(library.SystemOf(sys).Cores)
		if library.CoreRunner != "" { // the host can't see RetroArch's cores: offer them all
			cs = library.SystemOf(sys).Cores
		}
		a.menu.cores[sys] = cs
	}
	return cs
}

// emulatorName shows an `emulators` value: what auto resolves to, standalone, an installed
// emulator app (apps), or a core. prog: the system's standalone program is set.
func emulatorName(v, sys string, cores, apps []string, prog bool) string {
	desktop := library.CoreRunner == ""
	switch {
	case v == library.Standalone:
		return "standalone program"
	case slices.Contains(apps, v) || desktop && slices.ContainsFunc(library.Apps[sys], func(a library.App) bool { return a.Name == v }):
		return v + " (app)"
	case v != "":
		return coreName(v) + " (RetroArch)"
	case desktop && (sys == library.ScummVM || sys == library.DOS):
		return "auto: standalone program"
	case !desktop && len(apps) > 0 && len(library.Apps[sys]) > 0: // as library.Opts on a host
		return "auto: " + apps[0] + " (app)"
	case len(cores) > 0:
		return "auto: " + coreName(cores[0]) + " (RetroArch)"
	case desktop && prog:
		return "auto: standalone program"
	case len(apps) > 0:
		return "auto: " + apps[0] + " (app)"
	}
	return "auto: nothing installed"
}

// appsOf lists the emulator apps installed for sys (the host's, on Android), looked up once per menu opening.
func (a *app) appsOf(sys string) []string {
	if a.menu.apps == nil {
		a.menu.apps = map[string][]string{}
	}
	as, ok := a.menu.apps[sys]
	if !ok {
		if library.CoreRunner == "" {
			as = library.InstalledApps(sys)
		} else if library.HostApps != nil {
			as = library.HostApps(sys)
		}
		a.menu.apps[sys] = as
	}
	return as
}

func (a *app) dirRows(title string, list *[]string, games bool) []row {
	rows := []row{{label: title, header: true}}
	for i, d := range *list {
		rows = append(rows, row{label: d, del: func() {
			*list = append((*list)[:i:i], (*list)[i+1:]...)
			a.menu.dirsChanged = a.menu.dirsChanged || games
		}})
	}
	var tmp string
	return append(rows, row{label: "+ Add folder…", edit: &tmp, isDir: true, commit: func(s string) error {
		abs, err := config.CleanDir(s)
		if err != nil {
			return err
		}
		*list = config.AddDir(*list, abs)
		a.menu.dirsChanged = a.menu.dirsChanged || games
		return nil
	}})
}

// fileCheck stores an edited program/core path if a file exists there; empty means auto.
// coreName shows a core path or name as its short name ("snes9x").
func coreName(p string) string {
	return strings.TrimSuffix(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), "_libretro")
}

// cycle steps cur through opts; a value not in opts (a typed path) restarts at the first.
// artNames label theme.RingArts in settings.
var artNames = map[string]string{"cover": "Cover", "box3d": "3D box", "disc": "Cartridge / disc", "logo": "Title logo",
	"titlescreen": "Title screen", "marquee": "Marquee"}

func cycle(opts []string, cur string, d int) string {
	i := max(slices.Index(opts, cur), 0)
	return opts[(i+d+len(opts))%len(opts)]
}

func fileCheck(dst *string) func(string) error {
	return func(s string) error {
		if s != "" {
			if st, err := os.Stat(s); err != nil || st.IsDir() {
				return errors.New("no file at that path (leave empty for auto)")
			}
		}
		*dst = s
		return nil
	}
}

func mask(s string) string {
	if s == "" {
		return ""
	}
	return strings.Repeat("•", 8)
}

func (a *app) openMenu() {
	a.menu = menu{open: true, sel: 1, scrapeSys: a.system}
	if a.system == favSys {
		a.menu.scrapeSys = "" // not a system to scrape: all of them
	}
	if a.opened && len(a.shown) > 0 && a.shown[a.sel] < len(a.lib.Games) {
		g := a.lib.Games[a.shown[a.sel]]
		a.menu.game = &g
	}
}

// closeMenu saves the config and rescans if game folders changed. Caller holds a.mu.
func (a *app) closeMenu() {
	a.menu.open = false
	if err := a.cfg.Save(); err != nil {
		slog.Error("save settings", "err", err)
		a.status = "Could not save settings: " + err.Error()
		return
	}
	slog.Info("settings saved", "path", a.cfg.Path())
	a.status = "Settings saved to " + a.cfg.Path()
	a.resetArt() // art folders may have changed
	a.refreshPresent()
	if a.menu.dirsChanged {
		a.rescan("")
	}
}

func (a *app) updateMenu() {
	m := &a.menu
	if m.picking {
		return // the folder dialog owns input until it closes
	}
	if m.editing {
		a.updateEdit()
		return
	}
	if m.capture != "" {
		a.updateCapture()
		return
	}
	rows := a.menuRows()
	in := readNav()
	moveSel := func(d int) {
		for s := m.sel + d; s >= 0 && s < len(rows); s += d {
			if !rows[s].header {
				m.sel = s
				return
			}
		}
	}
	m.sel = min(m.sel, len(rows)-1)
	r := rows[m.sel]
	switch {
	case in.menu:
		a.closeMenu()
	case in.back:
		a.menuBack()
	case in.up:
		moveSel(-1)
	case in.down:
		moveSel(1)
	case in.left && r.step != nil:
		r.step(-1)
	case in.right && r.step != nil:
		r.step(1)
	case in.del && r.del != nil:
		r.del()
		m.sel = min(m.sel, len(a.menuRows())-1)
	case in.ok && r.isDir:
		a.browse(r)
	case inpututil.IsKeyJustPressed(ebiten.KeyE) && r.isDir: // type the path instead of browsing
		a.startEdit(r, "")
	case in.ok && r.edit != nil:
		a.startEdit(r, *r.edit)
	case in.ok && r.ok != nil:
		r.ok()
	case in.ok && r.step != nil:
		r.step(1)
	default:
		a.menuMouse(rows, moveSel)
	}
}

// controlRows are the Controls page: an action per row, Enter to rebind it.
func (a *app) controlRows() []row {
	m, c := &a.menu, a.cfg
	rows := []row{{label: "Keyboard and gamepad", header: true}}
	for _, act := range actions {
		v := strings.Join(append(binds[act.name].shownKeys(), binds[act.name].shownPad()...), "  ·  ")
		if m.capture == act.name {
			v = "press a key or gamepad button…"
		}
		rows = append(rows, row{label: act.label, value: v,
			hint: "Enter: press its new key or button (replaces its keys, or its buttons)   Delete: back to default",
			ok:   func() { m.capture, m.err = act.name, "" },
			del: func() {
				delete(c.Controls, act.name)
				_ = applyControls(c.Controls) // c.Controls only holds names it wrote itself
			}})
	}
	rows = append(rows, row{label: "", header: true}, row{label: "Reset all to defaults", ok: func() {
		c.Controls = nil
		binds = defaultBinds()
	}})
	return rows
}

// updateCapture waits for the key or button the action in m.capture gets. A click cancels;
// pressing its current key keeps it.
func (a *app) updateCapture() {
	m := &a.menu
	if leftJustPressed() || rightJustPressed() {
		m.capture = ""
		return
	}
	var changed []string
	var err error
	if ks := inpututil.AppendJustPressedKeys(nil); len(ks) > 0 {
		changed, err = rebind(m.capture, ks[0], 0, false)
	} else {
		for _, id := range ebiten.AppendGamepadIDs(nil) {
			if bs := inpututil.AppendJustPressedStandardGamepadButtons(id, nil); len(bs) > 0 {
				changed, err = rebind(m.capture, 0, bs[0], true)
				break
			}
		}
		if changed == nil && err == nil {
			return // nothing pressed yet
		}
	}
	m.capture = ""
	if err != nil {
		m.err = err.Error()
		return
	}
	if a.cfg.Controls == nil {
		a.cfg.Controls = map[string][]string{}
	}
	for _, n := range changed {
		a.cfg.Controls[n] = binds[n].names()
	}
}

func (a *app) updateEdit() {
	m := &a.menu
	m.buf += string(ebiten.AppendInputChars(nil))
	switch {
	case leftJustPressed() || rightJustPressed():
		m.editing = false // clicking away cancels the edit
	case held(ebiten.KeyBackspace) && m.buf != "":
		r := []rune(m.buf)
		m.buf = string(r[:len(r)-1])
	case inpututil.IsKeyJustPressed(ebiten.KeyTab) && m.editRow.isDir:
		m.buf = completeDir(m.buf)
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		m.editing = false
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		if err := m.editRow.save(strings.TrimSpace(m.buf)); err != nil {
			m.err = err.Error()
			return
		}
		m.editing = false
	}
}

// save stores an edited value.
func (r row) save(val string) error {
	if r.commit != nil {
		return r.commit(val)
	}
	*r.edit = val
	return nil
}

// TextInput, set by a host without a keyboard to type on (Android), asks for text in its own
// text box; ok is false on Cancel.
var TextInput func(title, value string, secret bool) (text string, ok bool, err error)

// startEdit edits a row's value in place, or in the host's text box. Caller holds a.mu.
func (a *app) startEdit(r row, buf string) {
	m := &a.menu
	if TextInput == nil {
		m.editing, m.editRow, m.err, m.buf = true, r, "", buf
		return
	}
	m.picking, m.err = true, "" // the dialog owns input until it closes
	go func() {
		val, ok, err := TextInput(r.label, buf, r.secret)
		a.mu.Lock()
		defer a.mu.Unlock()
		m.picking = false
		if err == nil && ok {
			err = r.save(strings.TrimSpace(val))
		}
		if err != nil {
			m.err = err.Error()
		}
	}()
}

// completeDir extends a typed path to the longest common prefix of matching folders.
// A leading ~ is expanded to the home folder.
func completeDir(p string) string {
	if strings.HasPrefix(p, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			p = home + p[1:]
		}
	}
	matches, _ := filepath.Glob(p + "*")
	var dirs []string
	for _, m := range matches {
		if st, err := os.Stat(m); err == nil && st.IsDir() {
			dirs = append(dirs, m)
		}
	}
	if len(dirs) == 0 {
		return p
	}
	pre := dirs[0]
	for _, d := range dirs[1:] {
		for !strings.HasPrefix(d, pre) {
			pre = pre[:len(pre)-1]
		}
	}
	if len(dirs) == 1 {
		pre += string(filepath.Separator)
	}
	return pre
}

// menuGeom is where the settings panel and its rows are, shared by drawing and mouse input.
type menuGeom struct{ px, pw, top, bottom, listTop, listBottom, lineH float64 }

// slider is the horizontal span of a slider row's bar, left of its value.
func (g menuGeom) slider() (x0, x1 float64) {
	x1 = g.px + g.pw - g.lineH*4.2
	return max(x1-g.lineH*6, g.px+g.pw/2), x1 // the right half: big text keeps it off its label
}

func (a *app) menuGeom() menuGeom {
	th := a.th
	pw := min(a.px(760), float64(a.w)-a.px(th.Pad*2))
	top, bottom := a.px(th.Pad), float64(a.h)-a.px(th.Pad)
	return menuGeom{px: (float64(a.w) - pw) / 2, pw: pw, top: top, bottom: bottom,
		listTop: top + a.px(56), listBottom: bottom - a.px(70), lineH: a.px(th.FontSize * 2)}
}

// menuMouse: hovering selects a row, the wheel moves through rows, a click does what Enter
// does (on a ‹ value ›, the half clicked picks the direction; on a folder, ✕ removes it), and a
// click outside the panel or the right button saves and closes.
func (a *app) menuMouse(rows []row, moveSel func(int)) {
	m := &a.menu
	_, wy := a.wheelSteps()
	for ; wy > 0; wy-- {
		moveSel(1)
	}
	for ; wy < 0; wy++ {
		moveSel(-1)
	}
	g := a.menuGeom()
	cx, cy := cursorPos()
	x, y := float64(cx), float64(cy)
	i := -1
	if x >= g.px && x < g.px+g.pw && y >= g.listTop && y < g.listBottom {
		if j := int((y - g.listTop + m.scroll) / g.lineH); j < len(rows) && !rows[j].header {
			i = j
		}
	}
	if a.cursorMoved() && i >= 0 {
		m.sel = i
	}
	if rightJustPressed() {
		a.menuBack()
		return
	}
	if !leftJustPressed() {
		return
	}
	if x < g.px || x >= g.px+g.pw || y < g.top || y >= g.bottom {
		a.closeMenu()
		return
	}
	if i < 0 {
		return
	}
	m.sel = i
	r := rows[i]
	right := g.px + g.pw - a.px(24) // values are right-aligned here
	sx0, sx1 := g.slider()
	switch {
	case r.slide != nil && x >= sx0-a.px(8) && x <= sx1+a.px(8):
		r.slide((x - sx0) / (sx1 - sx0))
	case r.slide != nil:
		r.step(1)
	case r.del != nil && x > right-a.px(40):
		r.del()
		m.sel = min(m.sel, len(a.menuRows())-1)
	case r.isDir:
		a.browse(r)
	case r.edit != nil:
		a.startEdit(r, *r.edit)
	case r.ok != nil:
		r.ok()
	case r.step != nil:
		vw, _ := measure(r.value, a.font)
		if x > g.px+g.pw/2 && x < right-vw/2 {
			r.step(-1) // left half of "‹ value ›"
		} else {
			r.step(1)
		}
	}
}

func (a *app) drawMenu(screen *ebiten.Image) {
	th, m := a.th, &a.menu
	rows := a.menuRows()
	vector.FillRect(screen, 0, 0, float32(a.w), float32(a.h), dim(th.Bg, 0xd0), false)

	g := a.menuGeom()
	pw, px, top, bottom := g.pw, g.px, g.top, g.bottom
	vector.FillRect(screen, float32(px), float32(top), float32(pw), float32(bottom-top), th.Panel, false)
	title := "Settings"
	if pages := a.menuPages(); m.page > 0 && m.page <= len(pages) {
		title += " › " + pages[m.page-1].title
	}
	a.drawText(screen, title, a.font, px+a.px(20), top+a.px(16), th.Accent)

	lineH, listTop, listBottom := g.lineH, g.listTop, g.listBottom
	// keep the selected row in view
	selY := float64(m.sel) * lineH
	if selY < m.scroll {
		m.scroll = selY
	} else if selY+lineH > m.scroll+(listBottom-listTop) {
		m.scroll = selY + lineH - (listBottom - listTop)
	}
	clip := screen.SubImage(rect(px, listTop, px+pw, listBottom)).(*ebiten.Image)
	for i, r := range rows {
		y := listTop + float64(i)*lineH - m.scroll
		if y+lineH < listTop || y > listBottom {
			continue
		}
		if r.header {
			a.drawText(clip, strings.ToUpper(r.label), a.small, px+a.px(20), y+a.px(10), th.Dim)
			continue
		}
		if i == m.sel {
			vector.FillRect(clip, float32(px+a.px(10)), float32(y), float32(pw-a.px(20)), float32(lineH-a.px(4)), th.TileSel, false)
			vector.FillRect(clip, float32(px+a.px(10)), float32(y), float32(a.px(3)), float32(lineH-a.px(4)), th.Accent, false)
		}
		label, value := r.label, r.value
		if r.del != nil && value == "" {
			value = "✕" // click to remove
		}
		if m.editing && i == m.sel {
			value = m.buf
			if r.secret {
				value = strings.Repeat("•", len([]rune(m.buf)))
			}
			value += "|"
			if r.isDir {
				label, value = value, ""
			}
		}
		a.drawText(clip, label, a.font, px+a.px(24), y+a.px(6), th.Text)
		vw, _ := measure(value, a.font)
		a.drawText(clip, value, a.font, px+pw-a.px(24)-vw, y+a.px(6), th.Dim)
		if r.slide != nil {
			x0, x1 := g.slider()
			cy, bh, kx := y+(lineH-a.px(4))/2, a.px(6), x0+(x1-x0)*r.frac
			fillRound(clip, x0, cy-bh/2, x1-x0, bh, bh/2, dim(th.Dim, 0x50))
			if kx > x0 {
				fillRound(clip, x0, cy-bh/2, kx-x0, bh, bh/2, th.Accent)
			}
			vector.FillCircle(clip, float32(kx), float32(cy), float32(a.px(9)), th.Accent, true)
			vector.FillCircle(clip, float32(kx), float32(cy), float32(a.px(4)), th.Panel, true)
		}
	}

	hint := "↑↓ move   Enter: change   ←→: cycle   Del: remove folder   Esc/right-click: back   Tab: save & close"
	if m.page == 0 {
		hint = "↑↓ move   Enter: open section   Esc/Tab: save & close"
	}
	if m.picking {
		hint = "Waiting for the dialog window…"
	} else if rows[m.sel].hint != "" && !m.editing {
		hint = rows[m.sel].hint
	} else if rows[m.sel].isDir && !m.editing {
		hint = "Enter: browse for a folder   E: type the path   Esc/Tab: save & close"
	}
	if hint = legend(hint); m.editing {
		hint = "Type, then Enter to save · Esc to cancel"
		if m.editRow.isDir {
			hint += " · Tab completes the path"
		}
	}
	if m.err != "" {
		a.drawText(screen, m.err, a.small, px+a.px(20), bottom-a.px(60), th.Accent)
	}
	hint = wrap(hint, a.small, pw-a.px(40)-a.barWidth(), 1)[0] // the touch bar sits over the panel's corner
	a.drawText(screen, hint, a.small, px+a.px(20), bottom-a.px(32), th.Dim)
}

func emulatorHint(host bool) string {
	if host {
		return "←→: auto, a RetroArch core, or an installed emulator app"
	}
	return "←→: auto, the standalone program below, an installed RetroArch core or emulator app"
}
