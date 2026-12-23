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
	"slices"
	"strings"
	"testing"

	"github.com/lucasmb/pufflauncher/internal/art"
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
			if r.URL.Query().Get("romnom") != "Hollywood Monsters" || r.URL.Query().Get("systemeid") != "135" {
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
				"noms":[{"region":"jp","text":"Gēmu"},{"region":"ss","text":"The Game"}],
				"synopsis":[{"langue":"fr","text":"Un jeu"},{"langue":"en","text":"A &quot;game&quot;"}],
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
	for _, f := range []string{"covers/monsters.png", "spines/monsters.png", "manuals/monsters.pdf", "videos/monsters.mp4", "3dboxes/monsters.png", "info/monsters.json"} {
		if _, err := os.Stat(filepath.Join(dir, "scummvm", filepath.FromSlash(f))); err != nil {
			t.Fatalf("missing %s", f)
		}
	}
	in := LoadInfo(dir, g)
	if in.Name != "The Game" || in.Description != `A "game"` || in.Year != "1997" || in.Developer != "Dinamic" || in.Genre != "Adventure" || !in.Checked.Info ||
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
	Missing(ctx, nope, []string{artDir}, Dir(nil, cache), []Provider{ss}, Need{Spine: true, Manual: true}, false, nil, nil)
	if c := LoadInfo(Dir(nil, cache), nope[0]).Checked; !c.Info || !c.Manual || c.Video {
		t.Fatalf("checked: %+v", c)
	}
	before := ssCalls
	Missing(ctx, nope, []string{artDir}, Dir(nil, cache), []Provider{ss}, Need{Spine: true, Manual: true}, false, nil, nil)
	if ssCalls != before {
		t.Fatal("checked game re-queried")
	}
	// Without local art: the cover and spine nobody has are not asked for again either.
	bare := Dir(nil, t.TempDir())
	Missing(ctx, nope, nil, bare, []Provider{ss}, Need{Spine: true}, false, nil, nil)
	if c := LoadInfo(bare, nope[0]).Checked; !c.Cover || !c.Spine {
		t.Fatalf("cover/spine not checked: %+v", c)
	}
	before = ssCalls
	Missing(ctx, nope, nil, bare, []Provider{ss}, Need{Spine: true}, false, nil, nil)
	if ssCalls != before {
		t.Fatal("game with no art anywhere re-queried")
	}
	// A failed lookup (quota) checks nothing: the game is asked for again next run.
	quota, ss2 := []library.Game{{ID: "quota", Name: "Quota"}}, NewScreenScraper("u", "p") // its own: a quota stops a ScreenScraper for good
	ss2.DevID, ss2.DevPassword, ss2.Base, ss2.Gap = "d", "dp", srv.URL+"/ss", 0
	Missing(ctx, quota, nil, bare, []Provider{ss2}, Need{}, false, nil, nil)
	if c := LoadInfo(bare, quota[0]).Checked; c.any() {
		t.Fatalf("quota error checked %+v", c)
	}

	// A folder named in another language is found by ScummVM's own title for its game id.
	if q := library.Query(library.Game{Name: "Monstruos de Hollywood", Title: "Hollywood: Monsters"}); q != "Hollywood - Monsters" {
		t.Fatal(q)
	}
	if r, err := ss.Find(ctx, library.Game{Name: "Monstruos de Hollywood", Title: "Hollywood Monsters"}); err != nil || r.Cover == "" {
		t.Fatalf("by title: %+v, %v", r, err)
	}
	// Two versions of one game each get their own media, as in ES-DE.
	cache = t.TempDir()
	versions := []library.Game{{ID: "m-en", Name: "Hollywood Monsters (English)"}, {ID: "m-es", Name: "Hollywood Monsters (Spanish)"}}
	before = ssCalls
	if n := Missing(ctx, versions, nil, Dir(nil, cache), []Provider{ss}, Need{}, false, nil, nil); n != 2 || ssCalls != before+2 {
		t.Fatalf("versions: found %d with %d calls", n, ssCalls-before)
	}
	if LoadInfo(Dir(nil, cache), versions[1]).Developer != "Dinamic" {
		t.Fatal("second version has no info")
	}
	// Info saved before rating and score existed is fetched once more, then not again.
	os.WriteFile(library.MediaFile(Dir(nil, cache), versions[0], "info")+".json", []byte(`{"developer":"Dinamic","checked":{"Cover":true,"Spine":true,"Manual":true,"Video":true,"Info":true}}`), 0o644)
	before = ssCalls
	Missing(ctx, versions[:1], nil, Dir(nil, cache), []Provider{ss}, Need{}, false, nil, nil)
	Missing(ctx, versions[:1], nil, Dir(nil, cache), []Provider{ss}, Need{}, false, nil, nil)
	if in := LoadInfo(Dir(nil, cache), versions[0]); in.Score != "16" || ssCalls != before+1 {
		t.Fatalf("old info: %+v after %d calls", in, ssCalls-before)
	}
	// Forced, a game with all its media is looked up again; the new cover replaces an old one
	// saved under another extension.
	cover := library.MediaFile(Dir(nil, cache), versions[0], "cover")
	os.Rename(cover+".png", cover+".jpg")
	before = ssCalls
	if n := Missing(ctx, versions[:1], nil, Dir(nil, cache), []Provider{ss}, Need{}, true, nil, nil); n != 1 || ssCalls != before+1 {
		t.Fatalf("forced: found %d with %d calls", n, ssCalls-before)
	}
	if _, err := os.Stat(cover + ".jpg"); err == nil {
		t.Fatal("old cover left beside the new one")
	}
	if c, _ := art.Find(versions[0], []string{Dir(nil, cache)}); c != cover+".png" || LoadInfo(Dir(nil, cache), versions[0]).Developer != "Dinamic" {
		t.Fatalf("forced scrape: cover %q", c)
	}
	// A quota reply stops ScreenScraper for the rest of the run, without more calls.
	before = ssCalls
	if _, err := ss.Find(ctx, library.Game{Name: "Quota"}); err == nil || !strings.Contains(err.Error(), "quota") {
		t.Fatalf("quota: %v", err)
	}
	if _, err := ss.Find(ctx, library.Game{Name: "Hollywood Monsters"}); err == nil || ssCalls != before+1 {
		t.Fatalf("called again after quota: %v, %d calls", err, ssCalls-before)
	}

	if _, err := download(ctx, srv.URL+"/notimage", filepath.Join(dir, "x")); err == nil {
		t.Fatal("html saved as image")
	}
	if _, err := downloadFile(ctx, srv.URL+"/notimage", filepath.Join(dir, "y")); err == nil {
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

// System logos: one list call, the world logo over a regional one, each folder sharing an id its own region's, none fetched twice.
func TestSystemLogos(t *testing.T) {
	var lists, got []string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/systemesListe.php":
			lists = append(lists, r.URL.Path)
			fmt.Fprintf(w, `{"response":{"systemes":[{"id":4,"medias":[
				{"type":"wheel","region":"jp","url":"%[1]s/logo/jp"},{"type":"photo","region":"wor","url":"%[1]s/photo"},
				{"type":"wheel","region":"wor","url":"%[1]s/logo/wor"}]},
				{"id":1,"medias":[{"type":"wheel","region":"wor","url":"%[1]s/logo/md"},{"type":"wheel","region":"us","url":"%[1]s/logo/genesis"}]},
				{"id":75,"medias":[{"type":"wheel","region":"wor","url":"%[1]s/logo/mame"}]}]}}`, srv.URL)
		default:
			got = append(got, r.URL.Path)
			w.Write(pngBytes())
		}
	}))
	defer srv.Close()
	ss := NewScreenScraper("", "")
	ss.Base, ss.Gap = srv.URL, 0
	dir := t.TempDir()
	for range 2 {
		if _, err := ss.SystemLogos(context.Background(), []string{library.SNES, "nonsense", "fbneo", "megadrive", "genesis"}, dir); err != nil {
			t.Fatal(err)
		}
	}
	if len(lists) != 1 || !slices.Equal(got, []string{"/logo/wor", "/logo/md", "/logo/genesis"}) || Logo(dir, library.SNES) == "" {
		t.Fatalf("lists %v, downloads %v, logo %q", lists, got, Logo(dir, library.SNES))
	}
}

