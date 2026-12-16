package primer

import (
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Component is one part of the codebase the range touches: a Go package, or
// for everything else its top-level folder.
type Component struct {
	Name    string // directory, slash-separated; "(root)" for top-level files
	Go      bool   // a Go package rather than a folder
	Files   []FileChange
	Added   int
	Deleted int
	Symbols []string // exported Go symbols declared or changed in it

	// The component's imports within this module, from the Go files in it:
	// what it newly imports and what it no longer does.
	ImportsAdded   []string
	ImportsRemoved []string
}

// componentOf names the component a path belongs to.
func componentOf(p string) (name string, isGo bool) {
	if strings.HasSuffix(p, ".go") {
		d := path.Dir(p)
		if d == "." {
			return "(root)", true
		}
		return d, true
	}
	if i := strings.IndexByte(p, '/'); i > 0 {
		return p[:i], false
	}
	return "(root)", false
}

// groupComponents gathers files into components, ordered by name. A Go
// package and a folder that share a name (a folder holding both .go files and
// others at the top level) stay separate: they answer different questions.
func groupComponents(files []FileChange, symbols map[string][]string) []Component {
	index := map[string]int{}
	var comps []Component
	for _, f := range files {
		name, isGo := componentOf(f.Path)
		key := name
		if isGo {
			key = "go:" + name
		}
		i, ok := index[key]
		if !ok {
			i = len(comps)
			index[key] = i
			comps = append(comps, Component{Name: name, Go: isGo})
		}
		c := &comps[i]
		c.Files = append(c.Files, f)
		c.Added += f.Added
		c.Deleted += f.Deleted
		c.Symbols = append(c.Symbols, symbols[f.Path]...)
	}
	sort.SliceStable(comps, func(a, b int) bool {
		if comps[a].Name != comps[b].Name {
			return comps[a].Name < comps[b].Name
		}
		return comps[a].Go && !comps[b].Go
	})
	return comps
}

// ImportGraph is how the touched Go packages connect after the change, within
// this module: an edge from each touched package to each module package it
// imports at head, marked when the edge is new.
type ImportGraph struct {
	Edges   []ImportEdge
	Removed []ImportEdge
}

// ImportEdge is one package importing another, by directory.
type ImportEdge struct {
	From, To string
	New      bool
}

// Changed reports whether any import between packages was added or removed.
func (g *ImportGraph) Changed() bool {
	if g == nil {
		return false
	}
	for _, e := range g.Edges {
		if e.New {
			return true
		}
	}
	return len(g.Removed) > 0
}

var moduleRe = regexp.MustCompile(`(?m)^module\s+"?([^\s"]+)"?`)

// importGraph reads the imports of every non-test .go file in the touched Go
// packages, at base and at head, and records each component's in-module
// imports. It returns nil when the repository has no go.mod at head. Only
// import paths are read from the files, and never from a file left out of
// the context.
func importGraph(g gitRunner, base, head string, comps []Component, leftOut func(string) bool) (*ImportGraph, error) {
	mods, err := g.blobs([]string{head + ":go.mod"})
	if err != nil {
		return nil, err
	}
	m := moduleRe.FindSubmatch(mods[head+":go.mod"])
	if m == nil {
		return nil, nil
	}
	module := string(m[1])

	importsAt := func(rev, dir string) (map[string]bool, error) {
		files, err := g.goFilesIn(rev, dir)
		if err != nil {
			return nil, err
		}
		var specs []string
		for _, f := range files {
			if isTest(f) || leftOut(f) {
				continue
			}
			specs = append(specs, rev+":"+f)
		}
		blobs, err := g.blobs(specs)
		if err != nil {
			return nil, err
		}
		deps := map[string]bool{}
		for _, spec := range specs {
			src, ok := blobs[spec]
			if !ok {
				continue
			}
			af, err := parser.ParseFile(token.NewFileSet(), spec, src, parser.ImportsOnly)
			if err != nil || af == nil {
				continue // a file that does not parse contributes no edges
			}
			for _, im := range af.Imports {
				p, err := strconv.Unquote(im.Path.Value)
				if err != nil {
					continue
				}
				if p == module {
					deps["(root)"] = true
				} else if rest, ok := strings.CutPrefix(p, module+"/"); ok {
					deps[rest] = true
				}
			}
		}
		self := dir
		if self == "." {
			self = "(root)"
		}
		delete(deps, self) // a package does not import itself; an external test package might
		return deps, nil
	}

	graph := &ImportGraph{}
	for i := range comps {
		c := &comps[i]
		if !c.Go {
			continue
		}
		dir := c.Name
		if dir == "(root)" {
			dir = "."
		}
		before, err := importsAt(base, dir)
		if err != nil {
			return nil, err
		}
		after, err := importsAt(head, dir)
		if err != nil {
			return nil, err
		}
		for _, d := range sortedKeys(after) {
			graph.Edges = append(graph.Edges, ImportEdge{From: c.Name, To: d, New: !before[d]})
			if !before[d] {
				c.ImportsAdded = append(c.ImportsAdded, d)
			}
		}
		for _, d := range sortedKeys(before) {
			if !after[d] {
				graph.Removed = append(graph.Removed, ImportEdge{From: c.Name, To: d})
				c.ImportsRemoved = append(c.ImportsRemoved, d)
			}
		}
	}
	return graph, nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
