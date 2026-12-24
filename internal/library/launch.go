package library

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/lucasmb/pufflauncher/internal/archive"
	"github.com/lucasmb/pufflauncher/internal/config"
	"github.com/lucasmb/pufflauncher/internal/mount"
	"github.com/lucasmb/pufflauncher/internal/scummvm"
)

// LaunchOpts tweaks how a game is started.
type LaunchOpts struct {
	ForceExtract bool              // skip the squashfuse fast path even when available
	Extra        []string          // scummvm args for every game (e.g. --fullscreen), before per-game Args
	Progress     func(name string) // called per extracted file
	// RetroArch and Core, when set, play with that RetroArch core. For ScummVM, bin is still
	// used to detect games in archives; per-game Args and SavePath are scummvm options, so
	// the core ignores them and keeps its own saves.
	RetroArch, Core string
	// Program is the standalone emulator for DOS (dosbox) and ROM systems; ScummVM's is bin.
	// Args go before the game file (a known app's, see Apps).
	Program string
	Args    []string
	Resume  *Save // the save to start from (see Resume); nil = as the emulator starts it
}

// CoreRunner, when set, plays every system with a RetroArch core named, not found, through
// this program: for hosts that start RetroArch themselves and can't see its cores. Programs and
// core paths in the config are ignored then.
var CoreRunner string

// HostApps, when set (with CoreRunner), lists the host's other programs for system sys, by
// name: offered next to the cores in settings. Command runs a chosen one as `<name> <game>`,
// the game being its file, or for ScummVM its game id.
var HostApps func(sys string) []string

// HostCores, when set (with CoreRunner), lists the RetroArch cores the host has installed for
// system sys, best first, by the names the host's RetroArch uses: offered in settings, and auto's choice.
var HostCores func(sys string) []string

// Standalone is the config.toml `emulators` value that plays a system with its own program.
const Standalone = "standalone"

