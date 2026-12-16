package archive

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// makeFixtures writes a tiny game tree and packs it with every tool available.
func makeFixtures(t *testing.T) (dir string, archives []string) {
	dir = t.TempDir()
	src := filepath.Join(dir, "src")
	os.MkdirAll(filepath.Join(src, "Game", "sub"), 0o755)
	os.WriteFile(filepath.Join(src, "Game", "RESOURCE.000"), []byte("res0"), 0o644)
	os.WriteFile(filepath.Join(src, "Game", "sub", "a.txt"), []byte("hello"), 0o644)

	z := filepath.Join(dir, "g.zip")
	f, _ := os.Create(z)
	w := zip.NewWriter(f)
	for _, n := range []string{"Game/RESOURCE.000", "Game/sub/a.txt"} {
		b, _ := os.ReadFile(filepath.Join(src, n))
		e, _ := w.Create(n)
		e.Write(b)
	}
	w.Close()
	f.Close()
	archives = append(archives, z)

	tools := map[string][]string{
		"g.sqsh": {"mksquashfs", src, filepath.Join(dir, "g.sqsh"), "-quiet", "-noappend"},
	}
	for name, cmd := range tools {
		if _, err := exec.LookPath(cmd[0]); err != nil {
			t.Logf("skip %s: %s not installed", name, cmd[0])
			continue
		}
		c := exec.Command(cmd[0], cmd[1:]...)
		c.Dir = src
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		archives = append(archives, filepath.Join(dir, name))
	}
	return dir, archives
}

func TestOpenExtract(t *testing.T) {
	dir, archives := makeFixtures(t)
	for _, a := range archives {
		t.Run(filepath.Ext(a), func(t *testing.T) {
			fsys, closeFn, err := Open(a)
			if err != nil {
				t.Fatal(err)
			}
			defer closeFn()
			dst := filepath.Join(dir, "out"+filepath.Ext(a))
			if err := Extract(fsys, dst, nil); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(dst, "Game", "sub", "a.txt"))
			if err != nil || string(b) != "hello" {
				t.Fatalf("got %q, %v", b, err)
			}
		})
	}
}

func TestSafeJoin(t *testing.T) {
	if _, err := safeJoin("/x", "../etc/passwd"); err == nil {
		t.Fatal("expected error for escaping path")
	}
	if runtime.GOOS == "windows" {
		if _, err := safeJoin(`C:\x`, `dir/..\..\evil.bat`); err == nil {
			t.Fatal("expected error for a backslash path escaping on Windows")
		}
	}
}
