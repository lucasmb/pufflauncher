// Command sysart rebuilds the built-in system pictures (internal/theme/systems) from freely
// licensed Wikimedia Commons files listed in picks.txt, and writes their credits.
//
//	go run ./tools/sysart [-picks tools/sysart/picks.txt] [-out internal/theme/systems]
//
// Each file's license is read from Commons: only public domain, CC0, CC BY and CC BY-SA are taken,
// anything else is refused. Needs ImageMagick (magick) and pngquant.
package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const ua = "commons-fetch/1.0" // Wikimedia refuses requests without a User-Agent

type info struct {
	URL, Page, Artist, License, Restrictions string
}

func main() {
	picks := flag.String("picks", "tools/sysart/picks.txt", "list of <picture> = <Commons file>")
	out := flag.String("out", "internal/theme/systems", "folder to write logos/, machines/, controllers/ and CREDITS.md into")
	flag.Parse()
	list, err := readPicks(*picks)
	if err != nil {
		fail(err)
	}
	tmp, err := os.MkdirTemp("", "sysart")
	if err != nil {
		fail(err)
	}
	defer os.RemoveAll(tmp)
	credits := map[string]info{} // by Commons file
	used := map[string][]string{}
	var failed []string
	for _, p := range list {
		in, err := lookup(p.file, strings.HasPrefix(p.dst, "logos/"))
		if err == nil {
			err = allowed(in.License)
		}
		if err == nil {
			err = fetch(in, p.dst, *out, tmp, p.light)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s (%s): %v\n", p.dst, p.file, err)
			failed = append(failed, p.dst)
			continue
		}
		fmt.Println(p.dst, "←", p.file, "·", in.License)
		credits[p.file] = in
		used[p.file] = append(used[p.file], p.dst)
	}
	if err := writeCredits(filepath.Join(*out, "CREDITS.md"), credits, used); err != nil {
		fail(err)
	}
	if len(failed) > 0 {
		fail(fmt.Errorf("%d pictures not made: %s", len(failed), strings.Join(failed, ", ")))
	}
}

type pick struct {
	dst, file string
	light     bool // "| light" after the file
}

func readPicks(path string) ([]pick, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []pick
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		dst, file, ok := strings.Cut(line, " = ")
		if !ok || !strings.HasSuffix(dst, ".png") || strings.Contains(dst, "..") {
			return nil, fmt.Errorf("%s: bad line %q", path, line)
		}
		file, opt, _ := strings.Cut(file, " | ")
		out = append(out, pick{strings.TrimSpace(dst), strings.TrimSpace(file), strings.TrimSpace(opt) == "light"})
	}
	return out, sc.Err()
}

var freeCC = regexp.MustCompile(`^cc[ -]by(-sa)?[ -]\d`)

// allowed refuses every license but public domain, CC0, CC BY and CC BY-SA (no NC/ND, no GFDL-only).
func allowed(lic string) error {
	l := strings.ToLower(lic)
	if strings.HasPrefix(l, "public domain") || strings.HasPrefix(l, "pd") || strings.HasPrefix(l, "cc0") || freeCC.MatchString(l) {
		return nil
	}
	return fmt.Errorf("license %q is not public domain, CC0, CC BY or CC BY-SA", lic)
}

// lookup reads a Commons file's license, author and a rendered PNG/JPEG URL (SVGs come rendered).
func lookup(file string, logo bool) (info, error) {
	width := "960" // photos: room to clear the background before shrinking to 512
	if logo {
		width = "500"
	}
	q := url.Values{"action": {"query"}, "format": {"json"}, "titles": {"File:" + file}, "prop": {"imageinfo"},
		"iiprop": {"url|extmetadata"}, "iiurlwidth": {width}, "iiextmetadatafilter": {"LicenseShortName|Artist|Restrictions"}}
	var r struct {
		Query struct {
			Pages map[string]struct {
				Missing   *string `json:"missing"`
				ImageInfo []struct {
					ThumbURL, URL, DescriptionURL string
					ExtMetadata                   map[string]struct{ Value string }
				}
			}
		}
	}
	b, err := get("https://commons.wikimedia.org/w/api.php?" + q.Encode())
	if err != nil {
		return info{}, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return info{}, err
	}
	for _, p := range r.Query.Pages {
		if p.Missing != nil || len(p.ImageInfo) == 0 {
			return info{}, errors.New("no such file on Commons")
		}
		ii := p.ImageInfo[0]
		m := ii.ExtMetadata
		return info{URL: cmp.Or(ii.ThumbURL, ii.URL), Page: ii.DescriptionURL, License: m["LicenseShortName"].Value,
			Artist: plain(m["Artist"].Value), Restrictions: m["Restrictions"].Value}, nil
	}
	return info{}, errors.New("no answer from Commons")
}

