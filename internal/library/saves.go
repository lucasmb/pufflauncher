package library

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lucasmb/pufflauncher/internal/scummvm"
)

// Save is a game's save file, or an emulator's save state of it.
type Save struct {
	State string // a save state's slot: "0", "1"…, or "auto"; "" = the game's own save
	Ext   string // a save's file extension, e.g. ".srm"
	Time  time.Time
}

// SaveFile is a file in RetroArch's save folders.
type SaveFile struct {
	Name string
	Time time.Time
}

// SaveDirs lists the folders RetroArch keeps saves and save states in; a host that knows better replaces it.
var SaveDirs = scummvm.SaveDirs

// SaveFiles lists the files in RetroArch's save folders by name, for Saves.
func SaveFiles() []SaveFile {
	var files []SaveFile
	for _, dir := range SaveDirs() {
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error { // in subfolders by core, if RetroArch sorts them
			if err != nil || d.IsDir() || hasExt(p, []string{".png"}) { // .png: a state's screenshot
				return nil
			}
			if i, err := d.Info(); err == nil {
				files = append(files, SaveFile{d.Name(), i.ModTime()})
			}
			return nil
		})
	}
	slices.SortFunc(files, func(a, b SaveFile) int { return strings.Compare(a.Name, b.Name) })
	return files
}

var stateExt = regexp.MustCompile(`^\.state(\d*|\.auto)$`)

// Saves lists g's saves and save states, newest first: ScummVM's in the game's save folder, and
// those among files (from SaveFiles) RetroArch named after the file it was given.
// shortcut: standalone emulators' own saves, and RetroArch's when it keeps them beside the games, are not
// looked for; and two systems' games whose files have the same name show each other's.
func (l *Library) Saves(g Game, files []SaveFile) []Save {
	var out []Save
	if g.Sys() == ScummVM && (g.Source == FromDir || g.Source == FromArchive) {
		es, _ := os.ReadDir(l.saveDir(g))
		for _, e := range es {
			if i, err := e.Info(); err == nil && !e.IsDir() && e.Name() != "timestamps" { // ScummVM's cloud sync list
				out = append(out, Save{Ext: filepath.Ext(e.Name()), Time: i.ModTime()})
			}
		}
	}
	if stem := l.contentName(g); stem != "" {
		i, _ := slices.BinarySearchFunc(files, stem+".", func(f SaveFile, s string) int { return strings.Compare(f.Name, s) })
		for _, f := range files[i:] {
			ext, ok := strings.CutPrefix(f.Name, stem)
			if !ok || ext[0] != '.' {
				break
			}
			if strings.Contains(ext, " ") { // "Dr" is not "Dr. Mario.srm"
				continue
			}
			s := Save{Ext: ext, Time: f.Time}
			if m := stateExt.FindStringSubmatch(ext); m != nil {
				s.State = cmp.Or(strings.TrimPrefix(m[1], "."), "0")
			}
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b Save) int { return b.Time.Compare(a.Time) })
	return out
}

// contentName is the name, less its extension, of the file RetroArch is given to play g, which it names
// saves after; "" when there is none to tell g by.
func (l *Library) contentName(g Game) string {
	if g.Source == FromCustom || g.Source == FromTarget {
		return ""
	}
	if g.Sys() != DOS || g.Source == FromROM {
		return trimExt(g.Path)
	}
	dir := g.Path
	if g.Source == FromArchive {
		dir = dosRoot(filepath.Join(l.ConfDir, "dos", g.ID))
	}
	start, err := dosStart(dir)
	if err != nil || strings.HasPrefix(strings.ToLower(start), "dosbox") { // dosbox.conf: every game's is named so
		return ""
	}
	return trimExt(start)
}

// saveDir is where ScummVM keeps g's saves.
func (l *Library) saveDir(g Game) string {
	return cmp.Or(g.SavePath, filepath.Join(l.ConfDir, "saves", g.ID))
}

// Resume is the save g can start from when played as o, from its saves (newest first), or nil: with a
// RetroArch core its newest save if that is a numbered save state, with ScummVM its newest save in a slot.
// A state older than the game's own save is never offered: it holds the old save, which RetroArch writes
// back over the newer one when the game is quit. Nor is the auto state: RetroArch loads it only by a
// setting, and --appendconfig would save that setting into its config.
func Resume(g Game, o LaunchOpts, saves []Save) *Save {
	switch {
	case CoreRunner != "" || o.Program != "" || g.Source == FromCustom: // a host's RetroArch (Android) and standalone apps take no save to start from
	case o.Core != "":
		if len(saves) > 0 && saves[0].State != "" && saves[0].State != "auto" {
			return &saves[0]
		}
	case g.Sys() == ScummVM && (g.Source == FromDir || g.Source == FromArchive):
		for _, s := range saves {
			if s.State == "" && SaveSlot(s.Ext) >= 0 {
				return &s
			}
		}
	}
	return nil
}

var slotDigits = regexp.MustCompile(`\d+$`)

// SaveSlot is the slot of a ScummVM save from its file extension (".s03", ".003"), or -1.
func SaveSlot(ext string) int {
	n, err := strconv.Atoi(slotDigits.FindString(ext))
	if err != nil {
		return -1
	}
	return n
}

// resumeArgs are the arguments that start a game from save s: RetroArch's (ra) or ScummVM's.
func resumeArgs(s *Save, ra bool) []string {
	switch {
	case s == nil:
	case ra && s.State != "" && s.State != "auto":
		return []string{"--entryslot=" + s.State}
	case !ra && s.State == "" && SaveSlot(s.Ext) >= 0:
		return []string{"--save-slot=" + strconv.Itoa(SaveSlot(s.Ext))}
	}
	return nil
}
