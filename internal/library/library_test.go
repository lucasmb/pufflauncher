package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrate(t *testing.T) {
	d := t.TempDir()
	old, dir := filepath.Join(d, "scummfront"), filepath.Join(d, "pufflauncher")
	os.MkdirAll(filepath.Join(old, "saves"), 0o755)
	migrate(old, dir)
	if _, err := os.Stat(filepath.Join(dir, "saves")); err != nil {
		t.Fatal("old dir not moved:", err)
	}
	os.MkdirAll(old, 0o755) // new dir exists now: old one must be left alone
	migrate(old, dir)
	if _, err := os.Stat(old); err != nil {
		t.Fatal("migrated over an existing dir")
	}
}