// fetch downloads a picture and writes it as a transparent PNG at most 512 px, quantized.
func fetch(in info, dst, out, tmp string, light bool) error {
	b, err := get(in.URL)
	if err != nil {
		return err
	}
	src := filepath.Join(tmp, "src"+filepath.Ext(in.URL))
	if err := os.WriteFile(src, b, 0o644); err != nil {
		return err
	}
	path := filepath.Join(out, dst)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	args := []string{src}
	if !strings.HasPrefix(dst, "logos/") {
		// Studio photos on white: clear the white touching the edges (a 1 px border joins them all).
		args = append(args, "-alpha", "set", "-compose", "Copy", "-bordercolor", "white", "-border", "1", "-fuzz", "6%",
			"-fill", "none", "-draw", "color 0,0 floodfill", "-shave", "1x1")
	}
	if light { // a black or dark gray logo turns white, to show on dark themes
		args = append(args, "-fuzz", "35%", "-fill", "white", "-opaque", "black")
	}
	args = append(args, "-trim", "+repage", "-resize", "512x512>", path)
	if o, err := exec.Command("magick", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("magick: %v: %s", err, o)
	}
	if o, err := exec.Command("pngquant", "--force", "--output", path, "256", path).CombinedOutput(); err != nil {
		return fmt.Errorf("pngquant: %v: %s", err, o)
	}
	return nil
}

func get(u string) ([]byte, error) {
	for wait := time.Second; ; wait *= 2 {
		time.Sleep(300 * time.Millisecond) // be gentle with Commons
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("User-Agent", ua)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) && wait < 2*time.Minute {
			time.Sleep(wait)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %s", u, resp.Status)
		}
		return b, err
	}
}

func writeCredits(path string, credits map[string]info, used map[string][]string) error {
	var b strings.Builder
	b.WriteString("# Credits for the built-in system pictures\n\n" +
		"Made by `go run ./tools/sysart` from the files listed in `tools/sysart/picks.txt`, all from Wikimedia Commons\n" +
		"under the license shown (shrunk, background cleared, quantized). Console and company names and logos are\n" +
		"trademarks of their owners, shown only to say which system is which; a public-domain logo is free of\n" +
		"copyright, not of trademark. Each picture here is shared under its source's license (CC BY and CC BY-SA\n" +
		"ones under that same license: https://creativecommons.org/licenses/).\n\n| Picture | Commons file | Author | License |\n|---|---|---|---|\n")
	files := make([]string, 0, len(credits))
	for f := range credits {
		files = append(files, f)
	}
	slices.Sort(files)
	for _, f := range files {
		in := credits[f]
		lic := in.License
		if in.Restrictions != "" {
			lic += " (" + in.Restrictions + ")"
		}
		fmt.Fprintf(&b, "| %s | [%s](%s) | %s | %s |\n", strings.Join(used[f], "<br>"), f, in.Page, cell(in.Artist), cell(lic))
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

var tags = regexp.MustCompile(`<[^>]*>`)

// plain strips Commons' HTML from an author field.
func plain(s string) string {
	s = tags.ReplaceAllString(s, "")
	s = strings.NewReplacer("&amp;", "&", "&nbsp;", " ", "&#160;", " ", "&quot;", `"`, "&#039;", "'").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func cell(s string) string { return strings.ReplaceAll(cmp.Or(s, "unknown"), "|", "/") }

func fail(err error) {
	fmt.Fprintln(os.Stderr, "sysart:", err)
	os.Exit(1)
}
