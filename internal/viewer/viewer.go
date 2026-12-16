// Package viewer turns a Store into a static, dependency-free website: a single
// index.html + app.js + styles.css that read a generated data.json of
// pre-rendered entries. Markdown (and the rich components) are rendered in Go,
// so the browser never needs a markdown parser and the page works offline.
package viewer

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"

	"github.com/craigjmidwinter/katra/internal/core"
)

//go:embed assets/*
var assets embed.FS

// siteData is the shape app.js consumes.
type siteData struct {
	Site    siteMeta    `json:"site"`
	Entries []entryData `json:"entries"`
}

type siteMeta struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Accent      string `json:"accent"`
	// Colophon carries the config answer into the generated site, which is
	// what makes the credit survive a rebuild: it is recomputed on every
	// `katra build` rather than being an edit someone makes to the output and
	// loses next time. Always emitted, including when false, so a viewer
	// served from an older data.json is not ambiguous.
	Colophon bool `json:"colophon"`
}

type entryData struct {
	Slug     string     `json:"slug"`
	Title    string     `json:"title"`
	Date     string     `json:"date"`
	Time     string     `json:"time,omitempty"`
	Tags     []string   `json:"tags,omitempty"`
	Hashes   []string   `json:"hashes,omitempty"`
	Stat     *core.Stat `json:"stat,omitempty"`
	Summary  string     `json:"summary,omitempty"`
	Cover    string     `json:"cover,omitempty"`
	Draft    bool       `json:"draft"`
	Featured bool       `json:"featured"`
	HTML     string     `json:"html"`

	// Node-model fields (Katra). "type" is always set (Kind()); the rest
	// are omitted when empty so entry records stay unchanged in shape.
	Type         string   `json:"type"`
	Status       string   `json:"status,omitempty"`
	Rollup       string   `json:"rollup,omitempty"` // epics: status computed from child tasks (suggestion)
	Spec         string   `json:"spec,omitempty"`   // task -> spec ref, resolved to a node slug when it is one (see ResolveSpec)
	Effort       string   `json:"effort,omitempty"`
	Horizon      string   `json:"horizon,omitempty"`
	Owner        string   `json:"owner,omitempty"`
	BlockedBy    []string `json:"blockedBy,omitempty"`
	Epic         string   `json:"epic,omitempty"`
	Entry        string   `json:"entry,omitempty"`
	Supersedes   []string `json:"supersedes,omitempty"`
	SupersededBy []string `json:"supersededBy,omitempty"`

	// Resolved link graph (Katra wiki). Each ref is {slug,title,type}.
	// Links = outbound (body [[wikilinks]] + structured edges); Backlinks =
	// "what links here". Only refs to real nodes appear; omitted when empty.
	Links     []linkRef `json:"links,omitempty"`
	Backlinks []linkRef `json:"backlinks,omitempty"`
}

type linkRef struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

func toLinkRefs(refs []core.LinkRef) []linkRef {
	if len(refs) == 0 {
		return nil
	}
	out := make([]linkRef, len(refs))
	for i, r := range refs {
		out[i] = linkRef{Slug: r.Slug, Title: r.Title, Type: r.Type}
	}
	return out
}

