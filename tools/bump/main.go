// Command bump tags the next release version vX.Y.Z and prints it.
//
//	go run ./tools/bump [-part auto|major|minor|patch] [-push | -dry]
//
// auto reads the commits since the last tag (conventional commits):
// "BREAKING CHANGE" or "type!:" → major, "feat:" → minor, anything else → patch.
// With squash merges only the PR title counts; a merge commit's body holds the PR title, which counts too.
// If HEAD is already tagged it prints that tag and does nothing, so re-runs are safe.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

func main() {
	part := flag.String("part", "auto", "auto, major, minor or patch")
	push := flag.Bool("push", false, "push the new tag to origin")
	dry := flag.Bool("dry", false, "only print the next version, don't tag")
	flag.Parse()
	if err := run(*part, *push, *dry); err != nil {
		fmt.Fprintln(os.Stderr, "bump:", err)
		os.Exit(1)
	}
}

func run(part string, push, dry bool) error {
	if cur, _ := git("tag", "--points-at", "HEAD", "--list", "v[0-9]*"); cur != "" {
		fmt.Println(strings.Fields(cur)[0])
		return nil
	}
	// the highest tag, not the nearest ancestor: release tags sit on main's merge commits, which dev doesn't contain
	tags, err := git("tag", "--list", "v[0-9]*", "--sort=-v:refname")
	if err != nil {
		return err
	}
	last := ""
	if f := strings.Fields(tags); len(f) > 0 {
		last = f[0]
	}
	rng := "HEAD"
	if last != "" {
		rng = last + "..HEAD"
	}
	log, err := git("log", "--format=%B%x00", rng)
	if err != nil {
		return err
	}
	v, err := next(last, part, strings.Split(log, "\x00"))
	if err != nil {
		return err
	}
	if dry {
		fmt.Println(v)
		return nil
	}
	if _, err := git("tag", "-a", v, "-m", v); err != nil {
		return err
	}
	if push {
		if _, err := git("push", "origin", v); err != nil {
			return err
		}
	}
	fmt.Println(v)
	return nil
}

var breaking = regexp.MustCompile(`(?m)^\w+(\([^)]*\))?!:|BREAKING[ -]CHANGE`)
var feature = regexp.MustCompile(`(?m)^feat(\([^)]*\))?:`)

// next returns the version after last ("" when there are no tags: the first release is v0.1.0).
func next(last, part string, msgs []string) (string, error) {
	if part == "auto" {
		part = "patch"
		for _, m := range msgs {
			m = strings.TrimSpace(m)
			if breaking.MatchString(m) {
				part = "major"
				break
			}
			if feature.MatchString(m) {
				part = "minor"
			}
		}
	}
	var x, y, z int
	if last == "" {
		if part == "major" {
			return "v1.0.0", nil
		}
		return "v0.1.0", nil
	}
	if _, err := fmt.Sscanf(last, "v%d.%d.%d", &x, &y, &z); err != nil {
		return "", fmt.Errorf("last tag %q is not vX.Y.Z: %w", last, err)
	}
	switch part {
	case "major":
		x, y, z = x+1, 0, 0
	case "minor":
		y, z = y+1, 0
	case "patch":
		z++
	default:
		return "", fmt.Errorf("unknown part %q (auto, major, minor or patch)", part)
	}
	return fmt.Sprintf("v%d.%d.%d", x, y, z), nil
}

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if ee, ok := err.(*exec.ExitError); ok {
		err = fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
	}
	return strings.TrimSpace(string(out)), err
}
