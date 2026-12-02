package library

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// App is a standalone emulator pufflauncher knows how to start, as ES-DE's Linux rules do.
type App struct {
	Name string   // shown in settings and stored in config.toml's `emulators`
	Bins []string // its program on PATH, then the same names as Linux flatpak ids
	Args []string // before the game file
}

var dolphin = App{"Dolphin", []string{"dolphin-emu", "org.DolphinEmu.dolphin-emu"}, []string{"-b", "-e"}}

// Apps are the standalone emulators known per system, best first. Settings offer the ones
// installed; when a system has no RetroArch core installed, auto plays it with the first.
var Apps = map[string][]App{
	"gc":  {dolphin},
	"wii": {dolphin},
	"ps2": {
		{"PCSX2", []string{"pcsx2-qt", "pcsx2", "net.pcsx2.PCSX2"}, []string{"-batch"}},
		{"Play!", []string{"org.purei.Play"}, []string{"--fullscreen", "--disc"}},
	},
	"n64": {
		{"Rosalie's Mupen GUI", []string{"RMG", "com.github.Rosalie241.RMG"}, []string{"--nogui", "-q"}},
		{"simple64", []string{"simple64-gui", "io.github.simple64.simple64"}, []string{"--nogui"}},
		{"Mupen64Plus", []string{"m64p", "io.github.m64p.m64p"}, []string{"--nogui"}},
		{"ares", []string{"ares", "dev.ares.ares"}, []string{"--fullscreen", "--system", "Nintendo 64"}},
	},
	"dreamcast": {
		{"Flycast", []string{"flycast", "org.flycast.Flycast"}, nil},
		{"Redream", []string{"redream"}, nil},
	},
	"psp": {{"PPSSPP", []string{"PPSSPPSDL", "ppsspp", "PPSSPPQt", "org.ppsspp.PPSSPP"}, nil}},
	"switch": {
		{"Eden", []string{"eden", "dev.eden_emu.eden"}, []string{"-f", "-g"}},
		{"Ryujinx", []string{"Ryujinx", "ryujinx", "Ryujinx.Ava", "io.github.ryubing.Ryujinx", "org.ryujinx.Ryujinx"}, nil},
	},
	// Vita3K plays installed games by title id: a game's .psvita file holds it (see GameArg)
	"psvita": {{"Vita3K", []string{"vita3k", "Vita3K"}, []string{"-r"}}},
}

// appOf is the known app of sys named name (as stored in config.toml), if any.
func appOf(sys, name string) (App, bool) {
	i := slices.IndexFunc(Apps[sys], func(a App) bool { return a.Name == name })
	if i < 0 {
		return App{}, false
	}
	return Apps[sys][i], true
}

func isApp(sys, name string) bool { _, ok := appOf(sys, name); return ok }

// FindApp is where app's program is installed, or "".
// shortcut: PATH and Linux flatpaks only; on macOS/Windows set the standalone program's path in settings.
func FindApp(app App) string {
	home, _ := os.UserHomeDir()
	for _, b := range app.Bins {
		if p, err := exec.LookPath(b); err == nil {
			return p
		}
		for _, d := range []string{"/var/lib/flatpak/exports/bin", filepath.Join(home, ".local/share/flatpak/exports/bin")} {
			if p := filepath.Join(d, b); isExec(p) {
				return p
			}
		}
	}
	return ""
}

func isExec(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
}

// InstalledApps are the names of sys's known apps installed here.
func InstalledApps(sys string) (names []string) {
	for _, a := range Apps[sys] {
		if FindApp(a) != "" {
			names = append(names, a.Name)
		}
	}
	return names
}

// appArgs are the arguments a standalone program of sys takes before the game: a known app's,
// matched by its file name, so a typed path to dolphin-emu still gets -b -e.
func appArgs(sys, program string) []string {
	base := strings.TrimSuffix(filepath.Base(program), ".exe")
	for _, a := range Apps[sys] {
		if slices.Contains(a.Bins, base) {
			return a.Args
		}
	}
	return nil
}

// GameArg is what a standalone emulator is given for game file path: the file itself, or for
// PS Vita the title id written in its .psvita file (Vita3K plays games installed in it).
func GameArg(sys, path string) (string, error) {
	if sys != "psvita" {
		return path, nil
	}
	b, err := os.ReadFile(path)
	if id := strings.TrimSpace(string(b)); err != nil || id != "" {
		return id, err
	}
	return "", fmt.Errorf("%s is empty: write the game's title id (as PCSE00000) in it", filepath.Base(path))
}
