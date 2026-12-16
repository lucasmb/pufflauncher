package art

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lucasmb/pufflauncher/internal/library"
)

func touch(t *testing.T, p string) {
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	png.Encode(f, image.NewRGBA(image.Rect(0, 0, 10, 40)))
	f.Close()
}

func TestFind(t *testing.T) {
	d := t.TempDir()
	artDir := filepath.Join(d, "art")
	touch(t, filepath.Join(artDir, "Monsters.PNG"))           // by archive name, any case
	touch(t, filepath.Join(artDir, "comi-es-spine.jpg"))      // spine by id
	touch(t, filepath.Join(d, "games", "spine.png"))          // own-folder spine
	touch(t, filepath.Join(d, "games", "other", "cover.png")) // not this game's folder

	g := library.Game{ID: "monsters", Name: "Hollywood Monsters", Source: library.FromArchive, Path: filepath.Join(d, "games", "Monsters.sqsh")}
	c, s := Find(g, []string{artDir})
	if c != filepath.Join(artDir, "Monsters.PNG") || s != filepath.Join(d, "games", "spine.png") {
		t.Fatalf("got %q %q", c, s)
	}
	tg := library.Game{ID: "comi-es", Name: "Curse", Source: library.FromTarget, Path: "comi-es"}
	if c, s := Find(tg, []string{artDir}); c != "" || s != filepath.Join(artDir, "comi-es-spine.jpg") {
		t.Fatalf("target: got %q %q", c, s)
	}
}

func TestDecodeShrinks(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.png")
	touch(t, p)
	img, err := Decode(p, 20)
	if err != nil || img.Bounds().Dy() != 20 || img.Bounds().Dx() != 5 {
		t.Fatalf("got %v %v", img.Bounds(), err)
	}
}

func TestIndexSeesNewFiles(t *testing.T) {
	d := t.TempDir()
	if len(index(d)) != 0 {
		t.Fatal("empty dir has entries")
	}
	time.Sleep(10 * time.Millisecond) // let the folder's mtime move
	os.WriteFile(filepath.Join(d, "Dig.PNG"), nil, 0o644)
	if index(d)["dig.png"] == "" {
		t.Fatal("cached listing missed a new file")
	}
}

// A big image is shrunk once and then served from the cache folder.
func TestThumb(t *testing.T) {
	dir := t.TempDir()
	src := image.NewRGBA(image.Rect(0, 0, 400, 600))
	for i := range src.Pix { // noise, so the PNG is big enough to be worth caching
		src.Pix[i] = uint8(i * 2654435761 >> 7)
	}
	p := filepath.Join(dir, "cover.png")
	f, _ := os.Create(p)
	png.Encode(f, src)
	f.Close()
	cache := filepath.Join(dir, "thumbs")
	for range 2 {
		img, err := Thumb(p, 100, cache)
		if err != nil || img.Bounds().Dy() != 128 {
			t.Fatalf("thumb: %v %v", err, img)
		}
	}
	if ents, _ := os.ReadDir(cache); len(ents) != 1 {
		t.Fatalf("%d files in the cache, want 1", len(ents))
	}
	// already smaller than asked (a screen-sized background): read as it is, no copy kept
	if img, err := Thumb(p, 1000, cache); err != nil || img.Bounds().Dy() != 600 {
		t.Fatalf("unshrunk: %v %v", err, img)
	}
	if ents, _ := os.ReadDir(cache); len(ents) != 1 {
		t.Fatalf("%d files in the cache after an unshrunk read, want 1", len(ents))
	}
}

// An art folder laid out as ES-DE's downloaded_media is read in place: covers by ROM name (a
// "Game.m3u/" folder by its full name, a ROM in a subfolder under the same subfolder).
func TestKindLayout(t *testing.T) {
	media, roms := t.TempDir(), "/sd/ROMS/psx"
	for _, f := range []string{"psx/covers/Alien Trilogy (USA).png", "psx/covers/Ace Combat 3.m3u.jpg", "psx/covers/RPG/Azure Dreams.png",
		"psx/spines/Alien Trilogy (USA).png", "psx/videos/Alien Trilogy (USA).mp4"} {
		p := filepath.Join(media, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
	}
	rom := func(p string) library.Game {
		return library.Game{ID: filepath.Base(p), Name: "x", System: "psx", Source: library.FromROM, Path: roms + "/" + p}
	}
	for p, want := range map[string]string{
		"Alien Trilogy (USA).chd":           "psx/covers/Alien Trilogy (USA).png",
		"Ace Combat 3.m3u/Ace Combat 3.m3u": "psx/covers/Ace Combat 3.m3u.jpg",
		"RPG/Azure Dreams.chd":              "psx/covers/RPG/Azure Dreams.png",
		"Other.chd":                         "",
	} {
		if c, _ := Find(rom(p), []string{media}); c != filepath.Join(media, filepath.FromSlash(want)) && (want != "" || c != "") {
			t.Errorf("%s: cover %q, want %q", p, c, want)
		}
	}
	if _, s := Find(rom("Alien Trilogy (USA).chd"), []string{media}); filepath.Base(s) != "Alien Trilogy (USA).png" {
		t.Errorf("spine %q", s)
	}
	if v := Kind(media, rom("Alien Trilogy (USA).chd"), "video", []string{".mp4"}); filepath.Base(v) != "Alien Trilogy (USA).mp4" {
		t.Errorf("video %q", v)
	}
}
