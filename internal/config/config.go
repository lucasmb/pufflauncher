// Package config loads and saves config.toml, the user-editable settings.
package config

import (
	"bytes"
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	ScummVM   string `toml:"scummvm"`   // path to scummvm, which also scans ScummVM games; empty = auto-detect
	RetroArch string `toml:"retroarch"` // path to retroarch; empty = auto-detect
	// Emulators picks how each system (by folder name: "snes", "psx") plays: "" = auto,
	// "standalone" = its program, or a RetroArch core by name ("snes9x") or path.
	Emulators map[string]string `toml:"emulators"`
	// GameEmulators picks another for single games (by id, as `pufflauncher list` shows them).
	GameEmulators map[string]string `toml:"game_emulators"`
	// Programs are the standalone emulators per system ("dos" = dosbox; empty = auto-detect).
	// ScummVM's is the scummvm setting above.
	Programs map[string]string `toml:"programs"`
	// Replaced by emulators/programs; read once to carry old settings over, never written.
	Runner        string `toml:"runner,omitempty"`
	RetroArchCore string `toml:"retroarch_core,omitempty"`
	SNESCore      string `toml:"snes_core,omitempty"`
	DOSBox        string `toml:"dosbox,omitempty"`
	Theme         string `toml:"theme"`    // theme folder name; "default" is built in
	Language      string `toml:"language"` // UI language code ("es"), from the built-in or <config>/lang files; "" = the system's
	// SystemThemes picks another theme for a system (by folder name: "psx"); the rest use Theme.
	SystemThemes map[string]string `toml:"system_themes"`
	Zoom         float64           `toml:"zoom"`          // 0..1 size of the games in a library (1 = three to a row, two where the theme fits fewer); below 0 = the theme's
	TextSize     float64           `toml:"text_size"`     // text size against the theme's, 0.8..2; 0 = the theme's (1)
	Sort         string            `toml:"sort"`          // library order: "" (name), year, rating, genre or recent
	SortReverse  bool              `toml:"sort_reverse"`  // the sort's other way round: Z–A, newest first, lowest rated first…
	HideSortKey  bool              `toml:"hide_sort_key"` // don't mark where each sort group starts
	SearchBar    bool              `toml:"search_bar"`    // keep the search bar up; else it shows once a key is typed or Search is clicked
	// GameArt picks, per theme name, the picture a carousel theme shows for each game (theme.RingArts).
	GameArt        map[string]string `toml:"game_art"`
	Fullscreen     bool              `toml:"fullscreen"`          // start the app fullscreen
	PlayFullscreen bool              `toml:"play_fullscreen"`     // run ScummVM fullscreen and keep the app fullscreen around it
	NoLaunchAnim   bool              `toml:"no_launch_animation"` // start games at once, without the theme's box animation
	// Resume is what starting a game with a save state (or ScummVM save) to continue from does:
	// "" or "ask" asks, "always" continues from it, "off" starts the game as usual. Desktop only.
	Resume string `toml:"resume"`
	Mute   bool   `toml:"mute"` // no UI sounds or video sound; also keeps the audio device closed
	// Controls rebinds actions ("info", "flip"…) to key names ("F1") and "Pad <button>" ("Pad R2");
	// actions left out keep their defaults.
	Controls map[string][]string `toml:"controls"`
	GameDirs []string            `toml:"game_dirs"` // scanned for games
	// CustomSystems are systems made in settings ("steam"), listed with no folder: their games
	// are custom games (a command each), kept in library.json.
	CustomSystems []string `toml:"custom_systems"`
	AssetDirs     []string `toml:"asset_dirs"` // extra folders with cover/spine images
	MediaDir      string   `toml:"media_dir"`  // where downloaded media goes; empty = the cache folder's art/
	ThemeDirs     []string `toml:"theme_dirs"` // extra folders containing theme folders
	Icon          string   `toml:"icon"`       // window icon image; empty = OS default
	Scrapers      Scrapers `toml:"scrapers"`
	path          string
}

