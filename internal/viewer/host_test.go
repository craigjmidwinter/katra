package viewer

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type started struct {
	port    int
	lan     bool
	handler http.Handler
	printed string
}

// start runs Serve or ServeHub up to the point of serving, and returns what it
// asked listen for, what it would have served and what it printed. The listener
// is always a loopback one, so a test opens nothing on the network.
func start(t *testing.T, run func() error) started {
	t.Helper()
	var got started
	oldListen, oldServe, oldOut := listen, serveOn, os.Stdout
	defer func() { listen, serveOn, os.Stdout = oldListen, oldServe, oldOut }()
	listen = func(port int, lan bool) (net.Listener, error) {
		got.port, got.lan = port, lan
		return net.Listen("tcp", "127.0.0.1:0")
	}
	serveOn = func(ln net.Listener, h http.Handler) error {
		got.handler = h
		return ln.Close()
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	err = run()
	_ = w.Close()
	out, _ := io.ReadAll(r)
	_ = r.Close()
	if err != nil {
		t.Fatal(err)
	}
	if got.handler == nil {
		t.Fatal("nothing was served through listen and serveOn")
	}
	got.printed = string(out)
	return got
}

func statusFor(h http.Handler, host, path string) (int, string) {
	// Already cancelled, so a live-reload stream that gets through returns.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
	r.Host = host
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

// TestServersAnswerOnlyToTheirOwnNames goes through Serve and ServeHub, so it
// also proves both open their port with listen.
func TestServersAnswerOnlyToTheirOwnNames(t *testing.T) {
	s := secStore(t)
	writeMedia(t, s, "a.txt", "inside")
	load := func() ([]HubProject, error) { return []HubProject{{ID: "sec", Store: s}}, nil }
	servers := []struct {
		name  string
		run   func(lan bool) error
		data  string
		paths []string
	}{
		{"serve", func(lan bool) error { return Serve(s, 4321, lan) }, "/data.json",
			[]string{"/", "/data.json", "/media/a.txt", "/__livereload"}},
		{"hub", func(lan bool) error { return ServeHub(load, 4321, lan) }, "/p/sec/data.json",
			[]string{"/", "/api/hub.json", "/p/sec/data.json", "/p/sec/media/a.txt", "/__livereload"}},
	}
	name, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	network := append([]string{name}, lanAddrs()...)

	for _, srv := range servers {
		for _, lan := range []bool{false, true} {
			got := start(t, func() error { return srv.run(lan) })
			if got.port != 4321 || got.lan != lan {
				t.Errorf("%s: listen(%d, %v), want (4321, %v)", srv.name, got.port, got.lan, lan)
			}
			if !strings.Contains(got.printed, "http://127.0.0.1:4321/") {
				t.Errorf("%s: printed no 127.0.0.1 address:\n%s", srv.name, got.printed)
			}
			for _, host := range []string{"evil.example", "evil.example:4321", "localhost.evil.example", "127.0.0.1.evil.example", ""} {
				for _, path := range srv.paths {
					code, body := statusFor(got.handler, host, path)
					if code != http.StatusForbidden || strings.TrimSpace(body) != hostRefused {
						t.Errorf("%s lan=%v Host %q %s: got %d %q", srv.name, lan, host, path, code, body)
					}
				}
			}
			for _, host := range []string{"localhost", "LocalHost:4321", "127.0.0.1", "127.0.0.1:9", "[::1]", "[::1]:4321"} {
				if code, _ := statusFor(got.handler, host, srv.data); code != http.StatusOK {
					t.Errorf("%s lan=%v Host %q: got %d, want 200", srv.name, lan, host, code)
				}
			}
			for _, host := range network {
				if host == "localhost" {
					continue
				}
				want := http.StatusForbidden
				if lan {
					want = http.StatusOK
				}
				if code, _ := statusFor(got.handler, net.JoinHostPort(host, "4321"), srv.data); code != want {
					t.Errorf("%s lan=%v Host %q: got %d, want %d", srv.name, lan, host, code, want)
				}
			}
		}
	}
}
