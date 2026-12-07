package viewer

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/craigjmidwinter/katra/internal/core"
)

// The viewer's security policy, written once. The reasoning, and what each
// serving surface can and cannot enforce, is in
// docs/design/playable-embed-isolation.md.
//
// style-src keeps 'unsafe-inline' because components and hub pages use style
// attributes and the hub inlines its stylesheet; scripts never get it. The two
// font hosts are the only third parties, and only for stylesheets and fonts.
const pagePolicyBase = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; " +
	"font-src 'self' https://fonts.gstatic.com; " +
	"img-src 'self' data: blob:; " +
	"connect-src 'self'; " +
	"object-src 'none'; " +
	"form-action 'none'; " +
	"base-uri 'none'"

// PagePolicy is the header form of the page CSP. frame-ancestors is header-only:
// browsers ignore it in a <meta>.
const PagePolicy = pagePolicyBase + "; frame-ancestors 'none'"

// metaPolicy carries what a static build can state for itself, since it has no
// response headers of its own.
const metaPolicy = `<meta http-equiv="Content-Security-Policy" content="` + pagePolicyBase + `">` +
	`<meta name="referrer" content="no-referrer">`

// mediaPolicyPrefix sandboxes the response itself, so media never runs on the
// viewer origin however it is reached: opened directly, or framed by raw HTML
// that left the sandbox attribute off. The directive matches core.EmbedSandbox.
// connect-src 'self' leaves a multi-file build able to read its siblings and
// nothing beyond this server.
const mediaPolicyPrefix = "sandbox allow-scripts allow-pointer-lock; " +
	"default-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; " +
	"connect-src 'self'; " +
	"object-src 'none'; " +
	"form-action 'none'; " +
	"base-uri 'none'; " +
	"frame-ancestors 'self'; " +
	"script-src 'self'"

// MediaPolicy returns the CSP for a media response. A widget is usually one
// self-contained file, so inline scripts in the HTML being served are allowed
// by hash rather than with 'unsafe-inline'.
func MediaPolicy(body []byte) string {
	policy := mediaPolicyPrefix
	for _, script := range inlineScripts(body) {
		sum := sha256.Sum256(script)
		policy += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	return policy
}

var (
	scriptTag = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
	srcAttr   = regexp.MustCompile(`(?i)(^|\s)src\s*=`)
)

// inlineScripts returns the bodies of the document's inline scripts as a browser
// will hash them, with line endings normalised. This is a scan, not a parse,
// which is safe because the mistake only runs one way: a script it misreads
// gets a hash that does not match, and stays blocked.
func inlineScripts(doc []byte) [][]byte {
	var out [][]byte
	for _, m := range scriptTag.FindAllSubmatch(doc, -1) {
		if srcAttr.Match(m[1]) {
			continue
		}
		s := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(m[2]))
		out = append(out, []byte(s))
	}
	return out
}

// securityHeaders sets the headers every response shares. Media replaces the
// CSP with its own. It does not wrap the ResponseWriter, so the SSE handlers
// keep their http.Flusher.
//
// No cookie is set anywhere: serve and hub serve have no sessions, by design.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", PagePolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// The reasons a media directory is not used. Each names it relative to the
// katra and says nothing about where it leads.
var (
	errMediaOutside = errors.New("media/ resolves outside the katra directory, so it is not used (--allow-external-media permits it)")
	errMediaState   = errors.New("media/ resolves into the katra's private .state/ directory, so it is not used")
	errMediaHolds   = errors.New("media/ resolves to a directory that holds the katra itself, so it is not used")
)

// mediaRefused reports whether err is one of those reasons.
func mediaRefused(err error) bool {
	return errors.Is(err, errMediaOutside) || errors.Is(err, errMediaState) || errors.Is(err, errMediaHolds)
}

