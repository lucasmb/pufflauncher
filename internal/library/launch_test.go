package library

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCommandArgs(t *testing.T) {
	l := &Library{ConfDir: t.TempDir()}
	o := LaunchOpts{Extra: []string{"--fullscreen"}}

	g := &Game{ID: "dig", Source: FromTarget, Path: "dig-es", Args: []string{"--aspect-ratio"}}
	cmd, _, err := l.Command("scummvm", g, o)
	if err != nil || !reflect.DeepEqual(cmd.Args[1:], []string{"--fullscreen", "--aspect-ratio", "dig-es"}) {
		t.Fatalf("target: %v %v", cmd.Args, err)
	}

	g = &Game{ID: "monsters", Source: FromDir, Path: "/games/m", GameID: "hollywood:hollywood"}
	cmd, _, err = l.Command("scummvm", g, o)
	want := []string{"--path=/games/m", "--savepath=" + filepath.Join(l.ConfDir, "saves", "monsters"), "--fullscreen", "hollywood:hollywood"}
	if err != nil || !reflect.DeepEqual(cmd.Args[1:], want) {
		t.Fatalf("dir: %v %v", cmd.Args, err)
	}
}

func TestArtKey(t *testing.T) {
	for name, want := range map[string]string{
		"The Dig (Spanish)": "dig", "Dig, The": "dig", "Phantasmagoria2": "phantasmagoria-2",
		"The Curse of Monkey Island (Windows/English)": "curse-of-monkey-island",
	} {
		if got := ArtKey(name); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}

func TestRetroArchCommand(t *testing.T) {
	game := t.TempDir()
	os.Mkdir(filepath.Join(game, "sub"), 0o755)
	os.WriteFile(filepath.Join(game, "MONKEY.000"), nil, 0o644)
	l := &Library{ConfDir: t.TempDir(), CacheDir: t.TempDir()}
	o := LaunchOpts{Extra: []string{"--fullscreen"}, RetroArch: "retroarch", Core: "core.so"}

	cmd, _, err := l.Command("", &Game{ID: "m", Source: FromDir, Path: game, Args: []string{"--aspect-ratio"}}, o)
	if want := []string{"-L", "core.so", "--fullscreen", filepath.Join(game, "MONKEY.000")}; err != nil || !reflect.DeepEqual(cmd.Args[1:], want) {
		t.Fatalf("dir: %v %v", cmd.Args, err)
	}

	cmd, _, err = l.Command("", &Game{ID: "d", Source: FromTarget, Path: "dig-es"}, o)
	hook := filepath.Join(l.CacheDir, "retroarch", "dig-es.scummvm")
	if b, _ := os.ReadFile(hook); err != nil || string(b) != "dig-es" || cmd.Args[len(cmd.Args)-1] != hook {
		t.Fatalf("target: %v %v %q", cmd.Args, err, b)
	}
}
