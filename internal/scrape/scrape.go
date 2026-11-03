// Package scrape downloads box art (covers and spines), manuals, video previews and game
// info from online providers into a local folder, named so that the art package finds
// them (<id>.png, <id>-spine.png) and the UI finds the rest (<id>-manual.pdf,
// <id>-video.mp4, <id>.json).
package scrape

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// Result holds media URLs a provider found (any may be empty) and, if it has any, game info.
type Result struct {
	Cover, Spine, Manual, Video string
	Info                        *Info
}

type Provider interface {
	Name() string
	Supplies() Need // what this provider can ever return
	Find(ctx context.Context, g library.Game) (Result, error)
}

// ErrNotFound means the provider has no entry for the game.
var ErrNotFound = errors.New("not found")

var client = &http.Client{Timeout: 30 * time.Second}

// bigClient fetches manuals and videos, which can take longer than 30s to arrive.
var bigClient = &http.Client{Timeout: 15 * time.Minute}

const userAgent = "pufflauncher/0.1 (+https://github.com/lucasmb/pufflauncher)"

func get(ctx context.Context, c *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	slog.Debug("GET", "url", redact(url))
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", redact(url), resp.Status)
	}
	return resp, nil
}

// fetchBytes GETs url and returns the body (API responses are small; capped anyway).
func fetchBytes(ctx context.Context, url string) ([]byte, error) {
	resp, err := get(ctx, client, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, maxImage))
}

// redact hides credentials that some APIs take as query parameters.
var secretParam = regexp.MustCompile(`((?:dev)?password|ssid|devid)=[^&]*`)

func redact(url string) string { return secretParam.ReplaceAllString(url, "$1=***") }

const maxImage = 20 << 20

// download fetches an image and writes it to dst atomically, refusing non-images.
func download(ctx context.Context, url, dst string) error {
	resp, err := get(ctx, client, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxImage+1))
	if err != nil {
		return err
	}
	if len(b) > maxImage {
		return fmt.Errorf("image too large: %s", redact(url))
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("not an image: %s", redact(url))
	}
	if format == "jpeg" {
		format = "jpg"
	}
	dst += "." + format
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// downloadFile streams a manual or video to dst+ext, where ext comes from the file's
// magic bytes (media URLs are often .php endpoints). Anything else is refused.
func downloadFile(ctx context.Context, url, dst string) error {
	resp, err := get(ctx, bigClient, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	br := bufio.NewReader(resp.Body)
	head, _ := br.Peek(12)
	ext := fileExt(head)
	if ext == "" {
		return fmt.Errorf("not a PDF or video: %s", redact(url))
	}
	dst += ext
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(br, maxFile+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxFile {
		err = fmt.Errorf("file too large: %s", redact(url))
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

const maxFile = 300 << 20 // scanned manuals can be big

// fileExt names a manual or video by its first bytes, or "" if it is neither.
func fileExt(head []byte) string {
	switch {
	case bytes.HasPrefix(head, []byte("%PDF")):
		return ".pdf"
	case len(head) >= 8 && string(head[4:8]) == "ftyp":
		return ".mp4"
	case bytes.HasPrefix(head, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return ".webm"
	}
	return ""
}

// mediaExts are the extensions downloadFile can produce, per kind.
var mediaExts = map[string][]string{"manual": {".pdf"}, "video": {".mp4", ".webm"}}

// names are the file name stems g's media may have: the shared art key, then the
// game id that older versions saved under.
func names(g library.Game) []string { return []string{library.ArtKey(g.Name), g.ID} }

// Media returns the downloaded manual or video ("manual"/"video") for g, or "".
func Media(dir string, g library.Game, kind string) string {
	for _, n := range names(g) {
		for _, e := range mediaExts[kind] {
			p := filepath.Join(dir, n+"-"+kind+e)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// Info is what a provider knows about a game, saved as <art key>.json next to its art.
type Info struct {
	Description string `json:"description,omitempty"`
	Year        string `json:"year,omitempty"`
	Developer   string `json:"developer,omitempty"`
	Publisher   string `json:"publisher,omitempty"`
	Genre       string `json:"genre,omitempty"`
	// Checked is what a provider able to supply it has already been asked for,
	// so games it has no manual/video/info for are not re-queried every run.
	Checked Need `json:"checked"`
}

// LoadInfo reads g's saved info; a missing or broken file is empty info.
func LoadInfo(dir string, g library.Game) Info {
	var in Info
	for _, n := range names(g) {
		if b, err := os.ReadFile(filepath.Join(dir, n+".json")); err == nil {
			json.Unmarshal(b, &in)
			break
		}
	}
	return in
}

func saveInfo(dir, id string, in Info) error {
	b, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, id+".json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, id+".json"))
}

// Need says what media a game is missing (or, from Supplies, what a provider can give).
type Need struct{ Cover, Spine, Manual, Video, Info bool }

func (n Need) any() bool { return n.Cover || n.Spine || n.Manual || n.Video || n.Info }

// and keeps only what both n and m have.
func (n Need) and(m Need) Need {
	return Need{n.Cover && m.Cover, n.Spine && m.Spine, n.Manual && m.Manual, n.Video && m.Video, n.Info && m.Info}
}

// Game fetches the media g needs into dir, trying providers in order, and returns what it got.
func Game(ctx context.Context, g library.Game, need Need, providers []Provider, dir string) (got Need, err error) {
	var errs []error
	fail := func(p Provider, err error) { errs = append(errs, fmt.Errorf("%s: %w", p.Name(), err)) }
	info, key := LoadInfo(dir, g), library.ArtKey(g.Name)
	for _, p := range providers {
		asked := need.and(p.Supplies())
		if !asked.any() {
			continue // nothing left this provider could add
		}
		r, err := p.Find(ctx, g)
		if err != nil && !errors.Is(err, ErrNotFound) {
			fail(p, err)
			continue // maybe a quota or network error: ask again next run
		}
		fetch := func(want *bool, url, suffix string, dl func(context.Context, string, string) error, have *bool) {
			if !*want || url == "" {
				return
			}
			if err := dl(ctx, url, filepath.Join(dir, key+suffix)); err != nil {
				fail(p, err)
				return
			}
			*want, *have = false, true
		}
		fetch(&need.Cover, r.Cover, "", download, &got.Cover)
		fetch(&need.Spine, r.Spine, "-spine", download, &got.Spine)
		fetch(&need.Manual, r.Manual, "-manual", downloadFile, &got.Manual)
		fetch(&need.Video, r.Video, "-video", downloadFile, &got.Video)
		if asked.Info || asked.Manual || asked.Video {
			if r.Info != nil {
				r.Info.Checked = info.Checked
				info = *r.Info
				got.Info, need.Info = true, false
			}
			// a failed download is not "checked": it is retried next run
			info.Checked.Info = info.Checked.Info || asked.Info
			info.Checked.Manual = info.Checked.Manual || asked.Manual && (r.Manual == "" || got.Manual)
			info.Checked.Video = info.Checked.Video || asked.Video && (r.Video == "" || got.Video)
			if err := saveInfo(dir, key, info); err != nil {
				fail(p, err)
			}
		}
	}
	return got, errors.Join(errs...)
}

// parens matches a name's "(Windows/Spanish)" style variant brackets.
var parens = regexp.MustCompile(`\s*[\(\[][^\)\]]*[\)\]]`)
