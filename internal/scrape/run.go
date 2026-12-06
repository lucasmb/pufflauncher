package scrape

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"

	"github.com/lucasmb/pufflauncher/internal/art"
	"github.com/lucasmb/pufflauncher/internal/config"
	"github.com/lucasmb/pufflauncher/internal/library"
)

// Dir is where downloaded media goes: the media_dir setting, else the cache folder's art/.
// The UI and art lookup search it after the user's art folders.
func Dir(c *config.Config, cacheDir string) string {
	if c != nil && c.MediaDir != "" {
		return c.MediaDir
	}
	return filepath.Join(cacheDir, "art")
}

// Dirs are the folders art is looked for in: the user's art folders, then the download folder
// dir (once, though it may be an art folder too: every folder costs a listing per game).
func Dirs(artDirs []string, dir string) []string {
	ds := slices.DeleteFunc(slices.Clone(artDirs), func(d string) bool { return filepath.Clean(d) == filepath.Clean(dir) })
	return append(ds, dir)
}

// Providers returns the providers to scrape with: s.Use alone, or all of them in
// s.Order. Providers missing their keys are left out.
func Providers(s config.Scrapers, cacheDir string) []Provider {
	var ps []Provider
	for _, n := range config.NormOrder(s.Order) {
		if s.Use != "" && n != s.Use {
			continue
		}
		if p := newProvider(n, s, cacheDir); p != nil {
			ps = append(ps, p)
		}
	}
	return ps
}

// NotReady says why provider name can't be used yet, or "" if it can.
func NotReady(s config.Scrapers, name string) string {
	switch {
	case newProvider(name, s, "") != nil:
		return ""
	case name == "screenscraper":
		return "no developer ID in this build"
	}
	return "needs API key"
}

func newProvider(name string, s config.Scrapers, cacheDir string) Provider {
	switch {
	case name == "libretro":
		return NewLibretro(cacheDir)
	case name == "screenscraper":
		if id, _ := devCreds(); id == "" {
			return nil
		}
		return NewScreenScraper(s.ScreenScraperUser, s.ScreenScraperPassword)
	case name == "steamgriddb" && s.SteamGridDBKey != "":
		return NewSteamGridDB(s.SteamGridDBKey)
	}
	return nil
}

// Missing downloads media for every game that lacks some: a cover always, plus spines,
// manuals, videos and extra images as want says, and game info when a provider offers it. Art is looked
// for in artDirs and the download folder dir (see Dir). force asks for everything again,
// whatever the game has, replacing the downloaded files (art in the user's own folders stays). start is called before each game is looked up (done
// games so far) and progress after it; either may be nil. What every provider was
// asked for and had none of is not asked again (see Info.Checked), except with force.
func Missing(ctx context.Context, games []library.Game, artDirs []string, dir string, providers []Provider,
	want Need, force bool, start func(done, total int, g library.Game), progress func(done, total int, g library.Game, err error)) (found int) {
	dirs := Dirs(artDirs, dir)
	var can Need
	for _, p := range providers {
		can = can.or(p.Supplies())
	}
	want.Cover, want.Info = true, true
	var todo []library.Game
	var needs []Need
	queued := map[string]bool{} // media names: two games in one file (a ScummVM folder) share it
	for _, g := range games {
		if queued[g.Sys()+"/"+library.MediaName(g)] || g.Missing {
			continue
		}
		c, s := art.Find(g, dirs)
		in := LoadInfo(dir, g)
		checked := in.Checked
		var extras uint32
		for i, e := range Extras {
			if checked.Extras&(1<<i) == 0 && !slices.ContainsFunc(dirs, func(d string) bool { return Media(d, g, e.Name) != "" }) {
				extras |= 1 << i
			}
		}
		n := Need{
			Cover:  c == "" && !checked.Cover,
			Spine:  s == "" && !checked.Spine,
			Manual: !checked.Manual && !slices.ContainsFunc(dirs, func(d string) bool { return Media(d, g, "manual") != "" }),
			Video:  !checked.Video && !slices.ContainsFunc(dirs, func(d string) bool { return Media(d, g, "video") != "" }),
			Info:   !checked.Info || in.Version < infoVersion,
			Extras: extras,
		}
		if force { // everything again: each file is replaced only once its new copy is in
			n = Need{true, true, true, true, true, 1<<len(Extras) - 1}
		}
		n = n.and(want).and(can)
		if n.any() {
			queued[g.Sys()+"/"+library.MediaName(g)] = true
			todo = append(todo, g)
			needs = append(needs, n)
		}
	}
	for i, g := range todo {
		if ctx.Err() != nil {
			break
		}
		if start != nil {
			start(i, len(todo), g)
		}
		got, err := Game(ctx, g, needs[i], providers, dir)
		if got.any() {
			found++
		}
		if err != nil {
			slog.Warn("scrape", "game", g.Name, "wanted", needs[i], "got", got, "err", err)
		} else {
			slog.Info("scrape", "game", g.Name, "wanted", needs[i], "got", got)
		}
		if progress != nil {
			progress(i+1, len(todo), g, err)
		}
	}
	return found
}

// SystemLogos downloads the logos of systems that lack one into dir, if ScreenScraper is
// among providers; see ScreenScraper.SystemLogos.
func SystemLogos(ctx context.Context, providers []Provider, systems []string, dir string) (int, error) {
	for _, p := range providers {
		if ss, ok := p.(*ScreenScraper); ok {
			return ss.SystemLogos(ctx, systems, dir)
		}
	}
	return 0, nil
}

// Want is the optional media the user asked for in settings.
func Want(s config.Scrapers) Need {
	return Need{Spine: s.Spines, Manual: s.Manuals, Video: s.Videos, Extras: ExtraBits(s.Extras)}
}
