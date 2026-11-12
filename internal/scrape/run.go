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

// Dir is where downloaded art goes; the UI and art lookup search it after the user's art folders.
func Dir(cacheDir string) string { return filepath.Join(cacheDir, "art") }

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
// for in artDirs and the download dir. progress is called after each game it looked up.
// shortcut: games nobody has a cover/spine for are re-queried every run; remember misses if runs get slow.
func Missing(ctx context.Context, games []library.Game, artDirs []string, cacheDir string, providers []Provider,
	want Need, progress func(done, total int, g library.Game, err error)) (found int) {
	dir := Dir(cacheDir)
	dirs := append(append([]string(nil), artDirs...), dir)
	var can Need
	for _, p := range providers {
		can = can.or(p.Supplies())
	}
	want.Cover, want.Info = true, true
	var todo []library.Game
	var needs []Need
	queued := map[string]bool{} // art keys: other versions of a game share its media
	for _, g := range games {
		if queued[library.ArtKey(g)] || g.Missing {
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
			Cover:  c == "",
			Spine:  s == "",
			Manual: !checked.Manual && Media(dir, g, "manual") == "",
			Video:  !checked.Video && Media(dir, g, "video") == "",
			Info:   !checked.Info || in.Version < infoVersion,
			Extras: extras,
		}.and(want).and(can)
		if n.any() {
			queued[library.ArtKey(g)] = true
			todo = append(todo, g)
			needs = append(needs, n)
		}
	}
	for i, g := range todo {
		if ctx.Err() != nil {
			break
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

// Want is the optional media the user asked for in settings.
func Want(s config.Scrapers) Need {
	return Need{Spine: s.Spines, Manual: s.Manuals, Video: s.Videos, Extras: ExtraBits(s.Extras)}
}
