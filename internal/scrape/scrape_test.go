package scrape

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// Real names from libretro-thumbnails/ScummVM Named_Boxarts.
var libretroNames = []string{
	"Counterfeit Monkey (210312_English)",
	"Curse of Monkey Island, The (Windows)",
	"Curse of Monkey Island, The (Windows_English)",
	"Curse of Monkey Island, The",
	"Dig, The (Steam)", "Dig, The", "The Dig",
	"Full Throttle (German)", "Full Throttle",
	"Blade Runner (Windows_English)", "Blade Runner (Windows_French)",
	"Day of the Tentacle (CD_English)", "Day of the Tentacle", "Maniac Mansion_ Day of the Tentacle",
	"Phantasmagoria (DOS_English)", "Phantasmagoria 2_ A Puzzle of Flesh (Windows_English)", "Phantasmagoria",
	"Duckman_ The Graphic Adventures of a Private Dick",
	"Loom (EGA_DOS_English)", "Loom (FM-Towns)", "Loom",
	"Hollywood Hijinx",
}

func TestBestMatch(t *testing.T) {
	cases := map[string]string{
		"The Curse of Monkey Island (Windows/Spanish)":     "Curse of Monkey Island, The (Windows)",
		"The Curse Of Monkey Island (CD Windows, Spanish)": "Curse of Monkey Island, The (Windows)",
		"The Dig (Spanish)":                        "Dig, The",
		"Full Throttle (Spanish)":                  "Full Throttle",
		"Blade Runner (Windows/Spanish)":           "Blade Runner (Windows_English)",
		"Day of the Tentacle (Floppy/DOS/Spanish)": "Day of the Tentacle",
		"Phantasmagoria2":                          "Phantasmagoria 2_ A Puzzle of Flesh (Windows_English)",
		"Duckman (Windows/English)":                "Duckman_ The Graphic Adventures of a Private Dick",
		"Loom (VGA/DOS/English)":                   "Loom (EGA_DOS_English)",
		"Hollywood Monsters (Windows)":             "", // must not grab "Hollywood Hijinx"
	}
	for game, want := range cases {
		if got := bestMatch(game, libretroNames); got != want {
			t.Errorf("%q: got %q, want %q", game, got, want)
		}
	}
}

func pngBytes() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 6)))
	return b.Bytes()
}

