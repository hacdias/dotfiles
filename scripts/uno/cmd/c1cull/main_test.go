package main

import (
	"bytes"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setup creates a session root with Capture/, Trash/, S.cosessiondb and the
// given files. Each file contains its own path, so moves can be traced.
func setup(t *testing.T, files ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"Capture", "Trash"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range append([]string{"S.cosessiondb"}, files...) {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// tree maps each file under root to its content.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestRun(t *testing.T) {
	tests := []struct {
		name    string
		files   []string
		moves   map[string]string // from -> to
		wantErr string
	}{{
		name:  "matched pairs",
		files: []string{"Capture/DSCF0001.RAF", "Capture/DSCF0001.JPG", "Capture/DSCF0002.RAF", "Capture/DSCF0002.JPG"},
	}, {
		name:  "orphans",
		files: []string{"Capture/DSCF0001.RAF", "Capture/DSCF0001.JPG", "Capture/DSCF0002.RAF", "Capture/DSCF0003.RAF"},
		moves: map[string]string{
			"Capture/DSCF0002.RAF": "Trash/DSCF0002.RAF",
			"Capture/DSCF0003.RAF": "Trash/DSCF0003.RAF",
		},
	}, {
		name: "mixed case",
		files: []string{
			"Capture/DSCF0001.raf", "Capture/dscf0001.JPG",
			"Capture/DSCF0002.RAF", "Capture/DSCF0002.Jpeg",
			"Capture/DSCF0003.Raf", "Capture/DSCF0003.Xmp",
		},
		moves: map[string]string{
			"Capture/DSCF0003.Raf": "Trash/DSCF0003.Raf",
			"Capture/DSCF0003.Xmp": "Trash/DSCF0003.Xmp",
		},
	}, {
		name: "same name in subfolders",
		files: []string{
			"Capture/a/DSCF0001.RAF", "Capture/a/DSCF0001.JPG",
			"Capture/b/DSCF0001.RAF",
			"Capture/c/DSCF0001.RAF",
		},
		moves: map[string]string{
			"Capture/b/DSCF0001.RAF": "Trash/DSCF0001.RAF",
			"Capture/c/DSCF0001.RAF": "Trash/DSCF0001-1.RAF",
		},
	}, {
		name: "hidden and ._ files",
		files: []string{
			"Capture/DSCF0001.RAF", "Capture/DSCF0001.JPG",
			"Capture/._DSCF0001.RAF", "Capture/.DSCF0002.RAF", "Capture/.hidden/DSCF0003.RAF",
		},
	}, {
		name: "CaptureOne directories skipped",
		files: []string{
			"Capture/DSCF0001.RAF", "Capture/DSCF0001.JPG",
			"Capture/CaptureOne/DSCF0002.RAF", "Capture/a/CaptureOne/Cache/DSCF0003.RAF",
		},
	}, {
		name: "sidecars",
		files: []string{
			"Capture/DSCF0001.RAF", "Capture/DSCF0001.JPG", "Capture/DSCF0001.xmp",
			"Capture/CaptureOne/Settings153/DSCF0001.RAF.cos",
			"Capture/DSCF0002.RAF", "Capture/DSCF0002.XMP",
			"Capture/CaptureOne/Settings153/DSCF0002.RAF.cos",
			"Capture/CaptureOne/Settings131/DSCF0002.RAF.cos",
			"Capture/CaptureOne/Cache/Proxies/DSCF0002.RAF.cop",
		},
		moves: map[string]string{
			"Capture/DSCF0002.RAF":                            "Trash/DSCF0002.RAF",
			"Capture/DSCF0002.XMP":                            "Trash/DSCF0002.XMP",
			"Capture/CaptureOne/Settings153/DSCF0002.RAF.cos": "Trash/CaptureOne/Settings153/DSCF0002.RAF.cos",
			"Capture/CaptureOne/Settings131/DSCF0002.RAF.cos": "Trash/CaptureOne/Settings131/DSCF0002.RAF.cos",
		},
	}, {
		name: "collisions with existing files",
		files: []string{
			"Trash/DSCF0001.RAF",
			"Trash/DSCF0002.RAF", "Trash/DSCF0002-1.RAF",
			"Trash/CaptureOne/Settings153/DSCF0003.RAF.cos",
			"Capture/DSCF0000.RAF", "Capture/DSCF0000.JPG",
			"Capture/DSCF0001.RAF",
			"Capture/DSCF0002.RAF",
			"Capture/DSCF0003.RAF", "Capture/DSCF0003.xmp",
			"Capture/CaptureOne/Settings153/DSCF0003.RAF.cos",
		},
		moves: map[string]string{
			"Capture/DSCF0001.RAF":                            "Trash/DSCF0001-1.RAF",
			"Capture/DSCF0002.RAF":                            "Trash/DSCF0002-2.RAF",
			"Capture/DSCF0003.RAF":                            "Trash/DSCF0003-1.RAF",
			"Capture/DSCF0003.xmp":                            "Trash/DSCF0003-1.xmp",
			"Capture/CaptureOne/Settings153/DSCF0003.RAF.cos": "Trash/CaptureOne/Settings153/DSCF0003-1.RAF.cos",
		},
	}, {
		name: "collisions within one run",
		files: []string{
			"Capture/DSCF0000.RAF", "Capture/DSCF0000.JPG",
			"Capture/a/DSCF0001.RAF", "Capture/a/DSCF0001.xmp",
			"Capture/a/CaptureOne/Settings153/DSCF0001.RAF.cos",
			"Capture/b/DSCF0001.RAF", "Capture/b/DSCF0001.xmp",
			"Capture/b/CaptureOne/Settings153/DSCF0001.RAF.cos",
		},
		moves: map[string]string{
			"Capture/a/DSCF0001.RAF":                            "Trash/DSCF0001.RAF",
			"Capture/a/DSCF0001.xmp":                            "Trash/DSCF0001.xmp",
			"Capture/a/CaptureOne/Settings153/DSCF0001.RAF.cos": "Trash/CaptureOne/Settings153/DSCF0001.RAF.cos",
			"Capture/b/DSCF0001.RAF":                            "Trash/DSCF0001-1.RAF",
			"Capture/b/DSCF0001.xmp":                            "Trash/DSCF0001-1.xmp",
			"Capture/b/CaptureOne/Settings153/DSCF0001.RAF.cos": "Trash/CaptureOne/Settings153/DSCF0001-1.RAF.cos",
		},
	}, {
		name:    "no JPEGs",
		files:   []string{"Capture/DSCF0001.RAF", "Capture/DSCF0002.RAF"},
		wantErr: "no JPEGs",
	}, {
		name: "empty session",
	}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := setup(t, tc.files...)
			want := tree(t, root)
			for from, to := range tc.moves {
				want[to] = want[from]
				delete(want, from)
			}
			err := run(root, false, io.Discard, io.Discard)
			if (err != nil) != (tc.wantErr != "") || err != nil && !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("run() error = %v, want %q", err, tc.wantErr)
			}
			if got := tree(t, root); !maps.Equal(got, want) {
				t.Errorf("files after run:\n got %v\nwant %v", got, want)
			}
		})
	}
}

