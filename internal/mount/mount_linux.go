// Package mount mounts squashfs images with squashfuse (Linux only).
package mount

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Available reports whether squashfuse can be used.
func Available() bool {
	_, err := exec.LookPath("squashfuse")
	return err == nil
}

// Cleanup unmounts and removes the mount points a pufflauncher killed mid-game left
// behind. Mount points are named with the pid of the pufflauncher that made them, and those
// of one still running (a game playing in another window) are left alone: an idle FUSE
// mount unmounts even while a game is using it.
func Cleanup() {
	dirs, _ := filepath.Glob(filepath.Join(cmp.Or(os.Getenv("XDG_RUNTIME_DIR"), os.TempDir()), "pufflauncher-*"))
	for _, d := range dirs {
		if alive(d) {
			continue
		}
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
	dir, err = os.MkdirTemp(os.Getenv("XDG_RUNTIME_DIR"), "pufflauncher-"+strconv.Itoa(os.Getpid())+"-")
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

// alive reports whether mount point dir ("pufflauncher-<pid>-<random>") belongs to a running
// process. Names from older versions have no pid and count as left behind.
func alive(dir string) bool {
	p, _, ok := strings.Cut(strings.TrimPrefix(filepath.Base(dir), "pufflauncher-"), "-")
	pid, err := strconv.Atoi(p)
	if !ok || err != nil || pid <= 0 {
		return false
	}
	err = syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
