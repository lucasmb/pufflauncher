package pack

import (
	"archive/zip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/lucasmb/pufflauncher/internal/archive"
)

func readBack(t *testing.T, img, name string) string {
	fsys, closeFn, err := archive.Open(img) // the pure-Go reader used on macOS/Windows
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	f, err := fsys.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	return string(b)
}

func TestPack(t *testing.T) {
	if _, err := exec.LookPath("mksquashfs"); err != nil {
		t.Skip("mksquashfs not installed")
	}
	d := t.TempDir()
	game := filepath.Join(d, "Game")
	os.MkdirAll(filepath.Join(game, "sub"), 0o755)
	os.WriteFile(filepath.Join(game, "sub", "RESOURCE.000"), []byte("res"), 0o644)

	// folder -> sqsh, with every compressor
	for comp := range Compressors {
		out := filepath.Join(d, comp+".sqsh")
		if err := Pack(game, out, Options{Comp: comp}); err != nil {
			t.Fatalf("%s: %v", comp, err)
		}
		if got := readBack(t, out, "sub/RESOURCE.000"); got != "res" {
			t.Fatalf("%s: read back %q", comp, got)
		}
	}

	// zip -> sqsh next to it
	z := filepath.Join(d, "My Game.zip")
	f, _ := os.Create(z)
	w := zip.NewWriter(f)
	e, _ := w.Create("My Game/a.txt")
	e.Write([]byte("hi"))
	w.Close()
	f.Close()
	out := Output(z, "")
	if out != filepath.Join(d, "My Game.sqsh") {
		t.Fatalf("output name %q", out)
	}
	if err := Pack(z, out, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := readBack(t, out, "My Game/a.txt"); got != "hi" {
		t.Fatalf("read back %q", got)
	}
	if _, err := os.Stat(z); err != nil {
		t.Fatal("source archive was removed")
	}
	if left, _ := filepath.Glob(filepath.Join(d, ".pufflauncher-pack-*")); len(left) != 0 {
		t.Fatalf("temp dirs left: %v", left)
	}

	// refuses to overwrite, or to repack a squashfs image
	if err := Pack(z, out, Options{}); err == nil {
		t.Fatal("overwrote without -f")
	}
	if err := Pack(out, filepath.Join(d, "x.sqsh"), Options{}); err == nil {
		t.Fatal("repacked a sqsh")
	}
}