func TestNotSessionRoot(t *testing.T) {
	for _, missing := range []string{"Capture", "Trash", "S.cosessiondb"} {
		t.Run(missing, func(t *testing.T) {
			root := setup(t, "Capture/DSCF0001.RAF", "Capture/DSCF0002.JPG")
			if err := os.RemoveAll(filepath.Join(root, missing)); err != nil {
				t.Fatal(err)
			}
			want := tree(t, root)
			err := run(root, false, io.Discard, io.Discard)
			if err == nil || !strings.Contains(err.Error(), "not a session root") {
				t.Fatalf("run() error = %v, want not a session root", err)
			}
			if got := tree(t, root); !maps.Equal(got, want) {
				t.Errorf("files changed:\n got %v\nwant %v", got, want)
			}
		})
	}
}

func TestDryRun(t *testing.T) {
	root := setup(t,
		"Trash/DSCF0001.RAF",
		"Capture/a/DSCF0001.RAF", "Capture/a/DSCF0001.xmp",
		"Capture/a/CaptureOne/Settings153/DSCF0001.RAF.cos",
		"Capture/b/DSCF0001.RAF",
		"Capture/b/DSCF0002.RAF", "Capture/b/DSCF0002.JPG",
	)
	before := tree(t, root)

	var dry bytes.Buffer
	if err := run(root, true, &dry, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, root); !maps.Equal(got, before) {
		t.Errorf("dry run changed files:\n got %v\nwant %v", got, before)
	}
	plan := `Capture/a/DSCF0001.RAF -> Trash/DSCF0001-1.RAF
  Capture/a/DSCF0001.xmp -> Trash/DSCF0001-1.xmp
  Capture/a/CaptureOne/Settings153/DSCF0001.RAF.cos -> Trash/CaptureOne/Settings153/DSCF0001-1.RAF.cos
Capture/b/DSCF0001.RAF -> Trash/DSCF0001-2.RAF
`
	if want := plan + "RAFs found: 3, orphaned: 2, moved: 0, failed: 0 (dry run)\n"; dry.String() != want {
		t.Errorf("dry run output:\n%s\nwant:\n%s", dry.String(), want)
	}

	var real bytes.Buffer
	if err := run(root, false, &real, io.Discard); err != nil {
		t.Fatal(err)
	}
	if want := plan + "RAFs found: 3, orphaned: 2, moved: 2, failed: 0\n"; real.String() != want {
		t.Errorf("real run output:\n%s\nwant:\n%s", real.String(), want)
	}
}

func TestMoveFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	root := setup(t, "Capture/DSCF0000.JPG", "Capture/a/DSCF0001.RAF", "Capture/b/DSCF0002.RAF")
	locked := filepath.Join(root, "Capture/a")
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })

	var out, errOut bytes.Buffer
	if err := run(root, false, &out, &errOut); err == nil {
		t.Fatal("run() error = nil, want failure")
	}
	if !strings.Contains(out.String(), "orphaned: 2, moved: 1, failed: 1") {
		t.Errorf("summary = %q", out.String())
	}
	if !strings.Contains(errOut.String(), "DSCF0001.RAF") {
		t.Errorf("stderr = %q, want the failed RAF", errOut.String())
	}
	got := tree(t, root)
	if got["Trash/DSCF0002.RAF"] != "Capture/b/DSCF0002.RAF" || got["Capture/a/DSCF0001.RAF"] != "Capture/a/DSCF0001.RAF" {
		t.Errorf("files after run: %v", got)
	}
}
