// Package scummvm wraps the scummvm command line: finding the binary,
// listing configured targets, detecting games and launching them.
package scummvm

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Find returns the scummvm binary: override, then PATH, then the usual install locations.
func Find(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	if p, err := exec.LookPath("scummvm"); err == nil {
		return p, nil
	}
	var guesses []string
	switch runtime.GOOS {
	case "darwin":
		guesses = []string{"/Applications/ScummVM.app/Contents/MacOS/scummvm"}
	case "windows":
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			if d := os.Getenv(env); d != "" {
				guesses = append(guesses, filepath.Join(d, "ScummVM", "scummvm.exe"))
			}
		}
	}
	if g := firstExisting(guesses); g != "" {
		return g, nil
	}
	return "", fmt.Errorf("scummvm not found: install it or set its path")
}

func firstExisting(paths []string) string {
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// FindRetroArch returns the retroarch binary and its ScummVM libretro core: the overrides,
// then PATH and the usual install locations.
// shortcut: Flatpak RetroArch has no plain binary, users set a wrapper script as the path.
func FindRetroArch(bin, core string) (string, string, error) {
	home, _ := os.UserHomeDir()
	bins, cores := []string{"/Applications/RetroArch.app/Contents/MacOS/RetroArch", `C:\RetroArch-Win64\retroarch.exe`}, []string{
		filepath.Join(home, ".config/retroarch/cores/scummvm_libretro.so"),
		filepath.Join(home, ".var/app/org.libretro.RetroArch/config/retroarch/cores/scummvm_libretro.so"),
		"/usr/lib/libretro/scummvm_libretro.so", "/usr/lib64/libretro/scummvm_libretro.so",
		"/usr/lib/x86_64-linux-gnu/libretro/scummvm_libretro.so", "/usr/lib/aarch64-linux-gnu/libretro/scummvm_libretro.so",
		filepath.Join(home, "Library/Application Support/RetroArch/cores/scummvm_libretro.dylib"),
		filepath.Join(os.Getenv("APPDATA"), `RetroArch\cores\scummvm_libretro.dll`), `C:\RetroArch-Win64\cores\scummvm_libretro.dll`,
	}
	if bin == "" {
		if p, err := exec.LookPath("retroarch"); err == nil {
			bin = p
		} else if bin = firstExisting(bins); bin == "" {
			return "", "", fmt.Errorf("retroarch not found: install it or set its path")
		}
	}
	if core == "" {
		if core = firstExisting(cores); core == "" {
			return "", "", fmt.Errorf("ScummVM core not found: install scummvm_libretro in RetroArch or set its path")
		}
	}
	return bin, core, nil
}

// RetroArchCommand runs content with the ScummVM libretro core. content is any file in a
// game folder (the core detects the game from that folder) or a .scummvm file naming a target.
func RetroArchCommand(bin, core, content string, extra ...string) *exec.Cmd {
	return exec.Command(bin, append(append([]string{"-L", core}, extra...), content)...)
}

// Target is a game already configured in scummvm.ini.
type Target struct {
	Name        string
	Description string `json:"description"`
	EngineID    string `json:"engineId"`
	GameID      string `json:"gameId"`
}

// Targets lists scummvm.ini targets via --list-targets-json.
func Targets(bin string) ([]Target, error) {
	out, err := exec.Command(bin, "--list-targets-json").Output()
	if err != nil {
		return nil, fmt.Errorf("scummvm --list-targets-json: %w", err)
	}
	return parseTargets(out)
}

func parseTargets(out []byte) ([]Target, error) {
	// scummvm may print notices (e.g. "Default config file created") before the JSON.
	if i := bytes.IndexByte(out, '{'); i > 0 {
		out = out[i:]
	}
	var m map[string]Target
	if err := json.Unmarshal(out, &m); err != nil {
		return nil, fmt.Errorf("parse targets: %w", err)
	}
	ts := make([]Target, 0, len(m))
	for name, t := range m {
		t.Name = name
		ts = append(ts, t)
	}
	return ts, nil
}

// Match is one row of `scummvm --detect` output.
type Match struct {
	GameID      string // engine:gameid
	Description string
	Path        string
}

// Detect runs `scummvm --detect` on dir and returns the best match per game folder.
func Detect(bin, dir string, recursive bool) ([]Match, error) {
	args := []string{"--detect", "--path=" + dir}
	if recursive {
		args = append(args, "--recursive")
	}
	// scummvm exits non-zero when nothing is found, so only the output matters.
	out, _ := exec.Command(bin, args...).Output()
	return Best(parseDetect(string(out))), nil
}

// Columns are padded with 2+ spaces; ids have no spaces but descriptions and paths can.
var detectRow = regexp.MustCompile(`^(\S+:\S+)\s{2,}(.+?)\s{2,}(\S.*)$`)

func parseDetect(out string) []Match {
	var ms []Match
	inTable := false
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \r")
		if strings.HasPrefix(line, "GameID ") {
			inTable = true
			continue
		}
		if !inTable {
			continue
		}
		if m := detectRow.FindStringSubmatch(line); m != nil {
			ms = append(ms, Match{GameID: m[1], Description: m[2], Path: m[3]})
		}
	}
	return ms
}

// generic reports matches that are catch-all fallbacks rather than a real game.
func generic(m Match) bool { return m.GameID == "director:director" }

// Best keeps one match per folder (preferring real games over generic fallbacks) and
// drops a folder whose subfolder also matched, since the game lives in the subfolder.
func Best(ms []Match) []Match {
	byPath := map[string]Match{}
	var order []string
	for _, m := range ms {
		cur, seen := byPath[m.Path]
		if !seen {
			order = append(order, m.Path)
		}
		if !seen || (generic(cur) && !generic(m)) {
			byPath[m.Path] = m
		}
	}
	var res []Match
	for _, p := range order {
		m := byPath[p]
		shadowed := false
		for _, q := range order {
			if q != p && strings.HasPrefix(q, p+string(filepath.Separator)) && (generic(m) || !generic(byPath[q])) {
				shadowed = true
				break
			}
		}
		if !shadowed {
			res = append(res, m)
		}
	}
	return res
}

// Command builds the scummvm command for a configured target.
func TargetCommand(bin, target string, extra ...string) *exec.Cmd {
	return exec.Command(bin, append(extra, target)...)
}

// PathCommand builds the scummvm command for a game folder. gameID may be "" to auto-detect.
func PathCommand(bin, dir, gameID, savePath string, extra ...string) *exec.Cmd {
	args := []string{"--path=" + dir}
	if savePath != "" {
		args = append(args, "--savepath="+savePath)
	}
	args = append(args, extra...)
	if gameID != "" {
		args = append(args, gameID)
	} else {
		args = append(args, "--auto-detect")
	}
	return exec.Command(bin, args...)
}
