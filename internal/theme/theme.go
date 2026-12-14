// Package theme loads the look of the UI from theme.toml files.
//
// A theme is a folder holding theme.toml plus any images/fonts it names (paths are
// relative to the folder). Every field is optional: unset fields keep Default's value.
// Built-in themes live in builtin/ and double as examples.
package theme

import (
	"embed"
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Layouts a theme can pick.
const (
	Grid     = "grid"     // flat tiles with titles
	Spines   = "spines"   // boxes on shelves showing spines; the selected one turns to show its cover
	Fronts   = "fronts"   // box fronts facing out on shelves
	Carousel = "carousel" // one endless ring of boxes in perspective, turning to the selected one
	Rows     = "list"     // one game per row, a thumbnail and the name; zoom grows the text
)

type Theme struct {
	Name      string  `toml:"name"`
	Library   string  `toml:"library"` // theme whose settings this one starts from; its own keys win
	Layout    string  `toml:"layout"`
	Font      string  `toml:"font"` // .ttf/.otf file in the theme folder; empty = built-in
	FontSize  float64 `toml:"font_size"`
	SmallSize float64 `toml:"small_size"`
	Caption   float64 `toml:"caption_size"` // the selected game's name under shelves and the carousel
	CaptionAs string  `toml:"caption"`      // what that caption shows: see Captions
	Pad       float64 `toml:"padding"`
	Zoom      float64 `toml:"zoom"` // 0..1 size of the games in the library: 0 as the theme sizes them, 1 three to a row (two where it fits fewer); the user's setting wins

	Colors  `toml:"colors"`
	Tiles   `toml:"grid"`
	Shelf   Shelf   `toml:"shelf"`
	Effects Effects `toml:"effects"`
	Pane    Pane    `toml:"pane"`
	Ring    Ring    `toml:"carousel"`
	Back    Back    `toml:"background"`
	Count   Count   `toml:"count"`
	Box     Box     `toml:"box"`
	Systems Systems `toml:"systems"`

	// Aspect holds overrides per window shape (see Aspects), decoded over the rest.
	Aspect map[string]toml.Primitive `toml:"aspect"`
	Varies bool                      `toml:"-"` // some [aspect] table exists: reload when the window shape changes

	files, libFiles fs.FS // the theme's folder and its library theme's (built-ins: inside the binary), for images and fonts
}

// Captions: the selected game's name, its logo (the name until one is downloaded), or nothing.
var Captions = []string{"name", "logo", "none"}

// Aspects are the window shapes a theme can override settings for, as [aspect."4:3"].
var Aspects = []string{"16:9", "16:10", "4:3", "1:1"}

// Nearest is the entry of Aspects closest to a w × h window; portrait windows get 1:1.
func Nearest(w, h int) string {
	if h <= 0 {
		return Aspects[0]
	}
	r, best, out := float64(w)/float64(h), 99.0, ""
	for _, a := range Aspects {
		var x, y float64
		fmt.Sscanf(a, "%g:%g", &x, &y)
		if d := abs(r - x/y); d < best {
			best, out = d, a
		}
	}
	return out
}

func abs(x float64) float64 { return max(x, -x) }

// Systems is the page where a system is picked.
type Systems struct {
	Layout string   `toml:"layout"` // see SysLayouts
	Show   []string `toml:"show"`   // any of SysShow, in display order
	Image  string   `toml:"image"`  // per-system picture in the theme folder; {system} is its folder name
	Logo   bool     `toml:"logo"`   // the system's logo (downloaded from ScreenScraper, else built in) in place of image (and the label)
	ItemW  float64  `toml:"item_width"`
	ItemH  float64  `toml:"item_height"`
	Gap    float64  `toml:"gap"`
	Cards  bool     `toml:"cards"` // grid and strip: entries on cards; false = floating, others dimmed
	// Info overrides or adds to the built-in system info, keyed by folder name ([systems.info.snes]).
	Info map[string]SysInfo `toml:"info"`
}

type SysInfo struct {
	Label       string `toml:"label"`
	Maker       string `toml:"maker"`
	Year        int    `toml:"year"`
	Description string `toml:"description"`
}

// SysLayouts: list (rows), grid (cards wrapping across the window), strip (one row of
// cards, scrolling sideways around the selected one) or carousel (the library's ring, with
// the [carousel] spacing and reflection, turning to the selected system).
var SysLayouts = []string{"list", "grid", "strip", "carousel"}

// SysShow is what a system entry can show; description is the selected system's, under the entries.
var SysShow = []string{"image", "label", "maker", "year", "count", "description"}

type Colors struct {
	Bg        Color `toml:"background"`
	Panel     Color `toml:"panel"`
	Tile      Color `toml:"tile"`
	TileSel   Color `toml:"tile_selected"`
	Text      Color `toml:"text"`
	Dim       Color `toml:"text_dim"`
	Accent    Color `toml:"accent"`
	Wall      Color `toml:"wall_bottom"` // shelf layouts: wall gradient
	WallTop   Color `toml:"wall_top"`
	Plank     Color `toml:"plank"`
	PlankEdge Color `toml:"plank_edge"`
	CountCol  Color `toml:"count"` // games total; unset = text_dim
}

// Count is the games total ("12 / 40").
type Count struct {
	Format   string  `toml:"format"`   // {shown} and {total} are filled in; "" hides it
	Position string  `toml:"position"` // see CountPositions
	Size     float64 `toml:"size"`     // font size; 0 = small_size
}

// Box is how the selected box behaves: turning over, standing out, and starting its game.
type Box struct {
	Flip       bool    `toml:"flip"`        // F4 / X turns the selected box over to show its back
	Zoom       float64 `toml:"zoom"`        // size of the selected box, 1 = same as the others (1..2)
	Launch     string  `toml:"launch"`      // what the box does when its game starts: see Launches
	LaunchTime float64 `toml:"launch_time"` // seconds the launch animation takes (0..5)
	Media      string  `toml:"media"`       // what "open" slides into the drive: see BoxMedia
	Depth      float64 `toml:"depth"`       // fronts layout: boxes are solid, this deep (a share of their width, 0..0.5), their sides turned to the middle of the shelf; 0 = flat
	Gloss      float64 `toml:"gloss"`       // 0..1 shine of light on box fronts and spines, like a glossy print
}

// BoxMedia: auto picks each game's from its name and scraped year (and uses its scraped disc
// art); the others draw that medium for every game.
var BoxMedia = []string{"auto", "cd", "floppy", "cartridge"}

// Launches: open the case and slide the disc into a slot, fly the box to the middle, fly it
// there breaking up into big pixels like an 8-bit sprite, or nothing.
var Launches = []string{"open", "zoom", "pixel", "none"}

// CountPositions: in the search bar, at the right of the status line, or under the selected
// game's name (shelf and carousel layouts; grid falls back to search).
var CountPositions = []string{"search", "status", "caption"}

type Tiles struct {
	TileW float64 `toml:"tile_width"`
	TileH float64 `toml:"tile_height"`
	Gap   float64 `toml:"gap"`
}

type Shelf struct {
	BoxW       float64 `toml:"box_width"`
	BoxH       float64 `toml:"box_height"`
	SpineW     float64 `toml:"spine_width"`
	Gap        float64 `toml:"gap"`
	PlankH     float64 `toml:"plank_height"`
	Lift       float64 `toml:"lift"`       // how far the selected box rises
	RowGap     float64 `toml:"row_gap"`    // empty wall between one shelf's board and the boxes below it
	Background string  `toml:"background"` // old name for [background] image, still read
	Plank      string  `toml:"plank"`      // optional plank image, stretched along the shelf
	// Decor are pictures standing on the shelves (a plant, a figure), one per shelf in turn,
	// at alternate ends; "" leaves that shelf bare. Each takes decor_width beside the boxes.
	Decor  []string `toml:"decor"`
	DecorW float64  `toml:"decor_width"`
}

// Back is what is drawn behind the games: the theme's own picture and/or the selected game's
// art, with a darkening layer on top so text stays readable.
type Back struct {
	Image   string   `toml:"image"`    // picture in the theme folder; unset = the theme colours
	Fit     string   `toml:"fit"`      // cover, contain, stretch, tile or center (see BackFits)
	Dim     float64  `toml:"dim"`      // 0..1 darkening over the pictures
	GameArt []string `toml:"game_art"` // the selected game's art to show, first one it has: "cover" or a scraper extra name ("fanart", "screenshot", …)
}

// BackFits are the ways a background picture can fill the window.
var BackFits = []string{"cover", "contain", "stretch", "tile", "center"}

// Ring sets up the carousel layout. Boxes use the shelf's box_width / box_height.
type Ring struct {
	Spacing     float64 `toml:"spacing"`     // degrees between neighbouring boxes on the ring
	Radius      float64 `toml:"radius"`      // ring radius; bigger is flatter
	Reflection  float64 `toml:"reflection"`  // 0..1 strength of the mirror image under the boxes
	Art         string  `toml:"art"`         // see RingArts; the user can pick another in settings (Game art)
	Boxes       string  `toml:"boxes"`       // solid: covers are drawn as 3D boxes (spine on the side); flat: as cards
	Orientation string  `toml:"orientation"` // horizontal ring, vertical (a drum turning top to bottom) or wheel (a flat spin wheel)
	Position    string  `toml:"position"`    // vertical and wheel: center, left or right of the window
	Dim         float64 `toml:"dim"`         // 0..1 darkening of the games beside the front one
	Outline     float64 `toml:"outline"`     // accent outline around the front game, this wide; 0 = none
}

// Choices for the carousel settings.
var (
	// RingArts: disc is the cartridge / disc / floppy picture, titlescreen the title screen, logo
	// the game's title logo; a game without the one picked shows its cover (logo: its name).
	RingArts      = []string{"cover", "box3d", "disc", "logo", "titlescreen", "marquee"}
	RingBoxes     = []string{"solid", "flat"}
	RingOrients   = []string{"horizontal", "vertical", "wheel"}
	RingPositions = []string{"center", "left", "right"}
)

// Pane is the selected game's info panel. Its sections are stacked in the order given;
// in a pane wider than tall (e.g. at the bottom) the art sits left of the text.
type Pane struct {
	Position  string     `toml:"position"`   // right, left, bottom, top or none
	Size      float64    `toml:"size"`       // width for left/right, height for bottom/top; 1 or less is a share of the window (0.33)
	Sections  []string   `toml:"sections"`   // any of PaneSections, in display order
	Columns   [][]string `toml:"columns"`    // in place of sections: side by side columns of sections, left to right
	TitleLogo bool       `toml:"title_logo"` // the title section shows the game's logo, once downloaded, in place of its name
	TitleSz   float64    `toml:"title_size"` // the game's name
	TextSz    float64    `toml:"text_size"`  // everything else

	Fill        bool    `toml:"fill"`         // right/left: the pane runs the window's full height, flush with its edge (bottom: its full width)
	Radius      float64 `toml:"radius"`       // corner rounding; 0 = square (a filled pane is always square)
	Border      float64 `toml:"border"`       // outline width; 0 = none
	BorderColor Color   `toml:"border_color"` // unset = a faint accent
	Shadow      float64 `toml:"shadow"`       // 0..1 strength of the soft shadow around the pane (a filled one: along its inner edge); 0 = none
	Image       string  `toml:"image"`        // picture in the theme folder, stretched over the pane in place of the panel colour
	SysImage    string  `toml:"system_image"` // the "system" section's picture; {system} is its folder name; unset = [systems] image
	SysLogo     bool    `toml:"system_logo"`  // the "system" section shows the system's logo from ScreenScraper, once downloaded, before system_image
	Drawer      bool    `toml:"drawer"`       // hidden until a game is picked (Enter, or a click on the selected one), then slides in over the games; picking it again plays it, Back closes it
	Art         PaneArt `toml:"art"`
}

// PaneArt is the frame of the pane's "art" section: the game's picture and its video.
type PaneArt struct {
	Height      float64 `toml:"height"`       // 0..1 share of the pane's height it may take
	Fit         string  `toml:"fit"`          // contain (all of the picture, bars around it) or cover (fill the frame, cropped)
	Radius      float64 `toml:"radius"`       // corner rounding of the frame
	Border      float64 `toml:"border"`       // outline width; 0 = none
	BorderColor Color   `toml:"border_color"` // unset = a faint accent
	Bg          Color   `toml:"background"`   // a frame behind the picture; unset = none (transparent)
}

// PaneArtFits are the ways a picture fills the art frame.
var PaneArtFits = []string{"contain", "cover"}

// Pane positions and sections a theme can pick.
const (
	PaneRight  = "right"
	PaneLeft   = "left"
	PaneBottom = "bottom"
	PaneTop    = "top" // full width over the games; the search bar shows only while typing
	PaneNone   = "none"
)

var PaneSections = []string{"system", "art", "title", "details", "media", "description"}

type Effects struct {
	Vignette  float64 `toml:"vignette"`  // 0..1 darkening of the corners
	Scanlines float64 `toml:"scanlines"` // 0..1 CRT line strength
	Glow      float64 `toml:"glow"`      // 0..1 soft lamp light in the accent colour on the wall behind shelves
}

// Color is an RGBA color written as "#rrggbb" or "#rrggbbaa" in TOML.
type Color color.RGBA

func (c Color) RGBA() (r, g, b, a uint32) { return color.RGBA(c).RGBA() }

func (c *Color) UnmarshalText(b []byte) error {
	s := strings.TrimPrefix(string(b), "#")
	if len(s) == 6 {
		s += "ff"
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if len(s) != 8 || err != nil {
		return fmt.Errorf("bad color %q: want #rrggbb or #rrggbbaa", b)
	}
	a := v & 0xff
	pm := func(x uint64) uint8 { return uint8(x * a / 255) } // ebiten wants premultiplied alpha
	*c = Color{pm(v >> 24 & 0xff), pm(v >> 16 & 0xff), pm(v >> 8 & 0xff), uint8(a)}
	return nil
}

func Default() Theme {
	return Theme{
		Name: "Default", Layout: Grid, FontSize: 16, SmallSize: 13, Pad: 20, Caption: 21, CaptionAs: "name",
		Colors: Colors{
			// Sunset palette: #ffd319 #ff901f #ff2975 #c700b5 #b000ff (backgrounds are its purple, darkened)
			Bg:        Color{0x16, 0x0a, 0x20, 0xff},
			Panel:     Color{0x22, 0x10, 0x2f, 0xff},
			Tile:      Color{0x2d, 0x13, 0x40, 0xff},
			TileSel:   Color{0x4b, 0x1a, 0x6b, 0xff},
			Text:      Color{0xfd, 0xf0, 0xf6, 0xff},
			Dim:       Color{0xb8, 0x9c, 0xc8, 0xff},
			Accent:    Color{0xff, 0x29, 0x75, 0xff},
			Wall:      Color{0x16, 0x0a, 0x20, 0xff},
			WallTop:   Color{0x16, 0x0a, 0x20, 0xff},
			Plank:     Color{0x5c, 0x0a, 0x54, 0xff},
			PlankEdge: Color{0xc7, 0x00, 0xb5, 0xff},
		},
		Tiles: Tiles{TileW: 200, TileH: 150, Gap: 16},
		Shelf: Shelf{BoxW: 150, BoxH: 210, SpineW: 34, Gap: 8, PlankH: 22, Lift: 18, RowGap: 18, DecorW: 110},
		Back:  Back{Fit: "cover", GameArt: []string{"fanart", "screenshot"}, Dim: 0.55},
		Count: Count{Format: "{shown} / {total}", Position: "search"},
		Box:   Box{Flip: true, Zoom: 1.06, Launch: "open", LaunchTime: 1.6, Media: "auto"},
		Ring: Ring{Spacing: 22, Radius: 600, Reflection: 0.3, Art: "box3d", Boxes: "solid",
			Orientation: "horizontal", Position: "center"},
		Pane: Pane{Position: PaneRight, Size: 0.33, Sections: slices.Clone(PaneSections), TitleSz: 24, TextSz: 15, // clone: toml decodes into it in place
			Fill: true, Radius: 16, Shadow: 0.6, Art: PaneArt{Height: 0.7, Fit: "contain", Radius: 10}},
		Systems: Systems{Layout: "list", Show: []string{"image", "label", "count"}, Image: "machines/{system}.png",
			ItemW: 260, ItemH: 200, Gap: 20, Cards: true},
	}
}

//go:embed builtin
var builtin embed.FS

// shared holds pictures of each system any theme can name: logos/, controllers/ and machines/
// <system>.png (free pictures from Wikimedia Commons, see systems/CREDITS.md). A theme's own file at the same path wins.
//
//go:embed systems
var shared embed.FS

var sharedFiles, _ = fs.Sub(shared, "systems")

// List returns built-in theme names, then every folder under dirs holding a theme.toml.
func List(dirs []string) []string {
	names := []string{"default"}
	seen := map[string]bool{"default": true}
	ents, _ := builtin.ReadDir("builtin")
	for _, e := range ents {
		names = append(names, e.Name())
		seen[e.Name()] = true
	}
	for _, d := range dirs {
		ents, _ := os.ReadDir(d) // missing theme dirs are fine
		for _, e := range ents {
			if e.IsDir() && !seen[e.Name()] {
				if _, err := os.Stat(filepath.Join(d, e.Name(), "theme.toml")); err == nil {
					names = append(names, e.Name())
					seen[e.Name()] = true
				}
			}
		}
	}
	return names
}

// Load finds theme name in dirs (user themes win over built-ins with the same name), for a
// window of shape aspect (see Nearest). A theme naming a library theme is decoded over it.
func Load(name string, dirs []string, aspect string) (Theme, error) {
	t := Default()
	b, files, where, err := find(name, dirs)
	if err != nil {
		return t, err
	}
	var head struct{ Library string }
	toml.Decode(string(b), &head) // errors show up in the full decode below
	if head.Library != "" && head.Library != name {
		lb, lfiles, lwhere, err := find(head.Library, dirs)
		if err != nil {
			return Default(), fmt.Errorf("%s/theme.toml: library %w", where, err)
		}
		if err := decode(&t, lb, lwhere, aspect); err != nil {
			return Default(), err
		}
		t.libFiles = lfiles
	}
	t.files = files
	return t, decode(&t, b, where, aspect)
}

// defaultTOML is what the default theme sets for itself only: Default is every theme's start.
const defaultTOML = "layout = \"list\"\n[systems]\nlayout = \"grid\"\nlogo = true\n"

// find reads theme name's theme.toml: its bytes, folder (nil for default) and a name for errors.
func find(name string, dirs []string) (b []byte, files fs.FS, where string, err error) {
	if name == "" || name == "default" {
		return []byte(defaultTOML), nil, "default", nil
	}
	for _, d := range dirs {
		dir := filepath.Join(d, name)
		if b, err := os.ReadFile(filepath.Join(dir, "theme.toml")); err == nil {
			return b, diskFS(dir), dir, nil
		}
	}
	if b, err = builtin.ReadFile("builtin/" + name + "/theme.toml"); err != nil {
		return nil, nil, "", fmt.Errorf("theme %q not found", name)
	}
	files, _ = fs.Sub(builtin, "builtin/"+name) // name is a valid path: the read above worked
	return b, files, "built-in " + name, nil
}

// diskFS is a theme folder on disk. Unlike os.DirFS it lets theme paths climb out with ../.
type diskFS string

func (d diskFS) Open(p string) (fs.File, error) { return os.Open(filepath.Join(string(d), p)) }

func decode(t *Theme, b []byte, where, aspect string) error {
	t.Aspect = nil // tables are tied to this file's metadata
	md, err := toml.Decode(string(b), t)
	if err != nil {
		return fmt.Errorf("%s/theme.toml: %w", where, err)
	}
	for k := range t.Aspect {
		if !slices.Contains(Aspects, k) {
			return fmt.Errorf("%s/theme.toml: aspect must be one of %v, not %q", where, Aspects, k)
		}
	}
	t.Varies = t.Varies || len(t.Aspect) > 0
	if p, ok := t.Aspect[aspect]; ok {
		if err := md.PrimitiveDecode(p, t); err != nil {
			return fmt.Errorf("%s/theme.toml [aspect.%q]: %w", where, aspect, err)
		}
	}
	switch t.Layout {
	case Grid, Spines, Fronts, Carousel, Rows:
	default:
		return fmt.Errorf("%s/theme.toml: layout must be grid, list, spines, fronts or carousel, not %q", where, t.Layout)
	}
	if t.Back.Image == "" {
		t.Back.Image = t.Shelf.Background
	}
	if !slices.Contains(BackFits, t.Back.Fit) {
		return fmt.Errorf("%s/theme.toml: background fit must be one of %v, not %q", where, BackFits, t.Back.Fit)
	}
	if t.Back.Dim < 0 || t.Back.Dim > 1 {
		return fmt.Errorf("%s/theme.toml: background dim must be 0..1", where)
	}
	for _, c := range []struct {
		key, val string
		ok       []string
	}{
		{"art", t.Ring.Art, RingArts}, {"boxes", t.Ring.Boxes, RingBoxes},
		{"orientation", t.Ring.Orientation, RingOrients}, {"position", t.Ring.Position, RingPositions},
	} {
		if !slices.Contains(c.ok, c.val) {
			return fmt.Errorf("%s/theme.toml: carousel %s must be one of %v, not %q", where, c.key, c.ok, c.val)
		}
	}
	if !slices.Contains(CountPositions, t.Count.Position) || t.Count.Size < 0 {
		return fmt.Errorf("%s/theme.toml: count position must be one of %v (and size 0 or more), not %q", where, CountPositions, t.Count.Position)
	}
	if !slices.Contains(Launches, t.Box.Launch) || t.Box.Zoom < 1 || t.Box.Zoom > 2 || t.Box.LaunchTime < 0 || t.Box.LaunchTime > 5 ||
		!slices.Contains(BoxMedia, t.Box.Media) {
		return fmt.Errorf("%s/theme.toml: box launch must be one of %v, media one of %v, zoom 1..2 and launch_time 0..5 seconds", where, Launches, BoxMedia)
	}
	if t.Box.Depth < 0 || t.Box.Depth > 0.5 || t.Box.Gloss < 0 || t.Box.Gloss > 1 {
		return fmt.Errorf("%s/theme.toml: box depth must be 0..0.5 and gloss 0..1", where)
	}
	if t.Ring.Spacing < 5 || t.Ring.Spacing > 90 || t.Ring.Radius <= 0 || t.Ring.Dim < 0 || t.Ring.Dim > 1 || t.Ring.Outline < 0 {
		return fmt.Errorf("%s/theme.toml: carousel spacing must be 5..90 degrees, radius above 0, dim 0..1 and outline 0 or more", where)
	}
	switch t.Pane.Position {
	case PaneRight, PaneLeft, PaneBottom, PaneTop, PaneNone:
	default:
		return fmt.Errorf("%s/theme.toml: pane position must be right, left, bottom, top or none, not %q", where, t.Pane.Position)
	}
	for _, s := range slices.Concat(append([][]string{t.Pane.Sections}, t.Pane.Columns...)...) {
		if !slices.Contains(PaneSections, s) {
			return fmt.Errorf("%s/theme.toml: unknown pane section %q (use %v)", where, s, PaneSections)
		}
	}
	if !slices.Contains(Captions, t.CaptionAs) {
		return fmt.Errorf("%s/theme.toml: caption must be one of %v, not %q", where, Captions, t.CaptionAs)
	}
	if t.Shelf.DecorW <= 0 || t.Shelf.RowGap < 0 {
		return fmt.Errorf("%s/theme.toml: shelf decor_width must be above 0 and row_gap 0 or more", where)
	}
	if t.Pane.Size <= 0 || t.Pane.TitleSz <= 0 || t.Pane.TextSz <= 0 || t.Caption <= 0 {
		return fmt.Errorf("%s/theme.toml: pane size, title_size, text_size and caption_size must be above 0", where)
	}
	if p := t.Pane; p.Radius < 0 || p.Border < 0 || p.Shadow < 0 || p.Shadow > 1 || p.Art.Radius < 0 || p.Art.Border < 0 ||
		p.Art.Height <= 0 || p.Art.Height > 1 || !slices.Contains(PaneArtFits, p.Art.Fit) {
		return fmt.Errorf("%s/theme.toml: pane radius and border must be 0 or more, shadow 0..1, art height above 0 up to 1 and art fit one of %v", where, PaneArtFits)
	}
	if t.Zoom < 0 || t.Zoom > 1 {
		return fmt.Errorf("%s/theme.toml: zoom must be 0..1", where)
	}
	if !slices.Contains(SysLayouts, t.Systems.Layout) || t.Systems.ItemW <= 0 || t.Systems.ItemH <= 0 || t.Systems.Gap < 0 {
		return fmt.Errorf("%s/theme.toml: systems layout must be one of %v, item_width and item_height above 0", where, SysLayouts)
	}
	for _, s := range t.Systems.Show {
		if !slices.Contains(SysShow, s) {
			return fmt.Errorf("%s/theme.toml: unknown systems show %q (use %v)", where, s, SysShow)
		}
	}
	return nil
}

// ReadFile reads a file named in theme.toml from the theme's folder, else its library theme's,
// else the shared system pictures. An unset or missing file gives an error matching fs.ErrNotExist.
func (t Theme) ReadFile(p string) ([]byte, error) {
	for _, f := range []fs.FS{t.files, t.libFiles, sharedFiles} {
		if f != nil && p != "" {
			if b, err := fs.ReadFile(f, p); !errors.Is(err, fs.ErrNotExist) {
				return b, err
			}
		}
	}
	return nil, fs.ErrNotExist
}