// BuildData renders the store to the JSON payload the viewer reads.
func BuildData(s *core.Store) ([]byte, error) {
	entries, err := s.ListNodes(core.NodeTypes...)
	if err != nil {
		return nil, err
	}
	data := siteData{
		Site: siteMeta{
			Title:       s.Config.Title,
			Description: s.Config.Description,
			Accent:      s.Config.Accent,
			Colophon:    s.Config.ColophonEnabled(),
		},
	}
	known := core.KnownSlugs(entries)
	renderer := core.NewRenderer(func(slug string) bool { return known[slug] }, s.Config.SanitizeRawHTML())
	graph := core.BuildLinkGraph(entries)
	// Best-effort: outside a git repo (or a static-build sandbox), path-style
	// specs just never resolve — they still render, as plain code text.
	repoRoot, _ := s.RepoRoot()
	for _, e := range entries {
		htmlBody, err := renderer.Render(e.Body)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Slug, err)
		}
		// Epic status is served computed, not stored: the stored field is a
		// cache written at stamp time and drifts between stamps, and a view
		// can't drift. Rollup stays alongside it so a client can still tell
		// the two apart.
		var rollup string
		if e.Kind() == "epic" {
			rollup = core.EpicRollupStatus(entries, e.Slug)
		}
		status := core.EpicDisplayStatus(entries, e)
		// A node ref resolves to its canonical slug (a filename-shaped spec
		// value normalizes the same way a [[wikilink]] does) so the client's
		// plain bySlug lookup finds it; anything else is left as-is and the
		// client renders it as plain code text — it cannot serve arbitrary
		// repo files, and must not try.
		spec := e.FM.Spec
		if kind, slug := core.ResolveSpec(entries, repoRoot, spec); kind == "node" {
			spec = slug
		}
		data.Entries = append(data.Entries, entryData{
			Slug:     e.Slug,
			Title:    e.FM.Title,
			Date:     e.FM.Date,
			Time:     e.FM.Time,
			Tags:     e.FM.Tags,
			Hashes:   e.AllHashes(),
			Stat:     e.FM.Stat,
			Summary:  e.FM.Summary,
			Cover:    e.FM.Cover,
			Draft:    e.IsDraft(),
			Featured: e.FM.Featured,
			HTML:     htmlBody,

			Type:         e.Kind(),
			Status:       status,
			Rollup:       rollup,
			Spec:         spec,
			Effort:       e.FM.Effort,
			Horizon:      e.FM.Horizon,
			Owner:        e.FM.Owner,
			BlockedBy:    e.FM.BlockedBy,
			Epic:         e.FM.Epic,
			Entry:        e.FM.Entry,
			Supersedes:   e.FM.Supersedes,
			SupersededBy: e.FM.SupersededBy,

			Links:     toLinkRefs(graph.Out[e.Slug]),
			Backlinks: toLinkRefs(graph.Back[e.Slug]),
		})
	}
	return json.MarshalIndent(data, "", "  ")
}

// Asset returns an embedded viewer asset by name (index.html, app.js, styles.css).
func Asset(name string) ([]byte, error) {
	return assets.ReadFile("assets/" + name)
}

// shellTitle is the placeholder the embedded index.html ships with. Shell
// replaces this exact string, so an edit to the asset that drops it fails
// loudly rather than silently going back to serving katra's own name.
const shellTitle = "<title>Katra</title>"

// defaultTitle is what a katra with no configured title reports. It matches the
// placeholder, so the fallback renders the same page the raw asset is.
const defaultTitle = "Katra"

// Shell returns index.html carrying this site's own identity in the head.
//
// Without it every published katra served `<title>Katra</title>`, so katra's
// product name was the browser tab, the bookmark, and the search-result title
// of somebody else's page. app.js does set the real title from data.json, but
// client-side — too late for any scraper, and for the tab of anyone still
// loading.
//
// Only what the renderer can guarantee is emitted. The title belongs to the
// store, so title and og:title are safe. og:description and og:image are not:
// katra ships a default description that most stores never change, so emitting
// it would overwrite a host's tailored value with a placeholder, and a renderer
// that improves one field while degrading another is not an improvement.
// og:url needs the deploy URL, which katra does not know. Those stay the host's.
//
// The content security policy goes here too, ahead of everything it governs,
// because a static build has no other way to carry one.
func Shell(s *core.Store) ([]byte, error) {
	raw, err := Asset("index.html")
	if err != nil {
		return nil, err
	}

	title := strings.TrimSpace(s.Config.Title)
	if title == "" {
		title = defaultTitle
	}
	escaped := html.EscapeString(title)

	head := metaPolicy + "\n" +
		"<title>" + escaped + "</title>\n" +
		`<meta property="og:type" content="website">` + "\n" +
		`<meta property="og:title" content="` + escaped + `">`

	out := bytes.Replace(raw, []byte(shellTitle), []byte(head), 1)
	if bytes.Equal(out, raw) {
		return nil, fmt.Errorf("viewer: index.html no longer contains %s, so the site title cannot be set", shellTitle)
	}
	return out, nil
}

