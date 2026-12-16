package scrape

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lucasmb/pufflauncher/internal/art"
	"github.com/lucasmb/pufflauncher/internal/library"
)

// MigrateReport is what Migrate did, or would do.
type MigrateReport struct {
	Moved  int   // files moved to their new place
	Shared int   // extra copies (hard links where the disk has them) of a file several games used
	Bytes  int64 // what those copies took up (a hard link takes nothing)
	Kept   int   // old files left where they were: the new place already has that media
}

// oldKind is how a kind of media was named before: <key><suffix>.<ext> in the flat layout,
// <system>/<game>/<base>.<ext> in the per-game folders.
type oldKind struct {
	kind, suffix, base string
	exts               []string
}

func oldKinds() []oldKind {
	ks := []oldKind{{"cover", "", "cover", imageExts}, {"spine", "-spine", "spine", imageExts}, {"manual", "-manual", "manual", mediaExts["manual"]},
		{"video", "-video", "video", mediaExts["video"]}, {"info", "", "info", []string{".json"}}}
	for _, e := range Extras {
		ks = append(ks, oldKind{e.Name, "-" + e.Name, e.Name, imageExts})
	}
	return ks
}

// Migrate moves media folder dir's media from the layouts of older versions, flat
// (<key>.png, <key>-spine.png, <key>.json…) and per game (<system>/<game>/cover.png…), into
// ES-DE's layout: <system>/<kind folder>/<game's file name>.<ext> (see library.MediaFile), and
// system logos to <system>/system/logo.png. A file several versions of a game shared goes to
// each (a hard link where possible, else a copy). Nothing is overwritten; files of no known
// game stay where they are; emptied game folders are removed. dry only counts.
// It lists dir and its system folders once, so a folder already migrated costs little.
func Migrate(dir string, games []library.Game, dry bool) (MigrateReport, error) {
	var r MigrateReport
	ents, err := os.ReadDir(dir)
	if err != nil {
		return r, err
	}
	flat := map[string]string{} // lower-cased file name → name, at dir's top
	sysDirs := map[string]bool{}
	for _, e := range ents {
		switch {
		case e.Type().IsRegular():
			flat[strings.ToLower(e.Name())] = e.Name()
		case e.IsDir():
			sysDirs[e.Name()] = true
		}
	}
	kindDirs := map[string]bool{"system": true}
	for _, k := range library.MediaKinds {
		kindDirs[k] = true
	}
	oldDirs := map[string]bool{} // <system>/<game> folders of the per-game layout
	plan := map[string][]string{}
	var order []string
	add := func(src, dst string) {
		if _, seen := plan[src]; !seen {
			order = append(order, src)
		}
		if !slices.Contains(plan[src], dst) {
			plan[src] = append(plan[src], dst)
		}
	}
	for sys := range sysDirs {
		es, _ := os.ReadDir(filepath.Join(dir, sys))
		for _, e := range es {
			switch {
			case e.IsDir() && !kindDirs[e.Name()]:
				oldDirs[filepath.Join(sys, e.Name())] = true
			case e.Type().IsRegular() && strings.HasPrefix(strings.ToLower(e.Name()), logoName+"."):
				if Logo(dir, sys) == filepath.Join(dir, sys, e.Name()) { // none in the new place yet
					add(filepath.Join(dir, sys, e.Name()), filepath.Join(dir, sys, "system", "logo"+strings.ToLower(filepath.Ext(e.Name()))))
				}
			}
		}
	}
	claimed := map[string]bool{}             // new places planned, without the extension
	listed := map[string]map[string]string{} // old game folder → its files, lower-cased
	inOld := func(folder string) map[string]string {
		if m, ok := listed[folder]; ok {
			return m
		}
		m := map[string]string{}
		es, _ := os.ReadDir(filepath.Join(dir, folder))
		for _, e := range es {
			if e.Type().IsRegular() {
				m[strings.ToLower(e.Name())] = e.Name()
			}
		}
		listed[folder] = m
		return m
	}
	for _, g := range games {
		folder := library.MediaFolder(g)
		for _, k := range oldKinds() {
			src := ""
			if oldDirs[folder] {
				for _, ext := range k.exts {
					if f, ok := inOld(folder)[k.base+ext]; ok {
						src = filepath.Join(dir, folder, f)
						break
					}
				}
			}
			for _, n := range names(g) {
				for _, ext := range k.exts {
					if f, ok := flat[strings.ToLower(n+k.suffix+ext)]; ok && src == "" {
						src = filepath.Join(dir, f)
					}
				}
			}
			dst := library.MediaFile(dir, g, k.kind)
			switch {
			case src == "":
			case claimed[dst] || art.Kind(dir, g, k.kind, k.exts) != "": // already there, from a scrape or an earlier run
				r.Kept++
			default:
				claimed[dst] = true
				add(src, dst+strings.ToLower(filepath.Ext(src)))
			}
		}
	}
	for _, src := range order {
		dsts := plan[src]
		r.Moved++
		r.Shared += len(dsts) - 1
		if dry {
			if len(dsts) > 1 {
				if st, err := os.Stat(src); err == nil {
					r.Bytes += st.Size() * int64(len(dsts)-1) // at most: links take nothing
				}
			}
			continue
		}
		for _, d := range dsts {
			if err := os.MkdirAll(filepath.Dir(d), 0o755); err != nil {
				return r, err
			}
		}
		for _, d := range dsts[1:] {
			n, err := linkOrCopy(src, d)
			if err != nil {
				return r, err
			}
			r.Bytes += n
		}
		if err := os.Rename(src, dsts[0]); err != nil {
			return r, fmt.Errorf("move %s: %w", src, err)
		}
	}
	if !dry {
		for folder := range oldDirs {
			os.Remove(filepath.Join(dir, folder)) // only goes if nothing else was in it
		}
	}
	return r, nil
}

// linkOrCopy makes dst the same file as src: a hard link, or a copy where the disk has no
// links (FAT, exFAT, most network shares). It returns the bytes copied.
func linkOrCopy(src, dst string) (int64, error) {
	if os.Link(src, dst) == nil {
		return 0, nil
	}
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return 0, err
	}
	return n, os.Rename(tmp, dst)
}
