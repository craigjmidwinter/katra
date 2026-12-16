package primer

import (
	"fmt"
	"path/filepath"
	"strings"
)

// The primer's section headings, in order. They are part of the format a
// writer fills in and the viewer reads, so they change only with a note.
const (
	HeadingChange   = "## The change"
	HeadingMotive   = "## What motivated it"
	HeadingBuilt    = "## How it is built"
	HeadingLook     = "## Where to look"
	HeadingRisk     = "## Risk and test notes"
	HeadingNotThis  = "## What this primer is not"
	notThisSentence = "This primer is a map of the change, not a review verdict: the diff is the source of truth."
)

// Caps on the lists that would otherwise grow with the change.
const (
	maxComponentFiles = 12
	maxStatRows       = 60
)

// RenderOptions says where the markdown will live and what prose to keep.
type RenderOptions struct {
	// LinkDir is the directory record links are written relative to: the
	// draft's own directory, the --out file's, or the repository root for
	// stdout. Empty means the repository root.
	LinkDir string
	// Title puts a "# Primer: …" line first; a draft entry carries its
	// title in front matter instead.
	Title bool
	// Summary and Architecture are prose already written for sections 1
	// and 3. Empty means the scaffold.
	Summary      string
	Architecture string
}

// Markdown renders the primer.
func (p *Primer) Markdown(o RenderOptions) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }

	if o.Title {
		w("# %s\n\n", p.Title())
	}
	w("Range %s · base `%s` · head `%s` · %s · %s, +%d −%d\n",
		code(p.Range.Spelling), short(p.Range.Base), short(p.Range.Head),
		plural(len(p.Commits), "commit"), plural(p.Stat.F, "file"), p.Stat.A, p.Stat.D)

	// 1. The change.
	w("\n%s\n\n", HeadingChange)
	if s := strings.TrimSpace(o.Summary); s != "" {
		w("%s\n", s)
	} else {
		w("%s\n\nCommits in this range, oldest first:\n\n", NotWritten)
		merges := 0
		for _, c := range p.Commits {
			if c.Merge {
				merges++
				continue
			}
			w("- `%s` %s\n", c.Short, c.Subject)
		}
		if merges > 0 {
			w("- (%s not listed)\n", plural(merges, "merge commit"))
		}
	}

	// 2. What motivated it.
	w("\n%s\n\n", HeadingMotive)
	switch {
	case !p.HasStore:
		w("No katra in this repository, so there are no records to link.\n")
	case len(p.Records) == 0 && len(p.Refs) == 0:
		w("No katra records or references were found for this range.\n")
	}
	for _, r := range p.Records {
		w("- **%s** [%s](%s) — %s\n", r.Kind, linkText(r.Title), linkTarget(p.relLink(o.LinkDir, r.RepoPath)), strings.Join(r.Reasons, "; "))
	}
	if len(p.Refs) > 0 {
		if len(p.Records) > 0 || !p.HasStore {
			w("\n")
		}
		w("Also named in the commit messages:\n\n")
		for _, ref := range p.Refs {
			switch ref.Kind {
			case "url":
				w("- <%s> — in `%s`\n", ref.Text, ref.Short)
			case "missing":
				w("- [[%s]] — not in this katra; in `%s`\n", ref.Text, ref.Short)
			default:
				w("- %s — in `%s`\n", code(ref.Text), ref.Short)
			}
		}
	}

	// 3. How it is built.
	w("\n%s\n\n", HeadingBuilt)
	if s := strings.TrimSpace(o.Architecture); s != "" {
		w("%s\n", s)
	} else {
		w("%s\n\nComponents touched, by Go package or top-level folder:\n\n", NotWritten)
		for _, c := range p.Components {
			kind := ""
			if c.Go {
				kind = " (Go package)"
			}
			w("- **%s**%s — %s, +%d −%d\n", code(c.Name), kind, plural(len(c.Files), "file"), c.Added, c.Deleted)
			if len(c.Symbols) > 0 {
				w("  - exported: %s\n", codeList(c.Symbols))
			}
			if len(c.ImportsAdded) > 0 {
				w("  - now imports %s\n", codeList(c.ImportsAdded))
			}
			if len(c.ImportsRemoved) > 0 {
				w("  - no longer imports %s\n", codeList(c.ImportsRemoved))
			}
			for i, f := range c.Files {
				if i == maxComponentFiles {
					w("  - …and %d more\n", len(c.Files)-maxComponentFiles)
					break
				}
				w("  - %s (%s)\n", code(f.Path), fileNote(f))
			}
		}
		if p.Imports.Changed() {
			w("\nImports between packages changed; new edges are drawn thick:\n\n")
			w("%s", mermaid(p.Imports))
		}
	}

	// 4. Where to look.
	w("\n%s\n", HeadingLook)
	if len(p.Snippets) == 0 {
		w("\nNo code hunks to show.\n")
	}
	for i, s := range p.Snippets {
		loc := code(fmt.Sprintf("%s:%d", s.File, s.Line))
		switch {
		case len(s.Symbols) > 0:
			w("\n### %d. %s — %s\n\n", i+1, codeList(s.Symbols), loc)
		case s.Section != "":
			w("\n### %d. %s — %s\n\n", i+1, code(s.Section), loc)
		default:
			w("\n### %d. %s\n\n", i+1, loc)
		}
		w("%s\n\n", reasonSentence(s.Reason))
		fence := fenceFor(s.Lines)
		w("%sdiff\n%s\n%s\n", fence, strings.Join(s.Lines, "\n"), fence)
		if s.More > 0 {
			w("\n_%s more in this hunk._\n", plural(s.More, "line"))
		}
	}

	// 5. Risk and test notes.
	w("\n%s\n", HeadingRisk)
	if len(p.Risk.Flags) > 0 {
		w("\n**Open these first** — config, CI, auth or permission files:\n\n")
		for _, f := range p.Risk.Flags {
			w("- %s — %s\n", code(f.Path), f.Why)
		}
	}
	if len(p.Risk.LeftOut) > 0 {
		w("\n**Left out of the context** — listed by path only, never read:\n\n")
		for _, f := range p.Risk.LeftOut {
			w("- %s — %s\n", code(f.Path), f.Excluded)
		}
	}
	w("\n**Tests:**\n\n")
	if len(p.Risk.Tests) == 0 {
		w("- No test files changed.\n")
	}
	for _, f := range p.Risk.Tests {
		w("- %s (%s)\n", code(f.Path), fileNote(f))
	}
	if len(p.Risk.Untested) > 0 {
		w("\n**Code changed with no test change beside it:**\n\n")
		for _, path := range p.Risk.Untested {
			w("- %s\n", code(path))
		}
	}
	w("\n**Diffstat** — %s, +%d −%d:\n\n", plural(p.Stat.F, "file"), p.Stat.A, p.Stat.D)
	w("| File | + | − |\n| --- | ---: | ---: |\n")
	for i, f := range p.Files {
		if i == maxStatRows {
			w("| …and %d more | | |\n", len(p.Files)-maxStatRows)
			break
		}
		if f.Binary {
			w("| %s | bin | bin |\n", tableCode(f.Path))
		} else {
			w("| %s | %d | %d |\n", tableCode(f.Path), f.Added, f.Deleted)
		}
	}

	// 6. What it is not.
	w("\n%s\n\n%s\n", HeadingNotThis, notThisSentence)
	return b.String()
}

