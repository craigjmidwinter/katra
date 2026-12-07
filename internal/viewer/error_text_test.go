package viewer

import (
	"net/http"
	"os"
	"strings"
	"testing"
)

// TestServerErrorsCarryNoDetail forces a read error whose text holds a store
// path: the client gets the fixed message only.
func TestServerErrorsCarryNoDetail(t *testing.T) {
	s := secStore(t)
	// A file where a directory belongs makes listing the nodes fail.
	if err := os.RemoveAll(s.TasksDir()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.TasksDir(), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	bothServers(t, s, func(t *testing.T, h http.Handler, prefix string) {
		w := get(h, prefix+"data.json", nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("data.json: got %d, want a forced 500", w.Code)
		}
		if got := strings.TrimSpace(w.Body.String()); got != internalError {
			t.Errorf("client was told %q", got)
		}
	})
}
