// Package primer writes a reviewer's primer for a range of commits: one
// readable document, read before the diff, that says what the change does,
// which katra records motivated it, how it is built, where to look, and what
// to be careful of.
//
// It is deterministic and model-free. Without a writer the primer is a
// scaffold: the records, snippets and risk notes are complete, and the two
// sections that need prose (the one-paragraph summary and the architecture)
// hold the commit subjects and the component list under a NotWritten marker.
// Nothing here opens a network connection; the only process it starts is git.
package primer

import (
	"fmt"
	"strings"

	"github.com/craigjmidwinter/katra/internal/core"
)

// Kind is the node type a primer is saved as. It lives in entries/ beside
// the log, but an unknown type is not an entry (docs/format.md), so a primer
// is never a draft a stamp could land on.
const Kind = "primer"

// Defaults for the snippet caps.
const (
	DefaultMaxSnippets     = 8
	DefaultMaxSnippetLines = 30
)

// NotWritten marks a section whose prose nobody has written yet. A writer
// replaces the whole section; re-running keeps any section without it.
const NotWritten = "(summary not written)"

// Options selects the range and the caps.
type Options struct {
	Spec            string // "", "<base>..<head>", "<base>...<head>" or a branch
	PR              int    // a pull request number, resolved through refs/pull/<n>/head
	MaxSnippets     int
	MaxSnippetLines int

	// Store is the katra to link records from. It may be nil, in a
	// repository with no katra; then Dir says where the repository is.
	Store *core.Store
	Dir   string
}

// Primer is everything a primer says, before it is rendered.
type Primer struct {
	RepoRoot   string
	Range      Range
	Commits    []Commit
	Files      []FileChange
	Records    []Record
	Refs       []Ref
	HasStore   bool
	Components []Component
	Imports    *ImportGraph
	Snippets   []Snippet
	Risk       Risk
	Stat       core.Stat
}

// Title is the primer's title, and so its draft's slug.
func (p *Primer) Title() string { return "Primer: " + p.Range.Spelling }

// Summary is the one-line summary saved in the draft's front matter.
func (p *Primer) Summary() string {
	return fmt.Sprintf("Reviewer's primer for %s: %s, %s, +%d −%d",
		p.Range.Spelling, plural(len(p.Commits), "commit"), plural(p.Stat.F, "file"), p.Stat.A, p.Stat.D)
}

// RecordSlugs lists the linked records' slugs, for the front matter.
func (p *Primer) RecordSlugs() []string {
	out := make([]string, 0, len(p.Records))
	for _, r := range p.Records {
		out = append(out, r.Slug)
	}
	return out
}

// Build reads the range from git and the katra, and assembles the primer.
func Build(opts Options) (*Primer, error) {
	if opts.MaxSnippets < 0 || opts.MaxSnippetLines < 0 {
		return nil, fmt.Errorf("--max-snippets and --max-snippet-lines take a count of zero or more")
	}
	dir := opts.Dir
	if opts.Store != nil {
		dir = opts.Store.Dir
	}
	root, err := RepoRoot(dir)
	if err != nil {
		return nil, err
	}
	g := gitRunner{root: root}
	rng, err := resolveRange(g, opts.Spec, opts.PR)
	if err != nil {
		return nil, err
	}
	p := &Primer{RepoRoot: root, Range: rng, HasStore: opts.Store != nil}

	if p.Commits, err = g.commits(rng.Base, rng.Head); err != nil {
		return nil, err
	}
	files, err := g.fileChanges(rng.Base, rng.Head)
	if err != nil {
		return nil, err
	}

	// The katra's records, and the primers among them. A primer committed
	// on the branch is in its own range; describing it would make every
	// re-run describe the last one.
	var nodes []core.Entry
	storePrefix := ""
	primerPaths := map[string]bool{}
	if opts.Store != nil {
		if nodes, err = opts.Store.ListNodes(); err != nil {
			return nil, err
		}
		if pre := opts.Store.StoreRelPrefix(); pre != "./" && pre != "../" && !strings.HasPrefix(pre, "../") {
			storePrefix = pre
		}
		for _, n := range nodes {
			if n.Kind() == Kind {
				if rp := repoRel(root, n.Path); rp != "" {
					primerPaths[rp] = true
				}
			}
		}
	}
	kept := files[:0]
	for _, f := range files {
		if !primerPaths[f.Path] {
			kept = append(kept, f)
		}
	}
	files = kept

	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	ignored, err := g.ignored(paths)
	if err != nil {
		return nil, err
	}
	markExcluded(files, ignored)
	p.Files = files

	leftOut := map[string]bool{}
	var leaveOut []string
	for _, f := range files {
		if f.Excluded != "" {
			leftOut[f.Path] = true
			leaveOut = append(leaveOut, f.Path)
		}
	}
	for pp := range primerPaths {
		leaveOut = append(leaveOut, pp)
	}
	patch, err := g.patch(rng.Base, rng.Head, leaveOut)
	if err != nil {
		return nil, err
	}
	var hunks []Hunk
	for _, h := range parsePatch(patch) {
		// Belt and braces: git was told to leave these out, and a hunk that
		// came back anyway is still not shown.
		if !leftOut[h.File] && !primerPaths[h.File] && !LooksSecret(h.File) {
			hunks = append(hunks, h)
		}
	}

	isRecord := func(path string) bool { return storePrefix != "" && strings.HasPrefix(path, storePrefix) }
	notRead := func(path string) bool { return leftOut[path] || LooksSecret(path) }

	p.Components = groupComponents(files, exportedSymbols(hunks))
	if p.Imports, err = importGraph(g, rng.Base, rng.Head, p.Components, notRead); err != nil {
		return nil, err
	}
	p.Snippets = pickSnippets(hunks, opts.MaxSnippets, opts.MaxSnippetLines,
		func(path string) bool { return isRecord(path) || notRead(path) })
	p.Risk = assessRisk(files, isRecord)
	for _, f := range files {
		p.Stat.F++
		p.Stat.A += f.Added
		p.Stat.D += f.Deleted
	}
	// With no katra there are no nodes, so only the ids and URLs in the
	// commit messages come back.
	p.Records, p.Refs = linkRecords(nodes, root, storePrefix, p.Commits, files)
	return p, nil
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
