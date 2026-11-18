package scrape

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// Libretro matches games against the libretro-thumbnails ScummVM box art set (no key needed).
// The file list is fetched once from the GitHub API and cached for a week.
type Libretro struct {
	CacheDir string // where the file list is cached
	TreeURL  string // overridable for tests
	RawURL   string

	once  sync.Once
	names []string        // box art file names without .png
	links map[string]bool // names that are git symlinks to another file
	err   error
}

func NewLibretro(cacheDir string) *Libretro {
	return &Libretro{
		CacheDir: cacheDir,
		TreeURL:  "https://api.github.com/repos/libretro-thumbnails/ScummVM/git/trees/master?recursive=1",
		RawURL:   "https://raw.githubusercontent.com/libretro-thumbnails/ScummVM/master/",
	}
}

func (l *Libretro) Name() string   { return "libretro" }
func (l *Libretro) Supplies() Need { return Need{Cover: true} }

func (l *Libretro) Find(ctx context.Context, g library.Game) (Result, error) {
	if g.Sys() != library.ScummVM {
		return Result{}, ErrNotFound // shortcut: only the ScummVM thumbnail set is wired in; add the DOS/SNES repos if ScreenScraper isn't enough
	}
	l.once.Do(func() { l.err = l.load(ctx) })
	if l.err != nil {
		return Result{}, l.err
	}
	best := cmp.Or(bestMatch(library.Query(g), l.names), bestMatch(g.Name, l.names))
	if best == "" {
		return Result{}, ErrNotFound
	}
	u := l.RawURL + "Named_Boxarts/" + url.PathEscape(best+".png")
	if l.links[best] {
		// Raw GitHub serves a symlink as its target path, e.g. "The Dig.png"; follow it once.
		b, err := fetchBytes(ctx, u)
		if err != nil {
			return Result{}, err
		}
		target := path.Clean(path.Join("Named_Boxarts", strings.TrimSpace(string(b))))
		if !strings.HasPrefix(target, "Named_Boxarts/") || !strings.HasSuffix(target, ".png") {
			return Result{}, ErrNotFound
		}
		u = l.RawURL + "Named_Boxarts/" + url.PathEscape(strings.TrimPrefix(target, "Named_Boxarts/"))
	}
	return Result{Cover: u}, nil
}

func (l *Libretro) load(ctx context.Context) error {
	cache := filepath.Join(l.CacheDir, "libretro-scummvm.json")
	var tree struct {
		Tree []struct{ Path, Mode string } `json:"tree"`
	}
	b, err := os.ReadFile(cache)
	st, serr := os.Stat(cache)
	if err != nil || serr != nil || time.Since(st.ModTime()) > 7*24*time.Hour {
		fresh, ferr := fetchBytes(ctx, l.TreeURL)
		switch {
		case ferr == nil:
			b = fresh
			os.MkdirAll(l.CacheDir, 0o755)
			os.WriteFile(cache, b, 0o644) // best effort
		case err != nil: // no cache to fall back on
			return ferr
		} // else: a stale cache beats no list
	}
	if err := json.Unmarshal(b, &tree); err != nil {
		return err
	}
	l.links = map[string]bool{}
	for _, t := range tree.Tree {
		if n, ok := strings.CutPrefix(t.Path, "Named_Boxarts/"); ok && strings.HasSuffix(n, ".png") {
			n = strings.TrimSuffix(n, ".png")
			l.names = append(l.names, n)
			l.links[n] = t.Mode == "120000"
		}
	}
	return nil
}

// norm makes titles comparable: lower case, "Dig, The" -> "the dig", punctuation dropped.
func norm(s string) string {
	s = strings.ToLower(library.Title(s))
	if base, art, ok := cutArticle(s); ok {
		s = art + " " + base
	}
	s = nonWord.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

func cutArticle(s string) (base, art string, ok bool) {
	for _, a := range []string{"the", "a", "an"} {
		if b, found := strings.CutSuffix(s, ", "+a); found {
			return b, a, true
		}
	}
	return "", "", false
}

// variantWords are the words inside a name's brackets, e.g. "windows", "spanish".
func variantWords(s string) map[string]bool {
	w := map[string]bool{}
	for _, m := range library.Variant.FindAllString(strings.ToLower(s), -1) {
		for _, f := range nonWord.Split(m, -1) {
			if f != "" {
				w[f] = true
			}
		}
	}
	return w
}

// bestMatch picks the box art whose title matches game best: exact titles win, then
// titles that extend it ("Phantasmagoria 2" -> "Phantasmagoria 2: A Puzzle of Flesh").
// Among equal titles, ones sharing variant words (platform, language) are preferred.
func bestMatch(game string, names []string) string {
	q := norm(game)
	if q == "" {
		return ""
	}
	want := variantWords(game)
	best, bestScore := "", 0.0
	for _, n := range names {
		t := norm(n)
		var score float64
		switch {
		case t == q:
			score = 10
		case strings.HasPrefix(t, q+" ") && len(q) >= 4:
			score = 6 - float64(len(t)-len(q))/100 // shorter extension is closer
		default:
			continue
		}
		for w := range variantWords(n) {
			if want[w] {
				score += 0.5
			} else {
				score -= 0.1 // mildly prefer the plain, variant-free entry
			}
		}
		if score > bestScore {
			best, bestScore = n, score
		}
	}
	return best
}
