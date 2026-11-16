package scrape

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// ScreenScraper looks games up on screenscraper.fr. It has box spines, manuals, videos
// and game info. Every request needs two logins:
//   - the app's developer ID, the same for everyone using pufflauncher, built in (see devID);
//   - optionally the user's own screenscraper.fr account, for a bigger daily quota.
type ScreenScraper struct {
	DevID, DevPassword string
	User, Password     string
	Base               string        // overridable for tests
	Gap                time.Duration // least time between API calls (ScreenScraper asks for ~1s)
	last               time.Time
	stopped            error // set when ScreenScraper refuses all further calls today
}

// devID and devPassword identify pufflauncher to ScreenScraper. They are requested once
// per app on the ScreenScraper forum and set at build time:
//
//	make build SS_DEVID=... SS_DEVPASSWORD=...   (or put them in .env)
//
// PUFFLAUNCHER_SS_DEVID / PUFFLAUNCHER_SS_DEVPASSWORD override them at run time.
//
// Values given with -X are encoded by tools/ldval.
var devID, devPassword string

func devCreds() (id, pass string) {
	return cmp.Or(os.Getenv("PUFFLAUNCHER_SS_DEVID"), decodeLD(devID)), cmp.Or(os.Getenv("PUFFLAUNCHER_SS_DEVPASSWORD"), decodeLD(devPassword))
}

var ldKey = []byte{0x5a, 0xc3, 0x17, 0x9e, 0x42, 0xf0, 0x2b, 0x88, 0x61, 0xd4, 0x0c, 0xb7, 0x39, 0xe5, 0x73, 0xaf}

// EncodeLD encodes a value for -ldflags -X; decodeLD reads it back ("" if it isn't one).
func EncodeLD(s string) string { return hex.EncodeToString(xorLD([]byte(s))) }

func decodeLD(s string) string {
	b, err := hex.DecodeString(s)
	if err != nil {
		return ""
	}
	return string(xorLD(b))
}

func xorLD(b []byte) []byte {
	for i := range b {
		b[i] ^= ldKey[i%len(ldKey)]
	}
	return b
}

// NewScreenScraper uses the built-in developer ID and the user's account (may be empty).
func NewScreenScraper(user, pass string) *ScreenScraper {
	id, pw := devCreds()
	return &ScreenScraper{DevID: id, DevPassword: pw, User: user, Password: pass, Base: "https://api.screenscraper.fr/api2",
		Gap: 1200 * time.Millisecond}
}

func (s *ScreenScraper) Name() string { return "screenscraper" }
func (s *ScreenScraper) Supplies() Need {
	return Need{Cover: true, Spine: true, Manual: true, Video: true, Info: true, Extras: 1<<len(Extras) - 1}
}

// ssStop explains the replies after which ScreenScraper refuses calls for a while, so the
// rest of the run skips it instead of burning quota (codes from webapi2.php).
var ssStop = map[int]string{
	401: "API closed to non-members right now (server busy); enter your screenscraper.fr login or try later",
	403: "developer ID rejected (see `make build SS_DEVID=`)",
	426: "this pufflauncher version is blocked by ScreenScraper; update it",
	430: "daily scrape quota used up; try again tomorrow",
	431: "too many unknown games today; try again tomorrow",
}

// call GETs an API URL, keeping to Gap between calls and retrying once when told to slow down (429).
func (s *ScreenScraper) call(ctx context.Context, u string) ([]byte, error) {
	if s.stopped != nil {
		return nil, s.stopped
	}
	for try := 0; ; try++ {
		select {
		case <-time.After(time.Until(s.last.Add(s.Gap))):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		s.last = time.Now()
		b, err := fetchBytes(ctx, u)
		var se *StatusError
		if !errors.As(err, &se) {
			return b, err
		}
		if se.Code == 429 && try == 0 {
			s.last = s.last.Add(5 * s.Gap) // back off before the retry
			continue
		}
		if why, ok := ssStop[se.Code]; ok {
			s.stopped = fmt.Errorf("ScreenScraper: %s", why)
			return nil, s.stopped
		}
		return nil, err
	}
}

// ssImage asks ScreenScraper to scale big images (textures, fanart) down before sending them.
func ssImage(u string) string {
	if u == "" || !strings.Contains(u, "mediaJeu.php") {
		return u
	}
	return u + "&maxwidth=1600&maxheight=1600"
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

// ssDOS and ssWindows are ScreenScraper's PC systems, which have better art for most
// ScummVM games than its ScummVM system.
const ssDOS, ssWindows = 135, 138

func (s *ScreenScraper) Find(ctx context.Context, g library.Game) (Result, error) {
	sys := library.SystemOf(g.Sys()).SSID
	if sys == 0 {
		return Result{}, ErrNotFound // a system ScreenScraper doesn't have
	}
	if g.Sys() != library.ScummVM {
		return s.find(ctx, g, sys)
	}
	for _, id := range []int{ssDOS, ssWindows, sys} {
		if r, err := s.find(ctx, g, id); !errors.Is(err, ErrNotFound) {
			return r, err
		}
	}
	return Result{}, ErrNotFound
}

// find looks g up among ScreenScraper system sys's games.
func (s *ScreenScraper) find(ctx context.Context, g library.Game, sys int) (Result, error) {
	q := url.Values{
		"devid": {s.DevID}, "devpassword": {s.DevPassword}, "softname": {"pufflauncher"},
		"output": {"json"}, "systemeid": {strconv.Itoa(sys)},
		"romtype": {"rom"}, "romnom": {library.Title(g.Name)},
	}
	if s.User != "" {
		q.Set("ssid", s.User)
		q.Set("sspassword", s.Password)
	}
	b, err := s.call(ctx, s.Base+"/jeuInfos.php?"+q.Encode())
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
				Note    ssText `json:"note"`
				Joueurs ssText `json:"joueurs"`
				Rom     struct {
					Support string `json:"romsupporttype"`
				} `json:"rom"`
				Classifications []struct {
					Type, Text string
				} `json:"classifications"`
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
	if slog.Default().Enabled(ctx, slog.LevelDebug) { // confirms media type names against the live API
		var types []string
		for _, m := range jeu.Medias {
			if !slices.Contains(types, m.Type) {
				types = append(types, m.Type)
			}
		}
		slog.Debug("screenscraper media", "game", g.Name, "types", types)
	}
	r := Result{Cover: ssImage(pick("box-2D")), Spine: ssImage(pick("box-2D-side")), Manual: pick("manuel"),
		Video: cmp.Or(pick("video-normalized"), pick("video"))}
	for _, e := range Extras {
		for _, t := range e.Types {
			if u := pick(t); u != "" {
				if r.Extras == nil {
					r.Extras = map[string]string{}
				}
				r.Extras[e.Name] = ssImage(u)
				break
			}
		}
	}
	info := Info{
		Description: pickText(mj.Synopsis, false, ssLangs),
		Developer:   mj.Developpeur.Text,
		Publisher:   mj.Editeur.Text,
		Score:       mj.Note.Text,
		Support:     mj.Rom.Support,
		Players:     mj.Joueurs.Text,
	}
	for _, sys := range []string{"PEGI", "ESRB", "USK", "CERO"} { // first rating system it has, in this order
		for _, c := range mj.Classifications {
			if c.Type == sys && info.Rating == "" {
				info.Rating = sys + " " + c.Text
			}
		}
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
	if r.empty() {
		return Result{}, ErrNotFound
	}
	return r, nil
}
