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
	"html"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/lucasmb/pufflauncher/internal/art"
	"github.com/lucasmb/pufflauncher/internal/library"
)

// Result holds media URLs a provider found (any may be empty) and, if it has any, game info.
type Result struct {
	Cover, Spine, Manual, Video string
	Extras                      map[string]string // Extra.Name → URL
	Info                        *Info
}

func (r Result) empty() bool {
	return r.Cover == "" && r.Spine == "" && r.Manual == "" && r.Video == "" && len(r.Extras) == 0 && r.Info == nil
}

// Extra is an optional image kind only ScreenScraper has, saved as <art key>-<Name>.<ext>.
type Extra struct {
	Name, Label string
	Types       []string // ScreenScraper media types, the first one the game has wins
}

// Extras are the optional images, turned on per kind in settings. Append only: an extra's
// position is its bit in Need.Extras, which is saved in every game's .json.
var Extras = []Extra{
	{"box3d", "3D box", []string{"box-3D"}},
	{"back", "Box back", []string{"box-2D-back"}},
	{"texture", "Box texture (full wrap)", []string{"box-texture"}},
	{"disc", "Disc / floppy", []string{"support-2D", "support-texture"}},
	{"logo", "Logo (wheel)", []string{"wheel-hd", "wheel"}},
	{"marquee", "Marquee", []string{"screenmarquee", "marquee"}},
	{"screenshot", "Screenshot", []string{"ss"}},
	{"titlescreen", "Title screen", []string{"sstitle"}},
	{"fanart", "Fan art", []string{"fanart"}},
	{"mix", "Mix image", []string{"mixrbv2", "mixrbv1"}},
	{"flyer", "Flyer", []string{"flyer"}},
	{"bezel", "Bezel 16:9", []string{"bezel-16-9"}},
}

// ExtraBits turns extra names (from config) into Need.Extras bits; unknown names are ignored.
func ExtraBits(names []string) uint32 {
	var b uint32
	for i, e := range Extras {
		if slices.Contains(names, e.Name) {
			b |= 1 << i
		}
	}
	return b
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
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 200)) // APIs explain errors in the body
		return nil, &StatusError{resp.StatusCode, fmt.Sprintf("GET %s: %s %s", redact(url), resp.Status, strings.TrimSpace(string(b)))}
	}
	return resp, nil
}

// StatusError is a reply other than 200 or 404.
type StatusError struct {
	Code int
	Msg  string
}

func (e *StatusError) Error() string { return e.Msg }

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
func download(ctx context.Context, url, dst string) (string, error) {
	resp, err := get(ctx, client, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxImage+1))
	if err != nil {
		return "", err
	}
	if len(b) > maxImage {
		return "", fmt.Errorf("image too large: %s", redact(url))
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return "", fmt.Errorf("not an image: %s", redact(url))
	}
	if format == "jpeg" {
		format = "jpg"
	}
	dst += "." + format
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return "", err
	}
	return dst, os.Rename(tmp, dst)
}

// downloadFile streams a manual or video to dst+ext, where ext comes from the file's
// magic bytes (media URLs are often .php endpoints). Anything else is refused.
func downloadFile(ctx context.Context, url, dst string) (string, error) {
	resp, err := get(ctx, bigClient, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	br := bufio.NewReader(resp.Body)
	head, _ := br.Peek(12)
	ext := fileExt(head)
	if ext == "" {
		return "", fmt.Errorf("not a PDF or video: %s", redact(url))
	}
	dst += ext
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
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
		return "", err
	}
	return dst, os.Rename(tmp, dst)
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

// mediaExts are the extensions downloadFile can produce, per kind; other kinds are images.
var mediaExts = map[string][]string{"manual": {".pdf"}, "video": {".mp4", ".webm"}}

var imageExts = []string{".png", ".jpg", ".webp"} // what download saves

// names are the file name stems g's media had in the old flat layout: the shared art key,
// then the game id that older versions saved under.
func names(g library.Game) []string { return []string{library.ArtKey(g), g.ID} }

// Folder is g's folder in media folder dir in the older layout, where its media was kept by
// kind: cover.png, spine.png, manual.pdf, video.mp4, info.json, box3d.png…
func Folder(dir string, g library.Game) string { return filepath.Join(dir, library.MediaFolder(g)) }

// Media returns g's manual, video or extra image ("manual", "video" or an Extra.Name) in
// media or art folder dir, or "": in its kind's folder (see library.MediaFile), else where
// older versions kept it, until it is migrated (see Migrate).
func Media(dir string, g library.Game, kind string) string {
	exts := mediaExts[kind]
	if exts == nil {
		exts = imageExts
	}
	if p := art.Kind(dir, g, kind, exts); p != "" {
		return p
	}
	if p := art.Lookup(g.Assets, []string{kind}, exts); g.Assets != "" && p != "" { // a custom game's pictures folder
		return p
	}
	if p := art.Lookup(Folder(dir, g), []string{kind}, exts); p != "" {
		return p
	}
	var flat []string
	for _, n := range names(g) {
		flat = append(flat, n+"-"+kind)
	}
	return art.Lookup(dir, flat, exts)
}

// Info is what a provider knows about a game, saved as <system>/info/<name>.json.
type Info struct {
	Name        string `json:"name,omitempty"` // the game's proper title, shown in place of its file name
	Description string `json:"description,omitempty"`
	Year        string `json:"year,omitempty"`
	Developer   string `json:"developer,omitempty"`
	Publisher   string `json:"publisher,omitempty"`
	Genre       string `json:"genre,omitempty"`
	Rating      string `json:"rating,omitempty"`  // age rating, e.g. "PEGI 12"
	Score       string `json:"score,omitempty"`   // review score out of 20 (ScreenScraper's "note")
	Players     string `json:"players,omitempty"` // e.g. "1" or "1-2"
	Support     string `json:"support,omitempty"` // what it shipped on, ScreenScraper's romsupporttype, e.g. "cd-disquette"
	// Version is the infoVersion it was fetched with; older info is asked for once more.
	Version int `json:"version,omitempty"`
	// Checked is what a provider able to supply it has already been asked for,
	// so games it has no manual/video/info for are not re-queried every run.
	Checked Need `json:"checked"`
}

// infoVersion goes up when Info gains fields, so games scraped before get them on the next run.
// 1: rating and score. 2: support. 3: players. 4: name.
const infoVersion = 4

// LoadInfo reads g's saved info; a missing or broken file is empty info.
func LoadInfo(dir string, g library.Game) Info {
	var in Info
	for _, p := range append([]string{library.MediaFile(dir, g, "info"), filepath.Join(Folder(dir, g), "info")}, names(g)...) {
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p) // an old flat name
		}
		if b, err := os.ReadFile(p + ".json"); err == nil {
			json.Unmarshal(b, &in)
			break
		}
	}
	for _, f := range []*string{&in.Name, &in.Description, &in.Developer, &in.Publisher, &in.Genre} {
		*f = html.UnescapeString(*f) // ScreenScraper's text comes with entities ("&quot;")
	}
	return in
}