// Build writes a complete static site into outDir: the viewer assets, the
// generated data.json, and a copy of the media directory.
func Build(s *core.Store, outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	// Before anything is written, while outDir still shows what was there.
	if err := clearOldMedia(s, outDir); err != nil {
		return err
	}
	shell, err := Shell(s)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "index.html"), shell, 0o644); err != nil {
		return err
	}
	for _, name := range []string{"app.js", "styles.css"} {
		b, err := Asset(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outDir, name), b, 0o644); err != nil {
			return err
		}
	}
	data, err := BuildData(s)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "data.json"), data, 0o644); err != nil {
		return err
	}
	media, err := mediaRoot(s)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil // no media at all
	case mediaRefused(err):
		fmt.Fprintf(os.Stderr, "katra: no media published: %v\n", err)
		return nil
	case err != nil:
		return err
	}
	return copyTree(media, filepath.Join(outDir, "media"))
}

// clearOldMedia removes the media/ an earlier build left in outDir, so that a
// file since deleted, or refused, is not published again. It deletes only from a
// directory that is recognisably a katra build, and never the store's own files:
// a mistyped --out must not cost anyone their media.
func clearOldMedia(s *core.Store, outDir string) error {
	old := filepath.Join(outDir, "media")
	fi, err := os.Lstat(old)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	link := fi.Mode()&os.ModeSymlink != 0
	if !link && fi.IsDir() {
		if ents, err := os.ReadDir(old); err != nil || len(ents) == 0 {
			return err
		}
	}
	if !isBuildOutput(outDir) {
		return fmt.Errorf("%s exists and %s is not an earlier katra build — move it away or choose another --out", old, outDir)
	}
	if !link && holdsSource(s, old) {
		return fmt.Errorf("%s overlaps the katra's own files — choose another --out", old)
	}
	return os.RemoveAll(old) // a link is removed, not what it leads to
}

// holdsSource reports whether removing dir would remove any of the katra or its
// media, wherever that is kept.
func holdsSource(s *core.Store, dir string) bool {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return true
	}
	for _, src := range []string{s.Dir, s.MediaDir()} {
		if real, err := filepath.EvalSymlinks(src); err == nil && core.IsOrHolds(dir, real) {
			return true
		}
	}
	return core.IsOrHolds(s.Dir, resolved) || core.IsOrHolds(s.MediaDir(), resolved)
}

// isBuildOutput reports whether dir holds what Build writes: the page, and a
// data.json of its shape.
func isBuildOutput(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		return false
	}
	b, err := os.ReadFile(filepath.Join(dir, "data.json"))
	if err != nil {
		return false
	}
	var data map[string]json.RawMessage
	if json.Unmarshal(b, &data) != nil {
		return false
	}
	_, site := data["site"]
	_, entries := data["entries"]
	return site && entries
}

func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return nil
	}
	root, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
	media, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = media.Close() }() // a read-only root: closing it loses nothing
	// open holds the resolved directories on the way down, so that a link back
	// to one of them ends there instead of recursing for ever.
	open := map[string]bool{}
	var walk func(dir, rel string) error
	walk = func(dir, rel string) error {
		if open[dir] {
			return nil
		}
		open[dir] = true
		defer delete(open, dir)
		if err := os.MkdirAll(filepath.Join(dst, rel), 0o755); err != nil {
			return err
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, de := range ents {
			name := filepath.Join(rel, de.Name())
			// A build is published, so a link is followed only while it stays
			// inside media/: the servers' rule, applied to the copy.
			from, err := resolveInside(root, filepath.Join(dir, de.Name()))
			if errors.Is(err, errOutsideMedia) || errors.Is(err, os.ErrNotExist) {
				fmt.Fprintf(os.Stderr, "katra: not published: media/%s is a link that leaves media/ or leads nowhere\n", filepath.ToSlash(name))
				continue
			} else if err != nil {
				return err
			}
			fi, err := os.Stat(from)
			if err != nil {
				return err
			}
			if fi.IsDir() {
				if err := walk(from, name); err != nil {
					return err
				}
				continue
			}
			inRoot, err := filepath.Rel(root, from)
			if err != nil {
				return err
			}
			b, err := media.ReadFile(inRoot)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dst, name), b, 0o644); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(root, "")
}
