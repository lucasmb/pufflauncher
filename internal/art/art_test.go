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
