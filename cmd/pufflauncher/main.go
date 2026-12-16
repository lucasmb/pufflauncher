// Command pufflauncher is a frontend for ScummVM, DOSBox and RetroArch (SNES):
//
//	pufflauncher                open the game browser window
//	(game folders hold scummvm/, dos/ and snes/ subfolders, one per system)
//	pufflauncher add <dir>...   add game folders and rescan
//	pufflauncher scan           rescan game folders and scummvm targets
//	pufflauncher list           list games
//	pufflauncher scrape [-system NAME] [provider]  download missing box art, manuals, videos and info
//	pufflauncher pack <src>...  convert game folders/archives to .sqsh images
//	pufflauncher migrate-media [-n] [DIR]  move media of older versions into <system>/<kind>/ folders (docs/MEDIA.md)
//	pufflauncher import-esde [-n] [-link|-copy] <ES-DE dir>  take ES-DE's game info (and media) into the media folder
//	pufflauncher run [-extract] <id>
//	pufflauncher version      print the version
//	pufflauncher -dev localhost:6060  developer mode: debug log on stderr too, a frame, CPU
//	                            and memory overlay, and pprof at http://localhost:6060/debug/pprof/
//
// Settings live in config.toml in the config dir (see `pufflauncher -h`).
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	_ "net/http/pprof" // served only with -dev
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/lucasmb/pufflauncher/internal/config"
	"github.com/lucasmb/pufflauncher/internal/library"
	"github.com/lucasmb/pufflauncher/internal/mount"
	"github.com/lucasmb/pufflauncher/internal/pack"
	"github.com/lucasmb/pufflauncher/internal/scrape"
	"github.com/lucasmb/pufflauncher/internal/scummvm"
	"github.com/lucasmb/pufflauncher/internal/ui"
)

