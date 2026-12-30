// Command c1cull moves every RAF whose JPEG was deleted in a Capture One
// session to the session's Trash, together with its sidecars.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// move renames a file. Both paths are relative to the session root.
type move struct{ from, to string }

func main() {
	dryRun := flag.Bool("dry-run", false, "print what would be moved without touching the filesystem")
	flag.Parse()
	if flag.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "usage: c1cull [--dry-run]  (run from the session root)")
		os.Exit(2)
	}
	if err := run(".", *dryRun, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "c1cull:", err)
		os.Exit(1)
	}
}

// run plans the moves for the session at root, prints them and, unless dryRun,
// performs them.
func run(root string, dryRun bool, stdout, stderr io.Writer) error {
	found, orphans, err := buildPlan(root)
	if err != nil {
		return err
	}
	moved, failed := 0, 0
	for _, moves := range orphans {
		fmt.Fprintf(stdout, "%s -> %s\n", moves[0].from, moves[0].to)
		for _, m := range moves[1:] {
			fmt.Fprintf(stdout, "  %s -> %s\n", m.from, m.to)
		}
		if dryRun {
			continue
		}
		if err := execute(root, moves); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			failed++
		} else {
			moved++
		}
	}
	fmt.Fprintf(stdout, "RAFs found: %d, orphaned: %d, moved: %d, failed: %d", found, len(orphans), moved, failed)
	if dryRun {
		fmt.Fprint(stdout, " (dry run)")
	}
	fmt.Fprintln(stdout)
	if failed > 0 {
		return fmt.Errorf("%d of %d orphaned RAFs could not be moved", failed, len(orphans))
	}
	return nil
}

// buildPlan checks that root is a session root, then returns the number of
// RAFs in Capture/ and, for each orphaned RAF, its moves: the RAF first, then
// its sidecars. No destination exists already or repeats another one.
func buildPlan(root string) (found int, orphans [][]move, err error) {
	for _, dir := range []string{"Capture", "Trash"} {
		if fi, err := os.Stat(filepath.Join(root, dir)); err != nil || !fi.IsDir() {
			return 0, nil, fmt.Errorf("not a session root: no %s/ directory", dir)
		}
	}
	if dbs, _ := filepath.Glob(filepath.Join(root, "*.cosessiondb")); len(dbs) == 0 {
		return 0, nil, errors.New("not a session root: no .cosessiondb file")
	}

	var rafs []string
	jpegs := map[string]bool{}    // keyed by lowercased path without extension
	xmps := map[string][]string{} // same keys
	capture := filepath.Join(root, "Capture")
	err = filepath.WalkDir(capture, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		switch {
		case p == capture:
			return nil
		case d.IsDir() && (strings.HasPrefix(name, ".") || name == "CaptureOne"):
			return filepath.SkipDir
		case d.IsDir() || strings.HasPrefix(name, "."): // hidden files include ._ AppleDouble files
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		ext := filepath.Ext(rel)
		key := strings.ToLower(strings.TrimSuffix(rel, ext))
		switch strings.ToLower(ext) {
		case ".raf":
			rafs = append(rafs, rel)
		case ".jpg", ".jpeg":
			jpegs[key] = true
		case ".xmp":
			xmps[key] = append(xmps[key], rel)
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	if len(rafs) > 0 && len(jpegs) == 0 {
		return 0, nil, fmt.Errorf("found %d RAFs but no JPEGs in Capture/, refusing to treat them all as rejects", len(rafs))
	}

	taken := map[string]bool{} // lowercased destinations claimed by this run
	for _, raf := range rafs {
		ext := filepath.Ext(raf)
		key := strings.ToLower(strings.TrimSuffix(raf, ext))
		if jpegs[key] {
			continue
		}
		dir, name := filepath.Split(raf)
		base := strings.TrimSuffix(name, ext)

		// Capture One keeps each image's edits in CaptureOne/Settings*/<name>.cos next to it.
		var settings []string
		entries, err := os.ReadDir(filepath.Join(root, dir, "CaptureOne"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, nil, err
		}
		for _, e := range entries {
			s := filepath.Join("CaptureOne", e.Name())
			if e.IsDir() && strings.HasPrefix(e.Name(), "Settings") && exists(filepath.Join(root, dir, s, name+".cos")) {
				settings = append(settings, s)
			}
		}

		for n := 0; ; n++ {
			newBase := base
			if n > 0 {
				newBase += "-" + strconv.Itoa(n)
			}
			moves := []move{{raf, filepath.Join("Trash", newBase+ext)}}
			for _, x := range xmps[key] {
				moves = append(moves, move{x, filepath.Join("Trash", newBase+filepath.Ext(x))})
			}
			for _, s := range settings {
				moves = append(moves, move{filepath.Join(dir, s, name+".cos"), filepath.Join("Trash", s, newBase+ext+".cos")})
			}
			if available(root, moves, taken) {
				for _, m := range moves {
					taken[strings.ToLower(m.to)] = true
				}
				orphans = append(orphans, moves)
				break
			}
		}
	}
	return len(rafs), orphans, nil
}

// available reports whether no destination in moves exists or is taken.
func available(root string, moves []move, taken map[string]bool) bool {
	for _, m := range moves {
		if taken[strings.ToLower(m.to)] || exists(filepath.Join(root, m.to)) {
			return false
		}
	}
	return true
}

// execute performs one orphan's moves, RAF first. It never overwrites a file
// and leaves the sidecars in place if the RAF cannot be moved.
func execute(root string, moves []move) error {
	var errs []error
	for i, m := range moves {
		to := filepath.Join(root, m.to)
		err := os.MkdirAll(filepath.Dir(to), 0o755)
		// shortcut: check-then-rename can race with another process writing to Trash/; fine for a single-user CLI.
		if err == nil && exists(to) {
			err = fmt.Errorf("%s already exists, not overwriting", m.to)
		}
		if err == nil {
			err = os.Rename(filepath.Join(root, m.from), to)
		}
		if err != nil {
			if i == 0 {
				return err
			}
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
