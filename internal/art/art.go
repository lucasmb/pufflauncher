// Package art finds and decodes box art (covers and spines) on disk.
//
// For a game it looks, case-insensitively, in every art folder for <system>/<game>/cover.<ext>
// and spine.<ext> (see library.MediaFolder), then for <key>.<ext> (cover) and <key>-spine.<ext>
// where key is the game id, its name, or the archive/folder name;
// in the game's own folder it also accepts cover.<ext>, box.<ext> and spine.<ext>.
// An ES-DE downloaded_media folder works as an art folder too, read in place (see ESDE).
package art

import (
	"fmt"
	"hash/fnv"
	"image"
	_ "image/jpeg"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/lucasmb/pufflauncher/internal/library"
)

var exts = []string{".png", ".jpg", ".jpeg", ".webp"}

// Find returns the cover and spine image paths for g; either may be "".
func Find(g library.Game, artDirs []string) (cover, spine string) {
	keys := []string{g.ID, g.Name, library.ArtKey(g)} // art key: shared by versions of a game
	own := ""
	if g.Source != library.FromTarget {
		base := filepath.Base(g.Path)
		keys = append(keys, strings.TrimSuffix(base, filepath.Ext(base)))
		own = g.Path
		if g.Source != library.FromDir || isFile(own) { // a file (image, ROM, .scummvm right in scummvm/): look beside it
			own = filepath.Dir(g.Path)
		}
	}
	look := func(dir string, names []string) string { return Lookup(dir, names, exts) }
	spines := make([]string, len(keys))
	for i, k := range keys {
		spines[i] = k + "-spine"
	}
	for _, d := range artDirs {
		mine := filepath.Join(d, library.MediaFolder(g)) // <system>/<game>/cover.png, as downloads are kept
		if cover == "" {
			cover = look(mine, []string{"cover"})
		}
		if spine == "" {
			spine = look(mine, []string{"spine"})
		}
		if cover == "" {
			cover = look(d, keys)
		}
		if spine == "" {
			spine = look(d, spines)
		}
		if cover == "" {
			cover = ESDE(d, g, "covers", exts)
		}
	}
	if own != "" {
		if cover == "" {
			cover = look(own, append(keys, "cover", "box", "folder"))
		}
		if spine == "" {
			spine = look(own, append(spines, "spine"))
		}
	}
	return cover, spine
}

// ESDE is g's media in dir when dir is an ES-DE downloaded_media folder, which keeps it as
// <system>/<kind>/<ROM path in the system folder, without extension>.<ext> (kind: "covers",
// "videos"…); "" if it has none. ES-DE has no spines.
func ESDE(dir string, g library.Game, kind string, exts []string) string {
	if g.Source != library.FromROM {
		return ""
	}
	p := filepath.ToSlash(g.Path)
	if d := path.Dir(p); path.Base(d) == path.Base(p) { // a folder named like a ROM: ES-DE names it in full
		p = d
	} else {
		p = strings.TrimSuffix(p, path.Ext(p))
	}
	i := strings.LastIndex(p, "/"+g.Sys()+"/")
	if i < 0 {
		return ""
	}
	sub, name := path.Split(p[i+len(g.Sys())+2:])
	return Lookup(filepath.Join(dir, g.Sys(), kind, filepath.FromSlash(sub)), []string{name}, exts)
}

// Lookup is the first file in dir named name+ext for names in order and exts, in any case;
// "" if none. It reads dir's cached listing (see index), not one stat per name.
func Lookup(dir string, names, exts []string) string {
	idx := index(dir)
	for _, n := range names {
		for _, e := range exts {
			if p, ok := idx[strings.ToLower(n+e)]; ok {
				return p
			}
		}
	}
	return ""
}

// index maps lower-cased file names in dir to their paths. Listings are cached until the
// folder changes (its mtime moves when files are added, removed or renamed), so looking up
// hundreds of games doesn't list a big art folder hundreds of times.
func index(dir string) map[string]string {
	st, err := os.Stat(dir)
	if err != nil {
		return nil // a missing art dir just has no art
	}
	idxMu.Lock()
	c, ok := idxCache[dir]
	idxMu.Unlock()
	if ok && c.mod.Equal(st.ModTime()) {
		return c.m
	}
	ents, _ := os.ReadDir(dir)
	m := make(map[string]string, len(ents))
	for _, e := range ents {
		if !e.IsDir() {
			m[strings.ToLower(e.Name())] = filepath.Join(dir, e.Name())
		}
	}
	idxMu.Lock()
	idxCache[dir] = dirIndex{st.ModTime(), m}
	idxMu.Unlock()
	return m
}

type dirIndex struct {
	mod time.Time
	m   map[string]string // read-only once cached
}

var (
	idxMu    sync.Mutex
	idxCache = map[string]dirIndex{}
)

// Decode loads an image and shrinks it to at most maxH pixels tall to save GPU memory.
func Decode(path string, maxH int) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	if maxH <= 0 || b.Dy() <= maxH {
		if rgba, ok := img.(*image.RGBA); ok {
			return rgba, nil
		}
		// convert here, off the UI thread: the GPU upload of anything but RGBA converts every pixel
		dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
		return dst, nil
	}
	w := max(b.Dx()*maxH/b.Dy(), 1)
	dst := image.NewRGBA(image.Rect(0, 0, w, maxH))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst, nil
}

// Thumb is Decode with the shrunk image kept in cacheDir, so a big cover (or one on a slow
// network folder) is read and scaled once, not every time its box scrolls into view. The
// cached copy is tied to the file's size and date; maxH is rounded up to a step of 128, so
// resizing the window makes few sizes.
// shortcut: thumbnails of deleted or replaced art are never removed; clear cacheDir if it grows too big.
func Thumb(path string, maxH int, cacheDir string) (image.Image, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	maxH = (maxH + 127) &^ 127
	if cacheDir == "" || st.Size() < 128<<10 { // small files are quick as they are
		return Decode(path, maxH)
	}
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%d|%d|%d", path, st.Size(), st.ModTime().UnixNano(), maxH)
	tp := filepath.Join(cacheDir, fmt.Sprintf("%016x.png", h.Sum64()))
	if img, err := Decode(tp, 0); err == nil {
		return img, nil
	}
	img, err := Decode(path, maxH)
	if err != nil {
		return nil, err
	}
	// best effort: without the cached copy it is just decoded again next time
	if os.MkdirAll(cacheDir, 0o755) == nil {
		if f, err := os.CreateTemp(cacheDir, "tmp-*"); err == nil {
			enc := png.Encoder{CompressionLevel: png.BestSpeed}
			if err := enc.Encode(f, img); f.Close() != nil || err != nil || os.Rename(f.Name(), tp) != nil {
				os.Remove(f.Name())
			}
		}
	}
	return img, nil
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
