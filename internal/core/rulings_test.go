package core

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestLinkedKatraMustStayInItsDirectory: a clone whose katra/ points at the
// katra next door is refused; a link that stays below its directory is not.
func TestLinkedKatraMustStayInItsDirectory(t *testing.T) {
	base := t.TempDir()
	if _, err := InitStore(filepath.Join(base, "other", "katra"), "Theirs"); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(base, "clone")
	if err := os.MkdirAll(clone, 0o755); err != nil {
		t.Fatal(err)
	}
	link(t, "../other/katra", filepath.Join(clone, "katra"))
	for _, start := range []string{clone, filepath.Join(clone, "katra")} {
		if _, err := FindStore(start); !errors.Is(err, ErrLinkedStore) {
			t.Errorf("FindStore(%s) = %v, want ErrLinkedStore", start, err)
		}
	}
	if _, err := InitStore(filepath.Join(clone, "katra"), "x"); !errors.Is(err, ErrLinkedStore) {
		t.Errorf("InitStore = %v, want ErrLinkedStore", err)
	}

	own := filepath.Join(base, "own")
	if _, err := InitStore(filepath.Join(own, "data", "log"), "Mine"); err != nil {
		t.Fatal(err)
	}
	link(t, filepath.Join("data", "log"), filepath.Join(own, "katra"))
	if s, err := FindStore(own); err != nil || s.Config.Title != "Mine" {
		t.Errorf("a link below its own directory: %v, %v", s, err)
	}
}

// TestSpecOutsideTheRepoSaysNothing: the answer is the same whether or not the
// file is there.
func TestSpecOutsideTheRepoSaysNothing(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(base, "there"), "x")
	put(t, filepath.Join(repo, "in.md"), "x")
	link(t, filepath.Join(base, "there"), filepath.Join(repo, "out-link"))
	link(t, "../nothing", filepath.Join(repo, "gone-link"))
	link(t, base, filepath.Join(repo, "dir-link"))
	link(t, "in.md", filepath.Join(repo, "in-link"))

	for ref, want := range map[string]string{
		"../there":         "outside",
		"../nothing":       "outside",
		"docs/../../there": "outside",
		"/etc/passwd":      "outside",
		"out-link":         "outside",
		"gone-link":        "outside",
		"dir-link/there":   "outside",
		"dir-link/nothing": "outside",
		"in.md":            "file",
		"in-link":          "file",
		"docs/../in.md":    "file",
		"docs/nothing.md":  "",
	} {
		if kind, _ := ResolveSpec(nil, repo, ref); kind != want {
			t.Errorf("ResolveSpec(%q) = %q, want %q", ref, kind, want)
		}
	}
}

// TestImportRefusesExternalMedia: the read opt-in does not permit writing.
func TestImportRefusesExternalMedia(t *testing.T) {
	s, outside := linkStore(t)
	s.AllowExternalMedia = true
	link(t, outside, s.MediaDir())
	src := filepath.Join(t.TempDir(), "a.txt")
	put(t, src, "x")
	if ref, err := s.ImportMedia(src, ""); err == nil {
		t.Errorf("imported as %q", ref)
	}
	if ents, err := os.ReadDir(outside); err != nil || len(ents) != 0 {
		t.Errorf("written outside: %v, %v", ents, err)
	}
}
