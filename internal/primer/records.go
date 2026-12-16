package primer

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/craigjmidwinter/katra/internal/core"
)

// Record is a katra node behind the change, with why the primer links it.
type Record struct {
	Slug     string
	Title    string
	Kind     string
	RepoPath string   // repo-relative, slash-separated
	Reasons  []string // in the order they were found
}

// Ref is something a commit message names that is not a node in this katra:
// an id from another tracker, a URL, or a [[wikilink]] that resolves nowhere.
type Ref struct {
	Kind  string // "id", "url" or "missing"
	Text  string
	Short string // the commit that names it
}

// kindOrder is the order records are listed in: what was written about the
// change first, then what it decided, then the work items it served.
var kindOrder = map[string]int{"entry": 0, "decision": 1, "task": 2, "epic": 3, "article": 4}

// linkedKinds are the node types an entry's links may pull in.
var linkedKinds = map[string]bool{"decision": true, "task": true, "epic": true}

var (
	slugTokenRe = regexp.MustCompile(`[a-z0-9]+(?:-[a-z0-9]+)+`)
	urlRe       = regexp.MustCompile(`https?://[^\s<>()\[\]"'` + "`" + `]+`)
	ticketRe    = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-[0-9]+\b`)
	issueRe     = regexp.MustCompile(`(?:^|[\s(])(#[0-9]+)\b`)
)

// notTicket holds prefixes that look like a tracker id's and are standards:
// "UTF-8" in a commit message names an encoding, not an ask.
var notTicket = map[string]bool{"UTF": true, "SHA": true, "ISO": true, "AES": true, "TLS": true, "HTTP": true, "IPV": true}

// linkRecords finds the katra records behind a range:
//
//   - entries stamped with a commit in the range;
//   - records the range itself adds or changes (a decision written on the
//     branch is as much a motive as one stamped later);
//   - decisions, tasks and epics those entries link, by wikilink or by the
//     structured keys (closes, advances, epic, entry), and the epic of any
//     task found that way;
//   - slugs named in the commit messages.
//
// Ids and URLs in the commit messages that name no node come back as refs.
func linkRecords(nodes []core.Entry, repoRoot, storePrefix string, commits []Commit, files []FileChange) ([]Record, []Ref) {
	bySlug := map[string]core.Entry{}
	byPath := map[string]core.Entry{}
	for _, n := range nodes {
		if n.Kind() == Kind {
			continue // a primer is never a motive for the change it describes
		}
		bySlug[n.Slug] = n
		if rp := repoRel(repoRoot, n.Path); rp != "" {
			byPath[rp] = n
		}
	}

	var order []string
	found := map[string]*Record{}
	add := func(n core.Entry, reason string) {
		r, ok := found[n.Slug]
		if !ok {
			r = &Record{Slug: n.Slug, Title: n.FM.Title, Kind: n.Kind(), RepoPath: repoRel(repoRoot, n.Path)}
			found[n.Slug] = r
			order = append(order, n.Slug)
		}
		for _, have := range r.Reasons {
			if have == reason {
				return
			}
		}
		r.Reasons = append(r.Reasons, reason)
	}

	// Entries stamped with a commit in the range. A stamp holds an
	// abbreviated hash, so it matches a commit it is a prefix of.
	var entries []core.Entry
	for _, n := range nodes {
		if n.Kind() != "entry" {
			continue
		}
		for _, h := range n.AllHashes() {
			if c, ok := commitFor(commits, h); ok {
				add(n, "stamped with `"+c.Short+"`")
				entries = append(entries, n)
				break
			}
		}
	}

	// Records the range adds or changes.
	if storePrefix != "" {
		for _, f := range files {
			if !strings.HasPrefix(f.Path, storePrefix) || f.Status == "D" {
				continue
			}
			if n, ok := byPath[f.Path]; ok {
				verb := "changed in this range"
				if f.Status == "A" {
					verb = "added in this range"
				}
				add(n, verb)
				if n.Kind() == "entry" {
					entries = append(entries, n)
				}
			}
		}
	}

	// What those entries link.
	graph := core.BuildLinkGraph(nodes)
	var tasks []core.Entry
	for _, e := range entries {
		var targets []string
		targets = append(targets, e.FM.Closes...)
		targets = append(targets, e.FM.Advances...)
		for _, l := range graph.Out[e.Slug] {
			targets = append(targets, l.Slug)
		}
		for _, l := range graph.Back[e.Slug] {
			targets = append(targets, l.Slug) // a task whose entry: names this one
		}
		for _, t := range targets {
			n, ok := bySlug[t]
			if !ok || !linkedKinds[n.Kind()] {
				continue
			}
			add(n, "linked from [["+e.Slug+"]]")
			if n.Kind() == "task" {
				tasks = append(tasks, n)
			}
		}
	}
	for _, t := range tasks {
		if ep, ok := bySlug[t.FM.Epic]; ok && ep.Kind() == "epic" {
			add(ep, "epic of [["+t.Slug+"]]")
		}
	}

	// Slugs, ids and URLs named in the commit messages.
	var refs []Ref
	seenRef := map[string]bool{}
	addRef := func(kind, text, in string) {
		if seenRef[kind+"\x00"+text] {
			return
		}
		seenRef[kind+"\x00"+text] = true
		refs = append(refs, Ref{Kind: kind, Text: text, Short: in})
	}
	for _, c := range commits {
		msg := c.Subject + "\n" + c.Body
		for _, slug := range core.ParseWikilinks(msg) {
			if n, ok := bySlug[slug]; ok {
				add(n, "named in `"+c.Short+"`")
			} else {
				addRef("missing", slug, c.Short)
			}
		}
		for _, tok := range slugTokenRe.FindAllString(msg, -1) {
			if n, ok := bySlug[tok]; ok {
				add(n, "named in `"+c.Short+"`")
			}
		}
		for _, u := range urlRe.FindAllString(msg, -1) {
			addRef("url", strings.TrimRight(u, ".,;:!?"), c.Short)
		}
		for _, id := range ticketRe.FindAllString(msg, -1) {
			if !notTicket[id[:strings.IndexByte(id, '-')]] {
				addRef("id", id, c.Short)
			}
		}
		for _, m := range issueRe.FindAllStringSubmatch(msg, -1) {
			addRef("id", m[1], c.Short)
		}
	}

	recs := make([]Record, 0, len(order))
	for _, s := range order {
		recs = append(recs, *found[s])
	}
	sort.SliceStable(recs, func(i, j int) bool {
		ki, kj := kindRank(recs[i].Kind), kindRank(recs[j].Kind)
		if ki != kj {
			return ki < kj
		}
		return recs[i].Slug < recs[j].Slug
	})
	return recs, refs
}

func kindRank(k string) int {
	if r, ok := kindOrder[k]; ok {
		return r
	}
	return len(kindOrder)
}

// commitFor finds the commit an abbreviated stamp hash names. Very short
// prefixes are refused: four characters is git's own floor, below which a
// stamp would match commits by accident.
func commitFor(commits []Commit, h string) (Commit, bool) {
	h = strings.ToLower(strings.TrimSpace(h))
	if len(h) < 4 {
		return Commit{}, false
	}
	for _, c := range commits {
		if strings.HasPrefix(c.Hash, h) {
			return c, true
		}
	}
	return Commit{}, false
}

// repoRel is path p relative to the repository root, slash-separated, or ""
// when it is not inside. Both ends are resolved through symlinks, so a store
// under a linked temp directory still compares equal (macOS /var).
func repoRel(root, p string) string {
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(rel)
}
