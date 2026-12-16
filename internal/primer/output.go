package primer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/craigjmidwinter/katra/internal/core"
)

// SaveResult says what Save did.
type SaveResult struct {
	Entry   *core.Entry
	Created bool
	// Kept names the sections whose written prose was carried over from the
	// draft already there, rather than replaced by the scaffold.
	Kept []string
}

// Save writes the primer as a draft of type primer in the store's entries/,
// committed with the branch so it travels with the pull request. A primer for
// the same range already there is updated in place, never duplicated, and
// any prose written into sections 1 and 3 since is kept.
func Save(s *core.Store, p *Primer) (SaveResult, error) {
	existing, err := find(s, p.Range.Spelling)
	if err != nil {
		return SaveResult{}, err
	}
	if existing == nil {
		fm := core.Frontmatter{
			Title:   p.Title(),
			Summary: p.Summary(),
			Range:   p.Range.Spelling,
			Base:    p.Range.Base,
			Head:    p.Range.Head,
			Records: p.RecordSlugs(),
		}
		body := p.Markdown(RenderOptions{LinkDir: s.EntriesDir()})
		e, err := s.NewNode(Kind, fm, body)
		if err != nil {
			return SaveResult{}, err
		}
		return SaveResult{Entry: e, Created: true}, nil
	}

	summary, arch := WrittenProse(existing.Body)
	var kept []string
	if summary != "" {
		kept = append(kept, strings.TrimPrefix(HeadingChange, "## "))
	}
	if arch != "" {
		kept = append(kept, strings.TrimPrefix(HeadingBuilt, "## "))
	}
	existing.FM.Summary = p.Summary()
	existing.FM.Base = p.Range.Base
	existing.FM.Head = p.Range.Head
	existing.FM.Records = p.RecordSlugs()
	existing.Body = p.Markdown(RenderOptions{
		LinkDir:      filepath.Dir(existing.Path),
		Summary:      summary,
		Architecture: arch,
	})
	if err := existing.Save(); err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Entry: existing, Kept: kept}, nil
}

// find returns the primer draft for a range, or nil when there is none.
func find(s *core.Store, spelling string) (*core.Entry, error) {
	nodes, err := s.ListNodes("entry")
	if err != nil {
		return nil, err
	}
	for i := range nodes {
		if nodes[i].Kind() == Kind && nodes[i].FM.Range == spelling {
			return &nodes[i], nil
		}
	}
	return nil, nil
}

// WriteFile writes the primer, titled, to path, with record links relative
// to the file's directory.
func WriteFile(path string, p *Primer) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(abs)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("%s does not exist — create the directory first, or pass --stdout", dir)
	}
	return os.WriteFile(abs, []byte(p.Markdown(RenderOptions{LinkDir: dir, Title: true})), 0o644)
}

// WrittenProse returns the prose of sections 1 and 3 in a primer body, each
// empty when that section is missing or still carries the NotWritten marker.
func WrittenProse(body string) (summary, architecture string) {
	if s, ok := section(body, HeadingChange, HeadingMotive); ok && s != "" && !strings.Contains(s, NotWritten) {
		summary = s
	}
	if s, ok := section(body, HeadingBuilt, HeadingLook); ok && s != "" && !strings.Contains(s, NotWritten) {
		architecture = s
	}
	return summary, architecture
}

// section returns the trimmed text between a heading line and the next
// heading named, or to the end of the body when that one is missing.
func section(body, heading, next string) (string, bool) {
	b := "\n" + strings.ReplaceAll(body, "\r\n", "\n")
	i := strings.Index(b, "\n"+heading+"\n")
	if i < 0 {
		return "", false
	}
	rest := b[i+len(heading)+2:]
	if j := strings.Index(rest, "\n"+next+"\n"); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest), true
}
