package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	c, existed, err := Load(dir)
	if err != nil || existed || c.Theme != "default" || !c.PlayFullscreen {
		t.Fatalf("defaults: %+v %v %v", c, existed, err)
	}
	c.GameDirs = []string{"/data/Games"}
	c.Scrapers.SteamGridDBKey = "k"
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(filepath.Join(dir, "config.toml")); st.Mode().Perm() != 0o600 {
		t.Fatalf("config must be user-only, got %v", st.Mode().Perm())
	}
	c2, existed, err := Load(dir)
	if err != nil || !existed || !reflect.DeepEqual(c2.GameDirs, c.GameDirs) || c2.Scrapers.SteamGridDBKey != "k" {
		t.Fatalf("reloaded %+v %v %v", c2, existed, err)
	}
}

func TestCleanDir(t *testing.T) {
	home, _ := os.UserHomeDir()
	if got, err := CleanDir("~"); err != nil || got != home {
		t.Fatalf("got %q %v", got, err)
	}
	f := filepath.Join(t.TempDir(), "f")
	os.WriteFile(f, nil, 0o644)
	if _, err := CleanDir(f); err == nil {
		t.Fatal("file accepted as folder")
	}
}

func TestNormOrder(t *testing.T) {
	got := NormOrder([]string{"steamgriddb", "bogus", "steamgriddb", "libretro"})
	if want := []string{"steamgriddb", "libretro", "screenscraper"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	c, _, _ := Load(t.TempDir())
	if !c.Scrapers.Spines || !reflect.DeepEqual(c.Scrapers.Order, ProviderNames) {
		t.Fatalf("defaults: %+v", c.Scrapers)
	}
}

func TestMigrateEmulators(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "config.toml"), []byte(`retroarch = "/apps/RetroArch.AppImage"
theme = "carousel"
runner = "retroarch"
retroarch_core = ""
snes_core = "/cores/bsnes_libretro.so"
dosbox = "/usr/bin/dosbox-x"
[system_themes]
psx = "carousel"
`), 0o600)
	c, _, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"scummvm": "scummvm", "snes": "/cores/bsnes_libretro.so"}
	if !reflect.DeepEqual(c.Emulators, want) || c.Programs["dos"] != "/usr/bin/dosbox-x" || c.RetroArch != "/apps/RetroArch.AppImage" {
		t.Fatalf("migrated %+v %+v", c.Emulators, c.Programs)
	}
	if c.Theme != "pufftheme" || c.SystemThemes["psx"] != "pufftheme" {
		t.Fatalf("carousel theme not renamed: %q %v", c.Theme, c.SystemThemes)
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "config.toml"))
	for _, old := range []string{"runner", "snes_core", "retroarch_core", "dosbox ="} {
		if strings.Contains(string(b), old) {
			t.Errorf("old key %q written back:\n%s", old, b)
		}
	}
	c2, _, _ := Load(dir)
	if !reflect.DeepEqual(c2.Emulators, want) || c2.Programs["dos"] != "/usr/bin/dosbox-x" {
		t.Fatalf("lost on reload: %+v %+v", c2.Emulators, c2.Programs)
	}
}