// Migrate moves flat and per-game-folder media into ES-DE's layout, gives a file several
// versions shared to each, never overwrites, and leaves files of unknown games alone.
func TestMigrate(t *testing.T) {
	dir := t.TempDir()
	write := func(f, body string) {
		p := filepath.Join(dir, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	for _, f := range []string{"dig.png", "dig-spine.jpg", "dig.json", "dig-box3d.png", "monkey-island.png", "zak.png"} {
		write(f, f)
	}
	write("snes/Mario/manual.pdf", "manual")
	write("snes/Mario/cover.PNG", "cover")
	write("snes/system-logo.png", "logo")
	write("scummvm/covers/The Dig.png", "mine") // already in the new place
	games := []library.Game{
		{ID: "dig", Name: "The Dig", System: library.ScummVM, Source: library.FromDir, Path: "/g/scummvm/The Dig"},
		{ID: "dig-2", Name: "Dig, The (Spanish)", System: library.ScummVM, Source: library.FromDir, Path: "/g/scummvm/Dig ES"},
		{ID: "mario", Name: "Mario (USA)", System: library.SNES, Source: library.FromROM, Path: "/g/snes/Mario (USA).sfc"},
		{ID: "mario-e", Name: "Mario (Europe)", System: library.SNES, Source: library.FromROM, Path: "/g/snes/Mario (Europe).sfc"},
	}
	if r, err := Migrate(dir, games, true); err != nil || r.Moved != 7 || r.Shared != 5 || r.Kept != 1 {
		t.Fatalf("dry run: %+v %v", r, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "dig.png")); err != nil {
		t.Fatal("dry run moved a file")
	}
	if r, err := Migrate(dir, games, false); err != nil || r.Moved != 7 {
		t.Fatalf("migrate: %+v %v", r, err)
	}
	for _, f := range []string{"scummvm/covers/Dig ES.png", "scummvm/spines/The Dig.jpg", "scummvm/spines/Dig ES.jpg", "scummvm/info/The Dig.json",
		"scummvm/3dboxes/Dig ES.png", "snes/manuals/Mario (USA).pdf", "snes/manuals/Mario (Europe).pdf", "snes/covers/Mario (Europe).png",
		"snes/system/logo.png", "monkey-island.png", "zak.png"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "scummvm", "covers", "The Dig.png")); string(b) != "mine" {
		t.Error("overwrote a file")
	}
	if _, err := os.Stat(filepath.Join(dir, "snes", "Mario")); err == nil {
		t.Error("emptied game folder left")
	}
	if Media(dir, games[2], "manual") == "" || LoadInfo(dir, games[1]) != LoadInfo(dir, games[0]) || Logo(dir, library.SNES) == "" {
		t.Error("migrated media not found")
	}
	if r, _ := Migrate(dir, games, false); r.Moved != 0 {
		t.Errorf("second run moved %d", r.Moved)
	}
}

// ES-DE's gamelist.xml gives info by the game's path in its system folder (a folder game by
// its folder), read in place from beside downloaded_media or imported into the media folder.
func TestESDEGamelist(t *testing.T) {
	esde, dir := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(esde, "gamelists", "psx"), 0o755)
	os.WriteFile(filepath.Join(esde, "gamelists", "psx", "gamelist.xml"), []byte(`<?xml version="1.0"?>
<alternativeEmulator><label>DuckStation (Standalone)</label></alternativeEmulator>
<gameList>
	<folder><path>./RPG</path><name>RPG</name></folder>
	<game><path>./FF8.m3u</path><name>FF8</name><desc>Squall.</desc><rating>0.8</rating><releasedate>19990211T000000</releasedate><players>1</players></game>
	<game><path>./RPG/Azure Dreams.chd</path><desc>Towers.</desc></game>
	<game><path>./Played.chd</path><playcount>3</playcount></game>
</gameList>`), 0o644)
	cover := filepath.Join(esde, "downloaded_media", "psx", "covers", "FF8.m3u.png")
	os.MkdirAll(filepath.Dir(cover), 0o755)
	os.WriteFile(cover, []byte("png"), 0o644)
	ff8 := library.Game{ID: "ff8", System: "psx", Source: library.FromROM, Path: "/sd/ROMS/psx/FF8.m3u/FF8.m3u"}
	azure := library.Game{ID: "az", System: "psx", Source: library.FromROM, Path: "/sd/ROMS/psx/RPG/Azure Dreams.chd"}
	played := library.Game{ID: "p", System: "psx", Source: library.FromROM, Path: "/sd/ROMS/psx/Played.chd"}
	in, ok := GamelistInfo(filepath.Join(esde, "downloaded_media"), ff8)
	if !ok || in.Name != "FF8" || in.Description != "Squall." || in.Year != "1999-02-11" || in.Score != "16" || in.Players != "1" {
		t.Fatalf("ff8: %+v %v", in, ok)
	}
	if _, ok := GamelistInfo(filepath.Join(esde, "downloaded_media"), played); ok {
		t.Fatal("a game with nothing scraped has info")
	}
	if _, ok := GamelistInfo(esde, ff8); ok {
		t.Fatal("not a downloaded_media folder")
	}
	r, err := ImportESDE(esde, dir, []library.Game{ff8, azure, played}, "copy", false)
	if err != nil || r.Info != 2 || r.Media != 1 {
		t.Fatalf("import: %+v %v", r, err)
	}
	if c, _ := art.Find(ff8, []string{dir}); LoadInfo(dir, azure).Description != "Towers." || !LoadInfo(dir, azure).Checked.Info || c == "" {
		t.Fatal("imported info or cover not found")
	}
	if r, _ := ImportESDE(esde, dir, []library.Game{ff8, azure}, "copy", false); r.Info != 0 || r.Media != 0 || r.Kept != 3 {
		t.Fatalf("second import: %+v", r)
	}
}
