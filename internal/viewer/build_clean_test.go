package viewer

import (
	"os"
	"path/filepath"
	"testing"
)

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// TestRebuildDropsStaleMedia is K2: a file an earlier build published, and the
// store no longer has, is gone after the next build.
func TestRebuildDropsStaleMedia(t *testing.T) {
	s := secStore(t)
	writeMedia(t, s, "secret.txt", "TOP-SECRET")
	writeMedia(t, s, "kept.txt", "kept")
	out := t.TempDir()
	if err := Build(s, out); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s.MediaDir(), "secret.txt")); err != nil {
		t.Fatal(err)
	}
	if err := Build(s, out); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(out, "media", "secret.txt")) {
		t.Error("the stale file is still published")
	}
	if !exists(filepath.Join(out, "media", "kept.txt")) {
		t.Error("current media was not copied")
	}
}

// TestAggregateRebuildDropsAProjectsMedia covers a project no longer listed.
func TestAggregateRebuildDropsAProjectsMedia(t *testing.T) {
	s := secStore(t)
	writeMedia(t, s, "secret.txt", "TOP-SECRET")
	out := t.TempDir()
	if err := BuildHub([]HubProject{{ID: "gone", Store: s}}, out); err != nil {
		t.Fatal(err)
	}
	if err := BuildHub([]HubProject{{ID: "other", Store: secStore(t)}}, out); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(out, "p", "gone", "media", "secret.txt")) {
		t.Error("a dropped project's media is still published")
	}
}

// TestBuildDeletesNothingElse: a media/ in a directory that is not an earlier
// build, and the store's own, are left alone.
func TestBuildDeletesNothingElse(t *testing.T) {
	s := secStore(t)
	writeMedia(t, s, "mine.txt", "mine")

	other := t.TempDir()
	mine := filepath.Join(other, "media", "mine.txt")
	if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Build(s, other); err == nil {
		t.Error("want a refusal for a media/ katra did not write")
	}
	if !exists(mine) || exists(filepath.Join(other, "data.json")) {
		t.Error("the refused build changed the directory")
	}

	// --out pointing at the katra itself, even if it looks like a build.
	for name, body := range map[string]string{"index.html": "x", "data.json": `{"site":{},"entries":[]}`} {
		if err := os.WriteFile(filepath.Join(s.Dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := Build(s, s.Dir); err == nil {
		t.Error("want a refusal for --out on the katra")
	}
	if !exists(filepath.Join(s.MediaDir(), "mine.txt")) {
		t.Fatal("the store's media was deleted")
	}
}
