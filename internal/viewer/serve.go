package viewer

import (
	"context"
	"crypto/sha1"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/craigjmidwinter/katra/internal/core"
)

// reloadClient is injected before </body> on the served page. It is a file, not
// an inline script, because the page's CSP forbids inline scripts; the path is
// relative so it resolves under /p/<id>/ on the hub as well.
const reloadClient = `
<script src="livereload.js"></script>`

// Serve runs a live-reloading dev server for the store. data.json is generated
// per request (always fresh); a poll-based watcher reloads open tabs when any
// entry or media file changes — no external watcher dependency.
func Serve(s *core.Store, port int, lan bool) error {
	hub := &reloadHub{clients: map[chan string]struct{}{}}
	// The watcher ends with the server.
	ctx, cancel := context.WithCancel(context.Background())
	var loops sync.WaitGroup
	defer func() { cancel(); loops.Wait() }()
	startLoop(&loops, func() { watch(ctx, s.Dir, hub) })

	ln, err := listen(port, lan)
	if err != nil {
		return err
	}
	fmt.Printf("\n  %s — live dev log\n", s.Config.Title)
	fmt.Printf("  ───────────────────────────────\n")
	printAddresses(port, lan)
	fmt.Printf("  watching %s — open tabs reload on change. Ctrl-C to stop.\n\n", s.Dir)
	return serveOn(ln, checkHost(serveHandler(s, hub), lan))
}

// listen opens the servers' port. There is no authentication, so it is
// reachable from this machine only unless the user asks for the network.
var listen = func(port int, lan bool) (net.Listener, error) {
	host := "127.0.0.1"
	if lan {
		host = ""
	}
	return net.Listen("tcp", fmt.Sprintf("%s:%d", host, port))
}

// serveOn runs a server's handler on its listener. Tests replace it, and listen,
// to see what Serve and ServeHub really start.
var serveOn = http.Serve

// printAddresses says where the page can be reached.
func printAddresses(port int, lan bool) {
	fmt.Printf("  local:   http://127.0.0.1:%d/\n", port)
	if !lan {
		return
	}
	for _, ip := range lanAddrs() {
		fmt.Printf("  network: http://%s:%d/\n", ip, port)
	}
	fmt.Printf("  warning: no authentication — anyone on the network can read this page.\n")
}

// serveHandler is the dev server's whole HTTP surface, every route behind the
// security headers.
func serveHandler(s *core.Store, hub *reloadHub) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/__livereload", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "no flush", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		ch := hub.add()
		defer hub.remove(ch)
		// Best-effort SSE writes: a write error here just means the client
		// disconnected, which r.Context().Done() below handles either way.
		_, _ = fmt.Fprint(w, "retry: 1000\n\n")
		fl.Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case msg := <-ch:
				_, _ = fmt.Fprintf(w, "data: %s\n\n", msg)
				fl.Flush()
			}
		}
	})

	mux.HandleFunc("/data.json", func(w http.ResponseWriter, r *http.Request) {
		b, err := BuildData(s)
		if err != nil {
			serverError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(b)
	})

	mux.HandleFunc("/media/", func(w http.ResponseWriter, r *http.Request) {
		serveMedia(w, r, s, strings.TrimPrefix(r.URL.Path, "/media/"))
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		// The shell goes through Shell so the dev server shows the same title
		// a deploy will. Seeing "Katra" locally and the project name in
		// production is exactly how a title bug survives review.
		var b []byte
		var err error
		if name == "index.html" {
			b, err = Shell(s)
		} else {
			b, err = Asset(name)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
		ct := contentType(name)
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-cache")
		if strings.HasSuffix(name, ".html") {
			page := string(b)
			page = strings.Replace(page, "</body>", reloadClient+"\n</body>", 1)
			_, _ = w.Write([]byte(page))
			return
		}
		_, _ = w.Write(b)
	})

	return securityHeaders(mux)
}

// internalError is all a client is told when something fails on this side. The
// detail can carry paths in the store, so it goes to stderr.
const internalError = "internal error — see the server's output"

func serverError(w http.ResponseWriter, err error) {
	fmt.Fprintf(os.Stderr, "katra: %v\n", err)
	http.Error(w, internalError, http.StatusInternalServerError)
}

func contentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

type reloadHub struct {
	mu      sync.Mutex
	clients map[chan string]struct{}
}

func (h *reloadHub) add() chan string {
	ch := make(chan string, 4)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *reloadHub) remove(ch chan string) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
}

func (h *reloadHub) broadcast(msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		select {
		case ch <- msg:
		default:
		}
	}
}

// watch polls the katra dir's mtimes and broadcasts a reload on any change.
// runningLoops counts the background loops still going, for tests.
var runningLoops atomic.Int32

// startLoop runs a background loop that loops can wait for.
func startLoop(loops *sync.WaitGroup, loop func()) {
	loops.Add(1)
	runningLoops.Add(1)
	go func() {
		defer loops.Done()
		defer runningLoops.Add(-1)
		loop()
	}()
}

func watch(ctx context.Context, dir string, hub *reloadHub) {
	last := ""
	for {
		sig := snapshot(dir)
		if last != "" && sig != last {
			hub.broadcast("reload")
		}
		last = sig
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func snapshot(dir string) string {
	h := sha1.New()
	var paths []string
	_ = filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return nil
		}
		paths = append(paths, fmt.Sprintf("%s:%d:%d", p, fi.Size(), fi.ModTime().UnixNano()))
		return nil
	})
	sort.Strings(paths)
	for _, p := range paths {
		_, _ = h.Write([]byte(p))
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func lanAddrs() []string {
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifc := range ifaces {
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil {
				out = append(out, ipn.IP.String())
			}
		}
	}
	return out
}