// saveInfo writes in to stem.json.
func saveInfo(stem string, in Info) error {
	b, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(stem), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(stem+".json.tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(stem+".json.tmp", stem+".json")
}

// Need says what media a game is missing (or, from Supplies, what a provider can give).
type Need struct {
	Cover, Spine, Manual, Video, Info bool
	Extras                            uint32 `json:",omitempty"` // bit i is Extras[i]
}

func (n Need) any() bool { return n.Cover || n.Spine || n.Manual || n.Video || n.Info || n.Extras != 0 }

// and keeps only what both n and m have.
func (n Need) and(m Need) Need {
	return Need{Cover: n.Cover && m.Cover, Spine: n.Spine && m.Spine, Manual: n.Manual && m.Manual,
		Video: n.Video && m.Video, Info: n.Info && m.Info, Extras: n.Extras & m.Extras}
}

// or keeps what either n or m has.
func (n Need) or(m Need) Need {
	return Need{Cover: n.Cover || m.Cover, Spine: n.Spine || m.Spine, Manual: n.Manual || m.Manual,
		Video: n.Video || m.Video, Info: n.Info || m.Info, Extras: n.Extras | m.Extras}
}

// Game fetches the media g needs into media folder dir, each kind in its folder (see
// library.MediaFile), trying providers in order, and returns what it got.
func Game(ctx context.Context, g library.Game, need Need, providers []Provider, dir string) (got Need, err error) {
	var errs []error
	var asked, failed Need // over all providers; a kind a provider failed on is not "checked": retried next run
	fail := func(p Provider, a Need, err error) {
		errs = append(errs, fmt.Errorf("%s: %w", p.Name(), err))
		failed = failed.or(a)
	}
	info := LoadInfo(dir, g)
	file := func(kind string) string { return library.MediaFile(dir, g, kind) }
	for _, p := range providers {
		a := need.and(p.Supplies())
		if !a.any() {
			continue // nothing left this provider could add
		}
		r, err := p.Find(ctx, g)
		if err != nil && !errors.Is(err, ErrNotFound) {
			fail(p, a, err)
			continue // maybe a quota or network error: ask again next run
		}
		asked = asked.or(a)
		fetch := func(want *bool, url, kind string, dl func(context.Context, string, string) (string, error), have *bool) {
			if !*want || url == "" {
				return
			}
			saved, err := dl(ctx, url, file(kind))
			if err != nil {
				fail(p, a, err)
				return
			}
			dropOthers(saved)
			*want, *have = false, true
		}
		fetch(&need.Cover, r.Cover, "cover", download, &got.Cover)
		fetch(&need.Spine, r.Spine, "spine", download, &got.Spine)
		fetch(&need.Manual, r.Manual, "manual", downloadFile, &got.Manual)
		fetch(&need.Video, r.Video, "video", downloadFile, &got.Video)
		for i, e := range Extras {
			bit := uint32(1) << i
			if url := r.Extras[e.Name]; a.Extras&bit != 0 && url != "" {
				saved, err := download(ctx, url, file(e.Name))
				if err != nil {
					fail(p, a, err)
					continue
				}
				dropOthers(saved)
				got.Extras |= bit
				need.Extras &^= bit
			}
		}
		if r.Info != nil && a.Info {
			r.Info.Checked, r.Info.Version = info.Checked, info.Version
			info = *r.Info
			got.Info, need.Info = true, false
		}
	}
	if !asked.any() {
		return got, errors.Join(errs...)
	}
	// Checked: every provider able to was asked and none failed, so runs don't ask again for
	// what nobody has (most games have no spine): Download all media again still does.
	ok := Need{!failed.Cover, !failed.Spine, !failed.Manual, !failed.Video, !failed.Info, ^failed.Extras}
	info.Checked = info.Checked.or(asked.and(ok))
	if asked.Info && !failed.Info {
		info.Version = infoVersion
	}
	if err := saveInfo(file("info"), info); err != nil {
		errs = append(errs, err)
	}
	return got, errors.Join(errs...)
}

// dropOthers removes the files beside saved that hold the same kind of media under another
// extension (cover.png when a new cover.jpg came), so lookups find the new one.
func dropOthers(saved string) {
	stem := strings.TrimSuffix(saved, filepath.Ext(saved))
	exts := append(slices.Clone(imageExts), ".pdf", ".mp4", ".webm")
	for _, e := range exts {
		if p := stem + e; p != saved {
			os.Remove(p) // usually not there
		}
	}
}
