package ui

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/lucasmb/pufflauncher/internal/config"
	"github.com/lucasmb/pufflauncher/internal/scrape"
)

// uiText is every text the UI translates: the string literals given to tr, trf and n.
func uiText(t *testing.T) map[string]bool {
	files, _ := filepath.Glob("*.go")
	keys := map[string]bool{}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(af, func(nd ast.Node) bool {
			c, ok := nd.(*ast.CallExpr)
			if !ok || len(c.Args) == 0 {
				return true
			}
			if id, ok := c.Fun.(*ast.Ident); !ok || id.Name != "tr" && id.Name != "trf" && id.Name != "n" {
				return true
			}
			lit, ok := c.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true // tr(variable): its text is marked with n where it is made
			}
			s, _ := strconv.Unquote(lit.Value)
			if s != strings.TrimSpace(s) {
				t.Errorf("%s: %q: translate whole sentences (trf with %%s), not pieces with spaces at their ends", fset.Position(lit.Pos()), s)
			}
			keys[s] = true
			return true
		})
	}
	// shown through tr, made in other packages
	for _, e := range scrape.Extras {
		keys[e.Label] = true
	}
	for _, p := range config.ProviderNames {
		if why := scrape.NotReady(config.Scrapers{}, p); why != "" {
			keys[why] = true
		}
	}
	keys[errNoPicker.Error()] = true
	return keys
}

// Every built-in language translates all of the UI's text, and nothing it no longer has,
// keeping each text's %-verbs. A failure lists what to add, ready to paste into the file.
func TestLanguagesComplete(t *testing.T) {
	keys := uiText(t)
	if len(keys) < 100 {
		t.Fatalf("only %d texts found", len(keys))
	}
	files, _ := fs.Glob(builtinLangs, "lang/*.toml")
	if len(files) == 0 {
		t.Fatal("no built-in languages")
	}
	for _, f := range files {
		var l langFile
		if _, err := toml.DecodeFS(builtinLangs, f, &l); err != nil {
			t.Fatal(err)
		}
		missing := map[string]string{}
		for k := range keys {
			if l.Text[k] == "" {
				missing[k] = ""
			}
		}
		if len(missing) > 0 {
			var b bytes.Buffer
			toml.NewEncoder(&b).Encode(missing)
			t.Errorf("%s lacks %d texts; add them under [text]:\n%s", f, len(missing), b.String())
		}
		var stale []string
		for k, v := range l.Text {
			if !keys[k] {
				stale = append(stale, k)
			}
			if !slices.Equal(verbs.FindAllString(k, -1), verbs.FindAllString(v, -1)) {
				t.Errorf("%s: %q → %q: keep the %%-verbs of the English text, in order", f, k, v)
			}
			for _, key := range hintKeys.FindAllString(k, -1) {
				if !hintKeys.MatchString(v) || !strings.Contains(v, key) {
					t.Errorf("%s: %q → %q: keep the key name %q, it is shown as its icon", f, k, v, key)
				}
			}
		}
		if len(stale) > 0 {
			t.Errorf("%s has texts the UI no longer shows: %q", f, stale)
		}
		if l.Name == "" {
			t.Errorf("%s has no name", f)
		}
	}
}

// A language switches tr and trf, and English (or one with no file) switches back.
func TestSetLanguage(t *testing.T) {
	defer langText.Store(nil)
	if got := setLanguage("es", ""); got != "es" || tr("Settings") == "Settings" || trf("Found %d games", 3) == "Found 3 games" {
		t.Fatalf("es: %q, %q, %q", got, tr("Settings"), trf("Found %d games", 3))
	}
	if got := setLanguage("xx", ""); got != "en" || tr("Settings") != "Settings" {
		t.Fatalf("xx: %q, %q", got, tr("Settings"))
	}
}

// A user's file in <config>/lang adds a language; a line breaking its %-verbs is skipped.
func TestUserLanguage(t *testing.T) {
	defer langText.Store(nil)
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "lang"), 0o755)
	os.WriteFile(filepath.Join(dir, "lang", "fr.toml"), []byte("name = \"Français\"\n[text]\n\"Settings\" = \"Réglages\"\n\"Found %d games\" = \"%s jeux trouvés\"\n"), 0o644)
	codes, names := languages(dir)
	if !slices.Equal(codes, []string{"en", "es", "fr"}) || names["fr"] != "Français" {
		t.Fatalf("languages %v %v", codes, names)
	}
	if setLanguage("fr", dir); tr("Settings") != "Réglages" || trf("Found %d games", 2) != "Found 2 games" {
		t.Fatalf("fr: %q, %q", tr("Settings"), trf("Found %d games", 2))
	}
}