func TestProvidersAndDownload(t *testing.T) {
	img := pngBytes()
	ssCalls := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/tree":
			fmt.Fprint(w, `{"tree":[{"path":"Named_Boxarts/Dig, The.png","mode":"120000"},{"path":"Named_Boxarts/The Dig.png","mode":"100644"},{"path":"Named_Snaps/Dig, The.png"}]}`)
		case r.URL.Path == "/raw/Named_Boxarts/Dig, The.png": // symlink: body is the target
			fmt.Fprint(w, "The Dig.png")
		case strings.HasPrefix(r.URL.Path, "/raw/Named_Boxarts/"):
			w.Write(img)
		case r.URL.Path == "/sgdb/search/autocomplete/Hollywood Monsters":
			if r.Header.Get("Authorization") != "Bearer k" {
				w.WriteHeader(401)
				return
			}
			fmt.Fprint(w, `{"success":true,"data":[{"id":42,"name":"Hollywood Monsters"}]}`)
		case r.URL.Path == "/sgdb/grids/game/42":
			fmt.Fprintf(w, `{"success":true,"data":[{"url":"%s/img/grid.png"}]}`, srv.URL)
		case r.URL.Path == "/ss/jeuInfos.php":
			ssCalls++
			if q := r.URL.Query(); q.Get("devid") != "d" {
				fmt.Fprint(w, "Erreur de login : Vérifier vos identifiants développeur !  ")
				return
			} else if q.Get("ssid") != "u" {
				fmt.Fprint(w, "Erreur de login : Vérifier vos identifiants !")
				return
			}
			if r.URL.Query().Get("romnom") == "Quota" {
				w.WriteHeader(430)
				fmt.Fprint(w, "Votre quota de scrape est dépassé")
				return
			}
			if r.URL.Query().Get("romnom") != "Hollywood Monsters" || r.URL.Query().Get("systemeid") != "123" {
				fmt.Fprint(w, "Erreur : Rom/Iso/Dossier non trouvée ! ")
				return
			}
			fmt.Fprintf(w, `{"response":{"jeu":{"medias":[
				{"type":"box-2D","region":"jp","url":"%[1]s/img/jp.png"},
				{"type":"box-2D","region":"eu","url":"%[1]s/img/eu.png"},
				{"type":"box-2D-side","region":"eu","url":"%[1]s/img/side.png"},
				{"type":"box-3D","region":"us","url":"%[1]s/img/3d.png"},
				{"type":"manuel","region":"us","url":"%[1]s/file/manual.php"},
				{"type":"video","url":"%[1]s/file/video.php"}],
				"synopsis":[{"langue":"fr","text":"Un jeu"},{"langue":"en","text":"A game"}],
				"dates":[{"region":"jp","text":"1998-01-01"},{"region":"eu","text":"1997-10-01"}],
				"developpeur":{"id":"1","text":"Dinamic"},"editeur":{"id":"2","text":"Dinamic Multimedia"},
				"genres":[{"noms":[{"langue":"en","text":"Adventure"}]}],
				"note":{"text":"16"},"joueurs":{"text":"1"},"rom":{"romsupporttype":"cd-disquette"},"classifications":[{"type":"ESRB","text":"T"},{"type":"PEGI","text":"12"}]}}}`, srv.URL)
		case r.URL.Path == "/file/manual.php":
			fmt.Fprint(w, "%PDF-1.4 fake")
		case r.URL.Path == "/file/video.php":
			w.Write([]byte("\x00\x00\x00\x18ftypmp42 fake"))
		case strings.HasPrefix(r.URL.Path, "/img/"):
			w.Write(img)
		case r.URL.Path == "/notimage":
			fmt.Fprint(w, "<html>")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	dir := t.TempDir()

	lr := &Libretro{CacheDir: dir, TreeURL: srv.URL + "/tree", RawURL: srv.URL + "/raw/"}
	r, err := lr.Find(ctx, library.Game{Name: "The Dig (Spanish)"})
	if err != nil || r.Cover != srv.URL+"/raw/Named_Boxarts/The%20Dig.png" {
		t.Fatalf("libretro: %+v %v", r, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "libretro-scummvm.json")); err != nil {
		t.Fatal("tree not cached")
	}

	sg := &SteamGridDB{Key: "k", Base: srv.URL + "/sgdb"}
	if r, err := sg.Find(ctx, library.Game{Name: "Hollywood Monsters (Windows)"}); err != nil || !strings.HasSuffix(r.Cover, "/img/grid.png") {
		t.Fatalf("steamgriddb: %+v %v", r, err)
	}
	if _, err := (&SteamGridDB{Key: "bad", Base: srv.URL + "/sgdb"}).Find(ctx, library.Game{Name: "Hollywood Monsters"}); err == nil {
		t.Fatal("bad key accepted")
	}

	ss := NewScreenScraper("u", "p")
	ss.DevID, ss.DevPassword = "d", "dp"
	ss.Base, ss.Gap = srv.URL+"/ss", 0
	if r, err := ss.Find(ctx, library.Game{Name: "Hollywood Monsters (Windows)"}); err != nil || !strings.HasSuffix(r.Cover, "/eu.png") || !strings.HasSuffix(r.Spine, "/side.png") {
		t.Fatalf("screenscraper: %+v %v", r, err)
	}
	if _, err := ss.Find(ctx, library.Game{Name: "Nope"}); err != ErrNotFound {
		t.Fatalf("screenscraper miss: %v", err)
	}
	noDev := *ss
	noDev.DevID = ""
	if _, err := noDev.Find(ctx, library.Game{Name: "Nope"}); err == nil || !strings.Contains(err.Error(), "developer ID") {
		t.Fatalf("missing dev ID: %v", err)
	}

	// Game: libretro has no Monsters, so everything comes from ScreenScraper.
	g := library.Game{ID: "monsters", Name: "Hollywood Monsters (Windows)"}
	box3d, logo := ExtraBits([]string{"box3d"}), ExtraBits([]string{"logo"})
	all := Need{true, true, true, true, true, box3d | logo}
	got, err := Game(ctx, g, all, []Provider{lr, ss, sg}, dir)
	if want := (Need{true, true, true, true, true, box3d}); err != nil || got != want { // no logo on the server
		t.Fatalf("Game: %+v %v", got, err)
	}
	for _, f := range []string{"hollywood-monsters.png", "hollywood-monsters-spine.png", "hollywood-monsters-manual.pdf",
		"hollywood-monsters-video.mp4", "hollywood-monsters-box3d.png"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("missing %s", f)
		}
	}
	in := LoadInfo(dir, g)
	if in.Description != "A game" || in.Year != "1997" || in.Developer != "Dinamic" || in.Genre != "Adventure" || !in.Checked.Info ||
		in.Score != "16" || in.Rating != "PEGI 12" || in.Support != "cd-disquette" || in.Players != "1" ||
		in.Checked.Extras != box3d|logo { // the missing logo is checked too, so it isn't asked for again
		t.Fatalf("info: %+v", in)
	}

	// A game ScreenScraper doesn't know is asked once for its manual and info, then
	// remembered as checked (it has local art, so nothing else is missing).
	cache, artDir := t.TempDir(), t.TempDir()
	for _, f := range []string{"nope.png", "nope-spine.png"} {
		os.WriteFile(filepath.Join(artDir, f), img, 0o644)
	}
	nope := []library.Game{{ID: "nope", Name: "Nope"}}
	Missing(ctx, nope, []string{artDir}, cache, []Provider{ss}, Need{Spine: true, Manual: true}, nil)
	if c := LoadInfo(Dir(cache), nope[0]).Checked; !c.Info || !c.Manual || c.Video {
		t.Fatalf("checked: %+v", c)
	}
	before := ssCalls
	Missing(ctx, nope, []string{artDir}, cache, []Provider{ss}, Need{Spine: true, Manual: true}, nil)
	if ssCalls != before {
		t.Fatal("checked game re-queried")
	}

	// Two versions of one game are scraped once and share the files.
	cache = t.TempDir()
	versions := []library.Game{{ID: "m-en", Name: "Hollywood Monsters (English)"}, {ID: "m-es", Name: "Hollywood Monsters (Spanish)"}}
	before = ssCalls
	// 3 calls: ScummVM games try ScreenScraper's DOS and Windows systems first.
	if n := Missing(ctx, versions, nil, cache, []Provider{ss}, Need{}, nil); n != 1 || ssCalls != before+3 {
		t.Fatalf("versions: found %d with %d calls", n, ssCalls-before)
	}
	if LoadInfo(Dir(cache), versions[1]).Developer != "Dinamic" {
		t.Fatal("second version doesn't see the shared info")
	}
	// Info saved before rating and score existed is fetched once more, then not again.
	os.WriteFile(filepath.Join(Dir(cache), "hollywood-monsters.json"), []byte(`{"developer":"Dinamic","checked":{"Cover":true,"Spine":true,"Manual":true,"Video":true,"Info":true}}`), 0o644)
	before = ssCalls
	Missing(ctx, versions, nil, cache, []Provider{ss}, Need{}, nil)
	Missing(ctx, versions, nil, cache, []Provider{ss}, Need{}, nil)
	if in := LoadInfo(Dir(cache), versions[0]); in.Score != "16" || ssCalls != before+3 {
		t.Fatalf("old info: %+v after %d calls", in, ssCalls-before)
	}
	// A quota reply stops ScreenScraper for the rest of the run, without more calls.
	before = ssCalls
	if _, err := ss.Find(ctx, library.Game{Name: "Quota"}); err == nil || !strings.Contains(err.Error(), "quota") {
		t.Fatalf("quota: %v", err)
	}
	if _, err := ss.Find(ctx, library.Game{Name: "Hollywood Monsters"}); err == nil || ssCalls != before+1 {
		t.Fatalf("called again after quota: %v, %d calls", err, ssCalls-before)
	}

	if err := download(ctx, srv.URL+"/notimage", filepath.Join(dir, "x")); err == nil {
		t.Fatal("html saved as image")
	}
	if err := downloadFile(ctx, srv.URL+"/notimage", filepath.Join(dir, "y")); err == nil {
		t.Fatal("html saved as manual")
	}
}

func TestRedact(t *testing.T) {
	got := redact("https://x/api?devid=a&devpassword=b&sspassword=c&ssid=d&romnom=e")
	if got != "https://x/api?devid=***&devpassword=***&sspassword=***&ssid=***&romnom=e" {
		t.Fatalf("got %s", got)
	}
}

func TestLDValue(t *testing.T) {
	for _, s := range []string{"mydev", "p@ss word-with-a-long-tail-0123456789"} {
		x := EncodeLD(s)
		if strings.Contains(x, s) || decodeLD(x) != s {
			t.Fatalf("%q: encoded %q, back %q", s, x, decodeLD(x))
		}
	}
	if decodeLD("not-hex") != "" {
		t.Fatal("unencoded value accepted")
	}
}
