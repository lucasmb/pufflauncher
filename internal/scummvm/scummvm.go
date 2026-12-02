// Package scummvm wraps the scummvm command line: finding the binary,
// listing configured targets, detecting games and launching them.
package scummvm

import (
	"bufio"
	"errors"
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

// FindRetroArch returns the retroarch binary: override, then PATH and the usual install locations.
// shortcut: Flatpak RetroArch has no plain binary, users set a wrapper script as the path.
func FindRetroArch(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	if p, err := exec.LookPath("retroarch"); err == nil {
		return p, nil
	}
	if p := firstExisting([]string{"/Applications/RetroArch.app/Contents/MacOS/RetroArch", `C:\RetroArch-Win64\retroarch.exe`}); p != "" {
		return p, nil
	}
	return "", fmt.Errorf("retroarch not found: install it or set its path")
}

// corePaths are where RetroArch installs keep the libretro core named core ("snes9x").
func corePaths(core string) []string {
	home, _ := os.UserHomeDir()
	core += "_libretro"
	return []string{
		filepath.Join(home, ".config/retroarch/cores", core+".so"),
		filepath.Join(home, ".var/app/org.libretro.RetroArch/config/retroarch/cores", core+".so"),
		"/usr/lib/libretro/" + core + ".so", "/usr/lib64/libretro/" + core + ".so",
		"/usr/lib/x86_64-linux-gnu/libretro/" + core + ".so", "/usr/lib/aarch64-linux-gnu/libretro/" + core + ".so",
		filepath.Join(home, "Library/Application Support/RetroArch/cores", core+".dylib"),
		filepath.Join(os.Getenv("APPDATA"), `RetroArch\cores`, core+".dll"), `C:\RetroArch-Win64\cores\` + core + ".dll",
	}
}

// InstalledCores returns the path of each of cores (names like "snes9x") that RetroArch
// has installed, in the order given.
func InstalledCores(cores []string) []string {
	var out []string
	for _, c := range cores {
		if p := firstExisting(corePaths(c)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// FindDOSBox returns the dosbox binary: override, then DOSBox Staging, DOSBox-X or
// DOSBox on PATH, then the macOS apps.
func FindDOSBox(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	for _, n := range []string{"dosbox-staging", "dosbox-x", "dosbox"} {
		if p, err := exec.LookPath(n); err == nil {
			return p, nil
		}
	}
	if p := firstExisting([]string{"/Applications/DOSBox Staging.app/Contents/MacOS/dosbox", "/Applications/dosbox.app/Contents/MacOS/DOSBox"}); p != "" {
		return p, nil
	}
	return "", fmt.Errorf("dosbox not found: install DOSBox Staging or set its path")
}

// RetroArchCommand runs content with the ScummVM libretro core. content is any file in a
// game folder (the core detects the game from that folder) or a .scummvm file naming a target.
func RetroArchCommand(bin, core, content string, extra ...string) *exec.Cmd {
	return exec.Command(bin, append(append([]string{"-L", core}, extra...), content)...)
}

// Titles maps every game id scummvm knows ("sword2:sword2", and plain "sword2") to its
// title, from --list-games; empty if scummvm can't be run.
func Titles(bin string) map[string]string {
	out, _ := exec.Command(bin, "--list-games").Output()
	return parseTitles(out)
}

func parseTitles(out []byte) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		id, title, _ := strings.Cut(line, " ")
		if title = strings.TrimSpace(title); !strings.Contains(id, ":") || title == "" {
			continue
		}
		m[id] = title
		if _, short, _ := strings.Cut(id, ":"); m[short] == "" {
			m[short] = title
		}
	}
	return m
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
	// scummvm exits non-zero when nothing is found, so only the output matters, unless it
	// could not run at all (127: missing binary or shared library, e.g. after a system update).
	out, err := exec.Command(bin, args...).Output()
	var ee *exec.ExitError
	if err != nil && (!errors.As(err, &ee) || ee.ExitCode() == 127) {
		if ee != nil && len(ee.Stderr) > 0 {
			err = fmt.Errorf("%s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("scummvm failed to run: %w", err)
	}
	return Best(parseDetect(string(out), dir)), nil
}

// Columns are padded with 2+ spaces; ids have no spaces but descriptions and paths can.
var detectRow = regexp.MustCompile(`^(\S+:\S+)\s{2,}(.+?)\s{2,}(\S.*)$`)

// parseDetect reads `scummvm --detect --path=dir` output. A description as wide as its
// column leaves one space before the path, so paths are found by dir, which they start with.
func parseDetect(out, dir string) []Match {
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
		id, rest, _ := strings.Cut(line, " ")
		if i := strings.Index(rest, " "+dir); dir != "" && strings.Contains(id, ":") && i >= 0 {
			ms = append(ms, Match{GameID: id, Description: strings.TrimSpace(rest[:i]), Path: rest[i+1:]})
		} else if m := detectRow.FindStringSubmatch(line); m != nil {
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
