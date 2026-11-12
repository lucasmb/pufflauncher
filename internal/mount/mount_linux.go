// Package mount mounts squashfs images with squashfuse (Linux only).
package mount

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Available reports whether squashfuse can be used.
func Available() bool {
	_, err := exec.LookPath("squashfuse")
	return err == nil
}

// Cleanup unmounts and removes the mount points a pufflauncher killed mid-game left
// behind. A mount in use (a game still running from another pufflauncher) refuses the
// plain, non-lazy unmount, so it is left alone.
func Cleanup() {
	dirs, _ := filepath.Glob(filepath.Join(cmp.Or(os.Getenv("XDG_RUNTIME_DIR"), os.TempDir()), "pufflauncher-*"))
	for _, d := range dirs {
		for _, u := range []string{"fusermount3", "fusermount"} {
			if exec.Command(u, "-u", d).Run() == nil {
				break
			}
		}
		os.Remove(d) // works only once it is unmounted and empty; never RemoveAll a mount point
	}
}

// Squash mounts image on a fresh temp dir and returns it with an unmount func.
func Squash(image string) (dir string, unmount func(), err error) {
	dir, err = os.MkdirTemp(os.Getenv("XDG_RUNTIME_DIR"), "pufflauncher-")
	if err != nil {
		return "", nil, err
	}
	if out, err := exec.Command("squashfuse", image, dir).CombinedOutput(); err != nil {
		os.Remove(dir)
		return "", nil, fmt.Errorf("squashfuse: %v: %s", err, out)
	}
	return dir, func() {
		for _, args := range [][]string{{"fusermount3", "-u"}, {"fusermount", "-u"}, {"fusermount3", "-uz"}} {
			if exec.Command(args[0], append(args[1:], dir)...).Run() == nil {
				break
			}
		}
		os.Remove(dir) // never RemoveAll a mount point
	}, nil
}