// Opts finds the programs game id of system sys needs, as config.toml's `game_emulators`,
// else `emulators`, and `programs` set them. An empty (auto) choice is the standalone program for ScummVM and
// DOS, and for ROM systems the best RetroArch core installed, else the standalone program.
func Opts(c *config.Config, sys, id string) (o LaunchOpts, err error) {
	s := SystemOf(sys)
	choice := cmp.Or(c.GameEmulators[id], c.Emulators[sys])
	if CoreRunner != "" {
		o.RetroArch = CoreRunner
		switch {
		case HostApps != nil && slices.Contains(HostApps(sys), choice):
			o.RetroArch, o.Program = "", choice
		case choice != "" && choice != Standalone && !strings.ContainsAny(choice, `/\`) && !isApp(sys, choice): // a desktop app name (config copied from a PC) is no core
			o.Core = choice
		// auto: for the systems standalone emulators are made for (Apps), an installed app,
		// as the host can say which are installed but not which cores RetroArch has
		case HostApps != nil && len(HostApps(sys)) > 0 && (len(Apps[sys]) > 0 || len(s.Cores) == 0):
			o.RetroArch, o.Program = "", HostApps(sys)[0]
		case HostCores != nil && len(HostCores(sys)) > 0:
			o.Core = HostCores(sys)[0]
		case len(s.Cores) > 0:
			o.Core = s.Cores[0]
		default:
			err = fmt.Errorf("no RetroArch core plays %s", s.Label)
		}
		return o, err
	}
	if choice == "" {
		switch {
		case sys == ScummVM || sys == DOS:
			choice = Standalone
		case len(scummvm.InstalledCores(s.Cores)) == 0 && c.Programs[sys] != "":
			choice = Standalone
		case len(scummvm.InstalledCores(s.Cores)) == 0:
			if as := InstalledApps(sys); len(as) > 0 {
				choice = as[0]
			}
		}
	}
	if app, ok := appOf(sys, choice); ok { // before cores: "Flycast" is not the flycast core, even on a case-insensitive disk
		if o.Program = FindApp(app); o.Program == "" {
			return o, fmt.Errorf("%s is not installed (or not on PATH): install it, or set %s's standalone program in settings", app.Name, s.Label)
		}
		o.Args = app.Args
		return o, nil
	}
	if choice == Standalone {
		switch sys {
		case ScummVM: // the caller finds scummvm, which scanning needs too
		case DOS:
			o.Program, err = scummvm.FindDOSBox(c.Programs[DOS])
		default:
			if o.Program = c.Programs[sys]; o.Program == "" {
				err = fmt.Errorf("no standalone emulator for %s: set its program in settings, or pick a RetroArch core", s.Label)
			}
			o.Args = appArgs(sys, o.Program)
		}
		return o, err
	}
	switch {
	case choice == "":
		cs := scummvm.InstalledCores(s.Cores)
		if len(cs) == 0 && len(s.Cores) == 0 {
			var names []string
			for _, a := range Apps[sys] {
				names = append(names, a.Name)
			}
			return o, fmt.Errorf("no emulator for %s found: install %s, or set its standalone program in settings", s.Label, cmp.Or(strings.Join(names, " or "), "one"))
		}
		if len(cs) == 0 {
			return o, fmt.Errorf("no RetroArch core for %s installed: install one of %s in RetroArch", s.Label, strings.Join(s.Cores, ", "))
		}
		o.Core = cs[0]
	case strings.ContainsAny(choice, `/\`): // a path
		o.Core = choice
	default:
		if cs := scummvm.InstalledCores([]string{choice}); len(cs) > 0 {
			o.Core = cs[0]
		} else {
			return o, fmt.Errorf("RetroArch core %q is not installed (settings: Emulators)", choice)
		}
	}
	o.RetroArch, err = scummvm.FindRetroArch(c.RetroArch)
	return o, err
}

// Command prepares g (mounting or extracting archives) and returns the command that plays
// it, plus a cleanup func the caller must run after the command exits.
func (l *Library) Command(bin string, g *Game, o LaunchOpts) (*exec.Cmd, func(), error) {
	noop := func() {}
	if g.Source == FromCustom {
		if strings.TrimSpace(g.Command) == "" {
			return nil, nil, fmt.Errorf("%s has no command: set it in settings (Custom games)", g.Name)
		}
		cmd := exec.Command("sh", "-c", g.Command)
		if runtime.GOOS == "windows" {
			// shortcut: Go quotes the line for cmd.exe, so a command holding quotes may break; set SysProcAttr.CmdLine if Windows users need them.
			cmd = exec.Command("cmd", "/C", g.Command)
		}
		cmd.Dir = g.Dir
		return cmd, noop, nil
	}
	if CoreRunner != "" && o.Program != "" { // a host app: it finds the game's files itself
		content, err := GameArg(g.Sys(), g.Path)
		if err != nil {
			return nil, nil, err
		}
		if g.Sys() == ScummVM {
			if content = g.GameID; content == "" {
				return nil, nil, fmt.Errorf("%s has no game id: add a .scummvm file naming it to its folder", g.Name)
			}
		}
		return exec.Command(o.Program, content), noop, nil
	}
	ra := append(slices.Clone(o.Extra), resumeArgs(o.Resume, true)...) // RetroArch's arguments
	switch sys := g.Sys(); {
	case sys == DOS && g.Source == FromROM: // .zip / .dosz: DOSBox Pure only
		if o.Core == "" {
			return nil, nil, fmt.Errorf("%s is zipped: play it with the DOSBox Pure core (settings: Emulators)", filepath.Base(g.Path))
		}
		return scummvm.RetroArchCommand(o.RetroArch, o.Core, g.Path, ra...), noop, nil
	case sys == DOS:
		dir := g.Path
		if g.Source == FromArchive {
			// Extracted, never mounted: DOS games write saves and setup into their own folder,
			// so it lives in the config dir, by game, not in the cache, which may be cleared.
			// shortcut: a replaced image is not extracted again (that would lose its saves); delete <config>/dos/<id> for the new one.
			d, err := l.extracted(g.Path, filepath.Join(l.ConfDir, "dos", g.ID), o.Progress)
			if err != nil {
				return nil, nil, err
			}
			dir = dosRoot(d)
		}
		start, err := dosStart(dir)
		if err != nil {
			return nil, nil, err
		}
		if o.Core != "" {
			return scummvm.RetroArchCommand(o.RetroArch, o.Core, filepath.Join(dir, start), ra...), noop, nil
		}
		cmd, err := dosboxCommand(o.Program, dir, start, slices.Contains(o.Extra, "--fullscreen"))
		return cmd, noop, err
	case sys != ScummVM && o.Core != "":
		return scummvm.RetroArchCommand(o.RetroArch, o.Core, g.Path, ra...), noop, nil
	case sys != ScummVM:
		// No o.Extra: standalone emulators each spell "fullscreen" their own way.
		arg, err := GameArg(sys, g.Path)
		if err != nil {
			return nil, nil, err
		}
		return exec.Command(o.Program, append(slices.Clone(o.Args), arg)...), noop, nil
	}
	args := append(append(append([]string(nil), o.Extra...), g.Args...), resumeArgs(o.Resume, false)...)
	if g.Source == FromTarget {
		if o.Core != "" {
			// The core reads targets from its own scummvm.ini, in RetroArch's system folder.
			hook := filepath.Join(l.CacheDir, "retroarch", g.Path+".scummvm")
			if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
				return nil, nil, err
			}
			if err := os.WriteFile(hook, []byte(g.Path), 0o644); err != nil {
				return nil, nil, err
			}
			return scummvm.RetroArchCommand(o.RetroArch, o.Core, hook, ra...), noop, nil
		}
		return scummvm.TargetCommand(bin, g.Path, args...), noop, nil
	}
	saves := l.saveDir(*g)
	if err := os.MkdirAll(saves, 0o755); err != nil {
		return nil, nil, err
	}
	run := func(dir, gameID string) (*exec.Cmd, error) {
		f := ""
		if hasExt(dir, scummvmFiles) && !isDir(dir) { // a .scummvm file right in scummvm/: it names the game, its folder holds it
			f, dir = dir, filepath.Dir(dir)
		}
		if o.Core == "" {
			return scummvm.PathCommand(bin, dir, gameID, saves, args...), nil
		}
		if f == "" {
			var err error
			if f, err = anyFile(dir); err != nil {
				return nil, err
			}
		}
		return scummvm.RetroArchCommand(o.RetroArch, o.Core, f, ra...), nil
	}
	if g.Source == FromDir {
		cmd, err := run(g.Path, g.GameID)
		return cmd, noop, err
	}

	dir, cleanup := "", noop
	if archive.IsSquash(g.Path) && mount.Available() && !o.ForceExtract {
		d, unmount, err := mount.Squash(g.Path)
		if err != nil {
			return nil, nil, err
		}
		slog.Info("mounted", "image", g.Path, "dir", d)
		dir, cleanup = d, unmount
	} else {
		d, err := l.extracted(g.Path, "", o.Progress)
		if err != nil {
			return nil, nil, err
		}
		slog.Info("using extracted copy", "archive", g.Path, "dir", d)
		dir = d
	}

	// Archives often wrap the game in a subfolder, so detect recursively to find it.
	ms, err := scummvm.Detect(bin, dir, true)
	if err != nil || len(ms) == 0 {
		cleanup()
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("no ScummVM game found inside %s", filepath.Base(g.Path))
	}
	m := ms[0]
	g.GameID = cmp.Or(g.GameID, m.GameID) // a .scummvm file's id beats detection's guess
	if g.Name == "" || g.Name == trimExt(g.Path) {
		g.Name = m.Description
	}
	cmd, err := run(m.Path, g.GameID)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return cmd, cleanup, nil
}

// anyFile is content for the ScummVM core: the folder's .scummvm file, which names the
// game, else its first file (the core then detects the game from the file's folder).
func anyFile(dir string) (string, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	first := ""
	for _, e := range es {
		if !e.Type().IsRegular() {
			continue
		}
		if hasExt(e.Name(), scummvmFiles) {
			return filepath.Join(dir, e.Name()), nil
		}
		if first == "" {
			first = filepath.Join(dir, e.Name())
		}
	}
	if first == "" {
		return "", fmt.Errorf("no files in %s for the ScummVM core to load", dir)
	}
	return first, nil
}

// dosStart picks the file in dir that starts its DOS game, as ES-DE lays them out: its
// dosbox.conf (or dosbox-x.conf, or only .conf), whose [autoexec] runs the game; else the
// .bat named like the folder ("Tyrian.bat/Tyrian.bat", "Dune 2/Dune 2.bat"); else its only .bat.
func dosStart(dir string) (string, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var confs, bats []string
	for _, e := range es {
		switch n := e.Name(); {
		case !e.Type().IsRegular():
		case strings.EqualFold(n, "dosbox.conf"), strings.EqualFold(n, "dosbox-x.conf"):
			return n, nil
		case hasExt(n, []string{".conf"}):
			confs = append(confs, n)
		case hasExt(n, []string{".bat"}):
			bats = append(bats, n)
		}
	}
	game := strings.TrimSuffix(filepath.Base(dir), filepath.Ext(dir))
	for _, b := range bats {
		if strings.EqualFold(trimExt(b), game) {
			return b, nil
		}
	}
	switch {
	case len(confs) == 1:
		return confs[0], nil
	case len(confs) == 0 && len(bats) == 1:
		return bats[0], nil
	}
	return "", fmt.Errorf("can't tell how to start %s: add %s.bat naming the game's program, or a dosbox.conf whose [autoexec] runs it", filepath.Base(dir), game)
}

// dosRoot is the game folder in an extracted image: its root, or the one folder it wraps.
func dosRoot(dir string) string {
	es, _ := os.ReadDir(dir)
	if len(es) == 1 && es[0].IsDir() {
		return filepath.Join(dir, es[0].Name())
	}
	return dir
}

// dosboxCommand runs start (from dosStart) in the DOS game folder dir with DOSBox. The
// folder is the working dir, so a conf can mount "." as C:.
func dosboxCommand(bin, dir, start string, fullscreen bool) (*exec.Cmd, error) {
	if bin == "" {
		return nil, errors.New("DOSBox not found: install it or set its path")
	}
	args := []string{start, "-exit"}
	if hasExt(start, []string{".conf"}) {
		args = []string{"-conf", start}
	}
	if fullscreen {
		args = append(args, "-fullscreen")
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	return cmd, nil
}

// Run launches g and waits for scummvm to exit.
func (l *Library) Run(bin string, g *Game, o LaunchOpts) error {
	cmd, cleanup, err := l.Command(bin, g, o)
	if err != nil {
		return err
	}
	defer cleanup()
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	slog.Info("launch", "game", g.Name, "cmd", cmd.Args)
	err = cmd.Run()
	slog.Info("game exited", "game", g.Name, "err", err)
	return err
}

// extracted returns the dir holding path's contents, extracting it first if needed: dst, or
// when dst is "" a cache dir keyed by the image's path, size and mtime.
// shortcut: cache grows without limit, add an LRU size cap when disks start filling up.
func (l *Library) extracted(path, dst string, progress func(string)) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	abs, _ := filepath.Abs(path)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", abs, st.Size(), st.ModTime().UnixNano())))
	cached := filepath.Join(l.CacheDir, "extract", hex.EncodeToString(sum[:8]))
	if dst == "" {
		dst = cached
	}
	root := filepath.Dir(dst)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	if _, err := os.Stat(dst); errors.Is(err, fs.ErrNotExist) && dst != cached {
		// A copy older versions extracted to the cache holds the saves made so far; usually there is none.
		if err := os.Rename(cached, dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("could not move the old extracted copy (its saves stay there)", "from", cached, "to", dst, "err", err)
		}
	}
	if _, err := os.Stat(dst); err == nil {
		return dst, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	// Extract into a temp dir and rename, so a crash never leaves a half-made cache entry.
	tmp, err := os.MkdirTemp(root, "tmp-")
	if err != nil {
		return "", err
	}
	fsys, closeFn, err := archive.Open(path)
	if err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	err = archive.Extract(fsys, tmp, progress)
	closeFn()
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	return dst, nil
}

func trimExt(p string) string {
	b := filepath.Base(p)
	return b[:len(b)-len(filepath.Ext(b))]
}
