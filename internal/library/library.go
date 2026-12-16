// Package library keeps the list of games and knows how to scan for and launch them.
package library

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lucasmb/pufflauncher/internal/archive"
	"github.com/lucasmb/pufflauncher/internal/scummvm"
)

// Source is where a game comes from.
type Source string

const (
	FromTarget  Source = "target"  // configured in scummvm.ini; Path is the target name
	FromDir     Source = "dir"     // plain game folder
	FromArchive Source = "archive" // sqsh image
	FromROM     Source = "rom"     // ROM, disc image or zipped game file
	FromCustom  Source = "custom"  // made in settings: runs Command; no Path, scans leave it be
)

// The systems with code of their own; the others in Systems are ROM systems. Each is the
// subfolder of a game dir that holds its games, as in ES-DE: <dir>/scummvm, <dir>/dos,
// <dir>/snes and so on.
const (
	ScummVM = "scummvm"
	DOS     = "dos"
	SNES    = "snes"
)

// dosFiles are whole DOS games in one file; only the DOSBox Pure core plays them.
var dosFiles = []string{".zip", ".dosz"}

// scummvmFiles name a ScummVM game id (ES-DE uses both).
var scummvmFiles = []string{".scummvm", ".svm"}

type Game struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Source   Source   `json:"source"`
	Path     string   `json:"path"`
	GameID   string   `json:"gameId,omitempty"`   // engine:gameid, empty until detected
	Title    string   `json:"title,omitempty"`    // ScummVM's own (English) name for GameID: media is looked up by it, whatever the folder is called
	SavePath string   `json:"savePath,omitempty"` // override; default is <config>/saves/<id>
	Args     []string `json:"args,omitempty"`     // extra scummvm args, e.g. --fullscreen
	System   string   `json:"system,omitempty"`   // one of Systems; "" is ScummVM (libraries from before systems)
	Favorite bool     `json:"favorite,omitempty"`
	Stars    float64  `json:"stars,omitempty"` // the player's own rating, 0.5..5 in half stars; 0 = not rated
	// Group is the subfolder of snes/ the ROM is in ("translations", "homebrew"); "" = main library.
	Group string `json:"group,omitempty"`
	// LastPlayed is when the game was last started, Added when a scan first found it and
	// Seen when a scan last found it, in Unix seconds; 0 = never or unknown.
	LastPlayed int64 `json:"lastPlayed,omitempty"`
	Added      int64 `json:"added,omitempty"`
	Seen       int64 `json:"seen,omitempty"`
	// Missing games were not found by the last scan (drive unplugged, ScummVM not found).
	// They are hidden but keep their data, and come back as they were when found again.
	Missing bool `json:"missing,omitempty"`
	// A custom game (FromCustom) runs Command, a shell command line, in Dir; its pictures are
	// in Assets, named by kind (cover.png, fanart.jpg, screenshot.png, logo.png, video.mp4…).
	Command string `json:"command,omitempty"`
	Dir     string `json:"dir,omitempty"`
	Assets  string `json:"assets,omitempty"`
}

// forgetAfter is how long a missing game is kept before a scan drops it for good.
const forgetAfter = 90 * 24 * time.Hour

// Sys is the game's system, with old entries counted as ScummVM.
func (g Game) Sys() string { return cmp.Or(g.System, ScummVM) }

// Library is the saved game list plus where it lives on disk.
type Library struct {
	Games    []Game            `json:"games"`
	Roots    []string          `json:"roots,omitempty"` // legacy: moved to config.toml game_dirs
	ConfDir  string            `json:"-"`
	CacheDir string            `json:"-"`
	OnScan   func(path string) `json:"-"` // called with each file or folder a scan looks at, if set
	mod      time.Time         // library.json's mtime when last loaded or saved, see Changed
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
	l.mod = l.fileMod()
	return l, json.Unmarshal(b, l)
}

func (l *Library) fileMod() time.Time {
	st, err := os.Stat(filepath.Join(l.ConfDir, "library.json"))
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// Reload reads library.json again when another process (like `pufflauncher scan`) rewrote
// it since this library was loaded or saved, and reports whether it did.
func (l *Library) Reload() (bool, error) {
	if l.fileMod().Equal(l.mod) {
		return false, nil
	}
	n, err := Load(l.ConfDir, l.CacheDir)
	if err != nil {
		return false, err
	}
	l.Games, l.mod = n.Games, n.mod
	return true, nil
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
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync() // else a power cut right after the rename can leave an empty library.json
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(l.ConfDir, "library.json")); err != nil {
		return err
	}
	l.mod = l.fileMod()
	return nil
}

