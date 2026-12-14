package ui

import (
	"cmp"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/BurntSushi/toml"
)

// Translations: the UI's English text is the key, looked up in a language file
// (lang/<code>.toml, see docs/TRANSLATING.md); text a file lacks stays English.

//go:embed lang/*.toml
var builtinLangs embed.FS

// langFile is a translation: the language's own name and its text by English text.
type langFile struct {
	Name string            `toml:"name"`
	Text map[string]string `toml:"text"`
}

// langText is the language in use, by English text; nil is English. Read by the scan, scrape
// and launch goroutines too, hence atomic.
var langText atomic.Pointer[map[string]string]

// tr is s in the language in use.
func tr(s string) string {
	if m := langText.Load(); m != nil {
		if t := (*m)[s]; t != "" {
			return t
		}
	}
	return s
}

// trf is fmt.Sprintf of format in the language in use.
func trf(format string, args ...any) string { return fmt.Sprintf(tr(format), args...) }

// n marks s for translation where it is shown (tr) but not here, as in a table built at start.
func n(s string) string { return s }

// langFiles are where language files are looked for: the built-in ones, then <config>/lang,
// whose files add languages or replace a built-in one's text line by line.
func langFiles(confDir string) map[string][]fs.FS {
	out := map[string][]fs.FS{}
	add := func(fsys fs.FS, dir string) {
		es, _ := fs.ReadDir(fsys, dir) // no folder: no languages there
		for _, e := range es {
			if code, ok := strings.CutSuffix(e.Name(), ".toml"); ok && !e.IsDir() {
				sub, _ := fs.Sub(fsys, dir)
				out[code] = append(out[code], sub)
			}
		}
	}
	add(builtinLangs, "lang")
	if confDir != "" {
		add(os.DirFS(confDir), "lang")
	}
	return out
}

// loadLang reads language code from its files, later ones over earlier ones. A translation
// whose %-verbs differ from its English text's is dropped: it would print garbage.
func loadLang(code string, files []fs.FS) (langFile, error) {
	l := langFile{Text: map[string]string{}}
	for _, fsys := range files {
		var f langFile
		if _, err := toml.DecodeFS(fsys, code+".toml", &f); err != nil {
			return l, fmt.Errorf("language %s: %w", code, err)
		}
		l.Name = cmp.Or(f.Name, l.Name)
		for k, v := range f.Text {
			if !slices.Equal(verbs.FindAllString(k, -1), verbs.FindAllString(v, -1)) {
				slog.Warn("translation dropped: its %-verbs differ from the English text's", "lang", code, "text", k)
				continue
			}
			l.Text[k] = v
		}
	}
	return l, nil
}

// verbs finds fmt's %-verbs ("%d", "%.0f%%"); a translation must keep them, in order.
var verbs = regexp.MustCompile(`%[-+# 0]*[0-9.]*[a-zA-Z%]`)

// languages are the codes there are files for, "en" (built in, no file) first, with their names.
func languages(confDir string) (codes []string, names map[string]string) {
	names = map[string]string{"en": "English"}
	for code, files := range langFiles(confDir) {
		l, err := loadLang(code, files)
		if err != nil {
			slog.Warn("language file", "err", err)
			continue
		}
		codes, names[code] = append(codes, code), cmp.Or(l.Name, code)
	}
	slices.Sort(codes)
	return append([]string{"en"}, slices.DeleteFunc(codes, func(c string) bool { return c == "en" })...), names
}

// setLanguage switches the UI to code ("" = the system's, from LC_ALL, LC_MESSAGES or
// LANG; "en" or an unknown code = English) and returns the code in use.
func setLanguage(code, confDir string) string {
	if code == "" {
		code = systemLanguage()
	}
	files := langFiles(confDir)[code]
	if len(files) == 0 {
		langText.Store(nil)
		return "en"
	}
	l, err := loadLang(code, files)
	if err != nil {
		slog.Warn("language file", "err", err)
		langText.Store(nil)
		return "en"
	}
	langText.Store(&l.Text)
	return code
}

// systemLanguage is the language the environment asks for ("es_AR.UTF-8" → "es"), else "en".
// shortcut: Windows, macOS and Android set none of these, so they start in English; pick the language in settings there.
func systemLanguage() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if s := os.Getenv(v); s != "" && s != "C" && s != "POSIX" {
			code, _, _ := strings.Cut(s, "_")
			code, _, _ = strings.Cut(code, ".")
			return strings.ToLower(code)
		}
	}
	return "en"
}
