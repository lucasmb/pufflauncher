// Package library keeps the list of games and knows how to scan for and launch them.
package library

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/lucasmb/pufflauncher/internal/archive"
	"github.com/lucasmb/pufflauncher/internal/scummvm"
)

// Source is where a game comes from.
type Source string

const (
	FromTarget  Source = "target"  // configured in scummvm.ini; Path is the target name
	FromDir     Source = "dir"     // plain game folder
	FromArchive Source = "archive" // sqsh/zip file
)

type Game struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Source   Source   `json:"source"`
	Path     string   `json:"path"`
	GameID   string   `json:"gameId,omitempty"`   // engine:gameid, empty until detected
	SavePath string   `json:"savePath,omitempty"` // override; default is <config>/saves/<id>
	Args     []string `json:"args,omitempty"`     // extra scummvm args, e.g. --fullscreen
}

// Library is the saved game list plus where it lives on disk.
type Library struct {
	Games    []Game   `json:"games"`
	Roots    []string `json:"roots,omitempty"` // legacy: moved to config.toml game_dirs
	ConfDir  string   `json:"-"`
	CacheDir string   `json:"-"`
}

// Dirs returns the default config and cache dirs for pufflauncher.
// PUFFLAUNCHER_HOME overrides both (portable installs, tests).
func Dirs() (conf, cache string, err error) {
	if h := os.Getenv("PUFFLAUNCHER_HOME"); h != "" {
		return filepath.Join(h, "config"), filepath.Join(h, "cache"), nil
	}
	c, err := os.UserConfigDir()
	if err != nil {
		return "", "", err
	}
	k, err := os.UserCacheDir()
	if err != nil {
		return "", "", err
	}
	conf, cache = filepath.Join(c, "pufflauncher"), filepath.Join(k, "pufflauncher")
	migrate(filepath.Join(c, "scummfront"), conf)
	migrate(filepath.Join(k, "scummfront"), cache)
	return conf, cache, nil
}

// migrate moves a dir from the app's old name (scummfront) so saves and the library carry over.
func migrate(old, dir string) {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		os.Rename(old, dir) // no old dir is the normal case; nothing to do
	}
}

// Load reads library.json from confDir; a missing file is an empty library.
func Load(confDir, cacheDir string) (*Library, error) {
	l := &Library{ConfDir: confDir, CacheDir: cacheDir}
	b, err := os.ReadFile(filepath.Join(confDir, "library.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	return l, json.Unmarshal(b, l)
}

// Save writes library.json atomically so a crash never truncates it.
func (l *Library) Save() error {
	if err := os.MkdirAll(l.ConfDir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(l.ConfDir, "library.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(l.ConfDir, "library.json"))
}

// Find returns the game with id, or nil.
func (l *Library) Find(id string) *Game {
	for i := range l.Games {
		if l.Games[i].ID == id {
			return &l.Games[i]
		}
	}
	return nil
}

// Scan rebuilds the game list from scummvm targets and the roots folders,
// keeping user overrides (SavePath, Args, GameID) for games already known.
func (l *Library) Scan(bin string, roots []string) error {
	old := map[string]Game{} // keyed by source+path, which is stable across scans
	for _, g := range l.Games {
		old[string(g.Source)+"|"+g.Path] = g
	}
	var found []Game

	targets, err := scummvm.Targets(bin)
	if err != nil {
		return err
	}
	for _, t := range targets {
		found = append(found, Game{Name: t.Description, Source: FromTarget, Path: t.Name, GameID: t.EngineID + ":" + t.GameID})
	}

	for _, root := range roots {
		ms, err := scummvm.Detect(bin, root, true)
		if err != nil {
			return err
		}
		for _, m := range ms {
			found = append(found, Game{Name: m.Description, Source: FromDir, Path: m.Path, GameID: m.GameID})
		}
		err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // unreadable dirs are skipped, not fatal
			}
			if !d.IsDir() && archive.Is(p) {
				name := strings.ReplaceAll(strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())), "_", " ")
				found = append(found, Game{Name: name, Source: FromArchive, Path: p})
			}
			return nil
		})
		if err != nil {
			return err
		}
	}

	used := map[string]bool{}
	for i, g := range found {
		if o, ok := old[string(g.Source)+"|"+g.Path]; ok {
			g.ID, g.SavePath, g.Args = o.ID, o.SavePath, o.Args
			if g.GameID == "" {
				g.GameID = o.GameID
			}
			if o.Name != "" && g.Source == FromArchive {
				g.Name = o.Name
			}
		}
		if g.ID == "" || used[g.ID] {
			g.ID = uniqueID(slug(g.Name), used)
		}
		used[g.ID] = true
		found[i] = g
	}
	sort.Slice(found, func(i, j int) bool { return strings.ToLower(found[i].Name) < strings.ToLower(found[j].Name) })
	l.Games = found
	return nil
}

// Title turns a game name into a search title: no "(Windows/Spanish)" variants,
// no file-name underscores, digits split from letters ("Phantasmagoria2" -> "Phantasmagoria 2").
func Title(name string) string {
	name = variant.ReplaceAllString(name, " ")
	name = strings.NewReplacer("_", " ", ".", " ").Replace(name)
	name = letterDigit.ReplaceAllString(name, "$1 $2")
	return strings.Join(strings.Fields(name), " ")
}

// ArtKey names a game's downloaded media. Versions of one game share it, so they share
// one cover, spine, manual, video and info file: "The Dig (Spanish)" and "Dig, The"
// are both "dig".
func ArtKey(name string) string {
	k := slug(Title(name))
	for _, a := range []string{"the", "a", "an"} {
		k = strings.TrimSuffix(strings.TrimPrefix(k, a+"-"), "-"+a)
	}
	return k
}

var (
	variant     = regexp.MustCompile(`\s*[\(\[][^\)\]]*[\)\]]`)
	letterDigit = regexp.MustCompile(`([a-zA-Z])(\d)`)
	nonSlug     = regexp.MustCompile(`[^a-z0-9]+`)
)

func slug(s string) string {
	s = strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if s == "" {
		return "game"
	}
	return s
}

func uniqueID(base string, used map[string]bool) string {
	id := base
	for n := 2; used[id]; n++ {
		id = base + "-" + strconv.Itoa(n)
	}
	return id
}