// relLink is a record's path relative to dir, slash-separated, so the link
// works on GitHub and in katra serve alike.
func (p *Primer) relLink(dir, repoPath string) string {
	if dir == "" || repoPath == "" {
		return repoPath
	}
	root := p.RepoRoot
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	rel, err := filepath.Rel(dir, filepath.Join(root, filepath.FromSlash(repoPath)))
	if err != nil {
		return repoPath
	}
	return filepath.ToSlash(rel)
}

func fileNote(f FileChange) string {
	var parts []string
	switch f.Status {
	case "A":
		parts = append(parts, "added")
	case "D":
		parts = append(parts, "deleted")
	case "T":
		parts = append(parts, "type changed")
	}
	switch {
	case f.Excluded != "":
		parts = append(parts, f.Excluded)
	case f.Binary:
		parts = append(parts, "binary")
	default:
		parts = append(parts, fmt.Sprintf("+%d −%d", f.Added, f.Deleted))
	}
	return strings.Join(parts, ", ")
}

func reasonSentence(r string) string {
	switch r {
	case ReasonExported:
		return "A new or changed exported symbol."
	case ReasonHunkHeader:
		return "A changed definition, as git's hunk header names it."
	default:
		return "One of the largest changes in the range."
	}
}

// code renders s as an inline code span that survives backticks inside it.
func code(s string) string {
	if !strings.Contains(s, "`") {
		return "`" + s + "`"
	}
	return "`` " + s + " ``"
}

// tableCode is code for a table cell, where a bare pipe would end the cell.
func tableCode(s string) string {
	return code(strings.ReplaceAll(s, "|", `\|`))
}

func codeList(items []string) string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = code(s)
	}
	return strings.Join(out, ", ")
}

// linkText escapes the brackets that would end a markdown link's text.
func linkText(s string) string {
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`).Replace(s)
}

// linkTarget wraps a link destination in angle brackets when it holds a
// character that would otherwise end it.
func linkTarget(s string) string {
	if strings.ContainsAny(s, " ()<>") {
		return "<" + strings.NewReplacer("<", "%3C", ">", "%3E").Replace(s) + ">"
	}
	return s
}

// fenceFor returns a backtick fence longer than any run of backticks in the
// lines, so a snippet holding a fence of its own cannot close this one.
func fenceFor(lines []string) string {
	longest := 0
	for _, l := range lines {
		run := 0
		for _, r := range l {
			if r == '`' {
				run++
				if run > longest {
					longest = run
				}
			} else {
				run = 0
			}
		}
	}
	n := 3
	if longest >= n {
		n = longest + 1
	}
	return strings.Repeat("`", n)
}

// mermaid draws the import graph: one node per package, a thin arrow for an
// import that was there before and a thick one for a new import.
func mermaid(g *ImportGraph) string {
	ids := map[string]string{}
	var names []string
	for _, e := range g.Edges {
		for _, n := range []string{e.From, e.To} {
			if _, ok := ids[n]; !ok {
				ids[n] = ""
				names = append(names, n)
			}
		}
	}
	var b strings.Builder
	b.WriteString("```mermaid\ngraph LR\n")
	for i, n := range sortedKeys(toSet(names)) {
		ids[n] = fmt.Sprintf("n%d", i)
		fmt.Fprintf(&b, "  %s[\"%s\"]\n", ids[n], strings.ReplaceAll(n, `"`, "#quot;"))
	}
	for _, e := range g.Edges {
		arrow := "-->"
		if e.New {
			arrow = "==>"
		}
		fmt.Fprintf(&b, "  %s %s %s\n", ids[e.From], arrow, ids[e.To])
	}
	b.WriteString("```\n")
	return b.String()
}

func toSet(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[s] = true
	}
	return m
}