// AddCustom adds a custom game named name to system sys and returns it.
func (l *Library) AddCustom(sys, name string) *Game {
	used := map[string]bool{}
	for _, g := range l.Games {
		used[g.ID] = true
	}
	l.Games = append(l.Games, Game{ID: uniqueID(slug(name), used), Name: name, Source: FromCustom, System: sys, Added: time.Now().Unix()})
	return &l.Games[len(l.Games)-1]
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

// Scan rebuilds the game list from the scummvm/, dos/ and snes/
// folders of each root, keeping user data (SavePath, Args, GameID, favorites, play
// times) for games already known. bin may be "" when ScummVM is not installed: then only
// .scummvm files are found for ScummVM. skipped lists roots with none of those folders.
// Known games it doesn't find are kept as Missing for forgetAfter, so an unplugged drive
// or a wrong ScummVM path costs no favorites, play times or save folders.
func (l *Library) Scan(bin string, roots []string) (skipped []string, err error) {
	return l.ScanSystem(bin, roots, "")
}

// ScanSystem is Scan for one system's folders (only, a folder name like "snes"); the other
// systems' games are kept as they are. "" scans them all.
func (l *Library) ScanSystem(bin string, roots []string, only string) (skipped []string, err error) {
	var games, custom []Game // custom games are on no disk: kept as they are
	for _, g := range l.Games {
		if g.Source == FromCustom {
			custom = append(custom, g)
		} else {
			games = append(games, g)
		}
	}
	old := map[string]Game{}    // keyed by source+path, which is stable across scans
	legacy := map[string]Game{} // a .scummvm file right in scummvm/ once had that folder as its path
	for _, g := range games {
		old[string(g.Source)+"|"+g.Path] = g
		if g.Source == FromDir && g.GameID != "" {
			legacy[g.Path+"|"+g.GameID] = g
		}
	}
	note := func(p string) {
		if l.OnScan != nil {
			l.OnScan(p)
		}
	}
	want := func(sys string) bool { return only == "" || only == sys }
	var found []Game
	for _, root := range roots {
		n := len(found)
		has := false
		if d := filepath.Join(root, ScummVM); isDir(d) {
			has = true
			if want(ScummVM) {
				found = append(found, scanScummVM(bin, d, note)...)
			}
		}
		if d := filepath.Join(root, DOS); isDir(d) {
			has = true
			if want(DOS) {
				found = append(found, scanDOS(d, "", note)...)
			}
		}
		for _, s := range Systems {
			if d := filepath.Join(root, s.Name); s.Exts != nil && isDir(d) {
				has = true
				if want(s.Name) {
					found = append(found, scanROMs(s, d, note)...)
				}
			}
		}
		if !has {
			skipped = append(skipped, root)
			slog.Warn("game folder has no system subfolder (scummvm, dos, snes, psx…)", "dir", root)
		}
		slog.Debug("scanned", "dir", root, "games", len(found)-n)
	}

	titles := map[string]string{}
	if bin != "" && want(ScummVM) {
		titles = scummvm.Titles(bin)
	}
	now := time.Now()
	seen := map[string]bool{}
	var kept []Game // other systems' games, when only one is scanned
	for _, o := range games {
		if !want(o.Sys()) {
			seen[string(o.Source)+"|"+o.Path] = true
			kept = append(kept, o)
		}
	}
	for i, g := range found {
		key := string(g.Source) + "|" + g.Path
		seen[key] = true
		g.Added, g.Seen = now.Unix(), now.Unix()
		o, ok := old[key]
		if lo, lok := legacy[filepath.Dir(g.Path)+"|"+g.GameID]; !ok && lok && g.Source == FromDir && hasExt(g.Path, scummvmFiles) {
			o, ok = lo, true
			seen[string(lo.Source)+"|"+lo.Path] = true // carried over, not missing
		}
		if ok {
			g.ID, g.SavePath, g.Args, g.Favorite, g.LastPlayed, g.Stars = o.ID, o.SavePath, o.Args, o.Favorite, o.LastPlayed, o.Stars
			if o.Added != 0 {
				g.Added = o.Added
			}
			if g.GameID == "" {
				g.GameID = o.GameID
			}
			if o.Name != "" && g.Source == FromArchive {
				g.Name = o.Name
			}
			g.Title = o.Title // kept when ScummVM isn't there to ask
		}
		if t := titles[g.GameID]; t != "" && g.Sys() == ScummVM {
			g.Title = t
		}
		found[i] = g
	}
	// A game moved to another folder (as the ES-DE layout asks) is the same game: a new one
	// with the same system and file/folder name as exactly one old one not found takes it over.
	gone := map[string][]Game{}
	for _, o := range games {
		if !seen[string(o.Source)+"|"+o.Path] && o.Source != FromTarget {
			k := o.Sys() + "|" + filepath.Base(o.Path)
			gone[k] = append(gone[k], o)
		}
	}
	for i, g := range found {
		k := g.Sys() + "|" + filepath.Base(g.Path)
		if g.ID != "" || len(gone[k]) != 1 { // already known, or carried over from its old path
			continue
		}
		o := gone[k][0]
		g.ID, g.SavePath, g.Args, g.Favorite, g.LastPlayed, g.Stars, g.Added = o.ID, o.SavePath, o.Args, o.Favorite, o.LastPlayed, o.Stars, cmp.Or(o.Added, g.Added)
		found[i] = g
		seen[string(o.Source)+"|"+o.Path] = true // moved, not missing
		delete(gone, k)
	}
	for _, o := range games { // not found this time: keep a while, hidden
		if !seen[string(o.Source)+"|"+o.Path] && o.Source != FromTarget && o.Seen != 0 && now.Sub(time.Unix(o.Seen, 0)) < forgetAfter {
			o.Missing = true
			found = append(found, o)
		}
	}
	found = append(append(found, kept...), custom...)
	// Known games get their IDs first, so a new game of the same name can't take an old
	// one's ID (and with it that game's save folder, saves/<id>). A repeated ID (older scans
	// gave .scummvm files right in scummvm/ one shared ID) stays with the game named like it
	// ("sky" with Sky), else the first; the others get new ones.
	keep := map[string]int{} // ID → index of the game that keeps it
	for i, g := range found {
		j, ok := keep[g.ID]
		if g.ID != "" && (!ok || g.ID == slug(g.Name) && found[j].ID != slug(found[j].Name)) {
			keep[g.ID] = i
		}
	}
	used := map[string]bool{}
	for i, g := range found {
		if g.ID != "" && keep[g.ID] != i {
			found[i].ID = ""
		}
		used[g.ID] = g.ID != ""
	}
	for i := range found {
		if found[i].ID == "" {
			found[i].ID = uniqueID(slug(found[i].Name), used)
			used[found[i].ID] = true
		}
	}
	sort.Slice(found, func(i, j int) bool { return strings.ToLower(found[i].Name) < strings.ToLower(found[j].Name) })
	l.Games = found
	return skipped, nil
}

// scanDOS finds the DOS games in dir: folders with a .bat or .conf in them, .zip /
// .dosz files, and .sqsh images (alone or in a folder of their own). A folder holding several game folders, or no program, is a group
// (dos/DOSPACK/ALADDIN is ALADDIN in group DOSPACK), one level deep.
func scanDOS(dir, group string, note func(string)) []Game {
	var games []Game
	es, _ := os.ReadDir(dir) // an unreadable folder just has no games
	for _, e := range es {
		note(filepath.Join(dir, e.Name()))
		switch p := filepath.Join(dir, e.Name()); {
		case e.IsDir() && isBIOS(e.Name()):
		case e.IsDir() && !hasProgram(p) && squashIn(p) != "": // "Dune 2/Dune 2.sqsh"
			games = append(games, Game{Name: e.Name(), Source: FromArchive, Path: squashIn(p), System: DOS, Group: group})
		case archive.IsSquash(p):
			games = append(games, Game{Name: fileTitle(p), Source: FromArchive, Path: p, System: DOS, Group: group})
		case e.IsDir() && (group != "" || hasProgram(p) && gameDirs(p) < 2):
			games = append(games, Game{Name: e.Name(), Source: FromDir, Path: p, System: DOS, Group: group})
		case e.IsDir():
			games = append(games, scanDOS(p, e.Name(), note)...)
		case hasExt(p, dosFiles):
			games = append(games, Game{Name: fileTitle(p), Source: FromROM, Path: p, System: DOS, Group: group})
		}
	}
	return games
}

// hasProgram reports whether dir directly holds a .bat or .conf to start DOSBox with.
func hasProgram(dir string) bool {
	es, _ := os.ReadDir(dir)
	return slices.ContainsFunc(es, func(e os.DirEntry) bool { return hasExt(e.Name(), dosStartExts) })
}

var dosStartExts = []string{".bat", ".conf"}

// gameDirs counts dir's subfolders that hold a program: a game pack has many.
func gameDirs(dir string) int {
	es, _ := os.ReadDir(dir)
	n := 0
	for _, e := range es {
		if e.IsDir() && hasProgram(filepath.Join(dir, e.Name())) {
			n++
		}
	}
	return n
}

// scanScummVM finds the ScummVM games in dir, laid out as ES-DE recommends: a folder per
// game ("Beneath a Steel Sky/" or "sky.scummvm/") with a .scummvm file right in it whose
// text is the game id; also .sqsh images, and whatever `scummvm --detect` recognizes in
// the other folders. A .scummvm file deeper inside a game folder is not looked for.
func scanScummVM(bin, dir string, note func(string)) []Game {
	var games []Game
	named := map[string]bool{} // folders a .scummvm file already describes
	es, _ := os.ReadDir(dir)   // an unreadable folder just has no games
	for _, e := range es {
		p := filepath.Join(dir, e.Name())
		note(p)
		switch {
		case e.IsDir():
			if g, ok := scummvmFolder(p); ok {
				named[p] = true
				games = append(games, g)
			}
		case hasExt(p, scummvmFiles): // right in scummvm/: the data is there too. Path is the file, so each game has its own
			games = append(games, Game{Name: fileTitle(p), Source: FromDir, Path: p, GameID: scummvmID(p), System: ScummVM})
		case archive.IsSquash(p):
			games = append(games, Game{Name: fileTitle(p), Source: FromArchive, Path: p, System: ScummVM})
		}
	}
	if bin == "" {
		return games
	}
	note("ScummVM is detecting games in " + dir)
	ms, _ := scummvm.Detect(bin, dir, true) // never fails: no output is no games
	inNamed := func(p string) bool {        // a game's own subfolder (extras, demos) is part of it
		for p = filepath.Clean(p); p != dir && p != filepath.Dir(p); p = filepath.Dir(p) {
			if named[p] {
				return true
			}
		}
		return false
	}
	for _, m := range ms {
		if !inNamed(m.Path) {
			games = append(games, Game{Name: m.Description, Source: FromDir, Path: m.Path, GameID: m.GameID, System: ScummVM})
		}
	}
	return games
}

// scummvmFolder reads the game folder p by the .scummvm (or .svm) file right in it: the one
// named like the folder ("sky.scummvm/sky.scummvm") if there is one, else the first. A
// folder holding a .sqsh image is that image's game, with or without a .scummvm file.
func scummvmFolder(p string) (Game, bool) {
	es, _ := os.ReadDir(p)
	f := ""
	for _, e := range es {
		if n := e.Name(); e.Type().IsRegular() && hasExt(n, scummvmFiles) && (f == "" || n == filepath.Base(p)) {
			f = n
		}
	}
	g := Game{Name: fileTitle(p), Source: FromDir, Path: p, System: ScummVM}
	if sq := squashIn(p); sq != "" {
		g.Source, g.Path = FromArchive, sq
	} else if f == "" {
		return Game{}, false
	}
	if f != "" {
		g.GameID = scummvmID(filepath.Join(p, f))
	}
	return g, true
}

// squashIn is the .sqsh image right in folder p, if it holds exactly one.
func squashIn(p string) string {
	es, _ := os.ReadDir(p)
	found := ""
	for _, e := range es {
		if e.Type().IsRegular() && archive.IsSquash(e.Name()) {
			if found != "" {
				return ""
			}
			found = filepath.Join(p, e.Name())
		}
	}
	return found
}

// scummvmID is the game id a .scummvm file holds. An empty file is named by its id
// ("monkey2.scummvm", as Batocera does), or is detected when its name has spaces and so
// can't be one.
func scummvmID(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		slog.Warn("read .scummvm file", "path", p, "err", err)
	}
	id := strings.TrimSpace(string(b))
	if id == "" && !strings.ContainsAny(trimExt(p), " \t") {
		id = trimExt(p)
	}
	return id
}

