package library

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/lucasmb/pufflauncher/internal/archive"
	"github.com/lucasmb/pufflauncher/internal/mount"
	"github.com/lucasmb/pufflauncher/internal/scummvm"
)

// LaunchOpts tweaks how a game is started.
type LaunchOpts struct {
	ForceExtract bool              // skip the squashfuse fast path even when available
	Extra        []string          // scummvm args for every game (e.g. --fullscreen), before per-game Args
	Progress     func(name string) // called per extracted file
	// RetroArch and Core, when set, play with RetroArch's ScummVM core instead of scummvm.
	// bin is still used to detect games in archives. Per-game Args and SavePath are scummvm
	// options, so the core ignores them and keeps its own saves.
	RetroArch, Core string
}

// Command prepares g (mounting or extracting archives) and returns the scummvm
// command plus a cleanup func the caller must run after the command exits.
func (l *Library) Command(bin string, g *Game, o LaunchOpts) (*exec.Cmd, func(), error) {
	noop := func() {}
	args := append(append([]string(nil), o.Extra...), g.Args...)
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
			return scummvm.RetroArchCommand(o.RetroArch, o.Core, hook, o.Extra...), noop, nil
		}
		return scummvm.TargetCommand(bin, g.Path, args...), noop, nil
	}
	saves := g.SavePath
	if saves == "" {
		saves = filepath.Join(l.ConfDir, "saves", g.ID)
	}
	if err := os.MkdirAll(saves, 0o755); err != nil {
		return nil, nil, err
	}
	run := func(dir, gameID string) (*exec.Cmd, error) {
		if o.Core == "" {
			return scummvm.PathCommand(bin, dir, gameID, saves, args...), nil
		}
		f, err := anyFile(dir)
		if err != nil {
			return nil, err
		}
		return scummvm.RetroArchCommand(o.RetroArch, o.Core, f, o.Extra...), nil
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
		d, err := l.extracted(g.Path, o.Progress)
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
		return nil, nil, fmt.Errorf("no ScummVM game found inside %s", filepath.Base(g.Path))
	}
	m := ms[0]
	g.GameID = m.GameID
	if g.Name == "" || g.Name == trimExt(g.Path) {
		g.Name = m.Description
	}
	cmd, err := run(m.Path, m.GameID)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return cmd, cleanup, nil
}

// anyFile is the first file in dir: content for the ScummVM core, which detects the game
// from the file's folder.
func anyFile(dir string) (string, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range es {
		if e.Type().IsRegular() {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", fmt.Errorf("no files in %s for the ScummVM core to load", dir)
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

// extracted returns the cache dir holding path's contents, extracting it first if needed.
// shortcut: cache grows without limit, add an LRU size cap when disks start filling up.
func (l *Library) extracted(path string, progress func(string)) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	abs, _ := filepath.Abs(path)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", abs, st.Size(), st.ModTime().UnixNano())))
	root := filepath.Join(l.CacheDir, "extract")
	dst := filepath.Join(root, hex.EncodeToString(sum[:8]))
	if _, err := os.Stat(dst); err == nil {
		return dst, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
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
