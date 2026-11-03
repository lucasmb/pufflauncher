// Package pack converts game folders and .zip archives into squashfs images,
// which pufflauncher mounts (Linux) or extracts on demand, so games stay compressed on disk.
package pack

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/lucasmb/pufflauncher/internal/archive"
)

// Compressors maps the -comp choice to its mksquashfs tuning.
// zstd 19 is the default: small images that still decompress fast while playing.
var Compressors = map[string][]string{
	"zstd": {"-comp", "zstd", "-Xcompression-level", "19"},
	"xz":   {"-comp", "xz", "-Xbcj", "x86"}, // smallest, slower to read; BCJ shrinks .exe files
	"gzip": {"-comp", "gzip", "-Xcompression-level", "9"},
	// no lz4: the pure-Go reader used on macOS/Windows can't read it
}

type Options struct {
	Comp     string // key of Compressors; "" = zstd
	Force    bool   // overwrite an existing output file
	Progress func(msg string)
	Out      *os.File // where mksquashfs output goes; nil = discard
}

// Output returns the default image path for src: next to it, or in outDir if set.
func Output(src, outDir string) string {
	base := filepath.Base(src)
	if !isDir(src) {
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}
	dir := filepath.Dir(src)
	if outDir != "" {
		dir = outDir
	}
	return filepath.Join(dir, base+".sqsh")
}

// Pack builds dst from src (a folder or an archive). It never modifies or deletes src.
func Pack(src, dst string, o Options) error {
	bin, err := exec.LookPath("mksquashfs")
	if err != nil {
		return errors.New("mksquashfs not found: install squashfs-tools (Linux: your package manager, macOS: brew install squashfs)")
	}
	args, ok := Compressors[cmpOr(o.Comp, "zstd")]
	if !ok {
		return fmt.Errorf("unknown compressor %q (use zstd, xz or gzip)", o.Comp)
	}
	if archive.IsSquash(src) {
		return fmt.Errorf("%s is already a squashfs image", src)
	}
	if _, err := os.Stat(dst); err == nil && !o.Force {
		return fmt.Errorf("%s already exists (use -f to overwrite)", dst)
	}
	progress := o.Progress
	if progress == nil {
		progress = func(string) {}
	}

	in := src
	if !isDir(src) {
		if !archive.Is(src) {
			return fmt.Errorf("%s is not a folder or a supported archive", src)
		}
		// Extract next to the output, not in /tmp, which is often a small RAM disk.
		tmp, err := os.MkdirTemp(filepath.Dir(dst), ".pufflauncher-pack-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp) // our own extraction dir, never the source
		fsys, closeFn, err := archive.Open(src)
		if err != nil {
			return err
		}
		progress("extracting " + filepath.Base(src))
		err = archive.Extract(fsys, tmp, nil)
		closeFn()
		if err != nil {
			return err
		}
		in = tmp
	}

	progress("compressing into " + filepath.Base(dst))
	part := dst + ".part"
	os.Remove(part) // leftover from an interrupted run
	cmd := exec.Command(bin, append([]string{in, part, "-noappend", "-b", "1M", "-all-root", "-no-xattrs"}, args...)...)
	if o.Out != nil {
		cmd.Stdout, cmd.Stderr = o.Out, o.Out
	}
	if err := cmd.Run(); err != nil {
		os.Remove(part)
		return fmt.Errorf("mksquashfs: %w", err)
	}
	return os.Rename(part, dst) // only a finished image ever gets the real name
}

// Size is the bytes used by a file, or by all files under a folder.
func Size(p string) int64 {
	var n int64
	filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func cmpOr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
