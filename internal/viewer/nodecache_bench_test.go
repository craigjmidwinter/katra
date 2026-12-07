package viewer

import (
	"fmt"
	"testing"

	"github.com/craigjmidwinter/katra/internal/core"
)

// benchProjects builds the fleet-scale shape the cache was written for:
// 15 projects of ~100 nodes each.
func benchProjects(b *testing.B) []HubProject {
	b.Helper()
	var ps []HubProject
	for i := 0; i < 15; i++ {
		s, err := core.InitStore(b.TempDir(), fmt.Sprintf("P%d", i))
		if err != nil {
			b.Fatal(err)
		}
		for j := 0; j < 25; j++ {
			for _, kind := range []string{"entry", "task", "epic", "decision"} {
				if _, err := s.NewNode(kind, core.Frontmatter{Title: fmt.Sprintf("%s %d", kind, j), Status: "todo"}, "body\n"); err != nil {
					b.Fatal(err)
				}
			}
		}
		ps = append(ps, HubProject{ID: fmt.Sprintf("p%d", i), Store: s})
	}
	return ps
}

// BenchmarkHubIndex renders the hub index with a warm cache, and with the
// cache emptied before every render (the old per-request parse).
func BenchmarkHubIndex(b *testing.B) {
	ps := benchProjects(b)
	b.Run("cached", func(b *testing.B) {
		hubIndexHTML(ps, true)
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			hubIndexHTML(ps, true)
		}
	})
	b.Run("uncached", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			hubNodes.mu.Lock()
			hubNodes.m = map[nodeCacheKey]nodeCacheEntry{}
			hubNodes.mu.Unlock()
			hubIndexHTML(ps, true)
		}
	})
}
