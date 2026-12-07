package viewer

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMediaJunctionOutIsRefused is S2 (T2, T3): a Windows junction in media/ is
// not a symlink to Go, so it needs its own check on a Windows host. The _windows
// file name keeps it off other systems.
func TestMediaJunctionOutIsRefused(t *testing.T) {
	s := secStore(t)
	writeMedia(t, s, "real.txt", "inside")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(s.MediaDir(), "j")
	if b, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
		t.Skipf("mklink /J: %v: %s", err, b)
	}
	bothServers(t, s, func(t *testing.T, h http.Handler, prefix string) {
		for _, path := range []string{"j/secret.txt", "j/"} {
			w := get(h, prefix+"media/"+path, nil)
			if w.Code == http.StatusOK || strings.Contains(w.Body.String(), "TOP-SECRET") {
				t.Errorf("%s: got %d %q", path, w.Code, w.Body.String())
			}
		}
	})
	out := t.TempDir()
	buildErr := Build(s, out)
	if b, err := os.ReadFile(filepath.Join(out, "media", "j", "secret.txt")); err == nil {
		t.Errorf("build published through a junction (build error %v): %q", buildErr, b)
	}
}
