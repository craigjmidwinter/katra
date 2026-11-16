package viewer

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/craigjmidwinter/katra/internal/core"
)

func titles(es []core.Entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.FM.Title)
	}
	return out
}

// TestNodeCacheReusesUntilTheDirectoryChanges checks both halves of the
// contract: an unchanged directory is served from the cache (shown by
// rewriting a file behind it with the same size and mtime, which only a cache
// hit would miss), and an edit, an addition and a deletion are each seen on
// the very next call.
func TestNodeCacheReusesUntilTheDirectoryChanges(t *testing.T) {
	s, err := core.InitStore(t.TempDir(), "Cache")
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.NewNode("task", core.Frontmatter{Title: "Alpha", Status: "todo"}, "")
	if err != nil {
		t.Fatal(err)
	}
	c := &nodeCache{m: map[nodeCacheKey]nodeCacheEntry{}}
	list := func() []string {
		t.Helper()
		es, err := c.list(s, "task")
		if err != nil {
			t.Fatal(err)
		}
		return titles(es)
	}
	if got := list(); len(got) != 1 || got[0] != "Alpha" {
		t.Fatalf("first list = %v", got)
	}

	// Same size, same mtime, different bytes: invisible to the fingerprint.
	fi, _ := os.Stat(a.Path)
	b, _ := os.ReadFile(a.Path)
	sneaky := bytes.Replace(b, []byte("Alpha"), []byte("Omega"), 1)
	if err := os.WriteFile(a.Path, sneaky, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(a.Path, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got := list(); got[0] != "Alpha" {
		t.Fatalf("unchanged fingerprint re-parsed (no cache hit): %v", got)
	}

	// A real edit moves the mtime.
	later := fi.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(a.Path, later, later); err != nil {
		t.Fatal(err)
	}
	if got := list(); got[0] != "Omega" {
		t.Fatalf("edit not seen: %v", got)
	}

	if _, err := s.NewNode("task", core.Frontmatter{Title: "Beta", Status: "todo"}, ""); err != nil {
		t.Fatal(err)
	}
	if got := list(); len(got) != 2 {
		t.Fatalf("new node not seen: %v", got)
	}

	if err := os.Remove(a.Path); err != nil {
		t.Fatal(err)
	}
	if got := list(); len(got) != 1 || got[0] != "Beta" {
		t.Fatalf("deletion not seen: %v", got)
	}
}

// TestNodeCacheHandsOutCopies guards the shared cache against a caller that
// reorders or overwrites the slice it was given.
func TestNodeCacheHandsOutCopies(t *testing.T) {
	s, err := core.InitStore(t.TempDir(), "Cache")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"One", "Two"} {
		if _, err := s.NewNode("decision", core.Frontmatter{Title: title}, ""); err != nil {
			t.Fatal(err)
		}
	}
	c := &nodeCache{m: map[nodeCacheKey]nodeCacheEntry{}}
	first, _ := c.list(s, "decision")
	want := titles(first)
	first[0].FM.Title = "clobbered"
	first[0], first[1] = first[1], first[0]
	again, _ := c.list(s, "decision")
	if got := titles(again); got[0] != want[0] || got[1] != want[1] {
		t.Errorf("cache disturbed by a caller: got %v, want %v", got, want)
	}
}

// TestNodeCacheMissingDirIsEmpty covers a store with no directory for a type
// yet, which ListNodes treats as empty rather than an error.
func TestNodeCacheMissingDirIsEmpty(t *testing.T) {
	s, err := core.InitStore(t.TempDir(), "Cache")
	if err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(s.DirForType("epic"))
	c := &nodeCache{m: map[nodeCacheKey]nodeCacheEntry{}}
	if es, err := c.list(s, "epic"); err != nil || len(es) != 0 {
		t.Errorf("missing dir: %v, %v", es, err)
	}
}
