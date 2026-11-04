package ui

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// The info pane plays the selected game's downloaded video, muted, in place of its art once
// the game has been selected for previewDelay. ffmpeg decodes it to raw frames; without
// ffmpeg on PATH there is no preview (F3 still opens the video).

const previewDelay = 4 * time.Second

var haveFFmpeg = sync.OnceValue(func() bool {
	_, err := exec.LookPath("ffmpeg")
	_, perr := exec.LookPath("ffprobe")
	return err == nil && perr == nil
})

type preview struct {
	id     string // game it plays
	cancel context.CancelFunc

	mu    sync.Mutex // guards the fields below, written by the decoder goroutine
	w, h  int
	frame []byte // newest decoded frame
	fresh bool   // frame not uploaded yet
	img   *ebiten.Image
}

// updatePreview starts the selected game's video once it has stayed selected for
// previewDelay, and stops it when the selection moves, a game starts or settings open.
// Caller holds a.mu.
func (a *app) updatePreview() {
	id := ""
	if len(a.shown) > 0 && !a.busy.Load() && !a.menu.open && a.paneArt() {
		id = a.lib.Games[a.shown[a.sel]].ID
	}
	if id != a.focusID {
		a.focusID, a.focusAt = id, time.Now()
		a.stopPreview()
	}
	if id == "" || a.pv != nil || time.Since(a.focusAt) < previewDelay || !haveFFmpeg() {
		return
	}
	if v := a.infoFor(a.lib.Games[a.shown[a.sel]]).video; v != "" {
		ctx, cancel := context.WithCancel(context.Background())
		a.pv = &preview{id: id, cancel: cancel}
		go a.pv.run(ctx, v)
	}
}

// paneArt says whether the info pane is on screen with an art section, where previews play.
func (a *app) paneArt() bool {
	_, _, _, _, ok := a.paneRect()
	return ok && slices.Contains(a.th.Pane.Sections, "art")
}

func (a *app) stopPreview() {
	if a.pv == nil {
		return
	}
	a.pv.cancel()
	a.pv.mu.Lock()
	if a.pv.img != nil {
		a.pv.img.Deallocate()
	}
	a.pv.img = nil
	a.pv.mu.Unlock()
	a.pv = nil
}

// previewImg returns the newest frame of game id's preview, or nil. Caller holds a.mu.
func (a *app) previewImg(id string) *ebiten.Image {
	p := a.pv
	if p == nil || p.id != id {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fresh {
		if p.img == nil {
			p.img = ebiten.NewImage(p.w, p.h)
		}
		p.img.WritePixels(p.frame) // opaque video, so straight RGBA is already premultiplied
		p.fresh = false
	}
	return p.img
}

// run decodes path at its own pace (-re), looping, until ctx is cancelled.
func (p *preview) run(ctx context.Context, path string) {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height", "-of", "csv=p=0", path).Output()
	var sw, sh int
	if err == nil {
		_, err = fmt.Sscanf(strings.TrimSpace(string(out)), "%d,%d", &sw, &sh)
	}
	if err != nil || sw <= 0 || sh <= 0 {
		slog.Warn("video preview: can't read size", "path", path, "err", err)
		return
	}
	w := min(sw, 640) &^ 1 // the pane is small; even sizes keep the scaler happy
	h := max(sh*w/sw&^1, 2)
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-re", "-stream_loop", "-1", "-i", path,
		"-an", "-vf", fmt.Sprintf("scale=%d:%d", w, h), "-f", "rawvideo", "-pix_fmt", "rgba", "-")
	r, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		slog.Warn("video preview", "path", path, "err", err)
		return
	}
	defer cmd.Wait() // reaps ffmpeg; it is killed when ctx is cancelled
	buf := make([]byte, w*h*4)
	for {
		if _, err := io.ReadFull(r, buf); err != nil {
			if ctx.Err() == nil {
				slog.Warn("video preview ended", "path", path, "err", err)
			}
			return
		}
		p.mu.Lock()
		p.w, p.h, p.fresh = w, h, true
		p.frame = append(p.frame[:0], buf...)
		p.mu.Unlock()
	}
}
