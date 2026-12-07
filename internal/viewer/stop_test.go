package viewer

import "testing"

// TestServersStopTheirLoops: when Serve and ServeHub return, their watchers and
// the hub's refresh loop have ended.
func TestServersStopTheirLoops(t *testing.T) {
	s := secStore(t)
	load := func() ([]HubProject, error) { return []HubProject{{ID: "sec", Store: s}}, nil }
	for name, run := range map[string]func() error{
		"serve": func() error { return Serve(s, 4321, false) },
		"hub":   func() error { return ServeHub(load, 4321, false) },
	} {
		// Other tests leave watchers of their own, so compare.
		before := runningLoops.Load()
		start(t, run)
		if after := runningLoops.Load(); after != before {
			t.Errorf("%s left %d loop(s) running", name, after-before)
		}
	}
}
