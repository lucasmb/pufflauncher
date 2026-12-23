package scummvm

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"
)

// Captured from real `scummvm --detect --recursive --path=/data/Games` output.
const detectOut = `WARNING: Director fallback detection int name: Projector!
Matched game IDs for the hollywood engine: hollywood-win-fallback

GameID                         Description                                                Full Path
------------------------------ ---------------------------------------------------------- ---------------------------------------------------------
director:director              Macromedia Director Game (D8.00/Windows)                   /data/Games/HMonsters-full-iso/MONSTERS
director:director              Macromedia Director Game (D8.00/Windows)                   /data/Games/HMonsters-full-iso/MONSTERS/Monsters
hollywood:hollywood            Hollywood Monsters (1st edition/Windows/Spanish)           /data/Games/HMonsters-full-iso/MONSTERS/Monsters
scumm:comi                     The Curse of Monkey Island (Windows/Spanish)               /data/My Games/comi
`

func TestDetectBest(t *testing.T) {
	got := Best(parseDetect(detectOut, "/data/Games"))
	want := []Match{
		{"hollywood:hollywood", "Hollywood Monsters (1st edition/Windows/Spanish)", "/data/Games/HMonsters-full-iso/MONSTERS/Monsters"},
		{"scumm:comi", "The Curse of Monkey Island (Windows/Spanish)", "/data/My Games/comi"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestDetectWideDescription(t *testing.T) {
	// Captured from a real run: the description fills its column, one space before the path.
	out := "GameID                         Description                                                Full Path\n" +
		"------------------------------ ---------------------------------------------------------- ---------------------------------------------------------\n" +
		"sword1:sword1                  Broken Sword: The Shadow of the Templars (Windows/Spanish) /mnt/pilab/romset/scummvm/Broken Sword 1\n" +
		"bbvs:bbvs                      Beavis and Butt-Head in Virtual Stupidity (Windows/English) /mnt/pilab/romset/scummvm/Beavis/VNM\n"
	got := parseDetect(out, "/mnt/pilab/romset/scummvm")
	want := []Match{
		{"sword1:sword1", "Broken Sword: The Shadow of the Templars (Windows/Spanish)", "/mnt/pilab/romset/scummvm/Broken Sword 1"},
		{"bbvs:bbvs", "Beavis and Butt-Head in Virtual Stupidity (Windows/English)", "/mnt/pilab/romset/scummvm/Beavis/VNM"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestParseTitles(t *testing.T) {
	m := parseTitles([]byte("Game ID                        Full Title\n------ ------\nsword2:sword2                  Broken Sword II: The Smoking Mirror\n"))
	if len(m) != 2 || m["sword2:sword2"] != "Broken Sword II: The Smoking Mirror" || m["sword2"] != m["sword2:sword2"] {
		t.Fatalf("%v", m)
	}
}

func TestFindProgramAppImage(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("AppImages are Linux only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "")
	os.MkdirAll(filepath.Join(home, "Applications"), 0o755)
	img := filepath.Join(home, "Applications", "Dolphin_Emu-2509-x86_64.AppImage")
	os.WriteFile(img, nil, 0o755)
	if got := FindProgram("nothing", "dolphin-emu"); got != img {
		t.Fatalf("got %q", got)
	}
	os.WriteFile(filepath.Join(home, "Applications", "RetroArch-x86_64.AppImage"), nil, 0o644) // not runnable yet
	if got := FindProgram("retroarch", "ares"); got != "" {
		t.Fatalf("matched %q", got)
	}
}

func TestParseSaveDirs(t *testing.T) {
	for cfg, want := range map[string][]string{
		"savefile_directory = \"~/s\"\nsort_savefiles_enable = \"true\"\nsavestate_directory = \"/x/states\"\n": {"/h/s", "/x/states"},
		"savefile_directory = \"default\"\n":                                      {"/c/saves", "/c/states"},
		"savefile_directory = \":\\saves\"\nsavestate_directory = \":\\saves\"\n": {"/c/saves"},
	} {
		if got := parseSaveDirs(cfg, "/c", "/h"); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", cfg, got, want)
		}
	}
}
