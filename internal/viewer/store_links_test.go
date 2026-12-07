package viewer

import (
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureStderr returns what fn printed there.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = old }()
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	fn()
	_ = w.Close()
	out := <-done
	_ = r.Close()
	return out
}

// TestStoreLinksOutOfTheKatraAreNotPublished is J4: a node linked to a file
// outside, and a type directory linked outside, reach no response and no build.
// A link that stays inside still works.
func TestStoreLinksOutOfTheKatraAreNotPublished(t *testing.T) {
	s := secStore(t)
	outside := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(outside, "key"), "TOP-SECRET-KEY\n")
	write(filepath.Join(outside, "tasks", "2026-01-02-t.md"),
		"---\ntitle: TOP-SECRET-TASK\ndate: 2026-01-02\nstatus: doing\n---\n\nTOP-SECRET-BODY\n")
	write(filepath.Join(s.Dir, "notes", "real.md"), "---\ntitle: Linked inside\ndate: 2026-01-04\n---\n\ninside\n")
	if err := os.RemoveAll(s.TasksDir()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "tasks"), s.TasksDir()); err != nil {
		t.Skipf("symlink: %v", err)
	}
	plantLinks(t, s.EntriesDir(), map[string]string{
		"2026-01-01-x.md":     filepath.Join(outside, "key"),
		"2026-01-03-gone.md":  filepath.Join(outside, "nothing-there"),
		"2026-01-04-alias.md": "../notes/real.md",
	})

	clean := func(t *testing.T, what, body string) {
		t.Helper()
		if strings.Contains(body, "TOP-SECRET") || strings.Contains(body, outside) {
			t.Errorf("%s carries content or a path from outside:\n%s", what, body)
		}
	}
	checkTree := func(t *testing.T, dir string) {
		t.Helper()
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(p)
			clean(t, p, string(b))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	warnings := captureStderr(t, func() {
		bothServers(t, s, func(t *testing.T, h http.Handler, prefix string) {
			paths := []string{prefix, prefix + "data.json"}
			if prefix != "/" {
				paths = append(paths, "/", "/log", "/board", "/roadmap", "/api/hub.json")
			}
			for _, path := range paths {
				w := get(h, path, nil)
				if w.Code != http.StatusOK {
					t.Errorf("%s: got %d %q", path, w.Code, w.Body.String())
				}
				clean(t, path, w.Body.String())
			}
			if body := get(h, prefix+"data.json", nil).Body.String(); !strings.Contains(body, "Linked inside") {
				t.Errorf("a link that stays inside was dropped: %s", body)
			}
		})
		one, all := t.TempDir(), t.TempDir()
		if err := Build(s, one); err != nil {
			t.Fatal(err)
		}
		if err := BuildHub([]HubProject{{ID: "sec", Store: s}}, all); err != nil {
			t.Fatal(err)
		}
		checkTree(t, one)
		checkTree(t, all)
	})

	for _, name := range []string{"entries/2026-01-01-x.md", "entries/2026-01-03-gone.md", "skipped tasks:"} {
		if n := strings.Count(warnings, name); n != 1 {
			t.Errorf("%q warned %d times, want once:\n%s", name, n, warnings)
		}
	}
	clean(t, "warnings", warnings)
}
