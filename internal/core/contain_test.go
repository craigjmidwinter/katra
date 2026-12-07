package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// linkStore returns a fresh katra and a directory outside it.
func linkStore(t *testing.T) (*Store, string) {
	t.Helper()
	s, err := InitStore(filepath.Join(t.TempDir(), "katra"), "Links")
	if err != nil {
		t.Fatal(err)
	}
	return s, t.TempDir()
}

func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.RemoveAll(name); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("symlink: %v", err)
	}
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func unchanged(t *testing.T, path, want string) {
	t.Helper()
	if b, err := os.ReadFile(path); err != nil || string(b) != want {
		t.Errorf("%s was written through a link: %q, %v", filepath.Base(path), b, err)
	}
}

func TestLinkedConfigIsNotRead(t *testing.T) {
	s, outside := linkStore(t)
	put(t, filepath.Join(outside, "c.yml"), "title: TOP-SECRET\n")
	link(t, filepath.Join(outside, "c.yml"), filepath.Join(s.Dir, ConfigFile))
	got, err := FindStore(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Config.Title != "Dev Log" {
		t.Errorf("title = %q, want the default", got.Config.Title)
	}
}

func TestNodeLinkedIntoStateIsNotRead(t *testing.T) {
	s, _ := linkStore(t)
	if err := os.MkdirAll(s.StateDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, s.ledgerPath(), "TOP-SECRET")
	link(t, s.ledgerPath(), filepath.Join(s.EntriesDir(), "2026-01-01-l.md"))
	if nodes, err := s.ListNodes(); err != nil || len(nodes) != 0 {
		t.Errorf("got %d nodes, %v", len(nodes), err)
	}
}

func TestStateLinkedOutIsNeitherReadNorWritten(t *testing.T) {
	s, outside := linkStore(t)
	ledger := `{"version":1,"generations":[{"id":"TOP-SECRET"}]}`
	put(t, filepath.Join(outside, "memory-ledger.json"), ledger)
	link(t, outside, s.StateDir())

	l, err := s.loadLedger()
	if err != nil || len(l.Generations) != 0 {
		t.Errorf("loadLedger read through the link: %v, %v", l, err)
	}
	if _, err := s.loadReceipts(); err == nil {
		t.Error("loadReceipts: want an error")
	}
	if err := s.saveLedger(&memoryLedger{Version: ledgerVersion}); err == nil {
		t.Error("saveLedger: want an error")
	}
	if err := s.saveSessions(&sessionLedger{}); err == nil {
		t.Error("saveSessions: want an error")
	}
	_ = s.withStateLock(func() error { return nil })
	unchanged(t, filepath.Join(outside, "memory-ledger.json"), ledger)
	if ents, err := os.ReadDir(outside); err != nil || len(ents) != 1 {
		t.Errorf("files were created outside: %v, %v", ents, err)
	}
}

func TestLinkedGitignoreIsNotWritten(t *testing.T) {
	s, outside := linkStore(t)
	target := filepath.Join(outside, "profile")
	put(t, target, "mine\n")
	link(t, target, filepath.Join(s.Dir, ".gitignore"))
	if err := s.ensureStateIgnored(); err == nil {
		t.Error("want an error")
	}
	unchanged(t, target, "mine\n")
}

func TestDanglingLinksAreNotWrittenThrough(t *testing.T) {
	s, outside := linkStore(t)
	target := filepath.Join(outside, "made")

	link(t, target, filepath.Join(s.EntriesDir(), "2026-01-01-new.md"))
	_, err := s.NewNode("entry", Frontmatter{Title: "new", Date: "2026-01-01"}, "body")
	if err == nil || strings.Contains(err.Error(), outside) {
		t.Errorf("NewNode: %v", err)
	}

	src := filepath.Join(t.TempDir(), "a.txt")
	put(t, src, "x")
	link(t, target, filepath.Join(s.MediaDir(), "a.txt"))
	if ref, err := s.ImportMedia(src, ""); err != nil || ref != "media/a-2.txt" {
		t.Errorf("ImportMedia: %q, %v", ref, err)
	}

	fresh := filepath.Join(t.TempDir(), "katra")
	if err := os.MkdirAll(fresh, 0o755); err != nil {
		t.Fatal(err)
	}
	link(t, target, filepath.Join(fresh, ConfigFile))
	if _, err := InitStore(fresh, "x"); err == nil {
		t.Error("InitStore: want an error")
	}

	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Errorf("something was written outside (%v)", err)
	}
}
