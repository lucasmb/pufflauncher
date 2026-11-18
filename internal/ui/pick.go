package ui

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

var errNoPicker = errors.New("no folder dialog found (install kdialog or zenity) — type the path instead")

// pickerArgs returns the command that shows the OS folder dialog, or nil if none is installed.
// Native on Windows/macOS; on Linux the KDE or GNOME helper, so we never link GTK ourselves.
func pickerArgs(goos, desktop, title string, has func(string) bool) []string {
	switch goos {
	case "windows":
		return []string{"powershell", "-NoProfile", "-STA", "-Command",
			"Add-Type -AssemblyName System.Windows.Forms; $d = New-Object System.Windows.Forms.FolderBrowserDialog; " +
				"$d.Description = '" + title + "'; if ($d.ShowDialog() -eq 'OK') { $d.SelectedPath }"}
	case "darwin":
		return []string{"osascript", "-e", `POSIX path of (choose folder with prompt "` + title + `")`}
	}
	home, _ := os.UserHomeDir()
	kde := []string{"kdialog", "--title", title, "--getexistingdirectory", home}
	gnome := []string{"zenity", "--file-selection", "--directory", "--title=" + title}
	order := [][]string{gnome, kde}
	if strings.Contains(strings.ToUpper(desktop), "KDE") {
		order = [][]string{kde, gnome}
	}
	for _, c := range order {
		if has(c[0]) {
			return c
		}
	}
	return nil
}

// PickFolder shows the folder dialog; Android sets its own (the system's folder picker).
var PickFolder = pickFolder

// pickFolder blocks until the user picks a folder. Cancel returns "" and no error.
func pickFolder(title string) (string, error) {
	args := pickerArgs(runtime.GOOS, os.Getenv("XDG_CURRENT_DESKTOP"), title, func(p string) bool {
		_, err := exec.LookPath(p)
		return err == nil
	})
	if args == nil {
		return "", errNoPicker
	}
	out, err := exec.Command(args[0], args[1:]...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 { // every helper exits 1 on Cancel
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

// browse opens the folder dialog for an "Add folder" row without blocking the frame loop.
// The window leaves fullscreen meanwhile so the dialog isn't hidden behind it. Caller holds a.mu.
func (a *app) browse(r row) {
	m := &a.menu
	m.picking, m.err = true, ""
	full := ebiten.IsFullscreen()
	go func() {
		if full {
			ebiten.SetFullscreen(false)
		}
		dir, err := PickFolder("Choose a folder")
		if full {
			ebiten.SetFullscreen(true)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		m.picking = false
		switch {
		case errors.Is(err, errNoPicker): // fall back to typing the path
			m.editing, m.editRow, m.buf, m.err = true, r, "", err.Error()
		case err != nil:
			m.err = "Folder dialog failed: " + err.Error()
		case dir != "":
			if err := r.commit(dir); err != nil {
				m.err = err.Error()
			}
		}
	}()
}