// isBIOS reports whether a folder holds BIOS files (bios/, BIOS/), which are not games.
func isBIOS(name string) bool { return strings.EqualFold(name, "bios") }

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func hasExt(p string, exts []string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	for _, e := range exts {
		if ext == e {
			return true
		}
	}
	return false
}

// fileTitle is a file name without its extension or underscores.
func fileTitle(p string) string { return strings.ReplaceAll(trimExt(p), "_", " ") }

// Query is the name to look g's media up by: ScummVM's own title when it is known, else
// the folder or file name cleaned up by Title.
func Query(g Game) string { return Title(cmp.Or(strings.ReplaceAll(g.Title, ": ", " - "), g.Name)) }

// Title turns a game name into a search title: no "(Windows/Spanish)" variants,
// no file-name underscores, digits split from letters ("Phantasmagoria2" -> "Phantasmagoria 2").
func Title(name string) string {
	name = Variant.ReplaceAllString(name, " ")
	name = strings.NewReplacer("_", " ", ".", " ").Replace(name)
	name = letterDigit.ReplaceAllString(name, "$1 $2")
	return strings.Join(strings.Fields(name), " ")
}

// MediaKinds are the folders of a media folder, by kind of media: <system>/<folder>/<MediaName>.<ext>,
// as ES-DE lays out its downloaded_media (so either can use the other's). ES-DE's own: covers to
// marquees (its "marquees" are logos), manuals, videos; the rest only pufflauncher uses.
var MediaKinds = map[string]string{
	"cover": "covers", "back": "backcovers", "box3d": "3dboxes", "disc": "physicalmedia", "logo": "marquees",
	"screenshot": "screenshots", "titlescreen": "titlescreens", "fanart": "fanart", "mix": "miximages",
	"manual": "manuals", "video": "videos",
	"spine": "spines", "texture": "boxtextures", "marquee": "screenmarquees", "flyer": "flyers", "bezel": "bezels", "info": "info",
}

