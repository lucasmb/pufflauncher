package ui

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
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
	icon         rune               // PromptFont picture before the label
	ok           func()             // Enter / A
	step         func(dir int)      // Left/Right: cycle a value
	del          func()             // Delete / X: remove a folder
	edit         *string            // Enter edits this text value
	secret       bool               // mask the value
	isDir        bool               // edit value is a folder path (Tab completes)
	isFile       bool               // edit value is a program's path: Enter opens the file dialog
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
	found       map[string]string   // auto-detected program paths by row label, see programRow
	capture     string              // action waiting for its new key or button; "" = none
	langs       []string            // language codes with files, see languages; nil until the menu shows them
	langNames   map[string]string
	customSys   string // system the Custom games page lists the games of
	libChanged  bool   // custom games changed: save library.json on close
	listN       int    // rows in the list of pages, which its panel is as tall as
	setup       bool   // opened with no game folders: the Get started page is listed
}

// page is one settings page: the top list shows their titles.
type page struct {
	title string
	icon  rune
	rows  []row
}

// menuRows are the rows on screen: the list of pages, or the open page's rows.
func (a *app) menuRows() []row {
	pages := a.menuPages()
	m := &a.menu
	if m.page == 0 || m.page > len(pages) {
		m.page = 0
		rows := []row{{label: tr("Sections"), header: true}}
		for i, p := range pages {
			rows = append(rows, row{label: p.title, icon: p.icon, value: "›", ok: func() {
				m.page, m.sel, m.scroll = i+1, firstRow(pages[i].rows), 0
			}})
		}
		rows = append(rows, row{label: "", header: true})
		if TextInput != nil && a.opened { // no keyboard to type a search on
			rows = append(rows, row{label: tr("Search"), icon: '🖹', value: a.query, ok: func() { a.closeMenu(); a.search() }})
		}
		rows = append(rows,
			row{label: tr("Rescan all systems"), icon: '🖬', ok: func() { a.closeMenu(); a.rescan("") }, hint: tr("Enter: find added and removed games · downloads nothing")},
			row{label: tr("Close"), icon: '💾', ok: a.closeMenu, hint: tr("Enter: save settings and close (also Esc / Tab)")},
			row{label: tr("Quit pufflauncher"), icon: '🚪', ok: func() { a.closeMenu(); a.quit = true }},
			row{label: "pufflauncher " + Version, header: true})
		m.listN = len(rows)
		return rows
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
	onOff := map[bool]string{true: tr("On"), false: tr("Off")}
	if a.menu.langs == nil { // read once per menu opening: rows are rebuilt every frame
		a.menu.langs, a.menu.langNames = languages(filepath.Dir(c.Path()))
	}
	codes, names := a.menu.langs, a.menu.langNames
	langLabel := tr("Language")
	if langLabel != "Language" { // findable by someone stuck in a language they can't read
		langLabel += " (Language)"
	}
	lang := row{label: langLabel, value: "‹ " + cmp.Or(names[c.Language], trf("system's (%s)", cmp.Or(names[systemLanguage()], "English"))) + " ›",
		hint: trf("←→: the language of the menus and messages · add your own in %s", filepath.Join(filepath.Dir(c.Path()), "lang")),
		step: func(d int) {
			c.Language = cycle(append([]string{""}, codes...), c.Language, d)
			setLanguage(c.Language, filepath.Dir(c.Path()))
			a.refilter() // the sort groups' names
		}}
	rows := []row{
		{label: tr("Appearance"), header: true},
		lang,
		{label: tr("Theme"), value: "‹ " + c.Theme + " ›", step: func(d int) {
			c.Theme = themes[(cur+d+len(themes))%len(themes)]
			a.applyTheme() // live preview behind the menu
		}},
	}
	if sys := a.system; sys != "" { // while a system is open: its own theme
		opts := append([]string{""}, themes...)
		own := c.SystemThemes[sys]
		rows = append(rows, row{label: trf("Theme for %s", a.sysInfo(sys).Label), value: "‹ " + cmp.Or(own, tr("same as above")) + " ›",
			hint: tr("←→: give this system its own theme, kept for next time"), step: func(d int) {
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
		rows = append(rows, row{label: trf("Game art (%s)", name), value: "‹ " + tr(artNames[a.th.Ring.Art]) + " ›",
			hint: tr("←→: the picture each game shows · turns its download on (Download missing media fetches it); a game without one shows its cover"),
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
					a.status = trf("%s pictures are downloaded by Download missing media; until then games show their cover", tr(artNames[art]))
				}
			}})
	}
	flipSort := func(int) { c.SortReverse = !c.SortReverse; a.setSort(a.sort) }
	rows = append(rows,
		row{label: tr("Search bar"), value: "‹ " + map[bool]string{true: tr("always shown"), false: tr("when searching")}[c.SearchBar] + " ›",
			hint: tr("←→ or Enter: keep it up, or show it only once you type or click the search button"),
			step: func(int) { c.SearchBar = !c.SearchBar }, ok: func() { c.SearchBar = !c.SearchBar }},
		row{label: tr("Sorting"), header: true},
		row{label: tr("Sort games by"), value: "‹ " + tr(sortNames[a.sort]) + " ›", hint: trf("←→: the library's order (also %s in a library) · favorites come first", hint("sort")),
			step: func(d int) { a.setSort(cycle(sorts, a.sort, d)) }},
		row{label: tr("Sort direction"), value: "‹ " + tr(sortWays[a.sort][boolInt(c.SortReverse)]) + " ›",
			hint: tr("←→ or Enter: the other way round · games without a year, rating… stay last"), step: flipSort, ok: func() { flipSort(0) }},
		row{label: tr("Show sort groups"), value: onOff[!c.HideSortKey], hint: tr("Enter: mark where each letter, year, genre… starts"),
			ok: func() { c.HideSortKey = !c.HideSortKey }},
		row{label: tr("Display"), header: true})
	zoomVal := fmt.Sprintf("%.0f%%", a.zoom()*100)
	if c.Zoom < 0 {
		zoomVal = trf("%s (theme)", zoomVal)
	}
	setZoom := func(z float64) { c.Zoom = min(max(z, 0), 1) }
	setText := func(k float64) { c.TextSize = min(max(k, 0.8), 2); a.scaleText() }
	rows = append(rows, []row{
		{label: tr("Library zoom"), value: zoomVal, frac: a.zoom(), slide: setZoom,
			hint: tr("←→ or click the bar: bigger or smaller games (100% = three to a row) · Ctrl+wheel in a library · Delete: the theme's own"),
			step: func(d int) { setZoom(math.Round(a.zoom()*10+float64(d)) / 10) },
			del:  func() { c.Zoom = -1 }},
		{label: tr("Text size"), value: fmt.Sprintf("%.0f%%", a.textK()*100), frac: (a.textK() - 0.8) / 1.2, slide: func(f float64) { setText(0.8 + 1.2*f) },
			hint: tr("←→ or click the bar: bigger or smaller text, apart from the zoom · Delete: the theme's own"),
			step: func(d int) { setText(math.Round(a.textK()*20+float64(d)) / 20) },
			del:  func() { c.TextSize = 0; a.scaleText() }},
		{label: tr("Start fullscreen"), value: onOff[c.Fullscreen], ok: func() {
			c.Fullscreen = !c.Fullscreen
			ebiten.SetFullscreen(c.Fullscreen)
		}},
		{label: tr("Sounds (menu blips, video sound)"), value: onOff[!c.Mute], ok: func() {
			c.Mute = !c.Mute
			a.stopPreview() // restarts with or without its sound
		}},
		{label: tr("Starting games"), header: true},
		{label: tr("Launch animation"), value: onOff[!c.NoLaunchAnim], hint: tr("Enter: the box opens and its disc goes in before a game starts · Off starts it at once"),
			ok: func() {
				c.NoLaunchAnim = !c.NoLaunchAnim
				a.applyTheme()
			}},
		{label: tr("Play games fullscreen (couch mode)"), value: onOff[c.PlayFullscreen], ok: func() {
			c.PlayFullscreen = !c.PlayFullscreen
		}},
	}...)
	if library.CoreRunner == "" { // a host's RetroArch (Android) can't be told to load a state
		rows = append(rows, row{label: tr("Continue from the latest save state"), value: "‹ " + tr(resumeNames[cmp.Or(c.Resume, "ask")]) + " ›",
			hint: tr("←→: when a game's newest save is a save state (or a ScummVM save): ask, always continue from it, or start the game as usual"),
			step: func(d int) { c.Resume = cycle(resumeModes, cmp.Or(c.Resume, "ask"), d) },
			ok:   func() { c.Resume = cycle(resumeModes, cmp.Or(c.Resume, "ask"), 1) }})
	}
	var pages []page
	if a.menu.setup { // until game folders are set: the rest repeats it
		pages = append(pages, page{tr("Get started"), '⚑', a.setupRows(lang)})
	}
	pages = append(pages, page{tr("Appearance"), '🖼', rows}, page{tr("Controls"), '\u243c', a.controlRows()})

	rows = a.dirRows(tr("Game folders (each holds scummvm/, dos/, snes/, psx/… as in ES-DE)"), &c.GameDirs, true)
	rows = append(rows, a.dirRows(tr("Art folders (covers, spines)"), &c.AssetDirs, false)...)
	rows = append(rows, a.dirRows(tr("Extra theme folders"), &c.ThemeDirs, false)...)
	var media string
	rows = append(rows, row{label: tr("Downloaded media"), header: true},
		row{label: cmp.Or(c.MediaDir, tr("art/ in the cache folder")), value: map[bool]string{true: tr("default"), false: "✕"}[c.MediaDir == ""], edit: &media, isDir: true,
			hint: tr("Enter: pick the folder new downloads go to (existing files are not moved)   Delete: back to the cache folder"),
			del:  func() { c.MediaDir = "" },
			commit: func(s string) error {
				abs, err := config.CleanDir(s)
				if err == nil {
					c.MediaDir = abs
				}
				return err
			}})

	pages = append(pages, page{tr("Folders"), '🖴', rows})
	pages = append(pages, page{tr("Emulators"), '🕹', a.emulatorRows()})
	if library.CoreRunner == "" { // a host (Android) runs no shell commands
		pages = append(pages, page{tr("Custom games"), '📝', a.customRows()})
	}

	rows = []row{
		{label: tr("Scrapers, in the order they are tried"), header: true},
	}
	sc := &c.Scrapers
	for i, n := range sc.Order {
		value := "‹ " + tr("move") + " ›"
		if why := scrape.NotReady(*sc, n); why != "" {
			value = tr(why) + "  " + value
		}
		rows = append(rows, row{label: fmt.Sprintf("%d. %s", i+1, n), value: value,
			hint: tr("←→: move this provider earlier / later in the order"),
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
		row{label: tr("Provider logins and keys"), header: true},
		row{label: tr("ScreenScraper user"), value: c.Scrapers.ScreenScraperUser, edit: &c.Scrapers.ScreenScraperUser},
		row{label: tr("ScreenScraper password"), value: mask(c.Scrapers.ScreenScraperPassword), edit: &c.Scrapers.ScreenScraperPassword, secret: true},
		row{label: tr("SteamGridDB API key"), value: mask(c.Scrapers.SteamGridDBKey), edit: &c.Scrapers.SteamGridDBKey, secret: true},
		row{label: tr("What to download"), header: true},
		row{label: tr("Box spines"), value: onOff[sc.Spines], ok: func() { sc.Spines = !sc.Spines }},
		row{label: tr("Manuals (PDF)"), value: onOff[sc.Manuals], ok: func() { sc.Manuals = !sc.Manuals }},
		row{label: tr("Video previews"), value: onOff[sc.Videos], ok: func() { sc.Videos = !sc.Videos }},
	)
	for _, e := range scrape.Extras {
		on := slices.Contains(sc.Extras, e.Name)
		rows = append(rows, row{label: trf("%s (ScreenScraper)", tr(e.Label)), value: onOff[on], ok: func() {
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
	again := trf("Download all media again for %s (%d games)", cmp.Or(label(sys), tr("all systems")), n)
	rows = []row{
		{label: tr("Which games"), header: true},
		{label: tr("System"), value: "‹ " + cmp.Or(label(sys), tr("all systems")) + " ›",
			hint: tr("←→: download media and rescan for every system, or just one"),
			step: func(d int) { a.menu.scrapeSys, m.confirm = cycle(targets, sys, d), "" }},
		{label: tr("Provider"), value: "‹ " + cmp.Or(sc.Use, tr("all, in order")) + " ›",
			hint: tr("←→: scrape with one provider, or all in the order below (the first that has a picture wins)"),
			step: func(d int) { sc.Use, m.confirm = uses[(useIdx+d+len(uses))%len(uses)], "" }},
		{label: tr("Media (online)"), header: true},
		{label: tr("Download missing box art and media"), ok: func() { a.closeMenu(); a.scrapeArt(sys, nil, false) },
			hint: tr("Enter: look up only what is still missing · never re-downloads · does not rescan")},
		{label: again, value: map[bool]string{true: tr("Enter again to start")}[m.confirm == again], ok: confirmed(again, func() { a.scrapeArt(sys, nil, true) }),
			hint: tr("Enter twice: look every game up again and replace its downloaded media (your own art folders stay) · uses your daily quota")},
		{label: tr("Download missing system logos"), ok: func() { a.closeMenu(); a.scrapeSystems(sys) },
			hint: tr("Enter: get ScreenScraper's logos for the systems page, without looking up any game (media downloads get them too)")},
	}
	if g := m.game; g != nil {
		one := trf("Download all media again for %s", g.Name)
		rows = append(rows, row{label: one, value: map[bool]string{true: tr("Enter again to start")}[m.confirm == one],
			ok:   confirmed(one, func() { a.scrapeArt(g.Sys(), g, true) }),
			hint: tr("Enter twice: look up the selected game again and replace its downloaded media, for all its versions")})
	}
	rows = append(rows,
		row{label: tr("Games (on disk)"), header: true},
		row{label: trf("Rescan %s", cmp.Or(label(sys), tr("all systems"))), ok: func() { a.closeMenu(); a.rescan(sys) },
			hint: tr("Enter: find added and removed games of the system picked above · downloads nothing")})
	pages = append(pages, page{tr("Media and scraping"), '🖧', append(rows, settings...)})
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
		name := trf("same as all %s games", label(sys))
		if own != "" {
			name = emulatorName(own, sys, a.coresOf(sys), a.appsOf(sys), c.Programs[sys] != "")
		}
		rows = append(rows, row{label: a.title(*g), header: true},
			row{label: tr("Run this game with"), value: "‹ " + name + " ›", hint: trf("%s · only this game", strings.Replace(emulatorHint(host), tr("auto"), tr("same as all games"), 1)),
				step: func(d int) {
					if v := cycle(options(sys), own, d); v != "" {
						c.GameEmulators[g.ID] = v
					} else {
						delete(c.GameEmulators, g.ID)
					}
				}})
	}
	if !host {
		rows = append(rows, row{label: tr("RetroArch"), header: true}, a.retroArchRow())
	}
	for _, sys := range a.present {
		cores, apps, cur := a.coresOf(sys), a.appsOf(sys), c.Emulators[sys]
		rows = append(rows,
			row{label: label(sys), header: true},
			row{label: tr("Run all games with"), value: "‹ " + emulatorName(cur, sys, cores, apps, c.Programs[sys] != "") + " ›",
				hint: trf("%s · applies to every %s game", emulatorHint(host), label(sys)),
				step: func(d int) { c.Emulators[sys] = cycle(options(sys), cur, d) }})
		if host {
			continue
		}
		if sys == library.ScummVM {
			rows = append(rows, a.scummvmRow(tr("Standalone program (also scans games)")))
			continue
		}
		var find func() string // what plays it while none is set: DOSBox for DOS; else nothing
		if sys == library.DOS {
			find = func() string { p, _ := scummvm.FindDOSBox(""); return p }
		}
		rows = append(rows, a.programRow(sys, tr("Standalone program"), c.Programs[sys], func(p string) {
			if p == "" {
				delete(c.Programs, sys)
			} else {
				c.Programs[sys] = p
			}
		}, find))
	}
	if len(a.present) == 0 {
		rows = append(rows, row{label: tr("No system folders found in your game folders yet"), header: true})
	}
	return rows
}

// setupRows is the Get started page, opened on its own while there are no games and no game
// folders: what must be set before the first scan.
func (a *app) setupRows(lang row) []row {
	c := a.cfg
	rows := append([]row{{label: tr("Welcome! Set these, then pick Done to find your games"), header: true}, lang},
		a.dirRows(tr("Game folders (each holds scummvm/, dos/, snes/, psx/… as in ES-DE)"), &c.GameDirs, true)...)
	if library.CoreRunner == "" { // else the host starts the emulators: no paths to set
		rows = append(rows, row{label: tr("Emulators"), header: true}, a.retroArchRow(), a.scummvmRow(tr("ScummVM program")))
	}
	return append(rows, row{label: "", header: true},
		row{label: tr("Done: find my games"), ok: a.closeMenu, hint: tr("Enter: save and look for games in the folders above · box art: Media and scraping section")})
}

func (a *app) retroArchRow() row {
	c := a.cfg
	return a.programRow("retroarch", tr("RetroArch program"), c.RetroArch, func(p string) { c.RetroArch = p },
		func() string { p, _ := scummvm.FindRetroArch(""); return p })
}

func (a *app) scummvmRow(label string) row {
	c := a.cfg
	return a.programRow(library.ScummVM, label, c.ScummVM, func(p string) { c.ScummVM = p },
		func() string { p, _ := scummvm.Find(""); return p })
}

// programRow edits a program's path (cur; set stores it): Enter picks the file, E types it,
// Delete goes back to auto. While none is set it shows what find, if any, detects (looked up once
// per menu opening under key: rows are rebuilt every frame).
func (a *app) programRow(key, label, cur string, set func(string), find func() string) row {
	if a.menu.found == nil {
		a.menu.found = map[string]string{}
	}
	p, ok := a.menu.found[key]
	if !ok && find != nil {
		p = find()
		a.menu.found[key] = p
	}
	value := tr("none: Enter to choose one")
	switch {
	case cur != "":
		value = cur + "  ✕"
	case p != "":
		value = trf("auto: %s", p)
	case find != nil:
		value = tr("not found: Enter to choose it")
	}
	r := row{label: label, value: value, edit: &cur, isFile: true,
		hint: tr("Enter: choose the program file (an AppImage works) · E: type its path · Delete: back to auto"),
		commit: func(s string) error {
			s, err := programPath(s)
			if err == nil {
				set(s)
			}
			return err
		}}
	if cur != "" {
		r.del = func() { set("") }
	}
	return r
}

// customRows is the Custom games page: systems made here ("steam"), listed on the systems page
// with no folder, and the custom games of one system, each started by a command of its own.
func (a *app) customRows() []row {
	c, m := a.cfg, &a.menu
	var games []library.Game
	if a.lib != nil {
		games = a.lib.Games
	}
	custom := func(g library.Game) bool { return g.Source == library.FromCustom }
	rows := []row{{label: tr("Custom systems"), header: true}}
	for i, s := range c.CustomSystems {
		rows = append(rows, row{label: label(s), hint: tr("Delete: remove this system once it has no custom games"), del: func() {
			if slices.ContainsFunc(games, func(g library.Game) bool { return custom(g) && g.Sys() == s }) {
				m.err = trf("Remove the games of %s first", label(s))
				return
			}
			c.CustomSystems = slices.Delete(slices.Clone(c.CustomSystems), i, i+1)
			a.refreshPresent()
		}})
	}
	var name string
	rows = append(rows, row{label: tr("+ Add system…"), edit: &name,
		hint: tr("Enter: name a system for games without a folder to scan (steam, pc…); it shows on the systems page"),
		commit: func(s string) error {
			if s == "" {
				return nil
			}
			if strings.ContainsAny(s, `/\:*?"<>|`) { // it names a folder in the media folder
				return errors.New(tr(`A system name can't hold / \ : * ? " < > |`))
			}
			for _, k := range library.Systems {
				if strings.EqualFold(k.Name, s) {
					s = k.Name // "Steam" is the steam system ES-DE knows, with its label and logo
				}
			}
			if strings.EqualFold(s, favSys) {
				return errors.New(tr("Favorites is taken: pick another name"))
			}
			if !slices.Contains(c.CustomSystems, s) {
				c.CustomSystems = append(c.CustomSystems, s)
			}
			m.customSys = s
			a.refreshPresent()
			return nil
		}})
	if len(a.present) == 0 {
		return append(rows, row{label: tr("Add a system above (or game folders) to add games to it"), header: true})
	}
	sys := m.customSys
	if !slices.Contains(a.present, sys) {
		sys = a.present[len(a.present)-1]
		if n := len(a.cfg.CustomSystems); n > 0 {
			sys = a.cfg.CustomSystems[n-1] // the newest custom system
		}
	}
	var newGame string
	rows = append(rows, row{label: tr("Custom games"), header: true},
		row{label: tr("System"), value: "‹ " + label(sys) + " ›", hint: tr("←→: the system whose custom games are listed below"),
			step: func(d int) { m.customSys = cycle(a.present, sys, d) }},
		row{label: trf("+ Add a game to %s…", label(sys)), edit: &newGame, hint: tr("Enter: type the game's name, then set its command below"),
			commit: func(s string) error {
				if s != "" && a.lib != nil {
					a.lib.AddCustom(sys, s)
					m.libChanged = true
				}
				return nil
			}})
	for _, g := range games {
		if !custom(g) || g.Sys() != sys {
			continue
		}
		id := g.ID
		// edit changes the game in the library: looked up again, as a rescan may have moved it
		edit := func(f func(*library.Game, string) error) func(string) error {
			return func(s string) error {
				p := a.lib.Find(id)
				if p == nil {
					return errors.New(tr("That game is gone"))
				}
				m.libChanged = true
				return f(p, s)
			}
		}
		dir := func(f func(*library.Game) *string) func(string) error {
			return edit(func(p *library.Game, s string) error {
				abs, err := config.CleanDir(s)
				if err == nil {
					*f(p) = abs
				}
				return err
			})
		}
		name, command, start, assets := g.Name, g.Command, g.Dir, g.Assets
		remove := trf("Remove %s", g.Name)
		rows = append(rows, row{label: g.Name, header: true},
			row{label: tr("Name"), value: g.Name, edit: &name, commit: edit(func(p *library.Game, s string) error {
				if s == "" {
					return errors.New(tr("A game needs a name"))
				}
				p.Name = s
				return nil
			})},
			row{label: tr("Command"), value: cmp.Or(command, tr("not set")), edit: &command,
				hint:   tr("Enter: the command line that starts it, run by the shell: steam steam://rungameid/1145360, ~/Games/Game.AppImage…"),
				commit: edit(func(p *library.Game, s string) error { p.Command = s; return nil })},
			row{label: tr("Start in folder"), value: cmp.Or(start, tr("any")), edit: &start, isDir: true,
				hint: tr("Enter: the folder the command runs in · E: type it · Delete: any"),
				del:  func() { edit(func(p *library.Game, _ string) error { p.Dir = ""; return nil })("") }, commit: dir(func(p *library.Game) *string { return &p.Dir })},
			row{label: tr("Pictures folder"), value: cmp.Or(assets, tr("none")), edit: &assets, isDir: true,
				hint: tr("Enter: a folder of its pictures, named by kind: cover, fanart, screenshot, logo, marquee (.png/.jpg), video.mp4 · Delete: none"),
				del:  func() { edit(func(p *library.Game, _ string) error { p.Assets = ""; return nil })("") }, commit: dir(func(p *library.Game) *string { return &p.Assets })},
			row{label: remove, value: map[bool]string{true: tr("Enter again to remove")}[m.confirm == remove], hint: tr("Enter twice: remove this custom game (its pictures stay)"),
				ok: func() {
					if m.confirm != remove {
						m.confirm = remove
						return
					}
					m.confirm, m.libChanged = "", true
					a.lib.Games = slices.DeleteFunc(a.lib.Games, func(g library.Game) bool { return g.ID == id })
					m.sel = min(m.sel, len(a.menuRows())-1)
				}})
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
		if library.CoreRunner != "" { // the host starts RetroArch: the cores it says are installed, else all it might have
			cs = library.SystemOf(sys).Cores
			if library.HostCores != nil {
				cs = library.HostCores(sys)
			}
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
		return tr("standalone program")
	case slices.Contains(apps, v) || desktop && slices.ContainsFunc(library.Apps[sys], func(a library.App) bool { return a.Name == v }):
		return trf("%s (app)", v)
	case v != "":
		return trf("%s (RetroArch)", coreName(v))
	case desktop && (sys == library.ScummVM || sys == library.DOS):
		return tr("auto: standalone program")
	case !desktop && len(apps) > 0 && len(library.Apps[sys]) > 0: // as library.Opts on a host
		return trf("auto: %s", trf("%s (app)", apps[0]))
	case len(cores) > 0:
		return trf("auto: %s", trf("%s (RetroArch)", coreName(cores[0])))
	case desktop && prog:
		return tr("auto: standalone program")
	case len(apps) > 0:
		return trf("auto: %s", trf("%s (app)", apps[0]))
	}
	return tr("auto: nothing installed")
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
	return append(rows, row{label: tr("+ Add folder…"), edit: &tmp, isDir: true, commit: func(s string) error {
		abs, err := config.CleanDir(s)
		if err != nil {
			return err
		}
		*list = config.AddDir(*list, abs)
		a.menu.dirsChanged = a.menu.dirsChanged || games
		return nil
	}})
}

// coreName shows a core path or name as its short name ("snes9x").
func coreName(p string) string {
	return strings.TrimSuffix(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), "_libretro")
}

// cycle steps cur through opts; a value not in opts (a typed path) restarts at the first.
// artNames label theme.RingArts in settings.
var artNames = map[string]string{"cover": n("Cover"), "box3d": n("3D box"), "disc": n("Cartridge / disc"), "logo": n("Title logo"),
	"titlescreen": n("Title screen"), "marquee": n("Marquee")}

// resumeModes are config.Resume's values, in settings order, and resumeNames their names.
var (
	resumeModes = []string{"ask", "always", "off"}
	resumeNames = map[string]string{"ask": n("ask"), "always": n("always"), "off": n("off")}
)

func cycle(opts []string, cur string, d int) string {
	i := max(slices.Index(opts, cur), 0)
	return opts[(i+d+len(opts))%len(opts)]
}

// programPath checks a program's path from settings: "" (auto), or a program file. A macOS
// .app is its program inside; an AppImage not yet marked runnable is made runnable (chmod +x).
func programPath(s string) (string, error) {
	if s = config.ExpandHome(s); s == "" {
		return "", nil
	}
	if strings.HasSuffix(strings.TrimRight(s, "/"), ".app") {
		if ps, _ := filepath.Glob(filepath.Join(s, "Contents", "MacOS", "*")); len(ps) > 0 {
			s = ps[0]
		}
	}
	st, err := os.Stat(s)
	if err != nil || st.IsDir() {
		return "", errors.New(tr("no file at that path (leave empty for auto)"))
	}
	if runtime.GOOS == "windows" || st.Mode()&0o111 != 0 {
		return s, nil
	}
	if !strings.EqualFold(filepath.Ext(s), ".appimage") {
		return "", errors.New(trf("%s is not a program: make it runnable (chmod +x) or pick another", filepath.Base(s)))
	}
	if err := os.Chmod(s, st.Mode()|0o100); err != nil { // the owner may run it: the user picked it to run
		return "", err
	}
	slog.Info("made AppImage runnable", "path", s)
	return s, nil
}

func mask(s string) string {
	if s == "" {
		return ""
	}
	return strings.Repeat("•", 8)
}

func (a *app) openMenu() {
	a.menu = menu{open: true, sel: 1, scrapeSys: a.system, customSys: a.system, setup: len(a.cfg.GameDirs) == 0}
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
		a.status = trf("Could not save settings: %s", err)
		return
	}
	slog.Info("settings saved", "path", a.cfg.Path())
	a.status = trf("Settings saved to %s", a.cfg.Path())
	if a.menu.libChanged {
		if err := a.lib.Save(); err != nil {
			a.status = trf("Could not save the library: %s", err)
		}
		a.reorder()
	}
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
	case in.ok && (r.isDir || r.isFile):
		a.browse(r)
	case inpututil.IsKeyJustPressed(ebiten.KeyE) && (r.isDir || r.isFile): // type the path instead of browsing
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
	rows := []row{{label: tr("Keyboard and gamepad"), header: true}}
	for _, act := range actions {
		v := strings.Join(append(binds[act.name].shownKeys(), binds[act.name].shownPad()...), "  ·  ")
		if m.capture == act.name {
			v = tr("press a key or gamepad button…")
		}
		rows = append(rows, row{label: tr(act.label), value: v,
			hint: tr("Enter: press its new key or button (replaces its keys, or its buttons)   Delete: back to default"),
			ok:   func() { m.capture, m.err = act.name, "" },
			del: func() {
				delete(c.Controls, act.name)
				_ = applyControls(c.Controls) // c.Controls only holds names it wrote itself
			}})
	}
	rows = append(rows, row{label: "", header: true}, row{label: tr("Reset all to defaults"), ok: func() {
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
	case inpututil.IsKeyJustPressed(ebiten.KeyTab) && (m.editRow.isDir || m.editRow.isFile):
		m.buf = completePath(m.buf, m.editRow.isFile)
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

// completePath extends a typed path to the longest common prefix of matching folders (files:
// and files). A leading ~ is expanded to the home folder.
func completePath(p string, files bool) string {
	p = config.ExpandHome(p)
	matches, _ := filepath.Glob(p + "*")
	var dirs []string
	isDir := map[string]bool{}
	for _, m := range matches {
		if st, err := os.Stat(m); err == nil && (st.IsDir() || files) {
			dirs = append(dirs, m)
			isDir[m] = st.IsDir()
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
	if len(dirs) == 1 && isDir[pre] {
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
	lineH, head, foot := a.px(th.FontSize*2), a.px(56), a.px(70)
	if a.menu.page == 0 { // the list of pages: roomier rows in a narrower panel no taller than they need
		lineH, pw = a.px(th.FontSize*2.6), min(a.px(620), pw)
		spare := max(bottom-top-head-foot-float64(a.menu.listN)*lineH, 0)
		top, bottom = top+spare/2, bottom-spare/2
	}
	return menuGeom{px: (float64(a.w) - pw) / 2, pw: pw, top: top, bottom: bottom, listTop: top + head, listBottom: bottom - foot, lineH: lineH}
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
	case r.isDir || r.isFile:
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
	fillRound(screen, px, top, pw, bottom-top, a.px(16), th.Panel)
	strokeRound(screen, px, top, pw, bottom-top, a.px(16), a.px(1), dim(th.Accent, 0x40))
	title := tr("Settings")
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
		ty := y + (lineH-a.px(4)-a.px(th.FontSize*1.25))/2 // the text, in the middle of the row
		if r.header {                                      // a small label and a hairline after it, as the info pane's headings
			hx, ly := px+a.px(20), y+lineH/2
			if r.label != "" {
				l := strings.ToUpper(r.label)
				lw, lh := measure(l, a.small)
				a.drawText(clip, l, a.small, hx, ly-lh/2, th.Accent)
				hx += lw + a.px(10)
			}
			if lw := px + pw - a.px(20) - hx; lw > 0 {
				vector.FillRect(clip, float32(hx), float32(ly), float32(lw), float32(a.px(1)), dim(th.Accent, 0x40), false)
			}
			continue
		}
		if i == m.sel {
			fillRound(clip, px+a.px(10), y, pw-a.px(20), lineH-a.px(4), a.px(8), th.TileSel)
			fillRound(clip, px+a.px(10), y+lineH*0.2, a.px(4), lineH*0.6-a.px(4), a.px(2), th.Accent)
		}
		lx := px + a.px(24)
		if r.icon != 0 {
			s, col := a.px(th.FontSize*1.3), th.Dim
			if i == m.sel {
				col = th.Accent
			}
			drawIcon(clip, r.icon, lx+s/2+a.px(4), y+(lineH-a.px(4))/2, s, col)
			lx += s + a.px(20)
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
			if r.isDir || r.isFile {
				label, value = value, ""
			}
		}
		a.drawText(clip, label, a.font, lx, ty, th.Text)
		vw, _ := measure(value, a.font)
		a.drawText(clip, value, a.font, px+pw-a.px(24)-vw, ty, th.Dim)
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

	hint := tr("↑↓ move   Enter: change   ←→: cycle   Del: remove folder   Esc/right-click: back   Tab: save & close")
	if m.page == 0 {
		hint = tr("↑↓ move   Enter: open section   Esc/Tab: save & close")
	}
	if m.picking {
		hint = tr("Waiting for the dialog window…")
	} else if rows[m.sel].hint != "" && !m.editing {
		hint = rows[m.sel].hint
	} else if rows[m.sel].isDir && !m.editing {
		hint = tr("Enter: browse for a folder   E: type the path   Esc/Tab: save & close")
	}
	if hint = legend(hint); m.editing {
		hint = tr("Type, then Enter to save · Esc to cancel")
		if m.editRow.isDir || m.editRow.isFile {
			hint = tr("Type, then Enter to save · Esc to cancel · Tab completes the path")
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
		return tr("←→: auto, an installed RetroArch core (one shows once it has been played or updated in RetroArch), or an installed emulator app")
	}
	return tr("←→: auto, the standalone program below, an installed RetroArch core or emulator app")
}
