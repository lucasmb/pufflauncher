package ui

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/lucasmb/pufflauncher/internal/library"
)

// resumeAsk is the question asked before a game with a save to continue from starts
// (config.Resume "ask"): continue from it, or start the game as usual.
type resumeAsk struct {
	g    library.Game
	o    library.LaunchOpts
	bin  string
	save library.Save
	yes  bool          // Continue is highlighted
	at   time.Time     // when it opened: the press that launched the game must not answer it
	btns [2][4]float64 // Continue's and Start over's x, y, w, h, for the mouse
}

// updateAsk answers the question: ←→ pick, OK starts the game, Back cancels; a click on a button
// picks and starts, a click beside the box cancels. Caller holds a.mu.
func (a *app) updateAsk(in nav) {
	q := a.ask
	if time.Since(q.at) < 300*time.Millisecond {
		return
	}
	switch { // by direction, not a toggle: Start over is on the right
	case in.left || in.up:
		q.yes = true
	case in.right || in.down:
		q.yes = false
	}
	if leftJustPressed() {
		x, y := cursorPos()
		in.back = true
		for i, r := range q.btns {
			if fx, fy := float64(x), float64(y); fx >= r[0] && fx < r[0]+r[2] && fy >= r[1] && fy < r[1]+r[3] {
				q.yes, in.ok, in.back = i == 0, true, false
			}
		}
	}
	switch {
	case in.ok:
		a.ask = nil
		if q.yes {
			q.o.Resume = &q.save
		}
		a.start(q.g, q.o, q.bin)
	case in.back:
		a.ask = nil
	}
}

// drawAsk draws the question in a box over the dimmed library.
func (a *app) drawAsk(dst *ebiten.Image) {
	q, th := a.ask, a.th
	vector.FillRect(dst, 0, 0, float32(a.w), float32(a.h), dim(black, 0xa0), false)
	pad := a.px(28)
	bw := min(float64(a.w)-2*a.px(th.Pad), a.px(560))
	tf, lineT, lineS := a.titleFace, a.px(th.Pane.TitleSz*1.25), a.px(th.SmallSize*1.6)
	title := wrap(trf("Continue %s?", a.title(q.g)), tf, bw-2*pad-a.px(48), 2)
	btnH := a.px(th.FontSize * 2.6)
	bh := pad + float64(len(title))*lineT + a.px(6) + lineS + a.px(22) + btnH + a.px(14) + lineS + pad
	bx, by := (float64(a.w)-bw)/2, (float64(a.h)-bh)/2
	fillRound(dst, bx, by, bw, bh, a.px(18), dim(th.Panel, 0xf8))
	strokeRound(dst, bx, by, bw, bh, a.px(18), a.px(1.5), dim(th.Accent, 0x80))

	x, y := bx+pad, by+pad
	drawIcon(dst, '💾', x+a.px(16), y+lineT/2, a.px(30), th.Accent)
	for _, l := range title {
		a.drawText(dst, l, tf, x+a.px(48), y, th.Text)
		y += lineT
	}
	y += a.px(6)
	what := tr("Save state")
	if q.save.State == "" {
		what = trf("Save slot %d", library.SaveSlot(q.save.Ext))
	} else if q.save.State != "0" {
		what = trf("Save state %s", q.save.State)
	}
	a.drawText(dst, what+"  ·  "+when(q.save.Time), a.small, x+a.px(48), y, th.Dim)
	y += lineS + a.px(22)

	gap := a.px(12)
	w := (bw - 2*pad - gap) / 2
	for i, label := range []string{tr("Continue"), tr("Start over")} {
		cx := x + float64(i)*(w+gap)
		q.btns[i] = [4]float64{cx, y, w, btnH}
		col := th.Dim
		if lit := q.yes == (i == 0); lit {
			col = th.Text
			fillRound(dst, cx, y, w, btnH, btnH/2, dim(th.Accent, 0xc0))
		} else {
			strokeRound(dst, cx, y, w, btnH, btnH/2, a.px(1.5), dim(th.Dim, 0x90))
		}
		lw, lh := measure(label, a.font)
		a.drawText(dst, label, a.font, cx+(w-lw)/2, y+(btnH-lh)/2, col)
	}
	y += btnH + a.px(14)
	help := helpLine(tip{moves(), "", tr("choose")}, tip{hint("ok"), tr("click"), tr("start")}, tip{hint("back"), "", tr("cancel")})
	hw, _ := measure(help, a.small)
	a.drawText(dst, help, a.small, bx+(bw-hw)/2, y, th.Dim)
}

// when is t for people: "today 18:30", "yesterday 09:12", else its date.
func when(t time.Time) string {
	now := time.Now()
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch {
	case !t.Before(today):
		return trf("today %s", t.Format("15:04"))
	case !t.Before(today.AddDate(0, 0, -1)):
		return trf("yesterday %s", t.Format("15:04"))
	}
	return t.Format("2006-01-02")
}
