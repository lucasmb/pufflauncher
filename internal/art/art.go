// Package art finds and decodes box art (covers and spines) on disk.
//
// For a game it looks, case-insensitively, for <key>.<ext> (cover) and <key>-spine.<ext>
// where key is the game id, its name, or the archive/folder name, in every art folder;
// in the game's own folder it also accepts cover.<ext>, box.<ext> and spine.<ext>.
package art

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/lucasmb/pufflauncher/internal/library"
)

var exts = []string{".png", ".jpg", ".jpeg", ".webp"}

// Find returns the cover and spine image paths for g; either may be "".
func Find(g library.Game, artDirs []string) (cover, spine string) {
	keys := []string{g.ID, g.Name, library.ArtKey(g.Name)} // art key: shared by versions of a game
	own := ""
	if g.Source != library.FromTarget {
		base := filepath.Base(g.Path)
		keys = append(keys, strings.TrimSuffix(base, filepath.Ext(base)))
		own = g.Path
		if g.Source == library.FromArchive {
			own = filepath.Dir(g.Path)
		}
	}
	look := func(dir string, names []string) string {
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
	spines := make([]string, len(keys))
	for i, k := range keys {
		spines[i] = k + "-spine"
	}
	for _, d := range artDirs {
		if cover == "" {
			cover = look(d, keys)
		}
		if spine == "" {
			spine = look(d, spines)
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

// index maps lower-cased file names in dir to their paths.
func index(dir string) map[string]string {
	ents, _ := os.ReadDir(dir) // a missing art dir just has no art
	m := make(map[string]string, len(ents))
	for _, e := range ents {
		if !e.IsDir() {
			m[strings.ToLower(e.Name())] = filepath.Join(dir, e.Name())
		}
	}
	return m
}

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
		return img, nil
	}
	w := max(b.Dx()*maxH/b.Dy(), 1)
	dst := image.NewRGBA(image.Rect(0, 0, w, maxH))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst, nil
}