// mediaRoot returns the resolved media directory, or the reason it may not be
// used. It must be a directory below the resolved katra directory and outside
// the private .state/. With AllowExternalMedia it may be elsewhere, but never
// the katra directory or one containing it, such as the repository or /.
func mediaRoot(s *core.Store) (string, error) {
	store, err := filepath.EvalSymlinks(s.Dir)
	if err != nil {
		return "", err
	}
	media, err := filepath.EvalSymlinks(s.MediaDir())
	if err != nil {
		return "", err
	}
	if isOrHolds(media, store) {
		return "", errMediaHolds
	}
	if state := filepath.Join(store, ".state"); isOrHolds(state, media) {
		return "", errMediaState
	}
	if !within(store, media) && !s.AllowExternalMedia {
		return "", errMediaOutside
	}
	return media, nil
}

// isOrHolds reports whether dir is p or one of p's parents. It compares the
// files themselves, so another spelling of a name on a case-insensitive disk
// does not get past it.
func isOrHolds(dir, p string) bool {
	want, err := os.Stat(dir)
	if err != nil {
		return false
	}
	for {
		if got, err := os.Stat(p); err == nil && os.SameFile(want, got) {
			return true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return false
		}
		p = parent
	}
}

// within reports whether p is root or below it. Both must be clean paths.
func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// serveMedia serves one file from a store's media directory. Both servers come
// through here, so no route can miss the sandbox.
func serveMedia(w http.ResponseWriter, r *http.Request, s *core.Store, rel string) {
	mediaDir, err := mediaRoot(s)
	if mediaRefused(err) {
		http.Error(w, "forbidden: "+err.Error(), http.StatusForbidden)
		return
	} else if err != nil {
		http.NotFound(w, r)
		return
	}
	p := filepath.Join(mediaDir, filepath.Clean("/"+rel))
	if !strings.HasPrefix(p, mediaDir) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if runsOnViewerOrigin(r) {
		http.Error(w, "media cannot run as viewer-origin script — load it from inside an embed", http.StatusForbidden)
		return
	}
	// The check above is on the requested name, and a symlink inside media/
	// can point anywhere. Everything below reads through root. A refusal says
	// nothing about where the link led.
	root, name, err := openMedia(mediaDir, p)
	if errors.Is(err, errOutsideMedia) {
		refuseOutside(w)
		return
	} else if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	afterMediaCheck()
	// Open before answering, so that a link swapped in since the check gets
	// the same refusal rather than a 500, and nothing is opened twice.
	opened, err := openForServing(root.FS(), name)
	if err != nil {
		if _, rerr := resolveInside(mediaDir, p); errors.Is(rerr, errOutsideMedia) {
			refuseOutside(w)
		} else if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
		} else {
			serverError(w, err)
		}
		return
	}
	defer opened.close()
	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", MediaPolicy(htmlToServe(root.FS(), name)))
	// A sandboxed embed's origin is opaque and serialises as "null". Answering
	// only that stops a plain cross-site fetch, but it is not a boundary: any
	// site can sandbox a frame of its own and send the same Origin. Treat media
	// as readable by whoever can reach the server, which is already the no-auth
	// model. See the design note.
	h.Add("Vary", "Origin")
	if r.Header.Get("Origin") == "null" {
		h.Set("Access-Control-Allow-Origin", "null")
	}
	http.ServeFileFS(w, r, opened, name)
}

var errOutsideMedia = errors.New("resolves outside the media directory")

// refuseOutside answers every media path that leads outside media/. It is 403
// whether or not anything is there, so a client cannot use the answer to learn
// what exists on the host.
func refuseOutside(w http.ResponseWriter) {
	http.Error(w, "forbidden: media link points outside media/", http.StatusForbidden)
}

// afterMediaCheck runs between the containment check and the open. Tests swap a
// link in here.
var afterMediaCheck = func() {}

// openedFS hands http.ServeFileFS the files already opened for a request.
type openedFS struct {
	fs.FS
	files map[string]fs.File
}

func (o openedFS) Open(name string) (fs.File, error) {
	if f, ok := o.files[name]; ok {
		delete(o.files, name) // the caller closes it
		return f, nil
	}
	return o.FS.Open(name)
}

