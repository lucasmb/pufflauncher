package config

import (
	"os"
	"path/filepath"
	"reflect"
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
