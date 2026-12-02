package scrape

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// ReadGamelist reads an ES-DE gamelist.xml: the info ES-DE scraped for each game, by its
// path in the system folder (as library.SystemPath). A missing file is no games.
func ReadGamelist(file string) (map[string]Info, error) {
	f, err := os.Open(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]Info{}
	d := xml.NewDecoder(f) // not Unmarshal: ES-DE writes an <alternativeEmulator> root before <gameList>
	for {
		t, err := d.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, fmt.Errorf("%s: %w", file, err)
		}
		se, ok := t.(xml.StartElement)
		if !ok || se.Name.Local != "game" { // <folder> entries have no game
			continue
		}
		var e struct {
			Path        string `xml:"path"`
			Name        string `xml:"name"`
			Desc        string `xml:"desc"`
			Rating      string `xml:"rating"`
			ReleaseDate string `xml:"releasedate"`
			Developer   string `xml:"developer"`
			Publisher   string `xml:"publisher"`
			Genre       string `xml:"genre"`
			Players     string `xml:"players"`
		}
		if err := d.DecodeElement(&e, &se); err != nil {
			return out, fmt.Errorf("%s: %w", file, err)
		}
		in := Info{Name: strings.TrimSpace(e.Name), Description: strings.TrimSpace(e.Desc), Developer: e.Developer, Publisher: e.Publisher, Genre: e.Genre, Players: e.Players}
		if r := e.ReleaseDate; len(r) >= 8 { // 19950321T000000
			in.Year = r[:4] + "-" + r[4:6] + "-" + r[6:8]
		}
		if r, err := strconv.ParseFloat(e.Rating, 64); err == nil && r > 0 { // 0-1; ours is out of 20, as ScreenScraper's
			in.Score = strconv.FormatFloat(math.Round(r*20), 'f', -1, 64)
		}
		if in != (Info{}) {
			out[strings.TrimPrefix(path.Clean(e.Path), "./")] = in
		}
	}
}

// gamelists caches ReadGamelist by file.
// shortcut: read once per run; ES-DE scraping meanwhile shows after a restart.
var gamelists sync.Map

// GamelistInfo is g's info from ES-DE's gamelist.xml when dir is an ES-DE downloaded_media
// folder (its gamelists/ folder is beside it), so its descriptions show without importing.
func GamelistInfo(dir string, g library.Game) (Info, bool) {
	dir = filepath.Clean(dir)
	if filepath.Base(dir) != "downloaded_media" {
		return Info{}, false
	}
	file := filepath.Join(filepath.Dir(dir), "gamelists", g.Sys(), "gamelist.xml")
	v, ok := gamelists.Load(file)
	if !ok {
		m, _ := ReadGamelist(file) // a broken file gives what was read before the error
		v, _ = gamelists.LoadOrStore(file, m)
	}
	in, ok := v.(map[string]Info)[library.SystemPath(g)]
	return in, ok
}

// ImportReport is what ImportESDE did, or would do.
type ImportReport struct {
	Info, Media, Kept int // info files written, media files linked or copied, files left: dir has its own
}

// ImportESDE takes into media folder dir what ES-DE has in its folder esde (the one holding
// downloaded_media and gamelists; downloaded_media itself works too): each game's info from
// gamelist.xml as <system>/info/<name>.json, and with mode "link" (symbolic links) or "copy"
// (hard links where possible, else copies) its media files, at the same place in dir, since
// both lay media out alike. Nothing in dir is overwritten, nothing in esde changed. dry only counts.
func ImportESDE(esde, dir string, games []library.Game, mode string, dry bool) (ImportReport, error) {
	var r ImportReport
	esde = filepath.Clean(esde)
	if filepath.Base(esde) == "downloaded_media" {
		esde = filepath.Dir(esde)
	}
	media := filepath.Join(esde, "downloaded_media")
	read := map[string]map[string]Info{}
	for _, g := range games {
		if _, ok := read[g.Sys()]; !ok {
			m, err := ReadGamelist(filepath.Join(esde, "gamelists", g.Sys(), "gamelist.xml"))
			if err != nil {
				return r, err
			}
			read[g.Sys()] = m
		}
		in, ok := read[g.Sys()][library.SystemPath(g)]
		if !ok {
			continue
		}
		if LoadInfo(dir, g) != (Info{}) {
			r.Kept++
			continue
		}
		in.Checked.Info, in.Version = true, infoVersion // not asked of the scrapers again
		r.Info++
		if !dry {
			if err := saveInfo(library.MediaFile(dir, g, "info"), in); err != nil {
				return r, err
			}
		}
	}
	if mode == "" || filepath.Clean(dir) == media { // ES-DE's folder is the media folder: nothing to bring
		return r, nil
	}
	kinds := map[string]bool{}
	for _, k := range library.MediaKinds {
		kinds[k] = true
	}
	err := filepath.WalkDir(media, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(media, p)
		if parts := strings.Split(filepath.ToSlash(rel), "/"); len(parts) < 3 || !kinds[parts[1]] {
			return nil // not <system>/<kind>/<file>
		}
		dst := filepath.Join(dir, rel)
		if _, err := os.Lstat(dst); err == nil {
			r.Kept++
			return nil
		}
		r.Media++
		if dry {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if mode == "link" {
			return os.Symlink(p, dst)
		}
		_, err = linkOrCopy(p, dst)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		err = nil // no downloaded_media: info only
	}
	return r, err
}
