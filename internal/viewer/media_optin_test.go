package viewer

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigjmidwinter/katra/internal/core"
)

// TestConfigCannotOptInToExternalMedia: a clone carries config.yml along with
// the link, so nothing in it may grant the permission.
func TestConfigCannotOptInToExternalMedia(t *testing.T) {
	made := secStore(t)
	linkMediaTo(t, made, outsideDir(t, made))
	config := []byte("title: Clone\nallowExternalMedia: true\n")
	if err := os.WriteFile(filepath.Join(made.Dir, core.ConfigFile), config, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := core.FindStore(made.Dir)
	if err != nil {
		t.Fatal(err)
	}
	checkMediaRootRefused(t, s, "secret.txt")
}

// TestMediaIntoStateIsRefused is K1: .state/ is private machine state, refused
// with or without the flag, and the refusal says so.
func TestMediaIntoStateIsRefused(t *testing.T) {
	for _, target := range []string{".state", filepath.Join(".state", "sub")} {
		for _, allow := range []bool{false, true} {
			s := secStore(t)
			s.AllowExternalMedia = allow
			dir := filepath.Join(s.Dir, target)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "ledger"), []byte("TOP-SECRET"), 0o644); err != nil {
				t.Fatal(err)
			}
			linkMediaTo(t, s, target)
			checkMediaRootRefused(t, s, "ledger")
			bothServers(t, s, func(t *testing.T, h http.Handler, prefix string) {
				if body := get(h, prefix+"media/ledger", nil).Body.String(); !strings.Contains(body, "private .state/") {
					t.Errorf("%s allow=%v: the refusal does not name .state/: %q", target, allow, body)
				}
			})
		}
	}
}