func (o openedFS) close() {
	for _, f := range o.files {
		_ = f.Close()
	}
}

// openForServing opens name and, for a directory, its index.html: everything
// http.ServeFileFS reads. The names are the ones it will ask for.
func openForServing(fsys fs.FS, name string) (openedFS, error) {
	out := openedFS{FS: fsys, files: map[string]fs.File{}}
	if name == "/" {
		name = "."
	}
	f, err := fsys.Open(name)
	if err != nil {
		return out, err
	}
	out.files[name] = f
	fi, err := f.Stat()
	if err != nil {
		out.close()
		return out, err
	}
	if fi.IsDir() {
		index := path.Join(name, "index.html")
		switch i, err := fsys.Open(index); {
		case err == nil:
			out.files[index] = i
		case !errors.Is(err, os.ErrNotExist):
			out.close()
			return out, err
		}
	}
	return out, nil
}

// resolveInside follows every symlink in p and returns what would be opened,
// or errOutsideMedia when that is not under root. root must already be
// resolved, so that a media directory which is itself a link compares like with
// like.
func resolveInside(root, p string) (string, error) {
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		// Nothing to open. Where it would have led still decides the answer.
		if !within(root, destination(p, 0)) {
			return "", errOutsideMedia
		}
		return "", err
	}
	if !within(root, resolved) {
		return "", errOutsideMedia
	}
	return resolved, nil
}

// destination follows p's links as far as they go, whether or not anything is
// at the end. hops bounds a link loop.
func destination(p string, hops int) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	parent := filepath.Dir(p)
	if parent == p {
		return p
	}
	dir := destination(parent, hops)
	cur := filepath.Join(dir, filepath.Base(p))
	if target, err := os.Readlink(cur); err == nil && hops < 40 {
		if !filepath.IsAbs(target) {
			target = filepath.Join(dir, target)
		}
		return destination(target, hops+1)
	}
	return cur
}

// openMedia resolves the media path p and returns the media directory opened as
// an os.Root, with the resolved name inside it. Resolving decides what is
// allowed, so that links staying inside media/ work; the Root enforces it at
// every open, so a link swapped in after the check still cannot lead out. The
// caller closes the Root.
func openMedia(mediaDir, p string) (*os.Root, string, error) {
	dir, err := filepath.EvalSymlinks(mediaDir)
	if err != nil {
		return nil, "", err
	}
	resolved, err := resolveInside(dir, p)
	if err != nil {
		return nil, "", err
	}
	fi, err := os.Stat(resolved)
	if err != nil {
		return nil, "", err
	}
	if fi.IsDir() {
		// A directory serves its index.html, which may be a link of its own.
		_, err := resolveInside(dir, filepath.Join(resolved, "index.html"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, "", err
		}
	}
	rel, err := filepath.Rel(dir, resolved)
	if err != nil {
		return nil, "", err
	}
	name := filepath.ToSlash(rel)
	if name == "." {
		name = "/" // ServeFileFS finds the top index.html from this, not from "."
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, "", err
	}
	return root, name, nil
}

// runsOnViewerOrigin spots a media file being loaded as code by a page on the
// viewer origin. script-src 'self' cannot tell app.js from a committed media/x.js,
// and a raw <iframe srcdoc> inherits the viewer origin, so this refusal is what
// keeps media code off it. An embed is opaque, so its fetches are not same-origin.
func runsOnViewerOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") != "same-origin" {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "script", "worker", "sharedworker", "serviceworker":
		return true
	}
	return false
}

// htmlToServe returns the HTML behind a media name, or nil for anything else. A
// directory is what its index.html serves as. Files that http.ServeFileFS would
// sniff as HTML get no hashes and so run no inline script.
func htmlToServe(fsys fs.FS, name string) []byte {
	name = strings.TrimPrefix(name, "/")
	if name == "" {
		name = "."
	}
	if fi, err := fs.Stat(fsys, name); err == nil && fi.IsDir() {
		name = path.Join(name, "index.html")
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm":
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil
		}
		return b
	}
	return nil
}