// version is set at build time: -ldflags '-X main.version=v1.2.3' (see Makefile).
var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pufflauncher:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "version" {
		fmt.Println("pufflauncher", version)
		return nil
	}
	conf, cache, err := library.Dirs()
	if err != nil {
		return err
	}
	fl := flag.NewFlagSet("pufflauncher", flag.ExitOnError)
	binFlag := fl.String("scummvm", "", "path to the scummvm binary (overrides config.toml)")
	extract := fl.Bool("extract", false, "run: extract archives instead of mounting them")
	dev := fl.String("dev", "", "developer mode: debug log also on stderr, a frame/CPU/memory overlay and pprof on this address (localhost:6060)")
	fl.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: pufflauncher [-scummvm PATH] [-dev localhost:6060] [add <dir>... | scan | list | scrape [-system NAME] [provider] | run [-extract] <id> | pack [-comp zstd|xz|gzip] [-o DIR] [-f] <folder|archive>... | migrate-media [-n] [DIR] | import-esde [-n] [-link|-copy] <ES-DE dir> | version]")
		fmt.Fprintln(os.Stderr, "config:", conf)
	}
	fl.Parse(args)
	var mirror io.Writer
	if *dev != "" {
		os.Setenv("PUFFLAUNCHER_LOG", "debug")
		mirror, ui.DevHUD = os.Stderr, true
		go func() { slog.Error("pprof", "err", http.ListenAndServe(*dev, nil)) }()
	}
	if f, err := library.OpenLog(cache, mirror); err != nil {
		fmt.Fprintln(os.Stderr, "pufflauncher: no log file:", err) // keep going, logging to stderr
	} else {
		defer f.Close()
	}
	slog.Info("start", "args", args, "config", conf, "cache", cache)
	mount.Cleanup() // mounts left by a run that was killed mid-game

	cfg, existed, err := config.Load(conf)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Join(conf, "config.toml"), err) // cfg is nil here
	}
	lib, err := library.Load(conf, cache)
	if err != nil {
		return err
	}
	if !existed || len(lib.Roots) > 0 { // first run, or migrate folders from older library.json
		for _, r := range lib.Roots {
			cfg.GameDirs = config.AddDir(cfg.GameDirs, r)
		}
		lib.Roots = nil
		if err := cfg.Save(); err != nil {
			return err
		}
		if err := lib.Save(); err != nil { // drop legacy roots so removed folders stay removed
			return err
		}
	}
	if fl.NArg() == 0 {
		ui.Version = version
		return ui.Run(lib, cfg, *binFlag)
	}
	findBin := func() (string, error) { return scummvm.Find(cmp.Or(*binFlag, cfg.ScummVM)) }
	cmd, rest := fl.Arg(0), fl.Args()[1:]
	switch cmd {
	case "add":
		for _, d := range rest {
			abs, err := config.CleanDir(d)
			if err != nil {
				return err
			}
			cfg.GameDirs = config.AddDir(cfg.GameDirs, abs)
		}
		if err := cfg.Save(); err != nil {
			return err
		}
		fallthrough
	case "scan":
		bin, err := findBin()
		if err != nil { // DOS and SNES games scan without it
			fmt.Fprintln(os.Stderr, "warning:", err, "(skipping ScummVM detection)")
		}
		lib.OnScan = func(p string) { slog.Debug("scan", "path", p) }
		skipped, err := lib.Scan(bin, cfg.GameDirs)
		if err != nil {
			slog.Error("scan failed", "err", err)
			return err
		}
		for _, d := range skipped {
			fmt.Fprintf(os.Stderr, "warning: %s has no scummvm/, dos/ or snes/ folder; put its games in one\n", d)
		}
		slog.Info("scan", "games", len(lib.Games), "dirs", cfg.GameDirs)
		fmt.Printf("%d games\n", len(lib.Games))
		return lib.Save()
	case "scrape":
		sf := flag.NewFlagSet("scrape", flag.ExitOnError)
		sys := sf.String("system", "", "only games of this system (its folder name: scummvm, snes, psx…)")
		force := sf.Bool("force", false, "download everything again, replacing what was downloaded before")
		one := sf.String("game", "", "only this game (its id, see `list`)")
		sf.Parse(rest)
		if sf.NArg() > 0 { // `scrape <provider>` uses just that one this time
			cfg.Scrapers.Use = sf.Arg(0)
		}
		games := lib.Games
		if *sys != "" || *one != "" {
			games = slices.DeleteFunc(slices.Clone(lib.Games), func(g library.Game) bool {
				return *sys != "" && g.Sys() != *sys || *one != "" && g.ID != *one
			})
		}
		providers := scrape.Providers(cfg.Scrapers, cache)
		if len(providers) == 0 {
			if !slices.Contains(config.ProviderNames, cfg.Scrapers.Use) {
				return fmt.Errorf("unknown provider %q (choose from %v)", cfg.Scrapers.Use, config.ProviderNames)
			}
			return fmt.Errorf("can't scrape with %s: %s", cfg.Scrapers.Use, scrape.NotReady(cfg.Scrapers, cfg.Scrapers.Use))
		}
		var systems []string
		for _, g := range games {
			if !slices.Contains(systems, g.Sys()) {
				systems = append(systems, g.Sys())
			}
		}
		if n, err := scrape.SystemLogos(context.Background(), providers, systems, scrape.Dir(cfg, cache)); err != nil {
			fmt.Println("system logos:", err)
		} else if n > 0 {
			fmt.Printf("downloaded %d system logos\n", n)
		}
		found := scrape.Missing(context.Background(), games, cfg.AssetDirs, scrape.Dir(cfg, cache), providers, scrape.Want(cfg.Scrapers), *force, nil,
			func(done, total int, g library.Game, err error) {
				fmt.Printf("[%d/%d] %s", done, total, g.Name)
				if err != nil {
					fmt.Printf("  (%v)", err)
				}
				fmt.Println()
			})
		fmt.Printf("found media for %d games, saved in %s\n", found, scrape.Dir(cfg, cache))
		return nil
	case "migrate-media", "tidy-media": // tidy-media: its old name
		tf := flag.NewFlagSet("migrate-media", flag.ExitOnError)
		dry := tf.Bool("n", false, "only say what would move")
		tf.Parse(rest)
		dir := cmp.Or(tf.Arg(0), scrape.Dir(cfg, cache))
		r, err := scrape.Migrate(dir, lib.Games, *dry)
		verb := "moved"
		if *dry {
			verb = "would move"
		}
		fmt.Printf("%s: %s %d files into <system>/<kind>/ folders, plus %d more for other versions (%d MB copied; hard links take none); %d left: already there\n",
			dir, verb, r.Moved, r.Shared, r.Bytes>>20, r.Kept)
		return err
	case "import-esde":
		ef := flag.NewFlagSet("import-esde", flag.ExitOnError)
		dry := ef.Bool("n", false, "only say what would be done")
		link := ef.Bool("link", false, "also bring ES-DE's media as symbolic links (Linux, macOS)")
		cp := ef.Bool("copy", false, "also bring ES-DE's media as hard links where possible, else copies")
		ef.Parse(rest)
		if ef.NArg() != 1 || *link && *cp {
			return fmt.Errorf("usage: pufflauncher import-esde [-n] [-link|-copy] <ES-DE folder, e.g. ~/ES-DE>")
		}
		mode := map[bool]string{true: "link"}[*link] + map[bool]string{true: "copy"}[*cp]
		dir := scrape.Dir(cfg, cache)
		r, err := scrape.ImportESDE(ef.Arg(0), dir, lib.Games, mode, *dry)
		fmt.Printf("%s: info for %d games, %d media files (%s), %d left: already there\n", dir, r.Info, r.Media, cmp.Or(mode, "none asked"), r.Kept)
		return err
	case "pack":
		return packCmd(rest)
	case "list":
		for _, g := range lib.Games {
			name := g.Name
			if g.Group != "" {
				name = g.Group + "/" + name
			}
			if g.Missing {
				name += "  (missing: not found by the last scan)"
			}
			fmt.Printf("%-32s %-8s %-8s %s\n", g.ID, g.Sys(), g.Source, name)
		}
		return nil
	case "run":
		// allow `run -extract <id>` as well as `-extract run <id>`
		rf := flag.NewFlagSet("run", flag.ExitOnError)
		rf.BoolVar(extract, "extract", *extract, "extract instead of mounting")
		rf.Parse(rest)
		if rf.NArg() != 1 {
			return fmt.Errorf("run needs one game id (see `pufflauncher list`)")
		}
		g := lib.Find(rf.Arg(0))
		if g == nil {
			return fmt.Errorf("unknown game %q", rf.Arg(0))
		}
		var o library.LaunchOpts
		if g.Source != library.FromCustom { // a custom game runs its own command
			if o, err = library.Opts(cfg, g.Sys(), g.ID); err != nil {
				return err
			}
		}
		o.ForceExtract, o.Extra = *extract, launchArgs(cfg)
		o.Progress = func(n string) { fmt.Fprintln(os.Stderr, "extract:", n) }
		bin, err := findBin()
		if err != nil && g.Sys() == library.ScummVM && o.Core == "" && g.Source != library.FromCustom { // RetroArch needs scummvm only to detect games in archives
			return err
		}
		g.LastPlayed = time.Now().Unix()
		err = lib.Run(bin, g, o)
		played := *g
		// The window or a scan may have saved the library while the game ran: save onto theirs.
		if _, rerr := lib.Reload(); rerr != nil {
			slog.Warn("reload library", "err", rerr)
		}
		if p := lib.Find(played.ID); p != nil {
			p.LastPlayed, p.GameID, p.Name = played.LastPlayed, played.GameID, played.Name
		}
		if serr := lib.Save(); serr != nil && err == nil {
			err = serr // keep the detected gameId/name
		}
		return err
	}
	fl.Usage()
	os.Exit(2)
	return nil
}

