package scrape

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// TidyReport is what Tidy did, or would do.
type TidyReport struct {
	Moved, Copied, Conflicts, LeftFlat int
}

// Tidy moves the media of games from the old flat layout of media folder dir (<key>.png,
// <key>-spine.png, <key>.json…) into each game's folder (see Folder). Files are renamed, never
// overwritten; a file several games' folders share (versions named apart, like "Addams
// Family, The" and "The Addams Family") is copied into each. Files of no known game stay
// where they are. dry only counts.
func Tidy(dir string, games []library.Game, dry bool) (TidyReport, error) {
	var r TidyReport
	ents, err := os.ReadDir(dir)
	if err != nil {
		return r, err
	}
	files := map[string]string{} // lower-cased name → name
	for _, e := range ents {
		if e.Type().IsRegular() {
			files[strings.ToLower(e.Name())] = e.Name()
		}
	}
	type kind struct {
		suffix, base string
		exts         []string
	}
	kinds := []kind{{"", "cover", imageExts}, {"-spine", "spine", imageExts}, {"-manual", "manual", mediaExts["manual"]},
		{"-video", "video", mediaExts["video"]}, {"", "info", []string{".json"}}}
	for _, e := range Extras {
		kinds = append(kinds, kind{"-" + e.Name, e.Name, imageExts})
	}
	plan := map[string][]string{} // flat file → where it goes
	var order []string
	for _, g := range games {
		for _, k := range kinds {
		find:
			for _, n := range names(g) {
				for _, ext := range k.exts {
					if f, ok := files[strings.ToLower(n+k.suffix+ext)]; ok {
						dst := filepath.Join(Folder(dir, g), k.base+strings.ToLower(ext))
						if _, seen := plan[f]; !seen {
							order = append(order, f)
						}
						if !slices.Contains(plan[f], dst) {
							plan[f] = append(plan[f], dst)
						}
						break find
					}
				}
			}
		}
	}
	r.LeftFlat = len(files) - len(plan)
	for _, f := range order {
		src := filepath.Join(dir, f)
		var dsts []string
		for _, d := range plan[f] {
			if _, err := os.Stat(d); err == nil {
				r.Conflicts++ // never overwrite: the folder already has its own
				continue
			}
			dsts = append(dsts, d)
		}
		if len(dsts) == 0 {
			r.LeftFlat++
			continue
		}
		r.Copied += len(dsts) - 1
		r.Moved++
		if dry {
			continue
		}
		for _, d := range dsts {
			if err := os.MkdirAll(filepath.Dir(d), 0o755); err != nil {
				return r, err
			}
		}
		for _, d := range dsts[1:] {
			if err := copyFile(src, d); err != nil {
				return r, err
			}
		}
		if err := os.Rename(src, dsts[0]); err != nil {
			return r, fmt.Errorf("move %s: %w", f, err)
		}
	}
	return r, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