type Scrapers struct {
	Order   []string `toml:"order"`   // provider priority, first is tried first
	Use     string   `toml:"use"`     // "" = all providers in order; else just this one
	Spines  bool     `toml:"spines"`  // download box spines
	Manuals bool     `toml:"manuals"` // download PDF manuals
	Videos  bool     `toml:"videos"`  // download video previews
	Extras  []string `toml:"extras"`  // extra ScreenScraper images to download (scrape.Extras names)

	ScreenScraperUser     string `toml:"screenscraper_user"`
	ScreenScraperPassword string `toml:"screenscraper_password"`
	SteamGridDBKey        string `toml:"steamgriddb_key"`
}

// Load reads <dir>/config.toml. A missing file gives defaults; existed reports which.
func Load(dir string) (c *Config, existed bool, err error) {
	c = &Config{Theme: "default", Zoom: -1, PlayFullscreen: true, Scrapers: Scrapers{Spines: true, Extras: []string{"box3d", "mix"}, Order: NormOrder(nil)},
		Emulators: map[string]string{}, GameEmulators: map[string]string{}, Programs: map[string]string{}, path: filepath.Join(dir, "config.toml")}
	b, err := os.ReadFile(c.path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if _, err := toml.Decode(string(b), c); err != nil {
		return nil, true, err
	}
	c.Scrapers.Order = NormOrder(c.Scrapers.Order)
	c.migrate()
	return c, true, nil
}

// migrate moves the old per-emulator keys into emulators/programs.
func (c *Config) migrate() {
	if c.Emulators == nil { // the file had no [emulators] table
		c.Emulators = map[string]string{}
	}
	if c.GameEmulators == nil {
		c.GameEmulators = map[string]string{}
	}
	if c.Programs == nil {
		c.Programs = map[string]string{}
	}
	if c.Runner == "retroarch" && c.Emulators["scummvm"] == "" {
		c.Emulators["scummvm"] = cmp.Or(c.RetroArchCore, "scummvm")
	}
	if c.SNESCore != "" && c.Emulators["snes"] == "" {
		c.Emulators["snes"] = c.SNESCore
	}
	if c.DOSBox != "" && c.Programs["dos"] == "" {
		c.Programs["dos"] = c.DOSBox
	}
	c.Runner, c.RetroArchCore, c.SNESCore, c.DOSBox = "", "", "", ""
	// the built-in Carousel theme became Pufftheme
	if c.Theme == "carousel" {
		c.Theme = "pufftheme"
	}
	for sys, th := range c.SystemThemes {
		if th == "carousel" {
			c.SystemThemes[sys] = "pufftheme"
		}
	}
}

// ProviderNames are the scrapers pufflauncher knows, in their default order (free first).
var ProviderNames = []string{"libretro", "screenscraper", "steamgriddb"}

// NormOrder drops unknown or repeated names from order and appends missing known ones.
func NormOrder(order []string) []string {
	var out []string
	for _, n := range append(append([]string(nil), order...), ProviderNames...) {
		if slices.Contains(ProviderNames, n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// Save writes config.toml atomically. It may hold scraper passwords, so it is user-only.
func (c *Config) Save() error {
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("# pufflauncher settings. Edit here or in the in-app settings menu (Tab).\n\n")
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(buf.Bytes())
	if err == nil {
		err = f.Sync() // else a power cut right after the rename can leave an empty config.toml
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

// Path is where the config file lives.
func (c *Config) Path() string { return c.path }

// ThemeSearchDirs is <config>/themes followed by the user's extra theme dirs.
func (c *Config) ThemeSearchDirs() []string {
	return append([]string{filepath.Join(filepath.Dir(c.path), "themes")}, c.ThemeDirs...)
}

// ExpandHome expands a leading ~ in p to the home folder.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

// CleanDir expands a leading ~, makes the path absolute and checks it is a directory.
func CleanDir(p string) (string, error) {
	abs, err := filepath.Abs(ExpandHome(strings.TrimSpace(p)))
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", errors.New("not a folder: " + abs)
	}
	return abs, nil
}

// AddDir appends dir to list unless already present.
func AddDir(list []string, dir string) []string {
	if slices.Contains(list, dir) {
		return list
	}
	return append(list, dir)
}