// packCmd converts each source to a .sqsh image and reports the space saved.
func packCmd(args []string) error {
	pf := flag.NewFlagSet("pack", flag.ExitOnError)
	comp := pf.String("comp", "zstd", "compressor: zstd (default, fast to play), xz (smallest) or gzip")
	outDir := pf.String("o", "", "write images to this folder instead of next to each source")
	force := pf.Bool("f", false, "overwrite existing images")
	pf.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: pufflauncher pack [-comp zstd|xz|gzip] [-o DIR] [-f] <folder|archive>...")
		fmt.Fprintln(os.Stderr, "Sources are never modified or deleted; delete them yourself once the image runs.")
		pf.PrintDefaults()
	}
	pf.Parse(args)
	if pf.NArg() == 0 {
		pf.Usage()
		os.Exit(2)
	}
	var failed int
	for _, src := range pf.Args() {
		dst := pack.Output(src, *outDir)
		before := pack.Size(src)
		err := pack.Pack(src, dst, pack.Options{Comp: *comp, Force: *force, Out: os.Stderr,
			Progress: func(m string) { fmt.Fprintln(os.Stderr, "pack:", m) }})
		if err != nil {
			fmt.Fprintf(os.Stderr, "pack: %s: %v\n", src, err)
			failed++
			continue
		}
		after := pack.Size(dst)
		fmt.Printf("%s -> %s  %s -> %s (%.0f%%)\n", src, dst, mb(before), mb(after), 100*float64(after)/float64(max(before, 1)))
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d failed", failed, pf.NArg())
	}
	return nil
}

func mb(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }

// launchArgs are the scummvm args every launch gets from config.toml.
func launchArgs(cfg *config.Config) []string {
	if cfg.PlayFullscreen {
		return []string{"--fullscreen"}
	}
	return nil
}
