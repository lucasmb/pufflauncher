package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lucasmb/pufflauncher/internal/library"
)

func TestSaverVideos(t *testing.T) {
	dir := t.TempDir()
	games := []library.Game{
		{System: library.SNES, Path: "/roms/snes/a.sfc"},
		{System: library.SNES, Path: "/roms/snes/none.sfc"}, // no video
		{System: library.SNES, Path: "/roms/snes/b.sfc"},
		{System: library.SNES, Path: "/roms/snes/a.sfc"}, // picked twice
		{System: library.SNES, Path: "/roms/snes/c.sfc"},
	}
	for _, i := range []int{0, 2, 4} {
		f := library.MediaFile(dir, games[i], "video") + ".mp4"
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, nil, 0o644)
	}
	if vs := saverVideos(games, []string{t.TempDir(), dir}, 2); len(vs) != 2 || filepath.Base(vs[0]) != "a.mp4" || filepath.Base(vs[1]) != "b.mp4" {
		t.Fatal(vs)
	}
	if vs := saverVideos(games, []string{dir}, 20); len(vs) != 3 {
		t.Fatal(vs)
	}
}
