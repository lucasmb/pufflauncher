package main

import "testing"

func TestNext(t *testing.T) {
	for _, c := range []struct {
		last, part string
		msgs       []string
		want       string
	}{
		{"", "auto", []string{"fix: x"}, "v0.1.0"},
		{"", "major", nil, "v1.0.0"},
		{"v1.2.3", "auto", []string{"fix: x", "chore: y"}, "v1.2.4"},
		{"v1.2.3", "auto", []string{"fix: x", "feat(ui): shelf"}, "v1.3.0"},
		{"v1.2.3", "auto", []string{"feat!: new config"}, "v2.0.0"},
		{"v1.2.3", "auto", []string{"fix: x\n\nBREAKING CHANGE: dirs moved"}, "v2.0.0"},
		{"v1.2.3", "auto", []string{"Merge feature into main"}, "v1.2.4"},
		{"v1.2.3", "auto", []string{"Merge pull request #3 from x/dev\n\nfeat: shelf"}, "v1.3.0"},
		{"v1.2.3", "minor", []string{"feat!: ignored"}, "v1.3.0"},
	} {
		if got, err := next(c.last, c.part, c.msgs); err != nil || got != c.want {
			t.Errorf("next(%q, %q, %q) = %q, %v; want %q", c.last, c.part, c.msgs, got, err, c.want)
		}
	}
	if _, err := next("1.2", "patch", nil); err == nil {
		t.Error("bad tag accepted")
	}
	if _, err := next("v1.2.3", "huge", nil); err == nil {
		t.Error("bad part accepted")
	}
}
