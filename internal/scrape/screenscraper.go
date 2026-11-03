package scrape

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// ScreenScraper looks games up on screenscraper.fr. It has box spines, manuals, videos
// and game info. Every request needs two logins:
//   - the app's developer ID, the same for everyone using pufflauncher, built in (see devID);
//   - optionally the user's own screenscraper.fr account, for a bigger daily quota.
type ScreenScraper struct {
	DevID, DevPassword string
	User, Password     string
	Base               string // overridable for tests
}

// devID and devPassword identify pufflauncher to ScreenScraper. They are requested once
// per app on the ScreenScraper forum and set at build time:
//
//	make build SS_DEVID=... SS_DEVPASSWORD=...
//
// PUFFLAUNCHER_SS_DEVID / PUFFLAUNCHER_SS_DEVPASSWORD override them at run time.
var devID, devPassword string

func devCreds() (id, pass string) {
	return cmp.Or(os.Getenv("PUFFLAUNCHER_SS_DEVID"), devID), cmp.Or(os.Getenv("PUFFLAUNCHER_SS_DEVPASSWORD"), devPassword)
}

const scummvmSystem = 123 // ScreenScraper's system id for ScummVM

// NewScreenScraper uses the built-in developer ID and the user's account (may be empty).
func NewScreenScraper(user, pass string) *ScreenScraper {
	id, pw := devCreds()
	return &ScreenScraper{DevID: id, DevPassword: pw, User: user, Password: pass, Base: "https://api.screenscraper.fr/api2"}
}

func (s *ScreenScraper) Name() string { return "screenscraper" }
func (s *ScreenScraper) Supplies() Need {
	return Need{Cover: true, Spine: true, Manual: true, Video: true, Info: true}
}

// region and language preference when a game has several versions of something.
var (
	ssRegions = []string{"wor", "eu", "us", "ss", "fr", "de", "es", "uk", "jp"}
	ssLangs   = []string{"en", "fr", "de", "es"}
)

// ssText is a localized string in ScreenScraper responses.
type ssText struct{ Langue, Region, Text string }

// pickText returns the Text whose language (or region) comes earliest in prefs, else the first one.
func pickText(ts []ssText, byRegion bool, prefs []string) string {
	for _, p := range prefs {
		for _, t := range ts {
			if t.Langue == p && !byRegion || t.Region == p && byRegion {
				return t.Text
			}
		}
	}
	if len(ts) > 0 {
		return ts[0].Text
	}
	return ""
}

func (s *ScreenScraper) Find(ctx context.Context, g library.Game) (Result, error) {
	q := url.Values{
		"devid": {s.DevID}, "devpassword": {s.DevPassword}, "softname": {"pufflauncher"},
		"output": {"json"}, "systemeid": {strconv.Itoa(scummvmSystem)},
		"romtype": {"rom"}, "romnom": {library.Title(g.Name)},
	}
	if s.User != "" {
		q.Set("ssid", s.User)
		q.Set("sspassword", s.Password)
	}
	b, err := fetchBytes(ctx, s.Base+"/jeuInfos.php?"+q.Encode())
	if err != nil {
		return Result{}, err
	}
	var resp struct {
		Response struct {
			Jeu struct {
				Medias []struct {
					Type   string `json:"type"`
					Region string `json:"region"`
					URL    string `json:"url"`
				} `json:"medias"`
			} `json:"jeu"`
		} `json:"response"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		// errors come back as plain text, e.g. "Erreur : Rom/Iso/Dossier non trouvée !"
		low := strings.ToLower(string(b))
		switch {
		case strings.Contains(low, "non trouv"):
			return Result{}, ErrNotFound
		case strings.Contains(low, "développeur") || strings.Contains(low, "developpeur"):
			return Result{}, errors.New("ScreenScraper rejected pufflauncher's developer ID (see `make build SS_DEVID=`)")
		case strings.Contains(low, "identifiant"):
			return Result{}, errors.New("ScreenScraper rejected your user name or password; check them in settings")
		}
		return Result{}, fmt.Errorf("%.120s", strings.TrimSpace(string(b))) // e.g. bad credentials, quota
	}
	// Decoded on its own so an unexpected info field shape only loses the info, not the art.
	var meta struct {
		Response struct {
			Jeu struct {
				Synopsis    []ssText `json:"synopsis"`
				Dates       []ssText `json:"dates"`
				Developpeur ssText   `json:"developpeur"`
				Editeur     ssText   `json:"editeur"`
				Genres      []struct {
					Noms []ssText `json:"noms"`
				} `json:"genres"`
			} `json:"jeu"`
		} `json:"response"`
	}
	json.Unmarshal(b, &meta)
	jeu, mj := resp.Response.Jeu, meta.Response.Jeu
	pick := func(typ string) string {
		for _, r := range ssRegions {
			for _, m := range jeu.Medias {
				if m.Type == typ && m.Region == r {
					return m.URL
				}
			}
		}
		for _, m := range jeu.Medias {
			if m.Type == typ {
				return m.URL
			}
		}
		return ""
	}
	r := Result{Cover: pick("box-2D"), Spine: pick("box-2D-side"), Manual: pick("manuel"),
		Video: cmp.Or(pick("video-normalized"), pick("video"))}
	info := Info{
		Description: pickText(mj.Synopsis, false, ssLangs),
		Developer:   mj.Developpeur.Text,
		Publisher:   mj.Editeur.Text,
	}
	if d := pickText(mj.Dates, true, ssRegions); len(d) >= 4 {
		info.Year = d[:4]
	}
	var genres []string
	for _, g := range mj.Genres {
		if n := pickText(g.Noms, false, ssLangs); n != "" {
			genres = append(genres, n)
		}
	}
	info.Genre = strings.Join(genres, ", ")
	if info != (Info{}) {
		r.Info = &info
	}
	if r == (Result{}) {
		return Result{}, ErrNotFound
	}
	return r, nil
}
