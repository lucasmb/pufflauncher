package mount

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Cleanup must leave the mount points of a running pufflauncher alone and clear the others.
func TestCleanupSkipsLiveProcess(t *testing.T) {
	run := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", run)
	live := filepath.Join(run, "pufflauncher-"+strconv.Itoa(os.Getpid())+"-1")
	dead := filepath.Join(run, "pufflauncher-999999999-1") // above any pid_max
	old := filepath.Join(run, "pufflauncher-12345")        // older versions: no pid
	for _, d := range []string{live, dead, old} {
		os.Mkdir(d, 0o755)
	}
	Cleanup()
	if _, err := os.Stat(live); err != nil {
		t.Fatal("removed a live process's mount point")
	}
	for _, d := range []string{dead, old} {
		if _, err := os.Stat(d); err == nil {
			t.Fatal("left behind:", d)
		}
	}
}
