package ui

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
)

// The info pane plays the selected game's downloaded video, with its sound unless sounds are
// off, in place of its art once the game has been selected for previewDelay. ffmpeg decodes
// it to raw frames (and PCM on a second pipe); without ffmpeg (see FFmpeg) there is no preview
// (F3 still opens the video).

const previewDelay = 4 * time.Second

// FFmpeg and FFprobe run the preview's decoding; a host that ships its own (Android) points
// them at its copies. Set them before New.
var FFmpeg, FFprobe = "ffmpeg", "ffprobe"

var haveFFmpeg = sync.OnceValue(func() bool {
	_, err := exec.LookPath(FFmpeg)
	_, perr := exec.LookPath(FFprobe)
	return err == nil && perr == nil
})

type preview struct {
	id     string // game it plays
	cancel context.CancelFunc

	mu     sync.Mutex // guards the fields below, written by the decoder goroutine
	w, h   int
	frame  []byte // newest decoded frame
	fresh  bool   // frame not uploaded yet
	img    *ebiten.Image
	sound  *audio.Player // the video's sound; nil when muted or it has none
	paused bool
}

// pause holds the video and its sound where they are, or lets them go on.
func (p *preview) pause(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.paused = on
	if p.sound == nil {
		return
	}
	if on {
		p.sound.Pause()
	} else {
		p.sound.Play()
	}
}

// updatePreview starts the selected game's video once it has stayed selected for
// previewDelay, and stops it when the selection moves, a game starts or settings open.
// Caller holds a.mu.
func (a *app) updatePreview() {
	id, now := "", a.galVideo() // the media viewer plays it at once, and holds it while showing a picture
	if a.opened && len(a.shown) > 0 && !a.busy.Load() && !a.menu.open && (now || a.gal == nil && a.paneArt()) {
		id = a.gameAt(a.shown[a.sel]).ID
	}
	if id != a.focusID {
		a.focusID, a.focusAt = id, time.Now()
		a.stopPreview()
	}
	if id == "" || a.pv != nil || !now && time.Since(a.focusAt) < previewDelay || !haveFFmpeg() {
		return
	}
	if v := a.infoFor(a.gameAt(a.shown[a.sel])).video; v != "" {
		ctx, cancel := context.WithCancel(context.Background())
		a.pv = &preview{id: id, cancel: cancel}
		go a.pv.run(ctx, v, !a.cfg.Mute)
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
	if a.pv.sound != nil {
		a.pv.sound.Pause()
		a.pv.sound = nil
	}
	a.pv.mu.Unlock()
	a.pv, a.pvPaused = nil, false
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

// run decodes path at its own pace (-re), looping, until ctx is cancelled; with sound, its
// audio plays alongside.
func (p *preview) run(ctx context.Context, path string, sound bool) {
	out, err := exec.CommandContext(ctx, FFprobe, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,r_frame_rate", "-of", "csv=p=0", path).Output()
	var sw, sh, fn, fd int
	if err == nil {
		_, err = fmt.Sscanf(strings.TrimSpace(string(out)), "%d,%d,%d/%d", &sw, &sh, &fn, &fd)
	}
	if fn <= 0 || fd <= 0 {
		fn, fd = 30, 1
	}
	frameTime := time.Second * time.Duration(fd) / time.Duration(fn)
	if err != nil || sw <= 0 || sh <= 0 {
		slog.Warn("video preview: can't read size", "path", path, "err", err)
		return
	}
	w := min(sw, 640) &^ 1 // the pane is small; even sizes keep the scaler happy
	h := max(sh*w/sw&^1, 2)
	args := []string{"-v", "error", "-re", "-stream_loop", "-1", "-i", path,
		"-map", "0:v:0", "-vf", fmt.Sprintf("scale=%d:%d", w, h), "-f", "rawvideo", "-pix_fmt", "rgba", "pipe:1"}
	var ar, aw *os.File
	if sound {
		if out, err := exec.CommandContext(ctx, FFprobe, "-v", "error", "-select_streams", "a",
			"-show_entries", "stream=index", "-of", "csv=p=0", path).Output(); err == nil && len(strings.TrimSpace(string(out))) > 0 {
			if ar, aw, err = os.Pipe(); err == nil {
				defer ar.Close()
				// the audio goes to fd 3, in the format ebiten's player takes
				args = append(args, "-map", "0:a:0", "-f", "s16le", "-ac", "2", "-ar", fmt.Sprint(sampleRate), "pipe:3")
			}
		}
	}
	cmd := exec.CommandContext(ctx, FFmpeg, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr // why ffmpeg stopped, for the log
	if aw != nil {
		cmd.ExtraFiles = []*os.File{aw}
	}
	r, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if aw != nil {
		aw.Close() // ffmpeg holds its own copy; ours would keep the pipe from ending
	}
	if err != nil {
		slog.Warn("video preview", "path", path, "err", err)
		return
	}
	if ar != nil {
		pl, err := audioCtx().NewPlayer(&endReader{ar})
		if err != nil {
			slog.Warn("video preview sound", "path", path, "err", err)
		} else {
			p.mu.Lock()
			if ctx.Err() == nil { // stopPreview pauses it; after a stop it must not start at all
				if p.sound = pl; !p.paused {
					pl.Play()
				}
			}
			p.mu.Unlock()
		}
	}
	defer cmd.Wait() // reaps ffmpeg; it is killed when ctx is cancelled
	buf := make([]byte, w*h*4)
	var due time.Time // when the next frame may show
	for {
		p.mu.Lock()
		paused := p.paused
		p.mu.Unlock()
		if paused { // not reading holds ffmpeg where it is, sound too
			if ctx.Err() != nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		// ffmpeg (-re) sets the pace, except after a pause, when it hurries to catch up with the
		// clock: frames are held to their own rate, so the video goes on instead of racing ahead.
		if d := time.Until(due); d > 0 {
			time.Sleep(d)
		}
		if due = due.Add(frameTime); time.Since(due) > frameTime {
			due = time.Now()
		}
		if _, err := io.ReadFull(r, buf); err != nil {
			if ctx.Err() == nil {
				cmd.Wait() // so stderr is complete; the deferred Wait then just returns
				slog.Warn("video preview ended", "path", path, "err", err, "ffmpeg", strings.TrimSpace(stderr.String()))
			}
			return
		}
		p.mu.Lock()
		p.w, p.h, p.fresh = w, h, true
		p.frame = append(p.frame[:0], buf...)
		p.mu.Unlock()
	}
}

// endReader reports any read error as the end of the stream: ebiten stops the whole app on a
// player's read error, and stopping a preview closes its pipe mid-read.
type endReader struct{ r io.Reader }

func (e *endReader) Read(b []byte) (int, error) {
	n, err := e.r.Read(b)
	if err != nil {
		err = io.EOF
	}
	return n, err
}
