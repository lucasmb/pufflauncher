package library

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// A game gets the saves and states named after its file, newest first, and not those of a game
// whose name only starts the same.
func TestSaves(t *testing.T) {
	dir := t.TempDir()
	at := time.Unix(1_700_000_000, 0)
	for i, f := range []string{"Snes9x/Mario.srm", "Snes9x/Mario.state", "Snes9x/Mario.state2", "Snes9x/Mario.state.auto", "Snes9x/Mario.state.png",
		"Snes9x/Mario. 3 (USA).srm", "Snes9x/Mario 2.srm", "Snes9x/Mario-x.srm", "DOSBox-pure/ALONE3.pure.zip", "DOSBox-pure/dosbox.pure.zip"} {
		p := filepath.Join(dir, "saves", f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
		os.Chtimes(p, at, at.Add(time.Duration(i)*time.Hour))
	}
	for _, f := range []string{"conf/saves/sword2/sword2.000", "conf/saves/sword2/timestamps", "dos/Alone 3/ALONE3.BAT", "dos/Dune/dosbox.conf"} {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755)
		os.WriteFile(filepath.Join(dir, f), nil, 0o644)
	}
	defer func(f func() []string) { SaveDirs = f }(SaveDirs)
	SaveDirs = func() []string { return []string{filepath.Join(dir, "saves"), filepath.Join(dir, "none")} }
	files, l := SaveFiles(), &Library{ConfDir: filepath.Join(dir, "conf")}
	for _, c := range []struct {
		g    Game
		want []string
	}{
		{Game{System: SNES, Source: FromROM, Path: "/r/Mario.sfc"}, []string{"auto", "2", "0", ".srm"}},
		{Game{System: SNES, Source: FromROM, Path: "/r/Mario. 3 (USA).zip"}, []string{".srm"}},
		{Game{System: SNES, Source: FromROM, Path: "/r/Zelda.sfc"}, nil},
		{Game{System: DOS, Source: FromDir, Path: filepath.Join(dir, "dos/Alone 3")}, []string{".pure.zip"}},
		{Game{System: DOS, Source: FromDir, Path: filepath.Join(dir, "dos/Dune")}, nil},
		{Game{ID: "sword2", System: ScummVM, Source: FromDir, Path: "/r/sword2"}, []string{".000"}},
	} {
		var got []string
		for _, s := range l.Saves(c.g, files) {
			if s.State != "" {
				got = append(got, s.State)
			} else {
				got = append(got, s.Ext)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.g.Path, got, c.want)
		}
	}
}

// A game resumes from its newest numbered state with a core, never from one older than its own save,
// and from its newest slot with ScummVM; the command gets the matching argument.
func TestResume(t *testing.T) {
	at := time.Unix(1_700_000_000, 0)
	rom := Game{ID: "m", System: "snes", Source: FromROM, Path: "/roms/snes/Mario.sfc"}
	core := LaunchOpts{RetroArch: "retroarch", Core: "snes9x.so"}
	state2, srm := Save{State: "2", Time: at.Add(time.Hour)}, Save{Ext: ".srm", Time: at}
	if s := Resume(rom, core, []Save{state2, srm}); s == nil || s.State != "2" {
		t.Fatalf("newest state: got %+v", s)
	}
	newer := srm
	newer.Time = at.Add(2 * time.Hour)
	for name, saves := range map[string][]Save{"older than the save": {newer, state2}, "auto": {{State: "auto", Time: at}}, "none": nil} {
		if s := Resume(rom, core, saves); s != nil {
			t.Errorf("%s: offered %+v", name, s)
		}
	}
	if s := Resume(rom, LaunchOpts{Program: "snes9x-gtk"}, []Save{state2}); s != nil {
		t.Errorf("standalone app: offered %+v", s)
	}
	o := core
	o.Resume = &state2
	cmd, _, err := (&Library{}).Command("", &rom, o)
	if err != nil || !slices.Contains(cmd.Args, "--entryslot=2") || cmd.Args[len(cmd.Args)-1] != rom.Path {
		t.Fatalf("command %v, %v", cmd, err)
	}

	scumm := Game{ID: "s", System: ScummVM, Source: FromDir, Path: "/games/monkey"}
	saves := []Save{{Ext: ".txt", Time: at.Add(time.Hour)}, {Ext: ".s03", Time: at}, {Ext: ".s01", Time: at.Add(-time.Hour)}}
	if s := Resume(scumm, LaunchOpts{}, saves); s == nil || SaveSlot(s.Ext) != 3 {
		t.Fatalf("scummvm: got %+v", s)
	}
	if got := resumeArgs(&saves[1], false); !slices.Equal(got, []string{"--save-slot=3"}) {
		t.Fatalf("scummvm args %v", got)
	}
}
