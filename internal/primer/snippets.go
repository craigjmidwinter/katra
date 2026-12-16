package primer

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

// Snippet is one piece of the diff the primer points a reviewer at.
type Snippet struct {
	File    string
	Line    int      // new-file line of the first line shown
	Symbols []string // exported symbols it declares or sits inside; empty for a plain large hunk
	Section string   // the hunk header's enclosing context, for a non-Go symbol
	Reason  string   // why it was picked
	Lines   []string // raw diff lines, capped
	More    int      // lines of the hunk left out by the cap
}

// Snippet reasons, in the order they are picked.
const (
	ReasonExported   = "new or changed exported symbol"
	ReasonHunkHeader = "changed definition"
	ReasonLargest    = "largest change"
)

var (
	// Top-level declarations only: a declaration at column one of an added
	// line. Indented func literals and local types are not API.
	goAddedDeclRe = regexp.MustCompile(`^\+(?:func\s+(?:\([^)]*\)\s*)?|type\s+)([A-Z][A-Za-z0-9_]*)`)
	goSectionRe   = regexp.MustCompile(`^(?:func\s+(?:\([^)]*\)\s*)?|type\s+)([A-Z][A-Za-z0-9_]*)`)
)

// candidate is a snippet before it is cut to size.
type candidate struct {
	hunk    int // index into the hunk list
	start   int // first line of the hunk to show
	symbols []string
	section string
	reason  string
}

// pickSnippets chooses up to limit snippets from hunks, each at most maxLines
// long. New or changed exported symbols come first (Go: exported funcs and
// types, found on an added line or in the hunk header; other languages: the
// hunk header git found), then the largest remaining hunks. skip reports
// paths that may not be shown at all (the katra's own records, left-out
// files); tests are never picked as symbols, only as large hunks.
func pickSnippets(hunks []Hunk, limit, maxLines int, skip func(string) bool) []Snippet {
	if limit <= 0 || maxLines <= 0 {
		return nil
	}
	used := make([]bool, len(hunks))
	var picked []candidate
	full := func() bool { return len(picked) >= limit }

	// Go exported symbols.
	for i, h := range hunks {
		if full() {
			break
		}
		if skip(h.File) || !strings.HasSuffix(h.File, ".go") || isTest(h.File) {
			continue
		}
		var cs []candidate
		for j, l := range h.Lines {
			m := goAddedDeclRe.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			// A declaration inside the window of the previous one is shown
			// by it; name it there rather than repeat the lines.
			if n := len(cs); n > 0 && j < cs[n-1].start+maxLines {
				cs[n-1].symbols = append(cs[n-1].symbols, m[1])
				continue
			}
			cs = append(cs, candidate{hunk: i, start: j, symbols: []string{m[1]}, reason: ReasonExported})
		}
		if len(cs) == 0 {
			if m := goSectionRe.FindStringSubmatch(h.Section); m != nil {
				cs = append(cs, candidate{hunk: i, symbols: []string{m[1]}, reason: ReasonExported})
			}
		}
		for _, c := range cs {
			if full() {
				break
			}
			picked = append(picked, c)
			used[i] = true
		}
	}

	// Other languages: the definition git named in the hunk header.
	for i, h := range hunks {
		if full() {
			break
		}
		if used[i] || skip(h.File) || strings.HasSuffix(h.File, ".go") || isTest(h.File) || h.Section == "" || !isCode(h.File) {
			continue
		}
		picked = append(picked, candidate{hunk: i, section: h.Section, reason: ReasonHunkHeader})
		used[i] = true
	}

	// The largest remaining hunks; ties go to the earlier one in the diff.
	var rest []int
	for i, h := range hunks {
		if !used[i] && !skip(h.File) && h.Changed() > 0 {
			rest = append(rest, i)
		}
	}
	sort.SliceStable(rest, func(a, b int) bool { return hunks[rest[a]].Changed() > hunks[rest[b]].Changed() })
	for _, i := range rest {
		if full() {
			break
		}
		picked = append(picked, candidate{hunk: i, reason: ReasonLargest})
	}

	out := make([]Snippet, 0, len(picked))
	for _, c := range picked {
		h := hunks[c.hunk]
		end := c.start + maxLines
		if end > len(h.Lines) {
			end = len(h.Lines)
		}
		out = append(out, Snippet{
			File:    h.File,
			Line:    h.newLineAt(c.start),
			Symbols: c.symbols,
			Section: c.section,
			Reason:  c.reason,
			Lines:   h.Lines[c.start:end],
			More:    len(h.Lines) - end,
		})
	}
	return out
}

// exportedSymbols lists the exported Go symbols a set of hunks declares or
// changes, per file, in diff order and without repeats.
func exportedSymbols(hunks []Hunk) map[string][]string {
	out := map[string][]string{}
	seen := map[string]bool{}
	add := func(file, sym string) {
		if seen[file+"\x00"+sym] {
			return
		}
		seen[file+"\x00"+sym] = true
		out[file] = append(out[file], sym)
	}
	for _, h := range hunks {
		if !strings.HasSuffix(h.File, ".go") || isTest(h.File) {
			continue
		}
		declared := false
		for _, l := range h.Lines {
			if m := goAddedDeclRe.FindStringSubmatch(l); m != nil {
				add(h.File, m[1])
				declared = true
			}
		}
		if !declared {
			if m := goSectionRe.FindStringSubmatch(h.Section); m != nil {
				add(h.File, m[1])
			}
		}
	}
	return out
}

// codeExt are the extensions treated as source code: what a test is expected
// to sit beside, and where a hunk header names a definition.
var codeExt = map[string]bool{
	".go": true, ".py": true, ".js": true, ".jsx": true, ".ts": true, ".tsx": true,
	".mjs": true, ".cjs": true, ".rs": true, ".java": true, ".kt": true, ".kts": true,
	".rb": true, ".c": true, ".h": true, ".cc": true, ".cpp": true, ".hpp": true,
	".cs": true, ".swift": true, ".m": true, ".php": true, ".scala": true,
	".sh": true, ".bash": true, ".zsh": true, ".lua": true, ".ex": true, ".exs": true,
	".erl": true, ".hs": true, ".ml": true, ".dart": true, ".vue": true, ".svelte": true,
}

func isCode(p string) bool { return codeExt[strings.ToLower(path.Ext(p))] }

// isTest reports whether a path is a test by the common conventions: Go's
// _test.go, *.test.* and *.spec.*, Python's test_*.py and *_test.py, and
// anything under a test, tests, __tests__ or testdata directory.
func isTest(p string) bool {
	base := strings.ToLower(path.Base(p))
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	switch {
	case strings.HasSuffix(stem, "_test"),
		strings.HasSuffix(stem, ".test"),
		strings.HasSuffix(stem, ".spec"),
		strings.HasPrefix(base, "test_") && ext == ".py":
		return true
	}
	for _, seg := range strings.Split(path.Dir(strings.ToLower(p)), "/") {
		switch seg {
		case "test", "tests", "__tests__", "testdata":
			return true
		}
	}
	return false
}