// MediaFile is where g's media of kind (see MediaKinds) is in media folder dir, without the extension.
func MediaFile(dir string, g Game, kind string) string {
	return filepath.Join(dir, g.Sys(), MediaKinds[kind], filepath.FromSlash(MediaName(g)))
}

// SystemPath is g's path inside its system folder, slash-separated ("RPG/Game (USA).chd"; a
// folder named like a ROM is the folder, "Game.m3u"), as ES-DE's gamelist.xml has it. A game
// in no <system> folder is its base name; a ScummVM target, its id.
func SystemPath(g Game) string {
	if g.Source == FromTarget || g.Path == "" {
		return cmp.Or(g.Path, g.ID)
	}
	p := filepath.ToSlash(g.Path)
	if d := path.Dir(p); path.Base(d) == path.Base(p) {
		p = d
	}
	if i := strings.LastIndex(p, "/"+g.Sys()+"/"); i >= 0 {
		return p[i+len(g.Sys())+2:]
	}
	return path.Base(p)
}

// MediaName names g's media files, as ES-DE does: SystemPath without a file's extension (a
// folder keeps its whole name). Each version of a game has its own.
func MediaName(g Game) string {
	p, full := SystemPath(g), filepath.ToSlash(g.Path)
	if g.Source == FromTarget || g.Source == FromDir && !hasExt(p, scummvmFiles) || path.Base(path.Dir(full)) == path.Base(full) {
		return p
	}
	return strings.TrimSuffix(p, path.Ext(p))
}

