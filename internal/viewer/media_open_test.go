package viewer

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestMediaOpenRefusesALinkSwappedInAfterTheCheck covers the gap between
// resolving a media path and opening it.
func TestMediaOpenRefusesALinkSwappedInAfterTheCheck(t *testing.T) {
	s := secStore(t)
	writeMedia(t, s, "a.txt", "inside")
	secret := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secret, []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, name, err := openMedia(s.MediaDir(), filepath.Join(s.MediaDir(), "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }() // a read-only root: closing it loses nothing

	p := filepath.Join(s.MediaDir(), "a.txt")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, p); err != nil {
		t.Skipf("symlink: %v", err)
	}
	if b, err := fs.ReadFile(root.FS(), name); err == nil {
		t.Errorf("read through a swapped-in link: %q", b)
	}
}
