package viewer

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigjmidwinter/katra/internal/core"
)

// TestExternalEmbedIsRefusedEverywhere checks N2 through serve, hub and build.
func TestExternalEmbedIsRefusedEverywhere(t *testing.T) {
	s := secStore(t)
	body := "```embed\nsrc: https://evil.example/frame\n```\n"
	if _, err := s.NewNode("entry", core.Frontmatter{Title: "Embeds"}, body); err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, data []byte) {
		t.Helper()
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatal(err)
		}
		refused := false
		var walk func(any)
		walk = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				for _, c := range x {
					walk(c)
				}
			case []any:
				for _, c := range x {
					walk(c)
				}
			case string:
				if strings.Contains(x, "dl-embed-refused") {
					refused = true
				}
				if strings.Contains(x, "<iframe") {
					t.Errorf("a frame was rendered: %s", x)
				}
			}
		}
		walk(v)
		if !refused {
			t.Errorf("no placeholder in data.json: %s", data)
		}
	}
	bothServers(t, s, func(t *testing.T, h http.Handler, prefix string) {
		check(t, get(h, prefix+"data.json", nil).Body.Bytes())
	})
	t.Run("build", func(t *testing.T) {
		out := t.TempDir()
		if err := Build(s, out); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(out, "data.json"))
		if err != nil {
			t.Fatal(err)
		}
		check(t, data)
	})
}