// MediaFolder is where older versions kept a game's media inside a media folder:
// <system>/<game>, the game named without its version tags ("(USA)", "[T-En]"), so the
// versions of a game shared one folder ("snes/Super Mario World"). See scrape.Migrate.
func MediaFolder(g Game) string {
	name := strings.Trim(unsafeName.ReplaceAllString(Title(g.Name), "-"), " .-")
	if name == "" {
		name = cmp.Or(g.ID, slug(g.Name))
	}
	return filepath.Join(g.Sys(), name)
}

// ArtKey named a game's media in the oldest, flat layout (see scrape.Migrate). Versions of one game share it, so they share
// one cover, spine, manual, video and info file: "The Dig (Spanish)" and "Dig, The"
// are both "dig". Other systems get a prefix ("snes-aladdin"), so the SNES and DOS
// Aladdin keep their own art.
func ArtKey(g Game) string {
	k := slug(Title(g.Name))
	for _, a := range []string{"the", "a", "an"} {
		k = strings.TrimSuffix(strings.TrimPrefix(k, a+"-"), "-"+a)
	}
	if g.Sys() != ScummVM {
		k = g.Sys() + "-" + k
	}
	return k
}

var (
	Variant     = regexp.MustCompile(`\s*[\(\[][^\)\]]*[\)\]]`) // a name's "(Windows/Spanish)" style brackets
	letterDigit = regexp.MustCompile(`([a-zA-Z])(\d)`)
	nonSlug     = regexp.MustCompile(`[^a-z0-9]+`)
	unsafeName  = regexp.MustCompile(`[/\\:*?"<>|\x00-\x1f]+`) // not allowed in a folder name on some system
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
