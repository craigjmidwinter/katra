package viewer

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const secretBody = "TOP-SECRET-0123456789-0123456789-0123456789-0123456789-0123456789"

func secretFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(p, []byte(secretBody), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestMediaSwapAfterTheCheckIs403 is S3 and T4: a link swapped in between the
// check and the open gets the ordinary refusal.
func TestMediaSwapAfterTheCheckIs403(t *testing.T) {
	s := secStore(t)
	secret := secretFile(t)
	p := filepath.Join(s.MediaDir(), "a.txt")
	bothServers(t, s, func(t *testing.T, h http.Handler, prefix string) {
		_ = os.Remove(p)
		writeMedia(t, s, "a.txt", "inside")
		afterMediaCheck = func() {
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(secret, p); err != nil {
				t.Skipf("symlink: %v", err)
			}
		}
		defer func() { afterMediaCheck = func() {} }()
		w := get(h, prefix+"media/a.txt", nil)
		if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "TOP-SECRET") {
			t.Errorf("got %d %q, want 403", w.Code, w.Body.String())
		}
	})
}

// TestMediaOutsideIsOneAnswer covers T5, T6, T7 and the existence oracle: every
// path leading out is 403, whether or not it exists, for every method.
func TestMediaOutsideIsOneAnswer(t *testing.T) {
	s := secStore(t)
	writeMedia(t, s, "real.txt", "inside")
	secret := secretFile(t)
	plantLinks(t, s.MediaDir(), map[string]string{
		"leak.txt": secret,
		"gone.txt": filepath.Join(filepath.Dir(secret), "no-such-file"),
		"a":        "../../../etc",
		"lost":     "no-such-inside",
	})
	bothServers(t, s, func(t *testing.T, h http.Handler, prefix string) {
		for _, path := range []string{"leak.txt", "gone.txt", "a/passwd", "a/no-such-file"} {
			w := get(h, prefix+"media/"+path, nil)
			if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "TOP-SECRET") {
				t.Errorf("GET %s: got %d %q, want 403", path, w.Code, w.Body.String())
			}
		}
		for method, header := range map[string]string{http.MethodHead: "", http.MethodGet: "bytes=0-3"} {
			r := httptest.NewRequest(method, prefix+"media/leak.txt", nil)
			if header != "" {
				r.Header.Set("Range", header)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden || w.Header().Get("Content-Range") != "" {
				t.Errorf("%s %q: got %d, Content-Range %q", method, header, w.Code, w.Header().Get("Content-Range"))
			}
			if w.Header().Get("Content-Length") == strconv.Itoa(len(secretBody)) {
				t.Errorf("%s: Content-Length is the target's size", method)
			}
		}
		listing := get(h, prefix+"media/", nil).Body.String()
		if !strings.Contains(listing, "leak.txt") || strings.Contains(listing, "secret.txt") || strings.Contains(listing, "TOP-SECRET") {
			t.Errorf("the listing must show the link's name only:\n%s", listing)
		}
		// Missing, and a dangling link that stays inside, are still 404.
		for _, path := range []string{"nothing.txt", "lost"} {
			if w := get(h, prefix+"media/"+path, nil); w.Code != http.StatusNotFound {
				t.Errorf("GET %s: got %d, want 404", path, w.Code)
			}
		}
	})
}

// TestStaticBuildSkipsAFileLinkOut is J1: a file link alone, with no directory
// link beside it, is not published.
func TestStaticBuildSkipsAFileLinkOut(t *testing.T) {
	s := secStore(t)
	writeMedia(t, s, "real.txt", "inside")
	plantLinks(t, s.MediaDir(), map[string]string{"leak.txt": secretFile(t)})
	out := t.TempDir()
	if err := Build(s, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(out, "media", "leak.txt")); !os.IsNotExist(err) {
		t.Errorf("the link's target was published (stat err %v)", err)
	}
	if b, err := os.ReadFile(filepath.Join(out, "media", "real.txt")); err != nil || string(b) != "inside" {
		t.Errorf("real.txt: %q, %v", b, err)
	}
}
