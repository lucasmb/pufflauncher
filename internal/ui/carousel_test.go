package ui

import "testing"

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
