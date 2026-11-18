// Package archive opens compressed game images as fs.FS and extracts them.
package archive

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CalebQ42/squashfs"
)

// Exts are the supported archive extensions (lower case).
// 7z/rar are deliberately unsupported: pack them into .sqsh with `pufflauncher pack` after extracting.
var Exts = []string{".sqsh", ".squashfs", ".zip"}

// Is reports whether name has a supported archive extension.
func Is(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return slices.Contains(Exts, ext)
}

// IsSquash reports whether name is a squashfs image (mountable on Linux).
func IsSquash(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".sqsh" || ext == ".squashfs"
}

// Open returns the archive's contents as a filesystem. Call close when done.
func Open(path string) (fsys fs.FS, close func() error, err error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".zip":
		r, err := zip.OpenReader(path)
		if err != nil {
			return nil, nil, err
		}
		return r, r.Close, nil
	case ".sqsh", ".squashfs":
		f, err := os.Open(path)
		if err != nil {
			return nil, nil, err
		}
		r, err := squashfs.NewReader(f)
		if err != nil {
			f.Close()
			return nil, nil, err
		}
		return r.FS, f.Close, nil
	}
	return nil, nil, fmt.Errorf("unsupported archive: %s", path)
}

// Extract copies every regular file and directory of fsys into dst.
// progress, if non-nil, gets each file name before it is copied.
func Extract(fsys fs.FS, dst string, progress func(name string)) error {
	return fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target, err := safeJoin(dst, name)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil // symlinks/devices are never needed by ScummVM games
		}
		if progress != nil {
			progress(name)
		}
		return copyFile(fsys, name, target)
	})
}

// safeJoin rejects entries that would escape dst (zip-slip). IsLocal also catches `..\` on
// Windows, where a backslash in a squashfs name is a separator, and names like "C:" or "NUL".
func safeJoin(dst, name string) (string, error) {
	if !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", fmt.Errorf("unsafe path in archive: %q", name)
	}
	return filepath.Join(dst, filepath.FromSlash(name)), nil
}

func copyFile(fsys fs.FS, name, target string) error {
	src, err := fsys.Open(name)
	if err != nil {
		return err
	}
	defer src.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		return fmt.Errorf("extract %s: %w", name, err)
	}
	return out.Close()
}
