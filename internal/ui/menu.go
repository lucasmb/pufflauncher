package ui

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/config"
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
}

type menu struct {
	open        bool
	sel         int
	scroll      float64
	editing     bool
	picking     bool // native folder dialog is open
	buf, err    string
	editRow     row
	dirsChanged bool // game folders changed: rescan on close
}

func (a *app) menuRows() []row {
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
		{label: "Start fullscreen", value: onOff[c.Fullscreen], ok: func() {
			c.Fullscreen = !c.Fullscreen
			ebiten.SetFullscreen(c.Fullscreen)
		}},
		{label: "Play games fullscreen (couch mode)", value: onOff[c.PlayFullscreen], ok: func() {
			c.PlayFullscreen = !c.PlayFullscreen
		}},
		{label: "Window icon (PNG/JPG)", value: cmp.Or(c.Icon, "default"), edit: &c.Icon,
			hint: "Enter: type an image path (empty = default icon)", commit: func(s string) error {
				old := c.Icon
				c.Icon = s
				if err := a.applyIcon(); err != nil {
					c.Icon = old
					return err
				}
				return nil
			}},
	}
	rows = append(rows, a.dirRows("Game folders", &c.GameDirs, true)...)
	rows = append(rows, a.dirRows("Art folders (covers, spines)", &c.AssetDirs, false)...)
	rows = append(rows, a.dirRows("Extra theme folders", &c.ThemeDirs, false)...)

	auto := "auto"
	if p, err := scummvm.Find(""); err == nil {
		auto = "auto: " + p
	}
	rows = append(rows,
		row{label: "ScummVM", header: true},
		row{label: "Program path", value: cmp.Or(c.ScummVM, auto), edit: &c.ScummVM, commit: fileCheck(&c.ScummVM)},
		row{label: "Run games with", value: "‹ " + map[bool]string{true: "RetroArch (ScummVM core)", false: "ScummVM"}[c.Runner == "retroarch"] + " ›",
			hint: "←→: play with standalone ScummVM or RetroArch's ScummVM core (scanning still uses ScummVM)",
			step: func(int) {
				if c.Runner == "retroarch" {
					c.Runner = ""
				} else {
					c.Runner = "retroarch"
				}
			}},
		row{label: "RetroArch path", value: cmp.Or(c.RetroArch, "auto"), edit: &c.RetroArch, commit: fileCheck(&c.RetroArch)},
		row{label: "ScummVM core path", value: cmp.Or(c.RetroArchCore, "auto"), edit: &c.RetroArchCore, commit: fileCheck(&c.RetroArchCore)},
		row{label: "Scrapers, in the order they are tried", header: true},
	)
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
	rows = append(rows,
		row{label: "Scrape with", value: "‹ " + cmp.Or(sc.Use, "all, in order") + " ›",
			hint: "←→: pick one provider or all · one provider only fills gaps, it never replaces art",
			step: func(d int) { sc.Use = uses[(useIdx+d+len(uses))%len(uses)] }},
		row{label: "", header: true},
		row{label: "Download missing media", ok: func() { a.closeMenu(); a.scrapeArt() }},
		row{label: "Rescan games now", ok: func() { a.closeMenu(); a.rescan() }},
		row{label: "Close", ok: a.closeMenu},
		row{label: "Quit pufflauncher", ok: func() { a.closeMenu(); a.quit = true }},
	)
	return rows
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
	a.menu = menu{open: true, sel: 1}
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
	if a.menu.dirsChanged {
		a.rescan()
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
	case in.menu || in.back:
		a.closeMenu()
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
		m.editing, m.editRow, m.err, m.buf = true, r, "", ""
	case in.ok && r.edit != nil:
		m.editing, m.editRow, m.err = true, r, ""
		m.buf = *r.edit
	case in.ok && r.ok != nil:
		r.ok()
	case in.ok && r.step != nil:
		r.step(1)
	default:
		a.menuMouse(rows, moveSel)
	}
}

func (a *app) updateEdit() {
	m := &a.menu
	m.buf += string(ebiten.AppendInputChars(nil))
	switch {
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight):
		m.editing = false // clicking away cancels the edit
	case held(ebiten.KeyBackspace) && m.buf != "":
		r := []rune(m.buf)
		m.buf = string(r[:len(r)-1])
	case inpututil.IsKeyJustPressed(ebiten.KeyTab) && m.editRow.isDir:
		m.buf = completeDir(m.buf)
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		m.editing = false
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		val := strings.TrimSpace(m.buf)
		if m.editRow.commit != nil {
			if err := m.editRow.commit(val); err != nil {
				m.err = err.Error()
				return
			}
		} else {
			*m.editRow.edit = val
		}
		m.editing = false
	}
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
	cx, cy := ebiten.CursorPosition()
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
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		a.closeMenu()
		return
	}
	if !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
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
	switch {
	case r.del != nil && x > right-a.px(40):
		r.del()
		m.sel = min(m.sel, len(a.menuRows())-1)
	case r.isDir:
		a.browse(r)
	case r.edit != nil:
		m.editing, m.editRow, m.err, m.buf = true, r, "", *r.edit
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
	a.drawText(screen, "Settings", a.font, px+a.px(20), top+a.px(16), th.Accent)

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
	}

	hint := "↑↓ move   Enter: change   ←→: cycle   Del: remove folder   Esc/Tab: save & close"
	if m.picking {
		hint = "Choose a folder in the dialog window…"
	} else if rows[m.sel].hint != "" && !m.editing {
		hint = rows[m.sel].hint
	} else if rows[m.sel].isDir && !m.editing {
		hint = "Enter: browse for a folder   E: type the path   Esc/Tab: save & close"
	}
	if m.editing {
		hint = "Type, then Enter to save · Esc to cancel"
		if m.editRow.isDir {
			hint += " · Tab completes the path"
		}
	}
	if m.err != "" {
		a.drawText(screen, m.err, a.small, px+a.px(20), bottom-a.px(60), th.Accent)
	}
	a.drawText(screen, hint, a.small, px+a.px(20), bottom-a.px(32), th.Dim)
}
