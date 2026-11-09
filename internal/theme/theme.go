// Package theme loads the look of the UI from theme.toml files.
//
// A theme is a folder holding theme.toml plus any images/fonts it names (paths are
// relative to the folder). Every field is optional: unset fields keep Default's value.
// Built-in themes live in builtin/ and double as examples.
package theme

import (
	"embed"
	"fmt"
	"image/color"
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
)

type Theme struct {
	Name      string  `toml:"name"`
	Layout    string  `toml:"layout"`
	Font      string  `toml:"font"` // .ttf/.otf file in the theme folder; empty = built-in
	FontSize  float64 `toml:"font_size"`
	SmallSize float64 `toml:"small_size"`
	Caption   float64 `toml:"caption_size"` // the selected game's name under shelves and the carousel
	Pad       float64 `toml:"padding"`

	Colors  `toml:"colors"`
	Tiles   `toml:"grid"`
	Shelf   Shelf   `toml:"shelf"`
	Effects Effects `toml:"effects"`
	Pane    Pane    `toml:"pane"`
	Ring    Ring    `toml:"carousel"`
	Back    Back    `toml:"background"`
	Count   Count   `toml:"count"`
	Box     Box     `toml:"box"`

	Dir string `toml:"-"` // theme folder; "" for built-ins
}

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
	Background string  `toml:"background"` // old name for [background] image, still read
	Plank      string  `toml:"plank"`      // optional plank image, stretched along the shelf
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
	Art         string  `toml:"art"`         // box3d, cover, logo or marquee (see RingArts)
	Boxes       string  `toml:"boxes"`       // solid: covers are drawn as 3D boxes (spine on the side); flat: as cards
	Orientation string  `toml:"orientation"` // horizontal ring, or vertical (a wheel turning top to bottom)
	Position    string  `toml:"position"`    // vertical ring: center, left or right of the window
}

// Choices for the carousel settings.
var (
	RingArts      = []string{"box3d", "cover", "logo", "marquee"}
	RingBoxes     = []string{"solid", "flat"}
	RingOrients   = []string{"horizontal", "vertical"}
	RingPositions = []string{"center", "left", "right"}
)

// Pane is the selected game's info panel. Its sections are stacked in the order given;
// in a pane wider than tall (e.g. at the bottom) the art sits left of the text.
type Pane struct {
	Position string   `toml:"position"`   // right, left, bottom or none
	Size     float64  `toml:"size"`       // width for left/right, height for bottom
	Sections []string `toml:"sections"`   // any of PaneSections, in display order
	TitleSz  float64  `toml:"title_size"` // the game's name
	TextSz   float64  `toml:"text_size"`  // everything else
}

// Pane positions and sections a theme can pick.
const (
	PaneRight  = "right"
	PaneLeft   = "left"
	PaneBottom = "bottom"
	PaneNone   = "none"
)

var PaneSections = []string{"art", "title", "details", "media", "description"}

type Effects struct {
	Vignette  float64 `toml:"vignette"`  // 0..1 darkening of the corners
	Scanlines float64 `toml:"scanlines"` // 0..1 CRT line strength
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
		Name: "Default", Layout: Grid, FontSize: 16, SmallSize: 13, Pad: 20, Caption: 21,
		Colors: Colors{
			Bg:        Color{0x16, 0x17, 0x1d, 0xff},
			Panel:     Color{0x20, 0x22, 0x2b, 0xff},
			Tile:      Color{0x2b, 0x2e, 0x3a, 0xff},
			TileSel:   Color{0x3a, 0x3f, 0x52, 0xff},
			Text:      Color{0xee, 0xee, 0xf2, 0xff},
			Dim:       Color{0x9a, 0x9d, 0xab, 0xff},
			Accent:    Color{0xf2, 0xa9, 0x3b, 0xff},
			Wall:      Color{0x16, 0x17, 0x1d, 0xff},
			WallTop:   Color{0x16, 0x17, 0x1d, 0xff},
			Plank:     Color{0x5a, 0x3a, 0x22, 0xff},
			PlankEdge: Color{0x8a, 0x5e, 0x3a, 0xff},
		},
		Tiles: Tiles{TileW: 200, TileH: 150, Gap: 16},
		Shelf: Shelf{BoxW: 150, BoxH: 210, SpineW: 34, Gap: 4, PlankH: 22, Lift: 18},
		Back:  Back{Fit: "cover"},
		Count: Count{Format: "{shown} / {total}", Position: "search"},
		Box:   Box{Flip: true, Zoom: 1.06, Launch: "open", LaunchTime: 1.6, Media: "auto"},
		Ring: Ring{Spacing: 22, Radius: 600, Reflection: 0.3, Art: "box3d", Boxes: "solid",
			Orientation: "horizontal", Position: "center"},
		Pane: Pane{Position: PaneRight, Size: 340, Sections: slices.Clone(PaneSections), TitleSz: 24, TextSz: 15}, // clone: toml decodes into it in place
	}
}

//go:embed builtin
var builtin embed.FS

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

// Load finds theme name in dirs (user themes win over built-ins with the same name).
func Load(name string, dirs []string) (Theme, error) {
	t := Default()
	if name == "" || name == "default" {
		return t, nil
	}
	for _, d := range dirs {
		dir := filepath.Join(d, name)
		b, err := os.ReadFile(filepath.Join(dir, "theme.toml"))
		if err == nil {
			t.Dir = dir
			return t, decode(&t, b, dir)
		}
	}
	b, err := builtin.ReadFile("builtin/" + name + "/theme.toml")
	if err != nil {
		return Default(), fmt.Errorf("theme %q not found", name)
	}
	return t, decode(&t, b, "built-in "+name)
}

func decode(t *Theme, b []byte, where string) error {
	if _, err := toml.Decode(string(b), t); err != nil {
		return fmt.Errorf("%s/theme.toml: %w", where, err)
	}
	switch t.Layout {
	case Grid, Spines, Fronts, Carousel:
	default:
		return fmt.Errorf("%s/theme.toml: layout must be grid, spines, fronts or carousel, not %q", where, t.Layout)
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
	if t.Ring.Spacing < 5 || t.Ring.Spacing > 90 || t.Ring.Radius <= 0 {
		return fmt.Errorf("%s/theme.toml: carousel spacing must be 5..90 degrees and radius above 0", where)
	}
	switch t.Pane.Position {
	case PaneRight, PaneLeft, PaneBottom, PaneNone:
	default:
		return fmt.Errorf("%s/theme.toml: pane position must be right, left, bottom or none, not %q", where, t.Pane.Position)
	}
	for _, s := range t.Pane.Sections {
		if !slices.Contains(PaneSections, s) {
			return fmt.Errorf("%s/theme.toml: unknown pane section %q (use %v)", where, s, PaneSections)
		}
	}
	if t.Pane.Size <= 0 || t.Pane.TitleSz <= 0 || t.Pane.TextSz <= 0 || t.Caption <= 0 {
		return fmt.Errorf("%s/theme.toml: pane size, title_size, text_size and caption_size must be above 0", where)
	}
	return nil
}

// Asset resolves a path named in theme.toml; "" if unset or the theme is built-in.
func (t Theme) Asset(p string) string {
	if p == "" || t.Dir == "" {
		return ""
	}
	return filepath.Join(t.Dir, p)
}
