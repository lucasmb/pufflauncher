package ui

import (
	"fmt"
	"testing"
)

func TestSlots(t *testing.T) {
	for _, c := range []struct{ n, maxK, lo, hi int }{
		{0, 4, 0, -1}, {1, 4, 0, 0}, {2, 4, 0, 1}, {3, 4, -1, 1}, {4, 4, -1, 2}, {100, 4, -4, 4},
	} {
		lo, hi := slots(c.n, c.maxK)
		if lo != c.lo || hi != c.hi {
			t.Errorf("slots(%d, %d) = %d, %d; want %d, %d", c.n, c.maxK, lo, hi, c.lo, c.hi)
		}
		seen := map[int]bool{} // no game twice, whatever the front position
		for k := lo; k <= hi; k++ {
			if i := mod(7+k, max(c.n, 1)); seen[i] {
				t.Errorf("n=%d: game %d drawn twice", c.n, i)
			} else {
				seen[i] = true
			}
		}
	}
	if mod(-1, 5) != 4 || mod(11, 5) != 1 {
		t.Error("mod")
	}
}

func TestEvictArt(t *testing.T) {
	a := &app{arts: map[string]*boxArt{}}
	add := func(id string, used uint64, mb int) {
		b := &boxArt{bytes: mb << 20}
		b.used.Store(used)
		a.arts[id] = b
		a.artBytes += b.bytes
	}
	a.now.Store(1000)
	for i := range 40 { // 40 × 10 MB, drawn long ago, oldest first
		add(fmt.Sprint("old", i), uint64(i), 10)
	}
	add("onscreen", 1000, 10)
	a.evictArt()
	if a.artBytes > artBudget*3/4 || a.arts["onscreen"] == nil {
		t.Fatalf("after evict: %d MB, onscreen kept: %v", a.artBytes>>20, a.arts["onscreen"] != nil)
	}
	if a.arts["old0"] != nil || a.arts["old39"] == nil {
		t.Fatal("evicted the wrong ones: want oldest first")
	}
}

// loadExtras sends its parts as they are ready: only the pane's part marks the extras done,
// and a load skipped for a newer selection is asked for again when the game is reselected.
func TestDrainExtrasParts(t *testing.T) {
	b := &boxArt{extrasAsked: true}
	a := &app{arts: map[string]*boxArt{"g": b}, artCh: make(chan artResult, 4)}
	a.artCh <- artResult{id: "g", b: b, extras: true} // background / big cover part
	if a.drainArt(); b.extrasDone {
		t.Fatal("done before the pane's part")
	}
	a.artCh <- artResult{id: "g", b: b, extras: true, done: true}
	if a.drainArt(); !b.extrasDone {
		t.Fatal("pane's part did not mark it done")
	}
	a.artCh <- artResult{id: "g", b: b, extras: true, stale: true}
	if a.drainArt(); b.extrasAsked || a.arts["g"] != b {
		t.Fatal("a skipped load must be asked again, keeping the game's art")
	}
}

// Covers on screen load before preloads, newest first in each.
func TestLoadQueueOrder(t *testing.T) {
	q := &loadQueue{}
	var got []string
	for _, j := range []struct {
		now  bool
		name string
	}{{false, "ahead1"}, {true, "now1"}, {false, "ahead2"}, {true, "now2"}} {
		q.push(j.now, func() { got = append(got, j.name) }) // no workers: run below by hand
	}
	for job := q.pop(); job != nil; job = q.pop() {
		job()
	}
	if fmt.Sprint(got) != "[now2 now1 ahead2 ahead1]" {
		t.Fatalf("order %v", got)
	}
}
